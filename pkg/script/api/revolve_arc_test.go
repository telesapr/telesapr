package api

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestRevolveArcs revolves a rectangle that has a side on the axis by
// angles of either sign and past a half turn: each corner off the axis
// draws an arc as long as the corner's way, on the side the solid is.
func TestRevolveArcs(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("ZX"), "")
	d.Sketch.Rect(V(0, 0, 0), V(20, 0, 5))
	axis := d.Workplane("XY")
	turned := d.Features.RevolveAbout(d.Origin(), axis.Normal(), 90, "")
	for _, angle := range []float64{90, 30, -90, -200, 270, 45} {
		turned.AsRevolve().SetAngle(angle)
		arcs := 0
		for _, e := range turned.Entities() {
			if e.Type() != core.EntityArcOfCircle {
				continue
			}
			arcs++
			if got, want := e.Length(), 20*math.Abs(angle)*math.Pi/180; math.Abs(got-want) > 1e-6 {
				t.Errorf("at %g degrees an arc is %g long, want %g", angle, got, want)
			}
		}
		// Each corner is two points, an end of each of its lines.
		if arcs != 4 {
			t.Errorf("at %g degrees, %d arcs, want 4", angle, arcs)
		}
	}
}

// TestRevolveArcsLeaveSizeAlone revolves a small rectangle a little about an
// axis far from it: the arcs' centres lie on the axis, and are not part of
// the model's size. They were, and the chord tolerance, a part of that size,
// came out coarser: a fillet on such a solid was refused
// (TestBlendRunsOffPastRingTop).
func TestRevolveArcsLeaveSizeAlone(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("ZX"), "")
	d.Sketch.Rect(V(200, 0, 0), V(210, 0, 5))
	d.Features.RevolveAbout(d.Origin(), d.Workplane("XY").Normal(), 2, "")
	var box core.BBox
	d.read(func(sk *sketch.Sketch) { box = sk.CalculateEntityBBox(true) })
	if size := box.MaxP.Minus(box.MinP); max(size.X, size.Y, size.Z) > 11 {
		t.Errorf("the model spans %.4g by %.4g by %.4g mm, want 10 by 7 by 5", size.X, size.Y, size.Z)
	}
}
