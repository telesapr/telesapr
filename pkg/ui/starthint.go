package ui

import (
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/res"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// An empty drawing says on the canvas how to begin, until something is
// drawn or the user hides the lines, which the settings remember.

// startHintClose is the last of those lines, a click on which hides them.
const startHintClose = "[hide these lines]"

// startHint are the lines, none when the drawing holds something, a tool
// says what it waits for in their place, or they are hidden.
func (gw *graphicsWindow) startHint() []string {
	ss, sk := gw.ss, gw.sk()
	if ss.HideStartHint || gw.inPicture || gw.sheetShown || gw.pending.description != "" ||
		len(sk.Requests) > sketch.NumReferenceRequests || len(sk.Groups) > 2 || len(sk.Constraints) > 0 {
		return nil
	}
	key := func(c Command) string { return platform.AcceleratorDescription(gw.AcceleratorForCommand(c)) }
	return []string{
		fmt.Sprintf("Draw something: %s a rectangle, %s a circle, %s lines.",
			key(cmdRectangle), key(cmdCircle), key(cmdLineSegment)),
		fmt.Sprintf("%s then makes a solid of it.", key(cmdGroupExtrude)),
		fmt.Sprintf("%s finds any command by its name.", key(cmdFindCommand)),
		"Help > User's Guide makes a first part, step by step.",
		startHintClose,
	}
}

// startHintLines are the lines laid out in the corner a prompt is written
// in; the last is startHintClose.
func (gw *graphicsWindow) startHintLines(camera *render.Camera) []statusLine {
	var out []statusLine
	for _, text := range gw.startHint() {
		out = append(out, statusLines(text, gw.ss.defaultTextHeight(), len(out), gw.freeArea(camera))...)
	}
	return out
}

// drawStartHint writes the lines.
func (gw *graphicsWindow) drawStartHint(canvas render.Canvas) {
	camera := canvas.Camera()
	lines := gw.startHintLines(camera)
	if len(lines) == 0 {
		return
	}
	stroke := gw.ss.styleStroke(hstyle(core.StyleActiveGrp))
	stroke.Unit = render.UnitPX
	stroke.Width = 1
	stroke.Layer = render.LayerFront
	link := stroke
	link.Color = colorFromTable(&fgColorTable, 'l')
	h := gw.ss.defaultTextHeight()
	for i, l := range lines {
		hcs := canvas.InternStroke(stroke)
		if i == len(lines)-1 {
			hcs = canvas.InternStroke(link)
		}
		canvas.DrawVectorText(l.Text, h/camera.Scale, camera.UnProjectPoint(l.At), camera.ProjRight, camera.ProjUp, hcs)
	}
}

// closeStartHint hides the lines when (mx, my) is on the last of them, and
// reports whether it did.
func (gw *graphicsWindow) closeStartHint(mx, my float64) bool {
	camera := gw.Camera()
	lines := gw.startHintLines(&camera)
	if len(lines) == 0 {
		return false
	}
	const slack = 4
	h := gw.ss.defaultTextHeight()
	at := lines[len(lines)-1].At
	if mx < at.U-slack || mx > at.U+res.BuiltinVectorFont().Width(h, startHintClose)+slack ||
		my < at.V-slack || my > at.V+h+slack {
		return false
	}
	gw.ss.HideStartHint = true
	gw.Invalidate(false)
	return true
}
