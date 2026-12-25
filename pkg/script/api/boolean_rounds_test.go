package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Booleans of round shapes whose vertices and edges lie nearer each other
// than any chord keeps apart, and further than two points may lie and be
// one. Each was found failing (roadmap K3); a test that names an issue of
// SolveSpace's tracker draws the fault of the model in it, not the model.

// soundOfVolume checks g's solid at each of the chord tolerances, in
// percent: sound, and its volume want, less up to the fraction rel of it
// for each percent of the tolerance, which chords inside a round lose.
func soundOfVolume(t *testing.T, d *Doc, g Group, want, rel float64, chords ...float64) {
	t.Helper()
	for _, chord := range chords {
		d.Edit.SetChordTolerance(chord)
		r := g.Analyze().Check()
		if p := g.Problem(); p != "" || !r.Sound() {
			t.Errorf("at %g%%: %s %s", chord, p, r.Summary())
			continue
		}
		if r.Volume > 1.0001*want || r.Volume < (0.999-rel*chord)*want {
			t.Errorf("at %g%%: volume %g, want %g", chord, r.Volume, want)
		}
	}
}

// TestCylinderSplitDownItsAxis cuts a cylinder from its top along a
// profile across it, as wide as leaves the cut's sides just inside the
// cylinder (issue 1608 of SolveSpace's tracker). The cut's ends lie a hair
// inside too, and the line one meets the side in ends 2e-5 mm from the
// other's corner, which fuseVertices takes it to: the middle of its chord
// was then off the cylinder by just more than two points may lie apart,
// and was cast as an edge inside the cylinder, not on it. The faces were
// open there at every tolerance.
func TestCylinderSplitDownItsAxis(t *testing.T) {
	t.Parallel()
	for _, short := range sweep.Pick([]float64{2e-6, 1e-6, 5e-6, 2e-5, 1e-4}, 2) {
		for _, w := range sweep.Pick([]float64{0.5, 0.3, 1}, 2) {
			t.Run(fmt.Sprintf("short %g wide %g", short, w), func(t *testing.T) {
				t.Parallel()
				d := New()
				d.Features.SketchIn(d.Workplane("XY"), "")
				d.Sketch.Circle(V(0, 0, 0), 5)
				d.Features.Extrude(10, "")
				d.Features.SketchIn(d.Workplane("ZX"), "")
				d.Sketch.Polyline(false, V(-2-w, 0, 7), V(-2-w, 0, 15), V(2+w, 0, 15), V(2+w, 0, 7))
				d.Sketch.Arc(V(w, 0, 7), V(2+w, 0, 7), V(w, 0, 5))
				d.Sketch.Line(V(w, 0, 5), V(-w, 0, 5))
				d.Sketch.Arc(V(-w, 0, 7), V(-w, 0, 5), V(-2-w, 0, 7))
				g := d.Features.Extrude(2*(math.Sqrt(25-w*w)-short), "")
				g.SetTwoSided(true)
				g.SetCombine(Difference)
				soundAtChords(t, d, g, 0.035, 1, 0.5, 0.2, 0.1, 0.05)
			})
		}
	}
}

// TestCutterRimBesideSlotRim cuts a slot across a bar with a rounded end,
// and turns a cylinder in it a little inside the round, as deep as the
// slot is wide (issue 1281 of SolveSpace's tracker, its first model): the
// cylinder's rims lie on the slot's sides and cross the sides' own rims at
// a few degrees. Beside the crossing a chord of the cylinder's rim lay
// between the side's rim and its chord, and was put outside the side: at
// 0.25 to 0.08% the model's faces were left open, and at 1 and 0.5% the
// crescent between the two rims was lost without a word. These are open at
// most of the tolerances without the curve's say (sideByTrimCurve).
func TestCutterRimBesideSlotRim(t *testing.T) {
	t.Parallel()
	for _, in := range sweep.Pick([]float64{0.4, 0.45}, 2) {
		for _, r := range sweep.Pick([]float64{7.6, 7.63}, 2) {
			t.Run(fmt.Sprintf("in %g radius %g", in, r), func(t *testing.T) {
				t.Parallel()
				d := New()
				g := slottedBar(d, in, r)
				soundAtChords(t, d, g, 0.018, 0.5, 0.25, 0.15, 0.1, 0.08, 0.05)
			})
		}
	}
}

// TestCutterBreaksOutOfSlotSide is the bar of TestCutterRimBesideSlotRim
// with a cylinder that stands out of the bar's flat sides by 0.007 to
// 0.08 mm. It goes back into the bar through the round beside the flat, a
// little past where the two meet, and its rim's chord there passed below
// both: the rim was split on the flat's plane and not on the round, and the
// Boolean failed (crossingsPastChord). At 0.02 mm none was made from 1 to
// 0.15%.
func TestCutterBreaksOutOfSlotSide(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("in", 0.2, 0.35, 0.4, 0.45, 0.8, 1.5),
			sweep.Floats("radius", 7.507, 7.51, 7.52, 7.525, 7.53, 7.55, 7.58),
			sweep.Floats("chord", 2, 1, 0.7, 0.5, 0.25, 0.15, 0.1, 0.05),
		},
		Sample:   60,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		in, r, chord := p.Float("in"), p.Float("radius"), p.Float("chord")
		d := New()
		d.Edit.SetChordTolerance(chord)
		g := slottedBar(d, in, r)
		// The bar's section is 15 high, flat to 23 and rounded to 30, and
		// the slot is 3.4 of its 12.
		const n = 20000
		var bar, cut float64
		for i := range n {
			z := -7.5 + 15*(float64(i)+0.5)/n
			dz := max(0, math.Abs(z)-0.5)
			end := 23 + math.Sqrt(49-dz*dz)
			bar += end * 15 / n
			half := math.Sqrt(r*r - z*z)
			cut += (min(end, 23-in+half) - (23 - in - half)) * 15 / n
		}
		want := 12*bar - 3.4*cut
		return soundNear(g, want, (0.0002+0.018*chord)*want)
	}).Require(t)
}

// slottedBar draws the bar, rounded at one end, and cuts the slot across it
// with a cylinder of radius r, in short of the round's centre.
func slottedBar(d *Doc, in, r float64) Group {
	d.Features.SketchIn(d.Workplane("YZ"), "")
	d.Sketch.Polyline(false, V(0, 23, 7.5), V(0, 0, 7.5), V(0, 0, -7.5), V(0, 23, -7.5))
	d.Sketch.Arc(V(0, 23, -0.5), V(0, 23, -7.5), V(0, 30, -0.5))
	d.Sketch.Line(V(0, 30, -0.5), V(0, 30, 0.5))
	d.Sketch.Arc(V(0, 23, 0.5), V(0, 30, 0.5), V(0, 23, 7.5))
	d.Features.Extrude(12, "").SetTwoSided(true)
	d.Features.SketchIn(d.Workplane("YZ"), "")
	d.Sketch.Circle(V(0, 23-in, 0), r)
	g := d.Features.Extrude(3.4, "")
	g.SetTwoSided(true)
	g.SetCombine(Difference)
	return g
}

// TestCutterRoundOffTangent cuts a cylinder across with a cutter whose
// flat side goes over into rounds drawn a hair off tangent to it, as a
// solved sketch leaves them (issue 1281 of SolveSpace's tracker, its
// second model). The line the side meets the cylinder in is as long as the
// cylinder, and was split at neither end of the side, where it crosses
// into the round at that angle: with no point on the side it was dropped,
// and every tolerance refused, from 1e-7 to 3e-4 radians off
// (splitAtEdges).
func TestCutterRoundOffTangent(t *testing.T) {
	t.Parallel()
	for _, off := range sweep.Pick([]float64{-1.8e-5, 0, -1e-7, -1e-6, -3e-4, 1.8e-5}, 2) {
		for _, x := range sweep.Pick([]float64{20, 5, 31}, 2) {
			t.Run(fmt.Sprintf("off %g side %g", off, x), func(t *testing.T) {
				t.Parallel()
				d := New()
				d.Features.SketchIn(d.Workplane("XY"), "")
				const big, tall = 35, 80
				d.Sketch.Circle(V(0, 0, 0), big)
				d.Features.Extrude(tall, "")
				d.Features.SketchIn(d.Workplane("ZX"), "")
				const r, low, high = 15, 9.3, 39.3
				// The rounds' centres turned about the side's ends.
				in, up := x-r*math.Cos(off), r*math.Sin(off)
				d.Sketch.Line(V(x, 0, low), V(x, 0, high))
				d.Sketch.Arc(V(in, 0, high+up), V(in, 0, high+up+r), V(x, 0, high))
				d.Sketch.Polyline(false, V(in, 0, high+up+r), V(-60, 0, high+up+r), V(-60, 0, low-up-r), V(in, 0, low-up-r))
				d.Sketch.Arc(V(in, 0, low-up), V(x, 0, low), V(in, 0, low-up-r))
				g := d.Features.Extrude(80, "")
				g.SetTwoSided(true)
				g.SetCombine(Difference)
				// What is left at each height is the circle's part past
				// the cutter's outline there.
				left := func(z float64) float64 {
					cut := -float64(big)
					if d := max(low-up-z, z-high-up, 0); z >= low && z <= high {
						cut = x
					} else if d < r {
						cut = in + math.Sqrt(r*r-d*d)
					}
					return big*big*math.Acos(cut/big) - cut*math.Sqrt(big*big-cut*cut)
				}
				const steps = 8000
				want := 0.0
				for i := range steps {
					want += left((float64(i)+0.5)*tall/steps) * tall / steps
				}
				soundOfVolume(t, d, g, want, 0.022, 1, 0.5, 0.2, 0.1, 0.05)
			})
		}
	}
}

// TestPrismCornersOnCylinder unites a disc with a taller prism two of
// whose corners lie on its rim, and keeps what the two share: the prism's
// side is a chord of the rim, less than the coarser tolerances off it, and
// the sliver between belongs to the disc alone. What the two share was
// 2.6% short at 1 and 0.5%.
func TestPrismCornersOnCylinder(t *testing.T) {
	t.Parallel()
	for _, turn := range sweep.Pick([]float64{0.1704, 0.1, 0.15, 0.25}, 2) {
		for _, op := range []sketch.CombineAs{Union, Intersection} {
			t.Run(fmt.Sprintf("turn %g %v", turn, op), func(t *testing.T) {
				t.Parallel()
				d := New()
				const in, r = 19.5, 23.5
				d.Features.SketchIn(d.Workplane("XY"), "")
				d.Sketch.Circle(V(0, 0, 0), r)
				d.Features.Extrude(10, "")
				d.Features.SketchIn(d.Workplane("XY"), "")
				d.Sketch.Polyline(true, V(in, 0, 0), V(r, 0, 0), V(r*math.Cos(turn), r*math.Sin(turn), 0))
				g := d.Features.Extrude(15, "")
				g.SetCombine(op)
				// The triangle is flat all round: what the two share
				// loses nothing to chords.
				triangle := (r - in) * r * math.Sin(turn) / 2
				want, rel := 10*triangle, 0.0
				if op == Union {
					want, rel = math.Pi*r*r*10+5*triangle, 0.018
				}
				soundOfVolume(t, d, g, want, rel, 1, 0.5, 0.2, 0.1, 0.05)
			})
		}
	}
}

// TestRoundsTangentToOnePlane cuts a bar with a rounded corner by a cutter
// with a round of its own along the bar, flush with the bar's side: both
// rounds are tangent to the side, and touch where the lines they leave it
// along cross. The curve they meet in ends there, where no edge's chord
// crosses the other round, and with the one seed at its other end wasn't
// marched (loneMarch).
func TestRoundsTangentToOnePlane(t *testing.T) {
	t.Parallel()
	for _, corner := range sweep.Pick([]float64{4, 2, 5, 6}, 2) {
		for _, round := range sweep.Pick([]float64{6, 4, 5}, 2) {
			for _, op := range []sketch.CombineAs{Union, Difference, Intersection} {
				t.Run(fmt.Sprintf("corner %g round %g %v", corner, round, op), func(t *testing.T) {
					t.Parallel()
					d := New()
					d.Features.SketchIn(d.Workplane("XY"), "")
					d.Sketch.Polyline(false, V(20-corner, -10, 0), V(-20, -10, 0), V(-20, 10, 0), V(20, 10, 0), V(20, corner-10, 0))
					d.Sketch.Arc(V(20-corner, corner-10, 0), V(20-corner, -10, 0), V(20, corner-10, 0))
					d.Features.Extrude(30, "")
					d.Features.SketchIn(d.Workplane("YZ"), "")
					d.Sketch.Polyline(false, V(0, -10, 14+round), V(0, -10, 45), V(0, 25, 45), V(0, 25, 14), V(0, round-10, 14))
					d.Sketch.Arc(V(0, round-10, 14+round), V(0, -10, 14+round), V(0, round-10, 14))
					g := d.Features.Extrude(60, "")
					g.SetTwoSided(true)
					g.SetCombine(op)
					soundAtChords(t, d, g, 0.018, 0.5, 0.2, 0.1)
				})
			}
		}
	}
}
