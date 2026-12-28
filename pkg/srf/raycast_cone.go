package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
)

// coneHits appends to l the points where the line through a and b crosses s,
// a patch of a cone, that the search by pieces missed. A piece flat within a
// fifth of the chord tolerance is taken for one hit at most, found by
// Newton's steps from its middle: a cone so short that all of it is such a
// piece, as the bevel of a bolt's head 0.02 mm deep, gave the head's top edge
// one of the two points it crosses it at. A line that comes no further into
// the cone than LengthEps touches it, and has no more hits than were found.
func (s *SSurface) coneHits(a, b geom.Vector, l *[]surfInter) {
	f, ok := RoundFaceOf(s)
	if !ok || !f.IsCone() {
		return
	}
	// The points x of the line with (x·axis)² = |x|²cos², from the apex.
	d, w := b.Minus(a).WithMagnitude(1), a.Minus(f.Point)
	cos := libm.Cos(f.HalfAngle)
	dz, wz := d.Dot(f.Axis), w.Dot(f.Axis)
	k2 := cos*cos - dz*dz
	k1 := w.Dot(d)*cos*cos - wz*dz
	k0 := w.Dot(w)*cos*cos - wz*wz
	disc := k1*k1 - k2*k0
	if disc <= 0 || math.Abs(k2) < geom.LengthEps {
		return
	}
	at := func(t float64) geom.Vector { return a.Plus(d.ScaledBy(t)) }
	if math.Abs(f.offset(at(-k1/k2))) <= geom.LengthEps {
		return
	}
	root := math.Sqrt(disc)
	for _, t := range [2]float64{(-k1 - root) / k2, (-k1 + root) / k2} {
		p := at(t)
		if p.Minus(f.Point).Dot(f.Axis) <= 0 {
			continue // on the cone's other half
		}
		if s.farFrom(p, geom.LengthEps) {
			continue
		}
		var hit surfInter
		s.ClosestPointTo(p, &hit.p, true)
		if s.PointAtUv(hit.p).Minus(p).Magnitude() > geom.LengthEps ||
			slices.ContainsFunc(*l, func(o surfInter) bool { return s.PointAtUv(o.p).EqualsTol(p, splitEndTol) }) {
			continue
		}
		*l = append(*l, hit)
	}
}
