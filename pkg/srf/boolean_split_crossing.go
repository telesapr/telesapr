package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// An exact curve split where it meets a surface tangent to it there
// is refined onto that surface poorly: the curve touches the surface
// rather than crossing it, and the root is a double one. Where a
// cylinder cuts a fillet's foot, its arc in the face's plane meets the
// fillet, tangent to that plane along the foot, exactly at the foot:
// refined, the split stood 2.8e-4 off the foot's own split there (more
// than the chord tolerance), and the cut cylinder's trim did not close
// (fillet_past_side_curved.go in pkg/topo). The split lies where the
// curve crosses an exact trim curve of that surface, which two curves
// crossing find well.

// grazeReach is how far, in chord tolerances, the split of a curve
// grazing a surface may stand from where it crosses the surface's trim.
const grazeReach = 10

// minCrossing is the least sine of the angle at which the curve and the
// trim must cross for their crossing to stand for the split. A foot
// that only just reaches a flat side crosses the side's line at a
// hundredth of a radian or less, at two points close together, where
// the split refined as ever is the better (TestFilletRodJustPastSides).
const minCrossing = 0.1

// minStripCrossing is minCrossing where a strip lying on the other shell's
// face is looked for (retryStrips): a round flush with a strip's side runs
// out over its other side at a hundredth of a radian or two.
const minStripCrossing = 1e-3

// splitWhereGrazing is p, where MakeCopySplitAgainst refined the split
// of curve c against sf (at uv), or where c crosses an exact trim of sf
// within grazeReach chord tolerances of p, where c is exact and runs
// along sf at p. Elsewhere, and where that crossing lies within
// LengthEps of p, p is as it was.
func splitWhereGrazing(c *SCurve, sf *SSurface, uv geom.Point2d, p geom.Vector, tol Tolerance, shells ...*SShell) geom.Vector {
	if !c.IsExact || !grazes(&c.Exact, sf, uv, p) {
		return p
	}
	sh := shellOf(sf, shells...)
	if sh == nil {
		return p
	}
	least := minCrossing
	if sh.thinStrips {
		least = minStripCrossing
	}
	if q, ok := trimCrossing(&c.Exact, sf, sh, p, grazeReach*tol.ChordTolMm(), least); ok && !q.Equals(p) {
		return q
	}
	return p
}

// grazes reports whether the exact curve c runs along the surface sf at
// p, sf's point at uv: tangent to it there, within a hundredth.
func grazes(c *SBezier, sf *SSurface, uv geom.Point2d, p geom.Vector) bool {
	t, _ := c.ClosestPointTo(p, false)
	d := c.TangentAt(t)
	n := sf.NormalAt(uv.U, uv.V)
	if d.Magnitude() == 0 || n.Magnitude() == 0 {
		return false
	}
	return math.Abs(d.WithMagnitude(1).Dot(n.WithMagnitude(1))) < 0.01
}

// trimCrossing is where the exact curve c crosses an exact trim curve
// of sf, sh's surface, nearest p and within reach of it, and whether it
// crosses one there, at an angle whose sine is least or more.
func trimCrossing(c *SBezier, sf *SSurface, sh *SShell, p geom.Vector, reach, least float64) (geom.Vector, bool) {
	best, found := p, false
	for i := range sh.Curve {
		sc := &sh.Curve[i]
		if !sc.IsExact || (sc.SurfA != sf.H && sc.SurfB != sf.H) {
			continue
		}
		q, ok := curvesCross(c, &sc.Exact, p, least)
		if d := q.Minus(p).Magnitude(); ok && d < reach {
			best, reach, found = q, d, true
		}
	}
	return best, found
}

// curvesCross is where the curves a and b cross, found from near p by
// Newton's method on their tangent lines, and whether they do: not
// where they run along each other, at an angle of a sine under least, or
// pass apart.
func curvesCross(a, b *SBezier, p geom.Vector, least float64) (geom.Vector, bool) {
	ta, _ := a.ClosestPointTo(p, false)
	tb, _ := b.ClosestPointTo(p, false)
	for range 30 {
		pa, pb := a.PointAt(ta), b.PointAt(tb)
		if pa.Minus(pb).Magnitude() < lengthEps/1000 {
			break
		}
		da, db := a.TangentAt(ta), b.TangentAt(tb)
		if da.Cross(db).Magnitude() < least*da.Magnitude()*db.Magnitude() {
			return p, false
		}
		sa, sb := geom.ClosestPointBetweenLines(pa, da, pb, db)
		ta = math.Min(math.Max(ta+sa, 0), 1)
		tb = math.Min(math.Max(tb+sb, 0), 1)
	}
	pa, pb := a.PointAt(ta), b.PointAt(tb)
	if pa.Minus(pb).Magnitude() > lengthEps/10 {
		return p, false
	}
	return pa, true
}

// missTol is the least distance from an exact curve at which a split
// refined onto the surface the curve's chord crossed is taken to be
// off the curve.
const missTol = 100 * geom.LengthEps

// missesCurve reports whether p, a split of the exact curve c refined
// onto the surface its chord crossed, lies off c by more than the chord
// tol (and missTol): the chord crossed the surface where the
// curve does not, as a long arc's chords, sagging past the chord
// tolerance where the curve has all its segments, dip into a cone whose
// circle in the arc's plane lies just inside it (TestBooleanTouchingRingSweep).
// Refined onto a surface it does not meet, the split stands where the
// two come closest; split there, the curve gets a vertex off itself, the
// marcher a seed there, and the faces' trims a crossing that is none.
func missesCurve(c *SCurve, p geom.Vector, tol float64) bool {
	if !c.IsExact {
		return false
	}
	t, _ := c.Exact.ClosestPointTo(p, true)
	t = math.Max(0, math.Min(1, t))
	return c.Exact.PointAt(t).Minus(p).Magnitude() > math.Max(missTol, tol)
}

// crossingOnChord is where the curve c, between sA and sB, crosses srf
// between a and b, the ends of one of its chords, and whether it does: p
// is the chord's hit on srf, refined onto srf and c.
//
// Where c runs beside srf nearer than its chord sags, the hit is not c's
// crossing. A fine thread's crest runs beside the chamfer's cone for a
// quarter of a turn, climbing 0.19 mm in it, and where it passes the
// rod's edge by 0.004 mm its chords sag 0.013: a chord crosses the cone
// twice where the crest does not at all, or near where the crest does a
// second time. Refined, such a hit lies off the curve, or past the
// chord's end, on the crossing the next chord has too, a thousandth of a
// millimetre from where that one finds it. Taken for crossings, the two
// gave the cone's cut two seeds where it has one, or one it has not; the
// march stopped at the wrong one, and the cut was left open, however the
// thread was started (M30x0.75 over 10 mm). So such a hit is held to the
// curve: bisected along it where the chord's ends lie on either side of
// srf, and none where they lie on one.
func (c *SCurve) crossingOnChord(srf, sA, sB *SSurface, a, b, p geom.Vector) (geom.Vector, bool) {
	on := func(q geom.Vector) bool {
		if c.IsExact {
			return !missesCurve(c, q, 0)
		}
		return onSurface(sA, q) && onSurface(sB, q)
	}
	d := b.Minus(a)
	slop := splitEndTol * d.Magnitude()
	if p.Minus(a).Dot(d) >= -slop && p.Minus(b).Dot(d) <= slop && on(p) {
		return p, true
	}
	var q geom.Vector
	var ok bool
	switch {
	case c.IsExact:
		ta, tb := c.chordSpan(c.chordEnd(a), c.chordEnd(b))
		q, ok = srf.bisectCrossing(func(t float64) geom.Vector { return c.Exact.PointAt(ta + t*(tb-ta)) }, d.Magnitude())
	case sA != nil && sB != nil:
		var u, v float64
		if u, v, ok = srf.crossingAlongTrim(sA, sB, a, b); ok {
			q = srf.PointAt(u, v)
		}
	default:
		// One of its surfaces dropped by an earlier Boolean, c is known by
		// its chords alone.
		return p, true
	}
	if !ok || offPatch(srf, q, geom.LengthEps) || !on(q) {
		return p, false
	}
	return q, true
}

// missDepth is how many times halveMissed halves a segment of a curve
// whose chord crosses a surface the curve does not meet.
const missDepth = 6

// halveMissed puts a point of the curve c, between sA and sB, in between
// pts[k-1] and pts[k], whose chord crosses a surface c does not cross
// there (crossingOnChord), and
// gives the points and the depths of their segments (depth, nil for all
// 0 at first), or false where that segment was halved missDepth times
// or its ends are not on c. An exact curve is cut into no more than the
// tolerance's segment limit, so a long arc's chords sag past the chord
// tolerance: a ring's inner circle of radius 8 in quarters sags 0.0024,
// and a cone's hole whose circle in the ring's bottom lies 0.001 inside
// it crossed its chords, which put the hole's circle inside the ring's
// face and the two meshes through each other (TestBooleanTouchingRingSweep).
// Followed more closely there, the ring's chords keep to its side.
func halveMissed(c *SCurve, sA, sB *SSurface, pts []SCurvePt, depth []int, k int) ([]SCurvePt, []int, bool) {
	if depth == nil {
		// The first put in: pts are still the curve's own, which an
		// insertion in place would overwrite.
		pts = slices.Clone(pts)
		depth = make([]int, len(pts))
	}
	if depth[k] >= missDepth {
		return pts, depth, false
	}
	a, b := pts[k-1].P, pts[k].P
	if !c.IsExact {
		mid, ok := c.midpointOn(sA, sB, a, b)
		if !ok {
			return pts, depth, false
		}
		d := depth[k] + 1
		depth[k] = d
		return slices.Insert(pts, k, SCurvePt{P: mid}), slices.Insert(depth, k, d), true
	}
	ta, tb := c.chordSpan(c.chordEnd(a), c.chordEnd(b))
	if !c.Exact.PointAt(ta).EqualsTol(a, missTol) || !c.Exact.PointAt(tb).EqualsTol(b, missTol) {
		return pts, depth, false
	}
	m := SCurvePt{P: c.Exact.PointAt((ta + tb) / 2)}
	d := depth[k] + 1
	depth[k] = d
	return slices.Insert(pts, k, m), slices.Insert(depth, k, d), true
}
