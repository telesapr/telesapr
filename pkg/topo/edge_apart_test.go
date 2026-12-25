package topo_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// TestLensEdgesApart unites a block with a disc inside its height, the disc
// wider than the block by out: it stands out of each side in a lens as deep
// as that. The lens's flat ends are bounded by the disc's circle and by the
// line across the side, two edges between the same two vertices, nearer each
// other than the hundredth of their length within which two faces' trims are
// one edge. Each has two faces.
func TestLensEdgesApart(t *testing.T) {
	t.Parallel()
	const half = 5.0
	color := core.NewRGBA(100, 100, 100, 255)
	extruded := func(cs []srf.SBezier, z0, z1 float64, tol srf.Tolerance) *srf.SShell {
		sh := &srf.SShell{Tol: tol}
		ls := srf.SBezierLoopSet{Normal: v(0, 0, -1)}
		ls.Outer.Curves = cs
		sh.MakeFromExtrusionOf(&ls, v(0, 0, z0), v(0, 0, z1), color)
		return sh
	}
	for _, out := range []float64{0.00005, 0.0005, 0.005, 0.05} {
		for _, turn := range []float64{0, 20, 35} {
			for _, chord := range []float64{0.1, 0.02} {
				t.Run(fmt.Sprintf("out %g turned %g at %g", out, turn, chord), func(t *testing.T) {
					t.Parallel()
					tol := srf.Tol(chord, 20)
					block := extruded(polygonAt(4, half*math.Sqrt2, 0, 0, 0, math.Pi/4+turn*math.Pi/180), 0, 4, tol)
					disc := extruded(circle(half+out, 0, 0), 1, 3, tol)
					var sh srf.SShell
					sh.MakeFromBoolean(block, disc, srf.SurfaceUnion)
					if sh.BooleanFailed {
						t.Fatal("the union failed")
					}
					tp, err := topo.Build(&sh)
					if err != nil {
						t.Fatal(err)
					}
					if p := tp.Validate(); len(p) > 0 {
						t.Errorf("%d problems, the first: %s", len(p), p[0].Msg)
					}
					if chi := tp.Euler(); chi != 2 {
						t.Errorf("Euler characteristic %d, want 2", chi)
					}
				})
			}
		}
	}
}
