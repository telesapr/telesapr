package topo

import (
	"fmt"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Problem is a way the topology falls short of a closed, manifold
// solid, with a point where it does.
type Problem struct {
	Msg string
	At  geom.Vector
	// Edge is the edge at fault, -1 for none, for the user interface
	// to mark it.
	Edge int
}

// Validate lists what is wrong with the topology: an edge not used
// exactly twice, in opposite directions, by two loops; a loop that
// doesn't close; a co-edge in no loop. Euler's formula is checked
// apart, against the mesh, by Euler and MeshEuler.
func (t *Topology) Validate() []Problem {
	var out []Problem
	for i := range t.Edges {
		e := &t.Edges[i]
		at := t.Vertices[e.V[0]].P
		switch len(e.CoEdges) {
		case 2:
			a, b := &t.CoEdges[e.CoEdges[0]], &t.CoEdges[e.CoEdges[1]]
			if a.Reversed == b.Reversed {
				out = append(out, Problem{fmt.Sprintf("edge %d is run the same way by both its faces", i), at, i})
			}
		case 0, 1, 3:
			out = append(out, Problem{fmt.Sprintf("edge %d is used by %d co-edges, not 2", i, len(e.CoEdges)), at, i})
		default:
			// Where two parts of a solid touch along a line, as two holes
			// at a common corner do, or two blocks edge to edge: a
			// non-manifold edge, which no feature can work on (roadmap
			// 14.3).
			out = append(out, Problem{fmt.Sprintf("the solid touches itself along edge %d, %s, where %d faces meet, not 2",
				i, FromTo(at, t.Vertices[e.V[1]].P), len(e.CoEdges)), at, i})
		}
	}
	for i := range t.Loops {
		l := &t.Loops[i]
		for k, ce := range l.CoEdges {
			next := l.CoEdges[(k+1)%len(l.CoEdges)]
			if t.End(ce) != t.Start(next) {
				out = append(out, Problem{fmt.Sprintf("loop %d does not close", i), t.Vertices[t.End(ce)].P, -1})
				break
			}
		}
	}
	for i := range t.CoEdges {
		if t.CoEdges[i].Loop < 0 {
			out = append(out, Problem{fmt.Sprintf("co-edge %d is in no loop", i), t.Vertices[t.Start(i)].P, -1})
		}
	}
	return out
}

// FromTo names a line by its ends, for a message.
func FromTo(a, b geom.Vector) string {
	return fmt.Sprintf("from (%.4g, %.4g, %.4g) to (%.4g, %.4g, %.4g) mm", a.X, a.Y, a.Z, b.X, b.Y, b.Z)
}

// Euler is V - E + F - H, the Euler characteristic of the solid by the
// Euler-Poincaré formula, H being the holes in faces: twice the number
// of shells less their genus, the same as MeshEuler gives the mesh.
func (t *Topology) Euler() int {
	holes := 0
	for _, f := range t.Faces {
		holes += t.faceHoles(f)
	}
	return len(t.Vertices) - len(t.Edges) + len(t.Faces) - holes
}

// faceHoles is how many holes the face has, as its Euler characteristic
// counts them: a hole touching the outer loop at one vertex, and no
// other loop, none, the face being a disc whose boundary passes the
// vertex twice, as its mesh counts it (where two equal tubes crossing
// touch tangent on a patch's seam). One touching the outer loop at two
// vertices or more, or another hole, is counted, as a face touching
// another along a line is no closed solid.
func (t *Topology) faceHoles(f Face) int {
	verts := func(l int) map[int]bool {
		out := map[int]bool{}
		for _, ce := range t.Loops[l].CoEdges {
			out[t.Start(ce)] = true
		}
		return out
	}
	var outer map[int]bool
	for _, l := range f.Loops {
		if t.Loops[l].Outer {
			outer = verts(l)
		}
	}
	holes := 0
	for _, l := range f.Loops {
		if t.Loops[l].Outer {
			continue
		}
		vs := verts(l)
		onOuter, onHole := 0, false
		for v := range vs {
			if outer[v] {
				onOuter++
			}
		}
		for _, o := range f.Loops {
			if o == l || t.Loops[o].Outer {
				continue
			}
			for v := range verts(o) {
				onHole = onHole || vs[v]
			}
		}
		if onOuter != 1 || onHole {
			holes++
		}
	}
	return holes
}

// MeshEuler is V - E + F of a triangle mesh, its vertices merged where
// they are within LengthEps.
func MeshEuler(m *srf.SMesh) int {
	t := &Topology{}
	index := map[vertexKey][]int{}
	type ek struct{ a, b int }
	edges := map[ek]bool{}
	for _, tr := range m.Triangles {
		v := [3]int{t.vertexAt(tr.A, index), t.vertexAt(tr.B, index), t.vertexAt(tr.C, index)}
		for k := range 3 {
			a, b := v[k], v[(k+1)%3]
			edges[ek{min(a, b), max(a, b)}] = true
		}
	}
	return len(t.Vertices) - len(edges) + len(m.Triangles)
}

// MeshTouches lists the lines a closed triangle mesh touches itself
// along, as a prism cut from a cylinder with two of its corners on the
// side leaves a sliver that hangs on the rest by the lines through them:
// four triangles or more meet in the edges there. Each line is the
// points it runs through, the mesh's edges of one line joined where only
// two of them meet. Such a solid is as drawn and no manifold; where a
// face passes over the line whole its shell has no edge there of more
// than two faces, and only its mesh shows it.
func MeshTouches(m *srf.SMesh) [][]geom.Vector {
	t := &Topology{}
	index := map[vertexKey][]int{}
	uses := map[edgeKey]int{}
	var order []edgeKey
	for _, tr := range m.Triangles {
		v := [3]int{t.vertexAt(tr.A, index), t.vertexAt(tr.B, index), t.vertexAt(tr.C, index)}
		for k := range 3 {
			a, b := v[k], v[(k+1)%3]
			key := edgeKey{min(a, b), max(a, b)}
			if a == b {
				continue
			}
			if uses[key]++; uses[key] == 3 {
				order = append(order, key)
			}
		}
	}
	at := map[int][]edgeKey{}
	for _, k := range order {
		at[k.a] = append(at[k.a], k)
		at[k.b] = append(at[k.b], k)
	}
	// From an end of a line first, so that a line is followed whole, then
	// round what closes on itself.
	var out [][]geom.Vector
	done := map[edgeKey]bool{}
	for _, ends := range []bool{true, false} {
		for _, k := range order {
			for _, from := range [2]int{k.a, k.b} {
				if done[k] || ends && len(at[from]) == 2 {
					continue
				}
				line := []geom.Vector{t.Vertices[from].P}
				for v, e := from, k; ; {
					done[e] = true
					v = e.a + e.b - v
					line = append(line, t.Vertices[v].P)
					next := slices.IndexFunc(at[v], func(o edgeKey) bool { return !done[o] })
					if len(at[v]) != 2 || next < 0 {
						break
					}
					e = at[v][next]
				}
				out = append(out, line)
			}
		}
	}
	return out
}
