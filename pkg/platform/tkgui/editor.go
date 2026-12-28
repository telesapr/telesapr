package tkgui

import (
	"fmt"

	"github.com/takigo/takigo/event"
	"github.com/takigo/takigo/geometry/place"
	tkplatform "github.com/takigo/takigo/platform"
	"github.com/takigo/takigo/widget/entry"

	"github.com/telesapr/telesapr/pkg/platform"
)

// editor is the text entry shown over the drawing area to edit a
// dimension or a value.
type editor struct {
	e       *entry.Entry
	font    string
	visible bool
	// at is where and how it was last shown.
	at editorPlace
}

// editorPlace is what ShowEditor was given.
type editorPlace struct {
	x, y, fontHeight, minWidth float64
	isMonospace                bool
	text                       string
}

// editing is the open editor's place and the text typed so far, or nil.
func (w *Window) editing() *editorPlace {
	if !w.editorVisible() {
		return nil
	}
	at := w.editor.at
	at.text = w.editor.e.GetText()
	return &at
}

func (w *Window) editorVisible() bool { return w.editor != nil && w.editor.visible }

// IsEditorVisible reports whether the editor is shown.
func (w *Window) IsEditorVisible() bool { return w.editorVisible() }

// ShowEditor shows the editor with its text's baseline at x, y, in a
// font of fontHeight pixels.
func (w *Window) ShowEditor(x, y, fontHeight, minWidth float64, isMonospace bool, text string) {
	app := w.p.app
	family := "sans-serif"
	if isMonospace {
		family = "monospace"
	}
	desc := fmt.Sprintf("{%s} %d", family, -max(int(fontHeight), 1))
	if w.editor == nil || w.editor.font != desc {
		if w.editor != nil {
			place.Forget(w.editor.e)
			w.editor.e.Destroy()
		}
		ed := &editor{font: desc}
		ed.e = entry.New(w.canvas, w.p.newName("editor"), entry.FontOpt(desc), entry.BorderWidth(1),
			entry.ValidateOpt("key"), entry.ValidateCmdOpt(func(text string) bool {
				if w.events.OnEditing != nil {
					w.events.OnEditing(text)
				}
				return true
			}))
		app.Dispatcher().Bind(ed.e.Window().PlatformID, event.KeyPressMask, func(ev *event.Event) {
			if ev.Type != event.KeyPressType {
				return
			}
			switch ev.KeySym {
			case tkplatform.XK_Tab, tkplatform.XK_ISO_Left_Tab:
				// Marked handled, or the focus manager moves the focus.
				ev.Handled = true
				if w.events.OnEditingTab != nil {
					back := ev.KeySym == tkplatform.XK_ISO_Left_Tab || ev.State&tkplatform.ShiftMask != 0
					w.events.OnEditingTab(ed.e.GetText(), back)
				}
			case tkplatform.XK_Return, 0xff8d:
				if w.events.OnEditingDone != nil {
					w.events.OnEditingDone(ed.e.GetText())
				}
			case tkplatform.XK_Escape:
				// Escape goes to the drawing area, which cancels.
				w.key(platform.KeyPress, ev)
			}
		})
		w.editor = ed
	}
	ed := w.editor
	ed.at = editorPlace{x, y, fontHeight, minWidth, isMonospace, text}

	// The y coordinate denotes baseline.
	if f, err := app.FontRegistry().Get(desc); err == nil {
		y -= float64(f.Metrics().Ascent)
		// One extra character's width to avoid scrolling.
		width := float64(f.MeasureString(text+" ")) + 4
		minWidth = max(minWidth, width)
	}
	ed.e.SetText(text)
	// GTK selects an entry's text when it takes the focus, so typing
	// replaces it.
	ed.e.SelectAll()
	place.Place(ed.e, place.In(w.canvas), place.X(int(x)-2), place.Y(int(y)-2), place.Width(int(minWidth)))
	ed.visible = true
	app.FocusManager().SetFocus(ed.e.Window())
}

// HideEditor hides the editor and gives the keyboard back to the
// drawing area.
func (w *Window) HideEditor() {
	if !w.editorVisible() {
		return
	}
	place.Forget(w.editor.e)
	w.editor.visible = false
	w.p.app.FocusManager().SetFocus(w.canvas.Win)
}
