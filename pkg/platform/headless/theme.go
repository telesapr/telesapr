package headless

import "github.com/telesapr/telesapr/pkg/platform"

// Theme records the look the application set, and is the desktop's.
type Theme struct {
	// Dark is the look set last, and Set how often one was.
	Dark bool
	Set  int
	// DesktopLight is what the desktop asks for; Changed runs what the
	// application does when it asks for another.
	DesktopLight bool
	Changed      func()
}

var _ platform.ThemeHost = (*Platform)(nil)

// SetDark records the look.
func (p *Platform) SetDark(dark bool) {
	p.Theme.Dark = dark
	p.Theme.Set++
}

// DesktopDark reports the desktop's look.
func (p *Platform) DesktopDark() bool { return !p.Theme.DesktopLight }

// OnDesktopTheme records what to run when the desktop's look changes.
func (p *Platform) OnDesktopTheme(changed func()) { p.Theme.Changed = changed }
