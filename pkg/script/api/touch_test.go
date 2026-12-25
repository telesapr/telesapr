package api

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestCheckPartsTouching: a rod lying on a block, touching it along a
// line, or a ball resting on it at a point, unites into a solid that is
// not a manifold there (roadmap K3). The check says so, where it said
// only "naked edges" or "self-intersecting edges"; sunk into the block,
// or standing off it, they are sound and it says nothing of it.
func TestCheckPartsTouching(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		ball    bool    // a ball in place of the rod
		z       float64 // the rod's axis or the ball's centre; radius 3, the block's top at 5
		touches bool
	}{
		{"touching", false, 8, true},
		{"sunk", false, 7, false},
		{"apart", false, 9, false},
		{"ball-touching", true, 8, true},
		{"ball-sunk", true, 7, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := New()
			d.Edit.SetChordTolerance(0.1)
			d.Features.SketchIn(d.Workplane("XY"), "block")
			d.Sketch.Rect(V(0, -10, 0), V(20, 10, 0))
			d.Features.Extrude(5, "")
			var g Group
			if tc.ball {
				d.Features.SketchIn(d.Workplane("ZX"), "ball")
				axis := d.Sketch.Line(V(10, 0, tc.z-4), V(10, 0, tc.z+4))
				axis.SetConstruction(true)
				d.Sketch.Arc(V(10, 0, tc.z), V(10, 0, tc.z-3), V(10, 0, tc.z+3))
				d.Sketch.Line(V(10, 0, tc.z+3), V(10, 0, tc.z-3))
				g = d.Features.Lathe(axis, "")
			} else {
				d.Features.SketchIn(d.Workplane("YZ"), "rod")
				d.Sketch.Circle(V(0, 0, tc.z), 3)
				g = d.Features.Extrude(10, "")
			}
			r := g.Analyze().Check()
			if r.Touches != tc.touches {
				t.Fatalf("Touches %v, want %v: %s", r.Touches, tc.touches, r.Summary())
			}
			if !tc.touches {
				if !r.Sound() {
					t.Errorf("not sound: %s", r.Summary())
				}
				return
			}
			if r.Sound() {
				t.Fatalf("sound, want naked or crossing edges where the rod lies on the block")
			}
			if r.TouchAt.Z < 5-0.1 || r.TouchAt.Z > 5+0.1 {
				t.Errorf("the contact is at %v, want on the block's top, z 5", r.TouchAt)
			}
			if s := r.Summary(); !strings.Contains(s, "touch only at a point or along a line") {
				t.Errorf("the summary doesn't say the parts touch:\n%s", s)
			}
		})
	}
}

// TestCheckTouchesItself: a triangle lathed about its own tip is a disc
// that touches the tip of the cone hollowed under it, a solid that is no
// manifold at that point though every edge has its mate. The check says
// where, at every tolerance; with a stem between the two it is sound.
func TestCheckTouchesItself(t *testing.T) {
	t.Parallel()
	for _, chord := range []float64{1, 0.3, 0.05} {
		for _, stem := range []float64{0, 0.5} {
			d := New()
			d.Edit.SetChordTolerance(chord)
			d.Features.SketchIn(d.Workplane("XY"), "profile")
			axis := d.Sketch.Line(V(0, -stem, 0), V(0, 4, 0))
			axis.SetConstruction(true)
			if stem > 0 {
				d.Sketch.Line(V(0, -stem, 0), V(0, 0, 0))
			}
			d.Sketch.Line(V(0, 0, 0), V(6, 0, 0))
			d.Sketch.Line(V(6, 0, 0), V(6, -2-stem, 0))
			d.Sketch.Line(V(6, -2-stem, 0), V(0, -stem, 0))
			r := d.Features.Lathe(axis, "").Analyze().Check()
			if want := stem == 0; r.Touches != want || r.Sound() == want || r.Overlaps {
				t.Errorf("chord %g, stem %g: Touches %v, Overlaps %v: %s", chord, stem, r.Touches, r.Overlaps, r.Summary())
			}
			if r.TouchAt.Magnitude() > 1e-6 {
				t.Errorf("chord %g: it touches at %v, want the origin", chord, r.TouchAt)
			}
		}
	}
}

// TestCheckPartsOverlapping: the copies of a step and repeat put together
// with Assemble are not added up, so where they run into one another the
// mesh crosses itself as it was drawn to. The check says that, and where;
// it says nothing of the same copies as a union, or standing apart.
func TestCheckPartsOverlapping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		step     Vec
		as       sketch.CombineAs
		overlaps bool
	}{
		{"overlapping", V(5, 2.5, -2.5), Assemble, true},
		{"face-to-face", V(15, 3, 0), Assemble, true},
		{"apart", V(20, 0, 0), Assemble, false},
		{"union", V(5, 2.5, -2.5), Union, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := New()
			d.Features.SketchIn(d.Workplane("XY"), "block")
			d.Sketch.Rect(V(0, 0, 0), V(15, 10, 0))
			d.Features.Extrude(10, "").SetCombine(tc.as)
			g := d.Features.Translate(2, tc.step, "")
			r := g.Analyze().Check()
			if r.Overlaps != tc.overlaps || r.Sound() == tc.overlaps || r.Touches {
				t.Fatalf("Overlaps %v, Touches %v: %s", r.Overlaps, r.Touches, r.Summary())
			}
			if !tc.overlaps {
				return
			}
			// The point is on both copies.
			const eps = 1e-3
			q := r.OverlapAt.Minus(tc.step)
			for _, p := range []Vec{r.OverlapAt, q} {
				if p.X < -eps || p.X > 15+eps || p.Y < -eps || p.Y > 10+eps || p.Z < -eps || p.Z > 10+eps {
					t.Errorf("the overlap is at %v, not on both copies", r.OverlapAt)
				}
			}
			if s := r.Summary(); !strings.Contains(s, "put together with Assemble") {
				t.Errorf("the summary doesn't say the parts overlap:\n%s", s)
			}
		})
	}
}
