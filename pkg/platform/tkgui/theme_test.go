package tkgui

import (
	"testing"

	"github.com/takigo/takigo/widget"

	"github.com/telesapr/telesapr/pkg/platform"
)

// TestSetDark checks that the parts made before a theme is chosen take its
// colours, that the console keeps what was typed in it, and that what is
// made after has them too.
func TestSetDark(t *testing.T) {
	p := requireGUI(t)
	w := p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	bar, _ := p.MainMenu()
	file := bar.AddSubMenu("&File").(*Menu)
	file.AddItem("&New", nil, true)
	recent := file.AddSubMenu("&Recent").(*Menu)
	w.SetMenuBar(bar)
	w.SetVisible(true)
	c := p.CreateConsole(w).(*Console)

	check := func(pal widget.Palette) {
		t.Helper()
		ground, err := p.app.ColorCache().Get(pal.Background)
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]uint64{
			"the menu bar":      p.mainBar.bar.Background.Pixel,
			"a menu":            file.m.Background.Pixel,
			"a menu in a menu":  recent.m.Background.Pixel,
			"a menu made later": p.newMenu().m.Background.Pixel,
			"the scrollbar":     w.scrollbar.sb.Background.Pixel,
		} {
			if got != ground.Pixel {
				t.Errorf("%s has the ground %06x, want %06x", name, got, ground.Pixel)
			}
		}
		field, err := p.app.ColorCache().Get(pal.FieldBackground)
		if err != nil {
			t.Fatal(err)
		}
		if c.input.Background.Pixel != field.Pixel || c.log.Background.Pixel != field.Pixel {
			t.Error("the console kept its ground")
		}
		if got := c.typed(); got != "x := 4" {
			t.Errorf("the console has %q typed in it", got)
		}
	}
	run(p,
		func() { c.setTyped("x := 4"); p.SetDark(true) },
		func() { check(widget.DarkPalette); p.SetDark(false) },
		func() { check(widget.LightPalette) },
	)
}
