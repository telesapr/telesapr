package srf

import (
	"github.com/telesapr/telesapr/pkg/geom"
)

// loneMarch is the curve where s meets b with one end only among what
// intersectByMarching marches from: a seed left without another, or, with
// no seed, a sink where the two are not tangent. seeds and sinks are
// those.
//
// The other end is a point no edge's chord crosses the other surface at.
// Two rounds tangent to one plane, a bar's corner and that of a cutter
// flush with the bar's side, touch where the lines they leave the plane
// along cross (cornerTouches), and the curve between them ends there: each
// line lies in the plane, which the other round only touches. The curve
// lost, both rounds' trims stayed open along it.
//
// A march that goes by without reaching such a point is no curve found,
// and is dropped, as is one along a line the two only touch in
// (marchCrosses): a shoulder's round running into a cone has such points
// all along the circle it ends in.
func (s *SSurface) loneMarch(b *SSurface, seeds []SPoint, sinks []geom.Vector, agnstA, agnstB *SShell) ([]SCurvePt, bool) {
	var start SPoint
	switch {
	case len(seeds) == 1 && len(sinks) == 0:
		start = seeds[0]
	case len(seeds) == 0 && len(sinks) == 1 && !s.tangentAt(b, sinks[0]):
		start.P = sinks[0]
	default:
		return nil, false
	}
	to := s.cornerTouches(b, agnstA, agnstB)
	if len(to) == 0 {
		return nil, false
	}
	for _, back := range []bool{false, true} {
		pts, reached := s.marchFrom(b, start.P, start.AuxV, nil, to, back)
		if reached && marchOnBothPatches(s, b, pts, s.Tol.ChordTolMm()) && s.marchCrosses(b, pts) {
			return pts, true
		}
	}
	return nil, false
}

// cornerTouches are the points where an edge of s's trim, a surface of
// agnstA, crosses one of b's, of agnstB, and s and b are tangent. Only
// edges with an exact form are looked at: such a point is where two
// rounds leave the plane both are tangent to, along a line each.
func (s *SSurface) cornerTouches(b *SSurface, agnstA, agnstB *SShell) []geom.Vector {
	tol := s.Tol.ChordTolMm()
	type chord struct {
		of   *SBezier
		p, d geom.Vector
	}
	// The chords of sf's edges that reach the other surface's box.
	chordsOf := func(sf, other *SSurface, sh *SShell) []chord {
		var out []chord
		for _, t := range sf.Trim {
			c := sh.FindCurve(t.Curve)
			if c == nil || !c.IsExact {
				continue
			}
			for k := 1; k < len(c.Points); k++ {
				p, q := c.Points[k-1].P, c.Points[k].P
				if !other.LineEntirelyOutsideBbox(p, q, true) {
					out = append(out, chord{&c.Exact, p, q.Minus(p)})
				}
			}
		}
		return out
	}
	var out []geom.Vector
	onB := chordsOf(b, s, agnstB)
	for _, ca := range chordsOf(s, b, agnstA) {
		for _, cb := range onB {
			ta, tb := geom.ClosestPointBetweenLines(ca.p, ca.d, cb.p, cb.d)
			p := ca.p.Plus(ca.d.ScaledBy(max(0, min(1, ta))))
			q := cb.p.Plus(cb.d.ScaledBy(max(0, min(1, tb))))
			// Each chord sags from its curve by the chord tolerance.
			if p.Minus(q).Magnitude() > 2*tol {
				continue
			}
			x, ok := curvesCross(ca.of, cb.of, p, minCrossing)
			if !ok || x.Minus(p).Magnitude() > 4*tol || !s.tangentAt(b, x) ||
				offPatch(s, x, geom.LengthEps) || offPatch(b, x, geom.LengthEps) {
				continue
			}
			out = unionTouch(out, []geom.Vector{x})
		}
	}
	return out
}
