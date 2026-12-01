package sketch

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// movesInMechanism reports whether group g is a part of a mechanism: a
// link flagged to move (Group.LinkMoves) that is not left out whole.
func movesInMechanism(g *Group) bool {
	return g != nil && g.Type == GroupLinked && g.LinkMoves && g.SuppressedBy.V == 0
}

// spanRole is what a group of a mechanism's span is to its solve.
type spanRole uint8

const (
	// rolePart is a part: a flagged link, solved with the other parts
	// as one system.
	rolePart spanRole = iota
	// roleBefore is a group that refers to no part, nor to a group
	// after them: solved alone, in its place, before the parts are, as
	// a group before the mechanism would be. A sketch with a datum, or
	// a link that doesn't move.
	roleBefore
	// roleAfter is a group that reads a part, a group after them or
	// the solid so far: made and solved in its place once the parts
	// are solved, holding them, as a group after the mechanism would
	// be. A sketch on a part's point, one on a face, a group that makes
	// a solid.
	roleAfter
)

// mechanismSpan is the run of the group order, indices lo to hi (hi
// past it), that one mechanism stands in: from its first part to its
// last, with what stands between them, and the role of each.
type mechanismSpan struct {
	lo, hi int
	roles  []spanRole
}

// role is the role of the group at index i of the group order, in s.
func (s *mechanismSpan) role(i int) spanRole { return s.roles[i-s.lo] }

// mechanismLayout is where the mechanisms of the group order stand,
// and the mates their systems take from the groups between their
// parts.
type mechanismLayout struct {
	spans []mechanismSpan
	// lent are the constraints of groups between parts that hold the
	// parts and nothing of their own group, each with the first part of
	// its mechanism, whose system solves them (solverGroupOf).
	lent map[core.HConstraint]core.HGroup
}

// spanAt is the span that index i of the group order stands in; nil
// for a group in no mechanism.
func (l *mechanismLayout) spanAt(i int) *mechanismSpan {
	for k := range l.spans {
		if s := &l.spans[k]; i >= s.lo && i < s.hi {
			return s
		}
	}
	return nil
}

// mechanismLayout finds the mechanisms of the group order. A mechanism
// starts at a flagged link and runs over the groups after it while
// each stands between parts, ending at its last part:
//
//   - A flagged link is a part, unless it refers to a group of the
//     span that waits for the parts (roleAfter), which it can't be
//     solved with: it ends the span.
//   - Any other group, left in, that refers to nothing after itself
//     stands between. It is roleAfter when it refers to a part or to
//     a roleAfter group, or reads the solid so far (a sketch on a face
//     or a datum, any group that makes a solid); otherwise roleBefore.
//   - A constraint of such a group that names a part and nothing of
//     its own group is a mate: it holds the parts, not the group, and
//     is lent to the parts' system. A mate names only parts, groups
//     before the span and roleBefore groups, which are solved by then,
//     and is lent only from a roleBefore group, whose params, the
//     mate's own among them, exist before the parts' solve. Any other
//     constraint that names a part and nothing of its own ends the
//     span, as it would hold a part only by being solved after it.
//
// The rule keeps each group's solve what it would be with the group
// moved before the mechanism (roleBefore) or after it (roleAfter), and
// a lent mate's what it would be in a part's group: only the order of
// the solids, the group order, is kept as it stands.
func (sk *Sketch) mechanismLayout() mechanismLayout {
	var l mechanismLayout
	var pos map[core.HGroup]int
	for i := 0; i < len(sk.GroupOrder); {
		if !movesInMechanism(sk.Group(sk.GroupOrder[i])) {
			i++
			continue
		}
		if pos == nil {
			pos = make(map[core.HGroup]int, len(sk.GroupOrder))
			for j, h := range sk.GroupOrder {
				pos[h] = j
			}
		}
		s, lent := sk.scanSpan(i, pos)
		l.spans = append(l.spans, s)
		for _, hc := range lent {
			if l.lent == nil {
				l.lent = make(map[core.HConstraint]core.HGroup)
			}
			l.lent[hc] = sk.GroupOrder[s.lo]
		}
		i = s.hi
	}
	return l
}

// scanSpan is the span that starts at the flagged link at index lo of
// the group order, pos the index of each group, and the mates lent to
// its parts.
func (sk *Sketch) scanSpan(lo int, pos map[core.HGroup]int) (mechanismSpan, []core.HConstraint) {
	roles := []spanRole{rolePart}
	role := map[core.HGroup]spanRole{sk.GroupOrder[lo]: rolePart}
	waits := false // a roleAfter group so far
	last := lo
	var lent, pending []core.HConstraint
	for j := lo + 1; j < len(sk.GroupOrder); j++ {
		h := sk.GroupOrder[j]
		g := sk.Group(h)
		if movesInMechanism(g) {
			if waits && slices.ContainsFunc(sk.DependenciesOf(g), func(d Dependency) bool {
				r, ok := role[d.Group]
				return ok && r == roleAfter
			}) {
				break
			}
			role[h] = rolePart
			roles = append(roles, rolePart)
			last = j
			lent, pending = append(lent, pending...), nil
			continue
		}
		r, mates, ok := sk.betweenRole(g, j, lo, pos, role)
		if !ok {
			break
		}
		role[h] = r
		roles = append(roles, r)
		waits = waits || r == roleAfter
		pending = append(pending, mates...)
	}
	return mechanismSpan{lo: lo, hi: last + 1, roles: roles[:last+1-lo]}, lent
}

// betweenRole is the role group g, at index j of the group order, has
// between the parts of the span from lo, whose groups so far have the
// roles role, and the mates it lends the parts; false when it can't
// stand there and ends the span (mechanismLayout).
func (sk *Sketch) betweenRole(g *Group, j, lo int, pos map[core.HGroup]int, role map[core.HGroup]spanRole) (spanRole, []core.HConstraint, bool) {
	if g == nil || g.SuppressedBy.V != 0 || g.H.V == HGroupReferences {
		return 0, nil, false
	}
	var mates []core.HConstraint
	var skip map[core.HConstraint]bool
	for ci := range sk.Constraints {
		c := &sk.Constraints[ci]
		if c.Group != g.H {
			continue
		}
		part, own, lendable := false, false, true
		for _, he := range []core.HEntity{c.Workplane, c.PtA, c.PtB, c.EntityA, c.EntityB, c.EntityC, c.EntityD} {
			on := sk.entityGroup(he)
			if on.V == 0 {
				continue
			}
			r, inSpan := role[on]
			switch {
			case on == g.H:
				own = true
			case inSpan && r == rolePart:
				part = true
			case inSpan && r == roleBefore:
			case !inSpan:
				if k, ok := pos[on]; !ok || k >= lo {
					lendable = false
				}
			default:
				lendable = false
			}
		}
		if !part || own {
			continue
		}
		if !lendable {
			return 0, nil, false
		}
		mates = append(mates, c.H)
		if skip == nil {
			skip = make(map[core.HConstraint]bool)
		}
		skip[c.H] = true
	}

	after := true
	switch g.Type {
	case GroupDrawing3D, GroupLinked:
		after = false
	case GroupDrawingWorkplane:
		// A workplane on a face or a datum reads the solid so far.
		after = g.Subtype == GroupWorkplaneByFace || g.Subtype == GroupWorkplaneByDatum
	}
	for _, d := range sk.dependenciesOf(g, skip) {
		k, ok := pos[d.Group]
		switch {
		case !ok || k < lo:
		case k >= j:
			// A group refers to none after it; this one would lose
			// that, which the mechanism would otherwise make before it.
			return 0, nil, false
		case role[d.Group] != roleBefore:
			after = true
		}
	}
	if after {
		// Its mates would be solved after the parts they hold.
		if len(mates) > 0 {
			return 0, nil, false
		}
		return roleAfter, nil, true
	}
	return roleBefore, mates, true
}

// solverGroupOf is the group whose solve takes constraint c: its own,
// or for a mate of a group between a mechanism's parts the mechanism's
// first part, as the last regeneration found it (mechanismLayout).
func (sk *Sketch) solverGroupOf(c *core.Constraint) core.HGroup {
	if h, ok := sk.lent[c.H]; ok {
		return h
	}
	return c.Group
}

// solvedIn reports whether the solve of the groups hgs takes
// constraint c (solverGroupOf).
func (sk *Sketch) solvedIn(hgs []core.HGroup, c *core.Constraint) bool {
	return slices.Contains(hgs, sk.solverGroupOf(c))
}

// refreshLent finds the mates lent to mechanisms afresh, for a
// constraint just added, which the last regeneration didn't see, and
// returns the group whose solve takes c.
func (sk *Sketch) refreshLent(c *core.Constraint) core.HGroup {
	sk.lent = sk.mechanismLayout().lent
	return sk.solverGroupOf(c)
}

// Mechanism is the mechanism group hg is a part of, its parts in the
// group order: the groups that move in a mechanism (movesInMechanism)
// in the span of the group order mechanismLayout finds about hg. A
// group between them, a sketch, an unflagged link or a group that
// makes a solid, is not a part: it is solved before the parts or after
// them. A group that can't stand between them ends the mechanism
// there. Any other group stands alone, and is a mechanism of one,
// [hg], so that a caller treats every group as a block of groups
// solved together.
func (sk *Sketch) Mechanism(hg core.HGroup) []core.HGroup {
	// Asked of every group at every regeneration: the flag first, the
	// search of the group order only for a part that moves.
	if !movesInMechanism(sk.Group(hg)) {
		return []core.HGroup{hg}
	}
	i := slices.Index(sk.GroupOrder, hg)
	if i < 0 {
		return []core.HGroup{hg}
	}
	l := sk.mechanismLayout()
	s := l.spanAt(i)
	if s == nil {
		return []core.HGroup{hg}
	}
	var parts []core.HGroup
	for j := s.lo; j < s.hi; j++ {
		if s.role(j) == rolePart {
			parts = append(parts, sk.GroupOrder[j])
		}
	}
	return parts
}
