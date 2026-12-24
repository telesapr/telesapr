package sketch

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// This file works out what a delete takes with it before it is made, by
// the rules the regeneration prunes by (PruneOrphans, PruneGroups and
// PruneRequestsAndConstraints), from the stored model alone.

// Taken is what goes with a delete besides what was asked to go: the
// groups in history order, and the requests and constraints of groups
// that stay, in the order of their lists.
type Taken struct {
	Groups      []core.HGroup
	Requests    []core.HRequest
	Constraints []core.HConstraint
}

// None reports whether nothing else goes.
func (t *Taken) None() bool {
	return len(t.Groups) == 0 && len(t.Requests) == 0 && len(t.Constraints) == 0
}

// Names describes what goes, as the property browser lists it.
func (t *Taken) Names(sk *Sketch) []string {
	var names []string
	for _, h := range t.Groups {
		names = append(names, sk.Group(h).DescriptionString())
	}
	for _, h := range t.Requests {
		names = append(names, sk.Request(h).DescriptionString())
	}
	for _, h := range t.Constraints {
		names = append(names, sk.Constraint(h).DescriptionString())
	}
	return names
}

// DeleteTakes is what else goes when groups and requests are deleted:
// what was made on them, and what was made on that. A constraint that
// only joins, or holds a line level or upright, is left out: one goes
// with nearly every line, and nobody misses it.
func (sk *Sketch) DeleteTakes(groups []core.HGroup, requests []core.HRequest) Taken {
	d := deletion{sk: sk,
		groups:   make(map[core.HGroup]bool),
		requests: make(map[core.HRequest]bool),
		copies:   make(map[core.HGroup]map[uint32]core.HEntity)}
	for _, h := range requests {
		d.requests[h] = true
	}

	var t Taken
	// A group refers only to groups before it, so one pass in history
	// order finds all.
	for _, h := range sk.orderedGroups() {
		switch {
		case slices.Contains(groups, h):
			d.groups[h] = true
			continue
		case d.takesGroup(sk.Group(h)):
			d.groups[h] = true
			t.Groups = append(t.Groups, h)
			continue
		}
		for i := range sk.Requests {
			r := &sk.Requests[i]
			if r.Group == h && !d.requests[r.H] && d.gone(r.Workplane) {
				d.requests[r.H] = true
				t.Requests = append(t.Requests, r.H)
			}
		}
	}
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if d.groups[c.Group] || onlyJoins(c) {
			continue
		}
		if slices.ContainsFunc([]core.HEntity{c.Workplane, c.PtA, c.PtB, c.EntityA, c.EntityB, c.EntityC, c.EntityD}, d.gone) {
			t.Constraints = append(t.Constraints, c.H)
		}
	}
	return t
}

// onlyJoins reports whether c joins two points or holds a line level or
// upright, and no more.
func onlyJoins(c *core.Constraint) bool {
	return c.Type == core.ConstraintPointsCoincident || c.Type == core.ConstraintHorizontal || c.Type == core.ConstraintVertical
}

// deletion is a delete being worked out: what is gone so far.
type deletion struct {
	sk       *Sketch
	groups   map[core.HGroup]bool
	requests map[core.HRequest]bool
	// copies is, for a group, the entity each of its copies was made of,
	// by the copy's number in the group.
	copies map[core.HGroup]map[uint32]core.HEntity
}

// takesGroup reports whether group g goes for want of what it is made
// of. Its edges, its profiles between and its faces are not among that:
// it stays without them, and says what it lacks.
func (d *deletion) takesGroup(g *Group) bool {
	return d.groups[g.OpA] || d.gone(g.Predef.Origin) || d.gone(g.Predef.EntityB) || d.gone(g.Predef.EntityC)
}

// gone reports whether entity he goes: with its request, with its group,
// or with the entity it is a copy of.
func (d *deletion) gone(he core.HEntity) bool {
	for he != core.NoEntity && he != core.FreeIn3D {
		if he.IsFromRequest() {
			h := he.Request()
			if d.requests[h] {
				return true
			}
			r := d.sk.Request(h)
			return r != nil && d.groups[r.Group]
		}
		if d.groups[he.Group()] {
			return true
		}
		he = d.source(he)
	}
	return false
}

// source is the entity that he, one of a group's, is a copy of, or no
// entity. A linked part's copies are of the entities of its own file.
func (d *deletion) source(he core.HEntity) core.HEntity {
	h := he.Group()
	from, ok := d.copies[h]
	if !ok {
		from = make(map[uint32]core.HEntity)
		if g := d.sk.Group(h); g != nil && g.Type != GroupLinked {
			for k, id := range g.Remap {
				from[h.Entity(int(id.V)).V] = k.Input
			}
		}
		d.copies[h] = from
	}
	return from[he.V]
}
