package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Two parts whose meshes meet may be clear of each other: meshes cross
// where the surfaces pass closer than the chords of the one and the
// other sag, as a pin's and its bore's 0.05 mm apart at a chord
// tolerance of 0.1 mm. Where the surfaces don't show the parts to share
// a point, the two are meshed again at finer chords.

const (
	// crossingsTried is how many pairs of crossing triangles are looked
	// at for a point the solids share. Parts that meet show one at the
	// first, or nearly.
	crossingsTried = 256
	// finerGaps is how many times two parts whose meshes meet are meshed
	// again, each time at a quarter of the chord tolerance before.
	finerGaps = 2
	// finerGapTriangles is the most triangles the two may have to be
	// meshed again: past it a gap of 0 stays one, with the tolerance that
	// says how little it is worth.
	finerGapTriangles = 400000
)

// strays is how far the part's mesh strays from its surfaces: the chord
// tolerance, or more where it was measured further off, as on a curve
// that ran out of segments or one known only by the points it was cut
// to, coarser. It is measured once. A part with no surfaces is its mesh,
// which strays by nothing.
func (p *clearancePart) strays() float64 {
	if p.shell == nil {
		return p.chord
	}
	if p.stray >= 0 {
		return p.stray
	}
	p.stray = math.Max(p.chord, p.measuredStray())
	return p.stray
}

// measuredStray is how far the mesh of a part with a shell was found to
// stray from its surfaces, at each triangle's middle and its sides',
// which may be much less than the chord tolerance asked for.
func (p *clearancePart) measuredStray() float64 {
	off := make([]float64, len(p.mesh.Triangles))
	const run = 256
	p.shell.ProjectIndependently(func() {
		par.For((len(off)+run-1)/run, func(k int) {
			p.check()
			for i := k * run; i < min((k+1)*run, len(off)); i++ {
				off[i] = triangleStray(p.surface(p.mesh.Triangles[i].Tag), &p.mesh.Triangles[i])
			}
		})
	})
	most := 0.0
	for _, d := range off {
		most = math.Max(most, d)
	}
	return most
}

// triangleStray is how far tr, of a mesh of s, lies from s, at its
// middle and its sides'.
func triangleStray(s *srf.SSurface, tr *srf.STriangle) float64 {
	if s.DepartureFromCoplanar() < geom.LengthEps {
		return 0
	}
	d := 0.0
	for _, q := range [...]geom.Vector{
		tr.A.Plus(tr.B).ScaledBy(0.5), tr.B.Plus(tr.C).ScaledBy(0.5), tr.C.Plus(tr.A).ScaledBy(0.5),
		tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3),
	} {
		d = math.Max(d, s.Project(q, 0).Dist)
	}
	return d
}

// meet reports whether the solids of a and b, whose meshes meet, are
// shown to share a point by their surfaces: one found by following a
// place the meshes cross onto the two surfaces there, that lies outside
// neither solid (clearancePart.depth). Where it says no the two may
// meet all the same.
func meet(a, b *clearancePart) bool {
	shared := func(q geom.Vector) bool {
		return a.depth(q) >= -geom.LengthEps && b.depth(q) >= -geom.LengthEps
	}
	found, tried := false, 0
	a.tree.Crossings(b.tree, func(ia, ib int, at geom.Vector) bool {
		tried++
		pa, pb, _ := follow(a, b, a.surface(a.tree.Triangle(ia).Tag), b.surface(b.tree.Triangle(ib).Tag), at, at)
		found = shared(pa.Plus(pb).ScaledBy(0.5)) || shared(at)
		return !found && tried < crossingsTried
	})
	return found
}

// finer is the part meshed at a quarter of the chord tolerance, its
// curves in twice the segments; p itself where it has no surfaces.
func (p *clearancePart) finer() *clearancePart {
	if p.shell == nil {
		return p
	}
	p.check()
	t := p.shell.Tol
	fine := srf.Tol(t.ChordTolMm()/4, 2*t.MaxSegments()).WithMesher(t.Mesher()).WithAngle(t.AngleDeg())
	sh := p.shell.FollowedAt(fine).Clone()
	sh.SetTolerance(fine)
	f := newClearancePart(p.g, &sh, p.stop)
	if p.solid == 0 {
		return f
	}
	solids := shellSolids(f)
	if len(solids) < p.solid {
		return p
	}
	return solids[p.solid-1]
}

// finerGap is the nearest points of a and b, whose meshes meet at n,
// with the parts they were found on: where the two aren't shown to meet,
// both meshed finer until they come apart or finerGaps is spent.
func finerGap(a, b *clearancePart, n srf.MeshNearest, limit float64) (*clearancePart, *clearancePart, srf.MeshNearest, bool) {
	for range finerGaps {
		if a.tree.Len()+b.tree.Len() > finerGapTriangles || meet(a, b) {
			break
		}
		fa, fb := a.finer(), b.finer()
		if fa == a && fb == b {
			break
		}
		a, b = fa, fb
		var ok bool
		if n, ok = a.tree.Nearest(b.tree, limit+a.strays()+b.strays()); !ok || n.Dist > 0 {
			return a, b, n, ok
		}
	}
	return a, b, n, true
}

// buried is which of the nearest points pa on sa and pb on sb of two
// parts lies straight in from the other's surface, if one does: nothing
// of either part is between them, so it is in the other's material, a
// point of both parts.
func buried(sa, sb *srf.SSurface, pa, pb geom.Vector) (geom.Vector, bool) {
	in := func(s *srf.SSurface, p, q geom.Vector) bool {
		if s == nil {
			return false
		}
		uv := s.Project(p, 0)
		n, d := s.NormalAt(uv.U, uv.V), q.Minus(p)
		return n.Dot(d) < -0.99*n.Magnitude()*d.Magnitude()
	}
	switch {
	case pa.Minus(pb).Magnitude() <= geom.LengthEps:
		return pa, false
	case in(sa, pa, pb):
		return pb, true
	case in(sb, pb, pa):
		return pa, true
	}
	return pa, false
}

// enclosed is a point of a and b where one, or a solid of it, lies wholly
// inside the other, their meshes apart and straying tol together.
func enclosed(a, b *clearancePart, tol float64) (geom.Vector, bool) {
	alo, ahi := a.tree.Bounds()
	blo, bhi := b.tree.Bounds()
	if !boxesMeet(alo, ahi, blo, bhi) {
		return geom.Vector{}, false
	}
	if at, in := a.enclosedIn(b, tol); in {
		return at, true
	}
	return b.enclosedIn(a, tol)
}

// enclosedIn is a point of a piece of p that lies wholly inside o, if one
// does. The meshes don't cross, so one corner of a piece tells on which
// side of o's all of it is; a piece in o's mesh by less than tol
// everywhere may still be outside its surfaces, and isn't taken.
func (p *clearancePart) enclosedIn(o *clearancePart, tol float64) (geom.Vector, bool) {
	if p.pieces == nil {
		p.check()
		p.pieces = meshPieces(&p.mesh)
	}
	for k := range p.pieces {
		p.check()
		trs := p.pieces[k].Triangles
		if !o.tree.Encloses(trs[0].A) {
			continue
		}
		for i := range trs {
			if d, _, _ := o.tree.NearestPoint(trs[i].A); d <= tol {
				continue
			}
			if s := p.surface(trs[i].Tag); s != nil {
				return s.Project(trs[i].A, 0).P, true
			}
			return trs[i].A, true
		}
	}
	return geom.Vector{}, false
}
