package sketch_test

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
)

// A hidden part is left out of what is drawn of the assembly, with its
// outlines, and not out of the solid's display; the copy is kept until
// something changes, and with every part shown the display is the
// group's own.
func TestHiddenPartNotDrawn(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	sk := d.Host().Sketch()
	d.Groups() // regenerate
	last := sk.Group(b.H)
	last.GenerateDisplayItems(sk)
	whole := len(last.DisplayMesh.Triangles)
	if mesh, lines := sk.ShownDisplay(last); mesh != &last.DisplayMesh || lines != &last.DisplayOutlines {
		t.Fatal("nothing hidden, yet a copy of the display is drawn")
	}

	if err := sk.HidePart(a.H, true); err != nil {
		t.Fatal(err)
	}
	d.Groups()
	last = sk.Group(b.H)
	last.GenerateDisplayItems(sk)
	mesh, lines := sk.ShownDisplay(last)
	if len(last.DisplayMesh.Triangles) != whole {
		t.Errorf("the solid's display lost triangles: %d of %d", len(last.DisplayMesh.Triangles), whole)
	}
	if n := len(mesh.Triangles); n == 0 || n*3 > whole*2 {
		t.Errorf("%d triangles drawn of %d, want about half", n, whole)
	}
	for _, tr := range mesh.Triangles {
		if g := (core.HEntity{V: uint32(tr.Meta.Face)}).Group(); g != b.H {
			t.Fatalf("a triangle of %v is drawn", g)
		}
	}
	if len(lines.Outlines) == 0 {
		t.Error("the part drawn has no outlines")
	}
	if again, _ := sk.ShownDisplay(last); again != mesh {
		t.Error("the copy was made again with nothing changed")
	}
	if hidden := sk.HiddenParts(); len(hidden) != 1 || hidden[0] != a.H {
		t.Errorf("hidden parts %v, want a", hidden)
	}

	if err := sk.HidePart(a.H, false); err != nil {
		t.Fatal(err)
	}
	if mesh, _ := sk.ShownDisplay(last); mesh != &last.DisplayMesh {
		t.Error("every part shown, yet a copy is drawn")
	}
}

// TestHiddenPartNotExploded checks that the exploded view takes apart
// the solid as shown: a hidden part stays out of it too.
func TestHiddenPartNotExploded(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	sk := d.Host().Sketch()
	d.Groups() // regenerate
	if err := sk.HidePart(a.H, true); err != nil {
		t.Fatal(err)
	}
	if err := sk.SetExplode("2"); err != nil {
		t.Fatal(err)
	}
	d.Groups()
	last := sk.Group(b.H)
	last.GenerateDisplayItems(sk)
	shown, _ := sk.ShownDisplay(last)
	mesh, _, _, ok := sk.ExplodedDisplay(last)
	if !ok {
		t.Fatal("no exploded display")
	}
	if len(mesh.Triangles) != len(shown.Triangles) {
		t.Errorf("%d triangles exploded, %d shown", len(mesh.Triangles), len(shown.Triangles))
	}
	for _, tr := range mesh.Triangles {
		if g := (core.HEntity{V: uint32(tr.Meta.Face)}).Group(); g != b.H {
			t.Fatalf("a triangle of hidden %v is exploded", g)
		}
	}
	if err := sk.HidePart(a.H, false); err != nil {
		t.Fatal(err)
	}
	if mesh, _, _, _ := sk.ExplodedDisplay(last); len(mesh.Triangles) != len(last.DisplayMesh.Triangles) {
		t.Errorf("every part shown, yet %d of %d triangles exploded", len(mesh.Triangles), len(last.DisplayMesh.Triangles))
	}
}
