package check_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// A helix of a sketch square to its axis is a twisted extrusion, its volume
// the sketch's area times its length. The profile is at one height, so one
// angle brings a point onto it, and every ray has to find it.
func TestOracleSquareHelix(t *testing.T) {
	t.Parallel()
	for _, degrees := range []float64{33, 90, -250, 400} {
		d := api.New()
		d.Sketch.InWorkplane(d.Workplane("XY"))
		d.Sketch.Rect(api.V(20, -7, 0), api.V(43, 16, 0))
		d.Features.Sketch3D("")
		axis := d.Sketch.Line(api.V(1.3, 0.7, 0), api.V(1.3, 0.7, 10))
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(-5, -7, 0), api.V(18, 16, 0))
		g := d.Features.Helix(axis, degrees, 40, "")
		r := g.Analyze().RayCheck()
		if want := 23.0 * 23 * 40; math.Abs(r.Measure.Volume-want) > 1e-2*want || len(r.Disagree) > 0 {
			t.Errorf("%g°: the rays find %.1f, not %.1f, and %d disagree with the mesh", degrees, r.Measure.Volume, want, len(r.Disagree))
		}
	}
}
