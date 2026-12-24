package script

import (
	"context"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// A script written of geared parts, the drive more than a turn on from
// where they were meshed, puts them where they are, and they go on from
// there as the drawing's do.
func TestScriptKeepsGearTurns(t *testing.T) {
	t.Parallel()
	orig, err := api.Open(fixtures.Path("ui/mechanism/gears_meshed.tlspr"))
	if err != nil {
		t.Fatal(err)
	}
	set := func(d *api.Doc, angle string) (at []api.Vec) {
		t.Helper()
		if err := d.Params.Set("angle", angle); err != nil {
			t.Fatal(err)
		}
		d.Edit.Regen()
		gs := d.Groups()
		for _, g := range gs[len(gs)-3:] {
			if !g.Solved() {
				t.Errorf("angle %s: %s isn't solved", angle, g.Name())
			}
			for _, e := range g.Entities() {
				switch e.Kind() {
				case "circle":
					at = append(at, e.Center().Pos())
				case "line":
					at = append(at, e.Start().Pos())
				}
			}
		}
		return at
	}
	want := set(orig, "500")
	src, notes := orig.Script()
	if len(notes) != 0 {
		t.Errorf("not written: %q", notes)
	}
	sk := sketch.NewSketch()
	sk.NewFile()
	host := api.NewSketchHost(sk, "")
	if err := RunSource(context.Background(), Options{Host: host}, "model.go", src); err != nil {
		t.Fatal(err)
	}
	made := api.NewDoc(host)
	near := func(a, b api.Vec) bool { return a.Minus(b).Magnitude() < 1e-4 }
	if got := set(made, "500"); !slices.EqualFunc(got, want, near) {
		t.Errorf("the parts at 500 aren't where the drawing's are:\n%v\n%v", got, want)
	}
	if got, want := set(made, "-700"), set(orig, "-700"); !slices.EqualFunc(got, want, near) {
		t.Errorf("the parts at -700 aren't where the drawing's are:\n%v\n%v", got, want)
	}
}
