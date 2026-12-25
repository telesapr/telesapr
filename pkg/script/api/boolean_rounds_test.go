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

// roundedBar is a bar 40 by 20 by 30 with one corner rounded, the bar's end
// there leaning in by slant, and a cutter reach long about its middle, whose
// lower front edge is rounded, its underside rising by lean. The cutter's side
// stands at y = side, along the bar's at -10. A corner that leans has a round
// of more than a quarter turn, which is two patches.
type roundedBar struct {
	corner, round, side, reach float64
	slant, lean                float64
	op                         sketch.CombineAs
}

// roundCorner is the centre of the round of radius r in the corner at p between
// the directions a and b, of unit length, and where it leaves each.
func roundCorner(p, a, b Vec, r float64) (c, onA, onB Vec) {
	half := math.Acos(a.Dot(b)) / 2
	t := r / math.Tan(half)
	return p.Plus(a.Plus(b).WithMagnitude(r / math.Sin(half))), p.Plus(a.ScaledBy(t)), p.Plus(b.ScaledBy(t))
}

// build draws the bar in d and gives its group, and the solid's volume, an
// integral over y of what the two outlines leave there.
func (b roundedBar) build(d *Doc) (g Group, volume float64) {
	d.Features.SketchIn(d.Workplane("XY"), "")
	end := V(-b.slant, 20, 0).WithMagnitude(1)
	c, onSide, onEnd := roundCorner(V(20, -10, 0), V(-1, 0, 0), end, b.corner)
	d.Sketch.Polyline(false, onSide, V(-20, -10, 0), V(-20, 10, 0), V(20-b.slant, 10, 0), onEnd)
	d.Sketch.Arc(c, onSide, onEnd)
	d.Features.Extrude(30, "")
	d.Features.SketchIn(d.Workplane("YZ"), "")
	const low, back = 14, 25
	under := V(0, back-b.side, b.lean).WithMagnitude(1)
	cc, up, along := roundCorner(V(0, b.side, low), V(0, 0, 1), under, b.round)
	d.Sketch.Polyline(false, up, V(0, b.side, 45), V(0, back, 45), V(0, back, low+b.lean), along)
	d.Sketch.Arc(cc, up, along)
	g = d.Features.Extrude(b.reach, "")
	g.SetTwoSided(true)
	g.SetCombine(b.op)

	const steps = 200000
	from := min(b.side, -10)
	h := (back - from) / steps
	for i := range steps {
		y := from + (float64(i)+0.5)*h
		var bar, cut, both float64
		right := 20 - b.slant*(y+10)/20 // the bar's end there
		if y < onEnd.Y {
			right = c.X + math.Sqrt(max(0, b.corner*b.corner-(y-c.Y)*(y-c.Y)))
		}
		if y > -10 && y < 10 {
			bar = 30 * (right + 20)
		}
		if y > b.side {
			z := low + b.lean*(y-b.side)/(back-b.side) // the cutter's underside
			if y < along.Y {
				z = cc.Z - math.Sqrt(b.round*b.round-(y-cc.Y)*(y-cc.Y))
			}
			cut = b.reach * (45 - z)
			if bar > 0 {
				both = (min(right, b.reach/2) + min(20, b.reach/2)) * (30 - z)
			}
		}
		switch b.op {
		case Union:
			volume += (bar + cut - both) * h
		case Difference:
			volume += (bar - both) * h
		default:
			volume += both * h
		}
	}
	return g, volume
}

// soundBarOfVolume checks g, a roundedBar, at five chord tolerances:
// sound, and its volume want, but for what the chords of the two rounds take
// off it, or, of the cutter's where it is cut away, leave on.
func soundBarOfVolume(t *testing.T, d *Doc, g Group, want float64) {
	t.Helper()
	for _, chord := range []float64{1, 0.5, 0.2, 0.1, 0.05} {
		d.Edit.SetChordTolerance(chord)
		r := g.Analyze().Check()
		if p := g.Problem(); p != "" || !r.Sound() {
			t.Errorf("at %g%%: %s %s", chord, p, r.Summary())
		} else if off := r.Volume/want - 1; math.Abs(off) > 0.0005+0.006*chord {
			t.Errorf("at %g%%: volume %g, want %g, %.2g off", chord, r.Volume, want, off)
		}
		// A corner a quarter of a millimetre short is no more of the volume
		// than chords take. A skin between a side and one moved onto it,
		// 0.002 mm thick, may be gone.
		if chord == 0.1 && g.Problem() == "" {
			for _, ray := range g.Analyze().RayCheck().Disagree {
				if ray.By > 0.01 {
					t.Errorf("at %g%%: a ray from %v along %v is %.2g mm off", chord, ray.From, ray.Dir, ray.By)
				}
			}
		}
	}
}

// TestRoundsMeetBesideFlushSide is TestRoundsTangentToOnePlane with the
// cutter's side a hair off flush, which the Boolean moves onto the bar's:
// the curve the two rounds meet in runs from where they are tangent. Marched
// from that end, the way on was the direction rounding gave, a step went to
// no number at all, and that was taken for having come to the other end: one
// chord stood for the curve. The part the two share lost 0.26 mm of a corner,
// and nothing but the ray cast told.
func TestRoundsMeetBesideFlushSide(t *testing.T) {
	t.Parallel()
	for _, in := range sweep.Pick([]float64{-0.001, 0.0005, 0.001, 0.0001, 0.002}, 2) {
		for _, corner := range sweep.Pick([]float64{5, 2, 4, 6}, 2) {
			for _, round := range sweep.Pick([]float64{4, 2, 6}, 2) {
				for _, reach := range []float64{60, 40} {
					for _, op := range []sketch.CombineAs{Union, Difference, Intersection} {
						for _, lean := range []float64{0, 4} {
							t.Run(fmt.Sprintf("in %g corner %g round %g reach %g lean %g %v", in, corner, round, reach, lean, op), func(t *testing.T) {
								t.Parallel()
								d := New()
								g, want := roundedBar{corner: corner, round: round, side: in - 10, reach: reach, slant: 1.5 * lean, lean: lean, op: op}.build(d)
								soundBarOfVolume(t, d, g, want)
							})
						}
					}
				}
			}
		}
	}
}

// TestEqualRoundsBesideFlushSide is TestRoundsMeetBesideFlushSide with both
// rounds of one radius and the cutter as long as the bar, so that they touch
// at a point and the curve they meet in ends a hair short of it. The point was
// put into the curve past that end, which ran back on itself (passesBeside).
func TestEqualRoundsBesideFlushSide(t *testing.T) {
	t.Parallel()
	for _, in := range sweep.Pick([]float64{0.001, 0.0005, 0.002, 0.0002}, 2) {
		for _, round := range sweep.Pick([]float64{4, 2, 6, 5}, 2) {
			for _, op := range []sketch.CombineAs{Union, Difference, Intersection} {
				t.Run(fmt.Sprintf("in %g round %g %v", in, round, op), func(t *testing.T) {
					t.Parallel()
					d := New()
					g, want := roundedBar{corner: round, round: round, side: in - 10, reach: 40, op: op}.build(d)
					soundBarOfVolume(t, d, g, want)
				})
			}
		}
	}
}

// TestCutterBesideRoundsEnd cuts the bar with a cutter as long as it is, whose
// side stands a hair inside the line the bar's rounded corner ends in. The
// strip of the round between the two lies on the cutter's end as far as two
// points can be told apart, and was kept at one of its edges and dropped at
// the other (stripClass). At 0.02 and 0.05 mm, where the round is 0.00003 and
// 0.0002 mm off the end, a line's trims bend to a vertex that far off the line,
// and Check, which asked the line alone, left an edge with one face (offLine).
func TestCutterBesideRoundsEnd(t *testing.T) {
	t.Parallel()
	for _, wide := range sweep.Pick([]float64{0.02, 0.001, 0.05, 0.002, 0.0002, 0.0005, -0.001}, 3) {
		for _, corner := range sweep.Pick([]float64{6, 4, 5}, 2) {
			for _, round := range sweep.Pick([]float64{5, 2, 6}, 2) {
				for _, op := range []sketch.CombineAs{Union, Difference, Intersection} {
					t.Run(fmt.Sprintf("strip %g corner %g round %g %v", wide, corner, round, op), func(t *testing.T) {
						t.Parallel()
						d := New()
						g, want := roundedBar{corner: corner, round: round, side: corner - 10 - wide, reach: 40, op: op}.build(d)
						soundBarOfVolume(t, d, g, want)
					})
				}
			}
		}
	}
}
