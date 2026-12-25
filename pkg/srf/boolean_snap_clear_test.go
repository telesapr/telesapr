package srf

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// TestCutterNearTwoFaces cuts the bored rod with a cylinder as wide as the
// bore's top is from the rod's end, or a hair more or less: its top lies d
// over the bore's and its foot d over the end, or as far through it. Moved
// to touch the end (snapTangent), it left a wall of no thickness there, and
// a mesh that crossed itself in 8 places, in every cut with |d| up to a
// tenth of the chord tolerance; nothing said so. They are made as drawn.
func TestCutterNearTwoFaces(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 3.999, 4, 4.002),
			sweep.Floats("d", -0.05, -0.01, -0.005, -0.001, -0.0005, -0.0001, 0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05),
			sweep.Floats("chord", 0.1, 0.05, 0.02),
			sweep.Floats("turn", 0, 35),
		},
		MaxFailRate: 0,
		Sample:      40,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		return cutBesideBore(p.Float("r"), p.Float("d"), p.Float("turn"), Tol(p.Float("chord"), 20))
	}).Require(t)
}

// standingCylinder is a cylinder of radius r along z about (x, y), from z0
// to z1.
func standingCylinder(x, y, r, z0, z1 float64, tol Tolerance) *SShell {
	c := circleCurves(geom.Vector{X: x, Y: y}, geom.Vector{X: 1}, geom.Vector{Y: 1}, r)
	return extrudedCurves(c, geom.Vector{Z: z0}, geom.Vector{Z: z1}, tol)
}

// segmentArea is the area of a circle of radius r on the far side of a line
// h inside its rim, none where h is not positive.
func segmentArea(r, h float64) float64 {
	if h <= 0 {
		return 0
	}
	return r*r*math.Acos(1-h/r) - (r-h)*math.Sqrt(h*(2*r-h))
}

// TestHoleBesideFace cuts a hole into a block, 7 deep or right through, d
// from one of its sides, or out through it: moved to touch the side, the hole
// left a wall of no thickness on a line. Beside a hole 7 deep the mesh crossed
// itself there; beside one right through it followed the line and crossed
// nothing, and four triangles met along it.
func TestHoleBesideFace(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 0.7, 2, 4.5),
			sweep.Floats("d", -0.01, -0.002, -0.0005, 0.0001, 0.0005, 0.002, 0.01),
			sweep.Floats("floor", -6, -2),
			sweep.Floats("chord", 0.1, 0.05, 0.02),
			sweep.Floats("turn", 0, 35),
		},
		MaxFailRate: 0,
		Sample:      60,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		r, d, turn, tol := p.Float("r"), p.Float("d"), p.Float("turn"), Tol(p.Float("chord"), 20)
		deep := 5 - max(p.Float("floor"), -5)
		block := extrudedBox(geom.Vector{X: -5, Y: -5, Z: -5}, geom.Vector{X: 5, Y: 5, Z: 5}, tol)
		hole := standingCylinder(5-d-r, 0.3, r, p.Float("floor"), 6, tol)
		var out SShell
		out.MakeFromBoolean(nearTurn(block, turn), nearTurn(hole, turn), SurfaceDiff)
		if out.BooleanFailed {
			return errRefused
		}
		got, sound := soundVolume(&out)
		if !sound {
			return errUnsound(false)
		}
		if touchAlongEdge(out.TriangulateBySurface()) {
			return errors.New("the block touches itself along a line")
		}
		if want := 1000 - deep*(math.Pi*r*r-segmentArea(r, -d)); math.Abs(got-want) > 2*math.Pi*r*deep*tol.ChordTolMm() {
			return fmt.Errorf("volume %g, want %g", got, want)
		}
		return nil
	}).Require(t)
}

// TestRodOnPlateUnited unites a rod with the plate it lies along. Sunk into
// it by less than a tenth of the chord tolerance, the two are one solid, as
// drawn, and not two that touch along a line; standing off it as little,
// they are left touching, for a check to say so.
func TestRodOnPlateUnited(t *testing.T) {
	t.Parallel()
	for _, chord := range []float64{0.1, 0.05} {
		tol := Tol(chord, 20)
		united := func(d float64) *SShell {
			plate := extrudedBox(geom.Vector{X: -5, Y: -5, Z: -5}, geom.Vector{X: 5, Y: 0, Z: 5}, tol)
			var out SShell
			out.MakeFromBoolean(plate, standingCylinder(0.3, 2+d, 2, -4, 4, tol), SurfaceUnion)
			return &out
		}
		for _, d := range []float64{-0.004, -0.001} {
			s := united(d)
			got, sound := soundVolume(s)
			if s.BooleanFailed || !sound || len(s.Pieces()) != 1 {
				t.Errorf("chord %g, sunk %g: failed %v, sound %v, %d pieces", chord, -d, s.BooleanFailed, sound, len(s.Pieces()))
			}
			if want := 500 + 32*math.Pi - 8*segmentArea(2, -d); math.Abs(got-want) > 2*math.Pi*2*8*chord {
				t.Errorf("chord %g, sunk %g: volume %g, want %g", chord, -d, got, want)
			}
		}
		if _, sound := soundVolume(united(0.001)); sound {
			t.Errorf("chord %g: a rod a hair off its plate is united with nothing said", chord)
		}
	}
}
