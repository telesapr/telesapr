package sketch_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// copyFiles copies the named files of directory from into directory to.
func copyFiles(t *testing.T, from, to string, names ...string) {
	t.Helper()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(from, n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(to, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// childNames are the names of node i's children.
func childNames(doc gltfFile, i int) []string {
	var names []string
	for _, c := range doc.Nodes[i].Children {
		names = append(names, doc.Nodes[c].Name)
	}
	return names
}

// gltfWorldBounds is the box, in mm, around every vertex of the scene's
// meshes placed by their nodes and the nodes above them; meshes are the
// meshes of the nodes reached, in the order they are reached.
func gltfWorldBounds(doc gltfFile, bin []byte) (lo, hi api.Vec, meshes []int) {
	lo = api.V(math.Inf(1), math.Inf(1), math.Inf(1))
	hi = lo.ScaledBy(-1)
	var walk func(i int, place func(api.Vec) api.Vec)
	walk = func(i int, place func(api.Vec) api.Vec) {
		n := doc.Nodes[i]
		here := func(v api.Vec) api.Vec {
			if len(n.Scale) == 3 {
				v = api.V(v.X*n.Scale[0], v.Y*n.Scale[1], v.Z*n.Scale[2])
			}
			if len(n.Rotation) == 4 {
				v = rotateXYZW(n.Rotation, v)
			}
			if len(n.Translation) == 3 {
				v = v.Plus(api.V(n.Translation[0], n.Translation[1], n.Translation[2]))
			}
			return place(v)
		}
		if n.Mesh != nil {
			meshes = append(meshes, *n.Mesh)
			for _, pr := range doc.Meshes[*n.Mesh].Primitives {
				f := floatsOf(doc, bin, pr.Attributes["POSITION"])
				for k := 0; k+2 < len(f); k += 3 {
					v := here(api.V(f[k], f[k+1], f[k+2])).ScaledBy(1000)
					lo = api.V(min(lo.X, v.X), min(lo.Y, v.Y), min(lo.Z, v.Z))
					hi = api.V(max(hi.X, v.X), max(hi.Y, v.Y), max(hi.Z, v.Z))
				}
			}
		}
		for _, c := range n.Children {
			walk(c, here)
		}
	}
	for _, i := range doc.Scenes[0].Nodes {
		walk(i, func(v api.Vec) api.Vec { return v })
	}
	return lo, hi, meshes
}

// A linked model that is an assembly in turn is a node of the link's
// placement, with no mesh of its own and a child node for each of its
// parts, named for their groups in it, and so on down a link of that
// model; the parts stand where the solid has them. A colour given to
// the link colours every part under it.
func TestExportGlbNestedParts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	copyFiles(t, filepath.Join("..", "..", "testdata", "ui", "mechanism"), dir, "box.tlspr", "lid.tlspr", "boxlid.tlspr")

	top := api.New()
	sub, err := top.Assembly.Link(filepath.Join(dir, "boxlid.tlspr"), "boxlid")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := top.Assembly.Link(filepath.Join(dir, "box.tlspr"), "spare"); err != nil {
		t.Fatal(err)
	}
	topFile := filepath.Join(dir, "top.tlspr")
	if err := top.File.Save(topFile); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "top.glb")
	if err := top.File.Export(path); err != nil {
		t.Fatal(err)
	}
	doc, bin := readGltf(t, path)
	scene := doc.Scenes[0].Nodes
	if len(scene) != 2 || doc.Nodes[scene[0]].Name != "boxlid" || doc.Nodes[scene[1]].Name != "spare" {
		t.Fatalf("scene %v, nodes %q", scene, nodeNames(doc))
	}
	s := doc.Nodes[scene[0]]
	if s.Mesh != nil || len(s.Translation) != 3 || len(s.Rotation) != 4 {
		t.Errorf("the sub-assembly's node %+v", s)
	}
	if names := childNames(doc, scene[0]); !slices.Equal(names, []string{"box", "lid"}) {
		t.Fatalf("the sub-assembly's children %q", names)
	}
	for _, c := range s.Children {
		if doc.Nodes[c].Mesh == nil {
			t.Errorf("part %q has no mesh", doc.Nodes[c].Name)
		}
	}
	lo, hi, meshes := gltfWorldBounds(doc, bin)
	if len(meshes) != 3 {
		t.Errorf("meshes reached %v", meshes)
	}
	gs := top.Groups()
	wlo, whi := gs[len(gs)-1].Analyze().Bounds()
	if lo.Minus(wlo).Magnitude() > 1e-3 || hi.Minus(whi).Magnitude() > 1e-3 {
		t.Errorf("parts within %v-%v, the solid %v-%v", lo, hi, wlo, whi)
	}

	// A colour on the link is every part's under it.
	sub.SetColor(10, 200, 10)
	if err := top.File.Export(path); err != nil {
		t.Fatal(err)
	}
	doc, _ = readGltf(t, path)
	colors, mats := gltfMaterials(t, path)
	for _, c := range doc.Nodes[doc.Scenes[0].Nodes[0]].Children {
		for _, m := range mats[*doc.Nodes[c].Mesh] {
			// 200 in sRGB is 0.578 linear.
			if math.Abs(colors[m][1]-0.577580) > 1e-6 {
				t.Errorf("part %q in %v", doc.Nodes[c].Name, colors[m])
			}
		}
	}

	// Down a link of the model that links the sub-assembly.
	outer := api.New()
	if _, err := outer.Assembly.Link(topFile, "top"); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "outer.glb")
	if err := outer.File.Export(path); err != nil {
		t.Fatal(err)
	}
	doc, _ = readGltf(t, path)
	scene = doc.Scenes[0].Nodes
	if len(scene) != 1 || doc.Nodes[scene[0]].Name != "top" {
		t.Fatalf("outer scene %v, nodes %q", scene, nodeNames(doc))
	}
	if names := childNames(doc, scene[0]); !slices.Equal(names, []string{"boxlid", "spare"}) {
		t.Fatalf("top's children %q", names)
	}
	if names := childNames(doc, doc.Nodes[scene[0]].Children[0]); !slices.Equal(names, []string{"box", "lid"}) {
		t.Errorf("boxlid's children under top %q", names)
	}
}
