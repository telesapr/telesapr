package srf

import "github.com/telesapr/telesapr/pkg/geom"

// Where a curve crosses a surface, its chord's hit on the surface is
// refined onto the point on the curve, taking the surfaces for planes
// (PointOnSurfaces). Where the curve crosses the surface at a grazing
// angle and crosses it again just past the chord's end (a cutter's side
// across the edge a bore left, the cutter's circle crossing the bore's
// at under 2.5°, its top a hair under the bore's), the chord's hit, off
// the curve by the chord's sag, can lie nearer the far crossing than
// the near one in the Newton step's eyes: the refinement went there,
// past the chord's end and off the patch, and the crossing was lost. A
// seed of the curve where the patches meet was dropped, so the curve
// was not marched; the trim it crosses was not split; the cutter's and
// the bore's lines along their shared direction were not made; each
// left an outline open (TestCutterBesideEdgeSweep). Where the refined
// point is off the chord's span, the crossing is bisected along the
// curve instead and refined from there.

// bisectCrossing finds where the curve at(t), t from 0 to 1, crosses s,
// its ends on either side of it, by the side of s along its normal,
// until the step along the curve is under a tenth of LengthEps, or t
// can't be halved any more, as on a chord of 1e9 mm or longer; span is
// the length of the curve's chord. The side is taken off s's whole
// surface, past the patch: the crossing may lie a hair beyond the
// patch's edge, as a trim crossing at its corner does. It gives the
// point on the curve there, and false where the ends lie on one side.
func (s *SSurface) bisectCrossing(at func(float64) geom.Vector, span float64) (geom.Vector, bool) {
	side := func(p geom.Vector) float64 {
		var uv geom.Point2d
		s.ClosestPointTo(p, &uv, false)
		return p.Minus(s.PointAtUv(uv)).Dot(s.NormalAtUv(uv))
	}
	lo, hi := 0.0, 1.0
	flo, fhi := side(at(lo)), side(at(hi))
	if flo == 0 || fhi == 0 || (flo < 0) == (fhi < 0) {
		return geom.Vector{}, false
	}
	for (hi-lo)*span > geom.LengthEps/10 {
		mid := (lo + hi) / 2
		if mid == lo || mid == hi {
			break
		}
		f := side(at(mid))
		if f == 0 {
			lo, hi = mid, mid
			break
		}
		if (f < 0) == (flo < 0) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return at((lo + hi) / 2), true
}

// crossingAlongTrim finds where the curve between a and b, the ends of
// one of its chords, crosses s: a and b lie on the curve where srfA
// meets other, on either side of s. Each point of the chord is taken
// onto the curve, the crossing bisected, and refined onto all three
// surfaces from there, or kept as bisected where the refinement goes
// elsewhere. It gives s's parameters there, and false where a and b lie
// on one side.
func (s *SSurface) crossingAlongTrim(srfA, other *SSurface, a, b geom.Vector) (u, v float64, ok bool) {
	q, ok := s.bisectCrossing(func(t float64) geom.Vector {
		return srfA.ClosestPointOnThisAndSurface(other, a.Plus(b.Minus(a).ScaledBy(t)))
	}, b.Minus(a).Magnitude())
	if !ok {
		return 0, 0, false
	}
	s.ClosestPointToUV(q, &u, &v, false)
	su, sv := u, v
	s.PointOnSurfaces(srfA, other, &u, &v)
	if s.PointAt(u, v).Minus(q).Magnitude() > geom.LengthEps {
		u, v = su, sv
	}
	return u, v, true
}
