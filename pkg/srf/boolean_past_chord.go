package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// crossingsPastChord appends to il, the splits of the exact curve c between
// the ends a and b of one of its chords, those the chord doesn't show: where
// c passes through a face of sh, and its chord through the face's surface,
// but past the face's edge. A cylinder that breaks out of a bar's flat side
// by 0.02 mm goes back into the bar through the round beside the flat, a
// tenth of a millimetre past where the two meet; the chord of its rim, below
// the rim by its sag, went in through the flat. The rim was split where it
// crosses the flat's plane, and nowhere on the round, where the curve the
// cylinder and the round meet in ends.
func (c *SCurve) crossingsPastChord(il []SInter, sh *SShell, srfA, srfB *SSurface, a, b geom.Vector) []SInter {
	if sh == nil || !c.IsExact || c.Exact.Degree < 2 {
		return il
	}
	ar := c.arcOver(a, b)
	if ar.sag <= geom.LengthEps {
		return il
	}
	var buf [16]int
	for _, i := range sh.surfacesInBox(ar.box, buf[:]) {
		sf := &sh.Surface[i]
		if sf == srfA || sf == srfB || slices.ContainsFunc(il, func(o SInter) bool { return o.Srf == sf }) {
			continue
		}
		side := sideOf(sf)
		if side == nil {
			continue
		}
		from, to := side(ar.pts[0]), side(ar.pts[bulgeSamples])
		// An end no more than that off sf is where c touches it, or the
		// crossing itself.
		if min(math.Abs(from), math.Abs(to)) <= 2*geom.LengthEps || (from < 0) == (to < 0) {
			continue
		}
		k, end := 0.0, 1.0
		if from < 0 {
			k, end = end, k
		}
		p := ar.crossing(side, k, end)
		if p.EqualsTol(a, splitEndTol) || p.EqualsTol(b, splitEndTol) || !sf.onFace(sh, p) ||
			slices.ContainsFunc(il, func(o SInter) bool { return o.P.EqualsTol(p, splitEndTol) }) {
			continue
		}
		il = append(il, SInter{P: p, Srf: sf})
	}
	return il
}

// onFace tells whether p, a point of s, a surface of sh, lies on s's trimmed
// face: by the curve of a curved trim it lies beside, not by its chords.
func (s *SSurface) onFace(sh *SShell, p geom.Vector) bool {
	if s.Bsp == nil || offPatch(s, p, splitEndTol) {
		return false
	}
	switch side, on := s.trimCurveSide(s.Bsp, &s.curvedEdges, sh, sh, sh, p, 0); {
	case on || side == BspUvInside:
		return true
	case side == BspUvOutside:
		return false
	}
	var uv geom.Point2d
	s.ClosestPointTo(p, &uv, false)
	return s.Bsp.ClassifyPoint(uv, geom.Point2d{}, s) != BspUvOutside ||
		s.Bsp.MinimumDistanceToEdge(uv, s) <= splitEndTol
}
