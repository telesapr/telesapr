package api

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// A pin drawn a few hundredths over a bore's size, closer than the chord
// tolerance but further than a tenth of it, is united with the plate:
// as drawn, the two sides cut each other in curves the mesh cannot tell
// apart, and the Boolean failed or left the mesh open. The pin is made to
// fill the bore, the group saying by how much (roadmap K3). Since
// 2026-12-06 a pin 0.6 of the tolerance over is made as drawn: its circle
// on the plate's top, within the sag of the bore's chords, is put on the
// top by the bore's arc, and nothing is moved. So is one 0.3 over since
// 2026-12-14: where the bore's chords cross the pin, the bore does not.
func TestPinOverBoreFused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		f     float64
		fused bool
	}{{0.15, true}, {0.3, false}, {0.6, false}} {
		d, _ := plateWithHole(t, 10)
		var chord float64
		d.With(func(sk *sketch.Sketch) { chord = sk.Tol().ChordTolMm() })
		gap := c.f * chord
		d.Features.SketchIn(d.Workplane("XY"), "pin")
		d.Sketch.Circle(V(0, 0, 0), 5+gap)
		g := d.Features.Extrude(14, "pin")
		if p := g.Problem(); p != "" {
			t.Fatalf("gap %g of chord %g: %s", gap, chord, p)
		}
		if rep := g.Analyze().Check(); !rep.Sound() {
			t.Errorf("gap %g of chord %g: not sound: %s", gap, chord, rep.Summary())
		}
		// The plate with the bore filled, and 4 mm of pin past it, of the
		// bore's size where it was fused and of its own as drawn.
		r := 5.0
		if !c.fused {
			r += gap
		}
		want := 30*30*10 + math.Pi*r*r*4
		if got := g.Analyze().Volume(); math.Abs(got-want) > 2e-3*want {
			t.Errorf("gap %g of chord %g: volume %g, want %g", gap, chord, got, want)
		}
		if n := g.Note(); strings.Contains(n, "made to meet") != c.fused {
			t.Errorf("gap %g of chord %g: note %q, fused %v", gap, chord, n, c.fused)
		}
	}
}
