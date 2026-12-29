package sketch_test

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestShellSplineRefused: a solid with a spline's side is not hollowed,
// and says why, however it is made; and an extrusion of the spline is
// not drafted. The s-shaped one's middle lies on the line through its
// ends.
func TestShellSplineRefused(t *testing.T) {
	t.Parallel()
	const want = "neither a line nor an arc"
	for bend, c := range map[string][2]api.Vec{
		"bowed":    {api.V(30, 30, 0), api.V(10, 30, 0)},
		"s-shaped": {api.V(30, 26, 0), api.V(10, 14, 0)},
	} {
		outline := func(d *api.Doc) {
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Polyline(false, api.V(0, 20, 0), api.V(0, 0, 0), api.V(40, 0, 0), api.V(40, 20, 0))
			d.Sketch.Cubic(api.V(40, 20, 0), c[0], c[1], api.V(0, 20, 0))
		}
		plate := func() (*api.Doc, api.Group) {
			d := api.New()
			outline(d)
			return d, d.Features.Extrude(10, "")
		}
		shell := func(t *testing.T, d *api.Doc, g api.Group, at api.Vec, thick float64) {
			t.Helper()
			face := g.Solid().FaceAt(at)
			refusedWith(t, want, func() { d.Features.ShellSolid([]api.SolidFace{face}, thick, "") })
		}
		t.Run(bend, func(t *testing.T) {
			t.Parallel()
			d, g := plate()
			shell(t, d, g, api.V(5, 5, 10), 2)

			// With a round post through it: a part of a joined solid.
			d, _ = plate()
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Circle(api.V(20, 8, 0), 4)
			shell(t, d, d.Features.Extrude(20, ""), api.V(5, 5, 10), 1)

			// Turned about its long side.
			d = api.New()
			outline(d)
			axis := d.Sketch.Line(api.V(-5, 0, 0), api.V(45, 0, 0))
			axis.SetConstruction(true)
			shell(t, d, d.Features.Lathe(axis, ""), api.V(40, 5, 5), 2)

			d, g = plate()
			g.AsExtrude().SetDraft(3)
			d.Edit.Regen()
			if p := g.Problem(); !strings.Contains(p, want) {
				t.Errorf("drafted: problem %q, want one saying %q", p, want)
			}
		})
	}
}
