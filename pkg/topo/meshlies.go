package topo

import (
	"cmp"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
	"github.com/telesapr/telesapr/pkg/srf"
)

// liesLeast is the length, in mm, from which an edge lying on a face is
// a line they touch along, and not the point two faces meet in, wide by
// the kernel's rounding.
const liesLeast = 1000 * geom.LengthEps

// wallLeast is the length, in mm, from which a line that edges of the mesh
// lie on faces along is a wall of no thickness. A shorter one is a sharp tip:
// two sheets that part from a vertex they share by a hundred-thousandth of a
// radian are within LengthEps of each other for a tenth of a millimetre.
const wallLeast = 0.1

// MeshLies lists the lines along which an edge of a closed triangle mesh
// lies on a face of it elsewhere, as the side of a counterbore on the side
// of the block it only just reaches: the wall between them has no
// thickness there. No edge is shared by more than two triangles, which
// MeshTouches looks for, and none crosses a triangle. In a mesh of an
// assembly's parts, which may stand on one another, each part is asked
// alone. A line shorter than wallLeast is left out. The lines are in the
// order of the mesh's edges, one that goes on along another edge joined to
// it.
func MeshLies(m *srf.SMesh, assembled bool) [][]geom.Vector {
	t := &Topology{}
	index := map[vertexKey][]int{}
	uses := map[edgeKey]int{}
	of := map[edgeKey]int{} // the first triangle of each edge
	var order []edgeKey
	part := newForest(len(m.Triangles))
	corners := make([][3]int, len(m.Triangles))
	for i, tr := range m.Triangles {
		corners[i] = [3]int{t.vertexAt(tr.A, index), t.vertexAt(tr.B, index), t.vertexAt(tr.C, index)}
		for _, key := range edgeKeys(corners[i]) {
			if key.a == key.b {
				continue
			}
			if uses[key]++; uses[key] == 1 {
				of[key] = i
				order = append(order, key)
			}
		}
	}
	for i := range corners {
		for _, key := range edgeKeys(corners[i]) {
			// Where two parts share an edge it has four.
			if uses[key] == 2 {
				part.join(i, of[key])
			}
		}
	}
	ms := &meshSheets{tree: srf.NewMeshTree(m), corners: corners}
	found := make([][][2]geom.Vector, len(order))
	const block = 256
	par.For((len(order)+block-1)/block, func(b int) {
		var near []int
		for i := b * block; i < min(len(order), (b+1)*block); i++ {
			key := order[i]
			if uses[key] != 2 {
				continue
			}
			p, q := t.Vertices[key.a].P, t.Vertices[key.b].P
			if q.Minus(p).Magnitude() < liesLeast {
				continue
			}
			near = ms.tree.AppendNearSegment(near[:0], p, q, geom.LengthEps)
			if assembled {
				mine := part.root(of[key])
				near = slices.DeleteFunc(near, func(j int) bool { return part.root(j) != mine })
			}
			if len(near) > 2 {
				found[i] = ms.liesOn(key, p, q, near)
			}
		}
	})
	return slices.DeleteFunc(joinLying(slices.Concat(found...)), func(line []geom.Vector) bool {
		l := 0.0
		for k := 1; k < len(line); k++ {
			l += line[k].Minus(line[k-1]).Magnitude()
		}
		return l < wallLeast
	})
}

// meshSheets is a mesh to look for its sheets in: its triangles, and the
// vertex at each of their corners.
type meshSheets struct {
	tree    *srf.MeshTree
	corners [][3]int
}

// edgeKeys are the edges of a triangle of corners v.
func edgeKeys(v [3]int) [3]edgeKey {
	var out [3]edgeKey
	for k := range out {
		a, b := v[k], v[(k+1)%3]
		out[k] = edgeKey{min(a, b), max(a, b)}
	}
	return out
}

// liesOn are the parts of the edge key, from p to q, that lie on triangles
// among near other than its own two. Where those two are in the plane of
// the other, the mesh of one flat face runs back over itself by a little,
// as a fitted sweep's side can: no wall is there.
func (ms *meshSheets) liesOn(key edgeKey, p, q geom.Vector, near []int) [][2]geom.Vector {
	var own []geom.Vector // the corners of the edge's triangles across from it
	for _, j := range near {
		if c := ms.corners[j]; slices.Contains(c[:], key.a) && slices.Contains(c[:], key.b) {
			for k, v := range [3]geom.Vector{ms.tree.Triangle(j).A, ms.tree.Triangle(j).B, ms.tree.Triangle(j).C} {
				if c[k] != key.a && c[k] != key.b {
					own = append(own, v)
				}
			}
		}
	}
	leaves := func(tr *srf.STriangle) bool {
		n, ok := unitNormal(tr)
		return ok && slices.ContainsFunc(own, func(v geom.Vector) bool { return math.Abs(v.Minus(tr.A).Dot(n)) > geom.LengthEps })
	}
	d := q.Minus(p)
	l := d.Magnitude()
	var on [][2]float64
	for _, j := range near {
		lo, hi := alongTriangle(p, d, ms.tree.Triangle(j))
		if (hi-lo)*l < liesLeast || !leaves(ms.tree.Triangle(j)) {
			continue
		}
		// The edge's own triangles, those beside it along a triangle of no
		// width, and those it runs out of a corner of all come within reach
		// of it: what counts is how many sheets of the surface there are at
		// it, and at more than one, for a line may cross it.
		if !slices.ContainsFunc([]float64{0.31, 0.5, 0.77}, func(k float64) bool {
			return !ms.lies(p.Plus(d.ScaledBy(lo+k*(hi-lo))), near)
		}) {
			on = append(on, [2]float64{lo, hi})
		}
	}
	slices.SortFunc(on, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	var out [][2]geom.Vector
	for i := 0; i < len(on); {
		lo, hi := on[i][0], on[i][1]
		for i++; i < len(on) && on[i][0]*l < hi*l+geom.LengthEps; i++ {
			hi = max(hi, on[i][1])
		}
		out = append(out, [2]geom.Vector{p.Plus(d.ScaledBy(lo)), p.Plus(d.ScaledBy(hi))})
	}
	return out
}

// alongTriangle is the part of the edge from p along d, from 0 to 1, that
// lies on tr within LengthEps; empty, hi under lo, where the triangle has
// no area, or not all of the edge is in its plane. An edge that starts from
// the triangle at a small angle, as at a sharp tip of the solid, is within
// LengthEps of it for a way too, and touches it at the tip alone.
func alongTriangle(p, d geom.Vector, tr *srf.STriangle) (lo, hi float64) {
	n, ok := unitNormal(tr)
	if h := p.Minus(tr.A).Dot(n); !ok || math.Abs(h) > geom.LengthEps || math.Abs(h+d.Dot(n)) > geom.LengthEps {
		return 0, -1
	}
	lo, hi = 0, 1
	c := [3]geom.Vector{tr.A, tr.B, tr.C}
	for k := range 3 {
		in := n.Cross(c[(k+1)%3].Minus(c[k])).WithMagnitude(1)
		switch v, dv := p.Minus(c[k]).Dot(in)+geom.LengthEps, d.Dot(in); {
		case dv > 0:
			lo = max(lo, -v/dv)
		case dv < 0:
			hi = min(hi, -v/dv)
		case v < 0:
			return 0, -1
		}
	}
	return lo, hi
}

// unitNormal is tr's normal; false for a triangle of no area.
func unitNormal(tr *srf.STriangle) (geom.Vector, bool) {
	n := tr.Normal()
	if n.Magnitude() < geom.LengthEps*geom.LengthEps {
		return geom.Vector{}, false
	}
	return n.WithMagnitude(1), true
}

// lies reports whether two sheets of the surface go through x, a point
// inside an edge: the triangles there are in two groups with no edge
// between them, and add up to two whole sheets. A triangle x lies inside is
// both halves of a sheet, one with x on a side is a half, and one so narrow
// there that x is on two sides is none. The halves alone would count a
// single sheet cut into triangles a thousandth of the tolerance wide as
// two, and the groups alone the sides of a knife's edge.
func (ms *meshSheets) lies(x geom.Vector, near []int) bool {
	halves := 0
	var here []int
	for _, j := range near {
		tr := ms.tree.Triangle(j)
		n, ok := unitNormal(tr)
		if !ok {
			// It joins its neighbours, where x is by it.
			here = append(here, j)
			continue
		}
		if math.Abs(x.Minus(tr.A).Dot(n)) > geom.LengthEps {
			continue
		}
		c := [3]geom.Vector{tr.A, tr.B, tr.C}
		sides, out := 0, false
		for k := range 3 {
			in := n.Cross(c[(k+1)%3].Minus(c[k])).WithMagnitude(1)
			switch h := x.Minus(c[k]).Dot(in); {
			case h < -geom.LengthEps:
				out = true
			case h <= geom.LengthEps:
				sides++
			}
		}
		if !out {
			halves += max(0, 2-sides)
			here = append(here, j)
		}
	}
	if halves < 4 {
		return false
	}
	group := newForest(len(here))
	for a := range here {
		for b := range a {
			if shareEdge(ms.corners[here[a]], ms.corners[here[b]]) {
				group.join(a, b)
			}
		}
	}
	groups := map[int]bool{}
	for a, j := range here {
		if _, ok := unitNormal(ms.tree.Triangle(j)); ok {
			groups[group.root(a)] = true
		}
	}
	return len(groups) > 1
}

// shareEdge reports whether two triangles have two corners in common.
func shareEdge(a, b [3]int) bool {
	n := 0
	for _, v := range a {
		if slices.Contains(b[:], v) {
			n++
		}
	}
	return n > 1
}

// joinLying joins the segments that go on from one another, and leaves out
// one that lies along another.
func joinLying(segs [][2]geom.Vector) [][]geom.Vector {
	var lines [][]geom.Vector
	for _, s := range segs {
		if !LineAmong(s[:], lines) {
			lines = append(lines, s[:])
		}
	}
	for i := 0; i < len(lines); i++ {
		for j := i + 1; j < len(lines); j++ {
			if joined, ok := joinEndToEnd(lines[i], lines[j]); ok {
				lines[i] = joined
				lines = slices.Delete(lines, j, j+1)
				j = i
			}
		}
	}
	return lines
}

// LineAmong reports whether line lies along one of lines, by the middle
// of its first part.
func LineAmong(line []geom.Vector, lines [][]geom.Vector) bool {
	mid := line[0].Plus(line[1]).ScaledBy(0.5)
	return slices.ContainsFunc(lines, func(l []geom.Vector) bool {
		for k := 1; k < len(l); k++ {
			if mid.OnLineSegment(l[k-1], l[k], geom.LengthEps) {
				return true
			}
		}
		return false
	})
}

// joinEndToEnd is a and b as one line where an end of one is an end of
// the other.
func joinEndToEnd(a, b []geom.Vector) ([]geom.Vector, bool) {
	a, b = slices.Clone(a), slices.Clone(b)
	switch last := len(a) - 1; {
	case a[last].Equals(b[0]):
	case a[last].Equals(b[len(b)-1]):
		slices.Reverse(b)
	case a[0].Equals(b[0]):
		slices.Reverse(a)
	case a[0].Equals(b[len(b)-1]):
		a, b = b, a
	default:
		return nil, false
	}
	return append(a, b[1:]...), true
}

// forest is a set of things joined into groups.
type forest []int

func newForest(n int) forest {
	f := make(forest, n)
	for i := range f {
		f[i] = i
	}
	return f
}

// root names i's group; it changes nothing, to be asked at once.
func (f forest) root(i int) int {
	for f[i] != i {
		i = f[i]
	}
	return i
}

// join makes one group of i's and j's, under the lower: the paths it
// walks are halved.
func (f forest) join(i, j int) {
	find := func(i int) int {
		for f[i] != i {
			f[i] = f[f[i]]
			i = f[i]
		}
		return i
	}
	if a, b := find(i), find(j); a != b {
		f[max(a, b)] = min(a, b)
	}
}
