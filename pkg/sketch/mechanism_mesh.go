package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// A gear or a rack mate counts the whole turns of its first part in an
// unknown of its own (core.ConstraintGear). A solve moves that unknown
// as little as it must, so a drive that takes the part more than half a
// turn at once would have it come round the short way: a drive set from
// 0 to 1080 would leave every part where it is and the count at 0, and
// at a ratio of 1 to 3 the second part a third of a turn or two out from
// then on. So a mechanism with such a mate is taken from the values its
// dimensions had at its last solve (core.Constraint.Held) to those they
// have now in steps (followMesh), each small enough that no part of a
// mate goes more than meshMaxTurn round, whichever of the parts the
// drive turns and through however many mates. Where the parts stand is
// then what the drives' values make it and not how they were reached: a
// drive set to 1080 in one go, or run there by a motion study, ends the
// same.
//
// Most such mechanisms are trains on fixed axes, whose turns go in
// proportion to the drive. Once two steps say so (meshLinear), the rest
// of the way is one step, with every turn known beforehand and the parts
// put there, so that a hundred turns cost no more than one.

const (
	// meshDriveStep is the most, in degrees, a step turns a part by a
	// driven angle: well within the half turn past which the part looks
	// the same as turned the other way.
	meshDriveStep = 30
	// meshMaxTurn is the most, in radians, a part of a gear or a rack mate
	// may turn in a step for its turn to be taken as counted.
	meshMaxTurn = math.Pi / 2
	// meshLinear is the most, in radians, that a turn may be out at the end
	// of the way by how it bent between two steps, for the turns to be
	// taken as in proportion to the drive.
	meshLinear = 0.02
	// meshLanded is how near, in radians, a turn must come to where it was
	// to be by proportion.
	meshLanded = 1e-3
	// meshLeastStep is the least share of the way a step is cut to before
	// the following gives up.
	meshLeastStep = 1e-6
)

// meshesIn are the gear and rack mates the solve of the groups hgs
// holds.
func (sk *Sketch) meshesIn(hgs []core.HGroup) []*core.Constraint {
	var out []*core.Constraint
	for i := range sk.Constraints {
		if c := &sk.Constraints[i]; c.IsMesh() && !c.Reference && sk.solvedIn(hgs, c) && sk.Param(c.ValP) != nil {
			out = append(out, c)
		}
	}
	return out
}

// noteHeld remembers the values the dimensions of mechanism hgs hold,
// where it is solved.
func (sk *Sketch) noteHeld(hgs []core.HGroup) {
	if !movesInMechanism(sk.Group(hgs[0])) {
		return
	}
	for _, hg := range hgs {
		if !sk.Group(hg).IsSolvedOkay() {
			return
		}
	}
	for i := range sk.Constraints {
		if c := &sk.Constraints[i]; c.HasLabel() && sk.solvedIn(hgs, c) {
			c.Held, c.HasHeld = c.ValA, true
		}
	}
}

// heldChange is a dimension that has another value than its mechanism
// last held.
type heldChange struct {
	c        *core.Constraint
	from, to float64
}

// heldChanges are the dimensions of mechanism hgs that have other
// values than they were last held at.
func (sk *Sketch) heldChanges(hgs []core.HGroup) []heldChange {
	var out []heldChange
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if c.HasHeld && c.Held != c.ValA && !c.Reference && c.Limit == core.LimitNone && sk.solvedIn(hgs, c) {
			out = append(out, heldChange{c, c.Held, c.ValA})
		}
	}
	return out
}

// followMesh takes mechanism hgs, where it has a gear or a rack mate,
// from the values its dimensions were last held at to those they have
// now, counting the mates' turns (see above). It leaves the mechanism
// solved there, for its own solve to report on; or, where it can't get
// there, at the last values it could, the dimensions given those they
// are to have. What it returns puts the parts back there, for a solve
// that fails as well; nil where there was nothing to follow. A
// mechanism that isn't where those values put it, as one of whose parts
// was moved by hand, is left to the solve.
func (sk *Sketch) followMesh(hgs []core.HGroup, params []core.HParam, dofCheckOk bool) (putBack func()) {
	if !movesInMechanism(sk.Group(hgs[0])) {
		return nil
	}
	meshes := sk.meshesIn(hgs)
	if len(meshes) == 0 {
		return nil
	}
	changes := sk.heldChanges(hgs)
	if len(changes) == 0 {
		return nil
	}
	at := func(t float64) {
		for _, ch := range changes {
			ch.c.ValA = ch.from + (ch.to-ch.from)*t
			if t == 1 {
				ch.c.ValA = ch.to
			}
		}
	}
	at(0)
	if res, ok := sk.blockResidual(hgs); !ok || res > followDriveMin {
		at(1)
		return nil
	}

	f := &meshFollow{sk: sk, hgs: hgs, params: params, dofCheckOk: dofCheckOk, meshes: meshes, at: at}
	most := 1.0
	for _, ch := range changes {
		if ch.c.Type == core.ConstraintAxisAngle {
			most = min(most, meshDriveStep/math.Abs(ch.to-ch.from))
		}
	}
	t := f.run(most)
	good := sk.paramValues(params)
	held := make([]float64, len(changes))
	at(t)
	for i, ch := range changes {
		held[i] = ch.c.ValA
	}
	at(1)
	if t == 1 {
		// Followed already: a change of a dimension the user typed isn't to
		// be followed again from its first value (continuation.go).
		sk.edits = slices.DeleteFunc(sk.edits, func(e dimEdit) bool {
			c := sk.Constraint(e.c)
			return c != nil && sk.solvedIn(hgs, c)
		})
	}
	return func() {
		sk.setParamValues(params, good)
		for i, ch := range changes {
			ch.c.Held = held[i]
		}
	}
}

// meshFollow is a mechanism followed from one set of its dimensions'
// values to another (followMesh); at gives them the values a share of
// the way there.
type meshFollow struct {
	sk         *Sketch
	hgs        []core.HGroup
	params     []core.HParam
	dofCheckOk bool
	meshes     []*core.Constraint
	at         func(t float64)
}

// turns are the mates' turns now.
func (f *meshFollow) turns() []float64 {
	out := make([]float64, len(f.meshes))
	for i, c := range f.meshes {
		out[i] = c.MeshTurn(f.sk)
	}
	return out
}

// seconds are where the mates have their second parts at turns t.
func (f *meshFollow) seconds(t []float64) []float64 {
	out := make([]float64, len(f.meshes))
	for i, c := range f.meshes {
		_, out[i] = c.MeshWants(t[i])
	}
	return out
}

// run follows the mechanism, no step more than most of the way, and
// returns the share of the way it came: 1 for all of it. The parts are
// left solved there.
func (f *meshFollow) run(most float64) float64 {
	sk := f.sk
	t, h := 0.0, most
	var rate []float64
	// linear says the turns are in proportion to the drive so far, leap
	// that no step taken on the strength of it has failed, cut that the
	// last step was cut down.
	linear, leap, cut := false, true, false
	for t < 1 {
		step := min(h, 1-t)
		leaping := linear && leap
		if leaping {
			step = 1 - t
		}
		to := t + step
		if 1-to < meshLeastStep {
			to = 1
		}
		from, was := sk.paramValues(f.params), f.turns()
		wasB := f.seconds(was)
		f.at(to)
		var want []float64
		if leaping {
			want = make([]float64, len(was))
			for i := range was {
				want[i] = was[i] + rate[i]*(to-t)
			}
			f.seed(want)
		}
		if !f.solve() || !f.counted(was, wasB, want) {
			sk.setParamValues(f.params, from)
			f.recalculate()
			if leaping {
				leap = false
				continue
			}
			if h = step / 2; h < meshLeastStep {
				return t
			}
			cut = true
			continue
		}
		sk.FollowMeshSteps++
		now := f.turns()
		next := make([]float64, len(now))
		linear = rate != nil
		for i := range now {
			next[i] = (now[i] - was[i]) / (to - t)
			// How far the turn bent from a line in this step, grown as the
			// square of the way that is left.
			left := (1 - to) / (to - t)
			if rate != nil && math.Abs(now[i]-was[i]-rate[i]*(to-t))*left*left > meshLinear {
				linear = false
			}
		}
		rate, t = next, to
		if !cut {
			h = min(most, 2*h)
		}
		cut = false
	}
	return t
}

// counted reports whether the mates' turns, was and second parts wasB
// before the step just solved, are counted true after it: every part on
// the side of its axis its mate puts it, and none gone so far that it
// may have come round another way; or, for a step whose turns were
// known (want), every turn as it was to be.
func (f *meshFollow) counted(was, wasB, want []float64) bool {
	now := f.turns()
	nowB := f.seconds(now)
	for i, c := range f.meshes {
		if c.MeshOpposite(f.sk) {
			return false
		}
		if want != nil {
			if math.Abs(now[i]-want[i]) > meshLanded {
				return false
			}
			continue
		}
		if math.Abs(now[i]-was[i]) > meshMaxTurn ||
			c.Type == core.ConstraintGear && math.Abs(nowB[i]-wasB[i]) > meshMaxTurn {
			return false
		}
	}
	return true
}

// seed gives the mates the turns want, and turns each part of a gear
// mate about its axis to where they put it.
func (f *meshFollow) seed(want []float64) {
	sk := f.sk
	sk.seedAxisAngles(f.hgs)
	f.recalculate()
	for i, c := range f.meshes {
		c.SetMeshTurn(sk, want[i])
		sides := []core.HEntity{c.EntityA}
		if c.Type == core.ConstraintGear {
			sides = append(sides, c.EntityB)
		}
		for k, h := range sides {
			e := sk.MustEntity(h)
			o := sk.MustEntity(e.Point[0])
			if !slices.Contains(f.hgs, e.Group) || o.Type != core.EntityPointNRotTrans {
				continue
			}
			a, b := c.MeshAt(sk)
			wa, wb := c.MeshWants(want[i])
			miss := a - wa
			if k == 1 {
				miss = b - wb
			}
			// The part turned one way, the line of centres turns the other
			// in its frame.
			miss = math.Remainder(miss, 2*math.Pi)
			if math.Abs(miss) < 1e-12 {
				continue
			}
			n := e.NormalEntity(sk).NormalN(sk)
			sk.turnPart(o.Param[:7], o.PointGetNum(sk), geom.QuaternionFromAxisAngle(n, miss))
			f.recalculate()
		}
	}
}

// recalculate reads the parts where their params now put them.
func (f *meshFollow) recalculate() {
	for _, hg := range f.hgs {
		f.sk.recalculateGroupEntities(hg)
	}
}

// solve solves the mechanism for a step: by its plan where that places
// it, which needs no start near where the parts go, or from where they
// are.
func (f *meshFollow) solve() bool {
	sk := f.sk
	defer f.recalculate()
	if !sk.NoMechanismPlan && len(sk.pulled) == 0 && len(sk.hooks().DraggedParams()) == 0 && !sk.movedIn(f.hgs) {
		if p := sk.planOf(f.hgs); p != nil {
			sk.seedAxisAngles(f.hgs)
			if sk.runPlan(p, f.hgs) && sk.boundsClear(f.hgs) {
				return true
			}
		}
	}
	sk.seedAxisAngles(f.hgs)
	return solvedOkay(sk.solveStep(f.hgs, f.params, f.dofCheckOk))
}
