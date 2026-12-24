package api

import (
	"math"
	"testing"
)

// A rectangle copied and pasted moved, and turned, lands where asked
// with its constraints; each paste is one undo step.
func TestCopyPaste(t *testing.T) {
	t.Parallel()
	d := New()
	step := d.Host().(*SketchHost).BeginEval
	d.Features.SketchIn(d.Workplane("XY"), "")
	sides := d.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))
	before := len(d.Active().Constraints())
	d.Edit.Copy(sides...)

	step()
	moved := d.Edit.Paste(V(100, 0, 0), 0, 1)
	if len(moved) != 4 {
		t.Fatalf("pasted %d entities, want 4", len(moved))
	}
	if got := len(d.Active().Constraints()); got != 2*before {
		t.Errorf("%d constraints after the paste, want %d", got, 2*before)
	}
	near := func(p, want Vec) bool { return p.DistanceTo(want) < 1e-6 }
	found := false
	for _, e := range moved {
		found = found || near(e.Start().Pos(), V(100, 0, 0)) || near(e.End().Pos(), V(100, 0, 0))
	}
	if !found {
		t.Error("no pasted line starts or ends at (100, 0, 0)")
	}

	step()
	turned := d.Edit.Paste(V(0, 0, 0), 90, 1)
	found = false
	for _, e := range turned {
		found = found || near(e.Start().Pos(), V(-20, 40, 0)) || near(e.End().Pos(), V(-20, 40, 0))
	}
	if !found {
		t.Error("the rectangle turned a quarter about the origin has no corner at (-20, 40, 0)")
	}

	step()
	if !d.Edit.Undo() || len(d.Active().Constraints()) != 2*before {
		t.Errorf("undo of the turned paste left %d constraints", len(d.Active().Constraints()))
	}

	failsWith(t, "scale of 0", func() { d.Edit.Paste(V(0, 0, 0), 0, 0) })
	d.Sketch.Anywhere3D()
	failsWith(t, "in a workplane", func() { d.Edit.Copy(sides...) })
}

// A difference between two lengths grows with a scaled paste, as a
// length does, and stays the difference it is in a mirrored one.
func TestPasteScalesDifference(t *testing.T) {
	t.Parallel()
	for _, scale := range []float64{2, -2} {
		d := New()
		d.Features.SketchIn(d.Workplane("XY"), "")
		a, b := d.Sketch.Line(V(0, 0, 0), V(30, 0, 0)), d.Sketch.Line(V(0, 10, 0), V(20, 10, 0))
		d.Constrain.Difference(a, b, 10)
		d.Edit.Copy(a, b)
		pasted := d.Edit.Paste(V(0, 50, 0), 0, scale)
		d.Edit.Regen()
		if len(pasted) != 2 || !d.Active().Solved() || !near(pasted[0].Length(), 60) || !near(pasted[1].Length(), 40) {
			t.Errorf("30 and 20 pasted at %g: lengths %g and %g, want 60 and 40", scale, pasted[0].Length(), pasted[1].Length())
		}
	}
}

// Pasting by what is no finite number is refused, and draws nothing.
func TestPasteRefusesInfinite(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Edit.Copy(d.Sketch.Line(V(0, 0, 0), V(10, 0, 0)))
	n := len(d.Active().Entities())
	inf := math.Inf(1)
	for name, paste := range map[string]func(){
		"move":  func() { d.Edit.Paste(V(inf, 0, 0), 0, 1) },
		"angle": func() { d.Edit.Paste(V(5, 0, 0), inf, 1) },
		"scale": func() { d.Edit.Paste(V(5, 0, 0), 0, math.NaN()) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: an infinite one was taken", name)
				}
			}()
			paste()
		}()
	}
	if got := len(d.Active().Entities()); got != n {
		t.Errorf("%d entities after the refusals, %d before", got, n)
	}
}
