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

var (
	errBesideEdge = errors.New("cut beside an edge")
	// errRefused is a Boolean that says it failed, where a solid made
	// wrong says nothing.
	errRefused = errors.New("the Boolean failed")
)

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
		return fmt.Errorf("%w: %w", errBesideEdge, errRefused)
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
// 132 cuts failed (8 with the first alone, 20 with the second). A cutter
// inside the bore that crosses it at under 2.5° (8 of the grid's 140, the
// least at 1.25°) was left out then, 2 of them failing: a crossing that
// grazing was refined onto its mirror image past the chord's end
// (surfinter_graze_seed.go). Now all 140 are made, sound, and of their
// volume as drawn.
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
		chord := p.Float("chord")
		return cutBesideBore(p.Float("r"), p.Float("f")*chord, p.Float("turn"), Tol(chord, 20))
	}).Require(t)
}

// TestCutterCrossingBoreGrazing cuts the bored rod with a cylinder of
// radius 3.5 whose top lies 0.01 mm under the bore's, at 0.1 mm: its
// circle crosses the bore's at 1.8°, a little either side of the top.
// The rod's trim along the bore, its chord across the crossing hitting
// the cutter near the chord's end, had the hit refined onto the crossing
// on the far side of the top, off the patch: the seed of the curve where
// the cutter meets the rod's side was dropped, and so was the split of
// the bore's edge there, and the line where the cutter meets the bore;
// the rod's and the cutter's sides were left open. Where the refinement
// runs off, the crossing is bisected along the curve now
// (crossingAlongTrim, bisectCrossing).
func TestCutterCrossingBoreGrazing(t *testing.T) {
	t.Parallel()
	for _, turn := range []float64{0, 35} {
		if err := cutBesideBore(3.5, -0.01, turn, Tol(0.1, 20)); err != nil {
			t.Errorf("turned %g°: %v", turn, err)
		}
	}
}

// TestCutterNearlyTangentSweep cuts the bored rod with cylinders whose
// circles cross the bore's at under a degree, or whose tops lie over the
// bore's by a two-hundredth to a tenth of the tolerance. At the tolerance
// asked for most of these Booleans fail: the sides of the line where the
// cutter meets the bore are told by chords a tolerance long across it on
// each face, which turn off the face by its curvature, a step of 0.1 mm on
// a radius of 3 by about 1°. Crossed at less, both sides read as one, and
// the line is dropped from both faces' outlines. Made again at half the
// tolerance or a quarter (retryOpen) the chords tell them. Telling them by
// the tangent instead was tried and not kept (doc/dev-notes/k3-fuse-spike.md,
// "A cutter crossing a bore at a grazing angle").
func TestCutterNearlyTangentSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 0.8, 1.5, 2.5, 2.8, 3.2, 3.5, 4.5),
			sweep.Floats("d", -0.01, -0.005, -0.001, -0.0005, 0.0005, 0.001, 0.005),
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

// TestCutterNearlyTangentRefused cuts the bored rod with a cylinder whose
// circle crosses the bore's at so small an angle, a third of a degree at a
// tolerance of 0.1 mm, that a quarter of the tolerance doesn't tell the
// sides of their line either: the Boolean says it failed, rather than
// making a solid that is wrong.
func TestCutterNearlyTangentRefused(t *testing.T) {
	t.Parallel()
	const r, d = 3.1, -0.0005
	if a := crossesBoreAt(r, d); a >= 1 {
		t.Fatalf("r %g, top %g: crosses at %.2f°, not under 1°", r, d, a)
	}
	if err := cutBesideBore(r, d, 0, Tol(0.1, 20)); !errors.Is(err, errRefused) {
		t.Errorf("r %g, top %g: %v, want the Boolean refused", r, d, err)
	}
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

// crossHoledTube is a tube along y, 20 long, of radius 8 with a bore of
// radius 5, less a hole of radius h along z through both its walls: the
// hole's cylinder meets the bore's and the tube's along curves marched in
// chords, the edges an earlier cut leaves on a curved face.
func crossHoledTube(h float64, tol Tolerance) *SShell {
	x, y, z := geom.Vector{X: 1}, geom.Vector{Y: 1}, geom.Vector{Z: 1}
	rod := extrudedCurves(circleCurves(geom.Vector{}, z, x, 8), geom.Vector{Y: -10}, geom.Vector{Y: 10}, tol)
	bore := extrudedCurves(circleCurves(geom.Vector{}, z, x, 5), geom.Vector{Y: -11}, geom.Vector{Y: 11}, tol)
	tube := &SShell{Tol: tol}
	tube.MakeFromBoolean(rod, bore, SurfaceDiff)
	hole := extrudedCurves(circleCurves(geom.Vector{}, x, y, h), geom.Vector{Z: -9}, geom.Vector{Z: 9}, tol)
	out := &SShell{Tol: tol}
	out.MakeFromBoolean(tube, hole, SurfaceDiff)
	return out
}

// endAcrossHoleVolume is the volume of the cross-holed tube up to y = c:
// the tube's, less the hole's in its walls, its chords across x each
// 2(√(64-x²) - √(25-x²)) thick, times their length along y below c,
// summed by Simpson's rule over x.
func endAcrossHoleVolume(h, c float64) float64 {
	length := func(x float64) float64 {
		hy := math.Sqrt(max(0, h*h-x*x))
		if lo, hi := -hy, min(c, hy); hi > lo {
			return (hi - lo) * 2 * (math.Sqrt(64-x*x) - math.Sqrt(25-x*x))
		}
		return 0
	}
	const n = 4000
	dx := 2 * h / n
	sum := length(-h) + length(h)
	for i := 1; i < n; i++ {
		w := 2.0
		if i%2 == 1 {
			w = 4
		}
		sum += w * length(-h+float64(i)*dx)
	}
	return math.Pi*(64-25)*(c+10) - sum*dx/3
}

// cutEndAcrossHole cuts the cross-holed tube off at y = c, both turned by
// turn degrees, and checks the cut is made, sound, and of the volume as
// drawn within the mesh's error.
func cutEndAcrossHole(h, c, turn float64, tol Tolerance) error {
	a := crossHoledTube(h, tol)
	if a.BooleanFailed {
		return fmt.Errorf("%w: the cross-holed tube failed", errBesideEdge)
	}
	cut := extrudedBox(geom.Vector{X: -9, Y: c, Z: -9}, geom.Vector{X: 9, Y: 12, Z: 9}, tol)
	var out SShell
	out.MakeFromBoolean(nearTurn(a, turn), nearTurn(cut, turn), SurfaceDiff)
	if out.BooleanFailed {
		return fmt.Errorf("%w: the Boolean failed", errBesideEdge)
	}
	got, sound := soundVolume(&out)
	if !sound {
		return fmt.Errorf("%w: the mesh is open or crosses itself", errBesideEdge)
	}
	// The mesh's chords cut off up to the tolerance from each round face:
	// at most the tube's and the bore's area, 2π(8+5)·20, times it.
	if want := endAcrossHoleVolume(h, c); math.Abs(got-want) > 2*math.Pi*13*20*tol.ChordTolMm() {
		return fmt.Errorf("%w: volume %g, want %g", errBesideEdge, got, want)
	}
	return nil
}

// TestEndCircleAcrossEdgeSweep is roadmap K3's circle across an earlier
// cut's edge: a pen cap's slot, its end plane meeting the cap's bore in a
// circle that crosses the edge an earlier gully's side left on the bore,
// failed at a chord tolerance of 0.02 mm. The circle's chord across that
// edge, inside the bore by its sag, crossed the gully's side off its face,
// and the BSP of the edge's chords put the hit further off than the
// tolerance: the circle was not split at the edge, and the end plane's
// outline stayed open. Here a tube with a hole across it is cut off by a
// plane through the hole, whose circles on the bore and the tube cross
// the hole's edges. On 2026-12-06, before splitByTrimCurve, 28 of the 336
// cuts failed; now every one is made, sound, and of its volume as drawn.
func TestEndCircleAcrossEdgeSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("h", 1.5, 3, 4.5),
			sweep.Floats("f", -0.97, -0.9, -0.8, -0.65, -0.5, -0.33, -0.15, 0.05, 0.2, 0.4, 0.55, 0.7, 0.85, 0.95),
			sweep.Floats("chord", 0.1, 0.05, 0.02, 0.01),
			sweep.Floats("turn", 0, 35),
		},
		MaxFailRate: 0,
		Sample:      60,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		h := p.Float("h")
		return cutEndAcrossHole(h, p.Float("f")*h, p.Float("turn"), Tol(p.Float("chord"), 20))
	}).Require(t)
}

// TestEndCircleSplitAtCurvedEdge cuts the tube with a hole of radius 4.5
// across it off 0.9 mm past the hole's middle, at every tolerance the
// sweep has: each failed before splitByTrimCurve, the circles on the
// bore and the tube not split where they cross the hole's edges.
func TestEndCircleSplitAtCurvedEdge(t *testing.T) {
	t.Parallel()
	for _, chord := range []float64{0.1, 0.05, 0.02, 0.01} {
		if err := cutEndAcrossHole(4.5, 0.9, 0, Tol(chord, 20)); err != nil {
			t.Errorf("chord %g: %v", chord, err)
		}
	}
}
