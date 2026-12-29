package topo_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// plateWithSide is the outline of a 40 x 20 plate whose far long side is
// side, which runs from (40, 20) to (0, 20).
func plateWithSide(side srf.SBezier) []srf.SBezier {
	return []srf.SBezier{
		srf.SBezierFrom2(v(0, 0, 0), v(40, 0, 0)),
		srf.SBezierFrom2(v(40, 0, 0), v(40, 20, 0)),
		side,
		srf.SBezierFrom2(v(0, 20, 0), v(0, 0, 0)),
	}
}

// oddSides are sides of plateWithSide that are neither lines nor arcs.
func oddSides() map[string]srf.SBezier {
	a, b := v(40, 20, 0), v(0, 20, 0)
	ellipse := srf.SBezierFrom3(a, v(20, 34, 0), b)
	ellipse.Weight[1] = 0.4
	return map[string]srf.SBezier{
		"bowed out":         srf.SBezierFrom4(a, v(30, 30, 0), v(10, 30, 0), b),
		"bowed in":          srf.SBezierFrom4(a, v(30, 12, 0), v(10, 12, 0), b),
		"lopsided":          srf.SBezierFrom4(a, v(38, 34, 0), v(20, 20, 0), b),
		"hardly bowed":      srf.SBezierFrom4(a, v(30, 20.05, 0), v(10, 20.05, 0), b),
		"middle on chord":   srf.SBezierFrom4(a, v(30, 28, 0), v(10, 12, 0), b),
		"a glyph's":         srf.SBezierFrom3(a, v(20, 34, 0), b),
		"part of an oval":   ellipse,
		"lopsided parabola": srf.SBezierFrom3(a, v(34, 30, 0), b),
	}
}

func extruded(loop []srf.SBezier, h float64, tol srf.Tolerance) *srf.SShell {
	sh := &srf.SShell{Tol: tol}
	ls := srf.SBezierLoopSet{Normal: v(0, 0, -1)}
	ls.Outer.Curves = loop
	sh.MakeFromExtrusionOf(&ls, v(0, 0, 0), v(0, 0, h), core.NewRGBA(100, 100, 100, 255))
	return sh
}

// wantNoArc fails the test unless err says that a curve is neither a
// line nor an arc, and where: a point of side.
func wantNoArc(t *testing.T, err error, side srf.SBezier) {
	t.Helper()
	var se *topo.ShellError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "neither a line nor an arc") {
		t.Errorf("%v, want a refusal naming the curve", err)
		return
	}
	if _, off := onSide(side, se.At); off > 0.05 {
		t.Errorf("refused at %v, %g off the curve", se.At, off)
	}
}

func onSide(sb srf.SBezier, p geom.Vector) (at, off float64) {
	off = math.Inf(1)
	for i := range 1001 {
		u := float64(i) / 1000
		if d := sb.PointAt(u).Minus(p).Magnitude(); d < off {
			at, off = u, d
		}
	}
	return at, off
}

// A prism with a side that is neither flat nor round has no offset of
// lines and arcs: it is refused, whatever chord tolerance it is followed
// at, and not hollowed by the arc through some of the side's points.
func TestShellCurvedSideNoArc(t *testing.T) {
	t.Parallel()
	for name, side := range oddSides() {
		for _, chord := range []float64{0.001, 0.05, 1} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				sh := extruded(plateWithSide(side), 10, srf.Tol(chord, 50))
				tp := build(t, sh)
				_, err := topo.ShellSolid(sh, []int{faceAt(t, tp, v(0, 0, 10), v(0, 0, 1))}, 2, 1<<30)
				wantNoArc(t, err, side)
			})
		}
	}
}

// The same curves in a profile that is turned, and the turned solid
// hollowed: refused too.
func TestShellRevolvedNoArc(t *testing.T) {
	t.Parallel()
	up := func(p geom.Vector) geom.Vector { return v(p.Y, 0, p.X) }
	for name, side := range oddSides() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tol := srf.Tol(0.01, 50)
			profile := meridian(t, [][2]float64{{0, 0}, {20, 0}, {20, 40}, {0, 40}}, nil, tol)
			bent := side
			for k := range bent.Degree + 1 {
				bent.Ctrl[k] = up(side.Ctrl[k])
			}
			curves := profile.Sets[0].Outer.Curves
			for i, sb := range curves {
				switch a, b := sb.Start(), sb.Finish(); {
				case a.Equals(bent.Start()) && b.Equals(bent.Finish()):
					curves[i] = bent
				case b.Equals(bent.Start()) && a.Equals(bent.Finish()):
					curves[i] = bent
					curves[i].Reverse()
				}
			}
			sh, rev := turned(profile, 0, 2*math.Pi, tol)
			tp := build(t, sh)
			_, err := topo.ShellRevolved(sh, rev, facesOn(t, tp, v(0, 0, 40), v(0, 0, 1)), 2, 1<<30)
			wantNoArc(t, err, bent)
		})
	}
}

// A draft leans lines and arcs: a side that is neither is refused, and
// not leant as the line through its ends.
func TestDraftNoArc(t *testing.T) {
	t.Parallel()
	for name, side := range oddSides() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := topo.DraftedPrism([][]srf.SBezier{plateWithSide(side)}, v(0, 0, 10), 0.05,
				core.NewRGBA(100, 100, 100, 255), 0, srf.Tol(0.01, 50))
			wantNoArc(t, err, side)
		})
	}
}

// An arc written with a degree more than it needs is an arc still, and
// a straight curve of a higher degree a line.
func TestShellRaisedArcs(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.001, 20)
	var loop []srf.SBezier
	for i, sb := range roundedLoop(20, 10, 3) {
		if sb.Degree == 2 {
			sb = raised(sb)
		} else if i%4 == 1 {
			a, b := sb.Start(), sb.Finish()
			d := b.Minus(a)
			sb = srf.SBezierFrom4(a, a.Plus(d.ScaledBy(0.2)), a.Plus(d.ScaledBy(0.7)), b)
		}
		loop = append(loop, sb)
	}
	sh := extruded(loop, 10, tol)
	tp := build(t, sh)
	out, err := topo.ShellSolid(sh, []int{faceAt(t, tp, v(0, 0, 10), v(0, 0, 1))}, 1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	want := roundedArea(20, 10, 3)*10 - roundedArea(18, 8, 2)*9
	if got := sound(t, out); math.Abs(got-want) > 0.001*2*math.Pi*3*20 {
		t.Errorf("volume %g, want %g", got, want)
	}
}

// raised is the quadratic sb written as a cubic.
func raised(sb srf.SBezier) srf.SBezier {
	w := [3]float64{sb.Weight[0], sb.Weight[1], sb.Weight[2]}
	w1, w2 := (w[0]+2*w[1])/3, (2*w[1]+w[2])/3
	c1 := sb.Ctrl[0].ScaledBy(w[0]).Plus(sb.Ctrl[1].ScaledBy(2 * w[1])).ScaledBy(1 / (3 * w1))
	c2 := sb.Ctrl[1].ScaledBy(2 * w[1]).Plus(sb.Ctrl[2].ScaledBy(w[2])).ScaledBy(1 / (3 * w2))
	out := srf.SBezierFrom4(sb.Ctrl[0], c1, c2, sb.Ctrl[2])
	out.Weight[0], out.Weight[1], out.Weight[2], out.Weight[3] = w[0], w1, w2, w[2]
	return out
}
