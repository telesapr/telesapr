package topo_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// errNoFillet is a case whose solid itself can't be rounded so: not the
// shell's.
var errNoFillet = errors.New("the solid's own fillet is refused")

// shellFilletedCase rounds the prism sh, its top at h, how tells, r the
// radius, and hollows it open at the top: sound, and its wall measured
// on the finished solid no thinner than thick.
func shellFilletedCase(t *testing.T, sh *srf.SShell, h float64, how string, r, thick float64) error {
	ru, rb := r, r
	switch how {
	case "uprights":
		rb = 0
	case "bottom":
		ru = 0
	case "uprights wider", "uprights, then bottom":
		ru = 1.5 * r
	case "bottom wider":
		rb = 1.5 * r
	}
	passes := [][2]float64{{ru, rb}}
	if how == "uprights, then bottom" {
		passes = [][2]float64{{ru, 0}, {0, rb}}
	}
	for i := range sh.Surface {
		if sh.Surface[i].Face == 0 {
			sh.Surface[i].Face = srf.FaceID(i + 1)
		}
	}
	const first = 1 << 29
	cur := sh
	var steps []topo.FilletStep
	for k, pass := range passes {
		before := cur.Clone()
		tp := build(t, &before)
		var picks []topo.FilletPick
		for e := range tp.Edges {
			if tp.Edges[e].Seam {
				continue
			}
			a, b := tp.Vertices[tp.Edges[e].V[0]].P, tp.Vertices[tp.Edges[e].V[1]].P
			radius := 0.0
			switch {
			case math.Abs(a.Z-b.Z) > 1e-6:
				radius = pass[0]
			case a.Z < 1e-6 || how == "every edge":
				radius = pass[1]
			}
			if radius == 0 {
				continue
			}
			p := topo.FilletPick{A: a, B: b, R: radius}
			if !tp.Straight(e) {
				p = topo.FilletPick{At: tp.Edges[e].Points[len(tp.Edges[e].Points)/2], Arc: true, R: radius}
			}
			picks = append(picks, p)
		}
		next := before.Clone()
		if err := topo.FilletPicks(&next, picks, 1, uint32(first+k<<16), false); err != nil {
			return fmt.Errorf("%w: %w", errNoFillet, err)
		}
		steps = append(steps, topo.FilletStep{Before: &before, Picks: picks})
		cur = &next
	}
	tp := build(t, steps[0].Before)
	top := srf.FaceID(0)
	for f := range tp.Faces {
		s := tp.Surface(f)
		if n := s.NormalAt(0.5, 0.5); n.Z > 0.9*n.Magnitude() {
			top = tp.Faces[f].ID
		}
	}
	const cavity = 1 << 30
	out, _, err := topo.ShellFilleted(cur, topo.ShellBase{}, steps, []srf.FaceID{top}, thick, cavity)
	if err != nil {
		return err
	}
	var all, outside srf.SMesh
	out.TriangulateInto(&all)
	if rep := check.Solid(out, &all); !rep.Sound() {
		return fmt.Errorf("unsound: %s", rep.String())
	}
	var inside []srf.SMesh
	for i, m := range out.TriangulateBySurface() {
		if out.Surface[i].Origin >= cavity {
			inside = append(inside, m)
		} else {
			outside.Triangles = append(outside.Triangles, m.Triangles...)
		}
	}
	for _, m := range inside {
		for j := 0; j < len(m.Triangles); j += 1 + len(m.Triangles)/40 {
			tr := &m.Triangles[j]
			p := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
			if p.Z >= h-thick {
				continue
			}
			if d := outside.DistanceFrom(p, 0); d < thick-max(3*out.Tol.ChordTolMm(), 0.03*thick) {
				return fmt.Errorf("thin: the wall measures %g at %v", d, p)
			}
		}
	}
	return nil
}

// Prisms rounded at the uprights, round the bottom, at both with radii
// alike and not, in one fillet and in two, and at every edge, by radii
// from under the thickness to well over it. None may come out unsound or
// thin. Where the bottom is rounded wider than the uprights a refusal is
// right: the corner's patch comes nearer the inside's than the
// thickness. Of the rest three are, the L rounded at every edge by
// little more than the thickness, or just that.
func TestShellFilletedSweep(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.03, 1000)
	const h = 20.0
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	prismOf := func(tol srf.Tolerance, h float64, pts ...geom.Vector) *srf.SShell {
		sh := &srf.SShell{Tol: tol}
		sh.MakePrism(pts, geom.Vector{}, geom.Vector{Z: h}, core.NewRGBA(100, 100, 100, 255))
		return sh
	}
	shapes := map[string]func() *srf.SShell{
		"box":   func() *srf.SShell { return prismOf(tol, h, v(0, 0), v(40, 0), v(40, 30), v(0, 30)) },
		"wedge": func() *srf.SShell { return prismOf(tol, h, v(0, 0), v(40, 0), v(12, 30)) },
		"ell": func() *srf.SShell {
			return prismOf(tol, h, v(0, 0), v(40, 0), v(40, 18), v(20, 18), v(20, 36), v(0, 36))
		},
		"hexagon":     func() *srf.SShell { return prismOf(tol, h, regular(6, 22)...) },
		"rounded box": func() *srf.SShell { return roundedBox(40, 30, 7, h, tol) },
		"cylinder":    func() *srf.SShell { return cylinder(16, h, tol) },
	}
	sweep.Grid{
		Axes: []sweep.Axis{
			{Name: "shape", Values: []any{"box", "wedge", "ell", "hexagon", "rounded box", "cylinder"}},
			{Name: "how", Values: []any{"uprights", "bottom", "both", "uprights wider", "bottom wider", "uprights, then bottom", "every edge"}},
			sweep.Floats("r", 0.5, 1, 1.7, 2, 3, 4, 5.5),
			sweep.Floats("thick", 0.5, 1, 2, 3),
		},
		MaxFailRate: 0.003,
		Sample:      40,
	}.Run(func(p sweep.Point) error {
		shape, how := p.String("shape"), p.String("how")
		if (shape == "rounded box" || shape == "cylinder") && how != "bottom" {
			return nil
		}
		err := shellFilletedCase(t, shapes[shape](), h, how, p.Float("r"), p.Float("thick"))
		switch {
		case err == nil || errors.Is(err, errNoFillet):
			return nil
		case strings.HasPrefix(err.Error(), "unsound") || strings.HasPrefix(err.Error(), "thin"):
			t.Errorf("%v: %v", p, err)
		case how == "bottom wider":
			return nil
		}
		return err
	}).Require(t)
}

// A fillet goes on round a rounded outline from the one line picked: a
// face taken away beside only the arcs it went on into is rounded there
// all the same. Opened, the corner's cylinder, rounded by more than the
// thickness, is refused as a curved face with such an edge; rounded by
// less, it is not.
func TestShellFilletedRimsFollowOn(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.03, 1000)
	for _, r := range []float64{0.5, 2} {
		sh := roundedBox(40, 30, 7, 20, tol)
		for i := range sh.Surface {
			sh.Surface[i].Face = srf.FaceID(i + 1)
		}
		before := sh.Clone()
		tp := build(t, &before)
		var pick topo.FilletPick
		var corner srf.FaceID
		for e := range tp.Edges {
			ps := tp.Edges[e].Points
			if a, b := ps[0], ps[len(ps)-1]; tp.Straight(e) && a.Z == 0 && b.Z == 0 && pick.R == 0 {
				pick = topo.FilletPick{A: a, B: b, R: r}
			}
		}
		for f := range tp.Faces {
			if s := tp.Surface(f); s.DegM > 1 || s.DegN > 1 {
				corner = tp.Faces[f].ID
			}
		}
		cur := before.Clone()
		if err := topo.FilletPicks(&cur, []topo.FilletPick{pick}, 1, 1<<29, false); err != nil {
			t.Fatal(err)
		}
		err := topo.FilletedShellRims(&cur, []topo.FilletStep{{Before: &before, Picks: []topo.FilletPick{pick}}}, []srf.FaceID{corner}, 1)
		if refused := err != nil && strings.Contains(err.Error(), "a curved face is taken away"); refused != (r > 1) {
			t.Errorf("radius %g, the corner taken away: %v", r, err)
		}
	}
}
