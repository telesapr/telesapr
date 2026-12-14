package srf

import (
	"cmp"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// Two edges of a face can run beside each other nearer than their chords
// sag. A fine thread's ridge comes out of the cone its turning ends in
// foot first: between the circle where the cone meets the foot's radius
// and the foot's own edge a sliver of the foot shows, 0.013 mm wide at
// most along a chord that sags 0.016 (M30x0.5 at 0.025 mm). Where the two
// edges are cut at different places, one's chord lies further in than the
// other's here and further out there, and the faces past them, the
// ridge's flank and the cone, cross, though the trims are right and the
// curves don't meet. Cut at the same places the chords sag alike, and the
// faces keep their sides.

// besideReach is how near two edges of a face run, in chord tolerances,
// for each to be given the other's points (MatchEdgesBeside): chords
// that each sag by the tolerance are apart by it at most, and the faces
// past them cross while the gap is less than that by their slope.
const besideReach = 2

// MatchEdgesBeside gives the edges of s that run beside each other on one
// of its faces, nearer than their chords sag, points at the same places,
// where s's mesh crosses itself for want of them, and reports whether it
// did. No point the edges have is moved, and s is left as it is where
// its mesh is sound, and where the points don't make it so.
func (s *SShell) MatchEdgesBeside() bool {
	if s.BooleanFailed {
		return false
	}
	// A copy is searched and meshed: both leave grids on the surfaces, by
	// which the last bits of what is made of them later would move.
	was := s.cloneWhole()
	add := was.pointsBeside()
	if len(add) == 0 || !was.meshCrosses() {
		return false
	}
	with := s.cloneWhole()
	for h, qs := range add {
		c := with.FindCurve(h)
		c.Points = withPoints(c.Points, qs)
	}
	trial := with.cloneWhole()
	if trial.meshCrosses() {
		return false
	}
	*s = with
	return true
}

// cloneWhole is Clone with the parts of an assembly kept.
func (s *SShell) cloneWhole() SShell {
	c := s.Clone()
	c.parts = slices.Clone(s.parts)
	return c
}

// meshCrosses tells whether s's mesh at its own tolerance has naked edges
// or crosses itself. One refined where faces lie near (nearMesh) would be
// clear of the fault, and be refined anew each time the solid is drawn;
// points on the edges cure it for good.
func (s *SShell) meshCrosses() bool {
	ms, _ := s.triangulateBySurface(true)
	return !meshesClose(ms)
}

// pointBeside is a point to put in a curve's points after the at'th, t
// of the way along the chord there.
type pointBeside struct {
	at int
	t  float64
	p  geom.Vector
}

// pointsBeside are the points MatchEdgesBeside puts in, by curve: for
// each point of an edge of a face beside a chord of another of its
// edges, the point of that one nearest.
func (s *SShell) pointsBeside() map[core.HSCurve][]pointBeside {
	var out map[core.HSCurve][]pointBeside
	for i := range s.Surface {
		ss := &s.Surface[i]
		reach := besideReach * ss.Tol.ChordTolMm()
		edges := make([]edgeBeside, 0, len(ss.Trim))
		for k := range ss.Trim {
			if c := s.FindCurve(ss.Trim[k].Curve); c != nil && !(c.IsExact && c.Exact.Degree == 1) {
				edges = append(edges, newEdgeBeside(c, &ss.Trim[k]))
			}
		}
		for a := range edges {
			for b := range edges {
				if edges[a].c.H == edges[b].c.H || !edges[a].near(&edges[b], reach) {
					continue
				}
				for _, k := range edges[b].points {
					pb, ok := edges[a].beside(s, edges[b].c.Points[k].P, reach)
					if !ok {
						continue
					}
					if out == nil {
						out = map[core.HSCurve][]pointBeside{}
					}
					out[edges[a].c.H] = append(out[edges[a].c.H], pb)
				}
			}
		}
	}
	return out
}

// edgeBeside is an edge of a face: its curve, the points of it the trim
// takes, in the curve's order, and their extent.
type edgeBeside struct {
	c        *SCurve
	points   []int
	max, min geom.Vector
}

func newEdgeBeside(c *SCurve, stb *STrimBy) edgeBeside {
	e := edgeBeside{c: c, max: geom.Vector{X: veryNegative, Y: veryNegative, Z: veryNegative},
		min: geom.Vector{X: veryPositive, Y: veryPositive, Z: veryPositive}}
	walkTrim(c, stb, func(i int, edge, start bool) {
		if edge || start {
			e.points = append(e.points, i)
			c.Points[i].P.MakeMaxMin(&e.max, &e.min)
		}
	})
	slices.Sort(e.points)
	return e
}

// near tells whether the extents of e and o come within reach.
func (e *edgeBeside) near(o *edgeBeside, reach float64) bool {
	return e.min.X <= o.max.X+reach && o.min.X <= e.max.X+reach &&
		e.min.Y <= o.max.Y+reach && o.min.Y <= e.max.Y+reach &&
		e.min.Z <= o.max.Z+reach && o.min.Z <= e.max.Z+reach
}

// beside is the point to put in e's curve beside p, a point of another
// edge of the same face of sh: the curve's point nearest p, where that
// is within reach, not p itself, and not one of the ends of the chord it
// divides.
func (e *edgeBeside) beside(sh *SShell, p geom.Vector, reach float64) (pointBeside, bool) {
	for n := 1; n < len(e.points); n++ {
		k := e.points[n]
		if k != e.points[n-1]+1 {
			continue
		}
		a, b := e.c.Points[k-1].P, e.c.Points[k].P
		// The chord sags from the curve by up to reach/2 and more where a
		// long arc has all its segments, and the curve is taken within it.
		if distanceToSegment(p, a, b) > 2*reach {
			continue
		}
		ab := b.Minus(a)
		if t := p.Minus(a).Dot(ab) / ab.Dot(ab); t <= 0 || t >= 1 {
			continue
		}
		q, ok := pointOnTrimCurve(e.c, sh, sh, p)
		if !ok {
			return pointBeside{}, false
		}
		t := q.Minus(a).Dot(ab) / ab.Dot(ab)
		if t <= 0 || t >= 1 || q.Minus(p).Magnitude() > reach || q.EqualsTol(p, missTol) ||
			q.EqualsTol(a, missTol) || q.EqualsTol(b, missTol) {
			continue
		}
		if !e.c.IsExact && !(onSurface(e.c.SurfaceA(sh, sh), q) && onSurface(e.c.SurfaceB(sh, sh), q)) {
			continue
		}
		return pointBeside{at: k - 1, t: t, p: q}, true
	}
	return pointBeside{}, false
}

// withPoints is pts with add put in their places, less those that lie
// on one before.
func withPoints(pts []SCurvePt, add []pointBeside) []SCurvePt {
	slices.SortStableFunc(add, func(a, b pointBeside) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.t, b.t))
	})
	out := make([]SCurvePt, 0, len(pts)+len(add))
	for i := range pts {
		out = append(out, pts[i])
		for ; len(add) > 0 && add[0].at == i; add = add[1:] {
			if !add[0].p.EqualsTol(out[len(out)-1].P, missTol) {
				out = append(out, SCurvePt{P: add[0].p})
			}
		}
	}
	return out
}
