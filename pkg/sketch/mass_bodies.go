package sketch

import (
	"fmt"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Which material each piece of the model is of (mass.go). The groups
// are gone through in order, as the solid was made, and beside the solid
// so far a list of its bodies is kept: one until a group is assembled
// onto it, and one more for each assembled group. A body is a whole
// solid and the parts of it that are of another material than the one
// it was started in. What belongs to the starting material is the rest:
// nothing is cut out for it, and the volumes add up to the whole's.
//
// A solid joined by a union keeps the whole of its volume: what it
// shares with the solid it is joined to is of the material joined last,
// as a face the two share is of the colour of the one joined last
// (srf's union keeps the second solid's). A pin joined to a plate it was
// drawn through is a whole pin, in a plate with a hole.
//
// A cut, or an intersection, is made of each part of another material
// as of the whole. A feature that edits the solid in place, a fillet, a
// chamfer or a shell, leaves of each part what of it is in the result;
// where it fills in, what is new is no part's, goes to the starting
// material with the rest, and is said (massBody.loose). Where a Boolean
// fails, the body is taken at the mean density it had, and that is
// said.

// massMaterial is what a solid weighs by.
type massMaterial struct {
	// by is the group that gives the density, or that made the solid
	// where none is given.
	by core.HGroup
	// density in g/cm³, 0 for none set; for a linked model of several,
	// or of some with none set, the mean.
	density float64
	// mixed is set for a linked model of several densities. Its mass is
	// spread as off says and not evenly: off are the moments of the
	// solid less those it would have at the mean density, and volume the
	// solid's, to tell whether all of it is there.
	mixed  bool
	off    moments
	volume float64
	// unset is set for a linked model with a part none is set for, and
	// approx for one whose own masses are approximate.
	unset, approx bool
}

// same reports whether two solids of one body are one material.
func (m massMaterial) same(o massMaterial) bool {
	return !m.mixed && !o.mixed && m.density == o.density
}

// massPiece is a part of a body that is of a material of its own.
type massPiece struct {
	solid *massSolid
	mat   massMaterial
}

// massBody is a body of the model so far.
type massBody struct {
	// by is the last group that made its solid, before a group was
	// assembled onto it.
	by     core.HGroup
	whole  *massSolid
	start  massMaterial
	pieces []massPiece
	// last is the density last set among the groups that made it, which
	// one with none set takes, and cut the density set on a group that
	// cuts it, which counts where no other is.
	last, cut massMaterial
	// loose is volume whose material isn't known, in mm³, and notes say
	// why.
	loose float64
	notes []string
}

// massModel is the bodies of the model so far.
type massModel struct {
	bodies []*massBody
	// assembled is set once a group was assembled into the model, be it
	// its first solid.
	assembled bool
	// edited is set when a group changed bodies that stand side by side,
	// so that they may not add up to the model.
	edited bool
}

// massWalk goes through the groups in order.
type massWalk struct {
	sk *Sketch
	ix groupLinks
	at map[core.HGroup]*massModel
}

// massModel is the bodies of the model up to group upTo. The model must
// have been generated.
func (sk *Sketch) massModel(upTo core.HGroup) *massModel {
	w := &massWalk{sk: sk, ix: newGroupLinks(sk), at: map[core.HGroup]*massModel{}}
	for _, hg := range sk.GroupOrder {
		if g := w.ix.group[hg]; g != nil {
			w.at[hg] = w.step(g)
		}
		if hg == upTo {
			break
		}
	}
	return w.after(w.ix.group[upTo])
}

// after is the model after group g, with none before the first.
func (w *massWalk) after(g *Group) *massModel {
	if g != nil {
		if m := w.at[g.H]; m != nil {
			return m
		}
	}
	return &massModel{}
}

// step is the model after g, as GenerateShellAndMesh makes its solid.
func (w *massWalk) step(g *Group) *massModel {
	if g.SuppressedBy.V != 0 {
		return w.after(w.ix.prev[g.H])
	}
	before := w.after(w.ix.runningMeshGroup(g))
	src := g
	switch g.Type {
	case GroupTranslate, GroupRotate, GroupMirror, GroupPathPattern:
		// A copy is combined as its source is, with what was before the
		// source.
		src = w.ix.group[g.OpA]
		if src == nil {
			return before
		}
	}
	running := &massSolid{shell: &g.RunningShell, tris: &g.RunningMesh}
	own := &massSolid{shell: &g.ThisShell, tris: &g.ThisMesh}
	switch {
	case g.Type == GroupMirror && g.mirrorsSolid(w.sk):
		from := w.after(src)
		if g.Suppress || src.Suppress || own.empty() {
			return from
		}
		return from.mirrored(g, w.sk, running, src.MeshCombine == CombineAssemble)
	case own.empty() || g.Suppress:
		return before
	case g.blendsSolid() || g.Type == GroupWrap:
		if g.Problem.Msg != "" {
			// It let the solid so far through.
			return before
		}
		if g.blendsSolid() {
			return before.edit(g, w.sk, running)
		}
	}
	mat := w.material(g, own)
	switch src.MeshCombine {
	case CombineAssemble:
		next := before.assemble(g, own, mat)
		next.assembled = true
		return next
	case CombineUnion:
		if g.Type == GroupWrap && len(before.bodies) == 1 {
			// The band reaches a little way into the face it stands on,
			// only so that the two join: that much stays the face's.
			if up, ok := own.less(before.bodies[0].whole); ok {
				own = up
			}
		}
		return before.join(g, w.sk, running, own, mat)
	default:
		return before.cut(g, w.sk, running, own, src.MeshCombine == CombineIntersection, mat)
	}
}

// blendsSolid reports whether the group, a fillet, a chamfer or a shell, edits the solid so far in
// place, its own solid being the whole of the result.
func (g *Group) blendsSolid() bool {
	return g.Type == GroupFillet || g.Type == GroupShell || g.Type == GroupChamfer
}

// material is what the solid own of group g weighs by: its density, a
// link's file's where the link has none of its own, a copy's source's.
func (w *massWalk) material(g *Group, own *massSolid) massMaterial {
	switch {
	case g.Density > 0 && g.HasDensity():
		return massMaterial{by: g.H, density: g.Density}
	case g.Type == GroupLinked:
		return g.linkedMaterial(w.sk, own)
	case g.HasDensity():
		return massMaterial{by: g.H}
	}
	src := w.ix.group[g.OpA]
	if src == nil {
		return massMaterial{by: g.H}
	}
	var mat massMaterial
	if src.blendsSolid() {
		// A copy of a fillet is one of the whole solid it made.
		mat = w.after(src).asOne(src.H, w.sk)
	} else {
		mat = w.material(src, &massSolid{shell: &src.ThisShell, tris: &src.ThisMesh})
	}
	if !mat.mixed {
		return mat
	}
	off, n := moments{}, 0.0
	g.eachPlacement(w.sk, func(t geom.Vector, q geom.Quaternion, scale float64) {
		off = off.plus(mat.off.moved(t, q, scale), 1)
		n++
	})
	mat.off, mat.volume = off, mat.volume*n
	return mat
}

// linkedMaterial is what the solid own of link group g weighs by when
// the link has no density of its own: what its file says.
func (g *Group) linkedMaterial(sk *Sketch, own *massSolid) massMaterial {
	f := g.LinkMaterial
	if !f.Mixed {
		return massMaterial{by: g.H, density: f.Density}
	}
	t, q := g.placement(sk)
	mean := f.Mean()
	mat := massMaterial{by: g.H, density: mean, mixed: true, unset: f.Unset, approx: f.Approximate, volume: own.volume()}
	of := momentsAbout(f.Mass, f.CenterOfMass, f.Inertia).moved(t, q, g.Scale)
	mat.off = of.plus(momentsOf(own.measure(), mean), -1)
	return mat
}

// eachPlacement calls f with where a step and repeat, a mirror of its
// source's own solid or a pattern puts each copy of its source.
func (g *Group) eachPlacement(sk *Sketch, f func(t geom.Vector, q geom.Quaternion, scale float64)) {
	switch g.Type {
	case GroupTranslate, GroupRotate:
		n, a0 := g.stepsOf()
		for a := a0; a < n; a++ {
			t, q := g.stepTransform(sk, a, n)
			f(t, q, 1)
		}
	case GroupMirror:
		if !g.SkipFirst {
			f(geom.Vector{}, geom.QuaternionIdentity, 1)
		}
		t, q := g.mirrorTransform(sk)
		f(t, q, -1)
	case GroupPathPattern:
		ms, err := g.patternMotions(sk)
		if err != nil {
			return
		}
		for _, m := range ms {
			f(m.T, m.Q, 1)
		}
	}
}

// clone is a copy of the body to change.
func (b *massBody) clone() *massBody {
	c := *b
	c.pieces, c.notes = slices.Clone(b.pieces), slices.Clone(b.notes)
	return &c
}

func (m *massModel) clone() *massModel {
	c := &massModel{assembled: m.assembled, edited: m.edited, bodies: make([]*massBody, len(m.bodies))}
	for i, b := range m.bodies {
		c.bodies[i] = b.clone()
	}
	return c
}

func (b *massBody) note(format string, args ...any) {
	b.notes = append(b.notes, fmt.Sprintf(format, args...))
}

// newMassBody is a body of one solid.
func newMassBody(by core.HGroup, s *massSolid, mat massMaterial) *massBody {
	b := &massBody{by: by, whole: s, start: mat}
	if !mat.mixed && mat.density > 0 {
		b.last = mat
	}
	return b
}

// assemble puts the solid of g beside the bodies there are.
func (m *massModel) assemble(g *Group, own *massSolid, mat massMaterial) *massModel {
	c := m.clone()
	c.bodies = append(c.bodies, newMassBody(g.H, own, mat))
	return c
}

// join unites the solid of g with the model.
func (m *massModel) join(g *Group, sk *Sketch, running, own *massSolid, mat massMaterial) *massModel {
	if len(m.bodies) == 0 {
		return m.assemble(g, own, mat)
	}
	c := m.clone()
	if len(c.bodies) > 1 {
		// Joined to solids that stand side by side it is a body of its
		// own, which they give way to.
		c.edited = true
		for _, b := range c.bodies {
			b.cutBy(g, sk, own, false)
		}
		c.bodies = append(c.bodies, newMassBody(g.H, own, mat))
		return c
	}
	b := c.bodies[0]
	b.by = g.H
	if !mat.mixed {
		switch {
		case mat.density == 0 && b.last.density > 0:
			mat = b.last
		case mat.density > 0:
			if !b.start.mixed && b.start.density == 0 {
				// The first density set is that of the groups before it
				// too.
				b.start = mat
			}
			for i := range b.pieces {
				if p := &b.pieces[i].mat; !p.mixed && p.density == 0 {
					*p = mat
				}
			}
			b.last = mat
		}
	}
	b.cutPieces(g, sk, own, false)
	b.whole = running
	if !mat.same(b.start) {
		b.pieces = append(b.pieces, massPiece{own, mat})
	}
	return c
}

// cut takes the solid of g from the model, or keeps what of it is in
// that solid with intersect. A density set on g counts for the body only
// where no other is.
func (m *massModel) cut(g *Group, sk *Sketch, running, own *massSolid, intersect bool, mat massMaterial) *massModel {
	c := m.clone()
	if len(c.bodies) > 1 {
		c.edited = true
		for _, b := range c.bodies {
			b.cutBy(g, sk, own, intersect)
		}
		return c
	}
	for _, b := range c.bodies {
		b.by = g.H
		if !mat.mixed && mat.density > 0 {
			b.cut = mat
		}
		b.cutPieces(g, sk, own, intersect)
		b.whole = running
	}
	return c
}

// cutBy cuts one body of several by the solid tool of g.
func (b *massBody) cutBy(g *Group, sk *Sketch, tool *massSolid, intersect bool) {
	b.cutPieces(g, sk, tool, intersect)
	cut, ok := b.whole.combined(tool, intersect)
	if !ok {
		b.loose += min(b.whole.volume(), tool.volume())
		b.note("%s could not be cut from it, and it is weighed uncut", sk.GroupName(g.H))
		return
	}
	b.whole = cut
}

// combined is s without t, or what of it is in t.
func (s *massSolid) combined(t *massSolid, intersect bool) (*massSolid, bool) {
	if intersect {
		return s.within(t)
	}
	return s.less(t)
}

// cutPieces cuts the pieces of a body, before its whole is changed.
func (b *massBody) cutPieces(g *Group, sk *Sketch, tool *massSolid, intersect bool) {
	b.changePieces(g, sk, func(s *massSolid) (*massSolid, bool) { return s.combined(tool, intersect) })
}

// changePieces changes each piece as f does, and takes the body at its
// mean density where f fails.
func (b *massBody) changePieces(g *Group, sk *Sketch, f func(*massSolid) (*massSolid, bool)) {
	var kept []massPiece
	for _, p := range b.pieces {
		s, ok := f(p.solid)
		if !ok {
			b.blend(g, sk)
			return
		}
		if !s.empty() {
			kept = append(kept, massPiece{s, p.mat})
		}
	}
	b.pieces = kept
}

// blend takes the body at the mean density it had before g, whose effect
// on its materials could not be found.
func (b *massBody) blend(g *Group, sk *Sketch) {
	one := b.asOne(g.H, sk)
	b.start = massMaterial{by: g.H, density: one.density, unset: one.unset, approx: true}
	b.last, b.pieces = b.start, nil
	b.loose += b.whole.volume()
	b.note("which of its materials %s changed could not be found: it is taken at %.4g g/cm³, the mean before it",
		sk.GroupName(g.H), one.density)
}

// edit changes the bodies as a group that edited the solid in place
// did, to the solid running.
func (m *massModel) edit(g *Group, sk *Sketch, running *massSolid) *massModel {
	c := m.clone()
	one := len(c.bodies) == 1
	c.edited = c.edited || !one
	for _, b := range c.bodies {
		var filled float64
		if one && len(b.pieces) > 0 {
			filled = running.filled(b.whole)
		}
		b.changePieces(g, sk, func(s *massSolid) (*massSolid, bool) { return s.inResult(running) })
		if one {
			b.by = g.H
			b.whole = running
			if len(b.pieces) > 0 && filled > massNotice(running.volume()) {
				b.loose += filled
				b.note("%s filled in %.4g mm³, taken as of %s", sk.GroupName(g.H), filled, sk.GroupName(b.start.by))
			}
			continue
		}
		if in, ok := b.whole.inResult(running); ok {
			b.whole = in
		} else {
			b.loose += b.whole.volume()
			b.note("what %s changed of it could not be found, and it is weighed as before it", sk.GroupName(g.H))
		}
	}
	return c
}

// massNotice is the volume from which one whose material is not known
// is told of, in a solid of volume v.
func massNotice(v float64) float64 { return 1e-6 + 1e-5*v }

// mirrored is the model with its reflection by the mirror g, joined to
// it or assembled beside it, or alone (Group.SkipFirst). The reflection
// is joined last.
func (m *massModel) mirrored(g *Group, sk *Sketch, running *massSolid, assemble bool) *massModel {
	t, q := g.mirrorTransform(sk)
	c := m.clone()
	one := len(c.bodies) == 1
	c.edited = c.edited || !one
	for _, b := range c.bodies {
		whole := b.whole.moved(t, q, -1)
		var pieces []massPiece
		reflect := func(mat massMaterial) massMaterial {
			off := mat.off.moved(t, q, -1)
			if g.SkipFirst {
				mat.off = off
			} else {
				mat.off, mat.volume = mat.off.plus(off, 1), 2*mat.volume
			}
			return mat
		}
		for _, p := range b.pieces {
			mat := p.mat
			mat.off = mat.off.moved(t, q, -1)
			r := p.solid.moved(t, q, -1)
			if !g.SkipFirst && r.onlyShell() && p.solid.onlyShell() && srf.SameShell(p.solid.shell, r.shell) {
				// Symmetric about the plane: the reflection is itself.
				r = p.solid
			}
			pieces = append(pieces, massPiece{r, mat})
		}
		if !g.SkipFirst {
			same := func(a, b *massSolid) bool { return a == b }
			if !assemble {
				kept := b.pieces
				b.pieces = slices.DeleteFunc(slices.Clone(kept), func(p massPiece) bool {
					return slices.ContainsFunc(pieces, func(r massPiece) bool { return same(p.solid, r.solid) })
				})
				b.cutPieces(g, sk, whole, false)
			}
			pieces = append(b.pieces, pieces...)
		}
		b.start, b.pieces = reflect(b.start), pieces
		if one {
			b.by, b.whole = g.H, running
			continue
		}
		switch {
		case g.SkipFirst:
			b.whole = whole
		default:
			var all massSolid
			all.tris = &srf.SMesh{}
			if assemble {
				all.tris.MakeFromAssemblyOf(b.whole.mesh(), whole.mesh())
			} else {
				all.tris.MakeFromUnionOf(b.whole.mesh(), whole.mesh())
			}
			b.whole = &all
		}
	}
	return c
}
