package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// fixPart saves a 20 x 10 x 4 plate drawn at the origin to a folder of
// its own and returns its path.
func fixPart(t *testing.T) string {
	t.Helper()
	p := New()
	p.Sketch.Rect(V(0, 0, 0), V(20, 10, 0))
	p.Features.Extrude(4, "")
	path := filepath.Join(t.TempDir(), "plate.tlspr")
	if err := p.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// placement is the part's offset and its x and y directions.
func placement(g Group) (offset, u, w Vec) {
	u, w = g.AsLink().Orientation()
	return g.AsLink().Offset(), u, w
}

// A part linked at the origin comes in with no move and no turn, and
// stays so through a save and an open; Link's lands off the view's
// middle.
func TestLinkAtOrigin(t *testing.T) {
	t.Parallel()
	part := fixPart(t)
	d := New()
	g, err := d.Assembly.LinkAt(part, "")
	if err != nil {
		t.Fatal(err)
	}
	off, u, w := placement(g)
	if off.Magnitude() > 1e-12 || u.Minus(V(1, 0, 0)).Magnitude() > 1e-12 || w.Minus(V(0, 1, 0)).Magnitude() > 1e-12 {
		t.Errorf("at origin: offset %v, u %v, w %v", off, u, w)
	}
	other, err := d.Assembly.Link(part, "other")
	if err != nil {
		t.Fatal(err)
	}
	if other.AsLink().Offset().Magnitude() < 1 {
		t.Errorf("Link landed at %v, not off the view's middle", other.AsLink().Offset())
	}

	path := filepath.Join(filepath.Dir(part), "asm.tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	o, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if off := o.Group("plate").AsLink().Offset(); off.Magnitude() > 1e-12 {
		t.Errorf("after opening: offset %v", off)
	}

	// SetOffset places, Move moves; PlaceAtOrigin puts it back.
	l := g.AsLink()
	l.SetOffset(V(5, 6, 7))
	l.Move(V(1, 0, 0))
	l.Rotate(V(0, 0, 1), 90)
	if off := l.Offset(); off.Minus(V(6, 6, 7)).Magnitude() > 1e-9 {
		t.Errorf("offset %v, want (6, 6, 7)", off)
	}
	l.PlaceAtOrigin()
	if off, u, _ := placement(g); off.Magnitude() > 1e-12 || u.Minus(V(1, 0, 0)).Magnitude() > 1e-12 {
		t.Errorf("placed at origin: offset %v, u %v", off, u)
	}
}

// Link names the file relative to the drawing's once it has one.
func TestLinkRelative(t *testing.T) {
	t.Parallel()
	part := fixPart(t)
	d := New()
	g, err := d.Assembly.Link(part, "")
	if err != nil {
		t.Fatal(err)
	}
	if f := g.AsLink().File(); !filepath.IsAbs(f) {
		t.Errorf("unsaved drawing: link %q, want absolute", f)
	}
	path := filepath.Join(filepath.Dir(part), "sub", "asm.tlspr")
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	g2, err := d.Assembly.LinkAt(part, "again")
	if err != nil {
		t.Fatal(err)
	}
	if f := g2.AsLink().File(); f != "../plate.tlspr" {
		t.Errorf("saved drawing: link %q, want ../plate.tlspr", f)
	}
	if g2.AsLink().Problem() != "" || g2.Analyze().Check().Volume < 799 {
		t.Errorf("relative link not read: %q", g2.AsLink().Problem())
	}
}

// Fix holds a part where it is through a change of the solve, Free lets
// it go; a part turned at an angle is refused.
func TestLinkFix(t *testing.T) {
	t.Parallel()
	part := fixPart(t)
	d := New()
	g, err := d.Assembly.Link(part, "")
	if err != nil {
		t.Fatal(err)
	}
	l := g.AsLink()
	l.SetOffset(V(10, 20, 30))
	l.Rotate(V(0, 0, 1), 90)
	step := d.Host().(*SketchHost).BeginEval
	step()
	cs := l.Fix()
	step()
	if len(cs) != 2 || !l.Fixed() || !g.Solved() {
		t.Fatalf("fix: %d constraints, fixed %v, solved %v", len(cs), l.Fixed(), g.Solved())
	}
	off, u, _ := placement(g)
	if off.Minus(V(10, 20, 30)).Magnitude() > 1e-9 || u.Minus(V(0, 1, 0)).Magnitude() > 1e-9 {
		t.Errorf("fixed at offset %v, u %v", off, u)
	}
	if g.Dof() != 0 {
		t.Errorf("fixed part has %d degrees of freedom", g.Dof())
	}
	d.Edit.Undo()
	if l.Fixed() || len(g.Constraints()) != 0 {
		t.Errorf("after undo: fixed %v, %d constraints", l.Fixed(), len(g.Constraints()))
	}
	d.Edit.Redo()
	if !l.Fixed() {
		t.Error("after redo: not fixed")
	}
	failsWith(t, "already held", func() { l.Fix() })
	l.SetOffset(V(1, 2, 3))
	if off := l.Offset(); off.Minus(V(1, 2, 3)).Magnitude() > 1e-9 || !g.Solved() {
		t.Errorf("a held part placed at (1, 2, 3) is at %v, solved %v", off, g.Solved())
	}

	l.Free()
	if l.Fixed() || len(g.Constraints()) != 0 {
		t.Errorf("after free: fixed %v, %d constraints", l.Fixed(), len(g.Constraints()))
	}
	failsWith(t, "not held", func() { l.Free() })

	l.Rotate(V(0, 0, 1), 30)
	failsWith(t, "quarter turns", func() { l.Fix() })

	// By hand, as an assembly pinned its parts before Fix: Free takes
	// those away too.
	l.SetOrientation(V(1, 0, 0), V(0, 1, 0))
	var origin, normal Entity
	d.With(func(sk *sketch.Sketch) {
		o, n, err := sk.LinkOrigin(g.H)
		if err != nil {
			t.Fatal(err)
		}
		origin, normal = Entity{d, o}, Entity{d, n}
	})
	d.Activate(g)
	d.Constrain.Lock(origin)
	d.Constrain.SameOrientation(normal, d.Workplane("XY").Normal())
	if !l.Fixed() {
		t.Error("pinned by hand: not fixed")
	}
	l.Free()
	if len(g.Constraints()) != 0 {
		t.Errorf("free left %d constraints", len(g.Constraints()))
	}

	// A STEP file comes in with the origin of the file's coordinates.
	st, err := d.Assembly.Link(filepath.Join("..", "..", "..", "testdata", "step", "shapes", "cylinder.step"), "")
	if err != nil {
		t.Fatal(err)
	}
	if cs := st.AsLink().Fix(); len(cs) != 2 || !st.Solved() {
		t.Errorf("STEP part: %d constraints, solved %v", len(cs), st.Solved())
	}

	sk := d.Features.Sketch3D("")
	failsWith(t, "linked part", func() { sk.AsLink().Fix() })
}
