package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestPasteBetweenWindows copies a dimensioned line of a style of the
// user's in one window and pastes it in another, there and back: the line,
// its dimension and the style come along, and the window that copied last
// is the one pasted from.
func TestPasteBetweenWindows(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "telesapr", "clipboard.json")
	a, _ := newTestApp(t)
	b, _ := newTestApp(t)
	a.ClipboardFile, b.ClipboardFile = file, file

	if why := b.GW.commandUnavailable(cmdPaste); why == "" {
		t.Error("there is something to paste before anything is copied")
	}
	// The same number is another style in b.
	b.SK.StyleGet(b.SK.NewCustomStyle()).Name = "other"
	hs := a.SK.NewCustomStyle()
	a.SK.StyleGet(hs).Name, a.SK.StyleGet(hs).Width = "thick", 7

	d := api.NewDoc(a.ScriptHost())
	line := d.Sketch.Line(api.V(0, 0, 0), api.V(30, 0, 0))
	d.Constrain.Length(line, 30)
	a.SK.Request(line.H.Request()).Style = hs
	a.ScriptHost().Regenerate()
	copyLines := func(ss *Application) {
		ss.GW.ClearSelection()
		for i := range ss.SK.Requests {
			if r := &ss.SK.Requests[i]; r.Type == sketch.RequestLineSegment {
				ss.GW.MakeSelected(&Selection{Entity: r.H.Entity(0)})
			}
		}
		ss.GW.MenuClipboard(cmdCopy)
	}
	lines := func(ss *Application) (out []*sketch.Request) {
		for i := range ss.SK.Requests {
			if r := &ss.SK.Requests[i]; r.Type == sketch.RequestLineSegment {
				out = append(out, r)
			}
		}
		return out
	}
	copyLines(a)
	if why := b.GW.commandUnavailable(cmdPaste); why != "" {
		t.Fatalf("nothing to paste in the other window: %s", why)
	}
	b.GW.MenuClipboard(cmdPaste)
	b.GW.MenuClipboard(cmdPaste)
	got := lines(b)
	if len(got) != 2 {
		t.Fatalf("%d lines pasted, not 2", len(got))
	}
	for _, r := range got {
		if s := b.SK.StyleGet(r.Style); s.Name != "thick" || s.Width != 7 || r.Style != got[0].Style {
			t.Errorf("a pasted line has the style %q %v, %g wide", s.Name, r.Style, s.Width)
		}
	}
	n := 0
	for i := range b.SK.Constraints {
		if c := &b.SK.Constraints[i]; c.Type == core.ConstraintPtPtDistance && c.ValA == 30 {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d dimensions of 30 pasted, not 2", n)
	}

	// Back: two lines now, into the first window.
	copyLines(b)
	a.GW.MenuClipboard(cmdPaste)
	if got := lines(a); len(got) != 3 || got[2].Style != hs {
		t.Errorf("back in the first window there are %d lines, not 3, or the style is a new one", len(got))
	}

	// A file that isn't a clipboard leaves the one there is.
	if err := os.WriteFile(file, []byte(`{"Format":1,"Constraints":[{"PtA":{"V":7}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.GW.MenuClipboard(cmdPaste)
	if got := lines(a); len(got) != 5 {
		t.Errorf("after a damaged file there are %d lines, not 5", len(got))
	}
}
