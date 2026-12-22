package topo

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A straight edge of a solid may come in pieces: two blocks united side
// by side keep a vertex in the middle of the edges they share, where
// the faces on both sides go straight on. A chamfer or a fillet of one
// piece is one of all of them, as a person sees one edge. The local
// edit goes on through such a vertex by itself (filletPicksWith); what
// cuts an edge from end to end, as a chamfer's wedge, asks for the run.

// StraightRun is the line the edge from a to b is a piece of, from end
// to end, as a runs to b: that edge and those that go straight on from
// it between flat faces that go on too. A segment that is no whole edge,
// or whose faces are not flat, is its own run.
func (t *Topology) StraightRun(a, b geom.Vector) (geom.Vector, geom.Vector) {
	e := t.edgeAtPoint(a.Plus(b).ScaledBy(0.5))
	if e < 0 || !t.joins(e, a, b) {
		return a, b
	}
	va, vb := t.runEnds(e)
	p, q := t.Vertices[va].P, t.Vertices[vb].P
	if q.Minus(p).Dot(b.Minus(a)) < 0 {
		p, q = q, p
	}
	return p, q
}

// joins reports whether edge e runs from a to b, or from b to a.
func (t *Topology) joins(e int, a, b geom.Vector) bool {
	v := t.Edges[e].V
	p, q := t.Vertices[v[0]].P, t.Vertices[v[1]].P
	return p.Equals(a) && q.Equals(b) || p.Equals(b) && q.Equals(a)
}

// runEnds are the vertices where the run of straight edge e ends; e's
// own where it doesn't lie between flat faces.
func (t *Topology) runEnds(e int) (from, to int) {
	from, to = t.Edges[e].V[0], t.Edges[e].V[1]
	if !t.Straight(e) {
		return from, to
	}
	// The sections of the pieces are compared at distance 1: any will do.
	start, err := t.filletEdgeOf(e, 1, true)
	if err != nil {
		return from, to
	}
	on := func(v int) int {
		cur := start
		for range t.Edges {
			nx, ok := t.straightOn(&cur, v)
			if !ok {
				break
			}
			if v = nx.v[0] + nx.v[1] - v; nx.e == e {
				break
			}
			cur = nx
		}
		return v
	}
	return on(from), on(to)
}

// straightOn is the straight edge that goes on from fe at vertex v
// between the same planes.
func (t *Topology) straightOn(fe *filletEdge, v int) (filletEdge, bool) {
	for _, x := range t.Vertices[v].Edges {
		if x == fe.e || !t.Straight(x) {
			continue
		}
		if nx, err := t.filletEdgeOf(x, 1, true); err == nil && t.smoothJoin(fe, &nx, v) {
			return nx, true
		}
	}
	return filletEdge{}, false
}

// CurvesOn reports whether an edge along the segment from a to b goes on
// smoothly round a rounded corner, at either end of the segment or
// within it: a line drawn before the corner was rounded runs on past it.
func (t *Topology) CurvesOn(a, b geom.Vector) bool {
	dir := b.Minus(a).WithMagnitude(1)
	length := b.Minus(a).Magnitude()
	for i := range t.Vertices {
		p := t.Vertices[i].P
		at := p.Minus(a).Dot(dir)
		if at < -geom.LengthEps || at > length+geom.LengthEps || !p.Equals(a.Plus(dir.ScaledBy(at))) {
			continue
		}
		for _, e := range t.Vertices[i].Edges {
			if !t.Straight(e) && t.leavesAlong(e, p, dir) {
				return true
			}
		}
	}
	return false
}

// leavesAlong reports whether the curved edge e leaves its end p along
// dir or against it.
func (t *Topology) leavesAlong(e int, p, dir geom.Vector) bool {
	c, ok := t.EdgeCurve(e)
	if !ok {
		return false
	}
	for _, at := range []float64{0, 1} {
		if c.PointAt(at).Equals(p) && math.Abs(c.TangentAt(at).WithMagnitude(1).Dot(dir)) > 1-1e-6 {
			return true
		}
	}
	return false
}

// EdgeWithin is the straight edge, from end to end of its run, that lies
// within the segment from a to b, at its middle; false when there is
// none, or it runs on past the segment.
func (t *Topology) EdgeWithin(a, b geom.Vector) (geom.Vector, geom.Vector, bool) {
	e := t.edgeAtPoint(a.Plus(b).ScaledBy(0.5))
	if e < 0 || !t.Straight(e) {
		return a, b, false
	}
	v := t.Edges[e].V
	p, q := t.StraightRun(t.Vertices[v[0]].P, t.Vertices[v[1]].P)
	dir := b.Minus(a).WithMagnitude(1)
	if q.Minus(p).Dot(dir) < 0 {
		p, q = q, p
	}
	from, to := p.Minus(a).Dot(dir), q.Minus(a).Dot(dir)
	if from < -geom.LengthEps || to > b.Minus(a).Magnitude()+geom.LengthEps ||
		!p.Equals(a.Plus(dir.ScaledBy(from))) || !q.Equals(a.Plus(dir.ScaledBy(to))) {
		return a, b, false
	}
	return p, q, true
}
