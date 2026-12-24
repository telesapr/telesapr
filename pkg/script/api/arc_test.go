package api

import (
	"math"
	"testing"
)

// The calls that draw and bend arcs, and what they refuse.
func TestArcCalls(t *testing.T) {
	t.Parallel()
	d := New()
	line := d.Sketch.Line(V(0, 0, 0), V(20, 0, 0))
	on := d.Sketch.ArcFrom(line.End(), V(30, -10, 0))
	if r := on.Radius(); math.Abs(r-10) > 1e-6 {
		t.Errorf("the arc on from a line has radius %g, want 10", r)
	}
	through := d.Sketch.ArcThrough(V(50, 0, 0), V(60, 10, 0), V(70, 0, 0))
	if p := through.Center().Pos(); p.Minus(V(60, 0, 0)).Magnitude() > 1e-6 {
		t.Errorf("the arc through three points is about %v, want 60, 0", p)
	}
	through.BendTo(V(60, 15, 0))
	if r := through.Radius(); math.Abs(r-15) > 1e-6 {
		t.Errorf("bent, its radius is %g, want 15", r)
	}
	failsWith(t, "in a line", func() { d.Sketch.ArcThrough(V(0, 0, 0), V(5, 0, 0), V(9, 0, 0)) })
	failsWith(t, "one line segment or arc", func() { d.Sketch.ArcFrom(d.Sketch.Point(V(90, 90, 0)), V(5, 5, 0)) })
	failsWith(t, "a point", func() { d.Sketch.ArcFrom(line, V(5, 5, 0)) })
	failsWith(t, "only a circle or an arc", func() { line.BendTo(V(1, 1, 0)) })
	failsWith(t, "one centre", func() {
		d.Constrain.Tangent(d.Sketch.Circle(V(0, 50, 0), 5), d.Sketch.Circle(V(0, 50, 0), 8))
	})
}
