package ui

import (
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// MenuDuplicatePart runs Assembly > Duplicate Part: a link group of the
// same file with the same settings, turned as the part is, beside it.
// The part is the one a selected point or entity belongs to, else the
// active group's.
func (ss *Application) MenuDuplicatePart() {
	gw := ss.GW
	sk := ss.SK

	gw.GroupSelection()
	hg := gw.activeGroupH()
	if gw.gs.n == 1 && gw.gs.points == 1 {
		if e := sk.Entity(gw.gs.point[0]); e != nil {
			hg = e.Group
		}
	} else if gw.gs.n == 1 && gw.gs.entities == 1 {
		if e := sk.Entity(gw.gs.entity[0]); e != nil {
			hg = e.Group
		}
	}
	gw.ClearSelection()

	if g := sk.Group(hg); g == nil || g.Type != sketch.GroupLinked {
		ss.Error("To duplicate a part, select a point or other " +
			"entity from a linked part, or make its link group the active group.")
		return
	}
	ss.duplicatePart(hg)
}

// ScreenDuplicateLink is the [duplicate] of a link group's screen:
// Assembly > Duplicate Part for the group shown.
func (tw *textWindow) ScreenDuplicateLink(link int, v uint32) {
	ss := tw.ss
	g := ss.SK.Group(core.HGroup{V: v})
	if g == nil || g.Type != sketch.GroupLinked {
		return
	}
	ss.GW.ClearSelection()
	ss.duplicatePart(g.H)
}

// duplicatePart is api.LinkGroup.Duplicate for link group hg, as one
// step of undo, with the copy moved along the screen's right by one
// part width, to the micron, so that the file the window saves is the
// one a script that gives that offset saves.
func (ss *Application) duplicatePart(hg core.HGroup) {
	gw := ss.GW
	sk := ss.SK

	// What is measured, and the placement the copy starts from, is as of
	// now.
	sk.MakeThrough(hg)
	right := gw.view.ProjRight
	width, err := sk.LinkExtent(hg, right)
	if err != nil {
		ss.Report(fmt.Errorf("can't duplicate the part: %w", err))
		return
	}
	right = right.WithMagnitude(width)
	offset := geom.Vector{X: micron(right.X), Y: micron(right.Y), Z: micron(right.Z)}

	var h core.HGroup
	err = sk.UndoRememberFor(func() (err error) {
		h, err = sk.DuplicateLink(hg, offset)
		return err
	})
	if err != nil {
		ss.Report(fmt.Errorf("can't duplicate the part: %w", err))
		return
	}
	sk.Unsaved = true
	ss.UndoEnableMenus()

	ss.applyEngineSettings()
	sk.Refresh()
	ss.afterGenerate()
	if g := sk.Group(h); g != nil {
		ss.groupActivate(g)
	}
	ss.TW.ScreenSelectGroup(0, h.V)
	gw.ClearSuper()
}

// micron is v to the thousandth of a mm, which a placement does not
// need finer and a file reads more plainly.
func micron(v float64) float64 { return math.Round(v*1000)/1000 + 0 }
