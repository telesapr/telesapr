package sketch_test

import (
	"errors"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// partsModel links the plate four times: a fixed where it is, b mated
// to a by its hole, c free, and d moving in a mechanism of its own.
func partsModel(t *testing.T) (d *api.Doc, a, b, c, m api.Group) {
	t.Helper()
	d, a, b = matePart(t)
	all := func(api.Entity) bool { return true }
	a.AsLink().Fix()
	d.Assembly.Concentric(first(t, a, "circle", all), first(t, b, "circle", all))
	path := a.AsLink().Path()
	var err error
	if c, err = d.Assembly.Link(path, "c"); err != nil {
		t.Fatal(err)
	}
	if m, err = d.Assembly.Link(path, "m"); err != nil {
		t.Fatal(err)
	}
	m.AsLink().SetMoves(true)
	return d, a, b, c, m
}

// Each part is listed in the group order with how it is held: fixed,
// mated, free, moving; a fixed part freed is free, a group that is no
// link has no state.
func TestPartsState(t *testing.T) {
	t.Parallel()
	d, a, b, c, m := partsModel(t)
	want := map[core.HGroup]sketch.PartState{a.H: sketch.PartFixed, b.H: sketch.PartMated,
		c.H: sketch.PartFree, m.H: sketch.PartMoves}
	parts := d.Assembly.Parts()
	if len(parts) != 4 {
		t.Fatalf("%d parts, want 4: %+v", len(parts), parts)
	}
	sk := d.Host().Sketch()
	for i, g := range []api.Group{a, b, c, m} {
		p := parts[i]
		if p.Group.H != g.H || p.Label != g.Name() || !p.Shown || p.Changed || p.Suppressed || p.File == "" {
			t.Errorf("part %d: %+v, want %s shown", i, p, g.Name())
		}
		if p.State != want[g.H].String() {
			t.Errorf("%s is %s, want %s", g.Name(), p.State, want[g.H])
		}
		if s, err := sk.PartStateOf(g.H); err != nil || s != want[g.H] {
			t.Errorf("PartStateOf(%s) = %v, %v; want %v", g.Name(), s, err, want[g.H])
		}
	}
	if parts[0].DOF != 0 || parts[2].DOF != 6 {
		t.Errorf("the fixed part has %d DOF, the free one %d; want 0 and 6", parts[0].DOF, parts[2].DOF)
	}
	a.AsLink().Free()
	if s, _ := sk.PartStateOf(a.H); s != sketch.PartFree {
		t.Errorf("freed, a is %v", s)
	}
	if _, err := sk.PartStateOf(sk.GroupOrder[0]); !errors.Is(err, sketch.ErrNotPart) {
		t.Errorf("the references are a part: %v", err)
	}
}

// Isolating a part hides every other from the view, and draws only it:
// the hidden parts' triangles are left out of what is drawn, and their
// entities are not visible, though the groups keep their Visible and
// the solid is whole. Showing all parts again draws the whole.
func TestIsolatePart(t *testing.T) {
	t.Parallel()
	d, a, b, c, m := partsModel(t)
	sk := d.Host().Sketch()
	d.Groups() // regenerate
	last := sk.Group(m.H)
	last.GenerateDisplayItems(sk)
	whole := len(last.DisplayMesh.Triangles)

	if err := sk.IsolatePart(b.H); err != nil {
		t.Fatal(err)
	}
	for _, g := range []api.Group{a, c, m} {
		if !sk.PartHidden(g.H) || !g.Visible() {
			t.Errorf("%s: hidden %v, Visible %v; want hidden from the view, Visible kept", g.Name(), sk.PartHidden(g.H), g.Visible())
		}
		for _, e := range g.Entities() {
			if e.Visible() {
				t.Fatalf("%s's %s still visible", g.Name(), e)
			}
		}
	}
	if hg, ok := sk.IsolatedPart(); !ok || hg != b.H {
		t.Errorf("isolated %v, %v; want b", hg, ok)
	}
	mesh, _ := sk.ShownDisplay(last)
	if n := len(mesh.Triangles); n == 0 || n*3 > whole {
		t.Errorf("%d triangles drawn of %d, want about a quarter", n, whole)
	}
	for _, tr := range mesh.Triangles {
		if g := (core.HEntity{V: uint32(tr.Meta.Face)}).Group(); g != b.H {
			t.Fatalf("a triangle of %v is drawn", g)
		}
	}

	if !sk.ShowAllParts() {
		t.Error("ShowAllParts says none was hidden")
	}
	if sk.PartHidden(a.H) || sk.ShowAllParts() {
		t.Error("show all parts left one hidden")
	}
	if _, ok := sk.IsolatedPart(); ok {
		t.Error("a part counts isolated with all shown")
	}
	if err := sk.HidePart(sk.GroupOrder[0], true); !errors.Is(err, sketch.ErrNotPart) {
		t.Errorf("the references hidden as a part: %v", err)
	}
}

// A group that is no link, or the one part of a model, is not
// isolated.
func TestIsolatePartAlone(t *testing.T) {
	t.Parallel()
	_, a, _ := matePart(t)
	d := api.New()
	g, err := d.Assembly.Link(a.AsLink().Path(), "only")
	if err != nil {
		t.Fatal(err)
	}
	sk := d.Host().Sketch()
	if err := sk.IsolatePart(sk.GroupOrder[0]); !errors.Is(err, sketch.ErrNotPart) {
		t.Errorf("the references isolated: %v", err)
	}
	if err := sk.IsolatePart(g.H); !errors.Is(err, sketch.ErrPartAlone) {
		t.Errorf("the one part isolated: %v", err)
	}
}
