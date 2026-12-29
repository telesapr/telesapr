package ui

import (
	"time"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
)

// A file opened in the window shows the solid it holds at once, and the
// model's own solids are made behind it, as those of an edit are
// (shelljob.go, sketch.Sketch.ShowSaved). Until they are in, the drawing
// can be looked at, and the browser read; what reads a solid or changes
// the model first waits for them, with a progress window: a command
// other than those of commandsBeforeSolids, a link of the browser other
// than those that only go somewhere, a value typed, the context menu, a
// script's call. A drag of the geometry doesn't wait: its solids come
// late, as with DragSolidsLate.

// commandsBeforeSolids are the commands that neither read a solid nor
// change the model, and so run while an opened file's solids are made.
// One not listed waits for them.
var commandsBeforeSolids = map[Command]bool{
	cmdNew: true, cmdOpen: true, cmdOpenRecent: true, cmdExit: true,
	cmdUnselectAll: true, cmdFindCommand: true,
	cmdZoomIn: true, cmdZoomOut: true, cmdZoomToFit: true,
	cmdOntoWorkplane: true, cmdNearestOrtho: true, cmdNearestIso: true, cmdCenterView: true,
	cmdShowGrid: true, cmdPerspectiveProj: true,
	cmdThemeDark: true, cmdThemeLight: true, cmdThemeDesktop: true,
	cmdShowToolbar: true, cmdShowTextWnd: true, cmdDockTextWnd: true, cmdFullScreen: true,
	cmdScriptConsole: true, cmdScriptStop: true,
	cmdWebsite: true, cmdGithub: true, cmdAbout: true,
}

// linksBeforeSolids are the browser's links that only go to a screen,
// by their function (funcID).
var linksBeforeSolids = func() map[uintptr]bool {
	m := map[uintptr]bool{}
	for _, f := range []linkFunction{
		(*textWindow)(nil).ScreenHome, (*textWindow)(nil).ScreenSelectGroup,
		(*textWindow)(nil).ScreenSelectRequest, (*textWindow)(nil).ScreenSelectConstraint,
		(*textWindow)(nil).ScreenSelectEntity, (*textWindow)(nil).ScreenUnselectAll,
		(*textWindow)(nil).ScreenShowListOfStyles, (*textWindow)(nil).ScreenShowStyleInfo,
		(*textWindow)(nil).ScreenShowConfiguration, (*textWindow)(nil).ScreenToggleGroupFold,
	} {
		m[funcID(f)] = true
	}
	return m
}()

// showSaved has the solid doc's file holds drawn until the model's own
// is made, where solids are made off the interface's thread.
func (ss *Application) showSaved(doc *tlspr.Document) {
	if ss.BackgroundShells && ss.GW.window != nil {
		ss.SK.ShowSaved(doc.Mesh, doc.Shell)
	}
}

// runCommand runs a command of the menu by its handler, once an opened
// file's solids are made where it may need them.
func (ss *Application) runCommand(cmd Command, fn menuHandler) {
	if !commandsBeforeSolids[cmd] {
		ss.settleOpened()
	}
	fn(ss, cmd)
}

// settleSoon is how long settleOpened waits before it shows a progress
// window: one that closes at once would only flicker.
const settleSoon = 150 * time.Millisecond

// settleOpened puts in the solids of a file just opened, waiting for the
// job that makes them, before what reads them or changes the model.
func (ss *Application) settleOpened() {
	if ss.SK == nil || !ss.SK.ShowsSaved() {
		return
	}
	if ss.waitShellJob(settleSoon) {
		ss.settleShells()
		return
	}
	ss.withProgress(fileTitle("Opening", ss.SaveFile), func() {
		ss.progressPhase("Making the solid")
		ss.settleShells()
	})
}

// waitShellJob waits for the job running to end, at most for the time
// given, or as long as it takes for 0, and reports whether none runs
// any more. The progress window, if one is up, is kept drawn.
func (ss *Application) waitShellJob(most time.Duration) bool {
	sj := &ss.shellJobs
	var end <-chan time.Time
	if most > 0 {
		t := time.NewTimer(most)
		defer t.Stop()
		end = t.C
	}
	tick := time.NewTicker(stopEvery)
	defer tick.Stop()
	for sj.job != nil {
		select {
		case job := <-sj.done:
			if job != sj.job {
				continue // a job stopped for a later one
			}
			sj.job, sj.late = nil, false
			if ss.SK.Apply(job) {
				ss.solidsPutIn()
			}
		case <-end:
			return false
		case <-tick.C:
			ss.progressPhase("Making the solid")
		}
	}
	return true
}

// solidsPutIn is what the interface does once a job's solids are in.
func (ss *Application) solidsPutIn() {
	ss.GW.solidsNew = true
	ss.afterGenerate()
	ss.ScheduleShowTW()
}
