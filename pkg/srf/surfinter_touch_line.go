package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// Two faces that touch along a line, as a cone and a round that runs into
// it, lie within LengthEps of each other in a strip along the line (0.004 mm
// to either side for a round of 8 mm). ClosestPointOnThisAndSurface only
// halves the distance to such a line at each step, and gives up somewhere
// beside it. A march along the line wanders to and fro over it, since the
// way on, the cross product of the normals, is nothing on the line and turns
// over beyond it: it came back to its start, a closed loop round nothing, or
// got to a seed at the line's end, a copy of the line some microns off it.
// Kept, either cut the faces where they have no edge, and their trims didn't
// close (roadmap K3). Where the line is an edge of the result it is one of an
// operand's already.

// marchCrosses tells whether pts, points marched along where s meets b,
// follow a curve the two cross in, and not a line they touch along: whether
// they cross at one of the points, or half way between two.
func (s *SSurface) marchCrosses(b *SSurface, pts []SCurvePt) bool {
	// The projections leave the caches as they were: the next curve's
	// points are found from them.
	sc, bc := s.Cached, b.Cached
	defer func() {
		if s.Cached != sc {
			s.Cached = sc
		}
		if b.Cached != bc {
			b.Cached = bc
		}
	}()
	// The one in the middle tells for nearly every curve.
	if s.crossesAt(b, pts[len(pts)/2].P) ||
		slices.ContainsFunc(pts, func(p SCurvePt) bool { return s.crossesAt(b, p.P) }) {
		return true
	}
	for k := 1; k < len(pts); k++ {
		mid := pts[k-1].P.Plus(pts[k].P).ScaledBy(0.5)
		if s.crossesAt(b, s.ClosestPointOnThisAndSurface(b, mid)) {
			return true
		}
	}
	return false
}

// crossesAt tells whether s and b cross at p, a point found on both, and
// don't only touch beside it. Faces that meet at an angle a and bend apart
// by k cross again further on, and between the two curves one stands a²/2k
// past the other. Where they touch along a line that is less than LengthEps,
// or, where the point was left further off the line, about as much as they
// are apart at the point itself.
func (s *SSurface) crossesAt(b *SSurface, p geom.Vector) bool { return s.crossesBy(b, p, lengthEps) }

// crossesBy is crossesAt with depth in place of LengthEps, how far one of the
// two must stand past the other between their curves.
func (s *SSurface) crossesBy(b *SSurface, p geom.Vector, depth float64) bool {
	if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsNaN(p.Z) {
		return false
	}
	var ua, ub geom.Point2d
	s.ClosestPointTo(p, &ua, false)
	b.ClosestPointTo(p, &ub, false)
	gap := s.PointAtUv(ua).Minus(b.PointAtUv(ub)).Magnitude()
	if gap > lengthEps {
		// Past the end of one of them, where a round begins at the line: no
		// point of both, and no way to tell how they bend apart.
		return false
	}
	n := s.NormalAtUv(ua).WithMagnitude(1)
	along := n.Cross(b.NormalAtUv(ub).WithMagnitude(1))
	sin := along.Magnitude()
	if sin > crossingSin && gap < 10*ratPolyEps {
		return true
	}
	if sin < lengthEps {
		// Parallel but for rounding, which along's direction is then: there
		// is no telling which way is across the line.
		return false
	}
	// off is how far b lies off s, along n, beside q.
	off := func(q geom.Vector) float64 {
		var u geom.Point2d
		s.ClosestPointTo(q, &u, false)
		q = s.PointAtUv(u)
		b.ClosestPointTo(q, &u, false)
		return b.PointAtUv(u).Minus(q).Dot(n)
	}
	// To either side of the curve the slopes cancel, and leave how the two
	// bend apart.
	h := s.Tol.ChordTolMm()
	side := n.Cross(along.WithMagnitude(h))
	bend := math.Abs(off(p.Plus(side))+off(p.Minus(side))-2*off(p)) / (h * h)
	return sin*sin > 2*bend*max(depth, 10*gap)
}

// crossingSin is the sine of the angle between two faces past which they
// cross at a point that is on both, however sharply they bend.
const crossingSin = 0.01
