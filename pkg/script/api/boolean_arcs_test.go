package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Booleans of ordinary drawn shapes, arcs in the profiles most of them,
// where the operands' curves bend sharply, run along each other or touch.
// Each was found failing (roadmap K3); the shapes of the tests that name
// a model of SolveSpace's own test suite (GPL-3.0-or-later) are drawn
// after it.

// soundAtChords checks g's solid at each of the chord tolerances, in
// percent: sound, and its volume within the fraction rel of the ray
// cast's for each percent of the tolerance, which a mesh of chords loses,
// over the 0.1% the ray cast is good for. The rays are cast at the first
// and the last tolerance, at every one in a sweep: their volume is the
// operands', the same at each, and takes the most time.
func soundAtChords(t *testing.T, d *Doc, g Group, rel float64, chords ...float64) {
	t.Helper()
	var want float64
	for i, chord := range chords {
		d.Edit.SetChordTolerance(chord)
		if p := g.Problem(); p != "" {
			t.Errorf("at %g%%: problem %s", chord, p)
			continue
		}
		r := g.Analyze().Check()
		if !r.Sound() || r.Triangles == 0 {
			t.Errorf("at %g%%: %s", chord, r.Summary())
			continue
		}
		if want == 0 || i == len(chords)-1 || sweep.Full() {
			rays := g.Analyze().RayCheck()
			if len(rays.Disagree) > 0 {
				t.Errorf("at %g%%: %d of %d rays disagree", chord, len(rays.Disagree), rays.Rays)
			}
			want = rays.Measure.Volume
		}
		if math.Abs(r.Volume-want) > (0.001+rel*chord)*want {
			t.Errorf("at %g%%: volume %g, by the ray cast %g", chord, r.Volume, want)
		}
	}
}

// TestBoxPastTurnedBend keeps of a triangle turned about an axis the part
// in a box whose side passes off the axis by a little (SolveSpace's
// test/group/boolean_march_past_bend): the side cuts each cone along a
// hyperbola, nearly straight but for a bend beside the axis. The step the
// march came to the bend with was several times too long, and it left
// off shortening it before it fitted: the bend was cut off by more than
// the tolerance, and the curve crossed the triangle's, open at 0.2 and
// 0.1%.
func TestBoxPastTurnedBend(t *testing.T) {
	t.Parallel()
	for _, off := range sweep.Pick([]float64{0.7123698, 0.2, 0.4, 1, 1.5, 3}, 2) {
		t.Run(fmt.Sprintf("off %g", off), func(t *testing.T) {
			t.Parallel()
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "")
			axis := d.Sketch.Line(V(0, -40, 0), V(0, 50, 0))
			axis.SetConstruction(true)
			d.Sketch.Polyline(true, V(21.72297363, 23.02810059, 0), V(46.99692382, -29.01286621, 0), V(78.66689344, 43.49672366, 0))
			d.Features.Lathe(axis, "")
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(V(-88, -40, 0), V(-off, 70, 0))
			g := d.Features.Extrude(-104, "")
			g.SetCombine(Intersection)
			soundAtChords(t, d, g, 0.018, 1, 0.5, 0.2, 0.1, 0.05)
		})
	}
}

// TestFilletedCornersShareVertex cuts one corner of a block off along a
// cubic, and then the corner beside it (SolveSpace's
// test/group/boolean_coincident_fillet): the two rounded sides meet along
// a curve whose ends both are vertices, which no chord of an edge crosses
// between its own ends, so the curve had no seed and wasn't made.
func TestFilletedCornersShareVertex(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Line(V(0, 10, 0), V(0, 0, 0))
	d.Sketch.Line(V(0, 0, 0), V(20, 0, 0))
	d.Sketch.Line(V(20, 0, 0), V(20, 20, 0))
	d.Sketch.Line(V(20, 20, 0), V(10, 20, 0))
	d.Sketch.Cubic(V(0, 10, 0), V(0, 15, 0), V(5, 20, 0), V(10, 20, 0))
	d.Features.Extrude(20, "").SetTwoSided(true)
	d.Features.SketchIn(d.Workplane("YZ"), "")
	d.Sketch.Line(V(0, 10, 10), V(0, 20, 10))
	d.Sketch.Line(V(0, 20, 10), V(0, 20, 0))
	d.Sketch.Cubic(V(0, 10, 10), V(0, 15, 10), V(0, 20, 5), V(0, 20, 0))
	g := d.Features.Extrude(20, "")
	g.SetCombine(Difference)
	soundAtChords(t, d, g, 0.018, 1, 0.5, 0.2, 0.1, 0.05)
}

// skewedCylinder extrudes a circle in the plane z = 0 along top, its
// centre's way from the one end to the other.
func skewedCylinder(d *Doc, center Vec, radius float64, top Vec) Group {
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(center, radius)
	g := d.Features.Extrude(top.Z, "")
	g.AsExtrude().SetSkewed(true)
	for i, v := range []float64{top.X, top.Y, top.Z} {
		g.Param(i).Set(v / 2)
	}
	return g
}

// TestSkewedCylindersFromOnePlane cuts one leaning cylinder with another
// that stands on the same plane. Their outlines there cross, and each
// lies in the other's end face's plane all along, which was taken for the
// solids touching where the outlines cross: the curves where the sides
// meet, which start there, lost their seeds.
func TestSkewedCylindersFromOnePlane(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		combine sketch.CombineAs
		rel     float64
	}{
		{"union", Union, 0.018},
		{"difference", Difference, 0.018},
		// The part they share is a third of either, and curved all round.
		{"intersection", Intersection, 0.04},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := New()
			skewedCylinder(d, V(-29, 21, 0), 39, V(-40, -49, 87))
			g := skewedCylinder(d, V(-69, -28, 0), 39, V(89, 35.5, 89))
			g.SetCombine(c.combine)
			soundAtChords(t, d, g, c.rel, 1, 0.5, 0.2, 0.1, 0.05)
		})
	}
}

// TestSphericalCutPoleInFace cuts half a ball out of the top of a cube,
// and joins it to it, the axis the ball is turned about lying in the top's
// plane, so that the plane passes the ball's poles, where its patches fold
// to a point, and cuts the ball along its patches' sides.
func TestSphericalCutPoleInFace(t *testing.T) {
	t.Parallel()
	for name, combine := range map[string]sketch.CombineAs{"union": Union, "difference": Difference} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := 27000 + 2000*math.Pi/3
			if combine == Difference {
				want = 27000 - 2000*math.Pi/3
			}
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(V(-15, -15, 0), V(15, 15, 0))
			d.Features.Extrude(-30, "")
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Arc(V(0, 0, 0), V(0, 10, 0), V(0, -10, 0))
			g := d.Features.Lathe(d.Sketch.Line(V(0, 10, 0), V(0, -10, 0)), "")
			g.SetCombine(combine)
			soundAtChords(t, d, g, 0.018, 1, 0.5, 0.2, 0.1, 0.05)
			if got := g.Analyze().Check().Volume; math.Abs(got-want) > 1e-3*want {
				t.Errorf("volume %g, want %g", got, want)
			}
		})
	}
}

// TestQuarterRoundAlongSlantedSides cuts a block with slanted sides, and
// keeps the part, by a side rounded a quarter turn that starts tangent to
// the block's narrow face and ends along its wide one (SolveSpace's
// test/group/boolean_tangent_at_shell_edge). Where the round leaves the
// face, the edges of both run on each other's faces, and which side of the
// other a face lies was asked in directions a chord off its own plane.
func TestQuarterRoundAlongSlantedSides(t *testing.T) {
	t.Parallel()
	for name, combine := range map[string]sketch.CombineAs{"difference": Difference, "intersection": Intersection} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			y := 60 - 60/math.Sqrt(3)
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Polyline(true, V(-30, y, 0), V(30, 60, 0), V(30, -60, 0), V(-30, -y, 0))
			d.Features.Extrude(120, "")
			d.Features.SketchIn(d.Workplane("ZX"), "")
			d.Sketch.Arc(V(30, 0, 60), V(-30, 0, 60), V(30, 0, 120))
			d.Sketch.Line(V(-30, 0, 60), V(-30, 0, 0))
			d.Sketch.Line(V(-30, 0, 0), V(30, 0, 0))
			d.Sketch.Line(V(30, 0, 0), V(30, 0, 120))
			g := d.Features.Extrude(120, "")
			g.SetTwoSided(true)
			g.SetCombine(combine)
			// The round's chords are long beside the sliver left of the block.
			soundAtChords(t, d, g, 0.07, 1, 0.5, 0.2, 0.1, 0.05)
		})
	}
}

// roundedOutline draws the closed outline through points in the active
// workplane, whose normal is n, the corner at each rounded by its radius,
// or left sharp for 0.
func roundedOutline(d *Doc, n Vec, points []Vec, radii []float64) {
	ends := make([][2]Vec, len(points))
	for i, p := range points {
		if ends[i] = [2]Vec{p, p}; radii[i] == 0 {
			continue
		}
		in := points[(i+len(points)-1)%len(points)].Minus(p).WithMagnitude(1)
		out := points[(i+1)%len(points)].Minus(p).WithMagnitude(1)
		half := math.Acos(in.Dot(out)) / 2
		ends[i] = [2]Vec{p.Plus(in.ScaledBy(radii[i] / math.Tan(half))), p.Plus(out.ScaledBy(radii[i] / math.Tan(half)))}
		center := p.Plus(in.Plus(out).WithMagnitude(radii[i] / math.Sin(half)))
		if in.Cross(out).Dot(n) < 0 {
			d.Sketch.Arc(center, ends[i][0], ends[i][1])
		} else {
			d.Sketch.Arc(center, ends[i][1], ends[i][0])
		}
	}
	for i := range points {
		d.Sketch.Line(ends[i][1], ends[(i+1)%len(points)][0])
	}
}

// TestRoundedProfilesTangentRounds cuts a bar of a rounded profile by
// another across it, whose own round is tangent to the bar's flat side
// (SolveSpace's test/group/boolean_tangent_fillets_meet): the rounds of
// the two meet where both are tangent to that side, short of the bar's
// middle, past it, and with the cut all the way through.
func TestRoundedProfilesTangentRounds(t *testing.T) {
	t.Parallel()
	for _, depth := range []float64{14.152462154241202, 21.97951612052092, 70} {
		t.Run(fmt.Sprintf("depth %.4g", depth), func(t *testing.T) {
			t.Parallel()
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "")
			roundedOutline(d, V(0, 0, 1),
				[]Vec{V(35, 0, 0), V(35, -10, 0), V(-35, -10, 0), V(-35, 0, 0), V(-20, 0, 0), V(-11.5, 35, 0), V(11.5, 35, 0), V(20, 0, 0)},
				[]float64{0, 0, 0, 0, 7.5, 7.5, 7.5, 7.5})
			d.Features.Extrude(50, "")
			d.Features.Sketch3D("")
			wp := d.Sketch.NewWorkplane(V(35, 0, 0), V(0, 1, 0), V(0, 0, 1))
			d.Features.SketchIn(wp, "")
			roundedOutline(d, V(1, 0, 0),
				[]Vec{V(35, 35, 25), V(35, 0, 40), V(35, 0, 55), V(35, 40, 55)}, []float64{0, 7.5, 0, 0})
			g := d.Features.Extrude(-depth, "")
			g.SetCombine(Difference)
			soundAtChords(t, d, g, 0.018, 1, 0.5, 0.2, 0.1, 0.05)
		})
	}
}

// TestLeaningCutAcrossRoundedCorner cuts a bar with rounded corners by
// a leaning one whose own round is tangent to its slope beside a corner of
// the bar, starting in the bar's flat side: the cutter's outline touches the
// round where that begins. The seed on the straight edge the cutter's
// round ends along, a real crossing half a millimetre away, was taken for
// that touch's own by its share of the edge's length, and the curve where
// the two rounds meet wasn't made.
func TestLeaningCutAcrossRoundedCorner(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		low, z, lean, depth, corner, round float64
		combine                            sketch.CombineAs
	}{
		{-3, 12, 8, 34, 6, 6, Union},
		{6, 8, 8, 20, 2, 5, Intersection},
		{4.7, 8, 4, 20, 4, 5, Intersection},
		{0.3, 8, 8, 40, 5, 5, Difference},
	} {
		t.Run(fmt.Sprintf("low %g", c.low), func(t *testing.T) {
			t.Parallel()
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "")
			roundedOutline(d, V(0, 0, 1),
				[]Vec{V(-20, -10, 0), V(20, -10, 0), V(20, 10, 0), V(-20, 10, 0)}, []float64{5, 4, c.corner, 5})
			d.Features.Extrude(30, "")
			d.Features.Sketch3D("")
			d.Features.SketchIn(d.Sketch.NewWorkplane(V(20, 0, 0), V(0, 1, 0), V(0, 0, 1)), "")
			roundedOutline(d, V(1, 0, 0),
				[]Vec{V(20, c.low, c.z), V(20, 25, c.z+c.lean), V(20, 25, 45), V(20, c.low, 45)}, []float64{c.round, 0, 0, 0})
			g := d.Features.Extrude(-c.depth, "")
			g.SetCombine(c.combine)
			soundAtChords(t, d, g, 0.018, 0.5, 0.2, 0.1, 0.05)
		})
	}
}
