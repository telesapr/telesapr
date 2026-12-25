package srf

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// marchedAlongEdges cuts sc, a curve marched where s of the first operand
// meets b of the second and split against both, where it runs along an
// operand's own marched edge from one vertex of it to another, and gives the
// pieces in order: one along an edge has the edge's points, and keeps them
// through the thinning (followThinned). What piecesAlongEdges is for exact
// curves: a cut as deep as an earlier one beside it, in a cone, has its
// floor in the other's plane, and both floors meet the cone in one curve
// where they overlap. The edge has had its points since the earlier cut, and
// the new curve, marched from elsewhere, had others: the cone kept the one,
// the floor the other, and between them the solid was open.
func (s *SSurface) marchedAlongEdges(b *SSurface, sc SCurve, into *curveSink) []SCurve {
	if into.shell == nil {
		return []SCurve{sc}
	}
	var edges []*SCurve
	for i := range into.shell.Curve {
		if c := &into.shell.Curve[i]; !c.IsExact && len(c.Points) >= 2 && c.edgeOf(s, b) {
			edges = append(edges, c)
		}
	}
	var out []SCurve
	piece := func(pts []SCurvePt, edge core.HSCurve) {
		pc := sc
		pc.Points, pc.follows = pts, edge
		out = append(out, pc)
	}
	// The points from first up to at are in no piece yet.
	first, at := 0, 0
	for k := 1; len(edges) > 0 && k < len(sc.Points); k++ {
		if !sc.Points[k].Vertex && k < len(sc.Points)-1 {
			continue
		}
		if run, edge := s.edgeRun(b, edges, sc.Points[at:k+1]); run != nil {
			if first < at {
				piece(slices.Clone(sc.Points[first:at+1]), core.HSCurve{})
			}
			piece(run, edge)
			first = k
		}
		at = k
	}
	if out == nil {
		return []SCurve{sc}
	}
	if first < len(sc.Points)-1 {
		piece(slices.Clone(sc.Points[first:]), core.HSCurve{})
	}
	return out
}

// edgeRun is the stretch of one of edges that pts, a stretch between two
// vertices of a curve marched where s meets b, runs along, and that edge;
// nil where it runs along none.
func (s *SSurface) edgeRun(b *SSurface, edges []*SCurve, pts []SCurvePt) ([]SCurvePt, core.HSCurve) {
	mid := pts[len(pts)/2].P
	if len(pts) == 2 {
		mid = pts[0].P.Plus(pts[1].P).ScaledBy(0.5)
	}
	reach := 2 * s.Tol.ChordTolMm()
	for _, c := range edges {
		run := c.vertexRun(pts[0].P, pts[len(pts)-1].P)
		if run == nil || slices.ContainsFunc(run, func(q SCurvePt) bool { return !onSurface(s, q.P) || !onSurface(b, q.P) }) {
			continue
		}
		// Two arcs of one circle share both ends.
		for k := 1; k < len(run); k++ {
			if distanceToSegment(mid, run[k-1].P, run[k].P) <= reach {
				return run, c.H
			}
		}
	}
	return nil, core.HSCurve{}
}

// vertexRun is a copy of c's points between its vertices at p and q, in c's
// order; nil where c has no such vertices.
func (c *SCurve) vertexRun(p, q geom.Vector) []SCurvePt {
	at := func(p geom.Vector) int {
		return slices.IndexFunc(c.Points, func(o SCurvePt) bool { return o.Vertex && o.P.EqualsTol(p, splitEndTol) })
	}
	i, j := at(p), at(q)
	if i > j {
		i, j = j, i
	}
	if i < 0 || i == j {
		return nil
	}
	return slices.Clone(c.Points[i : j+1])
}
