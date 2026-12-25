package sketch_test

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestOverlappingLetters extrudes texts whose letters overlap, as the
// font spaces them and by its kerning, alone and out of a plate. Each is
// a sound solid, and takes out of the plate what it is alone. The "K" of the
// font has a curve of no length.
func TestOverlappingLetters(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"fb", "fh", "gj", "qy", "fbfhfb", "K"} {
		d := api.New()
		d.Sketch.Text(text, "Gentium-R.ttf", api.V(2, 6, 0), 10).SetKerning(true)
		letters := d.Features.Extrude(3, "")
		if p := letters.Problem(); p != "" {
			t.Errorf("%s: %s", text, p)
			continue
		}
		r := letters.Analyze().Check()
		if !r.Sound() || r.Volume <= 0 {
			t.Errorf("%s: %s", text, r.String())
		}

		d = api.New()
		d.Sketch.Rect(api.V(0, 0, 0), api.V(60, 24, 0))
		d.Features.Extrude(5, "")
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Text(text, "Gentium-R.ttf", api.V(2, 6, 0), 10).SetKerning(true)
		cut := d.Features.Extrude(3, "")
		cut.SetCombine(sketch.CombineDifference)
		c := cut.Analyze().Check()
		if p := cut.Problem(); p != "" || !c.Sound() || !nearRel(60*24*5-c.Volume, r.Volume, 1e-3) {
			t.Errorf("%s cut out of a plate: %s %s, %g mm³ less, want %g", text, p, c.String(), 60*24*5-c.Volume, r.Volume)
		}
	}
}
