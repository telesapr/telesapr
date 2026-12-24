package ui

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Arcs are drawn three ways: from end to end, a half circle or, from the
// end of a line, tangent to it (cmdArc); from end to end and then through
// a point (cmdArcThrough); and from the centre, start and end
// (cmdArcCenter). The engine gives the arc its shape (sketch.ShapeArc),
// and says which of its points the first one clicked is.

// minArcPixels is how far on the screen an arc's end is placed from its
// start: as far as the mouse moves before a press on a point is a drag.
const minArcPixels = 3

// drawingArc reports whether an arc is being drawn.
func (gw *graphicsWindow) drawingArc() bool {
	switch gw.pending.operation {
	case pendingDraggingNewArcPoint, pendingBendingNewArc, pendingDraggingNewArcStart, pendingDraggingNewArcEnd:
		return true
	}
	return false
}

// placeArc starts a cmdArc, cmdArcThrough or cmdArcCenter at the click.
func (gw *graphicsWindow) placeArc(mx, my float64) core.HRequest {
	ss := gw.ss
	sk := gw.sk()
	mouse := geom.Point2d{U: mx, V: my}
	vw := &gw.view
	v := vw.Offset.ScaledBy(-1)
	v = v.Plus(vw.ProjRight.ScaledBy(mx / vw.Scale))
	v = v.Plus(vw.ProjUp.ScaledBy(my / vw.Scale))
	pointForceTo := func(he core.HEntity, p geom.Vector) { sk.Entity(he).PointForceTo(sk, p) }
	var hr core.HRequest

	if !gw.LockedInWorkplane() {
		ss.Error("Can't draw arc in 3d; first, activate a workplane " +
			"with Sketch -> In Workplane.")
		gw.ClearPending(true)
		return hr
	}
	command := gw.pending.command
	hr = gw.AddRequest(sketch.RequestArcOfCircle, true)
	// This fudge factor stops us from immediately failing to solve
	// because of the arc's implicit (equal radius) tangent.
	adj := vw.ProjRight.WithMagnitude(2 / vw.Scale)
	placed := hr.Entity(2)
	if command == cmdArcCenter {
		placed = hr.Entity(1)
		pointForceTo(hr.Entity(1), v)
		pointForceTo(hr.Entity(2), v.Plus(adj))
		pointForceTo(hr.Entity(3), v.Minus(adj))
	} else {
		pointForceTo(hr.Entity(1), v.Minus(adj))
		pointForceTo(hr.Entity(2), v)
		pointForceTo(hr.Entity(3), v)
	}
	gw.ConstrainPointByHovered(placed, &mouse)

	gw.ClearSuper()
	gw.AddToPending(hr)

	gw.pending.command = command
	gw.pending.request = hr
	gw.pending.arcFirst = hr.Entity(2)
	switch command {
	case cmdArcCenter:
		gw.pending.operation = pendingDraggingNewArcStart
		gw.pending.point = hr.Entity(2)
		gw.pending.description = "click start of arc"
		return hr
	case cmdArcThrough:
		gw.pending.description = "click end of arc"
	default:
		gw.pending.description = "click end of arc (draws " + gw.arcTurn() + ")"
		if _, ok := gw.arcSetsOff(); ok {
			gw.pending.description = "click end of arc (goes on along the curve; Ctrl for a half circle)"
		}
	}
	gw.pending.operation = pendingDraggingNewArcPoint
	gw.pending.point = hr.Entity(3)
	return hr
}

// arcTurn is the way an arc goes from its start to its end as the screen
// shows it: anti-clockwise, but clockwise seen from behind the workplane.
func (gw *graphicsWindow) arcTurn() string {
	n := gw.arcNormal(gw.pending.request)
	if n.Dot(gw.view.ProjRight.Cross(gw.view.ProjUp)) < 0 {
		return "clockwise"
	}
	return "anti-clockwise"
}

// arcNormal is the direction the arc of request hr goes anticlockwise
// about.
func (gw *graphicsWindow) arcNormal(hr core.HRequest) geom.Vector {
	sk := gw.sk()
	return sk.Entity(hr.Entity(0)).NormalEntity(sk).NormalN(sk)
}

// arcSetsOff is the direction in which a cmdArc sets off: on along the
// line or arc it starts at the end of, where constraints are suggested.
func (gw *graphicsWindow) arcSetsOff() (geom.Vector, bool) {
	if !gw.ss.AutomaticLineConstraints || gw.pending.command != cmdArc {
		return geom.Vector{}, false
	}
	sk := gw.sk()
	return sk.LeavingAt(sk.Entity(gw.pending.arcFirst).PointGetNum(sk), gw.activeGroupH(), gw.pending.request)
}

// arcPoint is the point under the mouse at mp in the plane of arc e, or
// the nearest in it where the plane is seen nearly edge on.
func (gw *graphicsWindow) arcPoint(e *core.Entity, mp geom.Point2d) geom.Vector {
	sk := gw.sk()
	n := e.NormalEntity(sk).NormalN(sk)
	p := gw.UnProjectPoint(mp)
	off := sk.Entity(e.Point[0]).PointGetNum(sk).Minus(p).Dot(n)
	along := gw.view.ProjRight.Cross(gw.view.ProjUp)
	if c := along.Dot(n); math.Abs(c) > 0.1 {
		return p.Plus(along.ScaledBy(off / c))
	}
	return p.Plus(n.ScaledBy(off))
}

// shapeNewArc gives the arc being drawn its shape, from the point clicked
// first to to.
func (gw *graphicsWindow) shapeNewArc(center, to geom.Vector, clockwise bool) {
	sk := gw.sk()
	pd := &gw.pending
	from := sk.Entity(pd.arcFirst).PointGetNum(sk)
	pd.arcFirst, pd.point = sk.ShapeArc(pd.request, pd.arcFirst, center, from, to, clockwise)
}

// arcMoved ends a move of the mouse that shaped the arc being drawn.
func (gw *graphicsWindow) arcMoved(mp geom.Point2d) {
	gw.orig.mouse = mp
	gw.sk().MarkGroupDirtyByEntity(gw.pending.point)
	gw.ss.ScheduleShowTW()
}

// dragNewArcPoint moves what a pendingDraggingNewArcPoint drag holds to the mouse.
func (gw *graphicsWindow) dragNewArcPoint(x, y float64, ctrlDown bool) {
	sk := gw.sk()
	mp := geom.Point2d{U: x, V: y}

	gw.UpdatePlacedPoint(gw.pending.point, x, y)
	gw.HitTestMakeSelection(mp)

	from := sk.Entity(gw.pending.arcFirst).PointGetNum(sk)
	to := sk.Entity(gw.pending.point).PointGetNum(sk)
	center, clockwise := from.Plus(to).ScaledBy(0.5), false
	if dir, ok := gw.arcSetsOff(); ok && !ctrlDown {
		if c, cw, err := sketch.ArcAlong(from, dir, to, gw.arcNormal(gw.pending.request)); err == nil {
			center, clockwise = c, cw
		}
	}
	gw.shapeNewArc(center, to, clockwise)
	if gw.pending.command == cmdArc {
		gw.suggestFor(gw.pending.request, ctrlDown)
	}
	gw.arcMoved(mp)
}

// dragNewArcBulge makes the arc of a pendingBendingNewArc pass through the
// mouse.
func (gw *graphicsWindow) dragNewArcBulge(x, y float64, ctrlDown bool) {
	sk := gw.sk()
	mp := geom.Point2d{U: x, V: y}

	gw.HitTestMakeSelection(mp)
	hr := gw.pending.request
	from := sk.Entity(gw.pending.arcFirst).PointGetNum(sk)
	to := sk.Entity(gw.pending.point).PointGetNum(sk)
	center, clockwise, err := sketch.ArcThrough(from, to, gw.arcPoint(sk.Entity(hr.Entity(0)), mp), gw.arcNormal(hr))
	if err == nil {
		// On the line between the ends the arc stays as it was.
		gw.shapeNewArc(center, to, clockwise)
	}
	gw.suggestFor(hr, ctrlDown)
	gw.arcMoved(mp)
}

// dragNewArcStart moves the start of a pendingDraggingNewArcStart to the
// mouse, showing a half circle about the centre.
func (gw *graphicsWindow) dragNewArcStart(x, y float64) {
	sk := gw.sk()
	mp := geom.Point2d{U: x, V: y}

	hr := gw.pending.request
	center := sk.Entity(hr.Entity(1)).PointGetNum(sk)
	gw.HitTestMakeSelection(mp)
	if gw.ProjectPoint(center).DistanceTo(mp) > minArcPixels {
		p := gw.arcPoint(sk.Entity(hr.Entity(0)), mp)
		sk.PlacePointTo(hr.Entity(2), p)
		sk.PlacePointTo(hr.Entity(3), center.ScaledBy(2).Minus(p))
	}
	gw.arcMoved(mp)
}

// dragNewArcEnd moves the end of a pendingDraggingNewArcEnd round the
// centre to the mouse. The arc goes the way the mouse left the start.
func (gw *graphicsWindow) dragNewArcEnd(x, y float64, ctrlDown bool) {
	sk := gw.sk()
	mp := geom.Point2d{U: x, V: y}

	gw.HitTestMakeSelection(mp)
	hr := gw.pending.request
	n := gw.arcNormal(hr)
	center := sk.Entity(hr.Entity(1)).PointGetNum(sk)
	start := sk.Entity(gw.pending.arcFirst).PointGetNum(sk).Minus(center)
	at := gw.arcPoint(sk.Entity(hr.Entity(0)), mp).Minus(center)
	if at.Magnitude() > geom.LengthEps {
		to := at.WithMagnitude(start.Magnitude())
		turn := libm.Atan2(start.Cross(to).Dot(n), start.Dot(to))
		// The way round changes only where the mouse crosses the start, not
		// where it passes across from it.
		if last := gw.pending.arcTurn; last == 0 || turn*last < 0 && math.Abs(turn-last) < math.Pi {
			gw.pending.arcClockwise = turn < 0
		}
		gw.pending.arcTurn = turn
		if math.Abs(turn)*start.Magnitude()*gw.view.Scale > minArcPixels {
			gw.shapeNewArc(center, center.Plus(to), gw.pending.arcClockwise)
		}
	}
	gw.suggestFor(hr, ctrlDown)
	gw.arcMoved(mp)
}

// arcUnshaped reports whether an arc is being drawn that would not be one
// yet if the mouse stopped at mouse: its end is at its start, or it has
// no start.
func (gw *graphicsWindow) arcUnshaped(mouse geom.Point2d) bool {
	switch gw.pending.operation {
	case pendingDraggingNewArcStart:
		return true
	case pendingDraggingNewArcPoint, pendingDraggingNewArcEnd:
		return gw.arcAt(gw.pending.arcFirst, mouse)
	}
	return false
}

// arcAt reports whether a point of the arc being drawn, placed at mouse,
// would be where its point he is: at its pixels, or at a hovered point
// that it would be put on and he is on.
func (gw *graphicsWindow) arcAt(he core.HEntity, mouse geom.Point2d) bool {
	sk := gw.sk()
	p := sk.Entity(he).PointGetNum(sk)
	if gw.ProjectPoint(p).DistanceTo(mouse) <= minArcPixels {
		return true
	}
	e := sk.Entity(gw.hover.Entity)
	return e != nil && e.IsPoint() && e.PointGetNum(sk).Equals(p)
}

// clickPlacesArc is a left click while an arc is being drawn.
func (gw *graphicsWindow) clickPlacesArc(mx, my float64, suggestion sketch.Suggestion, hasSuggestion bool) {
	sk := gw.sk()
	mouse := geom.Point2d{U: mx, V: my}
	pd := &gw.pending

	switch pd.operation {
	case pendingDraggingNewArcStart:
		hc := pd.request.Entity(1)
		if gw.arcAt(hc, mouse) {
			return
		}
		gw.ConstrainPointByHovered(pd.point, &mouse)
		center, start := sk.Entity(hc).PointGetNum(sk), sk.Entity(pd.point).PointGetNum(sk)
		sk.PlacePointTo(pd.request.Entity(3), center.ScaledBy(2).Minus(start))
		pd.operation, pd.point = pendingDraggingNewArcEnd, pd.request.Entity(3)
		pd.description = "click end of arc (goes the way the mouse does)"
		return

	case pendingBendingNewArc:
		if e := sk.Entity(gw.hover.Entity); e != nil && e.IsPoint() &&
			!gw.arcAt(pd.arcFirst, mouse) && !gw.arcAt(pd.point, mouse) {
			sk.TryConstrain(core.ConstraintPtOnCircle, e.H, core.HEntity{}, pd.request.Entity(0), core.HEntity{}, false, false)
		}

	default:
		if gw.arcUnshaped(mouse) {
			// An arc of no radius can't be solved; go on drawing it.
			return
		}
		gw.ConstrainPointByHovered(pd.point, &mouse)
		if pd.command == cmdArcThrough {
			pd.operation = pendingBendingNewArc
			pd.description = "click a point for the arc to pass through"
			return
		}
	}
	if hasSuggestion {
		gw.applySuggestion(suggestion)
	}
	gw.ClearPending(true)
}

// arcBends reports whether a drag of arc e's curve changes its shape, as
// a circle's changes its radius: where a dimension holds the radius, or
// the arc is a copy, the drag moves the whole of it.
func (gw *graphicsWindow) arcBends(e *core.Entity) bool {
	return e.H.IsFromRequest() && e.H == e.H.Request().Entity(0) && !gw.sk().ArcRadiusHeld(e.H)
}

// dragArc bends the arc of a pendingDraggingArc to pass through the mouse.
func (gw *graphicsWindow) dragArc(x, y float64) {
	sk := gw.sk()
	mp := geom.Point2d{U: x, V: y}

	arc := sk.Entity(gw.pending.circle)
	// Where no arc passes through the mouse it stays as it was.
	_ = sk.BendArc(arc.H, gw.arcPoint(arc, mp))
	gw.orig.mouse = mp
	gw.ss.ScheduleShowTW()
}
