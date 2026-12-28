package tkgui

import (
	"image"
	"testing"

	"github.com/takigo/takigo/event"
	tkplatform "github.com/takigo/takigo/platform"

	"github.com/telesapr/telesapr/pkg/platform"
)

// docked is a main window and a tool window docked in it, both drawing
// blank frames.
type docked struct {
	p          *Platform
	main, tool *Window
}

func newDocked(t *testing.T) *docked {
	p := requireGUI(t)
	d := &docked{p: p}
	d.main = p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	d.main.SetMinContentSize(700, 400)
	d.tool = p.CreateWindow(platform.WindowTool, d.main).(*Window)
	d.tool.SetMinContentSize(400, 300)
	for _, w := range []*Window{d.main, d.tool} {
		w.Events().OnRender = func() {
			width, height := w.ContentSize()
			w.canvas.present(image.NewRGBA(image.Rect(0, 0, int(width), int(height))))
		}
	}
	d.main.SetDocked(d.tool, true)
	return d
}

// show places both windows from the settings and shows them, as the
// application does.
func (d *docked) show() {
	d.tool.ThawPosition(d.p.settings, "Tool")
	d.main.ThawPosition(d.p.settings, "Main")
	d.tool.SetVisible(true)
	d.main.SetVisible(true)
}

// width is a window's drawing area's.
func contentWidth(w *Window) int {
	width, _ := w.ContentSize()
	return int(width)
}

// fills reports whether the drawing and what is docked in it take the main
// window's whole width, the drawing being drawing wide.
func (d *docked) fills(drawing int) bool {
	total := contentWidth(d.main)
	if dk := d.main.dock; dk != nil && d.tool.visible {
		total += dividerWidth + dk.panel.Win.Width
		if !dk.panel.Win.IsMapped() || !dk.divider.Win.IsMapped() {
			return false
		}
	}
	return total == d.main.topWin.Width && contentWidth(d.main) == drawing
}

func always() bool { return true }

// The panel takes the width its content asks for, the drawing keeps its
// own, and hidden the panel leaves the whole window to the drawing; the
// main window's size is the same throughout.
func TestDockedPanelHidesAndShows(t *testing.T) {
	d := newDocked(t)
	var full int
	runWaiting(t, d.p,
		step{d.show, func() bool { return d.fills(700) }},
		step{func() { full = d.main.topWin.Width; d.tool.SetVisible(false) },
			func() bool { return d.fills(full) && !d.main.dock.panel.Win.IsMapped() }},
		step{func() { d.tool.SetVisible(true) }, func() bool { return d.fills(700) }},
	)
	if d.main.topWin.Width != full || full != 700+dividerWidth+d.main.dock.asked() {
		t.Errorf("the main window is %d wide, was %d", d.main.topWin.Width, full)
	}
	if d.tool.toolTop.Window().IsMapped() {
		t.Error("the docked window's own toplevel is on screen")
	}
}

// Dragging the divider moves it, down to the least widths, and the width
// it was given comes back after the window was too narrow for it.
func TestDividerDrags(t *testing.T) {
	d := newDocked(t)
	drag := func(by int) {
		div := d.main.dock.divider.Win
		at := Spot{p: d.p, win: div, x: 2, y: 50}.Screen()
		send := func(typ event.Type, x int) {
			d.p.app.Dispatcher().Dispatch(&event.Event{Type: typ, Window: div.PlatformID, RootX: x, RootY: at.Y, Button: 1})
		}
		send(event.ButtonPressType, at.X)
		send(event.MotionType, at.X+by/2)
		send(event.MotionType, at.X+by)
		send(event.ButtonReleaseType, at.X+by)
		// The button is up: this moves nothing.
		send(event.MotionType, at.X)
	}
	panel := func() int { return d.main.dock.panel.Win.Width }
	resize := func(width int) {
		d.main.topWin.Display.Server.ResizeWindow(d.main.topWin.PlatformID, uint(width), 500)
	}
	var full, asked int
	runWaiting(t, d.p,
		step{d.show, func() bool { return d.fills(700) }},
		step{func() { full, asked = d.main.topWin.Width, panel(); drag(-100) },
			func() bool { return panel() == asked+100 && d.fills(600) }},
		step{func() { drag(-1000) }, func() bool { return d.fills(leastDrawing) }},
		step{func() { drag(2000) }, func() bool { return panel() == leastPanel && d.fills(full-dividerWidth-leastPanel) }},
		step{func() { drag(-160) }, func() bool { return panel() == leastPanel+160 }},
		// Narrower, the panel gives way to the drawing's least width, then
		// both; wider, the drawing gets what is new.
		step{func() { resize(dividerWidth + leastDrawing + 300) }, func() bool { return panel() == 300 && d.fills(leastDrawing) }},
		step{func() { resize(dividerWidth + 300) }, func() bool { return panel() == 120 && d.fills(180) }},
		step{func() { resize(1200) }, func() bool { return panel() == leastPanel+160 && d.fills(1200-dividerWidth-leastPanel-160) }},
	)
}

// Floated, the window is a toplevel of its own again and the drawing has
// the main window; what the window showed stays: its scrollbar, an edit
// begun and its title. Docked again, the panel is as it was.
func TestFloatAndDockAgain(t *testing.T) {
	d := newDocked(t)
	d.tool.SetTitle("Property Browser")
	d.main.SetTitle("part.tlspr")
	var done string
	d.tool.Events().OnEditingDone = func(s string) { done = s }
	var full, panel int
	var at image.Point
	typed := func(s string) func() bool {
		return func() bool {
			return d.tool.IsEditorVisible() && d.tool.editor.e.GetText() == s &&
				d.p.app.FocusManager().FocusWindow() == d.tool.editor.e.Window()
		}
	}
	runWaiting(t, d.p,
		step{func() {
			d.show()
			d.tool.ConfigureScrollbar(0, 100, 10)
			d.tool.SetScrollbarPosition(40)
			d.tool.SetScrollbarVisible(true)
		}, func() bool {
			return d.fills(700) && d.main.dock.panel.Win.Width == contentWidth(d.tool)+d.tool.scrollbar.sb.Win.Width
		}},
		step{func() {
			full, panel = d.main.topWin.Width, d.main.dock.panel.Win.Width
			at = d.main.dock.onScreenRect().Min
			d.tool.ShowEditor(20, 40, 16, 100, true, "12")
			d.tool.editor.e.SetText("12 + 3")
		}, typed("12 + 3")},
		step{func() { d.main.SetDocked(d.tool, false) }, func() bool {
			return d.fills(full) && d.tool.toolTop.Window().IsMapped() && contentWidth(d.tool) > 1
		}},
		step{func() {}, typed("12 + 3")},
		step{func() {
			if d.main.dock != nil || d.tool.dockedIn != nil || d.tool.topWin == d.main.topWin {
				t.Error("the window still belongs to the main window")
			}
			if got := (Spot{p: d.p, win: d.tool.topWin}).Screen(); got != at {
				t.Errorf("it came up at %v, want over its panel at %v", got, at)
			}
			if d.tool.ScrollbarPosition() != 40 {
				t.Errorf("scrollbar at %v, want 40", d.tool.ScrollbarPosition())
			}
			d.main.SetDocked(d.tool, true)
		}, func() bool { return d.fills(700) && d.main.dock.panel.Win.Width == panel }},
		step{func() {
			if !typed("12 + 3")() {
				t.Error("the edit was lost")
			}
			d.p.app.Dispatcher().Dispatch(&event.Event{Type: event.KeyPressType,
				Window: d.tool.editor.e.Window().PlatformID, KeySym: tkplatform.XK_Return})
		}, func() bool { return done == "12 + 3" }},
	)
}

// A key pressed in either half reaches the application, and one it takes
// goes no further: takigo's Tab would move on to the other half. The main
// window's menus open from the panel.
func TestDockedKeys(t *testing.T) {
	d := newDocked(t)
	bar, _ := d.p.MainMenu()
	menu := bar.AddSubMenu("&File").(*Menu)
	menu.AddItem("&New", nil, true)
	d.main.SetMenuBar(bar)
	var got []string
	for name, w := range map[string]*Window{"main": d.main, "tool": d.tool} {
		w.Events().OnKeyboardEvent = func(ev platform.KeyboardEvent) bool {
			if ev.Type == platform.KeyPress {
				got = append(got, name)
			}
			return true
		}
	}
	press := func(w *Window, sym tkplatform.KeySym, state uint) {
		win := w.canvas.Win
		d.p.app.FocusManager().SetFocus(win)
		d.p.app.Dispatcher().Dispatch(&event.Event{Type: event.KeyPressType, Window: win.PlatformID, KeySym: sym, State: state})
		if f := d.p.app.FocusManager().FocusWindow(); f != win {
			t.Errorf("the focus went to %v", f)
		}
	}
	runWaiting(t, d.p,
		step{d.show, func() bool { return d.fills(700) }},
		step{func() { press(d.main, tkplatform.XK_Tab, 0); press(d.tool, tkplatform.XK_Tab, 0) }, always},
		step{func() { d.tool.SetVisible(false) }, func() bool {
			return d.p.app.FocusManager().FocusWindow() == d.main.canvas.Win
		}},
		step{func() { d.tool.SetVisible(true) }, func() bool { return d.fills(700) }},
		step{func() {
			d.p.app.Dispatcher().Dispatch(&event.Event{Type: event.KeyPressType, Window: d.tool.canvas.Win.PlatformID,
				KeySym: 'f', State: tkplatform.Mod1Mask})
		}, menu.m.IsPosted},
		step{menu.m.Unpost, func() bool { return !menu.m.IsPosted() }},
	)
	if len(got) != 2 || got[0] != "main" || got[1] != "tool" {
		t.Errorf("keys reached %v, want main then tool", got)
	}
}

// The panel's width is saved apart from the place the window floats at,
// and a main window saved where the panel would be off the screen, or
// larger than it, is brought back.
func TestDockedPlaces(t *testing.T) {
	d := newDocked(t)
	s := d.p.settings
	disp := d.main.topWin.Display
	sw := disp.Server.ScreenWidth(disp.Screen)
	for key, v := range map[string]int{"Main_Left": sw - 500, "Main_Top": 0, "Main_Width": 1000, "Main_Height": 500,
		"Tool_Left": 30, "Tool_Top": 40, "Tool_Width": 420, "Tool_Height": 350} {
		s.FreezeInt(key, uint32(v))
	}
	where := func() (left, right int) {
		x := Spot{p: d.p, win: d.main.topWin}.Screen().X
		return x, x + d.main.topWin.Width
	}
	runWaiting(t, d.p,
		// Never docked before: as wide as it floated.
		step{d.show, func() bool { return d.fills(1000 - dividerWidth - 420) }},
		step{func() {
			if left, right := where(); right > sw || left != sw-1000 {
				t.Errorf("the main window is at %d to %d on a screen %d wide", left, right, sw)
			}
			d.main.dock.width = 333
			d.main.dock.arrange()
		}, func() bool { return d.main.dock.panel.Win.Width == 333 }},
		step{func() { d.tool.FreezePosition(s, "Tool"); d.main.FreezePosition(s, "Main") }, always},
		step{func() { d.main.SetDocked(d.tool, false); d.tool.ThawPosition(s, "Tool") },
			func() bool { return contentWidth(d.tool) == 420 }},
		step{func() {
			if got := (Spot{p: d.p, win: d.tool.topWin}).Screen(); got != image.Pt(30, 40) {
				t.Errorf("it floats at %v, want 30, 40", got)
			}
			s.FreezeInt("Main_Width", uint32(3*sw))
			d.main.SetDocked(d.tool, true)
			d.tool.ThawPosition(s, "Tool")
			d.main.ThawPosition(s, "Main")
		}, func() bool { return d.main.dock.panel.Win.Width == 333 && d.main.topWin.Width == sw }},
	)
	if got := s.ThawInt("Tool_DockedWidth", 0); got != 333 {
		t.Errorf("docked width %d saved, want 333", got)
	}
}
