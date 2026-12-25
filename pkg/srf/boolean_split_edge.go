package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// grazingCross is the sine of the angle under which a curve crosses into
// the face beside its own too flat for the crossing to be found: at 3e-4
// it wasn't, at 1e-3 it was.
const grazingCross = 1e-3

// edgeVertex is a vertex an operand's edge was given between its ends when
// it was split against the other operand: dir is the edge's direction
// there, and n the normal of the face across it.
type edgeVertex struct{ p, dir, n geom.Vector }

// edgeVerts are the vertices of the edges of each face of the operands
// (edgeVertices), the first operand's and the second's.
type edgeVerts [2]map[core.HSSurface][]edgeVertex

// splitAtEdges puts into c, the exact curve where sA of the first operand
// meets sB of the second, the vertices of the two faces' own edges where c
// leaves the face for one beside it that is nearly tangent to c. An edge
// has a vertex where it crosses the other operand's face, and the curve
// crosses it there. The curve is split by its chords against the faces
// beside, and at such an angle no crossing is found: a cutter's flat side
// going over into a round drawn a hair off tangent meets a cylinder in a
// line as long as the cylinder, which ran on over the side's end whole.
// The edge stopped at a point the line hadn't, and both faces' trims
// stayed open there.
//
// Anywhere else the split is found, or there is none to make: a curve
// running along an edge, as where flat faces of the two lie in one plane,
// must have the edge's points and no others.
func (c *SCurve) splitAtEdges(verts edgeVerts, sA, sB *SSurface) {
	for _, v := range verts[0][sA.H] {
		c.splitAtEdge(v, sA)
	}
	for _, v := range verts[1][sB.H] {
		c.splitAtEdge(v, sB)
	}
}

// splitAtEdge puts v, a vertex of an edge of sf, into c, a curve on sf, if
// c crosses the edge there into a face nearly tangent to c. Points nearer
// than fuseVertices joins are one.
func (c *SCurve) splitAtEdge(v edgeVertex, sf *SSurface) {
	tol := sf.Tol.ChordTolMm()
	at, near := 0, tol
	for k, q := range c.Points {
		if q.P.EqualsTol(v.p, tol*fuseVertexTol) {
			return
		}
		if k == 0 {
			continue
		}
		if d := distanceToSegment(v.p, c.Points[k-1].P, q.P); d < near {
			at, near = k, d
		}
	}
	if at == 0 {
		return
	}
	t, _ := c.Exact.ClosestPointTo(v.p, true)
	if t <= 0 || t >= 1 || !c.Exact.PointAt(t).Equals(v.p) {
		return
	}
	dir := c.Exact.TangentAt(t).WithMagnitude(1)
	if math.Abs(dir.Dot(v.n)) > grazingCross || dir.Cross(v.dir).Magnitude() < grazingCross {
		return
	}
	c.Points = slices.Insert(c.Points, at, SCurvePt{P: v.p, Vertex: true})
}

// edgeVertices are the vertices that the edges of each face of sh, an
// operand, were given between their ends when they were split into s.
func (s *SShell) edgeVertices(sh *SShell) map[core.HSSurface][]edgeVertex {
	verts := map[core.HSSurface][]edgeVertex{}
	for i := range sh.Curve {
		own := &sh.Curve[i]
		c := s.FindCurve(own.NewH)
		fa, fb := sh.FindSurface(own.SurfA), sh.FindSurface(own.SurfB)
		if c == nil || !c.IsExact || len(c.Points) < 3 || fa == nil || fb == nil || fa == fb {
			continue
		}
		for _, p := range c.Points[1 : len(c.Points)-1] {
			if !p.Vertex {
				continue
			}
			t, _ := c.Exact.ClosestPointTo(p.P, true)
			dir := c.Exact.TangentAt(t).WithMagnitude(1)
			for _, f := range [2][2]*SSurface{{fa, fb}, {fb, fa}} {
				var uv geom.Point2d
				// The next projection onto the face starts where it
				// would have.
				cached := f[1].Cached
				f[1].ClosestPointTo(p.P, &uv, true)
				f[1].Cached = cached
				verts[f[0].H] = append(verts[f[0].H], edgeVertex{p.P, dir, f[1].NormalAtUv(uv).WithMagnitude(1)})
			}
		}
	}
	return verts
}
