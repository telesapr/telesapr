package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// DistanceFrom is how far p is from the mesh's nearest triangle, or the
// distance to one no farther than limit, once one is found.
func (m *SMesh) DistanceFrom(p geom.Vector, limit float64) float64 {
	best := math.Inf(1)
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		// A triangle whose box is further than the best so far can't
		// be nearer.
		lo, hi := tr.A, tr.A
		tr.B.MakeMaxMin(&hi, &lo)
		tr.C.MakeMaxMin(&hi, &lo)
		out := geom.Vector{
			X: math.Max(0, math.Max(lo.X-p.X, p.X-hi.X)),
			Y: math.Max(0, math.Max(lo.Y-p.Y, p.Y-hi.Y)),
			Z: math.Max(0, math.Max(lo.Z-p.Z, p.Z-hi.Z)),
		}
		if out.Magnitude() >= best {
			continue
		}
		best = math.Min(best, pointTriangle(p, tr.A, tr.B, tr.C))
		if best <= limit {
			return best
		}
	}
	return best
}

// pointTriangle is the distance from p to triangle abc.
func pointTriangle(p, a, b, c geom.Vector) float64 {
	n := b.Minus(a).Cross(c.Minus(a))
	if nn := n.Magnitude(); nn > 0 {
		n = n.ScaledBy(1 / nn)
		q := p.Minus(n.ScaledBy(p.Minus(a).Dot(n)))
		// Inside when q is on the inner side of each edge.
		if b.Minus(a).Cross(q.Minus(a)).Dot(n) >= 0 && c.Minus(b).Cross(q.Minus(b)).Dot(n) >= 0 &&
			a.Minus(c).Cross(q.Minus(c)).Dot(n) >= 0 {
			return math.Abs(p.Minus(a).Dot(n))
		}
	}
	seg := func(u, v geom.Vector) float64 {
		d := v.Minus(u)
		t := 0.0
		if l := d.Dot(d); l > 0 {
			t = math.Max(0, math.Min(1, p.Minus(u).Dot(d)/l))
		}
		return p.Minus(u.Plus(d.ScaledBy(t))).Magnitude()
	}
	return math.Min(seg(a, b), math.Min(seg(b, c), seg(c, a)))
}
