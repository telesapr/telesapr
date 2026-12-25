package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// bevelCone is the ring lathed from the triangle a bevel is cut with: its
// slanted side runs from the radius in at z = 0 out to the radius out at
// z = -deep.
func bevelCone(in, out, deep float64, tol Tolerance) *SShell {
	p := []geom.Vector{{X: in}, {X: out}, {X: out, Z: -deep}}
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: p[0]}
	for i := range p {
		sbls.Outer.Curves = append(sbls.Outer.Curves, SBezierFrom2(p[i], p[(i+1)%3]))
	}
	sh := SShell{Tol: tol}
	sh.MakeFromRevolutionOf(sbls, geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
	return &sh
}

// TestLineAcrossShallowCone crosses a bevel's cone twice with a line level
// with its middle, as a hexagon's top edge does: at every depth from that of
// an ordinary bevel to 0.002 mm, a fiftieth of the chord tolerance, the
// cone's patches give both points. A patch flat within a fifth of the
// tolerance gave one at most (coneHits).
func TestLineAcrossShallowCone(t *testing.T) {
	t.Parallel()
	const in, out = 5.7, 5.7735
	for _, deep := range []float64{0.5, 0.05, 0.02, 0.01, 0.002} {
		sh := bevelCone(in, out, deep, Tol(0.1, 20))
		r := (in + out) / 2
		for _, turn := range []float64{20, 45, 70} {
			// A chord of the circle of radius r, 1 mm to either side.
			s, c := math.Sincos(turn * math.Pi / 180)
			n, d := geom.Vector{X: c, Y: s}, geom.Vector{X: -s, Y: c}
			mid := n.ScaledBy(math.Sqrt(r*r - 1)).Plus(geom.Vector{Z: -deep / 2})
			var got []geom.Vector
			for i := range sh.Surface {
				sf := &sh.Surface[i]
				if f, ok := RoundFaceOf(sf); !ok || !f.IsCone() {
					continue
				}
				var l []SInter
				sf.AllPointsIntersecting(mid.Minus(d.ScaledBy(3)), mid.Plus(d.ScaledBy(3)), &l, true, false, true)
				for _, h := range l {
					got = append(got, h.P)
				}
			}
			for _, side := range []float64{-1, 1} {
				want, near := mid.Plus(d.ScaledBy(side)), 0
				for _, p := range got {
					if p.EqualsTol(want, 1e-5) {
						near++
					}
				}
				if near != 1 {
					t.Errorf("depth %g, turned %g°: %d hits at %v, want 1 (all: %v)", deep, turn, near, want, got)
				}
			}
		}
	}
}
