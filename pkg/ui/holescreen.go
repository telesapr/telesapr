package ui

import (
	"fmt"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/thread"
)

// newHoleSize is the screw a new hole is for, until its screen says
// otherwise.
const newHoleSize = "M6"

// groupHole sets up a cmdGroupHole group, or reports why it can't be made.
func (ss *Application) groupHole(g *sketch.Group) bool {
	hg, err := ss.SK.NewHoleFor(newHoleSize, thread.FitMedium, 0, "")
	if err != nil {
		ss.Error("Can't drill holes. %s.\n\n"+
			"Hole drills the solid at every point of the active sketch, a sketch in a workplane, "+
			"square to it. Start the sketch on the face to drill (Features -> Sketch On Face), "+
			"draw a point at each hole (Sketch -> Datum Point), and choose Hole again. A point "+
			"made construction gets no hole. The group's screen sets the size, the depth, and a "+
			"counterbore or a countersink.", capitalize(err.Error()))
		return false
	}
	*g = hg
	return true
}

// What an edit of a hole's screen sets, the link's letter and the edit's
// place (tw.edit.i).
const (
	holeSize     = 's'
	holeDiameter = 'd'
	holeDepth    = 'l'
	holeHead     = 'h'
	holeHeadDeep = 'e'
	holeSink     = 'a'
	holeTip      = 't'
)

// holeValues are the group's values behind the lengths on the screen.
var holeValues = map[int]sketch.GroupValue{
	holeDiameter: sketch.GroupCopies,
	holeDepth:    sketch.GroupPitch,
	holeHead:     sketch.GroupValC,
	holeHeadDeep: sketch.GroupExtent,
}

// showHoleInfo shows the settings of a sketch.GroupHole group.
func (tw *textWindow) showHoleInfo(g *sketch.Group) {
	ss := tw.ss
	length := func(bg byte, label string, link int, zero string) {
		val, expr := g.Value(holeValues[link])
		text := zero
		if *val != 0 || zero == "" {
			text = ss.MmToString(*val, false)
		}
		tw.Printf(false, "%Bp   %Ft%s%E %s%s %Fl%Lp%f%D[change]%E", bg, label, text, exprNote(*expr),
			link, lf(tw.ScreenChangeHole), g.H.V)
	}
	plain := func(bg byte, label, text string, link int) {
		tw.Printf(false, "%Bp   %Ft%s%E %s %Fl%Lp%f%D[change]%E", bg, label, text,
			link, lf(tw.ScreenChangeHole), g.H.V)
	}
	tw.showSourceTitle(g, "drill at the points of")
	size := "none"
	if s, fit, ok := g.HoleSize(); ok {
		size = s + " " + fit.String()
	}
	plain('a', "for screw", size, holeSize)
	length('d', "diameter", holeDiameter, "")
	length('a', "depth", holeDepth, "through")
	if g.ValB != 0 {
		tip := "flat"
		if g.Hole.Tip != 0 {
			tip = fmt.Sprintf("%.4g°", g.Hole.Tip)
		}
		plain('d', "drill's point", tip, holeTip)
	}
	tw.Printf(false, "%Ba   %f%D%Lc%Fd%s plain%E  %f%D%Lc%Fd%s counterbore%E",
		lf(tw.ScreenChangeHoleKind), uint32(sketch.HolePlain), radioMark(g.Hole.Kind == sketch.HolePlain),
		lf(tw.ScreenChangeHoleKind), uint32(sketch.HoleCounterbore), radioMark(g.Hole.Kind == sketch.HoleCounterbore))
	tw.Printf(false, "%Ba   %f%D%Lc%Fd%s countersink%E",
		lf(tw.ScreenChangeHoleKind), uint32(sketch.HoleCountersink), radioMark(g.Hole.Kind == sketch.HoleCountersink))
	switch g.Hole.Kind {
	case sketch.HoleCounterbore:
		length('d', "head diameter", holeHead, "")
		length('a', "head depth", holeHeadDeep, "")
	case sketch.HoleCountersink:
		length('d', "head diameter", holeHead, "")
		plain('a', "head angle", fmt.Sprintf("%.4g°", g.Hole.Sink), holeSink)
	case sketch.HolePlain:
	}
	tw.Printf(false, "%Bd   %f%D%Lf%Fd%s to the other side%E",
		lf(tw.ScreenChangeHoleFlip), g.H.V, checkMark(g.Hole.Flip))
}

// ScreenChangeHole edits a size of a hole, which one by the link's letter.
func (tw *textWindow) ScreenChangeHole(link int, v uint32) {
	ss := tw.ss
	g := ss.SK.Group(core.HGroup{V: v})
	if g == nil || g.Type != sketch.GroupHole {
		return
	}
	var text string
	switch link {
	case holeSize:
		if s, fit, ok := g.HoleSize(); ok {
			text = s + " " + fit.String()
		}
	case holeSink:
		text = fmt.Sprintf("%.6g", g.Hole.Sink)
	case holeTip:
		text = fmt.Sprintf("%.6g", g.Hole.Tip)
	default:
		val, expr := g.Value(holeValues[link])
		if text = *expr; text == "" {
			text = fmt.Sprintf("%.6g", *val/ss.MmPerUnit())
		}
	}
	tw.ShowEditControl(3, text)
	tw.edit.meaning = editHole
	tw.edit.group = g.H
	tw.edit.i = link
}

// holeDone takes the edit ScreenChangeHole began.
func (tw *textWindow) holeDone(s string) {
	ss := tw.ss
	hg := tw.edit.group
	switch link := tw.edit.i; link {
	case holeSize:
		g := ss.SK.Group(hg)
		if g == nil {
			return
		}
		size, fit := strings.TrimSpace(s), g.Hole.Fit
		// The fit follows the size, "M6 fine"; left out, it stays.
		if i := strings.LastIndexByte(size, ' '); i > 0 {
			if f, err := thread.ParseHoleFit(size[i:]); err == nil {
				size, fit = size[:i], f
			}
		}
		ss.parameterEdit(func() error { return ss.SK.SetHoleSize(hg, size, fit) })
	case holeSink, holeTip:
		e := ss.exprFromString(s)
		if e == nil {
			return
		}
		set := ss.SK.SetHoleTip
		if link == holeSink {
			set = ss.SK.SetHoleSink
		}
		angle := ss.evalExpr(e)
		ss.parameterEdit(func() error { return set(hg, angle) })
	default:
		if e := ss.exprFromString(s); e != nil {
			ss.setGroupText(hg, holeValues[link], s)
		}
	}
}

// ScreenChangeHoleKind gives a hole another mouth.
func (tw *textWindow) ScreenChangeHoleKind(link int, v uint32) {
	hg := tw.shown.group
	tw.ss.parameterEdit(func() error { return tw.ss.SK.SetHoleKind(hg, sketch.HoleKind(v)) })
}

// ScreenChangeHoleFlip drills a hole to the other side of its sketch.
func (tw *textWindow) ScreenChangeHoleFlip(link int, v uint32) {
	g := tw.ss.SK.Group(core.HGroup{V: v})
	if g == nil {
		return
	}
	flip := !g.Hole.Flip
	tw.ss.parameterEdit(func() error { return tw.ss.SK.SetHoleFlip(g.H, flip) })
}
