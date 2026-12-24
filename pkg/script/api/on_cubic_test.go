package api

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// curveDistance is how far p is from the curve e as the kernel draws it.
func curveDistance(t *testing.T, d *Doc, e Entity, p Vec) float64 {
	t.Helper()
	var l srf.SBezierList
	sk := d.Host().Sketch()
	sketch.GenerateEntityBeziers(sk.Entity(e.H), &l, sketch.NewRuntime(sk))
	best := math.Inf(1)
	for i := range l.Curves {
		b := &l.Curves[i]
		lo, hi, steps := 0.0, 1.0, 200
		for range 6 {
			at, step := lo, (hi-lo)/float64(steps)
			near := math.Inf(1)
			for j := range steps + 1 {
				u := lo + float64(j)*step
				if r := b.PointAt(u).Minus(p).Magnitude(); r < near {
					near, at = r, u
				}
			}
			best = min(best, near)
			lo, hi, steps = max(at-step, 0), min(at+step, 1), 20
		}
	}
	return best
}

// TestOnCubic: a point on a spline goes with the pointer along it from
// one segment to the next, at one degree of freedom, and stops at the
// ends of an open one; round a closed one it goes on past its first
// point.
func TestOnCubic(t *testing.T) {
	t.Parallel()
	d := New()
	g := d.Features.SketchIn(d.Workplane("XY"), "")
	open := d.Sketch.Spline(V(0, 0, 0), V(10, 12, 0), V(25, -8, 0), V(35, 5, 0), V(50, 0, 0))
	ring := d.Sketch.PeriodicSpline(V(0, 40, 0), V(30, 40, 0), V(35, 70, 0), V(5, 60, 0))
	for _, e := range []Entity{open, ring} {
		for _, p := range e.Points() {
			d.Constrain.Lock(p)
		}
	}
	p, q := d.Sketch.Point(V(4, 3, 0)), d.Sketch.Point(V(-5, 45, 0))
	d.Constrain.On(p, open)
	d.Constrain.On(q, ring)
	check := func(what string, dof int) {
		t.Helper()
		d.Edit.Regen()
		if !g.Solved() || g.Dof() != dof {
			t.Errorf("%s: solved %v, dof %d, want %d", what, g.Solved(), g.Dof(), dof)
		}
		if off := max(curveDistance(t, d, open, p.Pos()), curveDistance(t, d, ring, q.Pos())); off > 1e-6 {
			t.Errorf("%s: %g off the curve", what, off)
		}
	}
	check("made", 2)
	for x := 2.0; x < 50; x += 3 {
		p.MoveTo(V(x, 4, 0))
		check("along", 2)
	}
	for a := 0.0; a < 2*math.Pi; a += 0.3 {
		q.MoveTo(V(17+30*math.Cos(a), 52+30*math.Sin(a), 0))
		check("round", 2)
	}
	for to, want := range map[Vec]Vec{V(70, 3, 0): V(50, 0, 0), V(-20, -9, 0): V(0, 0, 0)} {
		p.MoveTo(to)
		check("past the end", 1)
		if p.Pos().DistanceTo(want) > 1e-7 {
			t.Errorf("past the end at %v, want %v", p.Pos(), want)
		}
	}

	// The place on the curve is kept in the file.
	file := filepath.Join(t.TempDir(), "a.tlspr")
	at := p.Pos()
	if err := d.File.Save(file); err != nil {
		t.Fatal(err)
	}
	again, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Entity(p.H.V).Pos(); got.DistanceTo(at) > 1e-9 {
		t.Errorf("opened again at %v, was at %v", got, at)
	}
}

// TestOnCubicDrives: held where it is, the point moves the curve, in a
// workplane and in space, and a distance along with it.
func TestOnCubicDrives(t *testing.T) {
	t.Parallel()
	for _, in3D := range []bool{false, true} {
		d := New()
		g := d.Features.SketchIn(d.Workplane("XY"), "")
		to := V(12, 9, 0)
		if in3D {
			g = d.Features.Sketch3D("")
			to.Z = 4
		}
		c := d.Sketch.Spline(V(0, 0, 0), V(3, 6, 0), V(10, 5, 0), V(17, 6, 0), V(20, 0, 0))
		p := d.Sketch.Point(to)
		d.Constrain.Lock(c.Start())
		d.Constrain.Lock(c.End())
		d.Constrain.Lock(p)
		d.Constrain.On(p, c)
		d.Edit.Regen()
		if !g.Solved() || p.Pos().DistanceTo(to) > 1e-7 || curveDistance(t, d, c, to) > 1e-6 {
			t.Errorf("in 3d %v: solved %v, point at %v, %g off the curve", in3D, g.Solved(), p.Pos(), curveDistance(t, d, c, to))
		}
	}
}
