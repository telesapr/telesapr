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
// percent: sound, and by the ray cast the solid the operands give, its
// volume within the fraction rel of the ray cast's for each percent of
// the tolerance, which a mesh of chords loses, over the 0.1% the ray
// cast is good for.
func soundAtChords(t *testing.T, d *Doc, g Group, rel float64, chords ...float64) {
	t.Helper()
	for _, chord := range chords {
		d.Edit.SetChordTolerance(chord)
		if err := soundByRays(g, 0.001+rel*chord); err != nil {
			t.Errorf("at %g%%: %v", chord, err)
		}
	}
}

// soundByRays tells what is wrong with g's solid: a problem the group
// reports, a fault of its shell or mesh, rays along which it isn't the
// solid its operands give, or a volume further than rel from theirs.
func soundByRays(g Group, rel float64) error {
	if p := g.Problem(); p != "" {
		return fmt.Errorf("problem %s", p)
	}
	if r := g.Analyze().Check(); !r.Sound() || r.Triangles == 0 {
		return fmt.Errorf("%s", r.Summary())
	}
	r := g.Analyze().RayCheck()
	if len(r.Disagree) > 0 {
		return fmt.Errorf("%d of %d rays disagree", len(r.Disagree), r.Rays)
	}
	if want := r.Measure.Volume; math.Abs(r.MeshVolume-want) > rel*want {
		return fmt.Errorf("volume %g, by the ray cast %g", r.MeshVolume, want)
	}
	return nil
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
