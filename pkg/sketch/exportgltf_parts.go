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
// (ExportMeshAsGlbTo). A linked model that is an assembly in turn is a
// node of the link's placement with a child node for each of its own
// parts, and so on down. The caller has generated g's display at the
// export tolerance.
func (sk *Sketch) ExportGroupAsGlbTo(w io.Writer, g *Group) error {
	b := newGltfBuilder()
	nodes, ok := sk.gltfPartNodes(b, g, nil)
	if !ok {
		return ExportMeshAsGlbTo(w, &g.DisplayMesh)
	}
	b.doc.Scenes = []gltfScene{{Nodes: nodes}}
	return b.writeGlb(w)
}

// gltfPartNodes adds to b a node for each part of group g's solid, and
// one for the model's solid before them, and returns their indices;
// false, with nothing added, where g's solid is not an assembly of parts
// (gltfParts). color, where not nil, is the colour of every mesh, as a
// link given a colour has its whole sub-assembly drawn.
func (sk *Sketch) gltfPartNodes(b *gltfBuilder, g *Group, color *core.RGBA) ([]int, bool) {
	base, parts := sk.gltfParts(g)
	if parts == nil {
		return nil, false
	}
	var nodes []int
	add := func(n gltfNode, mesh *srf.SMesh) int {
		if color != nil {
			for i := range mesh.Triangles {
				mesh.Triangles[i].Meta.RGBA = *color
			}
		}
		if mi, ok := b.addMesh(mesh); ok {
			n.Mesh = new(mi)
		}
		b.doc.Nodes = append(b.doc.Nodes, n)
		return len(b.doc.Nodes) - 1
	}
	if base != nil {
		base.GenerateDisplayItems(sk)
		var mesh srf.SMesh
		mesh.MakeFromCopyOf(&base.DisplayMesh)
		nodes = append(nodes, add(gltfNode{Name: gltfModelNode}, &mesh))
	}
	for _, p := range parts {
		var mesh srf.SMesh
		n := gltfNode{Name: sk.gltfNodeName(p.H)}
		if p.Type == GroupLinked && len(p.ImpShell.Surface) > 0 && p.Scale > 0 {
			// In the part's own frame, placed by the node, as a motion
			// study's animation has it.
			t, q := p.placement(sk)
			n.Translation, n.Rotation = gltfPlacement(partPlacement{t: t, q: q.WithMagnitude(1)})
			if i, ok := sk.gltfSubAssembly(b, p, n, color); ok {
				nodes = append(nodes, i)
				continue
			}
			sk.partMeshInto(p, &mesh)
		} else {
			// A solid of the model's own, a mirrored part, or a mesh
			// linked as it is, where it stands.
			if len(p.ThisShell.Surface) > 0 {
				p.ThisShell.TriangulateInto(&mesh)
			} else {
				mesh.MakeFromCopyOf(&p.ThisMesh)
			}
		}
		nodes = append(nodes, add(n, &mesh))
	}
	return nodes, true
}

// gltfSubAssembly adds node n, placed where link group p places its
// part, for the part p links where that is a model whose solid is an
// assembly of parts, with a child node for each of them, made at the
// export tolerance; it returns n's index, false with nothing added where
// p's part is not such a model. The node scales by p's scale, so that
// its parts stand where p's part does.
func (sk *Sketch) gltfSubAssembly(b *gltfBuilder, p *Group, n gltfNode, color *core.RGBA) (int, bool) {
	if sk.ReadLinkedModel == nil || !p.LinkModelRead {
		return 0, false
	}
	in := sk.ReadLinkedModel(sk, p)
	if in == nil || len(in.GroupOrder) == 0 {
		return 0, false
	}
	in.Exporting = sk.Exporting
	in.GenerateAllTyped(GenerateAll)
	// The model's solid is that of its last group, as a link reads it.
	last := in.Group(in.GroupOrder[len(in.GroupOrder)-1])
	if last == nil {
		return 0, false
	}
	if p.PartColored {
		color = &p.Color
	}
	at := len(b.doc.Nodes)
	b.doc.Nodes = append(b.doc.Nodes, gltfNode{})
	children, ok := in.gltfPartNodes(b, last, color)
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
