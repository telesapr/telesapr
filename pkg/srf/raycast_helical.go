package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// helicalPatch is the screw a helix's patch was swept by: a point of
// its axis, the unit axis, the rise along the axis per radian turned
// about it (right-handed about axis; negative for a left-handed helix),
// and a frame square to the axis that angles are measured from.
type helicalPatch struct {
	pt, axis geom.Vector
	k        float64
	e1, e2   geom.Vector
}

// helixRiseStray is how far, as a fraction of a patch's rise, the rise
// fitted along a helix's patch (withHelicalRise) strays from the true
// helix's. Two patches of one helicoid cut at other angles, as where two
// loops either side of a helix's axis touch turn on turn, lie that far
// apart between their ends, which lie on the helix exactly: a few
// millionths of a millimetre, past LengthEps.
const helixRiseStray = 3e-6

// foldTol is how far a point of the surface h sweeps may fold from the
// profile of one of its patches: a patch's rise is at most a quarter of
// the lead, and twice the stray is allowed.
func (h helicalPatch) foldTol() float64 { return helixRiseStray*h.lead()/2 + geom.LengthEps }

// helicalOf is the screw of s, a helix's patch, where markHelixMates
// found the other operand of the Boolean being made has a patch of a
// helix about the same axis at the same rise; false otherwise. Outside
// such a Boolean, as for a thread's ridges and the rod they sit on,
// helical patches are taken as any other curved surface.
func helicalOf(s *SSurface) (helicalPatch, bool) {
	if s == nil || s.helix == nil {
		return helicalPatch{}, false
	}
	return *s.helix, true
}

// fitHelical finds the screw of a patch FromRevolutionOf made with a
// rise: one whose rows along the turn (n) are of the degree
// withHelicalRise gives them, each row the same screw motion applied to
// its start. The half-way row is that screw applied by half to the
// first, and the last row by half to the half-way one (the rise and the
// turn are symmetric about the middle), so the motion is read from
// those three rows and every sample of the patch then checked to fold
// onto its first row. False for any other patch, one turned with no
// rise included (revolvedOf's).
func fitHelical(s *SSurface) (helicalPatch, bool) {
	if s == nil || s.DegN != helixRiseDegree {
		return helicalPatch{}, false
	}
	us := [3]float64{0, 0.5, 1}
	var p0, p1, p2 [3]geom.Vector
	size := 0.0
	for i, u := range us {
		p0[i], p1[i], p2[i] = s.PointAt(u, 0), s.PointAt(u, 0.5), s.PointAt(u, 1)
		size = max(size, p2[i].Minus(p0[i]).Magnitude(), p0[i].Minus(p0[0]).Magnitude())
	}
	if size < geom.LengthEps {
		return helicalPatch{}, false
	}
	axis, ok := screwAxis(p0, p1, p2, size)
	if !ok {
		return helicalPatch{}, false
	}
	// The row farthest from the axis gives the turn and the rise.
	far := 0
	for i := range 3 {
		if p1[i].Minus(p0[i]).Magnitude() > p1[far].Minus(p0[far]).Magnitude() {
			far = i
		}
	}
	d1, d2 := p1[far].Minus(p0[far]), p2[far].Minus(p1[far])
	flat := func(v geom.Vector) geom.Vector { return v.Minus(axis.ScaledBy(v.Dot(axis))) }
	f1, f2 := flat(d1), flat(d2)
	if f1.Magnitude() < geom.LengthEps {
		return helicalPatch{}, false
	}
	phi := math.Atan2(f1.Cross(f2).Dot(axis), f1.Dot(f2))
	if phi < 0 {
		axis, phi = axis.ScaledBy(-1), -phi
	}
	rise := d1.Dot(axis)
	if phi < 1e-9 || math.Abs(rise) < geom.LengthEps {
		return helicalPatch{}, false
	}
	h := helicalPatch{axis: axis, k: rise / phi}
	h.e1 = axis.NormalDir(0).WithMagnitude(1)
	h.e2 = axis.Cross(h.e1).WithMagnitude(1)
	if h.pt, ok = h.axisPoint(p0[far], p1[far], phi); !ok || !h.foldsOnto(s) {
		return helicalPatch{}, false
	}
	return h, true
}

// screwAxis is the direction of the axis of the screw that carries a
// patch about size across along itself, from its samples at the start
// (p0), the middle (p1) and the end (p2) of three of its rows.
func screwAxis(p0, p1, p2 [3]geom.Vector, size float64) (geom.Vector, bool) {
	// Each of these is (R - I) v for the screw's rotation R, so square
	// to its axis: a row's second step less its first, and a step
	// across the profile at the half-way row less the same at the
	// start.
	var sq []geom.Vector
	for i := range 3 {
		sq = append(sq, p2[i].Minus(p1[i]).Minus(p1[i].Minus(p0[i])))
		for j := i + 1; j < 3; j++ {
			sq = append(sq, p1[j].Minus(p1[i]).Minus(p0[j].Minus(p0[i])))
		}
	}
	var axis geom.Vector
	best := 0.0
	for i := range sq {
		for j := i + 1; j < len(sq); j++ {
			c := sq[i].Cross(sq[j])
			if m := c.Magnitude(); m > best {
				best, axis = m, c
			}
		}
	}
	if best < 1e-12*size*size*size*size {
		return geom.Vector{}, false
	}
	return axis.WithMagnitude(1), true
}

// axisPoint is the point of h's axis in the plane square to it through
// the origin: the rotation by phi about it carries p0 onto p1 there.
func (h helicalPatch) axisPoint(p0, p1 geom.Vector, phi float64) (geom.Vector, bool) {
	a := geom.Point2d{U: p0.Dot(h.e1), V: p0.Dot(h.e2)}
	b := geom.Point2d{U: p1.Dot(h.e1), V: p1.Dot(h.e2)}
	cs, sn := math.Cos(phi), math.Sin(phi)
	// (I - R) c = b - R a.
	ru, rv := cs*a.U-sn*a.V, sn*a.U+cs*a.V
	bu, bv := b.U-ru, b.V-rv
	m00, m01, m10, m11 := 1-cs, sn, -sn, 1-cs
	det := m00*m11 - m01*m10
	if math.Abs(det) < 1e-12 {
		return geom.Vector{}, false
	}
	cu, cv := (bu*m11-m01*bv)/det, (m00*bv-m10*bu)/det
	return h.e1.ScaledBy(cu).Plus(h.e2.ScaledBy(cv)), true
}

// foldsOnto reports whether every sample of s folds onto its first
// row's, by h: whether h is s's screw.
func (h helicalPatch) foldsOnto(s *SSurface) bool {
	tol := h.foldTol()
	for i := range 5 {
		u := float64(i) / 4
		start := s.PointAt(u, 0)
		r0, w0, ok := h.fold(start)
		th := h.angle(start)
		for j := 1; j <= 8; j++ {
			p := s.PointAt(u, float64(j)/8)
			r, _, okj := h.fold(p)
			if ok != okj {
				return false
			}
			if !ok {
				// On the axis: the row runs along it.
				continue
			}
			if math.Abs(r-r0) > tol {
				return false
			}
			th = h.unwrapped(p, th)
			if w := h.height(p) - h.k*th; math.Abs(w-w0) > tol {
				return false
			}
		}
	}
	return true
}

// angle is p's angle about the axis, from e1 towards e2.
func (h helicalPatch) angle(p geom.Vector) float64 {
	q := p.Minus(h.pt)
	return math.Atan2(q.Dot(h.e2), q.Dot(h.e1))
}

// height is p's distance along the axis from h.pt.
func (h helicalPatch) height(p geom.Vector) float64 { return p.Minus(h.pt).Dot(h.axis) }

// unwrapped is p's angle about the axis, by whole turns the one nearest
// prev.
func (h helicalPatch) unwrapped(p geom.Vector, prev float64) float64 {
	return prev + WrapSymmetric(h.angle(p)-prev, 2*math.Pi)
}

// fold is p in the half plane the screw carries every point into: its
// distance from the axis, and its height less the rise of its angle
// (taken in (-pi, pi]), which is defined up to whole leads. False on the
// axis, where the angle is none.
func (h helicalPatch) fold(p geom.Vector) (rho, w float64, ok bool) {
	q := p.Minus(h.pt)
	z := q.Dot(h.axis)
	rho = q.Minus(h.axis.ScaledBy(z)).Magnitude()
	if rho < geom.LengthEps {
		return rho, z, false
	}
	return rho, z - h.k*h.angle(p), true
}

// lead is how far the screw rises in a whole turn.
func (h helicalPatch) lead() float64 { return math.Abs(h.k) * 2 * math.Pi }

// sameHelicalSurface reports whether patches a and b lie on one surface
// swept by one screw: both helical about the same line, rising alike,
// and the profile of one, folded into the half plane, lying along the
// other's or a stretch of it, within a few millionths of the lead
// (foldTol), whole leads apart allowed. Two loops either side of a helix's axis whose
// turns touch, one's top on the other's bottom, have such patches face
// to face, cut at other angles; as for sameRevolvedSurface, their edges
// run across the inside of each other's patches, where the
// classification's normals dip off the surface.
func sameHelicalSurface(a, b *SSurface) bool {
	if a == nil || b == nil {
		return false
	}
	ha, ok := helicalOf(a)
	if !ok {
		return false
	}
	hb, ok := helicalOf(b)
	if !ok || !ha.sameScrew(hb) {
		return false
	}
	return ha.sharesProfile(a, b) || ha.sharesProfile(b, a)
}

// helicoidsMeet reports whether a patch of a and one of b lie on one
// helicoid, not a cylinder, their boxes meeting.
func helicoidsMeet(a, b *SShell) bool {
	onCylinder := func(s *SSurface) bool {
		_, ok := RoundFaceOf(s)
		return ok
	}
	for i := range a.Surface {
		sa := &a.Surface[i]
		if sa.helix == nil || onCylinder(sa) {
			continue
		}
		var amax, amin geom.Vector
		sa.AxisAlignedBounding(&amax, &amin)
		for j := range b.Surface {
			sb := &b.Surface[j]
			if sb.helix == nil || onCylinder(sb) {
				continue
			}
			var bmax, bmin geom.Vector
			sb.AxisAlignedBounding(&bmax, &bmin)
			if !amax.BoundingBoxesDisjoint(amax, amin, bmax, bmin) && sameHelicalSurface(sa, sb) {
				return true
			}
		}
	}
	return false
}

// sameScrew reports whether h and o turn about one axis at one rise.
func (h helicalPatch) sameScrew(o helicalPatch) bool {
	return math.Abs(h.axis.Dot(o.axis)) >= 1-1e-9 && o.pt.DistanceToLine(h.pt, h.axis) <= geom.LengthEps &&
		math.Abs(h.k-o.k) <= 1e-9*max(1, math.Abs(h.k))
}

// sharesProfile reports whether b's profile, the curve at v = 0 folded
// by h, lies along a's, by whole leads either way: two or more of its
// sampled points lie near a's, and every other lies past an end of it,
// nothing of a's nearer it than that end. A nut's flank runs from its
// crest, at the screw's root, to past the screw's crest, and the
// screw's the other way about, so neither lies along the whole of the
// other.
func (h helicalPatch) sharesProfile(a, b *SSurface) bool {
	lead := h.lead()
	tol := h.foldTol()
	type rw struct {
		rho, w float64
		ok     bool
	}
	at := func(s *SSurface, v float64) rw {
		rho, w, ok := h.fold(s.PointAt(v, 0))
		return rw{rho, w, ok}
	}
	dist := func(p, q rw) float64 {
		if !p.ok || !q.ok {
			if p.ok == q.ok {
				return math.Abs(p.w - q.w)
			}
			return math.Inf(1)
		}
		return math.Hypot(p.rho-q.rho, WrapSymmetric(p.w-q.w, lead))
	}
	var coarse [meridianSearch + 1]rw
	for k := range coarse {
		coarse[k] = at(a, float64(k)/meridianSearch)
	}
	on := 0
	for k := range meridianSamples {
		p := at(b, float64(k)/(meridianSamples-1))
		best := 0
		for j := range coarse {
			if dist(coarse[j], p) < dist(coarse[best], p) {
				best = j
			}
		}
		lo := float64(max(best-1, 0)) / meridianSearch
		hi := float64(min(best+1, meridianSearch)) / meridianSearch
		f := func(v float64) float64 { return dist(at(a, v), p) }
		d := min(goldenMin(f, lo, hi), dist(coarse[best], p))
		switch {
		case d <= tol:
			on++
		case d < min(dist(coarse[0], p), dist(coarse[meridianSearch], p))-tol:
			return false
		}
	}
	return on >= 2
}

// offProfile is how far p folds from s's profile, by whole leads either
// way: its distance from the surface the screw sweeps the profile into.
func (h helicalPatch) offProfile(s *SSurface, p geom.Vector) float64 {
	lead := h.lead()
	rho, w, ok := h.fold(p)
	dist := func(v float64) float64 {
		r, wv, okv := h.fold(s.PointAt(v, 0))
		if !ok || !okv {
			return math.Hypot(rho-r, w-wv)
		}
		return math.Hypot(rho-r, WrapSymmetric(w-wv, lead))
	}
	best, bd := 0, math.Inf(1)
	for k := range meridianSearch + 1 {
		if d := dist(float64(k) / meridianSearch); d < bd {
			best, bd = k, d
		}
	}
	lo := float64(max(best-1, 0)) / meridianSearch
	hi := float64(min(best+1, meridianSearch)) / meridianSearch
	return min(bd, goldenMin(dist, lo, hi))
}

// lyingOnHelical tells whether the stretch of c's exact curve from a to
// b, two of its points, lies on sf, a helix's patch: at both ends and in
// the middle, within a few millionths of the lead. The chord of such a
// stretch, a helicoid's own edge on the patch of the other operand's
// helicoid lying face to face with it, dips off the curve across the
// helicoid, and a ray cast along it hits the patch anywhere, grazing:
// the edge, split there, went back and forth along itself (two loops
// either side of a helix's axis touching turn on turn, roadmap K3).
func lyingOnHelical(c *SCurve, sf *SSurface, a, b geom.Vector) bool {
	if c.Exact.Degree < 2 || sf.DegN != helixRiseDegree {
		return false
	}
	h, ok := helicalOf(sf)
	if !ok {
		return false
	}
	tol := h.foldTol()
	if h.offProfile(sf, a) > tol || h.offProfile(sf, b) > tol {
		return false
	}
	ta, _ := c.Exact.ClosestPointTo(a, true)
	tb, _ := c.Exact.ClosestPointTo(b, true)
	return h.offProfile(sf, c.Exact.PointAt((ta+tb)/2)) <= tol
}

// lyingTol is how near a point or an edge must be to s, or to an edge
// of s, to lie on it: LengthEps, or for a helix's patch its foldTol. Two
// loops either side of a helix's axis whose turns touch have patches of
// one helicoid cut at other angles, each one's edges straying from the
// other's surface by the fitted rise's stray: an edge of one lying on
// the other's edge was taken for one crossing the other's faces, and the
// other's end cap's edge, lying across the patch, for no curve on it.
func lyingTol(own *SSurface) float64 {
	if own == nil || own.DegN != helixRiseDegree {
		return geom.LengthEps
	}
	if h, ok := helicalOf(own); ok {
		return h.foldTol()
	}
	return geom.LengthEps
}

// goldenMin is the least of f over [lo, hi], f unimodal there, by
// golden-section search.
func goldenMin(f func(float64) float64, lo, hi float64) float64 {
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
	return min(f1, f2)
}
