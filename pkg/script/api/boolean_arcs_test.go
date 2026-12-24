package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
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
