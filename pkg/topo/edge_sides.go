package topo

import (
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// EdgeSide is what one of an edge's two faces is at a point of the edge:
// the face's identity, its outward normal there, and the direction along
// the face, square to the edge, that leaves the edge into it.
type EdgeSide struct {
	Face srf.FaceID
	N    geom.Vector
	Into geom.Vector
}

// EdgeSides is the point halfway along edge e and its two sides there. It
// is false for an edge without a face on each side, and for one whose
// faces have no normal there.
func (t *Topology) EdgeSides(e int) (mid geom.Vector, sides [2]EdgeSide, ok bool) {
	ed := &t.Edges[e]
	fs := t.EdgeFaces(e)
	if len(ed.Points) < 2 || fs[0] < 0 || fs[1] < 0 {
		return geom.Vector{}, sides, false
	}
	mid, along := halfway(ed.Points)
	for i, f := range fs {
		_, n := footOn(t.Surface(f), mid)
		dir := along
		if t.CoEdges[ed.CoEdges[i]].Reversed {
			dir = dir.ScaledBy(-1)
		}
		// A loop runs with its face on its right, seen from outside.
		into := dir.Cross(n)
		if n.Magnitude() == 0 || into.Magnitude() < geom.LengthEps {
			return mid, sides, false
		}
		sides[i] = EdgeSide{Face: t.Faces[f].ID, N: n, Into: into.WithMagnitude(1)}
	}
	return mid, sides, true
}

// halfway is the point halfway along pts by length, and the direction
// they go in there.
func halfway(pts []geom.Vector) (mid, along geom.Vector) {
	left := 0.0
	for i := 1; i < len(pts); i++ {
		left += pts[i].Minus(pts[i-1]).Magnitude()
	}
	left /= 2
	for i := 1; i < len(pts); i++ {
		d := pts[i].Minus(pts[i-1])
		l := d.Magnitude()
		if l > 0 && (left <= l || i == len(pts)-1) {
			return pts[i-1].Plus(d.ScaledBy(left / l)), d.ScaledBy(1 / l)
		}
		left -= l
	}
	return pts[0], geom.Vector{}
}
