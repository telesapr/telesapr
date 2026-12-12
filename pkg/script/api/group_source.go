package api

import "github.com/telesapr/telesapr/pkg/sketch"

// Source is the group a feature is made from: the sketch of an
// extrusion, a lathe, a revolve, a helix, a sweep or a wrap, or the
// group a step and repeat, a pattern along a path or a mirror copies. It
// fails for any other group: a fillet, a chamfer and a shell work on the
// whole solid before them, and a loft has profiles.
func (g Group) Source() (source Group) {
	g.d.read(func(sk *sketch.Sketch) {
		group := g.get(sk)
		if !group.HasSource() {
			fail("Source is for a group made from one other, and %s is not", groupDescription(group))
		}
		source = Group{g.d, group.OpA}
	})
	return source
}

// SetSource makes a feature from source instead of the group it is made
// from now: an extrusion, a lathe, a revolve, a helix, a sweep or a wrap
// from another sketch of closed loops in a workplane, a step and repeat,
// a pattern along a path or a mirror from another group. The source must
// come before the feature. All else stays: the depth, the axis, the
// path, the plane, the copies' steps; an extrusion goes along the normal
// of the new sketch's workplane. A source the feature can't be made from
// fails and nothing changes; for copies that is one with another
// group's solid between it and them. What later groups refer to in what
// the feature made of the old source is reported as broken
// (Features.BrokenReferences), or is those groups' problem.
func (g Group) SetSource(source Group) {
	g.d.changeFrom(g, func(sk *sketch.Sketch) {
		if err := sk.SetGroupSource(g.get(sk).H, source.get(sk).H); err != nil {
			fail("%v", err)
		}
	})
}

// changeFrom is change for a change of group g that is tried on the
// model before it: the groups up to g are made first, where an earlier
// change left them to be made, so that it is tried on them as they are
// now.
func (d *Doc) changeFrom(g Group, fn func(sk *sketch.Sketch)) {
	d.readSolidOf(g.H, func(*sketch.Sketch) {})
	d.change(fn)
}
