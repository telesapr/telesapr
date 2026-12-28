package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// handleColor names a colour of a handle (canvasColors.handle).
type handleColor int

const (
	handleArrow     handleColor = iota
	handleArrowLit              // under the pointer, or dragged
	handleArrowHeld             // an expression gives the value: not dragged
	handleArrowStop             // dragged as far as the solid can be made
	handleBox
	handleBoxLit
	handleBoxLine
	handleText

	numHandleColors
)

// drawHandle paints the handle over the frame; canvas has the camera of
// the user interface, whose origin is the window's bottom left.
func (gw *graphicsWindow) drawHandle(canvas render.Canvas) {
	h, ok := gw.shownHandle()
	if !ok {
		return
	}
	camera := canvas.Camera()
	at := func(p geom.Point2d) geom.Vector {
		return geom.Vector{X: p.U + camera.Width/2, Y: p.V + camera.Height/2}
	}
	dragging := gw.pending.operation == pendingDraggingHandle
	part := gw.handle.hover
	arrow, box := handleArrow, handleBox
	switch {
	case dragging && gw.handle.watch.stopped != "":
		arrow = handleArrowStop
	case dragging:
		arrow = handleArrowLit
	case h.driven:
		arrow = handleArrowHeld
	case part == handleHead || part == handleShaft:
		arrow = handleArrowLit
	}
	if part == handleLabel || part != handleNone && !h.draggable() {
		// All a click does here is to open the value.
		box = handleBoxLit
	}
	colors := gw.canvasColors().handle
	fill := func(c handleColor) render.HFill {
		return canvas.InternFill(render.Fill{Layer: render.LayerFront, Color: colors[c]})
	}
	line := func(c handleColor, width float64) render.HStroke {
		return canvas.InternStroke(render.Stroke{Layer: render.LayerFront, Color: colors[c], Width: width, Unit: render.UnitPX})
	}

	if h.endOn {
		const r = 4.5
		t := h.tail
		canvas.DrawQuad(at(geom.Point2d{U: t.U - r, V: t.V}), at(geom.Point2d{U: t.U, V: t.V + r}),
			at(geom.Point2d{U: t.U + r, V: t.V}), at(geom.Point2d{U: t.U, V: t.V - r}), fill(arrow))
	} else {
		base, side := h.headBase()
		canvas.DrawLine(at(h.tail), at(base), line(arrow, 3.5))
		var head srf.SPolygon
		head.AddEmptyContour()
		for _, p := range []geom.Point2d{
			{U: base.U + side.U*handleHeadHalf, V: base.V + side.V*handleHeadHalf},
			h.tip,
			{U: base.U - side.U*handleHeadHalf, V: base.V - side.V*handleHeadHalf},
			{U: base.U + side.U*handleHeadHalf, V: base.V + side.V*handleHeadHalf},
		} {
			head.Contours[0].AddPoint(at(p))
		}
		head.Normal = geom.Vector{Z: 1}
		canvas.DrawPolygon(&head, fill(arrow))
	}

	lo, hi := h.labelLo, h.labelHi
	corners := []geom.Vector{at(lo), at(geom.Point2d{U: lo.U, V: hi.V}), at(hi), at(geom.Point2d{U: hi.U, V: lo.V})}
	canvas.DrawQuad(corners[0], corners[1], corners[2], corners[3], fill(box))
	for i, c := range corners {
		canvas.DrawLine(c, corners[(i+1)%len(corners)], line(handleBoxLine, 1))
	}
	canvas.DrawVectorText(h.label, h.labelCapSize, at(h.labelAt), geom.Vector{X: 1}, geom.Vector{Y: 1}, line(handleText, 1))

	says := gw.handle.still
	if dragging {
		says = gw.handle.watch.stopped
	}
	if says != "" {
		stroke := gw.ss.styleStroke(hstyle(core.StyleDrawError))
		stroke.Unit, stroke.Width, stroke.Layer = render.UnitPX, 1, render.LayerFront
		gw.drawStatusBelow(says, 0, canvas.InternStroke(stroke), canvas)
	}
}
