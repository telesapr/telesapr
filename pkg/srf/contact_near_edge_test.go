package srf

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// boredRod is a rod of radius 5 along z, 10 long, with a bore of radius 3
// along x through it: the bore's cylinder meets the rod's along a curve
// marched in chords, and each of the rod's sides has that curve for an
// edge, as a loft cut leaves a curved face with an edge of chords.
func boredRod(tol Tolerance) *SShell {
	x, y, z := geom.Vector{X: 1}, geom.Vector{Y: 1}, geom.Vector{Z: 1}
	rod := extrudedCurves(circleCurves(geom.Vector{}, x, y, 5), geom.Vector{Z: -5}, geom.Vector{Z: 5}, tol)
	bore := extrudedCurves(circleCurves(geom.Vector{}, y, z, 3), geom.Vector{X: -6}, geom.Vector{X: 6}, tol)
	a := &SShell{Tol: tol}
	a.MakeFromBoolean(rod, bore, SurfaceDiff)
	return a
}

// besideBoreCutter is a cylinder of radius r along x, through the rod,
// whose top lies d over the bore's top: its side meets the rod's along a
// curve that runs within d of the bore's edge over the top, inside the
// rod's side for d > 0 and inside the bore for d < 0.
func besideBoreCutter(r, d float64, tol Tolerance) *SShell {
	y, z := geom.Vector{Y: 1}, geom.Vector{Z: 1}
	return extrudedCurves(circleCurves(geom.Vector{Z: 3 + d - r}, y, z, r), geom.Vector{X: -6}, geom.Vector{X: 6}, tol)
}

// besideBoreVolume is the volume of the bored rod less the cutter, as
// drawn: the rod's chords across y, each 2√(25-y²) long, times the length
// along z that neither the bore nor the cutter takes, summed by Simpson's
// rule over y.
func besideBoreVolume(r, d float64) float64 {
	c := 3 + d - r
	length := func(y float64) float64 {
		type span struct{ lo, hi float64 }
		var cut []span
		if y*y < 9 {
			h := math.Sqrt(9 - y*y)
			cut = append(cut, span{-h, h})
		}
		if y*y < r*r {
			h := math.Sqrt(r*r - y*y)
			cut = append(cut, span{c - h, c + h})
		}
		taken := 0.0
		for i, s := range cut {
			lo, hi := max(s.lo, -5), min(s.hi, 5)
			if hi <= lo {
				continue
			}
			taken += hi - lo
			if i == 1 && len(cut) == 2 {
				o := cut[0]
				if l, h := max(lo, o.lo), min(hi, o.hi); h > l {
					taken -= h - l
				}
			}
		}
		return 2 * math.Sqrt(max(0, 25-y*y)) * (10 - taken)
	}
	const n = 20000
	h := 10.0 / n
	sum := length(-5) + length(5)
	for i := 1; i < n; i++ {
		w := 2.0
		if i%2 == 1 {
			w = 4
		}
		sum += w * length(-5+float64(i)*h)
	}
	return sum * h / 3
}

// crossesBoreAt is the angle in degrees at which the cutter's circle
// crosses the bore's, or 90 where they don't meet.
func crossesBoreAt(r, d float64) float64 {
	dc := math.Abs(3 + d - r)
	cos := (9 + r*r - dc*dc) / (6 * r)
	if cos >= 1 || cos <= -1 {
		return 90
	}
	return math.Acos(cos) * 180 / math.Pi
}

var errBesideEdge = errors.New("cut beside an edge")

// cutBesideBore cuts the cutter of radius r, its top d over the bore's,
// from the bored rod, both turned by turn degrees, and checks the cut is
// made, sound, and of the volume as drawn within the mesh's error. Each
// cut has a rod of its own: a Boolean writes its operands' caches.
func cutBesideBore(r, d, turn float64, tol Tolerance) error {
	a := boredRod(tol)
	if a.BooleanFailed {
		return fmt.Errorf("%w: the bored rod failed", errBesideEdge)
	}
	var out SShell
	out.MakeFromBoolean(nearTurn(a, turn), nearTurn(besideBoreCutter(r, d, tol), turn), SurfaceDiff)
	if out.BooleanFailed {
		return fmt.Errorf("%w: the Boolean failed", errBesideEdge)
	}
	got, sound := soundVolume(&out)
	if !sound {
		return fmt.Errorf("%w: the mesh is open or crosses itself", errBesideEdge)
	}
	// The mesh's chords cut off up to the tolerance from each round face:
	// at most its area, 2π·5·10 for the rod and less for the rest, times
	// the tolerance.
	if want := besideBoreVolume(r, d); math.Abs(got-want) > 2*math.Pi*5*10*tol.ChordTolMm() {
		return fmt.Errorf("%w: volume %g, want %g", errBesideEdge, got, want)
	}
	return nil
}

// TestCutterBesideEdgeSweep is roadmap K3's loft sides within a chord
// tolerance of an edge: a pen cap's loft cut, its side within 0.03 mm of
// the edge an earlier cut left on the cap, failed at a chord tolerance of
// 0.1 mm. Here a cylinder cuts a rod across a bore through it, its top
// above or below the bore's by a fraction of the tolerance, so that its
// side meets the rod's within that of the bore's edge. On 2026-12-06,
// before sideByTrimCurve and the march going on past its start, 28 of the
// 132 cuts failed (8 with the first alone, 20 with the second); now every
// one is made, sound, and of its volume as drawn. A cutter inside the bore
// that crosses it at under 2.5° (8 of the grid's 140) meets it tangent
// rather than beside an edge, and is left out: at 1.8°, a top 0.01 mm
// under the bore's at a tolerance of 0.1 mm, it still fails.
func TestCutterBesideEdgeSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 1, 2, 2.5, 3.5, 4.5),
			sweep.Floats("f", -0.6, -0.3, -0.1, 0.1, 0.3, 0.6, 0.9),
			sweep.Floats("chord", 0.1, 0.05),
			sweep.Floats("turn", 0, 35),
		},
		MaxFailRate: 0,
		Sample:      40,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		chord, r := p.Float("chord"), p.Float("r")
		d := p.Float("f") * chord
		if d < 0 && crossesBoreAt(r, d) < 2.5 {
			return nil
		}
		return cutBesideBore(r, d, p.Float("turn"), Tol(chord, 20))
	}).Require(t)
}

// TestMarchGoesOnPastItsStart cuts the bored rod with a cylinder of radius
// 4.5 whose top lies 0.6 of the tolerance under the bore's: the curve where
// its side meets the rod's crosses the bore's edge inside both patches,
// and the march from that crossing went one way only, leaving the seed at
// the curve's other end alone and the rod's side open. The march now goes
// on from its start the other way (intersectByMarching).
func TestMarchGoesOnPastItsStart(t *testing.T) {
	t.Parallel()
	for _, chord := range []float64{0.1, 0.05} {
		if err := cutBesideBore(4.5, -0.6*chord, 0, Tol(chord, 20)); err != nil {
			t.Errorf("chord %g: %v", chord, err)
		}
	}
}
