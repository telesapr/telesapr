package ui

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/golden"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestRoundCornersMatchesScript: the points of three corners selected
// and Tangent Arc at Point chosen round them in one step, and save the
// file that a script's TangentArcs does.
func TestRoundCornersMatchesScript(t *testing.T) {
	t.Parallel()
	corners := func(doc *api.Doc) []api.Entity {
		ls := doc.Sketch.Polyline(false, api.V(-30, -10, 0), api.V(-20, 20, 0), api.V(14, 12, 0), api.V(4, -16, 0), api.V(40, -6, 0))
		return []api.Entity{ls[0].End(), ls[1].End(), ls[2].End()}
	}
	win, p := newTestApp(t)
	win.TangentArcManual, win.TangentArcRadius, win.TangentArcFree, win.TangentArcModify = true, 3, true, true
	wdoc := api.NewDoc(win.ScriptHost())
	for _, c := range corners(wdoc) {
		win.GW.MakeSelectedEntity(c.H)
	}
	undo := win.SK.Undo.Cnt
	win.GW.ActivateCommand(cmdTangentArc)
	wdoc.Edit.Regen()
	if len(p.DialogsShown) != 0 || win.SK.Undo.Cnt != undo+1 || !wdoc.Active().Solved() {
		t.Fatalf("%d messages, %d undo steps, solved %v", len(p.DialogsShown), win.SK.Undo.Cnt-undo, wdoc.Active().Solved())
	}

	scr, _ := newTestApp(t)
	sdoc := api.NewDoc(scr.ScriptHost())
	sdoc.Sketch.TangentArcs(corners(sdoc), 3, true)
	sdoc.Edit.Regen()
	got, want := tlspr.Encode(win.SK, tlspr.Options{}), tlspr.Encode(scr.SK, tlspr.Options{})
	if string(got) != string(want) {
		t.Errorf("the window and the script save different files, at %s", golden.FirstDifference(want, got))
	}
	arcs := 0
	for _, e := range wdoc.Active().Entities() {
		if e.Kind() == "arc" {
			arcs++
		}
	}
	if arcs != 3 {
		t.Errorf("%d arcs, want 3", arcs)
	}
}
