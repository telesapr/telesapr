package sketch_test

import (
	"fmt"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Two faces made parallel with a workplane active are parallel as that
// workplane sees them, whichever of the three it is and wherever the part
// starts: the normals were read in the drawing's axes, so that in ZX one
// at (0.96, 0, -0.27) and one at (1, 0, 0) passed for parallel.
func TestParallelFacesInWorkplanes(t *testing.T) {
	t.Parallel()
	for _, plane := range []struct {
		name             string
		across, face, up api.Vec
	}{
		{"XY", api.V(0, 0, 1), api.V(1, 0, 0), api.V(0, 1, 0)},
		{"YZ", api.V(1, 0, 0), api.V(0, 1, 0), api.V(0, 0, 1)},
		{"ZX", api.V(0, 1, 0), api.V(1, 0, 0), api.V(0, 0, 1)},
	} {
		for _, axis := range []api.Vec{plane.across, plane.across.Plus(plane.face.ScaledBy(0.2)).Plus(plane.up.ScaledBy(0.3))} {
			for _, degrees := range []float64{0, 1, 16, 45, 89, 120, 200, 344} {
				t.Run(fmt.Sprintf("%s/%g about %v", plane.name, degrees, axis), func(t *testing.T) {
					t.Parallel()
					d, a, b := matePart(t)
					d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
					d.Edit.Regen()
					facing := func(g api.Group) api.Entity {
						return first(t, g, "face", func(e api.Entity) bool {
							return e.FaceNormal().Cross(plane.face).Magnitude() < 1e-9
						})
					}
					fa, fb := facing(a), facing(b)
					placePart(d, b, api.V(50, -20, 10), axis, degrees)
					d.Sketch.InWorkplane(d.Workplane(plane.name))
					d.Constrain.Parallel(fb, fa)
					d.Edit.Regen()
					seen := func(e api.Entity) api.Vec {
						n := e.FaceNormal()
						return n.Minus(plane.across.ScaledBy(n.Dot(plane.across)))
					}
					u, v := seen(fa), seen(fb)
					if off := u.Cross(v).Magnitude() / (u.Magnitude() * v.Magnitude()); !b.Solved() || b.Dof() != 5 || off > 1e-6 {
						t.Errorf("solved %v with %d DOF, faces at %v and %v, sine %g as seen: %s; want solved with 5, parallel",
							b.Solved(), b.Dof(), fa.FaceNormal(), fb.FaceNormal(), off, b.Describe())
					}
				})
			}
		}
	}
}
