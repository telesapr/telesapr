package sketch_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// saveBox saves a box w x w x h at path, for a part to link.
func saveBox(t *testing.T, path string, w, h float64) {
	t.Helper()
	d := api.New()
	d.Sketch.Rect(api.V(0, 0, 0), api.V(w, w, 0))
	d.Features.Extrude(h, "")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
}

// linkPart links path into d, failing the test where it can't.
func linkPart(t *testing.T, d *api.Doc, path string) api.Group {
	t.Helper()
	g, err := d.Assembly.Link(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// One file reached by three paths, through a symbolic link to its
// folder and through a folder and back, is one part of three, named by
// the first link's path.
func TestBillOfMaterialsOneFileByTwoPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	parts := filepath.Join(dir, "parts")
	for _, p := range []string{parts, filepath.Join(dir, "sub")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bolt := filepath.Join(parts, "bolt.tlspr")
	saveBox(t, bolt, 2, 2)
	paths := []string{bolt, filepath.Join(dir, "sub") + string(filepath.Separator) + ".." + string(filepath.Separator) + filepath.Join("parts", "bolt.tlspr")}
	if err := os.Symlink(parts, filepath.Join(dir, "alias")); err == nil {
		paths = append(paths, filepath.Join(dir, "alias", "bolt.tlspr"))
	} else {
		t.Logf("no symbolic link: %v", err)
	}
	d := api.New()
	for _, p := range paths {
		linkPart(t, d, p)
	}
	items := d.Assembly.BillOfMaterials()
	if len(items) != 1 || items[0].Count != len(paths) || items[0].File != bolt {
		t.Errorf("one file by %d paths: %+v", len(paths), items)
	}
}

// One file linked as saved, at another scale, in another configuration
// and with a value passed is a line for each, each saying what sets it
// apart and weighing what it is; two links as saved are one line.
func TestBillOfMaterialsVariants(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := api.New()
	if err := p.Params.Set("L", "40"); err != nil {
		t.Fatal(err)
	}
	sides := p.Sketch.Rect(api.V(0, 0, 0), api.V(40, 10, 0))
	if err := p.Constrain.Length(sides[0], 40).SetExpr("L"); err != nil {
		t.Fatal(err)
	}
	p.Constrain.Length(sides[1], 10)
	p.Features.Extrude(10, "plate")
	for _, c := range []string{"short", "long"} {
		if err := p.Params.AddConfiguration(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Params.Set("L", "80"); err != nil {
		t.Fatal(err)
	}
	if err := p.Params.ActivateConfiguration("short"); err != nil {
		t.Fatal(err)
	}
	plate := filepath.Join(dir, "plate.tlspr")
	if err := p.File.Save(plate); err != nil {
		t.Fatal(err)
	}

	d := api.New()
	link := func() api.Group {
		g := linkPart(t, d, plate)
		g.SetDensity(1)
		return g
	}
	link()
	link()
	if err := link().SetExpr(sketch.GroupScale, "2"); err != nil {
		t.Fatal(err)
	}
	link().AsLink().SetConfiguration("long")
	link().AsLink().SetParam("L", "60")

	want := []struct {
		variant string
		count   int
		mass    float64
	}{{"", 2, 4}, {"scale 2", 1, 32}, {"configuration long", 1, 8}, {"L = 60", 1, 6}}
	items := d.Assembly.BillOfMaterials()
	if len(items) != len(want) {
		t.Fatalf("%d lines, want %d: %+v", len(items), len(want), items)
	}
	for i, w := range want {
		it := items[i]
		if it.Variant() != w.variant || it.Count != w.count || math.Abs(it.Mass-w.mass) > 1e-6 {
			t.Errorf("line %d: %q x%d %g g, want %q x%d %g g", i, it.Variant(), it.Count, it.Mass, w.variant, w.count, w.mass)
		}
	}
}

// A part placed only inside a linked model weighs what the density set
// on its link there makes it, and the model what its parts do; a model
// linked at twice the size
// places its parts at twice the size, a line of their own, eight times
// as heavy.
func TestBillOfMaterialsNestedMass(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bolt := filepath.Join(dir, "bolt.tlspr")
	saveBox(t, bolt, 10, 10)
	bracket := api.New()
	linkPart(t, bracket, bolt).SetDensity(7.85)
	brk := filepath.Join(dir, "bracket.tlspr")
	if err := bracket.File.Save(brk); err != nil {
		t.Fatal(err)
	}

	top := api.New()
	linkPart(t, top, brk)
	if err := linkPart(t, top, brk).SetExpr(sketch.GroupScale, "2"); err != nil {
		t.Fatal(err)
	}
	mass := map[string]float64{}
	for _, it := range top.Assembly.BillOfMaterials() {
		mass[it.Part+" "+it.Variant()] = it.Mass
	}
	want := map[string]float64{"bracket ": 7.85, "bracket scale 2": 62.8, "bolt ": 7.85, "bolt scale 2": 62.8}
	if len(mass) != len(want) {
		t.Errorf("lines %v, want %v", mass, want)
	}
	for k, m := range want {
		if got, ok := mass[k]; !ok || math.Abs(got-m) > 1e-6 {
			t.Errorf("%s: %g g, want %g (all %v)", k, got, m, mass)
		}
	}
}

// A step and repeat of a group that is not a link copies that group's
// own solid, which holds no part: the part linked before it stays one.
func TestBillOfMaterialsRepeatOfNoLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plate := filepath.Join(dir, "plate.tlspr")
	saveBox(t, plate, 10, 2)
	d := api.New()
	linkPart(t, d, plate)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(20, 0, 0), api.V(25, 5, 0))
	d.Features.Extrude(5, "")
	d.Features.Translate(3, api.V(10, 0, 0), "")
	if items := d.Assembly.BillOfMaterials(); len(items) != 1 || items[0].Count != 1 {
		t.Errorf("a repeat of an extrusion: %+v", items)
	}
}
