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
		// The union loses 0.99% at a tolerance of 0.5%, and on arm64, whose
		// fused multiply-add gives it two triangles fewer, 1.006%.
		{"union", Union, 0.019},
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

// roundUnderCone cuts a shoulder round a cone, 40 mm wide at its foot and
// leaning in by lean: from its top down to height, where a round of radius
// runs smoothly into its side, all the way round or for turn degrees.
func roundUnderCone(d *Doc, lean, radius, height, turn float64) Group {
	d.Features.SketchIn(d.Workplane("XY"), "")
	axis := d.Sketch.Line(V(0, 0, 0), V(0, 60, 0))
	d.Sketch.Line(V(0, 60, 0), V(60*lean-40, 60, 0))
	d.Sketch.Line(V(60*lean-40, 60, 0), V(-40, 0, 0))
	d.Sketch.Line(V(-40, 0, 0), V(0, 0, 0))
	d.Features.Lathe(axis, "")
	d.Features.SketchIn(d.Workplane("XY"), "")
	end := V(height*lean-40, height, 0)
	center := end.Plus(V(1, -lean, 0).WithMagnitude(radius))
	top := center.Plus(V(0, radius, 0))
	d.Sketch.Arc(center, top, end)
	d.Sketch.Line(top, V(top.X, 70, 0))
	d.Sketch.Line(V(top.X, 70, 0), V(-60, 70, 0))
	d.Sketch.Line(V(-60, 70, 0), V(-60, height, 0))
	d.Sketch.Line(V(-60, height, 0), end)
	if turn == 360 {
		return d.Features.Lathe(axis, "")
	}
	g := d.Features.Revolve(axis, turn, "")
	g.SetTwoSided(true)
	return g
}

// TestRoundRunningIntoConeSweep cuts, joins and intersects a cone with a
// turned shoulder whose round runs smoothly into the cone's side: the two
// touch along the circle that is the shoulder's edge. The search for loops
// marched along that circle, a few microns to either side of it, and found
// closed loops there, or a second curve from one end of it to the other; at
// one chord tolerance or another one in nine of these Booleans failed.
func TestRoundRunningIntoConeSweep(t *testing.T) {
	t.Parallel()
	ops := map[string]sketch.CombineAs{"difference": Difference, "union": Union, "intersection": Intersection}
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("lean", 0, 0.05, 0.13, 0.31, 0.55),
			sweep.Floats("radius", 1.5, 4, 7, 10.3),
			sweep.Floats("height", 13, 27.5),
			sweep.Floats("turn", 84, 150, 360),
			sweep.Strings("op", "difference", "union", "intersection"),
		},
		MaxFailRate: 0,
		Sample:      40,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		d := New()
		lean, radius, height, turn := p.Float("lean"), p.Float("radius"), p.Float("height"), p.Float("turn")
		g := roundUnderCone(d, lean, radius, height, turn)
		g.SetCombine(ops[p.String("op")])
		want, cone := roundUnderConeVolume(lean, radius, height, turn, p.String("op"))
		for _, chord := range []float64{1, 0.5, 0.2, 0.1, 0.05, 0.03, 0.02} {
			d.Edit.SetChordTolerance(chord)
			r := g.Analyze().Check()
			if !r.Sound() || r.Triangles == 0 {
				return fmt.Errorf("at %g%%: %s", chord, r.Summary())
			}
			if math.Abs(r.Volume-want) > (2e-4+0.045*chord)*max(want, cone) {
				return fmt.Errorf("at %g%%: volume %g, want %g", chord, r.Volume, want)
			}
		}
		return nil
	}).Require(t)
}

// TestRoundRunningIntoCylinder is the sweep's hardest corner, a small round
// that runs into a cylinder all the way round. The point half way along a
// chord of the line they touch along fell short of the round's end, on one of
// the two alone, or on a seam, where the two are parallel but for rounding;
// either was taken for a crossing at some chord tolerances.
func TestRoundRunningIntoCylinder(t *testing.T) {
	t.Parallel()
	for _, height := range []float64{13, 27.5} {
		d := New()
		g := roundUnderCone(d, 0, 1.5, height, 360)
		g.SetCombine(Difference)
		want, cone := roundUnderConeVolume(0, 1.5, height, 360, "difference")
		for _, chord := range []float64{1.2, 1, 0.9, 0.8, 0.7, 0.5, 0.4, 0.3, 0.1} {
			d.Edit.SetChordTolerance(chord)
			if r := g.Analyze().Check(); !r.Sound() || math.Abs(r.Volume-want) > (2e-4+0.045*chord)*cone {
				t.Errorf("height %g at %g%%: volume %g, want %g: %s", height, chord, r.Volume, want, r.Summary())
			}
		}
	}
}

// roundUnderConeVolume is the volume of roundUnderCone's solid, combined by
// op, and the cone's, added up from thin discs and rings.
func roundUnderConeVolume(lean, radius, height, turn float64, op string) (volume, coneVolume float64) {
	center := V(40-height*lean, height, 0).Plus(V(-1, -lean, 0).WithMagnitude(radius))
	const n = 20000
	var cone, cutter, both float64
	for i := range n {
		y := 70 * (float64(i) + 0.5) / n
		outer := 0.0
		if y < 60 {
			outer = 40 - y*lean
		}
		cone += outer * outer
		if y < height {
			continue
		}
		inner := center.X
		if h := y - center.Y; h < radius {
			inner += math.Sqrt(radius*radius - h*h)
		}
		cutter += 3600 - inner*inner
		both += max(0, outer*outer-inner*inner)
	}
	ring := math.Pi * 70 / n
	cone, cutter, both = cone*ring, cutter*ring*turn/360, both*ring*turn/360
	switch op {
	case "union":
		return cone + cutter - both, cone
	case "intersection":
		return both, cone
	}
	return cone - both, cone
}

// TestShoulderAcrossCutCone cuts such a shoulder, 84° wide, from a cone
// with two slanting cuts, one a turned copy of the other (SolveSpace's
// test/group/boolean_trim_across_seam): the circle where the round runs
// into the cone was cut three ways by a loop of three points along it at
// 0.05%.
func TestShoulderAcrossCutCone(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	const top, foot, half = 28.738220214843743, 41.14000854492188, 72.14518909791795
	d.Sketch.Polyline(true, V(-top, half, 0), V(-foot, -half, 0), V(0, -half, 0), V(0, half, 0))
	axis := d.Sketch.Line(V(0, -half, 0), V(0, half, 0))
	axis.SetConstruction(true)
	d.Features.Lathe(axis, "")
	const step = -21.84499952806862
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Polyline(true, V(-12.910837138042654, 81.48426200471627, 0), V(-19.822729492187488, step, 0),
		V(-56.50819736753482, step, 0), V(-56.50819736753482, 81.48426200471627, 0))
	cut := d.Features.Extrude(104.0100905746873, "")
	cut.SetTwoSided(true)
	cut.SetCombine(Difference)
	d.Features.Rotate(2, d.Origin(), d.Workplane("ZX").Normal(), 90, "")
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Arc(V(-29.303853666578384, -30.031272248502187, 0), V(-29.303853666578384, step, 0), V(-37.46005510348872, -29.33024502088792, 0))
	d.Sketch.Line(V(-29.303853666578384, step, 0), V(-29.303853666578384, -13.060583427991212, 0))
	d.Sketch.Line(V(-29.303853666578384, -13.060583427991212, 0), V(-45.57351525947509, -13.060583427991212, 0))
	d.Sketch.Line(V(-45.57351525947509, -13.060583427991212, 0), V(-45.57351525947509, -29.33024502088792, 0))
	d.Sketch.Line(V(-45.57351525947509, -29.33024502088792, 0), V(-37.46005510348872, -29.33024502088792, 0))
	g := d.Features.Revolve(axis, 84.3757, "")
	g.SetTwoSided(true)
	g.SetCombine(Difference)
	soundAtChords(t, d, g, 0.018, 0.2, 0.05, 0.045, 0.02)
}

// TestCutsToOneDepthSweep mills two flats at right angles into a turned
// part, a cone or a barrel, to one depth, so that the floor of the second is
// flush with the floor of the first: both meet the part's side in one curve
// where they overlap. The second floor's was marched afresh and had other
// chords than the first's, and nearly every such cut was open. Where a
// wall stands past the middle, the curve ends where the first wall ends its
// floor, or on the seam of the part where the wall runs through its axis,
// and wasn't made for want of that end. The volume is checked against the
// sections'.
func TestCutsToOneDepthSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Strings("part", "cone", "barrel"),
			sweep.Floats("top", 28, 12),
			sweep.Floats("first", 20, 7, 0, -9),
			sweep.Floats("second", 20, 13, 0, -5),
			sweep.Strings("order", "in turn", "copied"),
		},
		MaxFailRate: 0,
		Sample:      32,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		return cutToOneDepth(p.String("part") == "barrel", p.Float("top"), p.Float("first"), p.Float("second"), p.String("order") == "copied")
	}).Require(t)
}

// TestCutPastFootOfWall makes one of TestCutsToOneDepthSweep's. The second
// cut's wall meets the barrel's side from its foot up, and from its foot the
// march went down, in the wall's plane and off the wall, over the end of
// the barrel's side, and was kept (offPatch).
func TestCutPastFootOfWall(t *testing.T) {
	t.Parallel()
	for _, second := range []float64{-5, -3, -8} {
		if err := cutToOneDepth(true, 12, 20, second, false); err != nil {
			t.Errorf("the second wall at %g: %v", second, err)
		}
	}
}

// cutToOneDepth makes and checks one of TestCutsToOneDepthSweep's parts: a
// cone or a barrel, top the radius of its upper end, with a flat whose wall
// stands first from its axis and one at right angles to it whose wall stands
// second from it, or is the first copied.
func cutToOneDepth(barrel bool, top, first, second float64, copied bool) error {
	const foot, height, floor = 41.0, 100.0, 35.0
	// The barrel's side is an arc through both rims, about a point in
	// the plane of the lower.
	half := (foot*foot - top*top - height*height) / (2 * (foot - top))
	reach := foot - half
	radius := func(y float64) float64 { return foot + (top-foot)*y/height }
	d := New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	axis := d.Sketch.Line(V(0, 0, 0), V(0, height, 0))
	d.Sketch.Line(V(0, height, 0), V(-top, height, 0))
	if barrel {
		d.Sketch.Arc(V(-half, 0, 0), V(-top, height, 0), V(-foot, 0, 0))
		radius = func(y float64) float64 { return half + math.Sqrt(reach*reach-y*y) }
	} else {
		d.Sketch.Line(V(-top, height, 0), V(-foot, 0, 0))
	}
	d.Sketch.Line(V(-foot, 0, 0), V(0, 0, 0))
	d.Features.Lathe(axis, "")
	cut := func(plane string, at func(across, up float64) Vec, wall float64) Group {
		d.Features.SketchIn(d.Workplane(plane), "")
		d.Sketch.Polyline(true, at(-wall, height+9), at(-wall, floor), at(-56, floor), at(-56, height+9))
		g := d.Features.Extrude(104, "")
		g.SetTwoSided(true)
		g.SetCombine(Difference)
		return g
	}
	cut("XY", func(across, up float64) Vec { return V(across, up, 0) }, first)
	var g Group
	if copied {
		g = d.Features.Rotate(2, d.Origin(), d.Workplane("ZX").Normal(), 90, "")
		second = first
	} else {
		g = cut("YZ", func(across, up float64) Vec { return V(0, up, across) }, second)
	}
	var want float64
	const n = 400
	for i := range n {
		r := radius(height * (float64(i) + 0.5) / n)
		if height*(float64(i)+0.5)/n < floor {
			want += math.Pi * r * r
			continue
		}
		for k := range n {
			x := r * (2*(float64(k)+0.5)/n - 1)
			if z := math.Sqrt(r*r - x*x); x > -first {
				want += max(0, z-max(-z, -second)) * 2 * r / n
			}
		}
	}
	want *= height / n
	for _, chord := range []float64{1, 0.5, 0.2, 0.1, 0.05} {
		d.Edit.SetChordTolerance(chord)
		r := g.Analyze().Check()
		if !r.Sound() || r.Triangles == 0 {
			return fmt.Errorf("at %g%%: %s", chord, r.Summary())
		}
		if math.Abs(r.Volume-want) > (0.003+0.13*chord)*want {
			return fmt.Errorf("at %g%%: volume %g, want %g", chord, r.Volume, want)
		}
	}
	return nil
}
