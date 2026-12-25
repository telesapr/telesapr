package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestCrossesAtDepth asks whether two balls cross at points of the circle
// they meet in, a ball of 8 mm standing out through the top of one of 50 by
// a depth: they do down to a few LengthEps, however small the circle, and
// under LengthEps they touch.
func TestCrossesAtDepth(t *testing.T) {
	t.Parallel()
	for _, chord := range []float64{0.5, 0.05, 0.005} {
		tol := Tol(chord, 200)
		topPatch := func(sh *SShell) *SSurface {
			for i := range sh.Surface {
				var uv geom.Point2d
				s := &sh.Surface[i]
				s.ClosestPointTo(geom.Vector{Z: 10}, &uv, true)
				if q := s.PointAtUv(uv); math.Hypot(q.X, q.Y) < 1e-3 {
					return s
				}
			}
			t.Fatal("no patch at the top")
			return nil
		}
		for depth, want := range map[float64]bool{
			0.5: true, 1e-2: true, 1e-3: true, 1e-4: true, 1e-5: true, 3e-6: true, 3e-7: false, 1e-8: false,
		} {
			t.Run(fmt.Sprintf("chord %g depth %g", chord, depth), func(t *testing.T) {
				t.Parallel()
				large := topPatch(patchUpSphere(50, geom.Vector{Z: -50}, tol))
				small := topPatch(patchUpSphere(8, geom.Vector{Z: -8 + depth}, tol))
				z := ((2500-64)/(42+depth) - 58 + depth) / 2
				r := math.Sqrt(-z * (z + 100))
				for _, turn := range []float64{0, 0.7, 2, 4} {
					p := geom.Vector{X: r * math.Cos(turn), Y: r * math.Sin(turn), Z: z}
					if got := large.crossesAt(small, p); got != want {
						t.Errorf("at %g: crosses %v, want %v", turn, got, want)
					}
					if got := small.crossesAt(large, p); got != want {
						t.Errorf("at %g, the other way about: crosses %v, want %v", turn, got, want)
					}
				}
			})
		}
	}
}
