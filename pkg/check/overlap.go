package check

import (
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/cfmt"
	"github.com/telesapr/telesapr/pkg/srf"
)

// overlapAt reports whether a shell put together by Assemble crosses
// itself only because its parts run into one another, or lie on one
// another face to face: assembling adds no faces up, so each part is
// sound alone and their meshes cross. It gives a point where they do.
func overlapAt(shell *srf.SShell, crossing *srf.SEdgeList) (geom.Vector, bool) {
	if len(crossing.Edges) == 0 || !shell.Assembled() {
		return geom.Vector{}, false
	}
	pieces := shell.Pieces()
	if len(pieces) < 2 {
		return geom.Vector{}, false
	}
	trees := make([]*srf.MeshTree, 0, len(pieces))
	for _, p := range pieces {
		var m srf.SMesh
		p.TriangulateInto(&m)
		var bad srf.SEdgeList
		srf.SKdNodeFrom(&m).MakeCertainEdgesInto(&bad, srf.EdgeNakedOrSelfInter, true, nil, nil, 0)
		if len(bad.Edges) > 0 {
			return geom.Vector{}, false
		}
		trees = append(trees, srf.NewMeshTree(&m))
	}
	return nearestTwo(crossing.Edges[0], trees), true
}

// nearestTwo is the point of an edge that comes nearest two of the
// meshes at once: of an edge of one that passes through another, where
// it does.
func nearestTwo(e srf.SEdge, trees []*srf.MeshTree) geom.Vector {
	second := func(p geom.Vector) float64 {
		near, next := math.Inf(1), math.Inf(1)
		for _, t := range trees {
			switch d, _, _ := t.NearestPoint(p); {
			case d < near:
				near, next = d, near
			case d < next:
				next = d
			}
		}
		return next
	}
	// Looked for among touchSamples points, then among as many between
	// the neighbours of the best, until they are a hair apart.
	ab := e.B.Minus(e.A)
	lo, hi := 0.0, 1.0
	best := 0.0
	for (hi-lo)*ab.Magnitude() > geom.LengthEps {
		step := (hi - lo) / touchSamples
		d := math.Inf(1)
		for i := range touchSamples + 1 {
			t := lo + float64(i)*step
			if k := second(e.A.Plus(ab.ScaledBy(t))); k < d {
				d, best = k, t
			}
		}
		lo, hi = max(0, best-step), min(1, best+step)
	}
	return e.A.Plus(ab.ScaledBy(best))
}

// selfTouchAt reports whether a closed mesh crosses itself only where
// single points of it touch an edge, as the disc of a triangle lathed
// about its own tip touches the tip of the cone under it. The edge
// passes through the triangles that meet at the point, and through
// nothing once the triangles on it are split there; two such points
// joined by an edge of the mesh would be a touch along a line, or a
// crossing through vertices of both, and are not taken. It gives the
// first of the points.
func selfTouchAt(mesh *srf.SMesh, crossing *srf.SEdgeList) (geom.Vector, bool) {
	var at []geom.Vector
	has := func(p geom.Vector) bool {
		return slices.ContainsFunc(at, func(q geom.Vector) bool { return q.Equals(p) })
	}
	for _, e := range crossing.Edges {
		n := len(at)
		found := false
		for i := range mesh.Triangles {
			t := &mesh.Triangles[i]
			for _, p := range [3]geom.Vector{t.A, t.B, t.C} {
				if p.Equals(e.A) || p.Equals(e.B) || !p.OnLineSegment(e.A, e.B, geom.LengthEps) {
					continue
				}
				found = true
				if !has(p) {
					at = append(at, p)
				}
			}
		}
		if !found || len(at) > n+1 {
			return geom.Vector{}, false
		}
	}
	if len(at) == 0 {
		return geom.Vector{}, false
	}
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		if a, b, c := has(t.A), has(t.B), has(t.C); a && b || b && c || c && a {
			return geom.Vector{}, false
		}
	}
	tree := srf.SKdNodeFrom(mesh)
	for _, p := range at {
		var more srf.SMesh
		tree.SnapToVertex(p, &more)
		for i := range more.Triangles {
			tree.AddTriangle(&more.Triangles[i])
		}
	}
	var bad srf.SEdgeList
	tree.MakeCertainEdgesInto(&bad, srf.EdgeNakedOrSelfInter, true, nil, nil, 0)
	return at[0], len(bad.Edges) == 0
}

// OverlapText says why a solid that Overlaps crosses itself, and where.
func (r Report) OverlapText() string {
	c := r.OverlapAt
	return fmt.Sprintf("its parts, put together with Assemble, run into or lie on one another, as at (%s, %s, %s) mm: "+
		"move them apart, or have them add material in place of assembling them, to make them one solid",
		cfmt.Sprintf("%.6g", c.X), cfmt.Sprintf("%.6g", c.Y), cfmt.Sprintf("%.6g", c.Z))
}
