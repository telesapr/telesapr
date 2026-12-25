package check_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestMeshBooleansStayClosed unites a rod with a thread on it as a triangle
// mesh, then with the rod again, which is all inside or on what is there and
// changes nothing, and cuts a slot through both. The mesh is closed after
// each, and the second rod leaves the volume as it was.
//
// The rod's faces lie on faces of the mesh cut to slivers, some thinner
// than LengthEps, and every Boolean cuts them smaller. The meshes were left
// open by a few edges at the first Boolean and by hundreds at the third.
func TestMeshBooleansStayClosed(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("radius", 1, 1.7),
			sweep.Floats("pitch", 4, 5, 7.3),
			sweep.Floats("lean", 0, 0.35),
			sweep.Floats("chord", 0.2, 0.1, 0.05),
		},
		Sample:   10,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		r, sin, cos := p.Float("radius"), math.Sin(p.Float("lean")), math.Cos(p.Float("lean"))
		d := api.New()
		d.Edit.SetChordTolerance(p.Float("chord"))
		// x from the axis and y along it, the axis leaning in the plane.
		at := func(x, y float64) api.Vec { return api.V(x*cos+y*sin, y*cos-x*sin, 0) }
		about := func(pts ...api.Vec) api.Entity {
			d.Features.SketchIn(d.Workplane("XY"), "")
			axis := d.Sketch.Line(at(0, -6), at(0, 20))
			axis.SetConstruction(true)
			for i, a := range pts {
				d.Sketch.Line(a, pts[(i+1)%len(pts)])
			}
			return axis
		}
		rod := []api.Vec{at(0, -5), at(r, -5), at(r, 18), at(0, 18)}
		d.Features.Lathe(about(rod...), "")
		thread := d.Features.Helix(about(at(0, 0), at(0, 3), at(3, 1)), 720, 2*p.Float("pitch"), "")
		thread.SetForceToMesh(true)
		again := d.Features.Lathe(about(rod...), "")
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(at(-5, 4), at(5, 5.1))
		slot := d.Features.Extrude(0.8, "")
		slot.SetCombine(api.Difference)
		var volume []float64
		for _, g := range []api.Group{thread, again, slot} {
			c := g.Analyze().Check()
			if c.NakedEdges != 0 {
				return fmt.Errorf("%s: %d edges without a mate", g.Name(), c.NakedEdges)
			}
			volume = append(volume, c.Volume)
		}
		if !near(volume[1], volume[0], 1e-5) || volume[2] >= volume[1] {
			return fmt.Errorf("volumes %v", volume)
		}
		return nil
	}).Require(t)
}
