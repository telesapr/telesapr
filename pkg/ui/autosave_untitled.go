package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/internal/atomicfile"
	"github.com/telesapr/telesapr/pkg/internal/leftover"
	"github.com/telesapr/telesapr/pkg/persist/link"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// The autosave of a drawing that was never saved: it has no file to be
// put beside, so it goes to a folder of the program's
// (Application.AutosaveDir), and is offered when the program next starts.

// autosaveUntitled saves a backup of a drawing without a file.
func (ss *Application) autosaveUntitled() error {
	if ss.untitled == nil {
		s, err := leftover.New(ss.AutosaveDir, backupExt)
		if err != nil {
			return err
		}
		ss.untitled = s
	}
	ss.ScheduleShowTW()
	ss.GenerateAll(sketch.GenerateAll)
	// The links stay as they are, relative to the folder the program
	// works in where they aren't whole: the slot keeps that folder.
	return atomicfile.Write(ss.untitled.Model, tlspr.Encode(ss.SK, tlspr.Options{}), 0o600)
}

// removeUntitledAutosave deletes the backup of a drawing without a file.
func (ss *Application) removeUntitledAutosave() {
	if ss.untitled != nil {
		ss.untitled.Remove()
		ss.untitled = nil
	}
}

// StoreRefused says that the browser the program runs in would not store
// the file at path, for the reason it gave.
func (ss *Application) StoreRefused(path, reason string) {
	what := "'" + path + "'"
	if ss.AutosaveDir != "" && strings.HasPrefix(path, ss.AutosaveDir) {
		what = "the autosave of this drawing"
	}
	ss.Error("The browser did not store %s (%s).\n\nWhat isn't stored is lost when this tab is closed. "+
		"File > Save As also offers the drawing as a download, and the Files button deletes what is "+
		"stored and no longer needed, to make room.", what, reason)
}

// OfferLeftoverDrawing offers what was autosaved of drawings that were
// never saved when the program last ended without asking about them, one
// by one until one is opened; what is neither opened nor deleted is
// offered again at the next start. It reports whether one was opened. It
// is for a start with a new drawing, which the opened one replaces.
func (ss *Application) OfferLeftoverDrawing() bool {
	if ss.AutosaveDir == "" {
		return false
	}
	opened := false
	for _, s := range leftover.Find(ss.AutosaveDir, backupExt) {
		if opened {
			s.LetGo()
			continue
		}
		dialog := ss.Platform.CreateMessageDialog(ss.GW.window)
		dialog.SetType(platform.DialogQuestion)
		dialog.SetTitle("Unsaved Drawing")
		dialog.SetMessage("TeleSAPR closed on a drawing that was never saved.")
		dialog.SetDescription(fmt.Sprintf("It was autosaved on %s. Do you want to open it?", s.When.Format("2 January 2006 at 15:04")))
		dialog.AddButton("&Open", platform.ResponseYes, true)
		dialog.AddButton("&Delete", platform.ResponseNo, false)
		dialog.AddButton("&Later", platform.ResponseCancel, false)
		switch dialog.RunModal() {
		case platform.ResponseYes:
			if err := ss.openLeftover(s); err != nil {
				// It is kept, for another version or a look at the file.
				ss.Report(fmt.Errorf("%w\n\nThe drawing is kept in '%s'", err, s.Model))
				s.LetGo()
				continue
			}
			opened = true
		case platform.ResponseNo:
			s.Remove()
		default:
			s.LetGo()
		}
	}
	return opened
}

// openLeftover opens a drawing left behind as a new one, not saved yet,
// whose backup it goes on being.
func (ss *Application) openLeftover(s *leftover.Slot) error {
	// Its links are read, here and while the sketch is set up, relative
	// to the folder the program worked in then, and then named from the
	// one it works in now.
	as := ""
	if s.Dir != "" {
		as = filepath.Join(s.Dir, "untitled."+tlspr.Extension)
	}
	ss.SaveFile = as
	var err error
	ss.withProgress("Opening an unsaved drawing", func() { err = ss.loadCopy(s.Model, as, true) })
	if err == nil {
		// A link that can't be named from here, on another Windows volume,
		// leaves all of them as they are.
		_, _ = link.RebaseLinks(ss.SK, as, "untitled."+tlspr.Extension)
	}
	ss.SaveFile = ""
	if err != nil {
		ss.NewFile()
	}
	ss.AfterNewFile()
	if err == nil {
		ss.SK.Unsaved = true
		ss.untitled = s
	}
	return err
}
