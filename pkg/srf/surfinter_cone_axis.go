package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// intersectPlaneThroughConeAxis adds where a plane holding a cone's axis
// meets a patch of the cone, as the exact lines they meet in: the
// cone's generators in the plane, each from the patch's side across the
// axis to its other, the apex where the patch reaches it. It reports
// whether the plane holds the axis of a cone the patch lies on. Marched,
// the curve was a cubic 0.7 mm off the generator at its middle on a cone
// of radius 10 cut by a block whose side ran down its axis: its ends at
// the apex and the rim were right, its middle not, and the face read
// back from a file as a mesh had 2% more area than the solid (ROADMAP,
// "A cone less half its tip"). Each line's pwl is its two ends, the
// apex one of them, which the Boolean lays out in the patch's
// parameters along the folded side by the other (poleSides.mend).
func (s *SSurface) intersectPlaneThroughConeAxis(b *SSurface, agnstA, agnstB *SShell, into *curveSink) bool {
	splane, scone := s, b
	if !(s.DegM == 1 && s.DegN == 1) {
		splane, scone = b, s
	}
	f, ok := RoundFaceOf(scone)
	if !ok || !f.IsCone() {
		return false
	}
	n := splane.NormalAt(0, 0).WithMagnitude(1)
	d0 := n.Dot(splane.PointAt(0, 0))
	if math.Abs(n.Dot(f.Axis)) > 1e-9 || math.Abs(n.Dot(f.Point)-d0) > lengthEps {
		return false
	}
	// The patch's straight lines, by where they cross it: each runs
	// through the apex, so one lies in the plane where its end away
	// from the apex does.
	var line func(w float64) (p, q geom.Vector)
	if scone.DegN == 1 {
		line = func(w float64) (geom.Vector, geom.Vector) { return scone.PointAt(w, 0), scone.PointAt(w, 1) }
	} else {
		line = func(w float64) (geom.Vector, geom.Vector) { return scone.PointAt(0, w), scone.PointAt(1, w) }
	}
	far := func(w float64) geom.Vector {
		p, q := line(w)
		if p.Minus(f.Point).Magnitude() > q.Minus(f.Point).Magnitude() {
			return p
		}
		return q
	}
	g := func(w float64) float64 { return n.Dot(far(w)) - d0 }
	var roots []float64
	const steps = 32
	w0, g0 := 0.0, g(0)
	for i := 1; i <= steps; i++ {
		w1 := float64(i) / steps
		g1 := g(w1)
		switch {
		case g0 == 0:
			roots = append(roots, w0)
		case g0*g1 < 0:
			lo, hi, glo := w0, w1, g0
			for range 60 {
				m := (lo + hi) / 2
				gm := g(m)
				if gm*glo <= 0 {
					hi = m
				} else {
					lo, glo = m, gm
				}
			}
			roots = append(roots, (lo+hi)/2)
		}
		w0, g0 = w1, g1
	}
	if g0 == 0 {
		roots = append(roots, 1)
	}
	for _, w := range roots {
		p, q := line(w)
		// Points on the generator itself, so the line is exactly the
		// cone's: the apex where the patch closes on it.
		dir := far(w).Minus(f.Point)
		if dir.Magnitude() < lengthEps {
			continue
		}
		dir = dir.WithMagnitude(1)
		onLine := func(x geom.Vector) geom.Vector {
			return f.Point.Plus(dir.ScaledBy(x.Minus(f.Point).Dot(dir)))
		}
		p, q = onLine(p), onLine(q)
		if p.Minus(q).Magnitude() < lengthEps {
			continue
		}
		bz := SBezierFrom2(p, q)
		s.addExactIntersectionCurve(&bz, b, agnstA, agnstB, into)
	}
	return true
}
