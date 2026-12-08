package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// TestPlaneThroughConeAxis cuts a lathed cone by a block whose side
// runs down its axis, above z = 4: half of its tip taken away. The side
// meets the cone along two generators, either side of the axis, which
// the Boolean's trims must be: lines from the apex whose every point
// lies on the generator within LengthEps. Until 2026-11-29 it was marched, a cubic
// 0.7 mm off the line at its middle, and the cone's face read back from
// a STEP file as a mesh had 2% more area than the solid's
// (intersectPlaneThroughConeAxis), and at 25° to 40° the Boolean was
// unsound. A line's end at the apex is laid out along the patch's
// folded side by the other end (poleSides.mend): the closest point
// there was a corner, the line's middle in the parameters off it on the
// cone, and with exact lines the side at 5° to 10° from a quarter line
// was unsound. Past 270° (the removed half over the lathe's start) it
// was unsound until 2026-12-08: the patch from 0° to 90°, wholly under
// the block above its foot, kept its whole outline there, classified by
// its folded side over the apex, a point on the block's side
// (middleOffPoles).
func TestPlaneThroughConeAxis(t *testing.T) {
	t.Parallel()
	tol := Tol(0.05, 64)
	const r, h, z0 = 10.0, 12.0, 4.0
	rz := r * (h - z0) / h
	want := math.Pi*r*r*h/3 - math.Pi*rz*rz*(h-z0)/3/2
	apex := geom.Vector{Z: h}
	for _, deg := range []float64{5, 30, 90, 135, 200, 250, 275, 300, 315, 330, 355} {
		t.Run(fmt.Sprint(deg), func(t *testing.T) {
			t.Parallel()
			s, c := math.Sincos(deg * math.Pi / 180)
			d, n := geom.Vector{X: 20 * c, Y: 20 * s}, geom.Vector{X: -20 * s, Y: 20 * c}
			block := &SShell{Tol: tol}
			block.MakePrism([]geom.Vector{d.ScaledBy(-1), d, d.Plus(n), d.ScaledBy(-1).Plus(n)},
				geom.Vector{Z: z0}, geom.Vector{Z: 20}, core.RGBA{})
			// A cone of its own: the Boolean writes its operands'
			// closest-point caches, and cases sharing one, side by side,
			// came out unsound now and then.
			cone := lathedCone(r, h, tol)
			out := SShell{Tol: tol}
			out.MakeFromBoolean(cone, block, SurfaceDiff)
			v, sound := soundVolume(&out)
			if out.BooleanFailed || !sound {
				t.Fatalf("failed %v, sound %v", out.BooleanFailed, sound)
			}
			if math.Abs(v-want) > 5e-3*want {
				t.Errorf("volume %.4f, want %.4f", v, want)
			}
			// The generators in the side's plane, either side of the axis,
			// from the apex down to the cone's base: the half cone left
			// above z0 is bounded by both.
			norm := n.WithMagnitude(1)
			found := 0
			for i := range out.Curve {
				sc := &out.Curve[i]
				inPlane, above := true, false
				for _, p := range sc.Points {
					if math.Abs(p.P.Dot(norm)) > 1e-6 {
						inPlane = false
					}
					if p.P.Z > z0+1e-6 {
						above = true
					}
				}
				if !inPlane || !above {
					continue
				}
				// The side's curves in its plane above the foot.
				if !sc.IsExact || sc.Exact.Degree != 1 {
					t.Errorf("curve %d in the side's plane is not a line: exact %v, degree %d", i, sc.IsExact, sc.Exact.Degree)
					continue
				}
				far := sc.Exact.Start()
				if far.Minus(apex).Magnitude() < sc.Exact.Finish().Minus(apex).Magnitude() {
					far = sc.Exact.Finish()
				}
				gen := far.Minus(apex).WithMagnitude(1)
				if math.Abs(gen.Z+h/math.Hypot(r, h)) > 1e-9 {
					t.Errorf("curve %d: %v along no generator", i, gen)
					continue
				}
				for _, p := range append([]geom.Vector{sc.Exact.Start(), sc.Exact.Finish()}, pointsOf(sc)...) {
					q := p.Minus(apex)
					if off := q.Minus(gen.ScaledBy(q.Dot(gen))).Magnitude(); off > lengthEps {
						t.Errorf("curve %d: point %v %.3g off the generator", i, p, off)
						break
					}
				}
				found++
			}
			if found < 2 {
				t.Errorf("%d curves along the generators, want both", found)
			}
		})
	}
}

// pointsOf is the curve's points along it.
func pointsOf(sc *SCurve) []geom.Vector {
	ps := make([]geom.Vector, len(sc.Points))
	for i, p := range sc.Points {
		ps[i] = p.P
	}
	return ps
}
