package ui

import (
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// blockRunner is a script runner with a rectangle extruded in it.
func blockRunner(t *testing.T) *uiScriptRunner {
	t.Helper()
	r := newUIScriptRunner(t)
	for _, line := range []string{"key r", "move 200 200", "down L 200 200", "up L 200 200", "move 380 330",
		"down L 380 330", "up L 380 330", "key esc", "key x shift"} {
		r.step(line)
		r.settle()
	}
	return r
}

// TestSelectionActions picks the top of a block: its screen names the
// face, offers what the context menu does, and a click on an entry makes
// the feature; "home" leaves the selection.
func TestSelectionActions(t *testing.T) {
	t.Parallel()
	r := blockRunner(t)
	do := func(line string) {
		t.Helper()
		r.step(line)
		r.settle()
	}
	do("click-face top face of g003-extrude")
	r.ss.TW.Show()
	for _, want := range []string{"FACE  top face of g003-extrude", "Shell Solid Open Here", "Sketch On Face"} {
		if !shows(r.ss, want) {
			t.Errorf("the face's screen doesn't show %q", want)
		}
	}
	var labels []string
	for _, a := range r.ss.GW.selectionActions(&r.ss.GW.gs) {
		labels = append(labels, a.label)
	}
	if !slices.Contains(labels, "Mirror in This Plane") || slices.Contains(labels, "Fillet Edges") {
		t.Errorf("the actions of a face are %q", labels)
	}

	do("click-tw home")
	if n := len(r.ss.GW.selection); n != 0 || r.ss.TW.shown.screen != screenListOfGroups {
		t.Errorf("after home: %d selected, screen %d", n, r.ss.TW.shown.screen)
	}

	do("click-face top face of g003-extrude")
	do("click-tw Shell Solid Open Here")
	sk := r.ss.SK
	if g := sk.Group(sk.Active); g == nil || g.Type != sketch.GroupShell {
		t.Errorf("the active group is %+v, want a shell", g)
	}
}

// TestSolidLinesAreEdges selects two of the lines an extrusion made: they
// are edges of its solid, and not only two directions.
func TestSolidLinesAreEdges(t *testing.T) {
	t.Parallel()
	r := blockRunner(t)
	n := 0
	sk := r.ss.SK
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Group == sk.Active && e.HasVector() && !e.IsNormal() && !e.IsFace() && n < 2 {
			r.ss.GW.MakeSelectedEntity(e.H)
			n++
		}
	}
	r.ss.TW.Show()
	if !shows(r.ss, "2 EDGES of the solid") || shows(r.ss, "TWO VECTORS") || !shows(r.ss, "Fillet Edges") {
		t.Error("two edges of the solid are not described as edges")
	}
}
