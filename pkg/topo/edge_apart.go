package topo

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// Two pieces of trims between the same two vertices are one edge if they lie
// within a hundredth of its length of each other (edgeTol), since the two
// faces of an edge may be trimmed by curves of their own, each cut into
// chords at the tolerance. Two edges can lie nearer than that: a disc
// 0.0005 mm wider than a block, joined with it, stands out of the block's
// side in a lens 0.14 mm wide, and its flat end is bounded there by the
// circle and by the line across the side. Taken for one, the two edges had
// four faces.

// curveRun is a stretch of a curve from one vertex to another.
type curveRun struct {
	curve core.HSCurve
	ends  edgeKey
}

// ownEdge tells whether the runs x and y, between the same two vertices and
// near each other, are two edges: each curve trims two faces there, uses
// saying how many, and the exact curves part between the vertices.
func (t *Topology) ownEdge(x, y curveRun, uses map[curveRun]int) bool {
	return x.curve != y.curve && uses[x] > 1 && uses[y] > 1 &&
		(t.curvesPart(x, y) || t.curvesPart(y, x))
}

// curvesPart tells whether the exact curve of x is off that of y by more than
// LengthEps half way between x's ends.
func (t *Topology) curvesPart(x, y curveRun) bool {
	cx, cy := t.shell.FindCurve(x.curve), t.shell.FindCurve(y.curve)
	if cx == nil || cy == nil || !cx.IsExact || !cy.IsExact {
		return false
	}
	mid := t.Vertices[x.ends.a].P.Plus(t.Vertices[x.ends.b].P).ScaledBy(0.5)
	u, _ := cx.Exact.ClosestPointTo(mid, true)
	p := cx.Exact.PointAt(u)
	v, _ := cy.Exact.ClosestPointTo(p, true)
	return cy.Exact.PointAt(v).Minus(p).Magnitude() > geom.LengthEps
}

// offLine tells whether curve is a straight line and p is off it by more than
// LengthEps, as the top of a lens a few LengthEps deep is off the line across
// it. Only a line is asked: a curve carried along a helix, or found by
// marching, may miss by more than that a vertex that is its own. And only for
// a vertex the trim's own points pass by too: where vertices nearer each other
// than chords keep apart were made one, as at the ends of a strip of a round
// 0.02 mm wide, a line's trims bend to the vertex, off the line.
func (t *Topology) offLine(p geom.Vector, curve core.HSCurve) bool {
	c := t.shell.FindCurve(curve)
	if c == nil || !c.IsExact || c.Exact.Degree != 1 {
		return false
	}
	a := c.Exact.Ctrl[0]
	return p.DistanceToLine(a, c.Exact.Ctrl[1].Minus(a)) > geom.LengthEps
}
