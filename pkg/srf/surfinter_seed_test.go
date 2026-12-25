package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestSeedBehindOffPatch asks, of the two points where a cylinder comes
// through the top edge of a flat, whether the one is behind the other for a
// march away from both. It is where the cylinder's side between them is over
// the edge, off the flat. It is not where the flat goes on over the edge:
// the two are then the ends of one curve on both, shorter than the tolerance,
// and a march that set out the wrong way still ends there.
func TestSeedBehindOffPatch(t *testing.T) {
	t.Parallel()
	x, z := geom.Vector{X: 1}, geom.Vector{Z: 1}
	const r = 5.0
	cyl := extrudedCurves(circleCurves(geom.Vector{}, x, z, r), geom.Vector{Y: -3}, geom.Vector{Y: 3}, Tol(0.1, 20))
	var side *SSurface
	for i := range cyl.Surface {
		top := geom.Vector{X: 0.01, Z: math.Sqrt(r*r - 1e-4)}
		if f, ok := RoundFaceOf(&cyl.Surface[i]); ok && !f.IsCone() && !offPatch(&cyl.Surface[i], top, geom.LengthEps) {
			side = &cyl.Surface[i]
		}
	}
	if side == nil {
		t.Fatal("no patch of the cylinder at its top")
	}
	for _, half := range []float64{0.005, 0.02, 0.04} {
		// The cylinder's circle at y = 0 crosses the height h at x = c ± half.
		const c = 0.5
		lo, hi := geom.Vector{X: c - half}, geom.Vector{X: c + half}
		lo.Z, hi.Z = math.Sqrt(r*r-lo.X*lo.X), math.Sqrt(r*r-hi.X*hi.X)
		along := hi.Minus(lo)
		up := geom.Vector{X: -along.Z, Z: along.X}.WithMagnitude(1)
		below := FromPlane(lo.Minus(along.WithMagnitude(1)).Minus(up.ScaledBy(2)), along.WithMagnitude(3), up.ScaledBy(2))
		above := FromPlane(lo.Minus(along.WithMagnitude(1)).Minus(up.ScaledBy(1)), along.WithMagnitude(3), up.ScaledBy(2))
		away := along.WithMagnitude(-1)
		if !below.seedBehind(side, lo, away, hi) {
			t.Errorf("%g apart, the flat ending between them: not behind", 2*half)
		}
		if above.seedBehind(side, lo, away, hi) {
			t.Errorf("%g apart, one curve on the flat: behind", 2*half)
		}
		if below.seedBehind(side, lo, along.WithMagnitude(1), hi) {
			t.Errorf("%g apart, marched towards: behind", 2*half)
		}
	}
}

// TestOffPatchPastPlanesEdge asks for points past the edges of a plane's
// patch, in its plane, off it, and at its corners, on it. A plane's nearest
// point doesn't stop at the patch's edge as a curved patch's does, and every
// point of the plane was on the patch.
func TestOffPatchPastPlanesEdge(t *testing.T) {
	t.Parallel()
	for _, size := range []float64{0.1, 10, 300} {
		patch := FromPlane(geom.Vector{X: 1, Y: 2, Z: 3}, geom.Vector{X: size}, geom.Vector{Y: size / 2, Z: size})
		for _, at := range [][2]float64{{0, 0}, {1, 1}, {0.5, 0}, {0.3, 0.8}} {
			if p := patch.PointAt(at[0], at[1]); offPatch(&patch, p, geom.LengthEps) {
				t.Errorf("size %g: the patch's point at %v is off it", size, at)
			}
		}
		for _, at := range [][2]float64{{0.5, -0.01}, {1.01, 0.5}, {-3, 2}} {
			if p := patch.PointAt(at[0], at[1]); !offPatch(&patch, p, geom.LengthEps) {
				t.Errorf("size %g: the plane's point at %v, past the patch's edge, is on it", size, at)
			}
		}
	}
}
