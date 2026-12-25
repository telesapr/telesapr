package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// textPlatform is a platform with the system's clipboard, as a browser
// page's is, which the user has allowed it to read or is asked about.
type textPlatform struct {
	*headless.Platform
	system  *string
	allowed bool
	asked   int
}

func (p *textPlatform) WriteClipboard(text string) { *p.system = text }

func (p *textPlatform) ReadClipboard(ask bool) string {
	if ask && !p.allowed {
		p.asked++
	}
	if !ask && !p.allowed {
		return ""
	}
	return *p.system
}

// TestPasteFromSystemClipboard copies a line in one browser and pastes it
// in another, which shares no file with it: from the clipboard of the
// system, where text from elsewhere is left alone, and never asking the
// user while there is something of this browser's to paste.
func TestPasteFromSystemClipboard(t *testing.T) {
	t.Parallel()
	var system string
	app := func() (*Application, *textPlatform) {
		ss, p := newTestApp(t)
		tp := &textPlatform{Platform: p, system: &system}
		ss.Platform = tp
		ss.ClipboardFile = t.TempDir() + "/clipboard.json"
		return ss, tp
	}
	lines := func(ss *Application) (n int) {
		for i := range ss.SK.Requests {
			if ss.SK.Requests[i].Type == sketch.RequestLineSegment {
				n++
			}
		}
		return n
	}
	draw := func(ss *Application, n int) {
		var es []api.Entity
		d := api.NewDoc(ss.ScriptHost())
		for i := range n {
			es = append(es, d.Sketch.Line(api.V(0, float64(i), 0), api.V(30, float64(i), 0)))
		}
		ss.GW.ClearSelection()
		for _, e := range es {
			ss.GW.MakeSelected(&Selection{Entity: e.H})
		}
	}
	a, _ := app()
	b, bp := app()

	// Nothing to paste, or text of another program's: a message, and no
	// step of undo.
	for _, text := range []string{"", "hello", "{}", `{"Format":1}`, `[1,2]`, `{"Format":1,"Requests":[{"Type":99}]}`} {
		system = text
		if why := b.GW.commandUnavailable(cmdPaste); why != "" {
			t.Fatalf("Paste is greyed out before the clipboard is read: %s", why)
		}
		bp.DialogsShown, bp.DialogResponses = nil, []platform.Response{platform.ResponseOK, platform.ResponseOK}
		b.GW.MenuClipboard(cmdPaste)
		b.GW.MenuClipboard(cmdPasteTransform)
		if lines(b) != 0 || b.SK.Unsaved || len(bp.DialogsShown) != 2 ||
			!strings.Contains(bp.DialogsShown[0].Message, "Clipboard is empty") {
			t.Errorf("pasting %q: %d lines, unsaved %v, %d messages", text, lines(b), b.SK.Unsaved, len(bp.DialogsShown))
		}
	}

	draw(a, 1)
	a.GW.MenuClipboard(cmdCopy)
	b.GW.MenuClipboard(cmdPaste)
	if lines(b) != 1 {
		t.Fatalf("%d lines pasted in another browser, not 1", lines(b))
	}

	// Two lines now, which b sees only once it may read them unasked.
	draw(a, 2)
	a.GW.MenuClipboard(cmdCopy)
	asked := bp.asked
	b.GW.MenuClipboard(cmdPaste)
	if lines(b) != 2 || bp.asked != asked {
		t.Errorf("%d lines after a second paste, not 2, or the user was asked", lines(b))
	}
	bp.allowed = true
	b.GW.MenuClipboard(cmdPaste)
	if lines(b) != 4 {
		t.Errorf("%d lines once the clipboard may be read, not 4", lines(b))
	}

	// Text from elsewhere leaves what was copied last, and so does what
	// was pasted already once a script has copied something here.
	system = "hello"
	b.GW.MenuClipboard(cmdPaste)
	if lines(b) != 6 {
		t.Errorf("%d lines with other text on the clipboard, not 6", lines(b))
	}
	draw(a, 1)
	a.GW.MenuClipboard(cmdCopy)
	b.GW.MenuClipboard(cmdPaste)
	d := api.NewDoc(b.ScriptHost())
	d.Edit.Copy(d.Sketch.Line(api.V(0, 0, 0), api.V(5, 0, 0)), d.Sketch.Line(api.V(0, 1, 0), api.V(5, 1, 0)))
	b.GW.MenuClipboard(cmdPaste)
	if lines(b) != 11 {
		t.Errorf("%d lines after a script's copy, not 11", lines(b))
	}
}
