package api

import (
	"path/filepath"
	"testing"
)

// Parts lists each link group with how it is held, its file named
// relative to the model's. Isolate hides every other part from the
// view, changing nothing of the model, the groups' Visible neither;
// ShowAllParts and SetShown show them again. Isolating a part of a
// model with no other, or a group that is no link, fails.
func TestAssemblyParts(t *testing.T) {
	t.Parallel()
	part := fixPart(t)
	d := New()
	if got := d.Assembly.Parts(); len(got) != 0 {
		t.Fatalf("an empty model has parts: %+v", got)
	}
	a, err := d.Assembly.LinkAt(part, "a")
	if err != nil {
		t.Fatal(err)
	}
	mustFail(t, "isolating the one part", "links no other part", func() { a.AsLink().Isolate() })
	b, err := d.Assembly.Link(part, "b")
	if err != nil {
		t.Fatal(err)
	}
	a.AsLink().Fix()
	if err := d.File.Save(filepath.Join(filepath.Dir(part), "model.tlspr")); err != nil {
		t.Fatal(err)
	}
	parts := d.Assembly.Parts()
	if len(parts) != 2 || parts[0].Group.H != a.H || parts[1].Group.H != b.H {
		t.Fatalf("parts %+v, want a and b", parts)
	}
	if parts[0].State != "fixed" || parts[1].State != "free" || parts[0].File != "plate.tlspr" || parts[1].DOF != 6 {
		t.Errorf("parts %+v, want a fixed, b free with 6 DOF, each of plate.tlspr", parts)
	}
	before, _ := d.Script()
	b.AsLink().Isolate()
	if a.AsLink().Shown() || !b.AsLink().Shown() {
		t.Errorf("isolated b: a shown %v, b shown %v", a.AsLink().Shown(), b.AsLink().Shown())
	}
	if p := d.Assembly.Parts(); p[0].Shown || !p[1].Shown {
		t.Errorf("Parts says a shown %v, b shown %v", p[0].Shown, p[1].Shown)
	}
	if !a.Visible() {
		t.Error("isolating b cleared a's Visible")
	}
	if after, _ := d.Script(); after != before {
		t.Error("isolating a part changed the model")
	}
	d.Assembly.ShowAllParts()
	if !a.AsLink().Shown() || !b.AsLink().Shown() {
		t.Error("ShowAllParts leaves a part hidden")
	}
	b.AsLink().SetShown(false)
	if b.AsLink().Shown() || !a.AsLink().Shown() {
		t.Error("SetShown(false) hides not b alone")
	}
	b.AsLink().SetShown(true)
	if !b.AsLink().Shown() {
		t.Error("SetShown(true) leaves b hidden")
	}
	mustFail(t, "isolating a sketch", "AsLink is for a linked part", func() { d.Groups()[0].AsLink().Isolate() })
}
