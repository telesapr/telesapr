package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Which part made a triangle of a group's display is found by its face,
// an entity of the group that made it. A linked triangle mesh, an STL,
// has no faces: its triangles carry face 0. An assembly copies them into
// its display unchanged (srf.SMesh.MakeFromAssemblyOf), so they are
// found by their corners in the link's own mesh instead. Hiding a part
// (ShownDisplay), lighting it up (PartMesh) and the exploded view
// (explode.go) all find a part's triangles so.

// triangleCorners is a triangle's corners, a key to find it by.
type triangleCorners [3]geom.Vector

func cornersOf(tr *srf.STriangle) triangleCorners { return triangleCorners{tr.A, tr.B, tr.C} }

// meshCorners maps the corners of each triangle of the meshes of the
// groups in that (their ThisMesh, a linked mesh's) to the group, the
// first in the group order where two have the same; nil when none of
// them has a mesh.
func (sk *Sketch) meshCorners(in func(core.HGroup) bool) map[triangleCorners]core.HGroup {
	var m map[triangleCorners]core.HGroup
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || len(g.ThisMesh.Triangles) == 0 || !in(hg) {
			continue
		}
		if m == nil {
			m = make(map[triangleCorners]core.HGroup)
		}
		for i := range g.ThisMesh.Triangles {
			k := cornersOf(&g.ThisMesh.Triangles[i])
			if _, ok := m[k]; !ok {
				m[k] = hg
			}
		}
	}
	return m
}

// triangleGroup is the group that made display triangle tr: its face's,
// or for a triangle with no face, the group corners has it by. ok is
// false for a triangle with no face that corners does not have.
func triangleGroup(tr *srf.STriangle, corners map[triangleCorners]core.HGroup) (hg core.HGroup, ok bool) {
	if tr.Meta.Face != 0 {
		return faceGroup(tr.Meta.Face), true
	}
	hg, ok = corners[cornersOf(tr)]
	return hg, ok
}

// PartMesh is the triangles of mesh, group g's display as the window
// draws it (ShownDisplay or ExplodedDisplay), that part hg made, linked
// mesh or not; nil when there are none. The copy's triangles all take
// the first one's face, so that a canvas lights them with one face to
// look for, not one per face of the part.
func (sk *Sketch) PartMesh(g *Group, mesh *srf.SMesh, hg core.HGroup) *srf.SMesh {
	var corners map[triangleCorners]core.HGroup
	if ed := g.exploded; ed != nil && mesh == &ed.mesh {
		// The mesh's triangles moved: found by where they were drawn.
		corners = ed.meshCorners
	} else {
		corners = sk.meshCorners(func(h core.HGroup) bool { return h == hg })
	}
	var pm srf.SMesh
	for _, tr := range mesh.Triangles {
		if h, ok := triangleGroup(&tr, corners); !ok || h != hg {
			continue
		}
		if len(pm.Triangles) > 0 {
			tr.Meta.Face = pm.Triangles[0].Meta.Face
		}
		pm.Triangles = append(pm.Triangles, tr)
	}
	if len(pm.Triangles) == 0 {
		return nil
	}
	return &pm
}

// meshSurfaces finds the linked mesh a triangle with no face lies on
// when its corners are no triangle of the mesh: a Boolean that joined
// the mesh to the parts before it, or cut it, split the triangles it
// crossed and made the result vertex to vertex, so the triangles left
// have new corners on the old triangles' planes. The meshes' triangles
// are kept in a grid of cubes, by the cubes their boxes reach.
type meshSurfaces struct {
	cell  float64
	cells map[[3]int][]meshSurfaceTriangle
}

// meshSurfaceTriangle is a triangle of a linked mesh, with its unit
// normal and the group whose mesh it is, by its place in the group
// order.
type meshSurfaceTriangle struct {
	tr    srf.STriangle
	n     geom.Vector
	hg    core.HGroup
	order int
}

// maxSurfaceCells is how many cubes the grid has along its longest
// side at the most, so that a mesh of a few large triangles does not
// fill it with cubes.
const maxSurfaceCells = 200

// newMeshSurfaces is the grid of the triangles of the meshes of the
// groups in that (their ThisMesh), nil when none of them has a mesh.
func (sk *Sketch) newMeshSurfaces(in func(core.HGroup) bool) *meshSurfaces {
	var tris []meshSurfaceTriangle
	var all partBox
	extent := 0.0
	for order, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || !in(hg) {
			continue
		}
		for _, tr := range g.ThisMesh.Triangles {
			if tr.MinAltitude() < geom.LengthEps {
				continue
			}
			var b partBox
			b.add(tr.A, tr.B, tr.C)
			all.merge(b)
			d := b.hi.Minus(b.lo)
			extent += max(d.X, d.Y, d.Z)
			tris = append(tris, meshSurfaceTriangle{tr: tr, n: tr.Normal().WithMagnitude(1), hg: hg, order: order})
		}
	}
	if len(tris) == 0 {
		return nil
	}
	ms := &meshSurfaces{
		cell:  max(extent/float64(len(tris)), all.size()/maxSurfaceCells, geom.LengthEps),
		cells: make(map[[3]int][]meshSurfaceTriangle),
	}
	for _, t := range tris {
		var b partBox
		b.add(t.tr.A, t.tr.B, t.tr.C)
		lo, hi := ms.cellOf(b.lo), ms.cellOf(b.hi)
		for i := lo[0]; i <= hi[0]; i++ {
			for j := lo[1]; j <= hi[1]; j++ {
				for k := lo[2]; k <= hi[2]; k++ {
					c := [3]int{i, j, k}
					ms.cells[c] = append(ms.cells[c], t)
				}
			}
		}
	}
	return ms
}

func (ms *meshSurfaces) cellOf(p geom.Vector) [3]int {
	return [3]int{int(math.Floor(p.X / ms.cell)), int(math.Floor(p.Y / ms.cell)), int(math.Floor(p.Z / ms.cell))}
}

// surfaceTolerance is how far off a mesh triangle's plane a triangle
// cut from it may lie: the Boolean's intersections and the snapping to
// a vertex-to-vertex mesh move its corners by about that.
const surfaceTolerance = 10 * geom.LengthEps

// find is the group whose mesh triangle tr lies on, facing either way
// (a cut turns it over): tr's centre in one of the mesh's triangles and
// tr in its plane. The first group in the group order where two have
// such a triangle; ok is false for none.
func (ms *meshSurfaces) find(tr *srf.STriangle) (hg core.HGroup, ok bool) {
	if ms == nil || tr.MinAltitude() < geom.LengthEps {
		return core.HGroup{}, false
	}
	n := tr.Normal().WithMagnitude(1)
	c := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
	best := -1
	for _, t := range ms.cells[ms.cellOf(c)] {
		if best >= 0 && t.order >= best || math.Abs(t.n.Dot(n)) < 1-1e-6 {
			continue
		}
		if math.Abs(t.n.Dot(c.Minus(t.tr.A))) > surfaceTolerance || !t.tr.ContainsPointProjd(t.n, c) {
			continue
		}
		hg, best = t.hg, t.order
	}
	return hg, best >= 0
}
