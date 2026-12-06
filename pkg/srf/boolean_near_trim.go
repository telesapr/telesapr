package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// A trim whose curve is not straight is held by its chords, and the trim
// BSP is made of them: a point within a chord's sag of it can be put on
// either side. Where another face's curve runs beside such a trim, inside
// the face by less than the sag (a loft side within 0.03 mm of the edge
// an earlier cut left, at a chord tolerance of 0.1 mm; the two curves'
// chords bend at different places and cross each other), the BSP put the
// curve's chords outside the face, and the face lost the curve from its
// outline. Within the band about a curved trim's chords where the BSP
// can't be trusted (curvedClearance), the side is taken from the trim's
// curve itself: its exact curve, or for a curve where two faces meet, the
// point on both nearest.

// sideNearTrim is sideByTrimCurve for the chord from a to b of a curve
// where own meets s, taken at the point on both nearest its middle.
func (s *SSurface) sideNearTrim(bsp *SBspUv, el *SEdgeList, curves, sha, shb *SShell, own *SSurface, a, b geom.Vector) BspUvClass {
	mid := a.Plus(b).ScaledBy(0.5)
	if len(el.Edges) == 0 || curvedClearance(mid, el, s.Tol.ChordTolMm()) > s.Tol.ChordTolMm() {
		return 0
	}
	sc, oc := s.Cached, own.Cached
	p := own.ClosestPointOnThisAndSurface(s, mid)
	if s.Cached != sc {
		s.Cached = sc
	}
	if own.Cached != oc {
		own.Cached = oc
	}
	return s.sideByTrimCurve(bsp, el, curves, sha, shb, p)
}

// sideByTrimCurve tells which side of s's outline p, a point on s, lies
// on, by the curve of the trim whose chords p lies within the sag of:
// BspUvInside or BspUvOutside, or 0 where p lies within LengthEps of
// that curve, or isn't within the sag of any curved trim's chord, or the
// curve can't be found. bsp is the outline's BSP (s's own, or the one a
// Boolean builds of its split trims), el its curved trims' chords in
// xyz; curves names the shell their curves are in, and sha and shb the
// operands the curves' surfaces are found in.
func (s *SSurface) sideByTrimCurve(bsp *SBspUv, el *SEdgeList, curves, sha, shb *SShell, p geom.Vector) BspUvClass {
	side, _ := s.trimCurveSide(bsp, el, curves, sha, shb, p, 0)
	return side
}

// trimCurveSide is sideByTrimCurve, and whether p lies on the trim's
// curve, within LengthEps of it; p is looked for within more than the
// sag of a trim's chord.
func (s *SSurface) trimCurveSide(bsp *SBspUv, el *SEdgeList, curves, sha, shb *SShell, p geom.Vector, more float64) (BspUvClass, bool) {
	if bsp == nil || len(el.Edges) == 0 {
		return 0, false
	}
	tol := s.Tol.ChordTolMm()
	best, bestD := -1, veryPositive
	for i := range el.Edges {
		e := &el.Edges[i]
		band := math.Max(tol, chordSag(el, i)) + more
		if d := distanceToSegment(p, e.A, e.B); d < band && d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 {
		return 0, false
	}
	e := &el.Edges[best]
	sc := curves.FindCurve(core.HSCurve{V: uint32(e.AuxA)})
	if sc == nil {
		return 0, false
	}
	q, ok := pointOnTrimCurve(sc, sha, shb, p)
	if !ok || q.Minus(p).Magnitude() > 2*math.Max(tol, chordSag(el, best))+more {
		return 0, false
	}
	if q.Minus(p).Magnitude() <= geom.LengthEps {
		return 0, true
	}
	w, ok := s.inwardOfChord(bsp, e.A, e.B)
	if !ok {
		return 0, false
	}
	switch d := p.Minus(q).Dot(w); {
	case d > geom.LengthEps:
		return BspUvInside, false
	case d < -geom.LengthEps:
		return BspUvOutside, false
	}
	return 0, true
}

// pointOnTrimCurve is the point of the curve sc nearest p: on its exact
// curve, or, for a curve of chords where two surfaces meet, the point on
// both nearest p. It fails for a curve of chords one of whose surfaces is
// gone, which the chords alone stand for.
func pointOnTrimCurve(sc *SCurve, sha, shb *SShell, p geom.Vector) (geom.Vector, bool) {
	if sc.IsExact {
		t, _ := sc.Exact.ClosestPointTo(p, true)
		return sc.Exact.PointAt(math.Max(0, math.Min(1, t))), true
	}
	a, b := sc.SurfaceA(sha, shb), sc.SurfaceB(sha, shb)
	if a == nil || b == nil {
		return geom.Vector{}, false
	}
	// Both surfaces are an operand's, which Booleans side by side share:
	// their closest-point caches are left as they were.
	ac, bc := a.Cached, b.Cached
	q := a.ClosestPointOnThisAndSurface(b, p)
	if a.Cached != ac {
		a.Cached = ac
	}
	if b.Cached != bc {
		b.Cached = bc
	}
	return q, true
}

// inwardOfChord is the unit vector in s, square to the trim's chord from
// a to b, that points to the side bsp puts inside the outline. The side
// is told in uv, a little off the middle of the chord's uv segment, which
// is what the BSP is made of: off the chord's middle in xyz, projected
// onto a curved surface, the probe can land on the far side of that
// segment, the chord lying off the surface by its sag.
func (s *SSurface) inwardOfChord(bsp *SBspUv, a, b geom.Vector) (geom.Vector, bool) {
	dir := b.Minus(a)
	if dir.Magnitude() < geom.LengthEps {
		return geom.Vector{}, false
	}
	cached := s.Cached
	defer func() {
		if s.Cached != cached {
			s.Cached = cached
		}
	}()
	var auv, buv geom.Point2d
	s.ClosestPointTo(a, &auv, true)
	s.ClosestPointTo(b, &buv, true)
	duv := buv.Minus(auv)
	if duv.Magnitude() == 0 {
		return geom.Vector{}, false
	}
	muv := auv.Plus(buv).ScaledBy(0.5)
	var tu, tv geom.Vector
	s.TangentsAt(muv.U, muv.V, &tu, &tv, true)
	perp := duv.Normal().WithMagnitude(1)
	step := tu.ScaledBy(perp.U).Plus(tv.ScaledBy(perp.V))
	if step.Magnitude() < geom.LengthEps*geom.LengthEps {
		return geom.Vector{}, false
	}
	k := math.Min(dir.Magnitude()/8, 100*geom.LengthEps) / step.Magnitude()
	switch bsp.ClassifyPoint(muv.Plus(perp.ScaledBy(k)), geom.Point2d{}, s) {
	case BspUvInside:
	case BspUvOutside:
		step = step.ScaledBy(-1)
	default:
		return geom.Vector{}, false
	}
	t := dir.WithMagnitude(1)
	w := step.Minus(t.ScaledBy(step.Dot(t)))
	if w.Magnitude() < geom.LengthEps*geom.LengthEps {
		return geom.Vector{}, false
	}
	return w.WithMagnitude(1), true
}

// splitByTrimCurve tells whether the split at p, where the chord from a
// to b of the curve c being split crosses sf, a surface of agnstA or
// agnstB, is kept though the BSP puts p outside sf by more than the
// chord tolerance: p lies within the sags of the chord and of a curved
// trim of sf, and taken onto c (refine) it lies on that trim's curve or
// inside it. A slot's end circle on a bore crosses the edge an earlier
// cut left there, a curve of chords; the circle's chord, inside the bore
// by its sag, crosses the cut's side off its face, and the BSP of the
// edge's chords put the hit further off than the tolerance. Not split
// there, the chord was classified whole, by its middle, and the end
// plane's outline stayed open by the piece across the edge.
func splitByTrimCurve(c *SCurve, a, b geom.Vector, sf *SSurface, p geom.Vector, puv geom.Point2d,
	refine func(*SSurface, *geom.Point2d), agnstA, agnstB *SShell) bool {
	el := &sf.curvedEdges
	if len(el.Edges) == 0 {
		return false
	}
	tol := sf.Tol.ChordTolMm()
	// How far the chord lies off c: the hit is that much further off the
	// curve c crosses sf's edge at.
	sag := tol
	if c.IsExact {
		mid := a.Plus(b).ScaledBy(0.5)
		t, _ := c.Exact.ClosestPointTo(mid, true)
		sag = max(sag, c.Exact.PointAt(t).Minus(mid).Magnitude())
	}
	if curvedClearance(p, el, tol) > sag+tol {
		return false
	}
	sh := shellOf(sf, agnstA, agnstB)
	if sh == nil {
		return false
	}
	refine(sf, &puv)
	// The trim's chords can sag past their estimate where its surfaces
	// meet at a grazing angle: the point is looked for a tolerance
	// further off them, which the test of lying on the curve makes safe.
	side, on := sf.trimCurveSide(sf.Bsp, el, sh, sh, sh, sf.PointAt(puv.U, puv.V), tol)
	return on || side == BspUvInside
}
