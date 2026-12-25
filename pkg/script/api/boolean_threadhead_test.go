package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// TestHeadOnThreadEnd unites a hexagonal head with a thread of two arcs
// and two cubics turned both ways from its sketch, the head standing on
// the thread's end. The flanks lie nearly along that end, where the
// profile turns under them, and the middle of a coarse chord of the
// profile lies far enough inside the profile that its nearest point on
// the flank faced the other way: that piece of the head's hole ran
// backwards, and the hole stayed open (81 of these 96).
func TestHeadOnThreadEnd(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("pitch", 0.7, 1, 1.25, 1.75),
			sweep.Floats("turns", 1, 1.3, 2),
			sweep.Floats("chord", 2, 1, 0.5, 0.2),
			sweep.Floats("hand", 1, -1),
		},
		Sample:   12,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		const r, root = 6.0, 5.05
		d := New()
		d.Edit.SetChordTolerance(p.Float("chord"))
		at := func(r, a float64) Vec {
			s, c := math.Sincos(a * math.Pi / 180)
			return V(r*c, r*s, 0)
		}
		o := V(0, 0, 0)
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Arc(o, at(r, 67.5), at(r, 112.5))
		d.Sketch.Arc(o, at(root, 225), at(root, 315))
		d.Sketch.Cubic(at(r, 67.5), V(6.27, 3.51, 0), V(6.27, -1.35, 0), at(root, 315))
		d.Sketch.Cubic(at(r, 112.5), V(-6.27, 3.51, 0), V(-6.27, -1.35, 0), at(root, 225))
		centre := d.Sketch.Point(o)
		thread := d.Features.HelixAbout(centre, d.Workplane("XY").Normal(), 360, 1, "thread")
		thread.SetTwoSided(true)
		// The parameters are the axis's point, the angle, the axis and how
		// far along it, each half of the whole.
		half := p.Float("turns") * p.Float("pitch")
		for i, v := range []float64{0, 0, 0, p.Float("hand") * p.Float("turns") * math.Pi, 0, 0, 1, half} {
			thread.Param(i).Set(v)
		}
		// 1007 is the copy at the end the helix rises to.
		d.Features.SketchAt(thread.Made(centre, 1007), V(1, 0, 0), V(0, 1, 0), "")
		ngon(d, 6, 9, 45, half)
		head := d.Features.Extrude(7.5, "head")
		// Now, as the tolerance is a share of the whole drawing's size.
		alone := thread.Analyze().Check()
		if !alone.Sound() {
			return fmt.Errorf("the thread alone: %s", alone.Summary())
		}
		want := alone.Volume + 9*9*6*math.Tan(math.Pi/6)*7.5
		return soundNear(head, want, 1e-4*want)
	}).Require(t)
}
