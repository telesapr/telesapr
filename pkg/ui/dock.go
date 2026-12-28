package ui

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/platform"
)

// The property browser is a panel at the right of the main window, or
// floats in a window of its own: View > Dock Property Browser. Where the
// platform has only the one place for it, as a browser page has, there is
// no such entry.

// dockTextWindowKey is the setting that keeps the choice.
const dockTextWindowKey = "DockPropertyBrowser"

// docker is the main window as one a tool window can be docked in, or nil.
func (gw *graphicsWindow) docker() platform.Docker {
	d, _ := gw.window.(platform.Docker)
	return d
}

// leaveOutDocking takes the entry out of this application's menu.
func (ss *Application) leaveOutDocking() {
	ss.menu = slices.DeleteFunc(slices.Clone(ss.menu), func(m menuEntry) bool { return m.cmd == cmdDockTextWnd })
}

// textWindowDocked reports whether the property browser is in the main
// window, where it has no title.
func (ss *Application) textWindowDocked() bool { return ss.DockTextWindow && ss.GW.docker() != nil }

// dockTextWindow docks the property browser or floats it, and shows it if
// it was hidden: the user wants to see it there.
func (ss *Application) dockTextWindow(docked bool) {
	// Each place keeps its own size, so that going back finds it.
	ss.TW.window.FreezePosition(ss.Settings, "TextWindow")
	ss.DockTextWindow = docked
	ss.GW.showTextWindow = true
	ss.placeTextWindow()
	if docked || ss.savedSetting("TextWindow_Left") {
		ss.TW.window.ThawPosition(ss.Settings, "TextWindow")
	}
	ss.GW.EnsureValidActives()
	ss.UpdateWindowTitles()
}

// placeTextWindow puts the property browser where DockTextWindow says. The
// platform makes its drawing area anew there, so it needs a renderer of its
// new place.
func (ss *Application) placeTextWindow() {
	tw := ss.TW
	if d := ss.GW.docker(); d != nil {
		d.SetDocked(tw.window, ss.DockTextWindow)
	}
	tw.canvas = tw.window.CreateRenderer(ss.UseGL())
	tw.window.Invalidate()
}

// graphicsWindowWidth is the drawing's width when none was saved, in
// pixels.
const graphicsWindowWidth = 720

// savedSetting reports whether the settings hold key; a store that can't
// say is taken to.
func (ss *Application) savedSetting(key string) bool {
	s, ok := ss.Settings.(interface{ Has(key string) bool })
	return !ok || s.Has(key)
}

// placeWindows gives the windows places at the start where the settings
// have none that fit.
func (ss *Application) placeWindows() {
	if ss.textWindowDocked() {
		// The main window's place was saved while the property browser
		// had a window of its own: have it wide enough for both.
		if ss.savedSetting("GraphicsWindow_Width") && !ss.savedSetting(dockTextWindowKey) {
			width := ss.Settings.ThawInt("GraphicsWindow_Width", 0)
			ss.Settings.FreezeInt("GraphicsWindow_Width", max(width, graphicsWindowWidth+textWindowWidth))
		}
		return
	}
	// Without saved places both windows would go to the screen's corner,
	// one on top of the other.
	if ss.savedSetting("TextWindow_Left") || ss.savedSetting("GraphicsWindow_Left") {
		return
	}
	const frame = 16 // room for the two windows' borders
	ss.Settings.FreezeInt("TextWindow_Left", graphicsWindowWidth+frame)
	ss.Settings.FreezeInt("TextWindow_Top", 0)
}
