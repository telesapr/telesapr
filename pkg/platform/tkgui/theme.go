package tkgui

import (
	"github.com/takigo/takigo/appearance"
	"github.com/takigo/takigo/geometry/place"
	"github.com/takigo/takigo/ttk"
	_ "github.com/takigo/takigo/ttk/darktheme" // the theme "dark"
	"github.com/takigo/takigo/widget"
	"github.com/takigo/takigo/widget/menu"
	"github.com/takigo/takigo/widget/text"
	"github.com/takigo/takigo/widget/toplevel"

	"github.com/telesapr/telesapr/pkg/platform"
)

var _ platform.ThemeHost = (*Platform)(nil)

// DesktopDark asks the desktop, as takigo does: through the portal on
// Linux, or its settings. The environment's TAKIGO_APPEARANCE wins.
func (p *Platform) DesktopDark() bool { return appearance.System() != appearance.Light }

// OnDesktopTheme does nothing: takigo isn't told when the desktop changes
// its look, so it is asked at the start and when the theme is chosen.
func (p *Platform) OnDesktopTheme(func()) {}

// SetDark puts the menus, the scrollbars and the console and guide windows
// in takigo's dark palette or its light one. A widget takes its colours
// when it is made: the dialogs and popup menus, made each time they are
// shown, need no more, and the rest are given theirs here.
func (p *Platform) SetDark(dark bool) {
	pal, theme := widget.LightPalette, "default"
	if dark {
		pal, theme = widget.DarkPalette, "dark"
		// takigo's is darker than the dialog, and the box or the button
		// that is not ticked is then not seen.
		pal.SelectColor = "#787878"
	}
	widget.SetPalette(p.app.Root(), pal)
	// Both themes are linked in, so neither is unknown.
	_ = ttk.UseTheme(p.app, theme)

	if p.mainBar != nil {
		p.mainBar.recolor(pal)
	}
	for _, w := range p.windows {
		w.recolor(pal)
	}
	for _, c := range p.consoles {
		c.recolor()
	}
	if p.guide != nil {
		p.guide.recolor()
	}
}

// lightGround is an empty drawing in the light theme.
const lightGround = "#fafaf8"

// sceneGround is the pixel of an empty drawing in the palette's theme.
func (p *Platform) sceneGround() uint64 {
	if !widget.PaletteFor(p.app).Dark {
		if c, err := p.app.ColorCache().Get(lightGround); err == nil {
			return c.Pixel
		}
	}
	return 0
}

// recolor gives the window's scrollbar, entry and ground their colours. A
// hidden entry is dropped, and made in them when it is next shown.
func (w *Window) recolor(pal widget.Palette) {
	w.topWin.SetBackgroundPixel(w.p.sceneGround())
	if w.dock != nil {
		w.dock.recolor(pal)
	}
	if w.scrollbar != nil {
		sb := w.scrollbar.sb
		sb.SetBackgroundColor(pal.Background)
		if c, err := w.p.app.ColorCache().Get(pal.TroughColor); err == nil {
			sb.TroughColor = c.Ref()
		}
		_ = sb.Configure()
	}
	if w.editor != nil && !w.editor.visible {
		place.Forget(w.editor.e)
		w.editor.e.Destroy()
		w.editor = nil
	}
	if c, err := w.p.app.ColorCache().Get(tooltipColors(w.p.app).ground); err == nil &&
		w.tooltip.win != nil && !w.tooltip.win.IsDestroyed() {
		w.tooltip.win.SetBackgroundPixel(c.Pixel)
	}
}

// recolor gives the bar and its menus their colours.
func (b *MenuBar) recolor(pal widget.Palette) {
	for _, m := range b.menus {
		recolorMenu(m.menu.m, pal)
	}
	if b.bar == nil {
		return
	}
	b.bar.SetBackgroundColor(pal.Background)
	b.bar.SetForegroundColor(pal.Foreground)
	if c, err := b.p.app.ColorCache().Get(pal.ActiveBackground); err == nil {
		b.bar.ActiveBg = c.Ref()
	}
	b.bar.Window().SetBackgroundPixel(b.bar.Background.Pixel)
	b.bar.Display()
}

// recolorMenu gives a menu and those under it their colours.
func recolorMenu(m *menu.Menu, pal widget.Palette) {
	cache := m.App.ColorCache()
	if c, err := cache.Get(pal.SelectBackground); err == nil {
		m.ActiveBg = c.Ref()
	}
	if c, err := cache.Get(pal.SelectForeground); err == nil {
		m.ActiveFg = c.Ref()
	}
	m.SetForegroundColor(pal.Foreground)
	_ = m.Configure(menu.Background(pal.Background))
	for _, e := range m.Entries() {
		if e.SubMenu != nil {
			recolorMenu(e.SubMenu, pal)
		}
	}
}

// recolor shows the guide's page again in the site's other scheme, at the
// line it was at.
func (g *guideWindow) recolor() {
	pal := widget.PaletteFor(g.p.app)
	_ = g.top.Configure(toplevel.Background(pal.Background))
	g.style = newGuideStyle(g.p.app.FontRegistry().Families(), pal.Dark)
	_ = g.view.Configure(text.Background(g.style.paper), text.Foreground(g.style.ink))
	if g.page == "" {
		return
	}
	first, _ := g.view.YViewFractions()
	page := g.page
	g.page = ""
	g.show(page, false)
	g.view.YViewMoveTo(first)
}

// tipColors are the colours of the hint shown under the pointer.
type tipColors struct{ ground, ink string }

func tooltipColors(app widget.AppContext) tipColors {
	if widget.PaletteFor(app).Dark {
		return tipColors{"#3c3c3c", "#e6e6e6"}
	}
	return tipColors{"#ffffe0", "#000000"}
}
