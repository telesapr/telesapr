package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A helix's patch and a cylinder about the helix's own axis meet where
// the patch's profile is as far from the axis as the cylinder's radius:
// in the patch's own rows there, helices. Two loops either side of a
// helix's axis whose turns overlap have one's flat end, a helicoid,
// meeting the other's cylinder along that helicoid's edge, a row of it;
// the march does not seed on a patch's side and made no curve there, so
// the trims of the cylinder's patches, lying partly on each other's, did
// not close (roadmap K3, 2026-11-29).

// helicalRowSamples is how finely a profile is searched for where it
// crosses the cylinder's radius.
const helicalRowSamples = 64

// intersectHelicalAndCylinder adds to into the rows of s or b, the one
// a helix's patch, where it meets the other, a cylinder about the same
// axis, cut where they leave the cylinder's patch round the axis; and
// reports whether the pair was such a one, whatever it added. A row
// along an edge of the cylinder's patch, as where turns touch, one's
// end on the other's, is the edge already, and none is added. The
// cylinder is a helix's patch too: a plain one, as a thread's blank
// under the flanks of the starts united, is marched as before, where
// rows over the whole flank left some 300 curves no trim used and moved
// the trims of a triple start in their last bits.
func (s *SSurface) intersectHelicalAndCylinder(b *SSurface, agnstA, agnstB *SShell, into *curveSink) bool {
	hs, cyl, cylSh := s, b, agnstB
	h, ok := helicalOf(s)
	if !ok {
		hs, cyl, cylSh = b, s, agnstA
		if h, ok = helicalOf(b); !ok {
			return false
		}
	}
	f, ok := RoundFaceOf(cyl)
	if !ok || !f.coaxialCylinder(h) || max(cyl.DegM, cyl.DegN) != helixRiseDegree && !agnstA.helixFaces {
		return false
	}
	tol := max(lyingTol(hs), lyingTol(cyl))
	// Most of a row lies off the patch, farther than its control points
	// reach, where the closest point is sought from many starts.
	var cmax, cmin geom.Vector
	cyl.AxisAlignedBounding(&cmax, &cmin)
	grow := geom.Vector{X: 2 * tol, Y: 2 * tol, Z: 2 * tol}
	cmax, cmin = cmax.Plus(grow), cmin.Minus(grow)
	offBox := func(p geom.Vector) bool { return p.OutsideAndNotOn(cmax, cmin) }
	for _, u := range profileCrossings(hs, h, f.Radius) {
		row := rowAt(hs, u)
		// On the cylinder's patch: within its turn, and along the axis
		// within its rows, which on a helix's own cylinder (a thread's
		// crest, another start's) rise with the turn.
		onPatch := func(t float64) bool {
			p := row.PointAt(t)
			if offBox(p) {
				return false
			}
			var cu, cv float64
			cyl.ClosestPointToUV(p, &cu, &cv, true)
			const e = 1e-9
			return cu >= -e && cu <= 1+e && cv >= -e && cv <= 1+e && cyl.PointAt(cu, cv).EqualsTol(p, tol)
		}
		for _, piece := range piecesWhere(row, onPatch) {
			if agnstA.helixFaces && piece.Start().EqualsTol(piece.Finish(), 2*tol) {
				continue
			}
			if cylSh != nil && alongTrimOf(&piece, cyl, cylSh) {
				continue
			}
			s.addExactIntersectionCurve(&piece, b, agnstA, agnstB, into)
		}
	}
	return true
}

// profileCrossings are the parameters u along s's profile (its curve at
// v = 0) where the profile is r from h's axis, ends within LengthEps of
// it included.
func profileCrossings(s *SSurface, h helicalPatch, r float64) []float64 {
	return zerosOn(func(u float64) float64 {
		rho, _, _ := h.fold(s.PointAt(u, 0))
		return rho - r
	})
}

// rowAt is s's curve along n at u, a Bézier of s's degree along n.
func rowAt(s *SSurface, u float64) SBezier {
	var sb SBezier
	sb.Degree = s.DegN
	for j := 0; j <= s.DegN; j++ {
		var p geom.Vector
		w := 0.0
		for i := 0; i <= s.DegM; i++ {
			bw := bernstein(i, s.DegM, u) * s.Weight[i][j]
			p = p.Plus(s.Ctrl[i][j].ScaledBy(bw))
			w += bw
		}
		sb.Ctrl[j] = p.ScaledBy(1 / w)
		sb.Weight[j] = w
	}
	return sb
}

// alongTrimOf reports whether sb runs along a curve of sh bounding
// patch: its points a quarter, half and three quarters along it lie on
// one.
func alongTrimOf(sb *SBezier, patch *SSurface, sh *SShell) bool {
	for _, t := range patch.Trim {
		c := sh.FindCurve(t.Curve)
		if c == nil || !c.IsExact {
			continue
		}
		tol := alongTol(sb, &c.Exact, true)
		on := func(f float64) bool {
			p := sb.PointAt(f)
			tc, _ := c.Exact.ClosestPointTo(p, true)
			return tc >= -1e-9 && tc <= 1+1e-9 && c.Exact.PointAt(tc).EqualsTol(p, tol)
		}
		if on(0.25) && on(0.5) && on(0.75) {
			return true
		}
	}
	return false
}

// intersectHelicalAndAxialPlane adds to into the profiles of s or b, the
// one a helix's patch drawn on a plane holding its axis, where the
// other, a plane holding the same axis, cuts it: the patch's curves
// across the turn at the angles of the plane, cut to the plane's patch;
// and reports whether the pair was such a one, whatever it added. A
// profile along an edge of the plane's patch is the edge already, and
// none is added. Two loops either side of a helix's axis whose turns
// overlap have one's end cap standing across the other's helicoid: the
// march between them, at a fine chord tolerance, ran on past the cap's
// patch, and the cap's trim did not close.
func (s *SSurface) intersectHelicalAndAxialPlane(b *SSurface, agnstA, agnstB *SShell, into *curveSink) bool {
	hs, pl, plSh := s, b, agnstB
	h, ok := helicalOf(s)
	if !ok {
		hs, pl, plSh = b, s, agnstA
		if h, ok = helicalOf(b); !ok {
			return false
		}
	}
	if pl.DegM != 1 || pl.DegN != 1 {
		return false
	}
	n := pl.NormalAt(0, 0).WithMagnitude(1)
	o := pl.PointAt(0, 0)
	if math.Abs(n.Dot(h.axis)) > 1e-9 || math.Abs(h.pt.Minus(o).Dot(n)) > geom.LengthEps {
		return false
	}
	off := func(p geom.Vector) float64 { return p.Minus(o).Dot(n) }
	// The profile's point farthest from the axis tells the angle best.
	uRef, far := 0.0, -1.0
	for i := range 9 {
		u := float64(i) / 8
		if rho, _, _ := h.fold(hs.PointAt(u, 0)); rho > far {
			uRef, far = u, rho
		}
	}
	if far < geom.LengthEps {
		return false
	}
	var cols []SBezier
	for _, v := range zerosOn(func(v float64) float64 { return off(hs.PointAt(uRef, v)) }) {
		col := columnAt(hs, v)
		for _, t := range []float64{0, 0.25, 0.5, 0.75, 1} {
			if math.Abs(off(col.PointAt(t))) > geom.LengthEps {
				// A profile leaning off the axis's plane turns out of
				// the plane: not a profile there.
				return false
			}
		}
		cols = append(cols, col)
	}
	for _, col := range cols {
		onPlane := func(t float64) bool {
			var u, v float64
			pl.ClosestPointToUV(col.PointAt(t), &u, &v, true)
			const e = 1e-9
			return u >= -e && u <= 1+e && v >= -e && v <= 1+e
		}
		for _, piece := range piecesWhere(col, onPlane) {
			if plSh != nil && alongTrimOf(&piece, pl, plSh) {
				continue
			}
			s.addExactIntersectionCurve(&piece, b, agnstA, agnstB, into)
		}
	}
	return true
}

// zerosOn are the parameters in [0, 1] where f, sampled at
// helicalRowSamples steps, is zero: a sample within LengthEps of it, as
// the middle of a patch turned evenly about the plane cutting it is, or
// a change of sign between two samples found by bisection. Of a run of
// samples within LengthEps it gives the first, and the last sample
// where the run goes on to it.
func zerosOn(f func(float64) float64) []float64 {
	var out []float64
	prev := f(0)
	if math.Abs(prev) <= geom.LengthEps {
		out = append(out, 0)
	}
	for i := 1; i <= helicalRowSamples; i++ {
		x := float64(i) / helicalRowSamples
		cur := f(x)
		if math.Abs(cur) <= geom.LengthEps {
			// Where a stretch lying at zero starts, and its end where that
			// is the patch's, as of a profile's side on the cylinder's
			// radius. One that ends before is f touching zero or crossing
			// it aslant, as f is analytic: one curve, and another at the
			// stretch's end would lie all but on it.
			if math.Abs(prev) > geom.LengthEps || i == helicalRowSamples {
				out = append(out, x)
			}
		} else if (prev < 0) != (cur < 0) && math.Abs(prev) > geom.LengthEps {
			lo, hi := x-1.0/helicalRowSamples, x
			for range 60 {
				m := (lo + hi) / 2
				if (f(m) < 0) == (prev < 0) {
					lo = m
				} else {
					hi = m
				}
			}
			out = append(out, (lo+hi)/2)
		}
		prev = cur
	}
	return out
}

// columnAt is s's curve along m at v, a Bézier of s's degree along m.
func columnAt(s *SSurface, v float64) SBezier {
	var sb SBezier
	sb.Degree = s.DegM
	for i := 0; i <= s.DegM; i++ {
		var p geom.Vector
		w := 0.0
		for j := 0; j <= s.DegN; j++ {
			bw := bernstein(j, s.DegN, v) * s.Weight[i][j]
			p = p.Plus(s.Ctrl[i][j].ScaledBy(bw))
			w += bw
		}
		sb.Ctrl[i] = p.ScaledBy(1 / w)
		sb.Weight[i] = w
	}
	return sb
}
