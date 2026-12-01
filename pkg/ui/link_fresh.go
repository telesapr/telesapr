package ui

import (
	"fmt"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Linked parts saved again while the window is open: the window's side
// of Sketch.LinksChangedOnDisk and ReloadLinks. The platforms tell the
// application nothing of the window gaining focus, so a timer on the
// event loop looks every few seconds, by a stat of each file a link
// read, and shows the text window again when what changed is not what
// it last showed. The text window asks afresh each time it is drawn, so
// that a regeneration that read the files again is not shown as
// changed until the timer comes round.

// linkCheckMs is how often the window looks for linked files changed
// on disk.
const linkCheckMs = 3000

// checkLinksOnDisk shows the text window again when the linked files
// changed on disk are not those it last showed, and looks again later.
func (ss *Application) checkLinksOnDisk() {
	defer ss.linkCheckTimer.RunAfter(linkCheckMs)
	if ss.SK == nil {
		return
	}
	changed := ss.SK.LinksChangedOnDisk()
	if ss.reloadOpenedParts(changed) {
		changed = ss.SK.LinksChangedOnDisk()
	}
	if now := linksChangedKey(changed); now != ss.linksChangedShown {
		ss.linksChangedShown = now
		ss.ScheduleShowTW()
	}
}

// linksChangedKey is changed as one string, to compare.
func linksChangedKey(changed []sketch.ChangedLink) string {
	var b strings.Builder
	for _, c := range changed {
		fmt.Fprintf(&b, "%x:%s;", c.Group.V, strings.Join(c.Files, ","))
	}
	return b.String()
}

// showLinksChangedOnDisk is the home screen's row that says how many
// links read files changed on disk since, with a link to read them
// again; none when no file changed.
func (tw *textWindow) showLinksChangedOnDisk() {
	n := len(tw.ss.SK.LinksChangedOnDisk())
	if n == 0 {
		return
	}
	what := "linked part"
	if n > 1 {
		what += "s"
	}
	tw.Printf(false, "  %Fx%d %s changed on disk%E %Fl%Lr%f[reload]%E", n, what, lf(tw.ScreenReloadChangedLinks))
}

// showLinkChangedOnDisk is the link group screen's row that says the
// file it read changed on disk, with a link to read it again.
func (tw *textWindow) showLinkChangedOnDisk(g *sketch.Group) {
	for _, c := range tw.ss.SK.LinksChangedOnDisk() {
		if c.Group == g.H {
			tw.Printf(false, "   %Fxchanged on disk since it was read%E %Fl%Lr%f%D[reload]%E",
				lf(tw.ScreenReloadLink), g.H.V)
			return
		}
	}
}

// ScreenReloadChangedLinks reads again every link whose files changed
// on disk.
func (tw *textWindow) ScreenReloadChangedLinks(link int, v uint32) {
	ss := tw.ss
	_, err := ss.SK.ReloadLinksChangedOnDisk()
	ss.afterReloadLinks(err)
}

// ScreenReloadLink reads link group v's file again.
func (tw *textWindow) ScreenReloadLink(link int, v uint32) {
	ss := tw.ss
	ss.afterReloadLinks(ss.SK.ReloadLinks([]core.HGroup{{V: v}}))
}

// afterReloadLinks shows what reading links again gave, or why it
// failed. It is no undo step (Sketch.ReloadLinks).
func (ss *Application) afterReloadLinks(err error) {
	if err != nil {
		ss.Report(fmt.Errorf("can't read the linked files again: %w", err))
		return
	}
	ss.linksChangedShown = linksChangedKey(ss.SK.LinksChangedOnDisk())
	ss.GW.ClearSuper()
	ss.ScheduleShowTW()
}
