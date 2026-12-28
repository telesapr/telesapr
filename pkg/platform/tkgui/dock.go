package tkgui

import (
	"fmt"
	"image"

	"github.com/takigo/takigo/cursor"
	"github.com/takigo/takigo/event"
	"github.com/takigo/takigo/geometry/pack"
	"github.com/takigo/takigo/option"
	"github.com/takigo/takigo/widget"
	"github.com/takigo/takigo/widget/frame"
	"github.com/takigo/takigo/window"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
)

// A tool window floats in a toplevel of its own or is docked: its drawing
// area, scrollbar and editor are then in a panel at the right of the main
// window, past a divider that is dragged. takigo can't move a widget to
// another parent, so docking and floating make the three anew in their new
// place; the Window, its callbacks and what it shows stay. The toplevel a
// docked window floated in is only hidden, for the next time.

const (
	dividerWidth = 5
	// leastPanel and leastDrawing are the widths the panel and the
	// drawing keep while the main window has room for both; a narrower
	// one is shared in their proportion.
	leastPanel   = 240
	leastDrawing = 360
)

// dock is the panel of a tool window docked in a main window.
type dock struct {
	main, tool     *Window
	divider, panel *frame.Frame
	// width is the panel's width as the user set it, its scrollbar
	// included. A narrow main window shows less of it (dock.fits), and
	// gives it back once it is wide again.
	width int
	// While the divider is dragged: where it was taken hold of, on the
	// screen, and the width the panel had there.
	dragging         bool
	dragX, dragWidth int
}

var _ platform.Docker = (*Window)(nil)

// SetDocked docks tool in the main window w, or floats it again in its own
// toplevel; where no place is saved for it, that comes up over its panel.
func (w *Window) SetDocked(tool platform.Window, docked bool) {
	t, ok := tool.(*Window)
	if !ok || t.toolTop == nil || w.toolTop != nil || docked == (t.dockedIn != nil) || docked == (w.dock != nil) {
		return
	}
	visible, edit := t.visible, t.editing()
	if !docked && w.mapped && visible {
		at := w.dock.onScreenRect()
		_ = t.toolTop.WmInfo.SetGeometry(fmt.Sprintf("%dx%d%s%s", at.Dx(), at.Dy(), signed(at.Min.X), signed(at.Min.Y)))
	}
	t.SetVisible(false)
	if docked {
		w.keepSize()
		d := newDock(w, t)
		w.dock, t.dockedIn = d, w
		t.top, t.topWin, t.wmInfo = d.panel, w.topWin, w.wmInfo
		t.remake()
		d.arrange()
	} else {
		d := w.dock
		w.dock, t.dockedIn = nil, nil
		t.top, t.topWin, t.wmInfo = t.toolTop, t.toolTop.Window(), t.toolTop.WmInfo
		t.remake()
		d.divider.Destroy()
		d.panel.Destroy()
	}
	t.SetVisible(visible)
	// Each toplevel gives the keyboard to the widget it remembers: the
	// one floated must know its new drawing area before that is clicked.
	fm := w.p.app.FocusManager()
	fm.SetFocus(t.canvas.Win)
	fm.SetFocus(w.canvas.Win)
	if edit != nil && visible {
		t.ShowEditor(edit.x, edit.y, edit.fontHeight, edit.minWidth, edit.isMonospace, edit.text)
	}
}

// keepSize has the main window keep the size it has, as if the user had
// set it: takigo's packer else gives a toplevel the size its content asks
// for, which a panel shown or hidden changes.
func (w *Window) keepSize() {
	if win := w.topWin; w.mapped && win.Width > 1 && win.Height > 1 {
		w.wmInfo.UserW, w.wmInfo.UserH = win.Width, win.Height
	}
}

func newDock(main, tool *Window) *dock {
	p := main.p
	d := &dock{main: main, tool: tool}
	d.divider = frame.New(main.top, p.newName("divider"), frame.Width(dividerWidth), frame.Relief(option.ReliefRaised),
		frame.BorderWidth(1))
	d.divider.Win.SetCursor(cursor.SBHDoubleArrow)
	d.panel = frame.New(main.top, p.newName("panel"))
	d.recolor(widget.PaletteFor(p.app))
	disp, id := p.app.Dispatcher(), d.divider.Win.PlatformID
	disp.Bind(id, event.ButtonPressMask, func(ev *event.Event) {
		if ev.Type == event.ButtonPressType && ev.Button == 1 {
			d.dragging, d.dragX, d.dragWidth = true, ev.RootX, d.fits()
		}
	})
	disp.Bind(id, event.MotionMask, func(ev *event.Event) {
		if ev.Type == event.MotionType && d.dragging {
			d.width = max(d.dragWidth+d.dragX-ev.RootX, 1)
			// Past the least widths the divider stays, and comes back with
			// the pointer.
			d.width = d.fits()
			d.arrange()
		}
	})
	disp.Bind(id, event.ButtonReleaseMask, func(ev *event.Event) {
		if ev.Type == event.ButtonReleaseType && ev.Button == 1 {
			d.dragging = false
		}
	})
	return d
}

// recolor gives the divider and the panel their colours. The panel is as
// the drawing areas are at first: what shows in the part a resize
// uncovers, until the next frame.
func (d *dock) recolor(pal widget.Palette) {
	d.divider.SetBackgroundColor(pal.Background)
	_ = d.divider.Configure()
	ground := "black"
	if !pal.Dark {
		ground = lightGround
	}
	d.panel.SetBackgroundColor(ground)
	_ = d.panel.Configure()
}

// asked is the panel's width before the main window has its say: the
// user's, else what the tool window's content asks for.
func (d *dock) asked() int {
	if d.width > 0 {
		return d.width
	}
	return max(d.tool.minW, leastPanel) + d.tool.scrollbar.sb.Win.ReqWidth
}

// fits is the panel's width in the main window as wide as it is.
func (d *dock) fits() int {
	room := d.main.topWin.Width - dividerWidth
	if room < leastPanel+leastDrawing {
		return max(room*leastPanel/(leastPanel+leastDrawing), 1)
	}
	return max(leastPanel, min(d.asked(), room-leastDrawing))
}

// arrange gives the panel its width; the drawing takes the rest.
func (d *dock) arrange() {
	width := d.fits()
	area := width
	if sb := d.tool.scrollbar; sb.visible {
		area -= sb.sb.Win.ReqWidth
	}
	area = max(area, 1)
	if d.panel.Win.ReqWidth == width && d.tool.canvas.Win.ReqWidth == area {
		return
	}
	// Both are set, since the panel's packer asks for its content's width
	// only once it is idle, and the main window's would first lay out the
	// old one.
	d.panel.Win.ReqWidth, d.tool.canvas.Win.ReqWidth = width, area
	d.tool.layout()
	if d.tool.visible {
		_ = pack.Pack(d.panel)
	}
}

// setShown shows the panel and its divider, or gives their place to the
// drawing.
func (d *dock) setShown(shown bool) {
	d.main.keepSize()
	if !shown {
		fm := d.main.p.app.FocusManager()
		if f := fm.FocusWindow(); f != nil && within(f, d.panel.Win) {
			// Keys go to the widget with the focus, shown or not.
			fm.SetFocus(d.main.canvas.Win)
		}
		pack.Forget(d.divider)
		pack.Forget(d.panel)
		return
	}
	// Before the drawing in the packing order, which else takes all the
	// room there is.
	for _, side := range []*frame.Frame{d.panel, d.divider} {
		_ = pack.Pack(side, pack.Before(d.main.canvas), pack.SideOpt(pack.Right), pack.FillOpt(pack.FillY))
	}
	d.arrange()
}

// within reports whether w is top or a window inside it.
func within(w, top *window.Window) bool {
	for ; w != nil; w = w.Parent {
		if w == top {
			return true
		}
	}
	return false
}

// onScreenRect is where the panel is on the screen.
func (d *dock) onScreenRect() image.Rectangle {
	win := d.panel.Win
	x, y := win.Display.Server.TranslateCoordinates(win.PlatformID, win.Display.RootWindow, 0, 0)
	return image.Rect(x, y, x+max(win.Width, leastPanel), y+max(win.Height, 1))
}

// naturalSize is the size of the main window that gives the drawing and
// the panel what they ask for.
func (d *dock) naturalSize() (width, height int) {
	m := d.main
	return m.canvas.Win.ReqWidth + dividerWidth + d.asked(),
		max(m.canvas.Win.ReqHeight, d.tool.minH) + m.topWin.InternalBorderTop
}

// onScreen is the main window's place with what hangs over the screen's
// right and bottom edges brought back, or cut off when it can't be: the
// panel is there, and was not in a place saved before it was docked.
func (d *dock) onScreen(x, y, width, height int) (int, int, int, int) {
	disp := d.main.topWin.Display
	sw, sh := disp.Server.ScreenWidth(disp.Screen), disp.Server.ScreenHeight(disp.Screen)
	width, height = min(width, sw), min(height, sh)
	return min(x, sw-width), min(y, sh-height), width, height
}

// freezeWidth saves the panel's width, under a key of its own so that the
// place the window floats at stays saved beside it.
func (d *dock) freezeWidth(s core.Settings, key string) {
	s.FreezeInt(key+"_DockedWidth", uint32(d.asked()))
}

// thawWidth takes the width saved, or at first the width the window had
// when it floated.
func (d *dock) thawWidth(s core.Settings, key string) {
	d.width = int(s.ThawInt(key+"_DockedWidth", s.ThawInt(key+"_Width", 0)))
	d.arrange()
}
