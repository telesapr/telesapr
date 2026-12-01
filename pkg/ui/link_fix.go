package ui

import (
	"errors"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Assembly > Fix Part Where It Is and Free Part, and the placement rows
// of a link group's screen: the window's side of LinkGroup.Fix, Free,
// SetOffset and PlaceAtOrigin.

// partToFix is the link group the Fix and Free entries act on: the
// group of the first selected entity when that is a link, else the
// active group; zero with the message to show when it is no link.
func (ss *Application) partToFix() (core.HGroup, string) {
	gw := ss.GW
	for _, s := range gw.selection {
		if e := ss.SK.Entity(s.Entity); e != nil {
			if g := ss.SK.Group(e.Group); g != nil && g.Type == sketch.GroupLinked {
				return g.H, ""
			}
		}
	}
	if g := ss.SK.Group(gw.activeGroupH()); g != nil && g.Type == sketch.GroupLinked {
		return g.H, ""
	}
	return core.HGroup{}, "Select an entity of a linked part, or activate its link group, to fix it " +
		"where it is or free it."
}

// MenuFixPart holds the selected or active linked part where it is
// (Sketch.FixLink) or, with fix false, takes away what holds it
// (Sketch.FreeLink), as one step of undo.
func (ss *Application) MenuFixPart(fix bool) {
	hg, msg := ss.partToFix()
	if hg.V == 0 {
		ss.Error("%s", msg)
		return
	}
	ss.fixPart(hg, fix)
}

// fixPart is MenuFixPart on link group hg.
func (ss *Application) fixPart(hg core.HGroup, fix bool) {
	sk := ss.SK
	err := sk.UndoRememberFor(func() error {
		if fix {
			_, err := sk.FixLink(hg)
			return err
		}
		_, err := sk.FreeLink(hg)
		return err
	})
	switch {
	case errors.Is(err, sketch.ErrLinkTurned):
		ss.Error("Can't fix %s where it is: %s.\n\n"+
			"Fix Part Where It Is locks the part's origin and holds its orientation by a "+
			"Same Orientation with the reference plane it lies along. Turn the part by quarter "+
			"turns, or hold it by Same Orientation with a workplane turned as it is.",
			sk.GroupName(hg), err)
		return
	case err != nil:
		ss.Report(fmt.Errorf("can't %s the part %s: %w", map[bool]string{true: "fix", false: "free"}[fix],
			sk.GroupName(hg), err))
		return
	}
	sk.Unsaved = true
	ss.UndoEnableMenus()
	ss.GW.ClearSuper()
	ss.ScheduleShowTW()
}

// showLinkPlacement shows where a link group puts its part, with links
// to place it, put it back at its file's origin and fix or free it;
// above is the background of the row above, which the rows alternate.
func (tw *textWindow) showLinkPlacement(g *sketch.Group, above string) {
	sk := tw.ss.SK
	bg, next := "%Bd", "%Ba"
	if above == "%Bd" {
		bg, next = next, bg
	}
	off, err := sk.LinkOffset(g.H)
	if err != nil {
		return
	}
	tw.Printf(false, bg+"   %Ftplaced at%E (%s, %s, %s) %Fl%Ll%f%D[place]%E %Fl%Lo%f%D[at origin]%E",
		tw.ss.MmToString(off.X, false), tw.ss.MmToString(off.Y, false), tw.ss.MmToString(off.Z, false),
		lf(tw.ScreenChangeLinkPlacement), g.H.V, lf(tw.ScreenChangeLinkPlacement), g.H.V)
	if _, _, err := sk.LinkOrigin(g.H); err != nil {
		return
	}
	if sk.LinkFixed(g.H) {
		tw.Printf(false, next+"   %Fdheld where it is%E %Fl%Lf%f%D[free]%E", lf(tw.ScreenChangeLinkPlacement), g.H.V)
	} else {
		tw.Printf(false, next+"   %Fdnot held%E %Fl%Lx%f%D[fix where it is]%E", lf(tw.ScreenChangeLinkPlacement), g.H.V)
	}
}

// ScreenChangeLinkPlacement edits where link group v places its part
// ('l'), puts it at its file's origin ('o'), fixes it where it is ('x')
// or frees it ('f').
func (tw *textWindow) ScreenChangeLinkPlacement(link int, v uint32) {
	ss := tw.ss
	g := ss.SK.Group(core.HGroup{V: v})
	if g == nil || g.Type != sketch.GroupLinked {
		return
	}
	switch link {
	case 'o':
		ss.changeLink(func(sk *sketch.Sketch) error { return sk.PlaceLinkAtOrigin(g.H) })
	case 'x':
		ss.fixPart(g.H, true)
	case 'f':
		ss.fixPart(g.H, false)
	case 'l':
		off, err := ss.SK.LinkOffset(g.H)
		if err != nil {
			return
		}
		tw.ShowEditControl(13, fmt.Sprintf("%s, %s, %s",
			ss.MmToString(off.X, true), ss.MmToString(off.Y, true), ss.MmToString(off.Z, true)))
		tw.edit.meaning = editLinkPlacement
		tw.edit.group = g.H
	}
}

// editLinkPlacementDone places the part where the typed x, y, z say.
func (tw *textWindow) editLinkPlacementDone(s string) {
	ss := tw.ss
	x, y, z, ok := scanVector3(s)
	if !ok {
		ss.Error("Bad format: specify the place as x, y, z")
		return
	}
	at := vec3(x, y, z).ScaledBy(ss.MmPerUnit())
	hg := tw.edit.group
	ss.changeLink(func(sk *sketch.Sketch) error { return sk.SetLinkOffset(hg, at) })
}
