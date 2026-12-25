package ui

import (
	"testing"
)

// A fillet made at a size other than the one asked for, the nearest the
// kernel can cut (topo.FilletPicksMade), is marked "(note)" in the list
// of groups and says why on its screen: one whose foot touches a pocket's
// floor, as in pkg/script/api's TestFilletNoteSaysSize.
func TestFilletNoteShown(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	scriptConsole(t, ss,
		`doc.Edit.SetChordTolerance(0.01)`,
		`h := 40 - math.Sqrt(20*20-15*15)`,
		`doc.Features.Sketch3D("beside")`,
		`doc.Features.SketchIn(doc.Sketch.NewWorkplane(V(0, -10, 0), V(0, 0, 1), V(1, 0, 0)), "")`,
		`doc.Sketch.Line(V(-15, -10, h), V(-15, -10, 0))`,
		`doc.Sketch.Line(V(-15, -10, 0), V(15, -10, 0))`,
		`doc.Sketch.Line(V(15, -10, 0), V(15, -10, h))`,
		`doc.Sketch.Arc(V(0, -10, 40), V(15, -10, h), V(-15, -10, h))`,
		`doc.Features.Extrude(20, "block")`,
		`doc.Features.Sketch3D("over")`,
		`doc.Features.SketchIn(doc.Sketch.NewWorkplane(V(0, 0, 18), V(1, 0, 0), V(0, 1, 0)), "")`,
		`doc.Sketch.Rect(V(-8, -3, 18), V(8, 3, 18))`,
		`pocket := doc.Features.Extrude(12, "pocket")`,
		`pocket.SetCombine(Difference)`,
		`f := doc.Features.FilletSolid([]SolidEdge{pocket.Solid().EdgeAt(V(0, 3, 20))}, 2, "round")`,
	)
	sk := ss.SK
	g := sk.Group(sk.Active)
	if g == nil || g.Name != "round" {
		t.Fatalf("the active group is %+v, want the fillet", g)
	}
	if g.Problem.Msg != "" || g.Note == "" {
		t.Fatalf("problem %q, notice %q: want the fillet made, with a notice", g.Problem.Msg, g.Note)
	}
	ss.TW.GoToScreen(screenListOfGroups)
	ss.TW.Show()
	if !shows(ss, "round (note)") {
		t.Error("the fillet's row in the list of groups isn't marked (note)")
	}
	ss.TW.shown.screen, ss.TW.shown.group = screenGroupInfo, g.H
	ss.TW.Show()
	if !shows(ss, "Note: "+g.Note) {
		t.Errorf("the fillet's screen doesn't say %q", g.Note)
	}
}
