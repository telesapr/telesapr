package sketch_test

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// gltfSurface is how a .glb's material takes light.
type gltfSurface struct{ rough, metal float64 }

var (
	plasticSurface = gltfSurface{0.5, 0}
	matteSurface   = gltfSurface{1, 0}
	glossySurface  = gltfSurface{0.15, 0}
	metalSurface   = gltfSurface{0.3, 1}
)

// exportedSurfaces exports d to a .glb and returns the surface of each
// primitive of each of its meshes.
func exportedSurfaces(t *testing.T, d *api.Doc) (out [][]gltfSurface) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.glb")
	if err := d.File.Export(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Materials []struct {
			PBR struct {
				Metal float64 `json:"metallicFactor"`
				Rough float64 `json:"roughnessFactor"`
			} `json:"pbrMetallicRoughness"`
		} `json:"materials"`
	}
	if err := json.Unmarshal(b[20:20+binary.LittleEndian.Uint32(b[12:])], &doc); err != nil {
		t.Fatal(err)
	}
	_, meshes := gltfMaterials(t, path)
	for _, m := range meshes {
		var of []gltfSurface
		for _, i := range m {
			of = append(of, gltfSurface{doc.Materials[i].PBR.Rough, doc.Materials[i].PBR.Metal})
		}
		out = append(out, of)
	}
	return out
}

// wantSurfaces checks the surfaces of a .glb of one mesh or more, the
// order of a mesh's primitives left out.
func wantSurfaces(t *testing.T, what string, d *api.Doc, want ...[]gltfSurface) {
	t.Helper()
	got := exportedSurfaces(t, d)
	same := slices.EqualFunc(got, want, func(a, b []gltfSurface) bool {
		return len(a) == len(b) && !slices.ContainsFunc(a, func(s gltfSurface) bool { return !slices.Contains(b, s) })
	})
	if !same {
		t.Errorf("%s: surfaces %v, want %v", what, got, want)
	}
}

// A .glb's materials take the appearances: a solid's, one face's own
// beside it as a material more of the same colour, and plastic by its
// name the default's.
func TestExportGlbAppearances(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := block(d, 0, 0, 10, 10, 10)
	wantSurfaces(t, "no appearance", d, []gltfSurface{plasticSurface})
	for name, s := range map[string]gltfSurface{"plastic": plasticSurface, "matte": matteSurface,
		"glossy": glossySurface, "metal": metalSurface} {
		b.SetAppearance(name)
		wantSurfaces(t, name, d, []gltfSurface{s})
	}
	b.SetAppearance("metal")
	d.View.SetFaceAppearance(b.Solid().FaceAt(api.V(5, 5, 10)), "matte")
	wantSurfaces(t, "metal with a matte top", d, []gltfSurface{metalSurface, matteSurface})
	d.View.SetFaceAppearance(b.Solid().FaceAt(api.V(5, 5, 0)), "plastic")
	wantSurfaces(t, "and a plastic bottom", d, []gltfSurface{metalSurface, matteSurface, plasticSurface})
}

// A linked part's materials are its own model's, down to a face's, until
// its link has an appearance, which then covers it whole, and an
// assembly's parts under a link likewise.
func TestExportGlbLinkedAppearances(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	part := api.New()
	b := block(part, 0, 0, 10, 10, 10)
	b.SetAppearance("metal")
	part.View.SetFaceAppearance(b.Solid().FaceAt(api.V(5, 5, 10)), "glossy")
	partFile := filepath.Join(dir, "part.tlspr")
	if err := part.File.Save(partFile); err != nil {
		t.Fatal(err)
	}
	sub := api.New()
	for _, name := range []string{"one", "two"} {
		l, err := sub.Assembly.Link(partFile, name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "two" {
			wantSurfaces(t, "two links", sub, []gltfSurface{metalSurface, glossySurface}, []gltfSurface{metalSurface, glossySurface})
			l.SetAppearance("matte")
		}
	}
	wantSurfaces(t, "a matte link", sub, []gltfSurface{metalSurface, glossySurface}, []gltfSurface{matteSurface})
	subFile := filepath.Join(dir, "sub.tlspr")
	if err := sub.File.Save(subFile); err != nil {
		t.Fatal(err)
	}
	top := api.New()
	l, err := top.Assembly.Link(subFile, "sub")
	if err != nil {
		t.Fatal(err)
	}
	wantSurfaces(t, "a sub-assembly", top, []gltfSurface{metalSurface, glossySurface}, []gltfSurface{matteSurface})
	l.SetAppearance("glossy")
	wantSurfaces(t, "a glossy sub-assembly", top, []gltfSurface{glossySurface}, []gltfSurface{glossySurface})
}

// A colour given to a link of an assembly covers the one a link inside
// it has, as the window draws them.
func TestExportGlbOuterColorWins(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	save := func(d *api.Doc, name string) string {
		path := filepath.Join(dir, name)
		if err := d.File.Save(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := func(d *api.Doc, path string) api.Group {
		g, err := d.Assembly.Link(path, "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	part := api.New()
	block(part, 0, 0, 10, 10, 10)
	inner := api.New()
	link(inner, save(part, "part.tlspr"))
	link(inner, filepath.Join(dir, "part.tlspr"))
	middle := api.New()
	link(middle, save(inner, "inner.tlspr")).SetColor(0, 255, 0)
	top := api.New()
	link(top, save(middle, "middle.tlspr")).SetColor(255, 0, 0)
	path := filepath.Join(dir, "top.glb")
	if err := top.File.Export(path); err != nil {
		t.Fatal(err)
	}
	if colors, _ := gltfMaterials(t, path); len(colors) != 1 || colors[0][0] != 1 || colors[0][1] != 0 {
		t.Errorf("materials %v, want the outer link's red alone", colors)
	}
}
