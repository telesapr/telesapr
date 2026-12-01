package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/persist/link"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Open Part: a linked part is edited in a window of its own, a second
// process of the program on the part's file, since a window holds one
// model. When that window saves the part, the link's stamp changes
// (Sketch.LinksChangedOnDisk) and this window reads the part again by
// itself: the user opened it here to change it, so the change is what
// they expect to see, and reading a link again changes no record of the
// model and is no undo step. A part saved by some other program is
// still only reported, with its [reload].

// partOpenProblem says why link group g's part can't be opened in a
// window of its own, or "" when it can; path is the part's file,
// resolved.
func (ss *Application) partOpenProblem(g *sketch.Group) (path, why string) {
	path = link.Path(ss.SaveFile, g.LinkFile)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	switch {
	case ss.StartWindow == nil:
		return path, whyNoWindows
	case !strings.EqualFold(filepath.Ext(path), "."+tlspr.Extension):
		return path, whyNotModel
	}
	if !fileExists(path) {
		return path, whyPartMissing
	}
	return path, ""
}

// Why a part can't be opened in a window of its own.
const (
	whyNoWindows   = "this window can't start another"
	whyNotModel    = "a window opens TeleSAPR models only, and the part is not one"
	whyPartMissing = "the part's file is missing"
)

// OpenPart opens link group hg's part in a window of its own, or says
// why it can't.
func (ss *Application) OpenPart(hg core.HGroup) {
	g := ss.SK.Group(hg)
	if g == nil || g.Type != sketch.GroupLinked {
		ss.Error("Select a linked part, or activate its group, to open it in a window of its own.")
		return
	}
	path, why := ss.partOpenProblem(g)
	if why != "" {
		ss.Error("Can't open the part '%s': %s.", ss.linkDisplayPath(path), why)
		return
	}
	if err := ss.StartWindow(path); err != nil {
		ss.Report(fmt.Errorf("can't open the part in a window of its own: %w", err))
		return
	}
	if ss.partsOpened == nil {
		ss.partsOpened = map[string]bool{}
	}
	ss.partsOpened[path] = true
}

// menuOpenPart is Assembly > Open Part: the part of the selected thing's
// link group, or else of the active group.
func (ss *Application) menuOpenPart() {
	gw := ss.GW
	gw.GroupSelection()
	hg, ok := gw.selectedGroup(&gw.gs)
	if g := ss.SK.Group(hg); !ok || g == nil || g.Type != sketch.GroupLinked {
		hg = gw.activeGroupH()
	}
	ss.OpenPart(hg)
}

// fileExists reports whether path is a file that is there.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// reloadOpenedParts reads again, with no question, the links among
// changed whose files include a part this window opened, and returns
// whether there were any.
func (ss *Application) reloadOpenedParts(changed []sketch.ChangedLink) bool {
	var hgs []core.HGroup
	for _, c := range changed {
		for _, f := range c.Files {
			// A part taken away is not read again: that would ask
			// where it went.
			if ss.partsOpened[filepath.Clean(f)] && fileExists(f) {
				hgs = append(hgs, c.Group)
				break
			}
		}
	}
	if len(hgs) == 0 {
		return false
	}
	ss.afterReloadLinks(ss.SK.ReloadLinks(hgs))
	return true
}

// ScreenOpenPart opens link group v's part in a window of its own.
func (tw *textWindow) ScreenOpenPart(link int, v uint32) {
	tw.ss.OpenPart(core.HGroup{V: v})
}

// showLinkFileRow is the link group screen's row of the file linked,
// with [relink], and [open part] where a window can be started on it or
// what says the file is missing; nothing more for a STEP or mesh part,
// or where no window can be started, as in the browser.
func (tw *textWindow) showLinkFileRow(g *sketch.Group) {
	ss := tw.ss
	name := ss.linkDisplayPath(g.LinkFile)
	switch _, why := ss.partOpenProblem(g); why {
	case "":
		tw.Printf(false, "%Ba   '%s' %Fl%Ll%f%D[relink]%E %Fl%Lo%f%D[open part]%E",
			name, lf(tw.ScreenRelink), g.H.V, lf(tw.ScreenOpenPart), g.H.V)
	case whyPartMissing:
		tw.Printf(false, "%Ba   '%s' %Fl%Ll%f%D[relink]%E %Fx(file missing)%E",
			name, lf(tw.ScreenRelink), g.H.V)
	default:
		tw.Printf(false, "%Ba   '%s' %Fl%Ll%f%D[relink]%E", name, lf(tw.ScreenRelink), g.H.V)
	}
}

// addOpenPartItem adds Open Part to a link group's context menu,
// greyed and saying why when the part can't be opened; none where no
// window can be started.
func (gw *graphicsWindow) addOpenPartItem(m platform.Menu, g *sketch.Group) {
	ss := gw.ss
	_, why := ss.partOpenProblem(g)
	hg := g.H
	switch why {
	case whyNoWindows:
		return
	case "":
		m.AddItem("Open Part", func() {
			gw.ClearSelection()
			ss.OpenPart(hg)
		}, true)
	case whyPartMissing:
		m.AddItem("Open Part (file missing)", func() {}, false).SetEnabled(false)
	default:
		m.AddItem("Open Part (not a TeleSAPR model)", func() {}, false).SetEnabled(false)
	}
}
