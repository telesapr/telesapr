package ui

import (
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// fieldRunner is blockRunner on its extrusion's screen.
func fieldRunner(t *testing.T) (*uiScriptRunner, func(...string)) {
	t.Helper()
	r, do := waitRunner(t)
	do("click-tw home", "click-tw g003-extrude")
	return r, do
}

// TestTabGoesThroughFields types a depth and goes on with Tab: the depth
// is taken and the draft opened, then the field a draft adds, and Shift+Tab
// goes back.
func TestTabGoesThroughFields(t *testing.T) {
	t.Parallel()
	r, do := fieldRunner(t)
	g := r.ss.SK.Group(r.ss.SK.Active)
	do("click-tw <field> @ depth")
	if r.ss.TW.edit.meaning != editGroupExtent {
		t.Fatalf("the depth's field edits %d", r.ss.TW.edit.meaning)
	}
	do("tab 12")
	if r.ss.TW.edit.meaning != editGroupDraft || !r.tw().EditorVisible {
		t.Fatalf("after Tab the editor, shown %v, edits %d", r.tw().EditorVisible, r.ss.TW.edit.meaning)
	}
	do("tab 5")
	if g.ValC != 5 {
		t.Errorf("draft %g", g.ValC)
	}
	// With a draft there is a row more, the plane it leans from.
	if r.ss.TW.edit.meaning == editGroupExtent {
		t.Error("Tab went past the field the draft added")
	}
	do("backtab")
	if r.ss.TW.edit.meaning != editGroupDraft {
		t.Errorf("Shift+Tab edits %d", r.ss.TW.edit.meaning)
	}
	do("key esc")
	if !shows(r.ss, "12.00") || !shows(r.ss, "5 deg") {
		t.Error("the values typed are not shown")
	}
}

// TestTabPastADepthLeavesItFree goes through the fields and types
// nothing: the depth stays free, and there is nothing to undo.
func TestTabPastADepthLeavesItFree(t *testing.T) {
	t.Parallel()
	r, do := fieldRunner(t)
	undo := r.ss.SK.Undo.Cnt
	do("click-tw <field> @ depth", "tab", "tab", "backtab", "key esc")
	if d := r.ss.SK.Undo.Cnt; d != undo {
		t.Errorf("%d steps to undo, was %d", d, undo)
	}
	if shows(r.ss, checkTrue+" held") {
		t.Error("the depth is held")
	}
}

// TestEveryFieldOpensTheEditor clicks every field of every screen the
// fixtures show: each opens the editor, over itself.
func TestEveryFieldOpensTheEditor(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../../testdata/ui/*.tlspr")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	seen := 0
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			ss := New(headless.New())
			ss.LoadSettings()
			loadModel(t, ss, f)
			tw, w := ss.TW, ss.TW.window.(*headless.Window)
			for i := range ss.SK.GroupOrder {
				tw.GoToScreen(screenGroupInfo)
				tw.shown.group = ss.SK.GroupOrder[i]
				tw.foldOpen[foldLooks], tw.foldOpen[foldAdvanced] = true, true
				tw.Show()
				for k := range tw.fields() {
					s := tw.fields()[k]
					name := string(tw.lines[s.row].text[:60])
					tw.clickLink(s.row, s.c0)
					if !w.EditorVisible {
						t.Errorf("no editor for the field at %d of %q", s.c0, name)
						continue
					}
					if x := float64(leftMargin + (s.c0+1)*charWidth); w.EditorX != x {
						t.Errorf("the editor of %q is at %g, the field at %g", name, w.EditorX, x)
					}
					tw.HideEditControl()
					tw.edit.meaning = editNothing
					seen++
				}
			}
		})
	}
	if seen == 0 {
		t.Error("no field was seen")
	}
}
