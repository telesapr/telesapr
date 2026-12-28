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

// defaultTextHeight is the constraint style's text height.
func (ss *Application) defaultTextHeight() float64 {
	return ss.styleTextHeight(hstyle(core.StyleConstraint))
}
