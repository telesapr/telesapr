package ui

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/res"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// contrast is how well one colour is told from another, from 1, not at
// all, to 21, black on white, as WCAG 2 defines it: it asks for 4.5 of text
// and 3 of a line.
func contrast(a, b core.RGBA) float64 {
	luminance := func(c core.RGBA) float64 {
		linear := func(v float32) float64 {
			if v <= 0.03928 {
				return float64(v) / 12.92
			}
			return math.Pow((float64(v)+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.RedF()) + 0.7152*linear(c.GreenF()) + 0.0722*linear(c.BlueF())
	}
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// themes are the two palettes by name.
var themes = map[string]*palette{"dark": &darkPalette, "light": &lightPalette}

// TestPaletteContrast checks that each colour of the property browser's
// text is read on each ground a row can have, and that a code of one theme
// is in the other: a new code needs no more than its two lines.
func TestPaletteContrast(t *testing.T) {
	t.Parallel()
	// What can't be chosen now is meant to be faint, and the dark theme's
	// error and disabled text are as they always were.
	least := func(name string, code byte) float64 {
		switch {
		case code == 'h' && name == "dark":
			return 2.4
		case code == 'h':
			return 3
		case (code == 'g' || code == 'x') && name == "dark":
			return 4
		}
		return 4.5
	}
	// A box has only the text of what it is.
	boxes := map[int]int{'e': 'd', 'k': 'l'}
	for name, p := range themes {
		for code := range p.text {
			if (darkPalette.text[code].Alpha == 0) != (lightPalette.text[code].Alpha == 0) ||
				(darkPalette.field[code].Alpha == 0) != (lightPalette.field[code].Alpha == 0) {
				t.Errorf("code %q is in one theme only", rune(code))
			}
			if p.text[code].Alpha == 0 {
				continue
			}
			for ground := range p.field {
				// The reverse text goes on the reverse ground, and no other.
				if p.field[ground].Alpha == 0 || (code == 'r') != (ground == 'r') {
					continue
				}
				if text, ok := boxes[ground]; ok && text != code {
					continue
				}
				if c := contrast(p.text[code], p.field[ground]); c < least(name, byte(code)) {
					t.Errorf("%s theme: text %q on ground %q has a contrast of %.2f, want %.1f",
						name, rune(code), rune(ground), c, least(name, byte(code)))
				}
			}
		}
	}
}

// lightStyle is what the light canvas draws a default style in.
func lightStyle(v uint32) core.RGBA { return lightCanvas.styles[v] }

// TestLightCanvasContrast checks that every line and label the light canvas
// draws is seen on it, on its ground while a group doesn't solve, and on a
// solid's face, and that what is hovered or selected is told from the rest.
func TestLightCanvasContrast(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	r.ss.SetTheme(ThemeLight)
	gw := r.ss.GW
	ground, failed := gw.background(), gw.failedBackground()
	// A face that looks at the user has the ambient light only.
	ambient := gw.Lighting().AmbientIntensity
	face := core.RGBAFromFloat(float32(ambient)*lightCanvas.solid.RedF(), float32(ambient)*lightCanvas.solid.GreenF(),
		float32(ambient)*lightCanvas.solid.BlueF(), 1)

	lines := map[string]core.RGBA{"partly free": lightCanvas.partlyFree, "free": lightCanvas.free,
		"conflict": lightCanvas.conflict, "link": lightCanvas.link, "mesh": lightCanvas.meshEdge,
		"arrow": lightCanvas.handle[handleArrow], "held arrow": lightCanvas.handle[handleArrowHeld],
		"x": lightCanvas.axes[0], "y": lightCanvas.axes[1], "z": lightCanvas.axes[2]}
	for _, s := range core.StyleDefaults {
		switch s.H.V {
		case core.StyleContourFill, core.StyleDimSolid, core.StyleSectionCap:
			continue // Grounds, not lines.
		}
		lines[s.CnfPrefix] = lightCanvas.styled(s.H, s.Color)
	}
	for name, c := range lines {
		if got := contrast(c, ground); got < 3 {
			t.Errorf("%s has a contrast of %.2f on the canvas, want 3", name, got)
		}
		if got := contrast(c, failed); got < 2.5 {
			t.Errorf("%s has a contrast of %.2f on a failed solve's ground, want 2.5", name, got)
		}
	}
	for _, v := range []uint32{core.StyleActiveGrp, core.StyleConstraint, core.StyleSolidEdge} {
		if got := contrast(lightStyle(v), face); got < 3 {
			t.Errorf("style %d has a contrast of %.2f on a solid's face, want 3", v, got)
		}
		if got := contrast(lightStyle(v), lightStyle(core.StyleContourFill)); got < 3 {
			t.Errorf("style %d has a contrast of %.2f on a filled contour, want 3", v, got)
		}
	}
	for _, lit := range []uint32{core.StyleHovered, core.StyleSelected} {
		c := lightStyle(lit)
		for name, o := range lines {
			if o == c || name == "conflict" || name == "x" || name == "DrawError" {
				continue // Red too, and never a line of the sketch.
			}
			d := math.Hypot(math.Hypot(float64(c.Red)-float64(o.Red), float64(c.Green)-float64(o.Green)),
				float64(c.Blue)-float64(o.Blue))
			if d < 80 {
				t.Errorf("lit style %d is %.0f from %s: not told apart", lit, d, name)
			}
		}
	}
}

// themedModel opens a sketch with dimensions and a solid under it.
func themedModel(t *testing.T) *uiScriptRunner {
	t.Helper()
	r := newUIScriptRunner(t)
	path := filepath.Join(uiTestdata, "tlspr", "golden", "group", "translate_nd", "normal.tlspr")
	if !loadModel(t, r.ss, path) {
		t.Fatal("the model was not opened")
	}
	r.ss.GenerateAll(sketch.GenerateAll)
	return r
}

// TestThemeKeepsWhatIsWritten checks that a theme changes nothing that is
// saved, exported or drawn into a picture.
func TestThemeKeepsWhatIsWritten(t *testing.T) {
	t.Parallel()
	written := func(theme Theme) map[string][]byte {
		r := themedModel(t)
		ss := r.ss
		ss.SetTheme(theme)
		ss.GW.Paint()
		dir := t.TempDir()
		at := func(name string) string { return filepath.Join(dir, name) }
		out := map[string][]byte{}
		// In this order in both runs: a picture moves the view.
		for _, w := range []struct {
			name  string
			write func(string) error
		}{
			{"file.tlspr", ss.SaveToFile},
			{"view.svg", func(p string) error { return ss.ExportViewOrWireframeTo(p, false) }},
			{"mesh.obj", ss.ExportMeshTo},
			{"window.png", func(p string) error { return ss.WriteWindowPicture(p, 200, 150) }},
			{"thumb.png", func(p string) error {
				return ss.WriteThumbnail(p, 200, 150, geom.Vector{X: 1}, geom.Vector{Y: 1})
			}},
			{"image.png", func(p string) error { ss.ExportAsPngTo(p); ss.GW.Paint(); return nil }},
		} {
			if err := w.write(at(w.name)); err != nil {
				t.Fatalf("%s: %v", w.name, err)
			}
			b, err := os.ReadFile(at(w.name))
			if err != nil {
				t.Fatal(err)
			}
			out[w.name] = b
		}
		if ss.GW.plain {
			t.Error("the window was left drawing plain")
		}
		store := headless.New().Settings()
		ss.Freeze(store)
		out["background"] = fmt.Append(nil, core.ThawColor(store, "BackgroundColor", rgbi(1, 2, 3)))
		return out
	}
	dark, light := written(ThemeDark), written(ThemeLight)
	for name, want := range dark {
		if !bytes.Equal(light[name], want) {
			t.Errorf("%s is not the same with the light theme", name)
		}
	}
}

// TestThemeSwitch checks that a theme is drawn at once, that the dark one
// comes back as it was, and that both the browser's click and the menu's
// entry set it, tell the platform and mark the entry.
func TestThemeSwitch(t *testing.T) {
	t.Parallel()
	r := themedModel(t)
	ss := r.ss
	frames := func() (canvas, browser []byte) {
		ss.GW.Paint()
		ss.TW.Show()
		ss.TW.Paint()
		return slices.Clone(ss.GW.window.(*headless.Window).Frame.Pix), slices.Clone(ss.TW.window.(*headless.Window).Frame.Pix)
	}
	darkCanvas, darkBrowser := frames()
	if !r.p.Theme.Dark || r.p.Theme.Set == 0 {
		t.Error("the platform wasn't given the dark look at the start")
	}

	ss.TW.ScreenChangeTheme(0, 1)
	if ss.Theme != ThemeLight || r.p.Theme.Dark || !ss.palette().light {
		t.Fatalf("after the click: theme %q, platform dark %v", ss.Theme, r.p.Theme.Dark)
	}
	canvas, browser := frames()
	if bytes.Equal(canvas, darkCanvas) || bytes.Equal(browser, darkBrowser) {
		t.Error("the light theme draws as the dark one")
	}

	ss.GW.ActivateCommand(cmdThemeDark)
	if ss.Theme != ThemeDark || !r.p.Theme.Dark {
		t.Fatalf("after the menu entry: theme %q, platform dark %v", ss.Theme, r.p.Theme.Dark)
	}
	canvas, browser = frames()
	if !bytes.Equal(canvas, darkCanvas) || !bytes.Equal(browser, darkBrowser) {
		t.Error("the dark theme doesn't come back as it was")
	}
	for i, item := range ss.GW.themeMenuItems {
		if got, want := item.(*headless.MenuItem).Active, themeChoices[i].theme == ThemeDark; got != want {
			t.Errorf("menu entry %s is marked %v, want %v", themeChoices[i].label, got, want)
		}
	}
}

// TestThemeFollowsDesktop checks that the third choice takes the desktop's
// look, and takes it again when the platform says it changed, while the
// other two don't.
func TestThemeFollowsDesktop(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	p.Theme.DesktopLight = true
	p.Theme.Changed()
	if ss.palette().light {
		t.Fatal("the dark theme followed the desktop")
	}
	ss.SetTheme(ThemeDesktop)
	if !ss.palette().light || p.Theme.Dark {
		t.Error("a light desktop has a dark window")
	}
	p.Theme.DesktopLight = false
	p.Theme.Changed()
	if ss.palette().light || !p.Theme.Dark {
		t.Error("the window didn't follow the desktop to its dark look")
	}
}

// TestThemeSetting checks that the theme is kept in the settings, that an
// application starts in it, and that a setting nobody knows is the dark.
func TestThemeSetting(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	ss.SetTheme(ThemeLight)
	ss.SaveSettings()
	again := New(p)
	again.Init()
	if again.Theme != ThemeLight || !again.palette().light {
		t.Errorf("started again in theme %q", again.Theme)
	}
	p.Settings().FreezeString("Theme", "sepia")
	again.LoadSettings()
	if again.Theme != ThemeDark {
		t.Errorf("an unknown theme is read as %q", again.Theme)
	}
}

// TestThemeKeepsOwnColors checks that the light theme shows only the
// defaults in other colours: a style's, a background's and a solid's own
// colour are shown as they are, and on a dark background of the user's own
// the defaults are too.
func TestThemeKeepsOwnColors(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	ss.SetTheme(ThemeLight)
	active := hstyle(core.StyleActiveGrp)
	if got := ss.styleColor(active); got != lightStyle(core.StyleActiveGrp) {
		t.Errorf("the default style is drawn in %v", got)
	}
	own := rgbi(200, 30, 90)
	ss.SK.StyleGet(active).Color = own
	if got := ss.styleColor(active); got != own {
		t.Errorf("a style given %v is drawn in %v", own, got)
	}
	ss.SK.StyleGet(active).Color = rgbi(255, 255, 255)

	custom := hstyle(ss.CreateCustomStyle(false))
	if got := ss.styleColor(custom); got != lightStyle(core.StyleActiveGrp) {
		t.Errorf("a new custom style is drawn in %v", got)
	}

	for _, c := range []struct {
		ground core.RGBA
		drawn  core.RGBA
	}{
		{rgbi(200, 220, 255), lightStyle(core.StyleActiveGrp)},
		{rgbi(20, 30, 60), rgbi(255, 255, 255)},
	} {
		ss.BackgroundColor = c.ground
		if got := ss.GW.Lighting().BackgroundColor; got != c.ground {
			t.Errorf("a background of %v is drawn as %v", c.ground, got)
		}
		if got := ss.styleColor(active); got != c.drawn {
			t.Errorf("on a background of %v the default style is drawn in %v, want %v", c.ground, got, c.drawn)
		}
	}
}

// TestLightSolids checks that a solid of the default colour is shown in a
// lighter one and one the user coloured is not, and that the mesh itself
// keeps its colours.
func TestLightSolids(t *testing.T) {
	t.Parallel()
	r := themedModel(t)
	gw := r.ss.GW
	g := r.ss.SK.Group(gw.activeGroupH())
	g.GenerateDisplayItems(r.ss.SK)
	mesh := &g.DisplayMesh
	if len(mesh.Triangles) < 2 {
		t.Fatal("the model has no solid")
	}
	if gw.solidShown(mesh) != mesh {
		t.Error("the dark theme draws another mesh")
	}
	own, made := rgbi(150, 0, 0), sketch.NewGroup().Color
	for i := range mesh.Triangles {
		mesh.Triangles[i].Meta.RGBA = made
	}
	mesh.Triangles[0].Meta.RGBA = own
	gw.solid = shownSolid{}
	r.ss.SetTheme(ThemeLight)
	shown := gw.solidShown(mesh)
	if got := shown.Triangles[0].Meta.RGBA; got != own {
		t.Errorf("a face of %v is shown in %v", own, got)
	}
	if got := shown.Triangles[1].Meta.RGBA; got != lightCanvas.solid {
		t.Errorf("a face of the default colour is shown in %v", got)
	}
	if mesh.Triangles[1].Meta.RGBA != made {
		t.Error("the solid's own mesh was recoloured")
	}
	if gw.solidShown(mesh) != shown {
		t.Error("the mesh is recoloured again for each frame")
	}
}

// TestLightIcons checks that every button's picture is seen on the light
// toolbar: that it has pixels of a good contrast there, not many fewer than
// on the dark one.
func TestLightIcons(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	var paths []string
	for i := range toolbar {
		if toolbar[i].name != "" {
			paths = append(paths, "graphics-window/"+toolbar[i].name)
		}
	}
	for _, b := range ss.TW.buttons {
		switch b := b.(type) {
		case *showHideButton:
			paths = append(paths, "text-window/"+b.iconName)
		case *triStateButton:
			for _, n := range b.iconNames {
				paths = append(paths, "text-window/"+n)
			}
		}
	}
	seen := func(pm *res.Pixmap, ground core.RGBA) (n int) {
		for y := range pm.Height {
			for x := range pm.Width {
				c := pm.Pixel(x, y)
				a := c.AlphaF()
				mix := func(c, g float32) float32 { return a*c + (1-a)*g }
				if contrast(core.RGBAFromFloat(mix(c.RedF(), ground.RedF()), mix(c.GreenF(), ground.GreenF()),
					mix(c.BlueF(), ground.BlueF()), 1), ground) >= 2 {
					n++
				}
			}
		}
		return n
	}
	for _, path := range paths {
		dark, light := seen(ss.icon(&darkPalette, path), darkPalette.toolbar), seen(ss.icon(&lightPalette, path), lightPalette.toolbar)
		if light < 10 || light < dark/2 {
			t.Errorf("%s: %d pixels are seen on the light toolbar, %d on the dark", path, light, dark)
		}
	}
	if got := pixelForLight(rgbi(0, 0, 0)); got.Alpha != 0 {
		t.Errorf("an icon's black ground becomes %v", got)
	}
}

// TestLightLighting checks that the settings' lights are left as they are
// in the dark theme, and are never brighter than white in the light one.
func TestLightLighting(t *testing.T) {
	t.Parallel()
	set := render.Lighting{AmbientIntensity: 0.3, LightIntensity: [2]float64{1, 0.5}}
	if got := darkCanvas.lit(set); got != set {
		t.Errorf("the dark theme changes the light to %+v", got)
	}
	got := lightCanvas.lit(set)
	if got.AmbientIntensity <= set.AmbientIntensity || got.AmbientIntensity > 1 {
		t.Errorf("the ambient light is %g", got.AmbientIntensity)
	}
}
