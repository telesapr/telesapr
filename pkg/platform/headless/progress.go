package headless

import "github.com/telesapr/telesapr/pkg/platform"

var _ platform.StoppableProgressShower = (*Platform)(nil)

// Progress is a progress window, recorded: its title, every update and
// whether it was closed.
type Progress struct {
	Title   string
	Updates []ProgressUpdate
	Closed  bool
	// DialogsBefore and FormsBefore are how many message and form
	// dialogs had been shown, and FileDialogsBefore how many file
	// dialogs made, when it was shown: those were all closed by then,
	// since each of them runs to its end before it returns.
	DialogsBefore, FormsBefore, FileDialogsBefore int
	// Stoppable is whether it has a Stop button.
	Stoppable bool
	stop      func()
	press     func(*Progress) bool
}

// ProgressUpdate is one Update of a Progress.
type ProgressUpdate struct {
	Text     string
	Fraction float64
}

// ShowProgress records a progress window.
func (p *Platform) ShowProgress(_ platform.Window, title string) platform.Progress {
	pr := &Progress{Title: title, DialogsBefore: len(p.DialogsShown), FormsBefore: len(p.FormsShown),
		FileDialogsBefore: len(p.FileDialogs)}
	p.ProgressShown = append(p.ProgressShown, pr)
	return pr
}

// ShowStoppableProgress records a progress window with a Stop button,
// which the platform's OnStoppableProgress may press.
func (p *Platform) ShowStoppableProgress(parent platform.Window, title string, stop func()) platform.Progress {
	pr := p.ShowProgress(parent, title).(*Progress)
	pr.Stoppable, pr.stop = true, stop
	pr.press = p.OnStoppableProgress
	return pr
}

// Update records text and fraction, and presses Stop where
// OnStoppableProgress says so.
func (pr *Progress) Update(text string, fraction float64) {
	pr.Updates = append(pr.Updates, ProgressUpdate{text, fraction})
	if pr.stop != nil && pr.press != nil && pr.press(pr) {
		pr.stop()
		pr.stop = nil
	}
}

// Close records that the window was closed.
func (pr *Progress) Close() { pr.Closed = true }
