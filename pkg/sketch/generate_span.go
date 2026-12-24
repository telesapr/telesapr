package sketch

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// regenRun is one pass of generateAll over the group order: what it
// was given and what it carries from group to group.
type regenRun struct {
	sk           *Sketch
	prev         []core.Param
	prevByHandle map[core.HParam]*core.Param
	typ          GenerateType
	andFindFree  bool
	pass         regenPass
	rt           *Runtime
	// resolve is set where the build pass finds a sketch on a face
	// with its face moved: that sketch and every group after it are
	// solved and their loops made again (face_workplane.go).
	resolve bool
	// unknown are the params a solve of passOne took as known that the
	// build pass, which solves nothing, would leave as generated.
	unknown []core.HParam
	// keys is whether the groups are given the keys of what they are
	// made from; prefix and prevSolid are those of the group before.
	keys              bool
	prefix, prevSolid solidKey
}

// generate makes group hg's entities and params, and returns the
// params; false when the group was pruned, and the regeneration began
// again (generateAllPruned).
func (r *regenRun) generate(hg core.HGroup) ([]core.HParam, bool) {
	sk := r.sk
	// The group may depend on entities or other groups, to define its
	// workplane geometry or for its operands. Those must already exist
	// in a previous group, so check them before generating.
	if sk.PruneGroups(hg) {
		sk.generateAllPruned(r.prev, r.typ, r.andFindFree, r.pass)
		return nil, false
	}
	g := sk.Group(hg)
	was := g.Predef
	params := sk.generateGroup(hg)
	r.resolve = r.resolve || (r.pass == passBuild && g.facePlaneMoved(was.Q, was.At))
	return params, true
}

// prune removes the requests and constraints of groups hgs that refer
// to what doesn't exist, checked once they are generated: those of a
// mechanism's part may name the entities of any group made before its
// parts' solve. False when something was pruned, and the regeneration
// began again.
func (r *regenRun) prune(hgs ...core.HGroup) bool {
	if slices.ContainsFunc(hgs, r.sk.PruneRequestsAndConstraints) {
		r.sk.generateAllPruned(r.prev, r.typ, r.andFindFree, r.pass)
		return false
	}
	return true
}

// seed gives the params not yet solved the values they had, as
// initial guesses for the solver, and works out the entities of hgs.
func (r *regenRun) seed(hgs ...core.HGroup) {
	sk := r.sk
	for pi := range sk.Params {
		newp := &sk.Params[pi]
		if newp.Known {
			continue
		}
		if prevp := r.prevByHandle[newp.H]; prevp != nil {
			newp.Val = prevp.Val
			newp.Free = prevp.Free
		}
	}
	for _, hg := range hgs {
		sk.Group(hg).orientRevolveArcs(sk)
		sk.recalculateGroupEntities(hg)
	}
}

// solve solves the groups hgs, a group or a mechanism's parts, for
// params, when they are in the range, and makes their loops from what
// is solved; the build pass solves only where a sketch on a face found
// its face moved.
func (r *regenRun) solve(hgs []core.HGroup, params []core.HParam, inRange bool) {
	sk := r.sk
	if !inRange || hgs[0].V == HGroupReferences {
		return
	}
	if r.pass == passOne {
		for _, h := range params {
			if !sk.Param(h).Known {
				r.unknown = append(r.unknown, h)
			}
		}
	}
	if r.pass != passBuild || r.resolve {
		sk.solveBlock(hgs, params, r.andFindFree)
		for _, hg := range hgs {
			sk.Group(hg).orientRevolveArcs(sk)
			sk.Group(hg).GenerateLoops(sk, r.rt)
		}
	}
}

// finish makes group hg's solid, in the group order, from what is
// solved, params those its generation made.
func (r *regenRun) finish(hg core.HGroup, params []core.HParam, inRange bool) {
	sk := r.sk
	g := sk.Group(hg)
	switch {
	case hg.V == HGroupReferences:
		sk.ForceReferences()
		g.Solved.How = core.SolveOkay
		g.Clean = true
		if r.keys {
			g.prefixKey = sk.prefixKey(r.prefix, g, params)
			g.solidKey = sk.solidKeyOf(g, g.prefixKey, r.prevSolid)
		}

	case inRange:
		// The group falls inside the range, so it was really solved;
		// now its solid is made from the solved stuff.
		switch {
		case r.pass == passSize:
			// Its solid waits for the pass that builds.
		case sk.DeferShells:
			// The solid as it was, to be made off the thread; its key
			// stays that of the solid it holds.
			g.prefixKey = sk.prefixKey(r.prefix, g, params)
			g.ShellsStale = true
			g.Clean = true

		default:
			g.prefixKey = sk.prefixKey(r.prefix, g, params)
			sk.makeSolid(g, sk.solidKeyOf(g, g.prefixKey, r.prevSolid))
			g.ShellsStale = false
			g.Clean = true
		}

	default:
		// The group falls outside the range, so just assume that it's
		// good wherever we left it. The mesh is unchanged, and the
		// parameters must be marked as known.
		for pi := range sk.Params {
			if r.prevByHandle[sk.Params[pi].H] != nil {
				sk.Params[pi].Known = true
			}
		}
		if r.keys {
			g.prefixKey = sk.prefixKey(r.prefix, g, params)
		}
	}
	if r.keys {
		r.prefix, r.prevSolid = g.prefixKey, sk.chainKey(g)
	}
}

// group regenerates group hg alone; false when it was pruned.
func (r *regenRun) group(hg core.HGroup, inRange bool) bool {
	params, ok := r.generate(hg)
	if !ok || !r.prune(hg) {
		return false
	}
	r.seed(hg)
	r.solve([]core.HGroup{hg}, params, inRange)
	r.finish(hg, params, inRange)
	return true
}

// span regenerates the groups of mechanism span s (mechanismLayout);
// false when one was pruned. First, in the group order, the parts are
// made and each group that stands before them (roleBefore) is made and
// solved, as it would be before the mechanism: its mates lent to the
// parts are left to their solve. Then the parts are solved as one
// system with those mates, holding what was solved. Last, in the group
// order again, each group that waits for the parts (roleAfter) is made
// and solved, holding them, as it would be after the mechanism, and
// every group's solid is made: after the parts are solved, so that a
// solid that reads them finds them in place, and in the group order, so
// that the chain of solids is the one the group order gives.
func (r *regenRun) span(s *mechanismSpan, inRange bool) bool {
	sk := r.sk
	block := slices.Clone(sk.GroupOrder[s.lo:s.hi])
	params := make([][]core.HParam, len(block))
	lent := sk.lentParams(block)
	var parts []core.HGroup
	var partParams []core.HParam
	for m, hg := range block {
		role := s.roles[m]
		if role == roleAfter {
			continue
		}
		p, ok := r.generate(hg)
		if !ok {
			return false
		}
		params[m] = p
		if role == rolePart {
			parts = append(parts, hg)
			continue
		}
		if !r.prune(hg) {
			return false
		}
		r.seed(hg)
		var own []core.HParam
		for _, h := range p {
			if lent[h] {
				partParams = append(partParams, h)
			} else {
				own = append(own, h)
			}
		}
		r.solve([]core.HGroup{hg}, own, inRange)
	}

	if !r.prune(parts...) {
		return false
	}
	r.seed(parts...)
	for m := range block {
		if s.roles[m] == rolePart {
			partParams = append(partParams, params[m]...)
		}
	}
	r.solve(parts, partParams, inRange)

	for m, hg := range block {
		if s.roles[m] == roleAfter {
			p, ok := r.generate(hg)
			if !ok || !r.prune(hg) {
				return false
			}
			params[m] = p
			r.seed(hg)
			r.solve([]core.HGroup{hg}, p, inRange)
		}
		r.finish(hg, params[m], inRange)
	}
	return true
}
