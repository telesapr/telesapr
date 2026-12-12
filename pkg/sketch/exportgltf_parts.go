package sketch

import (
	"io"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
)

// An assembly exported as glTF keeps its parts apart: a node for each
// part, named for its group, a linked part's mesh in its own frame and
// placed where the link places it, so that the parts can be picked,
// hidden and recoloured one by one in Blender or a viewer. What the
// model makes before the parts is one node more, "model". A linked
// model that is an assembly in turn is read again from its file
// (Sketch.ReadLinkedModel), since the solid the link read keeps no
// trace of which of its faces came from which part, and its parts are
// child nodes of the link's node, down every level. A solid made
// any other way, as a part joined to the model by a union, is written
// as one mesh, since its parts are no longer apart in it.

// gltfModelNode names the node of what the model makes of its own.
const gltfModelNode = "model"

// gltfParts splits group g's solid for a glTF export, as the
// interference check and a STEP export take an assembly's parts
// (AssemblyParts): base is the group whose solid is what the model makes
// before its parts (nil for nothing), and parts are the groups assembled
// onto it, in order, a link's part or a solid of the model's own. A link
// is a part also where it is the first solid, whatever it combines as.
// Parts is nil where g's solid is not so made: a group after the first
// part that joins to, cuts or edits the whole, as a union, a fillet or
// a step and repeat does, leaves the parts no longer apart.
func (sk *Sketch) gltfParts(g *Group) (base *Group, parts []*Group) {
	var prev *Group
	hasSolid := func(h *Group) bool {
		return h != nil && (len(h.RunningShell.Surface) > 0 || len(h.RunningMesh.Triangles) > 0)
	}
	for _, hg := range sk.GroupOrder {
		h := sk.Group(hg)
		left := h.SuppressedBy.V != 0 || h.Suppress
		adds := !left && (len(h.ThisShell.Surface) > 0 || len(h.ThisMesh.Triangles) > 0)
		part := adds && h.HasCombine() && (h.MeshCombine == CombineAssemble ||
			len(parts) == 0 && h.Type == GroupLinked && !hasSolid(prev))
		switch {
		case part:
			if len(parts) == 0 && hasSolid(prev) {
				base = prev
			}
			parts = append(parts, h)
		case len(parts) == 0:
			prev = h
		case left, h.Type == GroupDrawing3D, h.Type == GroupDrawingWorkplane, h.HasCombine() && !adds:
			// It adds nothing to the solid.
		default:
			return nil, nil
		}
		if hg == g.H {
			break
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	return base, parts
}

// ExportGroupAsGlbTo writes group g's solid as binary glTF: a node a
// part, and one for the model's solid before them, where g's solid is
// an assembly of parts; else its display mesh as one node
// (ExportMeshAsGlbTo). Each face's material has its colour and its
// appearance. A linked model that is an assembly in turn is a
// node of the link's placement with a child node for each of its own
// parts, and so on down. The caller has generated g's display at the
// export tolerance.
func (sk *Sketch) ExportGroupAsGlbTo(w io.Writer, g *Group) error {
	b := newGltfBuilder()
	nodes, ok := sk.gltfPartNodes(b, g, gltfWhole{})
	if !ok {
		return exportMeshAsGlbTo(w, &g.DisplayMesh, sk.AppearanceOf)
	}
	b.doc.Scenes = []gltfScene{{Nodes: nodes}}
	return b.writeGlb(w)
}

// gltfWhole is what a link gives the whole of its sub-assembly: a
// colour, nil for the parts' own, and an appearance, "" for theirs.
type gltfWhole struct {
	color      *core.RGBA
	appearance string
}

// gltfPartNodes adds to b a node for each part of group g's solid, and
// one for the model's solid before them, and returns their indices;
// false, with nothing added, where g's solid is not an assembly of parts
// (gltfParts). whole is what every mesh is given, as a link given a
// colour has its whole sub-assembly drawn.
func (sk *Sketch) gltfPartNodes(b *gltfBuilder, g *Group, whole gltfWhole) ([]int, bool) {
	base, parts := sk.gltfParts(g)
	if parts == nil {
		return nil, false
	}
	var nodes []int
	add := func(n gltfNode, mesh *srf.SMesh, of appearanceOf) int {
		if whole.appearance != "" {
			of = func(srf.FaceID) string { return whole.appearance }
		}
		if whole.color != nil {
			for i := range mesh.Triangles {
				mesh.Triangles[i].Meta.RGBA = *whole.color
			}
		}
		if mi, ok := b.addMesh(mesh, of); ok {
			n.Mesh = new(mi)
		}
		b.doc.Nodes = append(b.doc.Nodes, n)
		return len(b.doc.Nodes) - 1
	}
	if base != nil {
		base.GenerateDisplayItems(sk)
		var mesh srf.SMesh
		mesh.MakeFromCopyOf(&base.DisplayMesh)
		nodes = append(nodes, add(gltfNode{Name: gltfModelNode}, &mesh, sk.AppearanceOf))
	}
	for _, p := range parts {
		var mesh srf.SMesh
		of := appearanceOf(sk.AppearanceOf)
		n := gltfNode{Name: sk.gltfNodeName(p.H)}
		if p.Type == GroupLinked && len(p.ImpShell.Surface) > 0 && p.Scale > 0 {
			// In the part's own frame, placed by the node, as a motion
			// study's animation has it.
			t, q := p.placement(sk)
			n.Translation, n.Rotation = gltfPlacement(partPlacement{t: t, q: q.WithMagnitude(1)})
			in, last := sk.gltfLinkedModel(p)
			if i, ok := sk.gltfSubAssembly(b, p, in, last, n, whole); ok {
				nodes = append(nodes, i)
				continue
			}
			of = sk.gltfPartMeshInto(p, in, last, &mesh)
		} else {
			// A solid of the model's own, a mirrored part, or a mesh
			// linked as it is, where it stands.
			if len(p.ThisShell.Surface) > 0 {
				p.ThisShell.TriangulateInto(&mesh)
			} else {
				mesh.MakeFromCopyOf(&p.ThisMesh)
			}
		}
		nodes = append(nodes, add(n, &mesh, of))
	}
	return nodes, true
}

// gltfLinkedModel is the model link group p links, made at the export
// tolerance, and the last of its groups, whose solid is the part as a
// link reads it; nil where p's part is not a model.
func (sk *Sketch) gltfLinkedModel(p *Group) (in *Sketch, last *Group) {
	if sk.ReadLinkedModel == nil || !p.LinkModelRead {
		return nil, nil
	}
	in = sk.ReadLinkedModel(sk, p)
	if in == nil || len(in.GroupOrder) == 0 {
		return nil, nil
	}
	in.Exporting = sk.Exporting
	in.GenerateAllTyped(GenerateAll)
	last = in.Group(in.GroupOrder[len(in.GroupOrder)-1])
	if last == nil {
		return nil, nil
	}
	return in, last
}

// gltfPartMeshInto triangulates link group p's part in the part's own
// frame and returns its faces' appearances: the link's, or where it has
// none, those the part's own model gives them. The solid the link read
// keeps no trace of the latter, so where the model, in (nil for none),
// has any, the mesh is the model's own, of its group last.
func (sk *Sketch) gltfPartMeshInto(p *Group, in *Sketch, last *Group, mesh *srf.SMesh) appearanceOf {
	if in == nil || p.Appearance != "" || len(p.FaceAppearances) > 0 || !in.hasAppearances() {
		sk.partMeshInto(p, mesh)
		return sk.AppearanceOf
	}
	last.GenerateDisplayItems(in)
	mesh.MakeFromCopyOf(&last.DisplayMesh)
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		t.A, t.B, t.C = t.A.ScaledBy(p.Scale), t.B.ScaledBy(p.Scale), t.C.ScaledBy(p.Scale)
		if p.PartColored {
			t.Meta.RGBA = p.Color
		}
	}
	return in.AppearanceOf
}

// hasAppearances reports whether a solid or a face of the model has an
// appearance set.
func (sk *Sketch) hasAppearances() bool {
	for _, hg := range sk.GroupOrder {
		if g := sk.Group(hg); g.Appearance != "" || len(g.FaceAppearances) > 0 {
			return true
		}
	}
	return false
}

// gltfSubAssembly adds node n, placed where link group p places its
// part, for the part p links where its model, in (nil for none), has for
// its last group's solid an assembly of parts, with a child node for
// each of them; it returns n's index, false with nothing added where
// p's part is not such a model. The node scales by p's scale, so that
// its parts stand where p's part does.
func (sk *Sketch) gltfSubAssembly(b *gltfBuilder, p *Group, in *Sketch, last *Group, n gltfNode, whole gltfWhole) (int, bool) {
	if in == nil {
		return 0, false
	}
	// What a link further out gives the whole goes over this one's, as it
	// is drawn.
	if p.PartColored && whole.color == nil {
		whole.color = &p.Color
	}
	if p.Appearance != "" && whole.appearance == "" {
		whole.appearance = p.Appearance
	}
	at := len(b.doc.Nodes)
	b.doc.Nodes = append(b.doc.Nodes, gltfNode{})
	children, ok := in.gltfPartNodes(b, last, whole)
	if !ok {
		b.doc.Nodes = b.doc.Nodes[:at]
		return 0, false
	}
	if p.Scale != 1 {
		n.Scale = []float64{p.Scale, p.Scale, p.Scale}
	}
	n.Children = children
	b.doc.Nodes[at] = n
	return at, true
}

// gltfNodeName names a part's node by its group's name as the user gave
// it, "box" rather than "g003-box"; a group of no name by its handle.
func (sk *Sketch) gltfNodeName(hg core.HGroup) string {
	if g := sk.Group(hg); g != nil && g.Name != "" {
		return g.Name
	}
	return sk.GroupName(hg)
}
