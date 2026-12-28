package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/res"
)

// The icons are drawn for a black ground: white lines, with green and
// magenta for points and constraints. The light theme's are made from them
// as they are loaded, so that an icon is drawn once.

// iconKey names an icon as one of the themes shows it.
type iconKey struct {
	path  string
	light bool
}

// icon is the picture icons/<path>.png for palette p, loaded the first time
// it is drawn. Each application keeps its own: windows of different ones may
// draw at the same time.
func (ss *Application) icon(p *palette, path string) *res.Pixmap {
	key := iconKey{path, p.light}
	if pm, ok := ss.icons[key]; ok {
		return pm
	}
	pm := res.LoadPng("icons/" + path + ".png")
	if p.light {
		pm = iconForLight(pm)
	}
	if ss.icons == nil {
		ss.icons = map[iconKey]*res.Pixmap{}
	}
	ss.icons[key] = pm
	return pm
}

// iconForLight is an icon drawn for a dark ground as it looks on a light one.
func iconForLight(pm *res.Pixmap) *res.Pixmap {
	out := res.NewPixmap(res.FormatRGBA, pm.Width, pm.Height)
	for y := range pm.Height {
		for x := range pm.Width {
			out.SetPixel(x, y, pixelForLight(pm.Pixel(x, y)))
		}
	}
	return out
}

// pixelForLight turns a pixel's darkness into transparency, since black in
// an icon is its ground and a grey one the edge of a line or something meant
// to be faint, and what is left into ink: white becomes nearly black, and a
// colour a dark one of the same hue. A colour is kept more solid than a
// grey, or the dim ones (the normals' teal) would be lost.
func pixelForLight(c core.RGBA) core.RGBA {
	r, g, b := c.RedF(), c.GreenF(), c.BlueF()
	most := max(r, g, b)
	if most == 0 {
		return core.RGBA{}
	}
	r, g, b = r/most, g/most, b/most
	white := min(r, g, b)
	ink := func(v float32) float32 { return 0.72*(v-white) + 0.1*white }
	r, g, b = ink(r), ink(g), ink(b)
	// Green and cyan are bright at the strength that suits red and blue.
	if bright := 0.3*r + 0.59*g + 0.11*b; bright > 0.33 {
		r, g, b = r*0.33/bright, g*0.33/bright, b*0.33/bright
	}
	solid := min(1, most*(2-white))
	return core.RGBAFromFloat(r, g, b, solid*c.AlphaF())
}
