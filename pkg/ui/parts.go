package ui

import (
	"errors"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Assembly > Parts: every linked part on one screen, with how it is
// held and what the link group's screen and the Assembly menu do to it,
// the window's side of Sketch.Parts. Showing, hiding and isolating
// change the view only (Sketch.HidePart), as the section view does, and
// not the groups' Visible: models are saved with every group's box in
// the list of groups cleared, to see the solids alone, and the box
// hides no solid. A hidden part is left out of what the window draws
// and picks (Sketch.ShownDisplay), not out of the solid, so nothing is
// regenerated, and an undo neither hides nor shows a part.

// MenuParts runs Assembly > Parts.
func (ss *Application) MenuParts() {
	ss.GW.ClearSelection()
	ss.TW.GoToScreen(screenParts)
	ss.GW.ForceTextWindowShown()
	ss.ScheduleShowTW()
}

// ScreenShowParts goes to the list of parts.
func (tw *textWindow) ScreenShowParts(link int, v uint32) {
	tw.GoToScreen(screenParts)
}

// ShowParts lists the linked parts in the group order: a part's name,
// which goes to its link group's screen and lights the part up while
// hovered, how it is held, whether its file changed on disk or it is a
// model older than its parts, the file, and links to show or hide it, isolate
// it, fix or free it, open it in a window of its own where one can be
// started, and duplicate it.
func (tw *textWindow) ShowParts() {
	ss := tw.ss
	sk := ss.SK
	parts := sk.Parts(ss.SaveFile)
	tw.Printf(true, "%FtPARTS%E")
	if len(parts) == 0 {
		tw.Printf(false, "%Ba   (none: no group links a part)")
		tw.Printf(true, "(%Fl%Ll%fback to the groups%E)", lf(tw.ScreenHome))
		return
	}
	isolated, isIsolated := sk.IsolatedPart()
	hidden := false
	for i, p := range parts {
		bg := byte('a')
		if i%2 == 1 {
			bg = 'd'
		}
		g := sk.Group(p.Group)
		name := byte('l')
		if p.Suppressed {
			name = 'g'
		}
		color, state := tw.partStateText(p)
		row := "%Bp   %Fp%Ll%D%f%h%s%E  %Fp%s%E"
		args := []any{bg, name, p.Group.V, lf(tw.ScreenSelectGroup), lf(tw.ScreenHoverPart), p.Label, color, state}
		if !p.Shown {
			row += " %Fd(hidden)%E"
		}
		if p.Changed {
			row += "  %Fxchanged on disk%E %Fl%Lr%f%D[reload]%E"
			args = append(args, lf(tw.ScreenReloadLink), p.Group.V)
		}
		if p.OutOfDate {
			row += "  %Fxolder than its parts%E %Fl%Lr%f%D[regenerate]%E"
			args = append(args, lf(tw.ScreenChangeLinkRegenerate), p.Group.V)
		}
		tw.Printf(false, row, args...)
		for _, line := range wrapPath("'"+p.File+"'", tw.cols()-10) {
			tw.Printf(false, "%Bp       %Fd%s%E", bg, line)
		}
		format, actions := tw.partActions(g, p, isIsolated && isolated == p.Group, len(parts) > 1)
		tw.Printf(false, "%Bp       "+format, append([]any{bg}, actions...)...)
		hidden = hidden || !p.Shown
	}
	if hidden {
		tw.Printf(true, "  %Fl%La%f[show all parts]%E", lf(tw.ScreenPartShown))
	}
	tw.Printf(true, "(%Fl%Ll%fback to the groups%E)", lf(tw.ScreenHome))
}

// ScreenHoverPart lights part v up in the view, as hovering an entity's
// row does the entity. It changes the hover only.
func (tw *textWindow) ScreenHoverPart(link int, v uint32) {
	gw := tw.ss.GW
	gw.hover.Clear()
	gw.hover.Part = core.HGroup{V: v}
}

// ScreenHoverGroup lights group v up in the view: a linked part whole, as
// its row in the list of parts does, and any other by its lines and
// curves.
func (tw *textWindow) ScreenHoverGroup(link int, v uint32) {
	if g := tw.ss.SK.Group(core.HGroup{V: v}); g != nil && g.Type == sketch.GroupLinked {
		tw.ScreenHoverPart(link, v)
		return
	}
	gw := tw.ss.GW
	gw.hover.Clear()
	gw.hover.Group = core.HGroup{V: v}
}

// partActions is the links of part p's row, as a format for Printf and
// its arguments; isolated is that p is the one part shown, and several
// that there are other parts to hide.
func (tw *textWindow) partActions(g *sketch.Group, p sketch.Part, isolated, several bool) (string, []any) {
	ss := tw.ss
	var format string
	var args []any
	link := func(code byte, f func(int, uint32), text string) {
		if format != "" {
			format += " "
		}
		format += "%Fl%Lp%f%D" + text + "%E"
		args = append(args, code, lf(f), p.Group.V)
	}
	if p.Shown {
		link('h', tw.ScreenPartShown, "[hide]")
	} else {
		link('s', tw.ScreenPartShown, "[show]")
	}
	switch {
	case isolated:
		link('a', tw.ScreenPartShown, "[show all]")
	case several:
		link('i', tw.ScreenPartShown, "[isolate]")
	}
	if _, _, err := ss.SK.LinkOrigin(p.Group); err == nil {
		if p.State == sketch.PartFixed {
			link('f', tw.ScreenPartFix, "[free]")
		} else {
			link('x', tw.ScreenPartFix, "[fix]")
		}
	}
	if _, why := ss.partOpenProblem(g); why == "" {
		link('o', tw.ScreenOpenPart, "[open]")
	}
	link('d', tw.ScreenPartDuplicate, "[duplicate]")
	return format, args
}

// partStateText says how part p is held, with its freedom, and the
// colour to say it in: a moving part's freedom as LinkGroup.Freedom
// counts it, a mated or free part's DOF left.
func (tw *textWindow) partStateText(p sketch.Part) (byte, string) {
	switch p.State {
	case sketch.PartFixed:
		return 's', "fixed"
	case sketch.PartMoves:
		f, err := tw.ss.SK.PartFreedomOf(p.Group)
		switch {
		case errors.Is(err, sketch.ErrNotSolved):
			return 'x', "moves in a mechanism, not solved"
		case err != nil:
			return 'x', "moves in a mechanism, not counted"
		}
		text := fmt.Sprintf("moves in a mechanism, %d DOF", f.Turns+f.Slides)
		if j := f.Joint(); j != "" {
			text += " (" + j + ")"
		}
		return 'i', text
	case sketch.PartMated:
		switch {
		case p.DOF < 0:
			return 'x', "mated, not solved"
		case p.DOF == 0:
			return 's', "mated, held"
		}
		return 'i', fmt.Sprintf("mated, %d DOF left", p.DOF)
	}
	if p.DOF < 0 {
		return 'x', "free, not solved"
	}
	return 'i', fmt.Sprintf("free, %d DOF", p.DOF)
}

// ScreenPartShown shows ('s') or hides ('h') part v, isolates it
// ('i'), or shows every part ('a'). It changes the view only, as the
// section view does: no step of undo, nothing saved, nothing
// regenerated.
func (tw *textWindow) ScreenPartShown(link int, v uint32) {
	ss := tw.ss
	sk := ss.SK
	hg := core.HGroup{V: v}
	var err error
	switch link {
	case 's', 'h':
		err = sk.HidePart(hg, link == 'h')
	case 'i':
		err = sk.IsolatePart(hg)
	case 'a':
		sk.ShowAllParts()
	}
	if err != nil {
		ss.Report(fmt.Errorf("can't hide or show the part: %w", err))
		return
	}
	// What is hovered or selected may be of a part now hidden.
	ss.GW.ClearSuper()
	ss.GW.Invalidate(true)
	ss.ScheduleShowTW()
}

// ScreenPartFix fixes part v where it is ('x') or frees it ('f'), as
// Assembly > Fix Part Where It Is and Free Part do.
func (tw *textWindow) ScreenPartFix(link int, v uint32) {
	tw.ss.fixPart(core.HGroup{V: v}, link == 'x')
}

// ScreenPartDuplicate duplicates part v, as Assembly > Duplicate Part
// does, and stays on the list of parts, where the copy is listed after
// it.
func (tw *textWindow) ScreenPartDuplicate(link int, v uint32) {
	tw.ScreenDuplicateLink(link, v)
	tw.GoToScreen(screenParts)
}
