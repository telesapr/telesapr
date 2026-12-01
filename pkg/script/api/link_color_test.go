package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// faceColors are the colours of the faces group g makes, each once.
func faceColors(d *Doc, g Group) map[core.RGBA]bool {
	colors := map[core.RGBA]bool{}
	d.read(func(sk *sketch.Sketch) {
		for _, s := range sk.Group(g.H).ThisShell.Surface {
			colors[s.Color] = true
		}
	})
	return colors
}

// A link given a colour draws every face of its part in it, opaque, and
// takes an opacity then; ClearColor gives the part's own colours back.
// Each change is one undo step, a save and a load keep the colour, and
// misuse is refused: an opacity on a link with its part's colours, a
// ClearColor on a group that isn't a link.
func TestLinkColor(t *testing.T) {
	t.Parallel()
	// The model and its parts are copied first and opened from the copy:
	// a model is saved only on the volume of the files it links, and on
	// Windows the temporary folder may be on another drive than testdata.
	dir := t.TempDir()
	for _, f := range []string{"boxlid.tlspr", "box.tlspr", "lid.tlspr"} {
		copyFile(t, filepath.Join("..", "..", "..", "testdata", "ui", "mechanism", f), filepath.Join(dir, f))
	}
	d, err := Open(filepath.Join(dir, "boxlid.tlspr"))
	if err != nil {
		t.Fatal(err)
	}
	gs := d.Groups()
	lid := gs[len(gs)-1]
	own := faceColors(d, lid)
	if lid.AsLink().Colored() || len(own) == 0 {
		t.Fatalf("a new link colored %v, its part's colours %v", lid.AsLink().Colored(), own)
	}
	failsWith(t, "own colours", func() { lid.SetOpacity(0.5) })

	step := d.Host().(*SketchHost).BeginEval // each a console line's undo step
	step()
	lid.SetColor(200, 30, 30)
	red := core.NewRGBA(200, 30, 30, 255)
	if got := faceColors(d, lid); !lid.AsLink().Colored() || len(got) != 1 || !got[red] {
		t.Errorf("colored %v, faces %v, want all %v", lid.AsLink().Colored(), got, red)
	}
	step()
	lid.SetOpacity(0.5)
	if r, g, b := lid.Color(); r != 200 || g != 30 || b != 30 || lid.Opacity() < 0.49 || lid.Opacity() > 0.51 {
		t.Errorf("colour %d %d %d, opacity %g", r, g, b, lid.Opacity())
	}

	path := filepath.Join(dir, "saved.tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ags := again.Groups()
	if l := ags[len(ags)-1]; !l.AsLink().Colored() || l.Opacity() != lid.Opacity() {
		t.Errorf("loaded: colored %v, opacity %g", l.AsLink().Colored(), l.Opacity())
	}

	if !d.Edit.Undo() || lid.Opacity() != 1 || !lid.AsLink().Colored() {
		t.Errorf("undo of the opacity: %g, colored %v", lid.Opacity(), lid.AsLink().Colored())
	}
	if !d.Edit.Undo() || lid.AsLink().Colored() {
		t.Error("undo of the colour left it colored")
	}
	if !d.Edit.Redo() || !lid.AsLink().Colored() {
		t.Error("redo of the colour left it with the part's colours")
	}
	step()
	lid.AsLink().ClearColor()
	if got := faceColors(d, lid); lid.AsLink().Colored() || len(got) != len(own) {
		t.Errorf("cleared: colored %v, faces %v, want %v", lid.AsLink().Colored(), got, own)
	}
	lid.AsLink().ClearColor() // already its part's: nothing to do

	failsWith(t, "link", func() { gs[0].AsLink().ClearColor() })
}

// copyFile copies the file at from to to.
func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
