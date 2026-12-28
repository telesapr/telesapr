package srf

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// curvedPatches are a quarter of a cylinder, a cubic's extrusion and a
// cubic turned a quarter round an axis.
func curvedPatches() []SSurface {
	k := math.Cos(math.Pi / 4)
	quarter := SBezier{Degree: 2,
		Ctrl:   [MaxDegree + 1]geom.Vector{{X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Weight: [MaxDegree + 1]float64{1, k, 1}}
	cubic := SBezier{Degree: 3,
		Ctrl:   [MaxDegree + 1]geom.Vector{{}, {X: 1, Y: 2}, {X: 2, Y: -1}, {X: 3, Z: 1}},
		Weight: [MaxDegree + 1]float64{1, 1, 1, 1}}
	return []SSurface{
		FromExtrusionOf(&quarter, geom.Vector{}, geom.Vector{Z: 2}),
		FromExtrusionOf(&cubic, geom.Vector{}, geom.Vector{Y: 1, Z: 3}),
		FromRevolutionOf(&cubic, geom.Vector{}, geom.Vector{X: 1}, 0, math.Pi/2, 0, 0),
	}
}

// TestFarFromPatch gives points on and round curved patches to farFrom:
// none on a patch or within the tolerance of it is far, a point it calls
// far is further off than the tolerance by the nearest point found, and
// most points well outside are called far.
func TestFarFromPatch(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(5, 6))
	for i, s := range curvedPatches() {
		for range 2000 {
			on := s.PointAt(rng.Float64(), rng.Float64())
			for _, tol := range []float64{geom.LengthEps, splitEndTol, 0.1} {
				off := geom.Vector{X: rng.Float64() - 0.5, Y: rng.Float64() - 0.5, Z: rng.Float64() - 0.5}.WithMagnitude(tol)
				if s.farFrom(on, tol) || s.farFrom(on.Plus(off), tol) {
					t.Fatalf("patch %d: a point within %g of %v is far", i, tol, on)
				}
			}
		}
		far := 0
		for range 500 {
			p := geom.Vector{X: rng.Float64()*20 - 10, Y: rng.Float64()*20 - 10, Z: rng.Float64()*20 - 10}
			if !s.farFrom(p, geom.LengthEps) {
				continue
			}
			far++
			var uv geom.Point2d
			s.ClosestPointTo(p, &uv, true)
			if d := s.PointAtUv(uv).Minus(p).Magnitude(); d <= geom.LengthEps {
				t.Fatalf("patch %d: %v is far, and %g off", i, p, d)
			}
		}
		if far < 400 {
			t.Errorf("patch %d: only %d of 500 points in a box of 20 are far", i, far)
		}
	}
}

// TestFarFromSaysNothing asks farFrom of patches a point outside whose
// box may be on: a plane, whose nearest point doesn't stop at the patch's
// edge, and a patch with a weight that isn't above zero.
func TestFarFromSaysNothing(t *testing.T) {
	t.Parallel()
	p := geom.Vector{X: 100, Y: 100}
	plane := FromPlane(geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1})
	if plane.farFrom(p, geom.LengthEps) {
		t.Error("a point of the plane past its patch's edge is far")
	}
	if !onSurface(&plane, p) {
		t.Error("a point of the plane past its patch's edge is not on it")
	}
	s := curvedPatches()[0]
	if !s.farFrom(p, geom.LengthEps) {
		t.Error("a point far from a cylinder's patch isn't")
	}
	s.Weight[1][0] = 0
	if s.farFrom(p, geom.LengthEps) {
		t.Error("a patch with a weight of zero is held to its box")
	}
}

// TestApartHasGrid takes copies of surfaces apart to project on: a curved
// one has a grid of its own to start from, a plane none, and the surface
// it was taken from is left as it was.
func TestApartHasGrid(t *testing.T) {
	t.Parallel()
	for i, s := range curvedPatches() {
		a, b := s.apart(), s.apart()
		if a.guessPoints() == nil {
			t.Errorf("patch %d: no grid", i)
		}
		if a.guess == b.guess || s.guess != nil {
			t.Errorf("patch %d: the copies share a grid, or gave it to the patch", i)
		}
	}
	plane := FromPlane(geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1})
	if plane.apart().guess != nil {
		t.Error("a plane has a grid")
	}
}
