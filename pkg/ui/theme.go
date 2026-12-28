package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
)

// The theme is the look of the whole window: light lines on black, or dark
// lines on a light ground. It is a palette the application holds, which
// everything the window draws takes its colours from; the platform gives
// its menus and dialogs the same look (platform.ThemeHost). How the model is
// drawn on a light canvas is in theme_canvas.go, and the icons in
// theme_icons.go.

// Theme is the setting: dark, light, or whichever the desktop asks for.
type Theme string

const (
	ThemeDark    Theme = "dark"
	ThemeLight   Theme = "light"
	ThemeDesktop Theme = "desktop"
)

// themeChoices are the themes in the order the interface lists them, with
// the words of the preferences and the menu entry of each.
var themeChoices = []struct {
	theme Theme
	label string
	cmd   Command
}{
	{ThemeDark, "dark", cmdThemeDark},
	{ThemeLight, "light", cmdThemeLight},
	{ThemeDesktop, "as the desktop", cmdThemeDesktop},
}

// parseTheme is the theme a setting names, dark for one it doesn't.
func parseTheme(s string) Theme {
	for _, c := range themeChoices {
		if string(c.theme) == s {
			return c.theme
		}
	}
	return ThemeDark
}

// codeColors are colours by the letter textWindow.Printf names them by.
type codeColors [128]core.RGBA

// of is the colour of code c, the default's for one that has none.
func (t *codeColors) of(c byte) core.RGBA {
	if int(c) >= len(t) || t[c].Alpha == 0 {
		return t['d']
	}
	return t[c]
}

// palette is the colours of one theme. A colour the window draws is a field
// here, or a letter of text or field, in both palettes: nothing else in the
// package names one, except what is the same in both.
type palette struct {
	light bool

	// text and field are the property browser's %F and %B codes. A new
	// code is a line in each palette; TestPaletteContrast then holds the
	// text to be read on every field.
	text, field codeColors

	// The toolbar and the row of icons on the browser, the bars between
	// their groups, and what is laid over a button: under the mouse or
	// on, and struck out.
	toolbar, separator, buttonLit, buttonOff core.RGBA
	// The colour picker's border and ground.
	pickerBorder, pickerGround core.RGBA

	canvasColors
}

var darkPalette = palette{
	text: codeColors{
		'd': rgbi(255, 255, 255), // default: white
		'l': rgbi(100, 200, 255), // links: blue
		't': rgbi(255, 200, 100), // titles: yellow
		'h': rgbi(90, 90, 90),    // what can't be chosen now
		's': rgbi(40, 255, 40),   // ok: green
		'm': rgbi(200, 200, 0),
		'r': rgbi(0, 0, 0),       // reverse: black
		'x': rgbi(255, 20, 20),   // error: red
		'i': rgbi(0, 255, 255),   // info: cyan
		'g': rgbi(128, 128, 128), // disabled: grey
		'b': rgbi(200, 200, 200),
	},
	field: codeColors{
		'd': rgbi(0, 0, 0), // default: black
		't': rgbi(34, 15, 15),
		'a': rgbi(25, 25, 25),    // every other row: dark grey
		'r': rgbi(255, 255, 255), // reverse: white
		'e': rgbi(45, 50, 60),    // a value's box (fields.go)
		'k': rgbi(55, 55, 55),    // a button
	},
	toolbar:      rgbi(30, 30, 30),
	separator:    rgbi(45, 45, 45),
	buttonLit:    core.NewRGBA(255, 255, 0, 75),
	buttonOff:    core.NewRGBA(255, 0, 0, 150),
	pickerBorder: rgbi(50, 50, 50),
	pickerGround: rgbi(0, 0, 0),
	canvasColors: darkCanvas,
}

var lightPalette = palette{
	light: true,
	text: codeColors{
		'd': rgbi(25, 25, 25),
		'l': rgbi(0, 92, 170),
		't': rgbi(140, 76, 0),
		'h': rgbi(130, 130, 130),
		's': rgbi(0, 112, 0),
		'm': rgbi(110, 95, 0),
		'r': rgbi(255, 255, 255),
		'x': rgbi(200, 0, 0),
		'i': rgbi(0, 105, 120),
		'g': rgbi(105, 105, 105),
		'b': rgbi(70, 70, 70),
	},
	field: codeColors{
		'd': rgbi(250, 250, 248),
		't': rgbi(252, 232, 228),
		'a': rgbi(236, 236, 232),
		'r': rgbi(25, 25, 25),
		'e': rgbi(255, 255, 255),
		'k': rgbi(222, 224, 228),
	},
	toolbar:      rgbi(226, 226, 222),
	separator:    rgbi(202, 202, 198),
	buttonLit:    core.NewRGBA(255, 176, 0, 110),
	buttonOff:    core.NewRGBA(210, 0, 0, 150),
	pickerBorder: rgbi(190, 190, 186),
	pickerGround: rgbi(250, 250, 248),
	canvasColors: lightCanvas,
}

// palette is the theme's colours.
func (ss *Application) palette() *palette {
	if ss.colors == nil {
		return &darkPalette
	}
	return ss.colors
}

// SetTheme gives the window a theme, at once, and keeps it in the settings.
func (ss *Application) SetTheme(t Theme) {
	ss.Theme = t
	ss.applyTheme()
}

// FollowDesktopTheme takes the desktop's look again, if that is the theme
// set: for a platform that is told when the desktop changes it.
func (ss *Application) FollowDesktopTheme() {
	if ss.Theme == ThemeDesktop {
		ss.applyTheme()
	}
}

// applyTheme puts the palette of the theme set in place, gives the
// platform's own parts the same look, and draws everything again.
func (ss *Application) applyTheme() {
	host, _ := ss.Platform.(platform.ThemeHost)
	dark := ss.Theme != ThemeLight
	if ss.Theme == ThemeDesktop && host != nil {
		dark = host.DesktopDark()
	}
	ss.colors = &darkPalette
	if !dark {
		ss.colors = &lightPalette
	}
	if host != nil {
		host.SetDark(dark)
	}
	ss.GW.syncThemeMenu()
	ss.GW.persistentDirty = true
	if ss.GW.window != nil {
		ss.GW.window.Invalidate()
	}
	if ss.TW.window != nil {
		ss.ScheduleShowTW()
		ss.TW.window.Invalidate()
	}
}

// syncThemeMenu marks the theme set in View > Theme.
func (gw *graphicsWindow) syncThemeMenu() {
	for i, item := range gw.themeMenuItems {
		if item != nil {
			item.SetActive(themeChoices[i].theme == gw.ss.Theme)
		}
	}
}

// menuTheme runs View > Theme's entries.
func (ss *Application) menuTheme(cmd Command) {
	for _, c := range themeChoices {
		if c.cmd == cmd {
			ss.SetTheme(c.theme)
		}
	}
}

// ScreenChangeTheme takes the v-th theme.
func (tw *textWindow) ScreenChangeTheme(link int, v uint32) {
	if int(v) < len(themeChoices) {
		tw.ss.SetTheme(themeChoices[v].theme)
	}
}
