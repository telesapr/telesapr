package api

import (
	"fmt"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// Fine threads on wide rods and in wide nuts are sound, chamfered or
// not, run out short of the part's end or over all of it. The helix
// climbs so little that it runs beside the circles of the chamfer's
// cones, and of the end faces, nearer than its chords sag for an eighth
// of a turn and more: M30x0.75 over 10 mm was unsound however it was
// started. M30x0.5 over the whole of 5 mm had its helix's solid meshed
// with a crossing at every start (TestFineThreadFirstDrawn, pkg/sketch).
func TestFineThreadsOfWideRods(t *testing.T) {
	t.Parallel()
	type fine struct {
		diameter, pitch, length, tol float64
		nut, plain, through          bool
	}
	cases := []fine{
		{diameter: 30, pitch: 0.75, length: 10},
		{diameter: 30, pitch: 0.75, length: 10, through: true},
		{diameter: 30, pitch: 0.75, length: 10, nut: true},
		{diameter: 30, pitch: 0.75, length: 14.3, nut: true, through: true},
		{diameter: 36, pitch: 0.75, length: 10, nut: true, through: true},
		{diameter: 24, pitch: 0.75, length: 5, tol: 0.05},
		{diameter: 20, pitch: 0.75, length: 20},
		{diameter: 40, pitch: 0.75, length: 10, plain: true},
		{diameter: 30, pitch: 0.5, length: 5},
		{diameter: 30, pitch: 0.5, length: 5, through: true},
		{diameter: 30, pitch: 1, length: 10},
		{diameter: 30, pitch: 1.5, length: 20, nut: true},
	}
	for _, c := range append(cases[:1:1], sweep.Pick(cases[1:], 6)...) {
		t.Run(fmt.Sprintf("%+v", c), func(t *testing.T) {
			t.Parallel()
			d := New()
			if c.tol > 0 {
				d.Edit.SetChordTolerance(c.tol)
			}
			d.Sketch.Circle(V(0, 0, 0), c.diameter/2)
			if c.nut {
				d.Sketch.Circle(V(0, 0, 0), c.diameter/2+5)
			}
			height := c.length
			if !c.through {
				height += 2
			}
			part := d.Features.Extrude(height, "part")
			g := d.Features.ThreadOnFace(part.Solid().FaceAt(V(c.diameter/2, 0, c.length/2)), ThreadOptions{
				Designation: fmt.Sprintf("M%gx%g", c.diameter, c.pitch), Length: c.length, FullLength: c.through, Chamfer: !c.plain,
			}).AsThread().Finished()
			if r := g.Analyze().Check(); !r.Sound() || g.Problem() != "" {
				t.Errorf("%s, problem %q", r.String(), g.Problem())
			}
		})
	}
}
