package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/sketch"
)

func TestFindCommands(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	labels := ss.CommandLabels()
	if len(labels) < 100 || labels[0] != "File > New" {
		t.Fatalf("%d labels, first %q", len(labels), labels[0])
	}
	for _, l := range labels {
		if strings.Contains(l, "&") || strings.Contains(l, "Open Recent") || strings.Contains(l, "Link Recent") {
			t.Errorf("label %q", l)
		}
	}
	if got := ss.ScriptHost().Commands(); len(got) != len(labels) {
		t.Errorf("the script host has %d commands, want %d", len(got), len(labels))
	}
	names := func(q string) string {
		var out []string
		for _, e := range ss.findCommands(q) {
			out = append(out, e.label)
		}
		return strings.Join(out, "; ")
	}
	if got := names("zoom fit"); got != "View > Zoom To Fit" {
		t.Errorf("zoom fit: %s", got)
	}
	if got := names("EXTRUDE"); got != "Features > Extrude" {
		t.Errorf("EXTRUDE: %s", got)
	}
	// An entry whose name starts with the words comes first.
	// With nothing selected, Select Edge Chain and the export of the
	// selection can't run: they come after what can, and Select All is
	// first.
	if got := names("sel"); !strings.HasPrefix(got, "Edit > Select All; ") ||
		!strings.HasSuffix(got, "; Edit > Select Edge Chain; "+
			"File > Export > 2d Selection (.pdf, .eps, .svg, .dxf, .plt, .ngc)...; Edit > Snap Selection to Grid") {
		t.Errorf("sel: %s", got)
	}
	// Other words for a command find it, after what the label says.
	for q, want := range map[string]string{
		"round":        "Features > Fillet Edges",
		"pocket":       "Features > Extrude",
		"drill":        "Features > Hole",
		"array polar":  "Features > Step Rotating",
		"settings":     "Edit > Preferences...",
		"features cut": "Features > Hole",
	} {
		if got := names(q); !strings.Contains(got, want) {
			t.Errorf("%s: %s", q, got)
		}
	}
	// What can run comes first, for Enter runs the first: with nothing
	// selected, Edit > Cut can't. Among those that can, the label's matches
	// come before another word's.
	if got := names("cut"); strings.HasPrefix(got, "Edit > Cut") || !strings.Contains(got, "Edit > Cut") {
		t.Errorf("cut, with nothing selected: %s", got)
	}
	for _, q := range []string{"cut", "round", "copy", "plane", "selection", "e"} {
		greyed, other := false, false
		for _, e := range ss.findCommands(q) {
			grey, word := ss.GW.commandUnavailable(e.cmd) != "", !e.byLabel([]string{q})
			if greyed && !grey {
				t.Errorf("%s: %s can run, and comes after one that can't: %s", q, e.label, names(q))
			}
			if grey == greyed && other && !word {
				t.Errorf("%s: another word's match before %s: %s", q, e.label, names(q))
			}
			greyed, other = grey, word
		}
	}
	if got := names("  "); got != "" {
		t.Errorf("blank: %s", got)
	}
	if got := names("no such thing"); got != "" {
		t.Errorf("nothing: %s", got)
	}
}

// TestCommandWords checks that each further word is for a command the
// menu has, and is written as the search looks for it.
func TestCommandWords(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	has := map[Command]bool{}
	for _, e := range ss.commandEntries() {
		has[e.cmd] = true
	}
	for cmd, words := range commandWords {
		if !has[cmd] {
			t.Errorf("%q are words for command %d, which no menu has", words, cmd)
		}
		if words != strings.ToLower(words) {
			t.Errorf("%q: the search looks for lower case", words)
		}
	}
}

func TestRunCommand(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	if err := ss.RunCommand("view > dimension units > dimensions in inches"); err != nil {
		t.Fatal(err)
	}
	if ss.MmPerUnit() != 25.4 {
		t.Errorf("units %v", ss.MmPerUnit())
	}
	if err := ss.RunCommand("Dimensions in Millimeters"); err != nil {
		t.Fatal(err)
	}
	if ss.MmPerUnit() != 1 {
		t.Errorf("units %v", ss.MmPerUnit())
	}
	if err := ss.RunCommand("Frobnicate"); err == nil || !strings.Contains(err.Error(), "no command") {
		t.Errorf("unknown: %v", err)
	}
	// A name two entries share is ambiguous.
	ss.menu = append(append([]menuEntry(nil), menuTable...),
		menuEntry{0, "&Extra", cmdNone, 0, kn, nil},
		menuEntry{1, "Zoom To &Fit", cmdZoomToFit, 0, kn, mView})
	if err := ss.RunCommand("zoom to fit"); err == nil || !strings.Contains(err.Error(), "View > Zoom To Fit or Extra > Zoom To Fit") {
		t.Errorf("ambiguous: %v", err)
	}
	if err := ss.RunCommand("Extra > Zoom To Fit"); err != nil {
		t.Error(err)
	}
}

// The search screen: Enter lists, Enter again runs the first, one match
// or many.
func TestCommandSearchScreen(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	tw := ss.TW
	w := tw.window.(*headless.Window)
	ss.MenuFindCommand()
	if tw.shown.screen != screenCommands || !w.EditorVisible {
		t.Fatalf("screen %d, editor %v", tw.shown.screen, w.EditorVisible)
	}
	w.FinishEditing("feet")
	tw.Show()
	if ss.MmPerUnit() == 25.4 || tw.shown.screen != screenCommands || !w.EditorVisible {
		t.Fatalf("a single match ran before it was shown: units %v, screen %d", ss.MmPerUnit(), tw.shown.screen)
	}
	w.FinishEditing("feet")
	tw.Show()
	if ss.MmPerUnit() != 25.4 || tw.shown.screen == screenCommands {
		t.Fatalf("a single match didn't run: units %v, screen %d", ss.MmPerUnit(), tw.shown.screen)
	}

	ss.MenuFindCommand()
	w.FinishEditing("dimensions in")
	tw.Show()
	if !w.EditorVisible || !shows(ss, "View > Dimension Units > Dimensions in Millimeters") || !shows(ss, "(Enter)") {
		t.Fatal("the matches are not listed with the editor open")
	}
	w.FinishEditing("dimensions in")
	tw.Show()
	if ss.MmPerUnit() != 1 {
		t.Errorf("the second Enter didn't run the first match: units %v", ss.MmPerUnit())
	}

	ss.MenuFindCommand()
	w.FinishEditing("qqq")
	tw.Show()
	if !shows(ss, "No command matches 'qqq'.") {
		t.Error("no message for no match")
	}
	w.FinishEditing("dimensions in")
	tw.Show()
	// The first click closes the editor, as everywhere in the window.
	clickText(t, ss, "View > Dimension Units > Dimensions in Inches")
	clickText(t, ss, "View > Dimension Units > Dimensions in Inches")
	if ss.MmPerUnit() != 25.4 {
		t.Errorf("a click didn't run it: units %v", ss.MmPerUnit())
	}
	// Edit > Cut can't run with nothing selected: Enter runs what is first
	// of those that can. "cut" is in its name, and no other word for it.
	ss.MenuFindCommand()
	w.FinishEditing("cut")
	tw.Show()
	if !shows(ss, "Edit > Cut") || !shows(ss, "(Enter)") || shows(ss, "another word for these") {
		t.Error("cut: no entry to run is first, or it is called another word for them")
	}
	w.FinishEditing("round")
	tw.Show()
	if !shows(ss, "'round' is another word for these") {
		t.Error("round is not called another word for them")
	}
	ss.MenuFindCommand()
	tw.Show()
	if !shows(ss, "Type words of a menu entry") {
		t.Error("no help on an empty search")
	}
}

// The measure mode labels what the selection measures.
func TestMeasureMode(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "testdata", "tlspr", "golden", "request", "line_segment", "normal.tlspr")
	ss, _ := newTestApp(t)
	loadModel(t, ss, path)
	var line *core.Entity
	for i := range ss.SK.Entities {
		if e := &ss.SK.Entities[i]; e.Type == core.EntityLineSegment {
			line = e
		}
	}
	ss.GW.MakeSelectedEntity(line.H)
	if _, _, ok := ss.measureLabel(); ok {
		t.Fatal("a label with the mode off")
	}
	if err := ss.RunCommand("Measure Selection"); err != nil {
		t.Fatal(err)
	}
	label, _, ok := ss.measureLabel()
	m, _ := ss.SK.Measure(line.H)
	if !ok || label != "length "+ss.MmToString(m.Value, false) {
		t.Fatalf("label %q %v", label, ok)
	}
	var b strings.Builder
	rc := newRecordingCanvas(&b)
	rc.camera = ss.GW.Camera()
	rc.SetBitmapFont(ss.GW.bitmapFont())
	ss.GW.Draw(rc)
	if !strings.Contains(b.String(), label) {
		t.Error("the label isn't drawn")
	}
	// Two points and a line: their distance along it.
	ss.GW.MakeSelectedEntity(line.Point[0])
	ss.GW.MakeSelectedEntity(line.Point[1])
	if label, _, _ := ss.measureLabel(); !strings.HasPrefix(label, "projected distance ") {
		t.Errorf("label %q for a line and its two points", label)
	}
	// What it can't measure has no label.
	ss.GW.ClearSelection()
	ss.GW.MakeSelectedEntity(line.Normal)
	if label, _, ok := ss.measureLabel(); ok {
		t.Errorf("label %q for a normal", label)
	}
	ss.GW.ClearSelection()
	if _, _, ok := ss.measureLabel(); ok {
		t.Error("a label for nothing")
	}
	ss.MenuMeasure()
	if ss.GW.measuring {
		t.Error("the mode didn't turn off")
	}
}

// The unit is the document's: a change keeps sizes as one undo step,
// says which parameters now count in the new unit, sets the unit of new
// documents, and a file opens in its own unit.
func TestDocumentUnitsInterface(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	sk := ss.SK
	if err := sk.AddParameter("w", "0.5"); err != nil {
		t.Fatal(err)
	}
	hg := ss.GW.activeGroupH()
	hr := sk.AddRequest(sketch.Request{Type: sketch.RequestLineSegment, Group: hg, Workplane: hg.Entity(0)})
	sk.GenerateAll()
	hc := sk.AddConstraint(core.Constraint{
		Type: core.ConstraintPtPtDistance, Group: hg, Workplane: hg.Entity(0),
		PtA: hr.Entity(1), PtB: hr.Entity(2), ValA: 1})
	ss.SetDocumentUnits(core.UnitInches)
	if sk.Units != core.UnitInches || ss.ViewUnits != core.UnitInches || ss.DefaultUnits != core.UnitInches {
		t.Fatalf("units %v view %v default %v", sk.Units, ss.ViewUnits, ss.DefaultUnits)
	}
	if err := sk.SetConstraintText(hc, "w*2"); err != nil {
		t.Fatal(err)
	}
	undo := sk.Undo.Cnt
	p.DialogResponses = append(p.DialogResponses, platform.ResponseOK)
	ss.SetDocumentUnits(core.UnitMM)
	if sk.Undo.Cnt != undo+1 || !sk.Unsaved {
		t.Errorf("undo steps %d, was %d; unsaved %v", sk.Undo.Cnt, undo, sk.Unsaved)
	}
	last := p.DialogsShown[len(p.DialogsShown)-1]
	if !strings.Contains(last.Message+last.Description, "w") || !strings.Contains(last.Message+last.Description, "mm") {
		t.Errorf("message %q %q", last.Message, last.Description)
	}
	if got := sk.Constraint(hc).Expr; got != "(w*2)*25.4" {
		t.Errorf("expression %q", got)
	}
	ss.UndoUndo()
	if ss.SK.Units != core.UnitInches || ss.ViewUnits != core.UnitInches {
		t.Errorf("undo: units %v view %v", ss.SK.Units, ss.ViewUnits)
	}
	ss.SetDocumentUnits(core.UnitInches) // no change, no step
	if ss.SK.Undo.Cnt != undo {
		t.Errorf("a change to the same unit made a step")
	}

	// A new document starts in the last unit chosen; a file opens in
	// its own.
	path := filepath.Join(t.TempDir(), "inch.tlspr")
	if ss.SaveToFile(path) != nil {
		t.Fatal("save failed")
	}
	p.DialogResponses = append(p.DialogResponses, platform.ResponseOK)
	ss.SetDocumentUnits(core.UnitMeters)
	ss.NewFile()
	if ss.SK.Units != core.UnitMeters || ss.ViewUnits != core.UnitMeters {
		t.Errorf("a new file is in %v, view %v", ss.SK.Units, ss.ViewUnits)
	}
	if ss.Load(path) != nil {
		t.Fatal("load failed")
	}
	if ss.SK.Units != core.UnitInches || ss.ViewUnits != core.UnitInches {
		t.Errorf("the file opened in %v, view %v", ss.SK.Units, ss.ViewUnits)
	}
	tw := ss.TW
	ss.MenuParameters()
	tw.Show()
	if !shows(ss, "counts in the document's unit, in;") {
		t.Error("the parameters screen doesn't name the unit")
	}

}

// TestAcceleratorsDistinct guards against two commands on one key: the
// first in the table would take it and the other's shortcut, though
// shown in its menu, would do nothing.
func TestAcceleratorsDistinct(t *testing.T) {
	t.Parallel()
	seen := map[int]string{}
	check := func(accel int, label string) {
		if accel == 0 {
			return
		}
		if other, ok := seen[accel]; ok {
			t.Errorf("%s and %s share an accelerator (%#x)", other, label, accel)
		}
		seen[accel] = label
	}
	for _, m := range menuTable {
		check(m.accel, m.label)
	}
	for _, a := range accelAliases {
		check(a.accel, fmt.Sprintf("the alias of command %d", a.cmd))
	}
}

func TestRedoCtrlShiftZ(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	ss.UndoRemember()
	ss.SK.Groups[len(ss.SK.Groups)-1].Name = "changed"
	ss.UndoUndo()
	if ss.SK.Redo.Cnt != 1 {
		t.Fatalf("redo stack %d after undo", ss.SK.Redo.Cnt)
	}
	ss.GW.KeyboardEvent(platform.KeyboardEvent{Type: platform.KeyPress, Key: platform.KeyCharacter,
		Chr: 'z', ControlDown: true, ShiftDown: true})
	if ss.SK.Redo.Cnt != 0 || ss.SK.Groups[len(ss.SK.Groups)-1].Name != "changed" {
		t.Errorf("Ctrl+Shift+Z did not redo: redo stack %d", ss.SK.Redo.Cnt)
	}
}

// TestFormerCommandLabels checks that a script written against the
// menus as they were still finds each entry that moved, and that no
// former label is now the label of a different entry.
func TestFormerCommandLabels(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	byCmd := map[Command]string{}
	for _, e := range ss.commandEntries() {
		byCmd[e.cmd] = strings.ToLower(e.label)
	}
	for label, cmd := range formerCommandLabels {
		now, ok := byCmd[cmd]
		if !ok {
			t.Errorf("%q: command %d is in no menu", label, cmd)
			continue
		}
		if now == label {
			t.Errorf("%q is still the entry's label; it need not be kept", label)
		}
	}
	if err := ss.RunCommand("Edit > Configuration..."); err != nil {
		t.Fatal(err)
	}
	if ss.TW.shown.screen != screenConfiguration {
		t.Errorf("the former label of Preferences shows screen %d", ss.TW.shown.screen)
	}
}

func TestViewShowMenu(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	gw := ss.GW
	item := func(cmd Command) bool {
		t.Helper()
		it, ok := gw.showMenuItems[cmd]
		if !ok {
			t.Fatalf("no menu item for command %d", cmd)
		}
		return it.(*headless.MenuItem).Active
	}
	was := gw.show.Normals
	if err := ss.RunCommand("View > Show > Normals"); err != nil {
		t.Fatal(err)
	}
	if gw.show.Normals == was || item(cmdShowNormals) != gw.show.Normals {
		t.Errorf("normals %v, menu %v; were %v", gw.show.Normals, item(cmdShowNormals), was)
	}
	// The property browser's icon changes the same field; the menu follows.
	gw.ToggleBool(&gw.show.Normals)
	if item(cmdShowNormals) != gw.show.Normals {
		t.Errorf("the menu did not follow the icon")
	}
	if err := ss.RunCommand("Dimensions Only"); err != nil {
		t.Fatal(err)
	}
	if gw.showConstraints != sCMShowDim || !item(cmdShowConstraintsDim) || item(cmdShowConstraintsAll) {
		t.Errorf("constraints mode %d", gw.showConstraints)
	}
	if err := ss.RunCommand("Hidden Lines Visible"); err != nil {
		t.Fatal(err)
	}
	if gw.drawOccludedAs != occludedVisible || !item(cmdShowOccludedVisible) {
		t.Errorf("occluded mode %d", gw.drawOccludedAs)
	}
}

// TestCommandsListedAsTyped types part of a name: the matches are listed
// with no Enter, and one Enter runs the first, since it was seen.
func TestCommandsListedAsTyped(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	do := func(line string) {
		t.Helper()
		r.step(line)
		r.settle()
	}
	do("menu Edit|Find Command...")
	do("type rect")
	if !shows(r.ss, "Sketch > Rectangle") {
		t.Fatal("nothing is listed while typing")
	}
	if r.ss.GW.pending.description != "" {
		t.Fatal("a command ran before Enter")
	}
	do("edit rect")
	if !strings.Contains(r.ss.GW.pending.description, "rectangle") {
		t.Errorf("Enter on the text listed runs %q", r.ss.GW.pending.description)
	}
}
