package export

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/persist/step"
	"github.com/telesapr/telesapr/pkg/srf"
)

// ringShell is the ring of minor radius r about a circle of radius big
// round c, its axis along Z.
func ringShell(c geom.Vector, big, r float64, tol srf.Tolerance) *srf.SShell {
	x, z := geom.Vector{X: 1}, geom.Vector{Z: 1}
	at := c.Plus(x.ScaledBy(big))
	var loop srf.SBezierLoop
	for _, q := range [][2]geom.Vector{{x, z}, {z, x.ScaledBy(-1)}, {x.ScaledBy(-1), z.ScaledBy(-1)}, {z.ScaledBy(-1), x}} {
		loop.Curves = append(loop.Curves, quarterArc(at, q[0], q[1], r))
	}
	sbls := &srf.SBezierLoopSet{Outer: loop, Normal: geom.Vector{Y: 1}, Point: at}
	sh := &srf.SShell{Tol: tol}
	sh.MakeFromRevolutionOf(sbls, c, z, core.NewRGBA(100, 100, 100, 255), nil)
	return sh
}

// TestStepTwoColours: two blocks of different colours, united flush, are
// one solid, though the faces that go on over the seam stay two and the
// face they met at is gone. With a ring's groove cut across the seam
// before they were united, the seam runs along a curve that has no exact
// form either.
func TestStepTwoColours(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.05, 64)
	for name, groove := range map[string]bool{"plain": false, "groove": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			halves := [2]*srf.SShell{
				boxShell(geom.Vector{}, geom.Vector{X: 30, Y: 40, Z: 20}, tol),
				boxShell(geom.Vector{X: 30}, geom.Vector{X: 60, Y: 40, Z: 20}, tol),
			}
			for i, h := range halves {
				if groove {
					cut := &srf.SShell{Tol: tol}
					cut.MakeFromDifferenceOf(h, ringShell(geom.Vector{X: 25, Y: 20, Z: 20}, 12, 4, tol))
					halves[i] = cut
				}
				for k := range halves[i].Surface {
					halves[i].Surface[k].Color = core.NewRGBA(uint8(200*i), 0, 200, 255)
				}
			}
			both := srf.SShell{Tol: tol}
			both.MakeFromUnionOf(halves[0], halves[1])
			var m srf.SMesh
			both.TriangulateInto(&m)
			want := m.CalculateVolume()
			if exact := 48000 - map[bool]float64{true: math.Pi * 16 * math.Pi * 12}[groove]; both.BooleanFailed || math.Abs(want-exact) > 0.002*exact {
				t.Fatalf("the solid: volume %g, want %g, failed %v", want, exact, both.BooleanFailed)
			}
			if n := len(both.Pieces()); n != 1 {
				t.Errorf("%d pieces of one solid", n)
			}

			out := stepOf(t, both)
			if n := strings.Count(out, "=MANIFOLD_SOLID_BREP("); n != 1 {
				t.Errorf("%d bodies in the file, want 1", n)
			}
			res, err := step.Read([]byte(out), step.Options{ChordTolPct: 0.05})
			if err != nil {
				t.Fatal(err)
			}
			if p := res.Report.Problem(); p != "" {
				t.Errorf("read back: %s", p)
			}
			r := check.Solid(nil, &res.Mesh)
			if r.NakedEdges != 0 || math.Abs(r.Volume-want) > 2e-3*want {
				t.Errorf("read back: volume %.4f, want %.4f; %d naked edges", r.Volume, want, r.NakedEdges)
			}
		})
	}
}
