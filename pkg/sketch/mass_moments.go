package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// moments are the integrals over a solid of its density, and of its
// density times the place and the products of the place's coordinates,
// about the origin: what masses add up by, and what a mass taken from
// another is. In g and mm.
type moments struct {
	mass   float64
	first  geom.Vector
	second [3][3]float64
}

// momentsOf are the moments of a solid of one density, d in g/cm³, that
// encloses mm.
func momentsOf(mm srf.MeshMass, d float64) moments {
	// g/cm³ is 1e-3 g/mm³.
	k := d / 1000
	var in [3][3]float64
	for a := range 3 {
		for b := range 3 {
			in[a][b] = mm.Inertia[a][b] * k
		}
	}
	return momentsAbout(mm.Volume*k, mm.CenterOfMass, in)
}

// momentsAbout are the moments of a mass with its centre at c and the
// inertia tensor in about it.
func momentsAbout(mass float64, c geom.Vector, in [3][3]float64) moments {
	m := moments{mass: mass, first: c.ScaledBy(mass)}
	half := (in[0][0] + in[1][1] + in[2][2]) / 2
	for a := range 3 {
		for b := range 3 {
			x := -in[a][b]
			if a == b {
				x += half
			}
			m.second[a][b] = x + mass*c.Element(a)*c.Element(b)
		}
	}
	return m
}

// plus is m and o's moments times k.
func (m moments) plus(o moments, k float64) moments {
	m.mass += k * o.mass
	m.first = m.first.Plus(o.first.ScaledBy(k))
	for a := range 3 {
		for b := range 3 {
			m.second[a][b] += k * o.second[a][b]
		}
	}
	return m
}

// moved are the moments once what they are of is scaled about the
// origin by scale, its density kept, then rotated by q and translated
// by t, as srf.SMesh.MakeFromTransformationOf moves a solid.
func (m moments) moved(t geom.Vector, q geom.Quaternion, scale float64) moments {
	k := math.Abs(scale * scale * scale)
	r := [3]geom.Vector{q.RotationU(), q.RotationV(), q.RotationN()}
	out := moments{mass: m.mass * k, first: q.Rotate(m.first.ScaledBy(scale * k))}
	for a := range 3 {
		for b := range 3 {
			for i := range 3 {
				for j := range 3 {
					out.second[a][b] += r[i].Element(a) * m.second[i][j] * r[j].Element(b) * scale * scale * k
				}
			}
		}
	}
	for a := range 3 {
		for b := range 3 {
			out.second[a][b] += out.first.Element(a)*t.Element(b) + t.Element(a)*out.first.Element(b) +
				out.mass*t.Element(a)*t.Element(b)
		}
	}
	out.first = out.first.Plus(t.ScaledBy(out.mass))
	return out
}

// about are the centre of mass and the inertia tensor about it.
func (m moments) about() (c geom.Vector, in [3][3]float64) {
	if m.mass == 0 {
		return c, in
	}
	c = m.first.ScaledBy(1 / m.mass)
	var cov [3][3]float64
	for a := range 3 {
		for b := range 3 {
			cov[a][b] = m.second[a][b] - m.mass*c.Element(a)*c.Element(b)
		}
	}
	tr := cov[0][0] + cov[1][1] + cov[2][2]
	for a := range 3 {
		for b := range 3 {
			in[a][b] = -cov[a][b]
			if a == b {
				in[a][b] += tr
			}
		}
	}
	return c, in
}
