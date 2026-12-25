package api

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// chordOf is the chord tolerance of d's drawing, in mm.
func chordOf(d *Doc) (chord float64) {
	d.With(func(sk *sketch.Sketch) { chord = sk.Tol().ChordTolMm() })
	return chord
}

// A pin drawn a few hundredths over a bore's size, closer than the chord
// tolerance but further than a tenth of it, is united with the plate as
// drawn: its circle on the plate's top, within the sag of the bore's
// chords, is put on the top by the bore's arc, and where the bore's chords
// cross the pin, the bore does not. Nothing is moved, and the group has no
// note. The Boolean of the two failed or left the mesh open once, and the
// pin was made to fill the bore (roadmap K3).
func TestPinOverBore(t *testing.T) {
	t.Parallel()
	for _, f := range []float64{0.105, 0.15, 0.3, 0.6} {
		d, _ := plateWithHole(t, 10)
		chord := chordOf(d)
		gap := f * chord
		d.Features.SketchIn(d.Workplane("XY"), "pin")
		d.Sketch.Circle(V(0, 0, 0), 5+gap)
		g := d.Features.Extrude(14, "pin")
		if p := g.Problem(); p != "" {
			t.Fatalf("gap %g of chord %g: %s", gap, chord, p)
		}
		if rep := g.Analyze().Check(); !rep.Sound() {
			t.Errorf("gap %g of chord %g: not sound: %s", gap, chord, rep.Summary())
		}
		// The plate with the bore filled, and 4 mm of pin past it.
		want := 30*30*10 + math.Pi*(5+gap)*(5+gap)*4
		if got := g.Analyze().Volume(); math.Abs(got-want) > 2e-3*want {
			t.Errorf("gap %g of chord %g: volume %g, want %g", gap, chord, got, want)
		}
		if n := g.Note(); n != "" {
			t.Errorf("gap %g of chord %g: note %q", gap, chord, n)
		}
	}
}

// TestBallUnderSeatFused unites a ball 0.3 of the chord tolerance under
// its seat's size with the block: as drawn the mesh crosses itself. The
// ball is made to fill the seat, and the group says by how much.
func TestBallUnderSeatFused(t *testing.T) {
	t.Parallel()
	d := New()
	ball := func(r float64) Group {
		d.Features.SketchIn(d.Workplane("XZ"), "ball")
		axis := d.Sketch.Line(V(0, 0, -r), V(0, 0, r))
		d.Sketch.Arc(V(0, 0, 0), V(0, 0, -r), V(0, 0, r))
		return d.Features.Lathe(axis, "ball")
	}
	d.Features.SketchIn(d.Workplane("XY"), "block")
	d.Sketch.Rect(V(-10, -10, 0), V(10, 10, 0))
	d.Features.Extrude(-10, "block")
	ball(5).SetCombine(Difference)
	g := ball(5 - 0.3*chordOf(d))
	if p := g.Problem(); p != "" {
		t.Fatal(p)
	}
	if rep := g.Analyze().Check(); !rep.Sound() {
		t.Errorf("not sound: %s", rep.Summary())
	}
	want := 20*20*10 + 2*math.Pi*125/3
	if got := g.Analyze().Volume(); math.Abs(got-want) > 5e-3*want {
		t.Errorf("volume %g, want %g", got, want)
	}
	if n := g.Note(); !strings.Contains(n, "made to meet") {
		t.Errorf("note %q", n)
	}
}
