package platform

// ThemeHost is a Platform whose menus, dialogs and windows of its own have
// a dark and a light look, which the application sets with its theme.
type ThemeHost interface {
	// SetDark gives them the dark look or the light one, those on the
	// screen too.
	SetDark(dark bool)
	// DesktopDark reports whether the desktop, or on the web the browser,
	// asks for a dark look; a desktop that asks for neither has a dark one.
	DesktopDark() bool
	// OnDesktopTheme sets what runs when the desktop changes its look
	// while the program runs. A platform that isn't told never runs it.
	OnDesktopTheme(changed func())
}
