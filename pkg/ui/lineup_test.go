package ui

import (
	"bytes"
	"testing"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestLineUpPaths lines dimensions up through Edit > Line Up Dimensions
// and through Constrain.LineUp: the same drawing, in one step of undo. A
// selection that can't be is refused with nothing changed.
func TestLineUpPaths(t *testing.T) {
	t.Parallel()
	draw := func() (*Application, *api.Doc, [2]api.Constraint, *[]platform.Response) {
		ss, p := newTestApp(t)
		d := api.NewDoc(ss.ScriptHost())
		a := d.Sketch.Line(api.V(0, 0, 0), api.V(30, 0, 0))
		b := d.Sketch.Line(api.V(40, 5, 0), api.V(80, 5, 0))
		cs := [2]api.Constraint{d.Constrain.Length(a, 30), d.Constrain.Length(b, 40)}
		cs[0].SetLabelOffset(api.V(0, -12, 0))
		cs[1].SetLabelOffset(api.V(2, 6, 0))
		return ss, d, cs, &p.DialogResponses
	}
	saved := func(ss *Application) []byte { return tlspr.Encode(ss.SK, tlspr.Options{}) }

	ss, _, cs, _ := draw()
	before := saved(ss)
	for _, c := range cs {
		ss.GW.MakeSelected(&Selection{Constraint: c.H})
	}
	ss.GW.MenuEdit(cmdLineUpDimensions)
	menu := saved(ss)
	if bytes.Equal(menu, before) {
		t.Error("nothing was lined up")
	}
	ss.UndoUndo()
	if !bytes.Equal(saved(ss), before) {
		t.Error("one undo doesn't take it back")
	}
	ss.UndoRedo()
	if !bytes.Equal(saved(ss), menu) {
		t.Error("redo doesn't make it again")
	}

	other, d, cs, _ := draw()
	d.Constrain.LineUp(cs[0], cs[1])
	if !bytes.Equal(saved(other), menu) {
		t.Error("the script's drawing differs from the menu's")
	}

	alone, _, cs, answers := draw()
	*answers = append(*answers, platform.ResponseOK)
	alone.GW.MakeSelected(&Selection{Constraint: cs[0].H})
	alone.GW.MenuEdit(cmdLineUpDimensions)
	if len(*answers) != 0 || !bytes.Equal(saved(alone), before) {
		t.Error("one dimension alone was not refused, or changed the drawing")
	}
}
