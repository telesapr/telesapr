package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// generateGroup makes group hg's entities and params: those of its
// requests, its constraints and the group itself, the lists kept sorted
// by handle. It returns the params the group's solve may change, the
// ones it made.
func (sk *Sketch) generateGroup(hg core.HGroup) []core.HParam {
	g := sk.Group(hg)
	before := make(map[core.HParam]bool, len(sk.Params))
	for _, p := range sk.Params {
		before[p.H] = true
	}
	groupRequestIndex := 0
	for ri := range sk.Requests {
		r := &sk.Requests[ri]
		if r.Group != hg {
			continue
		}
		r.GroupRequestIndex = groupRequestIndex
		groupRequestIndex++

		entities := core.EntityList(sk.Entities)
		params := core.ParamList(sk.Params)
		r.Generate(sk, &entities, &params)
		sk.Entities = []core.Entity(entities)
		sk.Params = []core.Param(params)
	}
	for ci := range sk.Constraints {
		c := &sk.Constraints[ci]
		if c.Group != hg {
			continue
		}
		GenerateConstraint(c, &sk.Params)
	}
	// The entity and param lists are kept sorted by handle; the group
	// iterates over them in that order.
	sk.sortByHandle()
	g.Generate(sk, &sk.Entities, &sk.Params)
	sk.sortByHandle()
	made := make([]core.HParam, 0, len(sk.Params)-len(before))
	for _, p := range sk.Params {
		if !before[p.H] {
			made = append(made, p.H)
		}
	}
	return made
}

// lentParams are the params of the constraints of the groups block
// lent to a mechanism's system (Sketch.lent): made by their own
// group's generation, solved with the parts.
func (sk *Sketch) lentParams(block []core.HGroup) map[core.HParam]bool {
	var out map[core.HParam]bool
	for ci := range sk.Constraints {
		c := &sk.Constraints[ci]
		if _, ok := sk.lent[c.H]; !ok || !slices.Contains(block, c.Group) {
			continue
		}
		if out == nil {
			out = make(map[core.HParam]bool)
		}
		out[c.H.Param(0)] = true
	}
	return out
}

// widenToMechanism widens the range of group order indices first to
// last, those a regeneration solves, to the ends of the mechanism spans
// of l either end falls in, so that a change in any group of a
// mechanism, or of a group between its parts, solves all of them, and
// none is solved without the others. An index out of the group order
// (none to solve, or every group after) is left as it is.
func (sk *Sketch) widenToMechanism(l *mechanismLayout, first, last int) (int, int) {
	n := len(sk.GroupOrder)
	if first >= 0 && first < n {
		if s := l.spanAt(first); s != nil {
			first = s.lo
		}
	}
	if last >= 0 && last < n && last != math.MaxInt {
		if s := l.spanAt(last); s != nil {
			last = s.hi - 1
		}
	}
	return first, last
}
