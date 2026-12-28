package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// clickText clicks the first place the text window shows s, as the
// mouse would; it fails the test if s isn't shown.
func clickText(t *testing.T, ss *Application, s string) {
	t.Helper()
	tw := ss.TW
	for _, line := range unwrappedLines(tw) {
		before, _, ok := strings.Cut(string(line.text), s)
		if !ok {
			continue
		}
		at := len([]rune(before))
		r, col := line.row[at], line.col[at]
		x := float64(leftMargin + col*charWidth + charWidth/2)
		y := float64((tw.lines[r].top-tw.scrollPos)*(lineHeight/2) + lineHeight/2)
		w := tw.window.(*headless.Window)
		w.Mouse(platform.MouseEvent{Type: platform.MouseMotion, X: x, Y: y})
		w.Mouse(platform.MouseEvent{Type: platform.MousePress, X: x, Y: y, Button: platform.ButtonLeft})
		return
	}
	t.Fatalf("text window doesn't show %q", s)
}

// TestTextWindowLinks follows links in the property browser, and edits
// a group's name through the edit control.
func TestTextWindowLinks(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	if !loadModel(t, ss, filepath.Join("..", "..", "testdata", "tlspr", "golden", "group", "translate_nd", "normal.tlspr")) {
		t.Fatal("load failed")
	}
	tw := ss.TW
	w := tw.window.(*headless.Window)
	if w.Title != "Property Browser" {
		t.Errorf("text window title %q", w.Title)
	}

	clickText(t, ss, "g002-sketch-in-plane")
	if tw.shown.screen != screenGroupInfo || tw.shown.group.V != 2 {
		t.Fatalf("after clicking the group: screen %d group %v", tw.shown.screen, tw.shown.group)
	}

	clickText(t, ss, "rename")
	if !w.EditorVisible || w.EditorText != "sketch-in-plane" {
		t.Fatalf("editor visible %v with %q", w.EditorVisible, w.EditorText)
	}
	w.FinishEditing("renamed")
	if name := ss.SK.Group(tw.shown.group).Name; name != "renamed" {
		t.Errorf("group name %q", name)
	}
	if w.EditorVisible {
		t.Error("editor still visible")
	}
	ss.TW.Show()

	clickText(t, ss, "home")
	tw.Show()
	if tw.shown.screen != screenListOfGroups {
		t.Fatalf("screen %d after home", tw.shown.screen)
	}
	clickText(t, ss, "g002-renamed")

	// The configuration takes a new chord tolerance.
	clickText(t, ss, "home")
	tw.Show()
	clickText(t, ss, "preferences")
	tw.Show()
	tw.ScreenTogglePreferences(0, uint32(prefDisplay))
	tw.Show()
	clickText(t, ss, "[change]; ")
	chordTol := ss.ChordTol
	w.FinishEditing("0.25")
	if ss.ChordTol != 0.25 {
		t.Errorf("chord tolerance %v, was %v", ss.ChordTol, chordTol)
	}

	// Rendering doesn't fail.
	w.Width, w.Height = 400, 500
	w.Render()
	if w.Frame == nil {
		t.Fatal("no frame")
	}
}
