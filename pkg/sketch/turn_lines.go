package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/solver"
)

// Near the place where an angle's gradient is zero (standstill.go) it is
// small, and Newton's first step the longer for it: two lines 1° apart to
// be made square turn by 57 radians by it, which for a line that nothing
// holds the length of is an end thrown 57 lengths off to the side, and for
// one held solves nothing. A parallel from square is the same, but that
// its equation is met by a line of no length too, which is where the step
// goes. Further from the line the step is shorter and the solve holds, but
// the lines are left longer all the same: 13 times from 5° to square, 3
// times from 15°. So a constraint on the angle between two directions that
// was just made or given a value, whose first step would go so far past, is
// not left to Newton: the directions are turned to its angle first, in steps
// short enough to solve, with the lines held at their lengths where the
// other constraints let them be.

const (
	// turnFirstPast is how many times further than the angle left to turn
	// Newton's first step must go for the lines to be turned first. A
	// solve that goes less far past, by turnAgainPast, and yet fails is
	// made again with them turned.
	turnFirstPast = 10
	turnAgainPast = 2

	// closeLines is how far from one line, in radians, two directions are
	// that are turned first for a step less far past too, down to
	// turnClosePast times: 15°. So a small change of an angle, as from 14°
	// to 16°, stays an ordinary solve, which hardly changes a line's
	// length. One that closes onto the line steps short of it, and is left
	// to the solve as well.
	closeLines    = math.Pi/12 + 1e-9
	turnClosePast = 1.1

	// turnStep is the most the directions turn by in one step, in
	// radians; near a line they turn by no more than they are off it.
	turnStep = 0.25

	// minTurnStep is the shortest a step that fails is cut to, below which
	// they are taken to be kept from turning, and maxTurnSolves bounds the
	// steps.
	minTurnStep   = 0.05
	maxTurnSolves = 64

	// nearLine is how far from one line, in radians, two directions are
	// opened from (Sketch.open) and not turned in steps, and how far from
	// it the turn ends that is to end on the line: there the constraint's
	// own solve does the rest.
	nearLine = 0.02
)

// turning is the turn that has a constraint met: the two directions, as an
// angle between them that stands for the constraint while they turn, and
// what they are at and are to be at, in radians.
type turning struct {
	as     core.Constraint
	at, to float64
	// line is set for a horizontal or a vertical, which has no second
	// direction: the line to turn, whose angle is from the workplane's u
	// axis (turn_axis.go).
	line core.HEntity
	// past is how many times what is left to turn Newton's first step
	// would turn them by.
	past float64
}

// goesFirst reports whether Newton's first step goes so far past the turn
// that the directions are turned before the solve is tried. Of a parallel
// only the steps furthest past are.
func (t *turning) goesFirst(c *core.Constraint) bool {
	return t.past > turnFirstPast || t.past > turnClosePast &&
		c.Type != core.ConstraintParallel && min(t.at, math.Pi-t.at) <= closeLines
}

// noteTurn remembers constraint c, just made or given another value or
// bound, for the next solve of its group, where it is one on the angle
// between two directions, or of a line to an axis.
func (sk *Sketch) noteTurn(c *core.Constraint) {
	switch c.Type {
	case core.ConstraintAngle, core.ConstraintPerpendicular, core.ConstraintParallel, core.ConstraintEqualAngle,
		core.ConstraintHorizontal, core.ConstraintVertical:
		if !c.Reference && !slices.Contains(sk.toTurn, c.H) {
			sk.toTurn = append(sk.toTurn, c.H)
		}
	}
}

// takeTurns takes the constraints of the block of groups hgs out of those
// noteTurn noted.
func (sk *Sketch) takeTurns(hgs []core.HGroup) (hcs []core.HConstraint) {
	if len(sk.toTurn) == 0 {
		return nil
	}
	sk.toTurn = slices.DeleteFunc(sk.toTurn, func(hc core.HConstraint) bool {
		c := sk.Constraint(hc)
		if c == nil || !sk.solvedIn(hgs, c) {
			return c == nil
		}
		hcs = append(hcs, hc)
		return true
	})
	return hcs
}

// turningOf is the turn that has constraint c met; ok is false where it is
// met by none, and for a bound that isn't crossed.
func (sk *Sketch) turningOf(c *core.Constraint) (t turning, ok bool) {
	if c == nil || c.Reference {
		return t, false
	}
	if c.Type == core.ConstraintHorizontal || c.Type == core.ConstraintVertical {
		return sk.turningToAxis(c)
	}
	t.as = *c
	t.as.Type, t.as.Limit = core.ConstraintAngle, core.LimitNone
	var sine, cosine float64
	if sine, cosine, ok = sk.angleNow(&t.as); !ok {
		return t, false
	}
	t.at = math.Atan2(sine, cosine)
	switch c.Type {
	case core.ConstraintPerpendicular:
		t.to = math.Pi / 2
	case core.ConstraintAngle:
		if c.Limit != core.LimitNone && !sk.isCrossed(c) {
			return t, false
		}
		t.to = math.Abs(math.Remainder(c.ValA, 360)) * math.Pi / 180
	case core.ConstraintParallel:
		if t.at > math.Pi/2+core.LengthEps {
			t.to = math.Pi
		}
		t.past = math.Abs(math.Tan(t.at)) / math.Abs(t.to-t.at)
		return t, t.to != t.at
	case core.ConstraintEqualAngle:
		// The two directions nearer to a line are turned to the angle
		// of the others.
		others := t
		others.as.EntityA, others.as.EntityB, others.as.Other = c.EntityC, c.EntityD, false
		s, cos, ok := sk.angleNow(&others.as)
		if !ok {
			return t, false
		}
		others.at = math.Atan2(s, cos)
		if s < sine {
			t, others = others, t
		}
		t.to = others.at
	default:
		return t, false
	}
	left := math.Abs(t.to - t.at)
	if left <= standstillSine {
		return t, false
	}
	t.past = math.Abs(math.Cos(t.at)-math.Cos(t.to)) / (math.Sin(t.at) * left)
	return t, true
}

// isCrossed reports whether the sketch is past bound c.
func (sk *Sketch) isCrossed(c *core.Constraint) (crossed bool) {
	err := catchPanic(func() {
		by, _ := c.Crossed(sk)
		crossed = core.IsCrossed(by)
	})
	return err == nil && crossed
}

// farPast are those constraints of hcs, of the block of groups hgs solved
// for params, whose Newton step goes so far past that their directions are
// turned before the solve is tried.
func (sk *Sketch) farPast(hcs []core.HConstraint, hgs []core.HGroup, params []core.HParam) (cs []*core.Constraint) {
	for _, hc := range hcs {
		c := sk.Constraint(hc)
		if t, ok := sk.turningOf(c); ok && t.goesFirst(c) && sk.turnsFirst(c, t, hgs, params) {
			cs = append(cs, c)
		}
	}
	return cs
}

// turnLinesAgain solves the block of groups hgs for params once more by
// solve, after a solve that failed, from start with the directions of more
// of the constraints hcs turned than the tried ones of farPast, where there
// are more, and leaves it as that solve did where this one fails too. A
// group that doesn't solve without them is not helped by it.
func (sk *Sketch) turnLinesAgain(hcs []core.HConstraint, tried int, hgs []core.HGroup, params []core.HParam,
	start []float64, solve func() core.SolveResult) {
	found := sk.paramValues(params)
	sk.setParamValues(params, start)
	var cs []*core.Constraint
	for _, hc := range hcs {
		c := sk.Constraint(hc)
		if t, ok := sk.turningOf(c); ok && (t.past > turnAgainPast || t.goesFirst(c)) {
			cs = append(cs, c)
		}
	}
	turned := false
	if len(cs) > tried {
		// The solves mark the bounds they held, which are to be those of
		// the solve that failed.
		constraints := slices.Clone(sk.Constraints)
		if sk.solvesWithout(cs, hgs, params) {
			_, turned = sk.turnLines(cs, hgs, params)
		}
		if turned && solvedOkay(solve()) {
			return
		}
		copy(sk.Constraints, constraints)
	}
	sk.setParamValues(params, found)
	if turned {
		solve()
	}
}

// solvesWithout reports whether the block of groups hgs solves for params
// without the constraints cs. The params are left as they were.
func (sk *Sketch) solvesWithout(cs []*core.Constraint, hgs []core.HGroup, params []core.HParam) bool {
	start := slices.Clone(sk.Params)
	for _, c := range cs {
		c.Reference = true
	}
	how := sk.solveStep(hgs, params, false)
	for _, c := range cs {
		c.Reference = false
	}
	copy(sk.Params, start)
	return solvedOkay(how)
}

// turnLines turns the directions of the constraints cs of the block of
// groups hgs, solved for params, to the angles they ask for. It returns how
// many there were to turn, and whether any was.
func (sk *Sketch) turnLines(cs []*core.Constraint, hgs []core.HGroup, params []core.HParam) (tried int, turned bool) {
	// All are left out while one turns: another still along its line has
	// no solution near.
	for _, c := range cs {
		c.Reference = true
	}
	done := func(c *core.Constraint) {
		c.Reference = false
		turned = true
		sk.edits = slices.DeleteFunc(sk.edits, func(e dimEdit) bool { return e.c == c.H })
	}
	for _, c := range sk.turnToAxes(cs, hgs, params) {
		done(c)
	}
	for _, c := range cs {
		if c.Type == core.ConstraintHorizontal || c.Type == core.ConstraintVertical {
			continue
		}
		c.Reference = false
		if t, ok := sk.turningOf(c); ok && sk.turnTo(c, t, hgs, params) {
			done(c)
			continue
		}
		c.Reference = true
	}
	for _, c := range cs {
		c.Reference = false
	}
	return len(cs), turned
}

// turnsFirst reports whether the directions of constraint c, whose Newton
// step goes far past, are turned as t before the solve is tried. A linked
// part a little off its line is not: the solve fails, and turns the part
// about the direction's own middle (turnToAngles). Nor are the lines of an
// equal angle whose other two are free to turn to them, as the solve has
// them do.
func (sk *Sketch) turnsFirst(c *core.Constraint, t turning, hgs []core.HGroup, params []core.HParam) bool {
	if t.line != core.NoEntity {
		return true
	}
	if math.Sin(t.at) >= standstillSine || c.Type != core.ConstraintAngle || c.Limit != core.LimitNone {
		for _, h := range []core.HEntity{t.as.EntityA, t.as.EntityB} {
			if sk.isPlacedIn(hgs, sk.MustEntity(h)) {
				return false
			}
		}
	}
	if c.Type != core.ConstraintEqualAngle {
		return true
	}
	others := *c
	others.Type, others.Limit = core.ConstraintAngle, core.LimitNone
	if t.as.EntityA == c.EntityA && t.as.EntityB == c.EntityB {
		others.EntityA, others.EntityB, others.Other = c.EntityC, c.EntityD, false
	}
	by := nearLine
	if t.to > math.Pi/2 {
		by = -by
	}
	was, start := *c, slices.Clone(sk.Params)
	defer func() {
		*c = was
		copy(sk.Params, start)
	}()
	*c = others
	c.ValA = (t.to + by) * 180 / math.Pi
	return !solvedOkay(sk.solveStep(hgs, params, false))
}

// turnTo turns the two directions of constraint c as t, with the other
// constraints of the block of groups hgs, solved for params, holding, and
// reports whether they let them come there. The sketch is left where it was
// where they don't, and the constraint as it was either way. The lines keep
// their lengths if they can.
func (sk *Sketch) turnTo(c *core.Constraint, t turning, hgs []core.HGroup, params []core.HParam) bool {
	// Kept whole, since the solves mark the params they found.
	was, start := *c, slices.Clone(sk.Params)
	*c = t.as
	sk.lockedAt = sk.lockPlaces(hgs)
	sk.heldLengths = sk.lengthsOf([]core.HEntity{t.as.EntityA, t.as.EntityB}, hgs, params)
	turned := sk.turnInSteps(c, t, hgs, params)
	if !turned && len(sk.heldLengths) > 0 {
		sk.heldLengths = nil
		copy(sk.Params, start)
		turned = sk.turnInSteps(c, t, hgs, params)
	}
	sk.lockedAt, sk.heldLengths = nil, nil
	*c = was
	switch {
	case !turned:
		copy(sk.Params, start)
	case c.Type == core.ConstraintParallel && core.IsFreeIn3D(c.Workplane):
		sk.seedParallel(c)
	}
	return turned
}

// turnInSteps is turnTo with c the angle between the two directions.
func (sk *Sketch) turnInSteps(c *core.Constraint, t turning, hgs []core.HGroup, params []core.HParam) bool {
	// offLine is how far directions at an angle are from one line.
	offLine := func(at float64) float64 { return min(at, math.Pi-at) }
	if offLine(t.at) < nearLine && offLine(t.to) > offLine(t.at) {
		c.Reference = true
		opened := sk.open(c, hgs, params, min(openBy, math.Abs(t.to-t.at)))
		c.Reference = false
		if !opened {
			return false
		}
	}
	to := t.to
	if short := nearLine - offLine(to); short > 0 {
		to += math.Copysign(short, math.Pi/2-to)
	}
	step := turnStep
	for range maxTurnSolves {
		sine, cosine, ok := sk.angleNow(c)
		if !ok {
			return false
		}
		at := math.Atan2(sine, cosine)
		left := to - at
		if math.Abs(left) <= solver.ConvergeTolerance || offLine(t.to) < nearLine && math.Abs(t.to-at) <= nearLine {
			return true
		}
		step = min(step, max(offLine(at), nearLine/2))
		next := to
		if math.Abs(left) > step {
			next = at + math.Copysign(step, left)
		}
		from := sk.paramValues(params)
		c.ValA = next * 180 / math.Pi
		if solvedOkay(sk.solveStep(hgs, params, false)) {
			if next == to {
				return true
			}
			step = min(2*step, turnStep)
			continue
		}
		sk.setParamValues(params, from)
		if step /= 2; step < minTurnStep {
			return false
		}
	}
	return false
}

// lengthHeld is a line and the length it is held at while it is turned.
type lengthHeld struct {
	line   core.HEntity
	length float64
}

// lengthsOf are the lengths of those of the directions hs that are lines
// the block of groups hgs, solved for params, draws: a linked part's hold
// of themselves.
func (sk *Sketch) lengthsOf(hs []core.HEntity, hgs []core.HGroup, params []core.HParam) (held []lengthHeld) {
	unknown := make(map[core.HParam]bool, len(params))
	for _, h := range params {
		unknown[h] = true
	}
	for _, h := range hs {
		e := sk.MustEntity(h)
		if e.Type != core.EntityLineSegment || !slices.Contains(hgs, e.Group) ||
			!pointUnknown(sk.Entity(e.Point[0]), unknown) && !pointUnknown(sk.Entity(e.Point[1]), unknown) {
			continue
		}
		held = append(held, lengthHeld{line: h, length: e.VectorGetNum(sk).Magnitude()})
	}
	return held
}

// lengthEquation is the handle of the equations of heldLengths, counted up
// from it: of no constraint, entity or group, whose own have at most one
// of the top two bits set.
const lengthEquation = 0xc0000000

// holdLengths appends to eqs those that hold heldLengths, and those that
// hold the lines being turned to an axis at the angles of the step.
func (sk *Sketch) holdLengths(eqs *[]core.Equation) {
	for i, h := range sk.heldLengths {
		e := sk.MustEntity(h.line)
		*eqs = append(*eqs, core.Equation{
			H:    core.HEquation{V: lengthEquation + uint32(i)},
			Expr: core.DistanceExpr(sk, e.Workplane, e.Point[0], e.Point[1]).Minus(core.NewConstant(h.length)),
		})
	}
	for i := range sk.aims {
		*eqs = append(*eqs, sk.aims[i].equation(sk, core.HEquation{V: aimEquation + uint32(i)}))
	}
}
