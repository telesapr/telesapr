package ui

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// The model on a light canvas. The line styles are made for black: the
// lines being drawn are white, the hovered one yellow. A drawing keeps its
// styles in its file and the user's own in the settings, so a theme must
// not write into them: a style that still has the colour it was made with
// is only shown in another, here, as it is drawn on the screen. A colour
// or a background the user chose is shown as it is. Pictures and exports
// don't come through here (graphicsWindow.plain).

// canvasColors are a palette's colours for the canvas.
type canvasColors struct {
	// background is what a canvas of the default background is.
	background core.RGBA
	// styles are what the default styles of the default colour are drawn
	// in, by their handles, and filled the default fill of a custom one;
	// nil draws all as they are.
	styles map[uint32]core.RGBA
	filled core.RGBA
	// litWider is how many pixels wider a line is drawn while it is
	// hovered or selected. Yellow and red stand out on black by their
	// brightness; no dark colour does so among the other dark lines.
	litWider float64
	// solid is what a solid of the default colour is drawn in, and glow
	// how much of the light that falls on solids comes from everywhere
	// rather than from the lights, on top of the ambient light set: a
	// face that looks at the user has only the ambient light, and would
	// be nearly black on a light canvas.
	solid core.RGBA
	glow  float64
	// Entities their constraints don't fix: one some of whose parameters
	// can move, and one that nothing holds.
	partlyFree, free core.RGBA
	// conflict is a constraint the active group's failed solve blames.
	conflict core.RGBA
	// meshEdge is the triangles' edges, shown on request.
	meshEdge core.RGBA
	// link is a line on the canvas that can be clicked (startHint).
	link core.RGBA
	// axes are x, y and z in the corner of the view, and origin the same
	// at the model's origin, fainter.
	axes, origin [3]core.RGBA
	// handle are the colours of the arrow at a group's size.
	handle [numHandleColors]core.RGBA
}

var darkCanvas = canvasColors{
	background: rgbi(0, 0, 0),
	partlyFree: rgbi(100, 180, 255),
	free:       rgbi(255, 160, 70),
	conflict:   rgbi(255, 60, 60),
	meshEdge:   rgbi(0, 255, 0),
	link:       rgbi(100, 200, 255),
	axes:       [3]core.RGBA{rgbi(255, 0, 0), rgbi(0, 255, 0), rgbi(0, 0, 255)},
	origin:     [3]core.RGBA{rgbi(100, 0, 0), rgbi(0, 100, 0), rgbi(0, 0, 100)},
	handle: [numHandleColors]core.RGBA{
		handleArrow:     rgbi(255, 140, 0),
		handleArrowLit:  rgbi(255, 205, 70),
		handleArrowHeld: rgbi(150, 150, 150),
		handleArrowStop: rgbi(235, 50, 40),
		handleBox:       rgbi(255, 255, 255),
		handleBoxLit:    rgbi(255, 240, 190),
		handleBoxLine:   rgbi(90, 90, 90),
		handleText:      rgbi(0, 0, 0),
	},
}

var lightCanvas = canvasColors{
	background: rgbi(250, 250, 248),
	styles: map[uint32]core.RGBA{
		core.StyleActiveGrp:    rgbi(20, 20, 20),
		core.StyleConstruction: rgbi(0, 125, 0),
		core.StyleDatum:        rgbi(0, 135, 0),
		core.StyleSolidEdge:    rgbi(60, 60, 60),
		core.StyleConstraint:   rgbi(150, 0, 150),
		core.StyleSelected:     rgbi(225, 0, 35),
		core.StyleHovered:      rgbi(110, 60, 255),
		core.StyleContourFill:  rgbi(190, 228, 228),
		core.StyleNormals:      rgbi(60, 125, 125),
		core.StyleAnalyze:      rgbi(0, 125, 140),
		core.StyleDrawError:    rgbi(215, 0, 0),
		core.StyleDimSolid:     rgbi(255, 255, 253),
		core.StyleHiddenEdge:   rgbi(105, 105, 105),
		core.StyleOutline:      rgbi(40, 40, 40),
	},
	filled:     rgbi(205, 205, 205),
	solid:      rgbi(235, 235, 233),
	glow:       0.65,
	litWider:   2,
	partlyFree: rgbi(0, 100, 205),
	free:       rgbi(195, 85, 0),
	conflict:   rgbi(225, 0, 60),
	meshEdge:   rgbi(0, 135, 0),
	link:       rgbi(0, 92, 170),
	axes:       [3]core.RGBA{rgbi(215, 0, 0), rgbi(0, 135, 0), rgbi(0, 0, 225)},
	origin:     [3]core.RGBA{rgbi(225, 150, 150), rgbi(140, 195, 140), rgbi(160, 160, 230)},
	handle: [numHandleColors]core.RGBA{
		handleArrow:     rgbi(190, 90, 0),
		handleArrowLit:  rgbi(110, 60, 255),
		handleArrowHeld: rgbi(110, 110, 110),
		handleArrowStop: rgbi(215, 0, 0),
		handleBox:       rgbi(255, 255, 255),
		handleBoxLit:    rgbi(235, 228, 255),
		handleBoxLine:   rgbi(90, 90, 90),
		handleText:      rgbi(0, 0, 0),
	},
}

// sameColor compares two colours, not how see-through they are.
func sameColor(a, b core.RGBA) bool { return a.WithAlpha(255) == b.WithAlpha(255) }

// styled is what a line of style hs, whose colour is c, is drawn in: c, or
// the palette's colour for the style if c is the one it was made with. A
// custom style is made in the active group's colour.
func (p *canvasColors) styled(hs core.HStyle, c core.RGBA) core.RGBA {
	if p.styles == nil {
		return c
	}
	if hs.V == core.StyleNoStyle || hs.V >= core.StyleFirstCustom {
		hs.V = core.StyleActiveGrp
	}
	for i := range core.StyleDefaults {
		if d := &core.StyleDefaults[i]; d.H == hs && sameColor(d.Color, c) {
			if shown, ok := p.styles[hs.V]; ok {
				return shown.WithAlpha(c.Alpha)
			}
		}
	}
	return c
}

// filledWith is what a contour filled with c is filled with.
func (p *canvasColors) filledWith(c core.RGBA) core.RGBA {
	var made core.Style
	core.FillDefaultStyle(&made, nil, true, nil)
	if p.styles != nil && sameColor(c, made.FillColor) {
		return p.filled.WithAlpha(c.Alpha)
	}
	return c
}

// lit is the light the canvas is drawn in, given the settings'.
func (p *canvasColors) lit(l render.Lighting) render.Lighting {
	l.AmbientIntensity += (1 - l.AmbientIntensity) * p.glow
	for i := range l.LightIntensity {
		l.LightIntensity[i] *= 1 - p.glow
	}
	return l
}

// shownSolid is a solid's mesh as the canvas shows it, kept while the mesh
// and the sketch it is of are what they were.
type shownSolid struct {
	of         *srf.SMesh
	generation uint64
	mesh       *srf.SMesh
}

// solidShown is mesh m of group g in the canvas's colours: m itself, but
// for the light canvas, where a solid in the colour a group is made with
// has a lighter one, as the default line styles have a darker.
func (gw *graphicsWindow) solidShown(m *srf.SMesh) *srf.SMesh {
	p := gw.canvasColors()
	if p.styles == nil {
		return m
	}
	if c := &gw.solid; c.mesh != nil && c.of == m && c.generation == gw.sk().Generation {
		return c.mesh
	}
	color := sketch.NewGroup().Color
	made := func(t *srf.STriangle) bool { return sameColor(t.Meta.RGBA, color) }
	out := *m
	if slices.ContainsFunc(m.Triangles, func(t srf.STriangle) bool { return made(&t) }) {
		out.Triangles = slices.Clone(m.Triangles)
		for i := range out.Triangles {
			if t := &out.Triangles[i]; made(t) {
				t.Meta.RGBA = p.solid.WithAlpha(t.Meta.Alpha)
			}
		}
		out.Finish()
	}
	gw.solid = shownSolid{of: m, generation: gw.sk().Generation, mesh: &out}
	return &out
}

// canvasColors is what the model is drawn in: the theme's palette, but the dark
// one, which shows the styles as they are, in a picture of the drawing and
// on a dark background the user chose, where the light one's dark lines
// would not be seen.
func (gw *graphicsWindow) canvasColors() *canvasColors {
	p := gw.ss.palette()
	if p.light && (gw.plain || !isLight(gw.ss.shownBackground(p))) {
		return &darkPalette.canvasColors
	}
	return &p.canvasColors
}

// shownBackground is the canvas's background: the user's, or the theme's
// in place of the default black.
func (ss *Application) shownBackground(p *palette) core.RGBA {
	if sameColor(ss.BackgroundColor, darkPalette.background) {
		return p.background
	}
	return ss.BackgroundColor
}

// background is what the canvas is cleared to.
func (gw *graphicsWindow) background() core.RGBA {
	if gw.plain {
		return gw.ss.BackgroundColor
	}
	return gw.ss.shownBackground(gw.ss.palette())
}

// failedBackground is the canvas's while a group doesn't solve: a shade of
// the error style's colour that what is drawn on it can be told from.
func (gw *graphicsWindow) failedBackground() core.RGBA {
	c := gw.ss.styleColor(hstyle(core.StyleDrawError))
	if gw.canvasColors().styles == nil {
		return core.RGBAFromFloat(0.4*c.RedF(), 0.4*c.GreenF(), 0.4*c.BlueF(), 1.0)
	}
	tint := func(v float32) float32 { return 1 - 0.18*(1-v) }
	return core.RGBAFromFloat(tint(c.RedF()), tint(c.GreenF()), tint(c.BlueF()), 1.0)
}

// isLight reports whether dark lines are read better than pale ones on c:
// a grey of 118 has the same contrast to black as to white.
func isLight(c core.RGBA) bool {
	return 0.299*float64(c.Red)+0.587*float64(c.Green)+0.114*float64(c.Blue) >= 118
}
