package sketch_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// gltfMaterials are the base colours of a .glb's materials and, for
// each of its meshes, the materials of its primitives.
func gltfMaterials(t *testing.T, path string) (colors [][4]float64, meshMaterials [][]int) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jl := int(binary.LittleEndian.Uint32(b[12:]))
	var doc struct {
		Materials []struct {
			PBR struct {
				Base [4]float64 `json:"baseColorFactor"`
			} `json:"pbrMetallicRoughness"`
		} `json:"materials"`
		Meshes []struct {
			Primitives []struct {
				Material int `json:"material"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(b[20:20+jl], &doc); err != nil {
		t.Fatal(err)
	}
	for _, m := range doc.Materials {
		colors = append(colors, m.PBR.Base)
	}
	for _, m := range doc.Meshes {
		var mats []int
		for _, p := range m.Primitives {
			mats = append(mats, p.Material)
		}
		meshMaterials = append(meshMaterials, mats)
	}
	return colors, meshMaterials
}

// nodeNames are the names of a glTF document's nodes, in order.
func nodeNames(doc gltfFile) []string {
	var names []string
	for _, n := range doc.Nodes {
		names = append(names, n.Name)
	}
	return names
}

// An assembly of linked parts exported as glTF is a node a part, named
// for its link and placed where it places the part, each with a mesh;
// a link given a colour has its node's mesh in that colour alone. The
// model's own solid before the parts is a node "model" of its own, a
// part joined to it by a union leaves one mesh, as before, and a solid
// of the model's own assembled onto it is a part, where it stands.
func TestExportGlbParts(t *testing.T) {
	t.Parallel()
	mech := filepath.Join("..", "..", "testdata", "ui", "mechanism")
	dir := t.TempDir()

	d, err := api.Open(filepath.Join(mech, "boxlid.tlspr"))
	if err != nil {
		t.Fatal(err)
	}
	gs := d.Groups()
	lid := gs[len(gs)-1]
	lid.SetColor(200, 30, 30)
	path := filepath.Join(dir, "boxlid.glb")
	if err := d.File.Export(path); err != nil {
		t.Fatal(err)
	}
	doc, _ := readGltf(t, path)
	if names := nodeNames(doc); !slices.Equal(names, []string{"box", "lid"}) || len(doc.Scenes[0].Nodes) != 2 {
		t.Fatalf("nodes %q, scene %v", names, doc.Scenes)
	}
	offset := lid.AsLink().Offset()
	for i, n := range doc.Nodes {
		if n.Mesh == nil || len(n.Translation) != 3 || len(n.Rotation) != 4 {
			t.Fatalf("node %d %+v", i, n)
		}
	}
	if at := api.V(doc.Nodes[1].Translation[0], doc.Nodes[1].Translation[1], doc.Nodes[1].Translation[2]).ScaledBy(1000); at.Minus(offset).Magnitude() > 1e-6 {
		t.Errorf("the lid's node at %v, its link at %v", at, offset)
	}
	colors, mats := gltfMaterials(t, path)
	lidMats := mats[*doc.Nodes[1].Mesh]
	if len(lidMats) != 1 {
		t.Fatalf("the lid's mesh has materials %v", lidMats)
	}
	// 200 in sRGB is 0.578 linear.
	if c := colors[lidMats[0]]; math.Abs(c[0]-0.577580) > 1e-6 || c[3] != 1 {
		t.Errorf("the lid's colour %v", c)
	}
	if slices.Contains(mats[*doc.Nodes[0].Mesh], lidMats[0]) {
		t.Errorf("the box is coloured as the lid: %v", mats)
	}

	// The model's own block, then the box assembled onto it, and then
	// joined to it.
	m := api.New()
	m.Sketch.Rect(api.V(-80, -80, -20), api.V(80, 80, -20))
	m.Features.Extrude(5, "base")
	box, err := m.Assembly.Link(filepath.Join(mech, "box.tlspr"), "")
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "based.glb")
	if err := m.File.Export(path); err != nil {
		t.Fatal(err)
	}
	if doc, _ := readGltf(t, path); !slices.Equal(nodeNames(doc), []string{"model", "box"}) || doc.Nodes[0].Mesh == nil {
		t.Errorf("assembled onto a block: nodes %q", nodeNames(doc))
	}
	box.SetCombine(api.Union)
	if err := m.File.Export(path); err != nil {
		t.Fatal(err)
	}
	if doc, _ := readGltf(t, path); len(doc.Nodes) != 1 || doc.Nodes[0].Name != "" {
		t.Errorf("joined to a block: nodes %q", nodeNames(doc))
	}

	// A solid of the model's own assembled onto the block is a part too.
	o := api.New()
	o.Sketch.Rect(api.V(-20, -20, 0), api.V(20, 20, 0))
	o.Features.Extrude(15, "block")
	o.Features.SketchIn(o.Workplane("XY"), "")
	o.Sketch.Circle(api.V(35, 0, 0), 6)
	o.Features.Extrude(40, "pin").SetCombine(api.Assemble)
	path = filepath.Join(dir, "own.glb")
	if err := o.File.Export(path); err != nil {
		t.Fatal(err)
	}
	if doc, _ := readGltf(t, path); !slices.Equal(nodeNames(doc), []string{"model", "pin"}) ||
		doc.Nodes[1].Mesh == nil || doc.Nodes[1].Translation != nil {
		t.Errorf("a pin assembled onto a block: nodes %+v", doc.Nodes)
	}
}
