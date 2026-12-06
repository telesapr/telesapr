package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// revolvedPatch is the axis a patch turned about it was made by: a
// point of the axis and its unit direction.
type revolvedPatch struct {
	pt, axis geom.Vector
}

// revolvedOf finds the axis of a patch turned about one, as
// FromRevolutionOf makes it with no rise: each row of its control points
// across n a circular arc of weights w0, w0·cos(h), w0 square to the
// axis about a point of it, or a point of the axis where the profile
// touches it. False for any other patch, a helix's rising one included.
func revolvedOf(s *SSurface) (revolvedPatch, bool) {
	if s.DegN != 2 {
		return revolvedPatch{}, false
	}
	var r revolvedPatch
	found := false
	type row struct{ c0, ps geom.Vector }
	rows := make([]row, 0, MaxDegree+1)
	for i := 0; i <= s.DegM; i++ {
		ps, ct, pf := s.Ctrl[i][0], s.Ctrl[i][1], s.Ctrl[i][2]
		w0, w1, w2 := s.Weight[i][0], s.Weight[i][1], s.Weight[i][2]
		if w0 <= 0 || math.Abs(w2-w0) > 1e-12*w0 {
			return revolvedPatch{}, false
		}
		if ps.Equals(pf) {
			// On the axis: the row is one point.
			if !ct.Equals(ps) {
				return revolvedPatch{}, false
			}
			rows = append(rows, row{c0: ps, ps: ps})
			continue
		}
		w := w1 / w0
		if w <= 1e-6 || w >= 1-1e-9 {
			return revolvedPatch{}, false
		}
		mid := ps.Plus(pf).ScaledBy(0.5)
		c0 := mid.Minus(ct.ScaledBy(w * w)).ScaledBy(1 / (1 - w*w))
		rad := ps.Minus(c0).Magnitude()
		if math.Abs(pf.Minus(c0).Magnitude()-rad) > geom.LengthEps ||
			math.Abs(ct.Minus(c0).Magnitude()*w-rad) > geom.LengthEps {
			return revolvedPatch{}, false
		}
		n := ps.Minus(c0).Cross(pf.Minus(c0))
		if n.Magnitude() < 1e-9*rad*rad {
			return revolvedPatch{}, false
		}
		n = n.WithMagnitude(1)
		if !found {
			r, found = revolvedPatch{pt: c0, axis: n}, true
		} else if math.Abs(n.Dot(r.axis)) < 1-1e-9 {
			return revolvedPatch{}, false
		}
		rows = append(rows, row{c0: c0, ps: ps})
	}
	if !found {
		return revolvedPatch{}, false
	}
	for _, rw := range rows {
		if rw.c0.DistanceToLine(r.pt, r.axis) > geom.LengthEps ||
			math.Abs(rw.ps.Minus(rw.c0).Dot(r.axis)) > geom.LengthEps {
			return revolvedPatch{}, false
		}
	}
	return r, true
}

// halfPlane is p in the half plane about the axis: its distance along
// the axis and out from it.
func (r revolvedPatch) halfPlane(p geom.Vector) (z, rho float64) {
	q := p.Minus(r.pt)
	z = q.Dot(r.axis)
	return z, q.Minus(r.axis.ScaledBy(z)).Magnitude()
}

// meridianSamples is how many points of a profile are compared, and
// how finely the other is searched before its nearest point is refined.
const (
	meridianSamples = 9
	meridianSearch  = 64
)

// onMeridianOf reports whether every sampled point of b's profile, the
// curve at v = 0 turned into the half plane about r's axis, lies within
// LengthEps of a's.
func (r revolvedPatch) onMeridianOf(a, b *SSurface) bool {
	type zr struct{ z, rho float64 }
	at := func(s *SSurface, v float64) zr {
		z, rho := r.halfPlane(s.PointAt(v, 0))
		return zr{z, rho}
	}
	dist := func(p, q zr) float64 { return math.Hypot(p.z-q.z, p.rho-q.rho) }
	var coarse [meridianSearch + 1]zr
	for k := range coarse {
		coarse[k] = at(a, float64(k)/meridianSearch)
	}
	for k := range meridianSamples {
		p := at(b, float64(k)/(meridianSamples-1))
		best := 0
		for j := range coarse {
			if dist(coarse[j], p) < dist(coarse[best], p) {
				best = j
			}
		}
		// Golden-section search over the neighbouring pieces: the
		// profile is smooth there, its distance to p unimodal.
		lo := float64(max(best-1, 0)) / meridianSearch
		hi := float64(min(best+1, meridianSearch)) / meridianSearch
		f := func(v float64) float64 { return dist(at(a, v), p) }
		const g = 0.6180339887498949
		x1, x2 := hi-g*(hi-lo), lo+g*(hi-lo)
		f1, f2 := f(x1), f(x2)
		for range 60 {
			if f1 < f2 {
				hi, x2, f2 = x2, x1, f1
				x1 = hi - g*(hi-lo)
				f1 = f(x1)
			} else {
				lo, x1, f1 = x1, x2, f2
				x2 = lo + g*(hi-lo)
				f2 = f(x2)
			}
		}
		if min(f1, f2, dist(coarse[best], p)) > geom.LengthEps {
			return false
		}
	}
	return true
}

// sameRevolvedSurface reports whether patches a and b lie on one surface
// turned about one axis: both turned about the same line, and the
// profile of one lying along the other's, within LengthEps. Patches of
// one surface whose profiles are other pieces of it, as two quarters of
// a torus's tube, are not found to be. A torus's
// patches of two loops either side of a revolve's axis, carried onto
// each other past half a turn and cut at other angles, are; so is a
// cylinder lathed. Their edges run across the inside of each other's
// patches, where, as for sameRoundSurface, the classification's
// normals dip off the surface by its curvature.
func sameRevolvedSurface(a, b *SSurface) bool {
	if a == nil || b == nil {
		return false
	}
	ra, ok := revolvedOf(a)
	if !ok {
		return false
	}
	rb, ok := revolvedOf(b)
	if !ok || math.Abs(ra.axis.Dot(rb.axis)) < 1-1e-9 || rb.pt.DistanceToLine(ra.pt, ra.axis) > geom.LengthEps {
		return false
	}
	return ra.onMeridianOf(a, b) || ra.onMeridianOf(b, a)
}

// sameExactSurface is sameRoundSurface, sameRevolvedSurface or
// sameHelicalSurface: a and b lie on one cylinder, cone, surface turned
// about one axis or surface swept by one screw.
func sameExactSurface(a, b *SSurface) bool {
	return sameRoundSurface(a, b) || sameRevolvedSurface(a, b) || sameHelicalSurface(a, b)
}
