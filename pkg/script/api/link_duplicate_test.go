package api

import (
	"math"
	"strings"
	"testing"
)

// A duplicate of a linked part has the settings of the part, stands
// where it stands moved by the offset, right after it in the list of
// groups, and is one step of undo that redo makes again.
func TestDuplicateLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plate := savePlate(t, dir)
	d := New()
	a, err := d.Assembly.Link(plate, "a")
	if err != nil {
		t.Fatal(err)
	}
	la := a.AsLink()
	la.SetConfiguration("long")
	la.SetParam("L", "60")
	la.SetMoves(true)
	la.Rotate(V(0, 0, 1), 90)
	la.Move(V(5, 6, 7))
	// A group after the part, which the copy goes before.
	d.Features.Sketch3D("after")

	width := la.Extent(V(1, 0, 0))
	if math.Abs(width-30) > 1e-6 {
		t.Fatalf("the plate, 60 long and turned a quarter, is %g wide along x, want 30", width)
	}
	before, _ := d.Script()
	groups := len(d.Groups())
	d.Host().(*SketchHost).BeginEval()
	b := la.Duplicate(V(width, 0, 0))
	lb := b.AsLink()
	if got := len(d.Groups()); got != groups+1 {
		t.Fatalf("%d groups, want %d", got, groups+1)
	}
	if d.Groups()[2].H != b.H {
		t.Errorf("the copy is not right after the part: %v", d.Groups())
	}
	if lb.Configuration() != "long" || lb.Param("L") != "60" || !lb.Moves() || lb.File() != la.File() {
		t.Errorf("the copy's settings differ: %q %q %v %q", lb.Configuration(), lb.Param("L"), lb.Moves(), lb.File())
	}
	oa, ob := la.Offset(), lb.Offset()
	if ob.Minus(oa).Minus(V(width, 0, 0)).Magnitude() > 1e-9 {
		t.Errorf("the copy is at %v, the part at %v", ob, oa)
	}
	ua, wa := la.Orientation()
	ub, wb := lb.Orientation()
	if ua.Minus(ub).Magnitude() > 1e-9 || wa.Minus(wb).Magnitude() > 1e-9 {
		t.Errorf("the copy is turned another way: %v %v and %v %v", ua, wa, ub, wb)
	}
	if got := len(la.Mechanism()); got != 2 {
		t.Errorf("the mechanism has %d parts, want the part and its copy", got)
	}
	if got := d.Assembly.BillOfMaterials(); len(got) != 1 || got[0].Count != 2 {
		t.Errorf("the bill of materials is %+v, want one part twice", got)
	}
	after, _ := d.Script()

	if !d.Edit.Undo() {
		t.Fatal("no step of undo")
	}
	if got := len(d.Groups()); got != groups {
		t.Fatalf("undo left %d groups, want %d", got, groups)
	}
	if got, _ := d.Script(); got != before {
		t.Error("undo does not bring the model back")
	}
	if !d.Edit.Redo() {
		t.Fatal("no step of redo")
	}
	if got, _ := d.Script(); got != after {
		t.Error("redo does not make the same model")
	}
}

// A duplicate that can't be made says so.
func TestDuplicateLinkMisuse(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.Sketch3D("after")
	g := d.Groups()[len(d.Groups())-1]
	mustFail(t, "a sketch", "linked part", func() { g.AsLink().Duplicate(V(1, 0, 0)) })
	a, err := d.Assembly.Link(savePlate(t, t.TempDir()), "a")
	if err != nil {
		t.Fatal(err)
	}
	mustFail(t, "NaN", "offset", func() { a.AsLink().Duplicate(V(math.NaN(), 0, 0)) })
	mustFail(t, "no direction", "direction", func() { a.AsLink().Extent(V(0, 0, 0)) })
	if src, _ := d.Script(); strings.Count(src, "Assembly.Link") != 1 {
		t.Errorf("a refused duplicate left more than one link:\n%s", src)
	}
}
