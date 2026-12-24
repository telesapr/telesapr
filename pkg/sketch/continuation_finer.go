package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
)

// The steps of an edit (followSteps) are cut by how much the dimension
// changes, which says little of how much the sketch does: a right
// triangle's height on a base of 100 is 1143 at 85° and 567 at 80°, for a
// change of a seventeenth in the angle. Newton started from more than
// twice the height it is to find steps past zero, to the triangle hung
// below its base, or off to where nothing converges. So an edit that
// failed to solve, or that turned the sketch over on its way, is followed
// once more from where the sketch stood before it, in steps as long as
// they solve and keep the sketch's orientation: one that doesn't is
// halved, and one that does lets the next be twice as long.

// finerDepth bounds the halvings of a step: none is cut finer than
// 1/4096 of the edit.
const finerDepth = 12

// maxFinerSolves bounds the solves of one edit followed in finer steps.
// An edit past what the constraints allow stops at its limit, once its
// steps are as short as they get, in about finerDepth solves more than it
// took to come there.
const maxFinerSolves = 64

// needsFiner reports whether an edit followed to a solve that ended how
// is to be followed again in finer steps: it did not solve, or it turned
// something over, though that was put back by a reflection, which can
// leave the sketch turned half round, or left an angle on its other side.
// A drag is not: it is solved again at the next move of the mouse, and may
// be left where it is.
func (f *following) needsFiner(sk *Sketch, m *motion, hgs []core.HGroup, how core.SolveResult) bool {
	if len(m.moves) > 0 {
		return false
	}
	if !solvedOkay(how) {
		return true
	}
	for _, n := range sk.sidesTurned(f.sides, sk.angleSides(hgs, m)) {
		// The corner of the angle's lines, where they share one, is
		// named already.
		if len(f.turned) == 0 {
			f.turned = append(f.turned, n)
		}
	}
	return f.reflected || len(f.turned) > 0
}

// followFiner takes the block of groups hgs from where it stood before
// the edits of m to where they put it, in steps cut to what solves by
// step without turning anything over, and reports whether it arrived. It
// leaves the sketch at the solution where it did, and as it found it where
// it didn't.
func (sk *Sketch) followFiner(f *following, m *motion, hgs []core.HGroup, step func() core.SolveResult) bool {
	sk.FollowedFiner++
	found := sk.paramValues(f.params)
	sk.setParamValues(f.params, f.start)
	dims := sk.unmetDims(hgs, m)
	at := func(t float64) {
		for _, d := range dims {
			sk.Constraint(d.c).ValA = between(d.from, d.to, t)
		}
	}
	last := f.shape.orientation(sk)
	solves := 0
	// take solves with the dimensions a fraction t of the way, from where
	// the sketch is, and leaves it there again where that fails.
	take := func(t float64) bool {
		solves++
		from := sk.paramValues(f.params)
		at(t)
		if solvedOkay(step()) {
			now := f.shape.orientation(sk)
			corners, arcs := turnedOver(last, now)
			if len(corners) == 0 && len(arcs) == 0 && len(sk.sidesTurned(f.sides, sk.angleSides(hgs, m))) == 0 {
				last.update(now)
				return true
			}
		}
		sk.setParamValues(f.params, from)
		return false
	}
	// A sketch that does not solve with every dimension at what it
	// measures now has another fault than the edit.
	arrived := len(dims) > 0 && take(0)
	minStep := math.Ldexp(1, -finerDepth)
	for t, dt := 0.0, 0.5; arrived && t < 1; {
		to := min(t+dt, 1)
		switch {
		case take(to):
			t = to
			dt *= 2
		case dt/2 < minStep || solves >= maxFinerSolves:
			arrived = false
		default:
			dt /= 2
		}
	}
	at(1)
	if !arrived {
		sk.setParamValues(f.params, found)
	}
	return arrived
}

// angleSide is an angle or a perpendicular held between two directions in
// a workplane, and the sine of its angle, signed by which way the second
// is turned from the first.
type angleSide struct {
	c    core.HConstraint
	sine float64
}

// angleSides are the sides the angles of the block of groups hgs are
// turned to now. The order shape reads the corners two lines share; this
// reads two lines that share no point too, as one dimensioned to a line
// drawn apart, whose angle holds as well on the other side. A drag, not
// followed in finer steps, has no use for them: nil.
func (sk *Sketch) angleSides(hgs []core.HGroup, m *motion) []angleSide {
	if len(m.moves) > 0 {
		return nil
	}
	var sides []angleSide
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if c.Type != core.ConstraintAngle && c.Type != core.ConstraintPerpendicular ||
			c.Reference || core.IsFreeIn3D(c.Workplane) || !sk.solvedIn(hgs, c) {
			continue
		}
		s := angleSide{c: c.H}
		_ = catchPanic(func() {
			a := core.ProjectVectorInto(sk, sk.MustEntity(c.EntityA).VectorGetNum(sk), c.Workplane)
			b := core.ProjectVectorInto(sk, sk.MustEntity(c.EntityB).VectorGetNum(sk), c.Workplane)
			if l := a.Magnitude() * b.Magnitude(); l > 0 {
				s.sine = a.Cross(b).Dot(sk.MustEntity(c.Workplane).NormalEntity(sk).NormalN(sk)) / l
			}
		})
		sides = append(sides, s)
	}
	return sides
}

// sidesTurned names the angles that are on another side in after than in
// before, both well away from straight.
func (sk *Sketch) sidesTurned(before, after []angleSide) []string {
	var names []string
	for i, b := range before {
		if a := after[i]; a.sine*b.sine < 0 && math.Abs(a.sine) > minFlipSine && math.Abs(b.sine) > minFlipSine {
			names = append(names, sk.Constraint(b.c).DescriptionString())
		}
	}
	return names
}

// dimPath is a dimension, the value a path starts it at and the one it
// ends at.
type dimPath struct {
	c        core.HConstraint
	from, to float64
}

// unmetDims are the dimensions of the block of groups hgs that the sketch
// does not hold where it is now, each with what it measures: those of the
// edits m, and any that an edit before them left unmet, having failed to
// solve, so that the sketch is not at the value the dimension had.
func (sk *Sketch) unmetDims(hgs []core.HGroup, m *motion) []dimPath {
	var dims []dimPath
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if c.Reference || c.Limit != core.LimitNone || !c.HasLabel() ||
			c.Type == core.ConstraintComment || c.Type == core.ConstraintAxisAngle || c.IsMesh() || !sk.solvedIn(hgs, c) {
			continue
		}
		d := dimPath{c: c.H, to: c.ValA}
		if sk.holdsAt(c, d.to) {
			continue
		}
		at := *c
		if catchPanic(func() { at.ModifyToSatisfy(sk) }) != nil || math.IsNaN(at.ValA) || math.IsInf(at.ValA, 0) {
			continue
		}
		d.from = at.ValA
		// An angle measures at most 180, and may be given as more.
		for _, e := range m.edits {
			if e.c == c.H && sk.holdsAt(c, e.from) {
				d.from = e.from
			}
		}
		dims = append(dims, d)
	}
	return dims
}

// holdsAt reports whether constraint c would hold, where the sketch is
// now, with the value v.
func (sk *Sketch) holdsAt(c *core.Constraint, v float64) bool {
	at := *c
	at.ValA = v
	holds := true
	err := catchPanic(func() {
		var eqs []core.Equation
		at.GenerateEquations(sk, &eqs, true)
		for _, eq := range eqs {
			holds = holds && math.Abs(core.EvalExpr(sk, eq.Expr)) <= core.LengthEps
		}
	})
	return err == nil && holds
}
