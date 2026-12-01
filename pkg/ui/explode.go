package ui

// The exploded view of an assembly (an extension): each part of the
// active group's solid drawn moved away from the first, its menu
// command and its screen. The state is the sketch's (Sketch.Explode),
// so that scripts set it the same way; what is drawn moved is
// Sketch.ExplodedDisplay, and the model itself does not move.
//
// While the parts are exploded, the solid's faces and edges are not
// picked: a face picked where it is drawn would be one the model has
// elsewhere, and a constraint or a sketch put on it would land there.
// Sketch entities are picked as ever, where they are drawn: those of a
// part, its sketches and a link's points, move with it (partMove), and
// so do its cosmetic threads. The screen says so.

import (
	"cmp"
	"strconv"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// explodeStep is what the screen's [more] and [less] multiply and
// divide the factor by.
const explodeStep = 1.5

// shownDisplay is what is drawn of g's solid: its display, or with the
// exploded view on and g an assembly, the display with the parts moved
// apart.
func (gw *graphicsWindow) shownDisplay(g *sketch.Group) (*srf.SMesh, *srf.SOutlineList) {
	if m, o, _, ok := gw.sk().ExplodedDisplay(g); ok {
		return m, o
	}
	return gw.sk().ShownDisplay(g)
}

// partMove is how far the exploded view draws entity e: by the move of
// the part its group goes with (Sketch.ExplodedMoveOf), zero when the
// view is off or the group goes with no part.
func (gw *graphicsWindow) partMove(e *core.Entity) geom.Vector {
	sk := gw.sk()
	if sk.Explode == nil {
		return geom.Vector{}
	}
	g := sk.Group(gw.activeGroupH())
	if g == nil {
		return geom.Vector{}
	}
	mv, _ := sk.ExplodedMoveOf(g, e.Group)
	return mv
}

// exploded reports whether the active group's parts are drawn apart.
func (gw *graphicsWindow) exploded() bool {
	sk := gw.sk()
	if sk.Explode == nil {
		return false
	}
	g := sk.Group(gw.activeGroupH())
	if g == nil {
		return false
	}
	g.GenerateDisplayItems(sk)
	_, _, _, ok := sk.ExplodedDisplay(g)
	return ok
}

// MenuExplodeParts turns the exploded view off, or on with the factor
// it had, 1 the first time.
func (gw *graphicsWindow) MenuExplodeParts() {
	ss := gw.ss
	sk := gw.sk()
	if sk.Explode != nil {
		gw.lastExplode = sk.Explode.Factor
		sk.ClearExplode()
		gw.explodeChanged()
		return
	}
	if len(sk.ExplodedParts(gw.activeGroupH())) < 2 {
		ss.Error("Nothing to explode: the active group's solid is one part. " +
			"Explode Parts draws apart the parts of an assembly, those " +
			"linked or made with Solid Model as Assemble.")
		return
	}
	if err := sk.SetExplode(gw.lastExplode); err != nil {
		// The factor kept names a parameter since deleted.
		_ = sk.SetExplode("")
	}
	gw.explodeChanged()
	ss.TW.GoToScreen(screenExplode)
}

// syncExplodeMenu checks View > Explode Parts when the view is on,
// which a script may have changed.
func (gw *graphicsWindow) syncExplodeMenu() {
	on := gw.sk().Explode != nil
	if gw.explodeMenuItemParts != nil && on != gw.explodeMenuOn {
		gw.explodeMenuItemParts.SetActive(on)
		gw.explodeMenuOn = on
	}
}

// explodeChanged redraws for a new factor, and shows the view's state.
func (gw *graphicsWindow) explodeChanged() {
	gw.syncExplodeMenu()
	gw.persistentDirty = true
	gw.hover.Clear()
	gw.Invalidate(false)
	gw.ss.ScheduleShowTW()
}

// ShowExplode is the exploded view's screen.
func (tw *textWindow) ShowExplode() {
	ss := tw.ss
	sk := ss.SK
	e := sk.Explode
	tw.Printf(true, "%FtEXPLODED PARTS%E")
	if e == nil {
		tw.Printf(true, "The exploded view is off. Choose View > Explode Parts to")
		tw.Printf(false, "draw the parts of the assembly apart.")
		tw.Printf(true, "%Fl%Ll%f(back to home screen)%E", lf(tw.ScreenHome))
		return
	}
	factor := e.Factor
	if factor == "" {
		factor = "1"
	}
	tw.Printf(true, "%Ba   %Ftfactor%E  %s %Fl%Ll%f[change]%E %Fl%Ll%f[more]%E %Fl%Ll%f[less]%E", factor,
		lf(tw.ScreenChangeExplodeFactor), lf(tw.ScreenExplodeMore), lf(tw.ScreenExplodeLess))
	g := sk.Group(ss.GW.activeGroupH())
	var parts []sketch.ExplodedPart
	if g != nil {
		g.GenerateDisplayItems(sk)
		_, _, parts, _ = sk.ExplodedDisplay(g)
	}
	if len(parts) == 0 {
		tw.Printf(true, "%FxThe active group's solid is one part: nothing moves.%E")
	} else {
		tw.Printf(true, "%Ft each part moves from the first by the factor times%E")
		tw.Printf(false, "%Ft the distance between their centres:%E")
		for i, p := range parts {
			bg := "%Bd"
			if i%2 == 1 {
				bg = "%Ba"
			}
			tw.Printf(i == 0, bg+"   %Fd%s%E moved %s", p.Name, ss.MmToString(p.Move.Magnitude(), false))
		}
		tw.Printf(true, "%FdThe model does not move: faces and edges of the solid%E")
		tw.Printf(false, "%Fdare not picked until the view is off.%E")
	}
	tw.Printf(true, "%Fl%Ll%fturn the exploded view off%E", lf(tw.ScreenExplodeOff))
	tw.Printf(false, "%Fl%Ll%f(back to home screen)%E", lf(tw.ScreenHome))
}

func (tw *textWindow) ScreenChangeExplodeFactor(link int, v uint32) {
	e := tw.ss.SK.Explode
	if e == nil {
		return
	}
	tw.ShowEditControl(10, cmp.Or(e.Factor, "1"))
	tw.edit.meaning = editExplodeFactor
}

// scaleExplode multiplies the factor by by.
func (tw *textWindow) scaleExplode(by float64) {
	sk := tw.ss.SK
	if sk.Explode == nil {
		return
	}
	f := sk.ExplodeFactor() * by
	if f == 0 {
		f = 1
	}
	f = min(f, sketch.MaxExplodeFactor)
	if err := sk.SetExplode(strconv.FormatFloat(f, 'g', 3, 64)); err != nil {
		tw.ss.Report(err)
	}
	tw.ss.GW.explodeChanged()
}

func (tw *textWindow) ScreenExplodeMore(link int, v uint32) { tw.scaleExplode(explodeStep) }

func (tw *textWindow) ScreenExplodeLess(link int, v uint32) { tw.scaleExplode(1 / explodeStep) }

func (tw *textWindow) ScreenExplodeOff(link int, v uint32) {
	gw := tw.ss.GW
	if e := tw.ss.SK.Explode; e != nil {
		gw.lastExplode = e.Factor
	}
	tw.ss.SK.ClearExplode()
	gw.explodeChanged()
}

// EditControlDoneForExplode takes the edited factor, and reports
// whether the edit was the exploded view's.
func (tw *textWindow) EditControlDoneForExplode(s string) bool {
	if tw.edit.meaning != editExplodeFactor {
		return false
	}
	sk := tw.ss.SK
	if sk.Explode != nil {
		if err := sk.SetExplode(s); err != nil {
			tw.ss.Report(err)
		}
	}
	tw.ss.GW.explodeChanged()
	return true
}
