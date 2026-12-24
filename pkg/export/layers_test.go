package export

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestSVGLayers writes lines of two styles by turns. Each style is one
// layer, named for it; with a style that fills, the paths stay in their
// order, and a style that comes again has a layer more, with an id of its
// own. A name with a quote and an ampersand reads back as it is.
func TestSVGLayers(t *testing.T) {
	t.Parallel()
	const cut, fold = core.StyleFirstCustom, core.StyleFirstCustom + 1
	type layer struct {
		ID    string     `xml:"id,attr"`
		Label string     `xml:"http://www.inkscape.org/namespaces/inkscape label,attr"`
		Mode  string     `xml:"http://www.inkscape.org/namespaces/inkscape groupmode,attr"`
		Paths []struct{} `xml:"path"`
	}
	for _, fills := range []bool{false, true} {
		sk := sketch.NewSketch()
		sk.StyleGet(core.HStyle{V: cut}).Name = `cut "A" & B`
		sk.StyleGet(core.HStyle{V: fold}).Name = "fold"
		sk.StyleGet(core.HStyle{V: fold}).Filled = fills
		var warnings []string
		path := filepath.Join(t.TempDir(), "x.svg")
		out, err := NewWriter(path, sk, options(&warnings))
		if err != nil {
			t.Fatal(err)
		}
		// Closed squares apart, so that each is a path in the order found.
		var edges srf.SEdgeList
		for k := range 4 {
			x := float64(20 * k)
			p := []geom.Vector{{X: x}, {X: x + 10}, {X: x + 10, Y: 10}, {X: x, Y: 10}}
			for i := range p {
				edges.AddEdge(p[i], p[(i+1)%4], cut+k%2, 0, 0)
			}
		}
		u, v := geom.Vector{X: 1}, geom.Vector{Y: 1}
		out.SetModelviewProjection(u, v, u.Cross(v), geom.Vector{}, 0, 1)
		if err := WriteCurves(&edges, &srf.SBezierList{}, &srf.SMesh{}, srf.Tol(0.1, 64), out); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Loose  []struct{} `xml:"path"`
			Layers []layer    `xml:"g"`
		}
		if err := xml.Unmarshal(data, &file); err != nil {
			t.Fatalf("not XML: %v\n%s", err, data)
		}
		want := 2
		if fills {
			want = 4
		}
		if len(file.Layers) != want || len(file.Loose) != 0 {
			t.Fatalf("fills %v: %d layers, %d paths outside them, want %d and 0\n%s", fills, len(file.Layers), len(file.Loose), want, data)
		}
		var ids []string
		for _, l := range file.Layers {
			if l.Mode != "layer" || len(l.Paths) != 4/want {
				t.Errorf("fills %v: layer %+v, want %d paths", fills, l, 4/want)
			}
			if l.Label != `s100-cut "A" & B` && l.Label != "s101-fold" {
				t.Errorf("a layer named %q", l.Label)
			}
			if slices.Contains(ids, l.ID) {
				t.Errorf("the id %q twice", l.ID)
			}
			ids = append(ids, l.ID)
		}
	}
}
