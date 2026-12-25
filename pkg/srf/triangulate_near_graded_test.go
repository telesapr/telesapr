package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// TestHoleBesideRodSide drills a rod of radius 5 along its axis, a wall of
// 0.0001 mm and up left between the hole's side and the rod's: the two are
// nearest along a line, where the rod's chords sag through the hole's.
// Meshed as finely all over as the wall asks, 118 of 1350 such rods had
// meshes that crossed and up to 20,000 triangles; meshed by the gap at each
// point (nearMesh.grade) one does, whose hole's rim the Boolean joins to the
// rod's where a seam of both is nearest (left out here, at an angle of 0).
func TestHoleBesideRodSide(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 1, 2.3, 3, 4, 4.6),
			sweep.Floats("wall", 0.0001, 0.0002, 0.0005, 0.001, 0.005, 0.05),
			sweep.Floats("angle", 0.2, 0.7, 1.1, 1.5),
			sweep.Floats("floor", -6, -2),
			sweep.Floats("chord", 0.1, 0.05, 0.02),
		},
		MaxFailRate: 0,
		Sample:      60,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		r, wall, floor, chord := p.Float("r"), p.Float("wall"), p.Float("floor"), p.Float("chord")
		sin, cos := math.Sincos(p.Float("angle"))
		tol := Tol(chord, 20)
		e := 5 - r - wall
		var s SShell
		s.MakeFromBoolean(standingCylinder(0, 0, 5, -5, 5, tol), standingCylinder(e*cos, e*sin, r, floor, 6, tol), SurfaceDiff)
		if s.BooleanFailed {
			return errRefused
		}
		ms := s.TriangulateBySurface()
		if !meshesClose(ms) {
			return errUnsound(false)
		}
		volume := 0.0
		for i := range ms {
			volume += ms[i].CalculateVolume()
			if far, _ := s.Surface[i].apart().meshStray(&ms[i]); far > 2*chord {
				return fmt.Errorf("face %d's mesh lies %g off it", i, far)
			}
		}
		deep := 5 - max(floor, -5)
		// Of what each round face's chords cut off, the hole's is added.
		if want := math.Pi * (250 - r*r*deep); math.Abs(volume-want) > 2*math.Pi*5*10*chord {
			return fmt.Errorf("volume %g, want %g", volume, want)
		}
		return nil
	}).Require(t)
}

// TestGradedMeshFewTriangles: the mesh of a wall of 0.0001 mm takes hundreds
// of triangles by the gap, and is given up where two faces are as near all
// over, or cut through each other.
func TestGradedMeshFewTriangles(t *testing.T) {
	t.Parallel()
	grade := func(s *SShell) (int, bool) {
		ms, strays := s.triangulateEach()
		surfs := make([]*SSurface, len(s.Surface))
		for i := range s.Surface {
			surfs[i] = &s.Surface[i]
		}
		n := newNearMesh(s, ms, strays, surfs)
		ok := n.grade()
		k := 0
		for i := range n.ms {
			k += len(n.ms[i].Triangles)
		}
		return k, ok
	}
	tol := Tol(0.05, 20)
	sin, cos := math.Sincos(0.7)
	var s SShell
	s.MakeFromBoolean(standingCylinder(0, 0, 5, -5, 5, tol), standingCylinder(1.9999*cos, 1.9999*sin, 3, -6, 6, tol), SurfaceDiff)
	if k, ok := grade(&s); !ok || k > 2000 {
		t.Errorf("a wall of 0.0001: %d triangles, clear %v", k, ok)
	}
	a, b, _ := betweenPair("ball", 0.03, Tol(0.1, 20))
	if _, ok := grade(asDrawn(nearTurn(a, 35), nearTurn(b, 35), SurfaceUnion)); ok {
		t.Error("a ball sunk into a plate, the circle they cross in missed, is said to be clear")
	}
}
