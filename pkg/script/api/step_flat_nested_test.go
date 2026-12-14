package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A drawing links a model that links a model that links a STEP file one
// of whose parts is made of flat triangles: the count of them comes
// through both models, read as saved or regenerated, so a cut in the
// outer drawing is looked at. With a triangle missing from the solid the
// innermost model saved, as a Boolean through triangles can lose one,
// the kernel finds nothing wrong with a cut elsewhere, whose solid is
// open; the group says it failed.
func TestFlatPartThroughNestedLinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	box, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "step", "shapes", "box.step"))
	if err != nil {
		t.Fatal(err)
	}
	end := strings.LastIndex(string(box), "ENDSEC;")
	step := filepath.Join(dir, "two.step")
	if err := os.WriteFile(step, []byte(string(box[:end])+`#90001=COORDINATES_LIST('',4,((100.,0.,0.),(106.,0.,0.),(100.,6.,0.),(100.,0.,6.)));
#90002=TRIANGULATED_FACE('',#90001,0,(),$,(),((1,3,2),(1,2,4),(1,4,3),(2,3,4)));
#90003=TESSELLATED_SOLID('',(#90002),$);
`+string(box[end:])), 0o644); err != nil {
		t.Fatal(err)
	}
	// save is a model that links file, saved under name.
	save := func(name, file string, asSolid bool) string {
		t.Helper()
		d := New()
		g, err := d.Assembly.LinkStep(file, "part", asSolid)
		if err != nil {
			t.Fatal(err)
		}
		g.AsLink().PlaceAtOrigin()
		path := filepath.Join(dir, name+".tlspr")
		if err := d.File.Save(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	inner := save("inner", step, true)
	data, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tlspr.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if doc.FlatTriangles != 4 {
		t.Fatalf("the inner model's file counts %d flat triangles, want 4", doc.FlatTriangles)
	}
	before := len(doc.Shell.Surface)
	doc.Shell.Surface = deleteTriangle(doc.Shell.Surface)
	if len(doc.Shell.Surface) != before-1 {
		t.Fatal("no triangle in the saved shell")
	}
	damaged := filepath.Join(dir, "damaged.tlspr")
	if err := os.WriteFile(damaged, doc.Encode(), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, inner string
		open        bool
	}{{"whole", inner, false}, {"open", damaged, true}} {
		middle := save("middle-"+c.name, c.inner, false)
		for _, regenerate := range []bool{false, true} {
			d := New()
			l, err := d.Assembly.Link(middle, "outer")
			if err != nil {
				t.Fatal(err)
			}
			l.AsLink().PlaceAtOrigin()
			l.AsLink().SetRegenerate(regenerate)
			d.read(func(sk *sketch.Sketch) {
				if n := l.get(sk).LinkFlat; n != 4 {
					t.Errorf("%s, regenerate %v: %d flat triangles, want 4", c.name, regenerate, n)
				}
			})
			if info := strings.Join(l.AsLink().Info(), "; "); !strings.Contains(info, "4 flat triangles") {
				t.Errorf("%s, regenerate %v: info %q", c.name, regenerate, info)
			}
			// Through the box's corner, far from the triangles.
			cut := boxCut(d, -5, -5, 3, 4, "cut", Difference)
			r := cut.Analyze().Check()
			if open := r.NakedEdges > 0; open != c.open || r.BooleanFailed != c.open {
				t.Errorf("%s, regenerate %v: %s, want open and failed %v", c.name, regenerate, r.String(), c.open)
			}
		}
	}
}

// deleteTriangle is surfaces without the first that has three trims.
func deleteTriangle(surfaces []srf.SSurface) []srf.SSurface {
	for i := range surfaces {
		if len(surfaces[i].Trim) == 3 {
			return append(surfaces[:i:i], surfaces[i+1:]...)
		}
	}
	return surfaces
}
