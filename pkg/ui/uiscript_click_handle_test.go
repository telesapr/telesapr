package ui

import (
	"fmt"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform"
)

// The scenario commands for the handle of the active group's measure
// (handle.go), by what the measure is called: depth, angle, radius,
// distance, thickness.
//
//	handle                           writes what the window shows of it
//	move-handle NAME [label|shaft]   the pointer over its head, value or shaft
//	click-handle NAME                a click on its value, which opens the editor
//	drag-handle NAME DX DY [hold]    its head dragged by so many pixels, y down
//	drag-handle NAME to V [hold]     its head dragged to where the measure is V
//
// With hold the button stays down. A name the window shows no handle for
// prints "handle missing NAME", and the command does nothing.

// handleStep runs them; false when t is none of them.
func (r *uiScriptRunner) handleStep(t []string) bool {
	switch t[0] {
	case "handle":
		r.dumpHandle()
		return true
	case "move-handle", "click-handle", "drag-handle":
	default:
		return false
	}
	if len(t) < 2 {
		r.t.Fatalf("%s: no handle named", t[0])
	}
	h, ok := r.ss.GW.shownHandle()
	if !ok || h.name != t[1] {
		fmt.Fprintf(&r.b, "handle missing %s\n", t[1])
		return true
	}
	base, _ := h.headBase()
	head := middleOf(base, h.tip)
	label := middleOf(h.labelLo, h.labelHi)
	switch t[0] {
	case "move-handle":
		at := head
		if slices.Contains(t[2:], "label") {
			at = label
		} else if slices.Contains(t[2:], "shaft") {
			at = middleOf(h.tail, base)
		}
		xs, ys := r.windowXY(at)
		r.replay(false, []string{"move", xs, ys})
	case "click-handle":
		xs, ys := r.windowXY(label)
		r.replay(false, []string{"move", xs, ys})
		r.replay(false, []string{"down", "L", xs, ys})
		r.replay(false, []string{"up", "L", xs, ys})
	case "drag-handle":
		var to geom.Point2d
		if t[2] == "to" {
			to = r.ss.GW.ProjectPoint(h.place.At(scriptFloat(t[3]))).Plus(head.Minus(h.tail))
		} else {
			to = geom.Point2d{U: head.U + scriptFloat(t[2]), V: head.V - scriptFloat(t[3])}
		}
		xs, ys := r.windowXY(head)
		r.replay(false, []string{"move", xs, ys})
		r.replay(false, []string{"down", "L", xs, ys})
		const steps = 4
		for i := 1; i <= steps; i++ {
			f := float64(i) / steps
			xs, ys = r.windowXY(geom.Point2d{U: head.U + f*(to.U-head.U), V: head.V + f*(to.V-head.V)})
			r.replay(false, []string{"move", xs, ys, "L"})
			r.settle()
		}
		if !slices.Contains(t[4:], "hold") {
			r.replay(false, []string{"up", "L", xs, ys})
		}
	}
	return true
}

// dumpHandle writes the handle the window shows, and what the pointer is
// on of it.
func (r *uiScriptRunner) dumpHandle() {
	gw := r.ss.GW
	h, ok := gw.shownHandle()
	if !ok {
		fmt.Fprintf(&r.b, "handle none\n")
		return
	}
	fmt.Fprintf(&r.b, "handle %s %q", h.name, h.label)
	if h.driven {
		fmt.Fprintf(&r.b, " driven")
	}
	if h.endOn {
		fmt.Fprintf(&r.b, " end-on")
	}
	if part := [...]string{handleHead: "head", handleShaft: "shaft", handleLabel: "label"}[gw.handle.hover]; part != "" {
		fmt.Fprintf(&r.b, " over its %s", part)
	}
	if r.gw().Cursor == platform.CursorHand {
		fmt.Fprintf(&r.b, " hand")
	}
	if w := gw.handle.watch; w != nil && w.stopped != "" {
		fmt.Fprintf(&r.b, " %q", w.stopped)
	}
	if gw.handle.still != "" {
		fmt.Fprintf(&r.b, " %q", gw.handle.still)
	}
	fmt.Fprintf(&r.b, "\n")
}

func middleOf(a, b geom.Point2d) geom.Point2d {
	return geom.Point2d{U: (a.U + b.U) / 2, V: (a.V + b.V) / 2}
}

// windowXY is a point in pixels from the window's middle, y up, as a
// script writes it.
func (r *uiScriptRunner) windowXY(p geom.Point2d) (xs, ys string) {
	width, height := r.gw().ContentSize()
	return fmtXY(p.U+width/2, height/2-p.V)
}
