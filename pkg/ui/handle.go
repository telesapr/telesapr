package ui

import (
	"errors"
	"math"
	"strconv"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/res"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/topo"
)

// The active group's own measure, an extrusion's depth or a fillet's
// radius, has a handle on the model: an arrow where the measure ends, with
// its value beside it. The arrow is dragged to change the value, the value
// clicked to type one. It is the window's and no part of the drawing: it
// is painted over the frame (handle_draw.go), after the picture of a
// screenshot is taken, and never in an exported picture or a drawing.
//
// Here is which handle is shown, where it lies in the window, and what of
// it is under the pointer; handle_drag.go is what a drag does.

// Sizes of a handle, in pixels.
const (
	handleLength     = 70.0 // the arrow, tail to tip
	handleHeadLength = 18.0
	handleHeadHalf   = 8.0
	handleLabelGap   = 14.0 // from the tip to the value's box
	handleLabelPadU  = 7.0
	handleLabelPadV  = 7.0
	// How far off a part the pointer may be and still be on it.
	handleHeadSlack  = 4.0
	handleShaftSlack = 5.0
	// How near something to pick must be to the pointer to be picked
	// through the value's box, which covers it.
	handleLabelYields = 3.0
)

// handlePart is a part of the handle the pointer can be on.
type handlePart int

const (
	handleNone handlePart = iota
	handleHead
	handleShaft
	handleLabel
)

// measureHandle is the handle as it lies in the window: points are in
// pixels from the middle, y up.
type measureHandle struct {
	group core.HGroup
	// value is the group value that is the measure, and name what the
	// file, messages and the interface scripts call it.
	value  sketch.GroupValue
	name   string
	v      float64
	place  sketch.MeasurePlace
	driven bool // an expression gives the value

	tail, tip geom.Point2d
	// endOn is set when the arrow runs along the line of sight, or so
	// nearly that a pixel would be too much of it: a dot is drawn at the
	// tail, and there is nothing to drag.
	endOn bool

	label        string
	labelAt      geom.Point2d // where the text's baseline starts
	labelLo      geom.Point2d // the box round it
	labelHi      geom.Point2d
	labelCapSize float64
}

// draggable reports whether the arrow can be dragged as the view is.
func (h *measureHandle) draggable() bool { return !h.driven && !h.endOn }

// handleState is what the window keeps of the handle.
type handleState struct {
	hover handlePart
	// press is the part the left button went down on, until it goes up or
	// a drag starts.
	press handlePart
	// still is what the window says while a handle that can't be dragged
	// is pulled.
	still string
	// edited is the group whose measure the window's editor is open for.
	edited core.HGroup
	watch  *handleWatch
	places handlePlaces
}

// handlePlaces are the places the active group's measure shows at, kept
// until the next regeneration.
type handlePlaces struct {
	sk         *sketch.Sketch
	generation uint64
	group      core.HGroup
	places     []sketch.MeasurePlace
}

// handlesQuiet reports whether nothing is going on in the window that a
// handle would be in the way of, or be wrong in.
func (gw *graphicsWindow) handlesQuiet() bool {
	ss := gw.ss
	if ss.HideHandles || gw.inPicture || gw.sheetShown || ss.ExportMode || gw.window == nil {
		return false
	}
	if gw.pending.operation != pendingNone || gw.pending.description != "" ||
		gw.waitingCommand() != cmdNone || gw.measuring || len(gw.selection) > 0 {
		return false
	}
	// With the parts exploded the solid is drawn where the model is not.
	if gw.exploded() {
		return false
	}
	if !gw.showTextWindow {
		return true
	}
	switch tw := ss.TW; tw.shown.screen {
	case screenListOfGroups:
		return true
	case screenGroupInfo:
		return tw.shown.group == gw.activeGroupH() && !tw.awaitingInputs()
	}
	return false
}

// shownHandle is the handle the window shows, and whether it shows one.
func (gw *graphicsWindow) shownHandle() (measureHandle, bool) {
	sk := gw.sk()
	if gw.pending.operation == pendingDraggingHandle {
		w := gw.handle.watch
		if w == nil || sk.Group(w.group) == nil {
			return measureHandle{}, false
		}
		return gw.layHandle(sk.Group(w.group), w.place), true
	}
	if !gw.handlesQuiet() {
		return measureHandle{}, false
	}
	g := sk.Group(gw.activeGroupH())
	if g == nil {
		return measureHandle{}, false
	}
	place, ok := gw.choosePlace(gw.measurePlaces(g), g.Measured(sk))
	if !ok {
		return measureHandle{}, false
	}
	if keep, on := gw.sectionKeep(); on && place.At(g.Measured(sk)).Dot(keep.N) > keep.D+geom.LengthEps {
		return measureHandle{}, false // cut away
	}
	return gw.layHandle(g, place), true
}

// measurePlaces are the places the measure of the active group g shows at:
// none for a group of a thread, whose screen is the thread's, one that is
// suppressed, and one whose measure a dimension holds, which is there to
// be edited itself.
func (gw *graphicsWindow) measurePlaces(g *sketch.Group) []sketch.MeasurePlace {
	sk := gw.sk()
	c := &gw.handle.places
	if c.sk == sk && c.generation == sk.Generation && c.group == g.H {
		return c.places
	}
	*c = handlePlaces{sk: sk, generation: sk.Generation, group: g.H}
	if _, ok := g.Measure(); !ok || g.Suppress || g.SuppressAll {
		return nil
	}
	if _, threads := sk.ThreadOfGroup(g.H); threads {
		return nil
	}
	if err := sk.CheckMeasureDrag(g.H); err != nil && !errors.Is(err, sketch.ErrMeasureDriven) {
		return nil
	}
	c.places = sk.MeasurePlaces(g.H)
	return c.places
}

// choosePlace is the one of places to draw the handle at with the measure
// at v: the first that lies on a face turned to the eye and runs across
// the view, so that turning the view a little doesn't change it, else the
// one that does so best.
func (gw *graphicsWindow) choosePlace(places []sketch.MeasurePlace, v float64) (sketch.MeasurePlace, bool) {
	if len(places) == 0 {
		return sketch.MeasurePlace{}, false
	}
	eye := gw.view.ProjRight.Cross(gw.view.ProjUp)
	best, bestScore := 0, math.Inf(-1)
	for i, p := range places {
		if p.Normal == (geom.Vector{}) {
			return p, true
		}
		facing := p.Normal.Dot(eye)
		_, across := gw.screenSpeed(p.At, v)
		if facing > 0.15 && across > 0.35 {
			return p, true
		}
		if score := min(facing, 0) + across; score > bestScore {
			best, bestScore = i, score
		}
	}
	return places[best], true
}

// screenSpeed is how the point at(v) moves in the window as v grows, in
// pixels per unit of v, and how much of its movement is across the view: 1
// for all of it, 0 for movement along the line of sight.
func (gw *graphicsWindow) screenSpeed(at func(float64) geom.Vector, v float64) (geom.Point2d, float64) {
	const h = 1e-3
	a, b := at(v-h), at(v+h)
	pa, pb := gw.ProjectPoint(a), gw.ProjectPoint(b)
	d := geom.Point2d{U: (pb.U - pa.U) / (2 * h), V: (pb.V - pa.V) / (2 * h)}
	whole := b.Minus(a).Magnitude() / (2 * h) * gw.view.Scale
	if whole == 0 {
		return d, 0
	}
	return d, math.Hypot(d.U, d.V) / whole
}

// layHandle lays the handle of g's measure at place out in the window. The
// arrow points the way the measure grows, away from zero.
func (gw *graphicsWindow) layHandle(g *sketch.Group, place sketch.MeasurePlace) measureHandle {
	sk := gw.sk()
	f, _ := g.Measure()
	_, expr := g.Value(f)
	h := measureHandle{group: g.H, value: f, name: g.FieldName(f), v: g.Measured(sk), place: place, driven: *expr != ""}
	h.tail = gw.ProjectPoint(place.At(h.v))
	h.tip = h.tail
	d, across := gw.screenSpeed(place.At, h.v)
	if l := math.Hypot(d.U, d.V); across < 0.12 || l == 0 {
		h.endOn = true
	} else {
		if h.v < 0 {
			l = -l
		}
		h.tip = geom.Point2d{U: h.tail.U + d.U/l*handleLength, V: h.tail.V + d.V/l*handleLength}
	}
	h.label = gw.measureLabel(g, f, h.v)
	gw.placeLabel(&h)
	return h
}

// measureLabel is what the handle's box says: the value, with the unit,
// and the expression that gives it.
func (gw *graphicsWindow) measureLabel(g *sketch.Group, f sketch.GroupValue, v float64) string {
	ss := gw.ss
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := sign + ss.DegreeToString(v) + "°"
	if g.IsLength(f) {
		s = sign + ss.mmToStringUnit(v)
	}
	_, expr := g.Value(f)
	note := []rune(exprNote(*expr))
	const most = 28
	if len(note) > most {
		note = append(note[:most-4], []rune("...)")...)
	}
	return s + string(note)
}

// placeLabel puts the value's box beside the arrow's tip, on the side the
// arrow points to, and on the other where the window ends.
func (gw *graphicsWindow) placeLabel(h *measureHandle) {
	h.labelCapSize = gw.ss.defaultTextHeight()
	w := res.BuiltinVectorFont().Width(h.labelCapSize, h.label) + 2*handleLabelPadU
	high := h.labelCapSize + 2*handleLabelPadV
	camera := gw.Camera()
	area := gw.freeArea(&camera)
	right := h.tip.U >= h.tail.U-0.3*handleLength
	if right && h.tip.U+handleLabelGap+w > area.right() {
		right = false
	} else if !right && h.tip.U-handleLabelGap-w < area.left() {
		right = true
	}
	lo := geom.Point2d{U: h.tip.U + handleLabelGap, V: h.tip.V - high/2}
	if !right {
		lo.U = h.tip.U - handleLabelGap - w
	}
	if ahead := h.tip.U >= h.tail.U; !h.endOn && right != ahead && math.Abs(h.tip.U-h.tail.U) > 0.3*handleLength {
		// Back over the arrow: clear of it, past the tip.
		if h.tip.V < h.tail.V {
			lo.V = h.tip.V - handleLabelGap - high
		} else {
			lo.V = h.tip.V + handleLabelGap
		}
	}
	if h.tail.U >= area.left() && h.tail.U <= area.right() && math.Abs(h.tail.V-area.Mid.V) <= area.Height/2 {
		// The arrow may leave the window at its top or bottom; its value
		// stays in.
		lo.V = min(max(lo.V, area.Mid.V-area.Height/2), area.Mid.V+area.Height/2-high)
	}
	h.labelLo = lo
	h.labelHi = geom.Point2d{U: lo.U + w, V: lo.V + high}
	h.labelAt = geom.Point2d{U: lo.U + handleLabelPadU, V: lo.V + handleLabelPadV}
}

// headBase is the middle of the arrow head's base, and the unit vector
// across it.
func (h *measureHandle) headBase() (base, side geom.Point2d) {
	u, v := (h.tip.U-h.tail.U)/handleLength, (h.tip.V-h.tail.V)/handleLength
	return geom.Point2d{U: h.tip.U - u*handleHeadLength, V: h.tip.V - v*handleHeadLength}, geom.Point2d{U: -v, V: u}
}

// at is the part of the handle under p.
func (h *measureHandle) at(p geom.Point2d) handlePart {
	if !h.endOn {
		// Along the arrow from the head's base, and across it.
		base, side := h.headBase()
		d := p.Minus(base)
		across := math.Abs(d.Dot(side))
		along := d.Dot(geom.Point2d{U: side.V, V: -side.U})
		if along >= -handleHeadSlack && along <= handleHeadLength+handleHeadSlack &&
			across <= handleHeadHalf*(1-max(along, 0)/handleHeadLength)+handleHeadSlack {
			return handleHead
		}
	}
	if p.U >= h.labelLo.U && p.U <= h.labelHi.U && p.V >= h.labelLo.V && p.V <= h.labelHi.V {
		return handleLabel
	}
	if d := p.DistanceToLine(h.tail, h.tip.Minus(h.tail), true); !h.endOn && d <= handleShaftSlack ||
		h.endOn && p.DistanceTo(h.tail) <= handleShaftSlack {
		return handleShaft
	}
	return handleNone
}

// hoverHandle finds what of the handle is under the pointer at mp, once
// the model has been hit tested there. The head wins over anything in the
// model. The value's box covers what is behind it, so it wins but over a
// point, a line or a dimension the pointer is right on; and the shaft,
// which crosses the solid, takes the pointer only where there is nothing
// to pick at all.
func (gw *graphicsWindow) hoverHandle(mp geom.Point2d) {
	part := handleNone
	if h, ok := gw.shownHandle(); ok {
		part = h.at(mp)
	}
	switch part {
	case handleLabel:
		if gw.pickIsUnder(mp, handleLabelYields) {
			part = handleNone
		}
	case handleShaft:
		if !gw.hover.IsEmpty() {
			part = handleNone
		}
	}
	gw.setHandleHover(part)
	if part != handleNone {
		gw.hover.Clear()
		gw.hoverList = nil
	}
}

// overHandleHead reports whether the pointer at mp is on the arrow's head,
// where nothing of the model needs looking for.
func (gw *graphicsWindow) overHandleHead(mp geom.Point2d) bool {
	h, ok := gw.shownHandle()
	return ok && h.at(mp) == handleHead
}

// setHandleHover lights the handle and shows the hand while the pointer is
// on a part of it.
func (gw *graphicsWindow) setHandleHover(part handlePart) {
	if part == gw.handle.hover {
		return
	}
	if gw.window != nil && (part == handleNone) != (gw.handle.hover == handleNone) {
		cursor := platform.CursorHand
		if part == handleNone {
			cursor = platform.CursorPointer
		}
		gw.window.SetCursor(cursor)
	}
	gw.handle.hover = part
	gw.Invalidate(false)
}

// pickIsUnder reports whether what is hovered in the model, unless it is a
// face, lies within px pixels of mp.
func (gw *graphicsWindow) pickIsUnder(mp geom.Point2d, px float64) bool {
	s := &gw.hover
	switch {
	case s.Edge != (topo.Name{}):
		return s.At != nil && gw.ProjectPoint(*s.At).DistanceTo(mp) <= px
	case s.Entity.V != 0:
		if e := gw.sk().Entity(s.Entity); e == nil || e.IsFace() || e.IsWorkplane() {
			return false
		}
	case s.Constraint.V == 0:
		return false
	}
	for i := range gw.hoverList {
		if gw.hoverList[i].Selection.Equals(s) {
			return gw.hoverList[i].Distance <= px
		}
	}
	return false
}

// editHandle opens the window's editor over the handle's value, with what
// was typed for it, or the number it is.
func (gw *graphicsWindow) editHandle() {
	h, ok := gw.shownHandle()
	if !ok {
		return
	}
	g := gw.sk().Group(h.group)
	_, expr := g.Value(h.value)
	text := *expr
	if text == "" {
		v := h.v
		if g.IsLength(h.value) {
			v /= gw.ss.MmPerUnit()
		}
		// A nanometre is under what the solver keeps.
		text = strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
	}
	gw.setHandleHover(handleNone)
	gw.constraintBeingEdited = core.HConstraint{}
	gw.handle.edited = h.group
	width, height := gw.window.ContentSize()
	vf := res.BuiltinVectorFont()
	gw.window.ShowEditor(h.labelAt.U+width/2, height/2-h.labelAt.V, vf.Height(h.labelCapSize),
		vf.Width(h.labelCapSize, "10.000000"), false, text)
}

// handleTyped takes what was typed for a handle's value: as the property
// browser's fields do, a number or an expression, which then holds an
// extent. It reports whether the editor was a handle's.
func (gw *graphicsWindow) handleTyped(s string) bool {
	hg := gw.handle.edited
	gw.handle.edited = core.HGroup{}
	if hg.V == 0 {
		return false
	}
	ss := gw.ss
	g := gw.sk().Group(hg)
	if g == nil {
		return true
	}
	if f, ok := g.Measure(); ok && ss.exprFromString(s) != nil {
		ss.setGroupText(hg, f, s)
		ss.ScheduleShowTW()
	}
	return true
}
