package sketch

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// The clearance between parts (item 14 of doc/dev-notes/modelling_upgrades.md).
// The parts are the interference check's (assemblyParts). Two parts'
// gap is first the least distance between their meshes, which is
// within what the two stray from their surfaces of the true one: the
// chord tolerance, or more where a curve ran out of segments
// (clearancePart.strays). Where both parts have
// shells, the nearest points are then followed onto the two surfaces
// the triangles there stand for, and kept where they stay on the
// parts, near their meshes; the gap is then between points of the
// solids, and the tolerance says how far the true one may still be
// below it. Meshes that cross may be of parts that don't, a pin in a
// bore wider than it by less than the chords sag: unless the surfaces
// show that the parts meet, they are then meshed finer
// (clearance_cross.go). Where only one
// part has a shell, the other's point is
// followed on its triangles, which are its geometry. A part that is
// several solids, as a linked assembly, is one part to Clearances and
// its solids to ClearancesWithin, which also finds the gaps between
// them; a mesh's pieces are its solids there.

// Clearance is the gap between two parts: the groups that made them,
// the least distance between them, 0 where they touch or overlap, and
// the nearest points of each.
type Clearance struct {
	A, B   core.HGroup
	Gap    float64
	PA, PB geom.Vector
	// Tolerance is how far the true gap may be from Gap: how far the
	// two meshes it was found on stray from their surfaces, more where
	// the points followed onto the surfaces moved it.
	Tolerance float64
	// Refined is set when PA and PB were followed onto the parts'
	// surfaces, so that they lie on the solids rather than on their
	// meshes.
	Refined bool
	// SolidA and SolidB are which solid of each part the gap is to,
	// counted from 1, where ClearancesWithin took a part of several
	// solids by its solids; 0 for the whole part.
	SolidA, SolidB int
}

// clearancePart is a part's mesh, its tree, and its shell and the
// surface of each triangle, where it has one.
type clearancePart struct {
	g     core.HGroup
	solid int
	shell *srf.SShell
	mesh  srf.SMesh
	tree  *srf.MeshTree
	chord float64
	// stray is how far the mesh was found to stray from the surfaces
	// (strays), -1 before it was measured.
	stray float64
	// pieces are the mesh's (meshPieces), nil before they were asked for
	// (enclosedIn).
	pieces []srf.SMesh
	// stop ends the check the part is in, by panicking, once its context
	// is done (untilDone); nil for a check that can't be stopped.
	stop func()
}

// check calls the part's stop, if it has one.
func (p *clearancePart) check() {
	if p.stop != nil {
		p.stop()
	}
}

// newClearancePart is the part of group hg with shell sh, its triangles
// tagged by their surfaces.
// A stop, where not nil, is also the one sh was given (stoppable).
func newClearancePart(hg core.HGroup, sh *srf.SShell, stop func()) *clearancePart {
	p := &clearancePart{g: hg, shell: sh, chord: sh.Tol.ChordTolMm(), stray: -1, stop: stop}
	for i, m := range sh.TriangulateBySurface() {
		for _, tr := range m.Triangles {
			tr.Tag = i
			p.mesh.Triangles = append(p.mesh.Triangles, tr)
		}
	}
	p.tree = srf.NewMeshTreeBy(&p.mesh, stop)
	return p
}

// clearanceParts are the parts of the model up to group upTo, with
// shells or as meshes: a part with no shell is taken by its triangles,
// which are its geometry, so its chord tolerance is 0.
// With bySolid, a part of several solids is taken by its solids, a
// shell's and a mesh's pieces with each hollow's inside kept with the
// piece round it (clearance_solids.go).
func (sk *Sketch) clearanceParts(upTo core.HGroup, bySolid bool, stop func()) []*clearancePart {
	parts, meshes, before := sk.assemblyParts(upTo, stop)
	var out []*clearancePart
	// A solid before the assembly made as triangles has no shell to be a
	// part by, and is one by its mesh, first, as MassProperties takes it.
	for _, mp := range meshes {
		if before != nil && mp.g == before.H {
			out = append(out, meshClearancePart(mp.g, bySolid, &mp.mesh, stop)...)
		}
	}
	for _, p := range parts {
		cp := newClearancePart(p.g, p.shell, stop)
		if bySolid {
			if solids := shellSolids(cp); solids != nil {
				out = append(out, solids...)
				continue
			}
		}
		out = append(out, cp)
	}
	for _, mp := range meshes {
		if before == nil || mp.g != before.H {
			out = append(out, meshClearancePart(mp.g, bySolid, &mp.mesh, stop)...)
		}
	}
	return out
}

// meshClearancePart is the part of group hg made of the triangles of m,
// which it takes; with bySolid, its solids, where it is several.
func meshClearancePart(hg core.HGroup, bySolid bool, m *srf.SMesh, stop func()) []*clearancePart {
	mp := &clearancePart{g: hg, stop: stop}
	mp.mesh.Triangles = append(mp.mesh.Triangles, m.Triangles...)
	for i := range mp.mesh.Triangles {
		mp.mesh.Triangles[i].Tag = -1
	}
	if bySolid {
		if solids := meshSolids(mp); solids != nil {
			return solids
		}
	}
	mp.tree = srf.NewMeshTreeBy(&mp.mesh, stop)
	return []*clearancePart{mp}
}

// Clearances are the gaps between the parts of the model up to group
// upTo that are less than below, the nearest first; a below of 0 or
// less lists every pair's. Parts that touch or overlap have a gap of 0:
// Interferences tells which overlap.
func (sk *Sketch) Clearances(upTo core.HGroup, below float64) []Clearance {
	// Never stopped, so without an error.
	found, _ := sk.ClearancesContext(context.Background(), upTo, below)
	return found
}

// ClearancesWithin is Clearances with each part of several solids, as a
// linked assembly or a part a cut parted, taken by its solids, and a
// mesh by its pieces: the gaps
// between the solids of one part are listed too, and a gap to such a
// part says which of its solids it is to.
func (sk *Sketch) ClearancesWithin(upTo core.HGroup, below float64) []Clearance {
	found, _ := sk.ClearancesWithinContext(context.Background(), upTo, below)
	return found
}

// run is the work of ClearancesContext, ended by stop where it isn't
// nil, ck what it found and how far it came.
func (ck *clearanceCheck) run(sk *Sketch, upTo core.HGroup, below float64, bySolid bool, stop func()) {
	limit := below
	if limit <= 0 {
		limit = math.Inf(1)
	}
	parts := sk.clearanceParts(upTo, bySolid, stop)
	ck.pairs = len(parts) * (len(parts) - 1) / 2
	defer func() {
		// Where the check is stopped the pairs done are still in order.
		slices.SortStableFunc(ck.found, func(x, y Clearance) int { return cmp.Compare(x.Gap, y.Gap) })
	}()
	for i := range parts {
		for j := i + 1; j < len(parts); j++ {
			parts[i].check()
			if c, ok := clearanceOf(parts[i], parts[j], limit); ok {
				ck.found = append(ck.found, c)
			}
			ck.done++
		}
	}
}

// clearanceOf is the gap between parts a and b, if it is less than
// limit.
func clearanceOf(a, b *clearancePart, limit float64) (Clearance, bool) {
	tol := a.strays() + b.strays()
	// A pair the meshes put a little past the limit may still be inside
	// it.
	n, ok := a.tree.Nearest(b.tree, limit+tol)
	if ok && n.Dist == 0 {
		a, b, n, ok = finerGap(a, b, n, limit)
		tol = a.strays() + b.strays()
	}
	c := Clearance{A: a.g, B: b.g, Gap: n.Dist, PA: n.PA, PB: n.PB, Tolerance: tol, SolidA: a.solid, SolidB: b.solid}
	if !ok || n.Dist > 0 {
		// The meshes are apart, past the limit too, where one part is deep
		// inside the other.
		if at, in := enclosed(a, b, tol); in {
			c.Gap, c.PA, c.PB, c.Tolerance = 0, at, at, 0
			c.Refined = a.shell != nil || b.shell != nil
			return c, true
		}
	}
	if !ok {
		return Clearance{}, false
	}
	if n.Dist > 0 && (a.shell != nil || b.shell != nil) {
		c.refine(a, b, n)
	}
	if c.Gap >= limit {
		return Clearance{}, false
	}
	return c, true
}

// refine follows the nearest points of two parts' meshes onto the
// surfaces their triangles stand for, and keeps the nearest pair of
// points that stay on the parts. The nearest points of two meshes are
// often on an edge of each, between triangles of two surfaces, so each
// surface about each point is tried.
func (c *Clearance) refine(a, b *clearancePart, n srf.MeshNearest) {
	best := math.Inf(1)
	var bpa, bpb geom.Vector
	var sa, sb *srf.SSurface
	for _, ia := range surfacesAt(a, n.PA) {
		for _, ib := range surfacesAt(b, n.PB) {
			pa, pb, ok := follow(a, b, a.surface(ia), b.surface(ib), n.PA, n.PB)
			if gap := pa.Minus(pb).Magnitude(); ok && gap < best {
				best, bpa, bpb, sa, sb = gap, pa, pb, a.surface(ia), b.surface(ib)
			}
		}
	}
	if math.IsInf(best, 1) || math.Abs(best-n.Dist) > c.Tolerance+geom.LengthEps {
		return
	}
	if at, in := buried(sa, sb, bpa, bpb); in {
		// A pin pressed in a bore short of both its ends: no surface of
		// one crosses the other's, and the parts overlap all the same.
		c.Gap, c.PA, c.PB, c.Refined = 0, at, at, true
		return
	}
	// The true gap is no more than that between two points of the solids,
	// and no less than the meshes' less what they stray.
	c.Tolerance = max(best-(n.Dist-c.Tolerance), 0)
	c.Gap, c.PA, c.PB, c.Refined = best, bpa, bpb, true
}

// surface is the surface at place i of the part's shell, or nil for a
// part with none.
func (p *clearancePart) surface(i int) *srf.SSurface {
	if p.shell == nil || i < 0 {
		return nil
	}
	return &p.shell.Surface[i]
}

// surfacesAt are the surfaces, by their places in the part's shell, of
// the triangles of its mesh at p; -1 alone for a part with no shell.
func surfacesAt(p *clearancePart, at geom.Vector) []int {
	if p.shell == nil {
		return []int{-1}
	}
	var found []int
	for _, i := range p.tree.Within(at, geom.LengthEps) {
		if s := p.tree.Triangle(i).Tag; !slices.Contains(found, s) {
			found = append(found, s)
		}
	}
	return found
}

// follow moves pa and pb, each in turn, to the point of its surface
// nearest the other, until they stop, and reports whether they did and
// stayed on the parts: near their meshes, within what those stray.
// A point that has run off its face, past a trim, onto the rest of its
// surface, is far from the mesh. A nil surface is the part's mesh, and
// its point the nearest of its triangles'.
func follow(a, b *clearancePart, sa, sb *srf.SSurface, pa, pb geom.Vector) (geom.Vector, geom.Vector, bool) {
	onto := func(p *clearancePart, s *srf.SSurface, q geom.Vector) geom.Vector {
		if s == nil {
			_, _, at := p.tree.NearestPoint(q)
			return at
		}
		return s.Project(q, 0).P
	}
	for range 50 {
		a.check()
		qa := onto(a, sa, pb)
		qb := onto(b, sb, qa)
		moved := qa.Minus(pa).Magnitude() + qb.Minus(pb).Magnitude()
		pa, pb = qa, qb
		if moved < 1e-9 {
			da, _, _ := a.tree.NearestPoint(pa)
			db, _, _ := b.tree.NearestPoint(pb)
			return pa, pb, da <= a.strays()+geom.LengthEps && db <= b.strays()+geom.LengthEps
		}
	}
	return pa, pb, false
}
