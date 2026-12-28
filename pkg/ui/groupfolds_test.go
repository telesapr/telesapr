package ui

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestTypedDepthHolds checks that a depth not held yet can be typed
// straight away, that doing so holds it, and that it is one step of undo.
func TestTypedDepthHolds(t *testing.T) {
	t.Parallel()
	r := blockRunner(t)
	sk := r.ss.SK
	g := sk.Group(sk.Active)
	if g.Extent != 0 {
		t.Fatalf("a new extrusion is held at %g", g.Extent)
	}
	free := g.MeasuredExtent(sk)
	r.step("click-tw [change] @ depth")
	r.settle()
	if w := r.ss.TW.window.(*headless.Window); w.EditorText != "20" {
		t.Errorf("the box opens with %q, want the depth it has, 20", w.EditorText)
	}
	r.step("edit 7.5")
	r.settle()
	if g = sk.Group(sk.Active); g.Extent != 7.5 {
		t.Errorf("after typing 7.5 the depth is held at %g", g.Extent)
	}
	r.step("key z ctrl")
	r.settle()
	if g = sk.Group(sk.Active); g.Extent != 0 || math.Abs(g.MeasuredExtent(sk)-free) > 1e-9 {
		t.Errorf("after one undo: held at %g, depth %g", g.Extent, g.MeasuredExtent(sk))
	}
}

// TestFoldsNameWhatIsSet checks that a folded row names the switches that
// are on, and that a fold opened stays open on the next screen.
func TestFoldsNameWhatIsSet(t *testing.T) {
	t.Parallel()
	r := blockRunner(t)
	sk, tw := r.ss.SK, r.ss.TW
	sk.Group(sk.Active).AllowRedundant = true
	sk.Group(sk.Active).Appearance = "metal"
	tw.Show()
	if !shows(r.ss, "advanced  redundant allowed [+]") || !shows(r.ss, "looks  metal [+]") {
		t.Error("the folds don't say what is set in them")
	}
	if shows(r.ss, "allow redundant constraints") {
		t.Error("the advanced switches are not folded")
	}
	r.step("click-tw [+] @ advanced")
	r.settle()
	r.step("click-tw home")
	r.settle()
	tw.shown.screen, tw.shown.group = screenGroupInfo, sk.Active
	tw.Show()
	if !shows(r.ss, "allow redundant constraints") {
		t.Error("the fold closed again on another screen")
	}
}

// TestCombineInWords cuts with the words of the screen.
func TestCombineInWords(t *testing.T) {
	t.Parallel()
	r := blockRunner(t)
	r.step("click-tw cut into the solid")
	r.settle()
	if g := r.ss.SK.Group(r.ss.SK.Active); g.MeshCombine != sketch.CombineDifference {
		t.Errorf("combine %v, want a difference", g.MeshCombine)
	}
}
