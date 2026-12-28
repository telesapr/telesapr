package ui

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// A drag of a handle changes the group's measure at each frame through
// Sketch.DragMeasure, and regenerates as a drag of the geometry does
// (draggingGeometry): on the thread, or off it with DragSolidsLate. One
// step of undo is remembered before the first change; Esc takes it back.
//
// A fillet, a chamfer or a shell can be asked for more than the solid has
// room for. The solid it then leaves is the one before it, which would
// blink back at every such frame of the drag; the drag stops at the last
// value that made one instead, and says why.

// handleWatch is a drag of a handle, and what is known of the values it
// tried. With the solids made off the thread it outlives the drag, until
// the solid of the last value is made.
type handleWatch struct {
	sk    *sketch.Sketch
	group core.HGroup
	place sketch.MeasurePlace
	// grab is where the pointer was from the arrow's tail at the start.
	grab    geom.Point2d
	start   float64
	unsaved bool // whether the drawing had unsaved changes at the start

	// good is the last value that made a solid, unless hasGood is false:
	// the group had none when the drag started.
	good    float64
	hasGood bool
	// least and most are values refused, below and above good.
	least, most float64
	why         string // what the group said of the last value refused
	// stopped is what the window says while the pointer is past such a
	// value.
	stopped string
}

// startHandleDrag starts a drag of the shown handle, taken at from.
func (gw *graphicsWindow) startHandleDrag(from geom.Point2d) bool {
	h, ok := gw.shownHandle()
	if !ok || !h.draggable() {
		return false
	}
	ss, sk := gw.ss, gw.sk()
	g := sk.Group(h.group)
	w := &handleWatch{
		sk: sk, group: h.group, place: h.place, grab: from.Minus(h.tail),
		start: h.v, unsaved: sk.Unsaved,
		good: h.v, hasGood: measureMade(g),
		least: math.Inf(-1), most: math.Inf(1),
	}
	ss.UndoRemember()
	gw.handle.watch = w
	gw.pending.operation = pendingDraggingHandle
	// A job from an earlier edit would be made for a state that is past.
	ss.stopShellJob()
	return true
}

// measureMade reports whether g made what its measure asks for.
func measureMade(g *sketch.Group) bool {
	return g.IsSolvedOkay() && g.Problem.Msg == "" && !g.BooleanFailed
}

// dragHandle moves the arrow's tail to the pointer at mp, as near as the
// measure can take it.
func (gw *graphicsWindow) dragHandle(mp geom.Point2d) {
	w, sk := gw.handle.watch, gw.sk()
	// Whatever comes of it, the next move waits for a frame.
	defer gw.Invalidate(false)
	if w == nil || w.sk != sk || sk.Group(w.group) == nil {
		return
	}
	g := sk.Group(w.group)
	now := g.Measured(sk)
	v := gw.measureNear(g, w.place.At, now, mp.Minus(w.grab))
	w.stopped = ""
	if v <= w.least || v >= w.most {
		v = w.good
		w.stopped = w.stopText(gw.ss, g)
	}
	if v == now {
		return
	}
	// A value the group can't have, as a depth of zero on the way to the
	// other side, leaves it as it is.
	if err := sk.DragMeasure(w.group, v); err == nil {
		gw.ss.ScheduleShowTW()
	}
}

// stopText says why the drag stops at the last good value.
func (w *handleWatch) stopText(ss *Application, g *sketch.Group) string {
	f, _ := g.Measure()
	return fmt.Sprintf("The %s stops at %s: %s", g.FieldName(f), ss.GW.measureLabel(g, f, w.good), w.why)
}

// measureNear is the measure that brings the point at(v) nearest to the
// window's point to, from the measure now, in round numbers of the
// drawing's unit: the finer the more a pixel is worth less of it.
func (gw *graphicsWindow) measureNear(g *sketch.Group, at func(float64) geom.Vector, now float64, to geom.Point2d) float64 {
	off := func(v float64) float64 { return gw.ProjectPoint(at(v)).DistanceTo(to) }
	v, d := now, off(now)
	speed := 0.0
	for range 40 {
		s, across := gw.screenSpeed(at, v)
		rate := s.Dot(s)
		if across < 0.02 || rate == 0 {
			break // the point goes on along the line of sight
		}
		speed = math.Sqrt(rate)
		step := to.Minus(gw.ProjectPoint(at(v))).Dot(s) / rate
		if math.Abs(step)*speed < 0.01 {
			break
		}
		// Round an arc, or in perspective, a whole step may overshoot.
		for math.Abs(step)*speed >= 0.01 && off(v+step) >= d {
			step /= 2
		}
		if off(v+step) >= d {
			break
		}
		v += step
		d = off(v)
	}
	if speed == 0 {
		return now
	}
	unit := 1.0
	f, _ := g.Measure()
	if g.IsLength(f) {
		unit = gw.ss.MmPerUnit()
	}
	return roundMeasure(v/unit, 1/(speed*unit), f == sketch.GroupPitch) * unit
}

// roundMeasure is v to the nearest of a pixel's worth px rounded up to 1,
// 2 or 5 times a power of ten. A value that has to be more than zero
// (positive) is at least one such step.
func roundMeasure(v, px float64, positive bool) float64 {
	decade := math.Pow(10, math.Floor(math.Log10(px)))
	step := 10 * decade
	for _, m := range []float64{1, 2, 5} {
		if m*decade >= px*(1-1e-9) {
			step = m * decade
			break
		}
	}
	n := math.Round(v / step)
	if positive {
		n = max(n, 1)
	}
	if step < 1 {
		// By the whole number of steps in one, which a float holds, so
		// that the value is the one its decimals read as.
		return n / math.Round(1/step)
	}
	return n * step
}

// judgeHandle looks at the solid sk has made of the group a handle's drag
// changed, sk being the window's sketch or a job's copy. A value that made
// none is put back to the last that did, in the window's sketch, which is
// then to be regenerated; judgeHandle reports whether it was refused.
func (gw *graphicsWindow) judgeHandle(sk *sketch.Sketch) (refused bool) {
	w := gw.handle.watch
	if w == nil {
		return false
	}
	dragging := gw.pending.operation == pendingDraggingHandle
	if w.sk != gw.sk() || gw.sk().Group(w.group) == nil {
		gw.handle.watch = nil
		return false
	}
	g := sk.Group(w.group)
	if g == nil || g.ShellsStale {
		return false // not made yet
	}
	v := g.Measured(sk)
	if measureMade(g) {
		w.good, w.hasGood = v, true
		if !dragging {
			gw.handle.watch = nil
		}
		return false
	}
	if !w.hasGood || v == w.good {
		return false
	}
	w.why = "it can't be made there"
	if g.Problem.Msg != "" {
		w.why = g.Problem.Msg
	}
	if v > w.good {
		w.most = min(w.most, v)
	} else {
		w.least = max(w.least, v)
	}
	// The sketch may have moved on since a job copied it.
	cur := gw.sk().Group(w.group)
	if now := cur.Measured(gw.sk()); now <= w.least || now >= w.most {
		if err := gw.sk().DragMeasure(w.group, w.good); err != nil {
			return false
		}
		if dragging {
			w.stopped = w.stopText(gw.ss, cur)
		}
		gw.ss.ScheduleShowTW()
	}
	return true
}

// endHandleDrag ends a drag where it is.
func (gw *graphicsWindow) endHandleDrag() {
	ss := gw.ss
	w := gw.handle.watch
	if w == nil {
		gw.ClearPending(true)
		return
	}
	if g := gw.sk().Group(w.group); g == nil || g.Measured(gw.sk()) == w.start {
		// It ends where it started: nothing to undo.
		gw.cancelHandleDrag()
		return
	}
	gw.ClearPending(true)
	if !ss.SK.AnyShellsStale() {
		gw.handle.watch = nil
	}
	if ss.SK.RemakeStaleMeshes() {
		ss.afterGenerate()
	}
	// As at the end of any drag (MouseLeftUp).
	ss.SK.RemakeMovedDisplays()
	ss.SK.NoteChange()
	gw.Invalidate(false)
}

// cancelHandleDrag puts back what a drag of a handle changed, and reports
// whether there was one.
func (gw *graphicsWindow) cancelHandleDrag() bool {
	if gw.pending.operation != pendingDraggingHandle {
		return false
	}
	ss, w := gw.ss, gw.handle.watch
	ss.stopShellJob()
	gw.handle.watch = nil
	gw.pending = pendingState{}
	// The button may still be down: moving it on is no marquee.
	gw.orig.mouseDown = false
	if w != nil && w.sk == ss.SK && ss.SK.UndoCancel() {
		ss.SK.Unsaved = w.unsaved
	}
	ss.UndoEnableMenus()
	ss.afterGenerate()
	ss.UpdateWindowTitles()
	ss.ScheduleShowTW()
	return true
}

// whyNotDragged is what the window says of a handle that was pulled and
// can't be dragged; "" when it can, or there is none.
func (gw *graphicsWindow) whyNotDragged() string {
	h, ok := gw.shownHandle()
	if !ok || h.draggable() {
		return ""
	}
	if errors.Is(gw.sk().CheckMeasureDrag(h.group), sketch.ErrMeasureDriven) {
		return fmt.Sprintf("An expression gives the %s: click it to type another.", h.name)
	}
	return fmt.Sprintf("The %s runs along the line of sight: turn the view to drag it, or click it to type one.", h.name)
}

// pressHandle takes a left press at p for the handle, when it is over it
// and no tool is in progress.
func (gw *graphicsWindow) pressHandle(p geom.Point2d) bool {
	if gw.pending.operation != pendingNone {
		return false
	}
	// The hit test before this is left out until a frame is painted.
	gw.hoverHandle(p)
	gw.handle.press = gw.handle.hover
	return gw.handle.press != handleNone
}

// pullHandle is the pointer moving to p with the button down on the
// handle.
func (gw *graphicsWindow) pullHandle(p geom.Point2d) {
	if gw.startHandleDrag(gw.orig.mouseOnButtonDown) {
		gw.handle.press = handleNone
		gw.havePainted = false
		gw.dragHandle(p)
		return
	}
	if says := gw.whyNotDragged(); says != gw.handle.still {
		gw.handle.still = says
		gw.Invalidate(false)
	}
}

// releaseHandle is the button going up at p; it reports whether it had
// gone down on the handle and dragged nothing. Where it hasn't moved, that
// was a click, which opens the value.
func (gw *graphicsWindow) releaseHandle(p geom.Point2d) bool {
	if gw.handle.press == handleNone {
		return false
	}
	pulled := gw.handle.still != ""
	gw.handle.press, gw.handle.still = handleNone, ""
	gw.Invalidate(false)
	if !pulled && p.DistanceTo(gw.orig.mouseOnButtonDown) <= 3 {
		gw.editHandle()
	}
	return true
}
