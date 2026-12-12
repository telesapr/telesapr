package topo

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Two blocks united side by side keep a vertex in the middle of each
// edge they share, with nothing ending there but the edge's own two
// pieces. No corner of step 10's takes such a vertex, and a piece
// shorter than a fillet leaves no room for the fillet's end: where an
// edit of the edges as they are fails, the pieces are joined and it is
// made again (filletPicksJoined). Only then, so that a solid the edit
// takes as it is comes out as it did.

// filletPicksJoined is filletPicksChecked on sh with the pieces of its
// edges joined, and whether there were any to join; sh is changed only
// where the fillet or chamfer was made.
func filletPicksJoined(sh *srf.SShell, picks []FilletPick, r float64, origin uint32, flat bool) (made float64, joined bool, err error) {
	cp := sh.Clone()
	before, err := Build(&cp)
	if err != nil || !joinPieces(&cp, before) {
		return r, false, err
	}
	after, err := Build(&cp)
	if err != nil {
		return r, false, err
	}
	made, err = filletPicksChecked(&cp, joinedPicks(before, after, picks), r, origin, flat)
	if err == nil {
		*sh = cp
	}
	return made, true, err
}

// joinedPicks are picks, made on before, on after, whose edges are
// before's with their pieces joined: a pick of a piece is one of all of
// the edge.
func joinedPicks(before, after *Topology, picks []FilletPick) []FilletPick {
	out := slices.Clone(picks)
	for i := range out {
		p := &out[i]
		if p.Arc {
			continue
		}
		if _, err := before.wholeEdge(p.A, p.B); err != nil {
			continue
		}
		e := after.edgeAtPoint(p.A.Plus(p.B).ScaledBy(0.5))
		if e < 0 {
			continue
		}
		a, b := after.Vertices[after.Edges[e].V[0]].P, after.Vertices[after.Edges[e].V[1]].P
		if b.Minus(a).Dot(p.B.Minus(p.A)) < 0 {
			a, b = b, a
		}
		if b.Minus(a).Magnitude() > p.B.Minus(p.A).Magnitude() {
			p.A, p.B = a, b
		}
	}
	return out
}

// edgeRun is a run of straight edges of a solid, end to end between two
// faces, that joinPieces makes one.
type edgeRun struct {
	edges    []int
	from, to geom.Vector
}

// joinPieces makes one edge of each run of straight edges of sh between
// the same two flat faces whose inner vertices no other edge reaches,
// and reports whether it found any. The shell's topology is to be built
// again after it.
func joinPieces(sh *srf.SShell, t *Topology) bool {
	// The trims that go, by surface, and those that come.
	drop := map[core.HSSurface]map[int]bool{}
	add := map[core.HSSurface][]srf.STrimBy{}
	next := newCurveHandle(sh)
	joined := false
	for _, run := range t.edgeRuns() {
		c, trims, gone, ok := t.joinRun(run, next)
		if !ok {
			continue
		}
		joined = true
		next.V++
		sh.Curve = append(sh.Curve, c)
		for h, tb := range trims {
			add[h] = append(add[h], tb)
			if drop[h] == nil {
				drop[h] = map[int]bool{}
			}
			for _, ti := range gone[h] {
				drop[h][ti] = true
			}
		}
	}
	if !joined {
		return false
	}
	for si := range sh.Surface {
		s := &sh.Surface[si]
		if len(add[s.H]) == 0 {
			continue
		}
		var kept []srf.STrimBy
		for ti, tb := range s.Trim {
			if !drop[s.H][ti] {
				kept = append(kept, tb)
			}
		}
		kept = append(kept, add[s.H]...)
		s.Trim = kept
		forget(s)
	}
	dropUnusedCurves(sh)
	return true
}

// edgeRuns are the runs of two edges or more joinPieces joins, in the
// order of their first edges.
func (t *Topology) edgeRuns() []edgeRun {
	var out []edgeRun
	seen := make([]bool, len(t.Edges))
	for e := range t.Edges {
		if seen[e] {
			continue
		}
		seen[e] = true
		run := []int{e}
		// on walks from e's end v, and is the vertex it stops at.
		on := func(v int, put func(x int)) int {
			for cur := e; ; {
				x := t.onlyOn(cur, v)
				if x < 0 || seen[x] {
					return v
				}
				seen[x] = true
				put(x)
				cur, v = x, t.Edges[x].V[0]+t.Edges[x].V[1]-v
			}
		}
		from := on(t.Edges[e].V[0], func(x int) { run = slices.Insert(run, 0, x) })
		to := on(t.Edges[e].V[1], func(x int) { run = append(run, x) })
		if len(run) > 1 {
			out = append(out, edgeRun{edges: run, from: t.Vertices[from].P, to: t.Vertices[to].P})
		}
	}
	return out
}

// onlyOn is the edge that goes straight on from e at vertex v between
// the same two flat faces, where no other edge ends; else -1.
func (t *Topology) onlyOn(e, v int) int {
	es := t.Vertices[v].Edges
	if len(es) != 2 || es[0] == es[1] {
		return -1
	}
	x := es[0] + es[1] - e
	if !t.Straight(e) || !t.Straight(x) || len(t.Edges[e].CoEdges) != 2 || len(t.Edges[x].CoEdges) != 2 {
		return -1
	}
	fe, fx := t.EdgeFaces(e), t.EdgeFaces(x)
	if fe[0] == fe[1] || fe != fx && fe != [2]int{fx[1], fx[0]} {
		return -1
	}
	for _, f := range fe {
		if f < 0 {
			return -1
		}
		if _, ok := t.planarNormal(f); !ok {
			return -1
		}
	}
	p := t.Vertices[v].P
	far := func(y int) geom.Vector { return t.Vertices[t.Edges[y].V[0]+t.Edges[y].V[1]-v].P }
	a, b := far(e), far(x)
	ab := b.Minus(a)
	s := p.Minus(a).Dot(ab) / ab.MagSquared()
	if math.IsNaN(s) || s <= 0 || s >= 1 || p.Minus(a.Plus(ab.ScaledBy(s))).Magnitude() > geom.LengthEps {
		return -1
	}
	return x
}

// joinRun is the curve with handle h that run becomes, with the trim
// along it of each of its two surfaces and the trims that go. It is
// false where a trim runs on past the run, as one may whose other side
// another vertex splits: such edges stay in pieces.
func (t *Topology) joinRun(run edgeRun, h core.HSCurve) (c srf.SCurve, trims map[core.HSSurface]srf.STrimBy, gone map[core.HSSurface][]int, ok bool) {
	in := map[int]bool{}
	for _, e := range run.edges {
		in[e] = true
	}
	trims, gone = map[core.HSSurface]srf.STrimBy{}, map[core.HSSurface][]int{}
	first := t.Edges[run.edges[0]]
	for _, ce := range first.CoEdges {
		f := t.Loops[t.CoEdges[ce].Loop].Face
		sh := t.CoEdges[ce].Surface
		if _, twice := trims[sh]; twice {
			return c, nil, nil, false
		}
		var ti []int
		for _, e := range run.edges {
			for _, x := range t.Edges[e].CoEdges {
				if l := t.CoEdges[x].Loop; l >= 0 && t.Loops[l].Face == f {
					ti = append(ti, t.CoEdges[x].Trim)
				}
			}
		}
		for x := range t.CoEdges {
			if cx := &t.CoEdges[x]; cx.Surface == sh && slices.Contains(ti, cx.Trim) && !in[cx.Edge] {
				return c, nil, nil, false
			}
		}
		gone[sh] = ti
		// The loop runs along the run where it leaves the run's first
		// edge towards its end.
		tb := srf.STrimBy{Curve: h, StartP: run.from, FinishP: run.to, Start: 0, Finish: 1}
		if !t.Vertices[t.Start(ce)].P.Equals(run.from) {
			tb.StartP, tb.FinishP, tb.Backwards = run.to, run.from, true
		}
		trims[sh] = tb
	}
	if len(trims) != 2 {
		return c, nil, nil, false
	}
	line := srf.SBezierFrom2(run.from, run.to)
	c = srf.SCurve{H: h, Exact: line, IsExact: true, Deg: 1,
		SurfA: t.CoEdges[first.CoEdges[0]].Surface, SurfB: t.CoEdges[first.CoEdges[1]].Surface,
		Points: []srf.SCurvePt{{Vertex: true, P: run.from}, {Vertex: true, P: run.to}}}
	return c, trims, gone, true
}
