package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/render"
)

func hstyle(v uint32) core.HStyle { return core.HStyle{V: v} }

// styleStroke is a style as a canvas stroke, in the colour it has on
// screen.
func (ss *Application) styleStroke(hs core.HStyle) render.Stroke {
	s := ss.SK.StyleGet(hs)
	st := render.Stroke{
		Color:          ss.GW.canvasColors().styled(s.H, s.Color),
		StipplePattern: s.StippleType,
		StippleScale:   s.StippleScale,
		Width:          s.Width,
	}
	switch s.WidthAs {
	case core.UnitsPixels:
		st.Unit = render.UnitPX
	case core.UnitsMM:
		st.Unit = render.UnitMM
	}
	return st
}

// styleColor is a style's colour on screen.
func (ss *Application) styleColor(hs core.HStyle) core.RGBA {
	s := ss.SK.StyleGet(hs)
	return ss.GW.canvasColors().styled(s.H, s.Color)
}

// styleTextHeight is the height in pixels a label of a style is drawn at:
// the style's, at the scale set for all labels. A text sized in mm is part
// of the drawing and keeps its size.
func (ss *Application) styleTextHeight(hs core.HStyle) float64 {
	h := ss.SK.StyleTextHeight(hs, ss.GW.view.Scale)
	if ss.SK.StyleGet(hs).TextHeightAs == core.UnitsPixels {
		h *= float64(ss.LabelScale) / 100
	}
	return h
}

const (
	// canvasCapHeight is the cap height, in pixels, of what the window
	// writes over the drawing, at a label scale of 100%.
	canvasCapHeight = 15.0
	// canvasTextWeight is how wide the strokes of a label are, as a share
	// of its cap height: about a text font's.
	canvasTextWeight = 0.14
)

// canvasTextHeight is the cap height in pixels of what the window itself
// writes over the drawing: what a tool waits for, messages, the value at
// the arrow, what is measured. It is no part of the drawing, so no style
// has a say in it, only the scale set for all labels.
func (ss *Application) canvasTextHeight() float64 {
	return canvasCapHeight * float64(ss.LabelScale) / 100
}

// canvasTextStroke is the stroke of that text, in the colour of stroke.
func (ss *Application) canvasTextStroke(stroke render.Stroke) render.Stroke {
	return boldFor(render.Stroke{Layer: render.LayerFront, ZIndex: stroke.ZIndex, Color: stroke.Color, Width: 1, Unit: render.UnitPX},
		ss.canvasTextHeight())
}

// boldFor is stroke as text of cap height h pixels is drawn in: at least
// canvasTextWeight of the height wide. At a line's width the letters are
// hairlines, hard to read beside the menus and the property browser.
func boldFor(stroke render.Stroke, h float64) render.Stroke {
	if stroke.Unit == render.UnitPX {
		stroke.Width = max(stroke.Width, h*canvasTextWeight)
	}
	return stroke
}

// labelStroke is stroke as the text of a label of style hs is drawn in. A
// text sized in mm is part of the drawing, and is drawn in the style's
// own width at any zoom.
func (ss *Application) labelStroke(stroke render.Stroke, hs core.HStyle) render.Stroke {
	if ss.SK.StyleGet(hs).TextHeightAs != core.UnitsPixels {
		return stroke
	}
	return boldFor(stroke, ss.styleTextHeight(hs))
}

// defaultTextHeight is the constraint style's text height.
func (ss *Application) defaultTextHeight() float64 {
	return ss.styleTextHeight(hstyle(core.StyleConstraint))
}
