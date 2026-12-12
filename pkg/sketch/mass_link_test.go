package sketch_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// savePartFile saves the model d as name.tlspr in dir.
func savePartFile(t *testing.T, d *api.Doc, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name+".tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// openFile opens a model in a document of its own.
func openFile(t *testing.T, path string) *api.Doc {
	t.Helper()
	d := api.New()
	if err := d.File.Load(path); err != nil {
		t.Fatal(err)
	}
	return d
}

// linkAt links path where its file drew it.
func linkAt(t *testing.T, d *api.Doc, path string) api.Group {
	t.Helper()
	g, err := d.Assembly.LinkAt(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// lastMass is the mass properties of the whole model.
func lastMass(d *api.Doc) sketch.MassReport {
	gs := d.Groups()
	return gs[len(gs)-1].Analyze().MassProperties()
}

// sameMass checks that two models weigh the same, about the same centre
// and axes.
func sameMass(t *testing.T, what string, got, want sketch.MassReport, rel float64) {
	t.Helper()
	if !nearRel(got.Volume, want.Volume, rel) || !nearRel(got.Mass, want.Mass, rel) {
		t.Errorf("%s: %g mm³ and %g g, want %g and %g", what, got.Volume, got.Mass, want.Volume, want.Mass)
	}
	if d := got.CenterOfMass.Minus(want.CenterOfMass).Magnitude(); d > 1e-6 {
		t.Errorf("%s: centre %v, want %v", what, got.CenterOfMass, want.CenterOfMass)
	}
	for a := range 3 {
		for b := range 3 {
			if math.Abs(got.Inertia[a][b]-want.Inertia[a][b]) > rel*want.Inertia[0][0]+1e-9 {
				t.Errorf("%s: inertia %v, want %v", what, got.Inertia, want.Inertia)
				return
			}
		}
	}
}

// brassAndResin is a pen of two linked parts in dir, a brass tip of 1 cm³
// over a resin barrel of 2 cm³, saved as pen.tlspr.
func brassAndResin(t *testing.T, dir string) string {
	t.Helper()
	p := api.New()
	massBlock(p, 0, 0, 10, 10, 0, 10, 8.5, api.Union)
	tip := savePartFile(t, p, dir, "tip")
	p = api.New()
	massBlock(p, 0, 0, 10, 10, 10, 20, 1.2, api.Union)
	barrel := savePartFile(t, p, dir, "barrel")
	pen := api.New()
	linkAt(t, pen, tip)
	linkAt(t, pen, barrel)
	return savePartFile(t, pen, dir, "pen")
}

// A linked part weighs what its file says, unless the link has a density
// of its own, which one step of undo gives and takes; the bill of
// materials says the same.
func TestMassLinkTakesFileDensity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := api.New()
	massBlock(p, 0, 0, 10, 10, 0, 10, 7.85, api.Union)
	steel := savePartFile(t, p, dir, "steel")
	saveBox(t, filepath.Join(dir, "plain.tlspr"), 10, 10)

	d := api.New()
	g := linkAt(t, d, steel)
	plain := linkAt(t, d, filepath.Join(dir, "plain.tlspr"))
	weighs := func(when string, want float64) {
		t.Helper()
		r := lastMass(d)
		if len(r.Parts) != 2 || !nearRel(r.Parts[0].Mass, want, 1e-9) || !r.Parts[0].DensitySet || r.Parts[1].DensitySet {
			t.Errorf("%s: %+v, want %g g", when, r.Parts, want)
		}
		if items := d.Assembly.BillOfMaterials(); len(items) != 2 || !nearRel(items[0].Mass, want, 1e-9) || items[1].Mass != 0 {
			t.Errorf("%s: the bill %+v, want %g g", when, items, want)
		}
	}
	weighs("as its file", 7.85)
	if v, several := g.AsLink().FileDensity(); v != 7.85 || several || g.Density() != 0 {
		t.Errorf("file density %g (%v), own %g", v, several, g.Density())
	}
	if v, _ := plain.AsLink().FileDensity(); v != 0 {
		t.Errorf("a file with none gives %g", v)
	}
	step(d)
	g.SetDensity(2.7)
	weighs("its own", 2.7)
	step(d)
	g.SetDensity(0)
	weighs("cleared", 7.85)
	d.Edit.Undo()
	weighs("undone", 2.7)
	d.Edit.Undo()
	weighs("undone twice", 7.85)
	d.Edit.Redo()
	weighs("redone", 2.7)
	path := savePartFile(t, d, dir, "asm")
	d = openFile(t, path)
	weighs("opened", 2.7)
	d.Groups()[1].SetDensity(0)
	weighs("opened and cleared", 7.85)
	if !refused(func() { d.Groups()[0].AsLink().FileDensity() }) {
		t.Error("a group that is no link has a file's density")
	}
}

// An assembly linked into an assembly weighs each of its parts at the
// density of the part's file, with its centre and inertia, wherever it
// is placed, however turned and scaled, repeated and mirrored.
func TestMassNestedAssembly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pen := brassAndResin(t, dir)
	if v, several := linkAt(t, api.New(), pen).AsLink().FileDensity(); !several || !nearRel(v, 10.9/3, 1e-9) {
		t.Errorf("the pen's file: %g (several %v), want the mean %g", v, several, 10.9/3)
	}
	// The same model with the pen's two parts linked in it, placed alike.
	place := func(change func(d *api.Doc, g api.Group)) (nested, flat sketch.MassReport) {
		t.Helper()
		d := api.New()
		change(d, linkAt(t, d, pen))
		f := api.New()
		for _, part := range []string{"tip", "barrel"} {
			change(f, linkAt(t, f, filepath.Join(dir, part+".tlspr")))
		}
		return lastMass(d), lastMass(f)
	}
	for _, c := range []struct {
		name   string
		mass   float64
		change func(d *api.Doc, g api.Group)
	}{
		{"as drawn", 10.9, func(*api.Doc, api.Group) {}},
		{"turned and moved", 10.9, func(_ *api.Doc, g api.Group) {
			g.AsLink().SetOffset(api.V(30, -20, 7))
			g.AsLink().Rotate(api.V(1, 2, 0), 35)
		}},
		{"twice as large", 87.2, func(_ *api.Doc, g api.Group) {
			if err := g.SetExpr(sketch.GroupScale, "2"); err != nil {
				t.Fatal(err)
			}
		}},
		{"three of them", 32.7, func(d *api.Doc, g api.Group) {
			d.Activate(g)
			d.Features.Translate(3, api.V(25, 0, 0), "")
		}},
		{"mirrored", 21.8, func(d *api.Doc, g api.Group) {
			g.AsLink().SetOffset(api.V(15, 0, 0))
			d.Activate(g)
			d.Features.Mirror(d.Workplane("YZ"), "")
		}},
	} {
		nested, flat := place(c.change)
		if nested.Approximate() || nested.DensityUnset() {
			t.Errorf("%s: approximate %v, unset %v: %+v", c.name, nested.Approximate(), nested.DensityUnset(), nested.Parts)
		}
		if !nearRel(nested.Mass, c.mass, 1e-9) {
			t.Errorf("%s: %g g, want %g", c.name, nested.Mass, c.mass)
		}
		sameMass(t, c.name, nested, flat, 1e-9)
	}

	// A level up again, and the link's own density before all of it.
	mid := api.New()
	linkAt(t, mid, pen).AsLink().SetOffset(api.V(50, 0, 0))
	kit := savePartFile(t, mid, dir, "kit")
	d := api.New()
	g := linkAt(t, d, kit)
	r := lastMass(d)
	if !nearRel(r.Mass, 10.9, 1e-9) || !nearRel(r.CenterOfMass.X, 55, 1e-9) || !nearRel(r.CenterOfMass.Z, (8.5*5+2.4*20)/10.9, 1e-9) {
		t.Errorf("two levels down: %g g at %v", r.Mass, r.CenterOfMass)
	}
	for _, it := range d.Assembly.BillOfMaterials() {
		if want := map[string]float64{"kit": 10.9, "pen": 10.9, "tip": 8.5, "barrel": 2.4}[it.Part]; !nearRel(it.Mass, want, 1e-9) {
			t.Errorf("the bill: %s %g g, want %g", it.Part, it.Mass, want)
		}
	}
	g.SetDensity(1)
	if r := lastMass(d); !nearRel(r.Mass, 3, 1e-9) || len(r.Parts[0].Materials) != 0 {
		t.Errorf("at the link's own density: %+v", r)
	}
}

// What cuts a linked model of several densities takes it at their mean,
// and says so; one of a single density is cut exactly.
func TestMassLinkCut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pen := brassAndResin(t, dir)
	d := api.New()
	linkAt(t, d, pen)
	massBlock(d, 0, 0, 5, 10, 0, 10, 0, api.Difference) // half of the brass
	r := lastMass(d)
	p := r.Parts[0]
	mean := 10.9 / 3
	if !r.Approximate() || !nearRel(p.Uncertain, 500, 1e-9) || !nearRel(p.Mass, 10.9-mean/2, 1e-9) || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "500 mm³") {
		t.Errorf("%+v", p)
	}
	d = api.New()
	linkAt(t, d, filepath.Join(dir, "tip.tlspr"))
	massBlock(d, 0, 0, 5, 10, 0, 10, 0, api.Difference)
	if r := lastMass(d); r.Approximate() || !nearRel(r.Mass, 4.25, 1e-9) {
		t.Errorf("one density: %+v", r)
	}
}

// A link that regenerates its model with values, one pointed at another
// file and one whose file was saved again all weigh what the model then
// is.
func TestMassLinkFollowsFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := api.New()
	if err := p.Params.Set("L", "10"); err != nil {
		t.Fatal(err)
	}
	sides := p.Sketch.Rect(api.V(0, 0, 0), api.V(10, 10, 0))
	if err := p.Constrain.Length(sides[0], 10).SetExpr("L"); err != nil {
		t.Fatal(err)
	}
	p.Features.Extrude(10, "").SetDensity(2)
	massBlock(p, 0, 0, 10, 10, 10, 10, 5, api.Union)
	part := savePartFile(t, p, dir, "part")
	p = api.New()
	massBlock(p, 0, 0, 10, 10, 0, 10, 3, api.Union)
	other := savePartFile(t, p, dir, "other")

	d := api.New()
	g := linkAt(t, d, part)
	want := func(when string, mass float64) {
		t.Helper()
		if r := lastMass(d); !nearRel(r.Mass, mass, 1e-9) || r.Approximate() {
			t.Errorf("%s: %g g, want %g: %+v", when, r.Mass, mass, r.Parts)
		}
		if items := d.Assembly.BillOfMaterials(); !nearRel(items[0].Mass, mass, 1e-9) {
			t.Errorf("%s: the bill has %g g, want %g", when, items[0].Mass, mass)
		}
	}
	want("as saved", 7)
	g.AsLink().SetParam("L", "30")
	want("30 long", 11)
	g.AsLink().SetParam("L", "")
	g.AsLink().SetRegenerate(true)
	want("regenerated", 7)
	g.AsLink().SetRegenerate(false)
	g.AsLink().SetFile(other)
	want("another file", 3)
	p.Groups()[len(p.Groups())-1].SetDensity(8)
	if err := p.File.Save(other); err != nil {
		t.Fatal(err)
	}
	// A file saved within the clock's tick of the last is told by its
	// size or time alone.
	g.AsLink().Reload()
	want("saved again", 8)
}

// The mass a file of several densities holds is read and written back
// the same; without it, as a file saved before files held it, the link
// says why it has none, and a model of one density needs none.
func TestMassInFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pen := brassAndResin(t, dir)
	before, err := os.ReadFile(pen)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(before, []byte("\nmass {\n")) {
		t.Fatal("the pen's file holds no mass")
	}
	again := savePartFile(t, openFile(t, pen), dir, "again")
	if after, _ := os.ReadFile(again); !bytes.Equal(before, after) {
		t.Error("opened and saved, the pen's file differs")
	}
	if tip, _ := os.ReadFile(filepath.Join(dir, "tip.tlspr")); bytes.Contains(tip, []byte("\nmass {")) {
		t.Error("a part of one density holds its mass")
	}

	p := api.New()
	massBlock(p, 0, 0, 10, 10, 0, 10, 2, api.Union)
	massBlock(p, 0, 0, 10, 10, 10, 10, 4, api.Union)
	two := savePartFile(t, p, dir, "two")
	data, _ := os.ReadFile(two)
	old := regexp.MustCompile(`(?m)^mass \{\n(  .*\n)*\}\n`).ReplaceAll(data, nil)
	if len(old) == len(data) {
		t.Fatal("no mass to take out")
	}
	oldPath := filepath.Join(dir, "old.tlspr")
	if err := os.WriteFile(oldPath, old, 0o600); err != nil {
		t.Fatal(err)
	}
	d := api.New()
	g := linkAt(t, d, oldPath)
	if r := lastMass(d); !r.DensityUnset() || !nearRel(r.Mass, 2, 1e-9) {
		t.Errorf("an old file of two densities: %+v", r)
	}
	if info := strings.Join(g.AsLink().Info(), "; "); !strings.Contains(info, "open and save it") {
		t.Errorf("its link says %q", info)
	}
	savePartFile(t, openFile(t, oldPath), dir, "old")
	g.AsLink().Reload()
	if r := lastMass(d); r.DensityUnset() || !nearRel(r.Mass, 6, 1e-9) {
		t.Errorf("saved again: %+v", r)
	}
}
