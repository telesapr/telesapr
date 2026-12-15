package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Whether two pieces overlap, or only touch, told by their surfaces
// where their Boolean fails and their meshes can't tell: a thread's
// ridges reaching 0.1 mm into its nut's share no thicker a skin than
// two meshes a chord tolerance of 0.1 mm off their surfaces do where
// the same ridges only touch. A point that lies inside both solids by
// their surfaces is proof that they share volume; solids that only
// touch have none, however coarse their meshes.

// witnessDepth is how deep inside both solids, in mm, a point must lie
// to be proof: past what surfaces made to lie on each other stray from
// each other, as a screw's flanks and its nut's, each fitted on its own.
const witnessDepth = 1e-3

// surfaces is the piece's mesh with the surface of each triangle, and
// its tree, made once. Its chord is how far the mesh was found to stray
// where that is less than the tolerance: a thread's ridges no taller
// than a coarse tolerance are meshed finer all the same, and the other
// flank, as near as the tolerance, would count in each point's depth.
// It is stopped as the piece's shell is (srf.SShell.Stop): measuring the
// stray of a thread's mesh takes seconds.
func (pc *piece) surfaces() *clearancePart {
	if pc.bySurface == nil {
		pc.bySurface = newClearancePart(core.HGroup{}, pc.shell, pc.shell.Stop())
		pc.bySurface.chord = math.Min(pc.bySurface.chord, pc.bySurface.measuredStray())
	}
	return pc.bySurface
}

// depth is how deep q lies inside the solid, negative outside: the
// least of its depths under the surfaces near it, each carried on flat
// past its patch's edges. That is right at a face and at a convex edge,
// and too little, never too much, in an inside corner and where the
// wall goes on past a trim. Only the side of a point well clear of the
// mesh is the mesh's to tell: the mesh of a wide bore strays past the
// chord tolerance where it has run out of segments.
func (p *clearancePart) depth(q geom.Vector) float64 {
	d, tri, _ := p.tree.NearestPoint(q)
	if tri < 0 || d > 2*p.chord && !p.holds(q) {
		return -d
	}
	if p.shell == nil {
		return d // Its triangles are its surface.
	}
	least := math.Inf(1)
	var seen []int
	for _, i := range p.tree.Within(q, d+2*p.chord+geom.LengthEps) {
		s := p.tree.Triangle(i).Tag
		if slices.Contains(seen, s) {
			continue
		}
		seen = append(seen, s)
		sf := p.surface(s)
		at := sf.Project(q, 0)
		n := sf.NormalAt(at.U, at.V)
		if n.Magnitude() < geom.LengthEps {
			continue // A pole, which its neighbours' normals tell.
		}
		least = math.Min(least, at.P.Minus(q).Dot(n.WithMagnitude(1)))
	}
	if math.IsInf(least, 1) {
		return 0
	}
	return least
}

// holds reports whether q, clear of the mesh, lies inside it: the ray
// from it, along no axis of a drawing, leaves the mesh first.
func (p *clearancePart) holds(q geom.Vector) bool {
	h, ok := p.tree.Ray(q, geom.Vector{X: 0.5412, Y: 0.6428, Z: 0.5421}, 0, -1)
	return ok && h.Cos > 0
}

// onto is the point nearest q of the surface the mesh's triangle
// nearest q stands for.
func (p *clearancePart) onto(q geom.Vector) geom.Vector {
	_, tri, _ := p.tree.NearestPoint(q)
	return p.surface(p.tree.Triangle(tri).Tag).Project(q, 0).P
}

// sharedNear reports whether the solids a and b share volume at q, a
// point of what their meshes share: whether q, or the point halfway
// between the two's surfaces there, which is the middle of what they
// share where one runs a little into the other, lies witnessDepth
// inside both.
func sharedNear(a, b *clearancePart, q geom.Vector) bool {
	in := func(p geom.Vector) bool {
		return a.depth(p) > witnessDepth && b.depth(p) > witnessDepth
	}
	return in(a.onto(q).Plus(b.onto(q)).ScaledBy(0.5)) || in(q)
}

// sharedPieces are the pieces of m, what the meshes of a and b share,
// that their solids share too, each with a point of it inside both: the
// rest are skins where surfaces lie on each other and their meshes,
// each off its own by a little, cross.
func sharedPieces(a, b *piece, m *srf.SMesh) (shared srf.SMesh) {
	sa, sb := a.surfaces(), b.surfaces()
	if sa.tree.Len() == 0 || sb.tree.Len() == 0 {
		return shared
	}
	for _, pc := range meshPieces(m) {
		if slices.ContainsFunc(pc.Triangles, func(tr srf.STriangle) bool {
			a.shell.Paced()
			return sharedNear(sa, sb, tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0/3))
		}) {
			shared.Triangles = append(shared.Triangles, pc.Triangles...)
		}
	}
	return shared
}

// mayShare reports whether two pieces whose Boolean found nothing may
// share volume all the same: whether a point just under the surface of
// one lies inside the other, or their meshes share more than a skin.
// Where neither, the empty Boolean stands, and is not made again with a
// part moved: a screw's flanks a ten-thousandth of a millimetre off its
// nut's took half a minute each way.
func mayShare(a, b *piece) bool {
	sa, sb := a.surfaces(), b.surfaces()
	if sa.reaches(sb, b.lo, b.hi) || sb.reaches(sa, a.lo, a.hi) {
		return true
	}
	_, v, ok := meshOverlap(a, b)
	return !ok || v > 0
}

// reaches reports whether a point under p's surface, twice witnessDepth
// deep, lies inside o, whose box is lo to hi. The points are spread
// over each triangle of p's mesh, no further apart than a sixteenth of
// that box.
func (p *clearancePart) reaches(o *clearancePart, lo, hi geom.Vector) bool {
	step := hi.Minus(lo).Magnitude() / 16
	in := func(q geom.Vector) bool {
		return boxesMeet(q, q, lo, hi) && o.depth(q) > witnessDepth && p.depth(q) > witnessDepth
	}
	for i := range p.mesh.Triangles {
		tr := &p.mesh.Triangles[i]
		n := tr.Normal()
		tlo, thi := tr.A, tr.A
		for _, c := range []geom.Vector{tr.B, tr.C} {
			c.MakeMaxMin(&thi, &tlo)
		}
		if n.Magnitude() < geom.LengthEps*geom.LengthEps || !boxesMeet(tlo, thi, lo, hi) {
			continue
		}
		u, v := tr.B.Minus(tr.A), tr.C.Minus(tr.A)
		long := max(u.Magnitude(), v.Magnitude(), u.Minus(v).Magnitude())
		k := int(math.Min(math.Max(math.Ceil(long/step), 1), 32))
		s := p.surface(tr.Tag)
		for j := range k {
			p.shell.Paced()
			for l := range k - j {
				at := tr.A.Plus(u.ScaledBy((float64(j) + 1.0/3) / float64(k))).Plus(v.ScaledBy((float64(l) + 1.0/3) / float64(k)))
				r := s.Project(at, 0)
				if sn := s.NormalAt(r.U, r.V); sn.Magnitude() > geom.LengthEps && in(r.P.Minus(sn.WithMagnitude(2*witnessDepth))) {
					return true
				}
			}
		}
	}
	return false
}
