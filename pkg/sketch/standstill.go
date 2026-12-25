package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// An angle's equation is of its cosine, which between two directions along
// one line is at its greatest or its least: turning them a little changes
// it by nothing to first order, whichever way they turn. At that
// standstill the rank test finds nothing for the equation to hold, as it
// finds of an angle the other constraints fix, and Newton's step knows of
// nothing to do about it. The place is singular and not the constraint. So
// whether the angle is redundant is asked a little off that place
// (canOpen), and the solve that first takes it starts from there
// (turn_lines.go).

const (
	// standstillSine is the sine of the angle between two directions
	// below which they are taken to lie along one line: well under the
	// 3e-6 or so at which a solve for an angle of 0 comes to rest.
	standstillSine = 1e-7

	// openBy is how far two directions are opened to ask whether they
	// can be, in radians, and openedSine the sine of what must be left
	// of that once the other constraints hold again: well over what
	// their equations, met within the solver's tolerance, may leave.
	openBy     = 0.05
	openedSine = 2e-5
)

// angleDirections are the two directions angle c is between, as it
// measures them: the first turned round where c.Other says so, both as the
// workplane sees them where it has one.
func (sk *Sketch) angleDirections(c *core.Constraint) (a, b geom.Vector) {
	a, b = sk.MustEntity(c.EntityA).VectorGetNum(sk), sk.MustEntity(c.EntityB).VectorGetNum(sk)
	if c.Other {
		a = a.ScaledBy(-1)
	}
	if !core.IsFreeIn3D(c.Workplane) {
		a, b = core.ProjectVectorInto(sk, a, c.Workplane), core.ProjectVectorInto(sk, b, c.Workplane)
	}
	return a, b
}

// angleNow is the sine and the cosine of the angle c measures now, the
// sine never negative; ok is false for a direction of no length.
func (sk *Sketch) angleNow(c *core.Constraint) (sine, cosine float64, ok bool) {
	err := catchPanic(func() {
		a, b := sk.angleDirections(c)
		if l := a.Magnitude() * b.Magnitude(); a.Magnitude() > core.LengthEps && b.Magnitude() > core.LengthEps {
			sine, cosine, ok = a.Cross(b).Magnitude()/l, a.Dot(b)/l, true
		}
	})
	return sine, cosine, ok && err == nil
}

// standsStill reports whether c is an angle, no bound, between two
// directions that lie along one line now.
func (sk *Sketch) standsStill(c *core.Constraint) bool {
	if c.Type != core.ConstraintAngle || c.Limit != core.LimitNone {
		return false
	}
	sine, _, ok := sk.angleNow(c)
	return ok && sine < standstillSine
}

// askedOpen is how far from where they are the value of angle c would have
// its two directions, which lie along one line, open, in radians.
func (sk *Sketch) askedOpen(c *core.Constraint) float64 {
	_, cosine, _ := sk.angleNow(c)
	open := math.Abs(math.Remainder(c.ValA, 360)) * math.Pi / 180
	if cosine < 0 {
		open = math.Pi - open
	}
	return open
}

// canOpen reports whether the constraints of c's group other than c let
// the two directions of angle c, which lie along one line, turn from each
// other, so that c would hold something they don't. The sketch is left as
// it was.
func (sk *Sketch) canOpen(c *core.Constraint) bool {
	hgs := sk.Mechanism(sk.refreshLent(c))
	params, constraints := slices.Clone(sk.Params), slices.Clone(sk.Constraints)
	c.Reference = true
	can := sk.open(c, hgs, sk.groupParams(hgs...), openBy)
	// The solves mark the params they found and the bounds they held.
	copy(sk.Params, params)
	copy(sk.Constraints, constraints)
	return can
}

// open turns the two directions of angle c, a reference for now, by about
// by from each other, with the constraints of the block of groups hgs,
// solved for params, holding, and reports whether they let it. The sketch
// is left where it was where they don't.
//
// The params move along the gradient of the turn, so that only what turns
// the directions moves, and then the least that has the others hold. What
// that leaves of the turn is none only where the others allow none: it is
// the square of the part of the gradient they leave free. Of the two ways
// there are to turn in 3d the one that is left more is taken.
func (sk *Sketch) open(c *core.Constraint, hgs []core.HGroup, params []core.HParam, by float64) bool {
	if sk.lockedAt == nil {
		sk.lockedAt = sk.lockPlaces(hgs)
		defer func() { sk.lockedAt = nil }()
	}
	g := sk.Group(hgs[0])
	// A length held beside a dimension of it is redundant.
	redundantOkay := g.Solved.Implied || g.AllowRedundant || len(sk.heldLengths) > 0
	start := sk.paramValues(params)
	var best []float64
	// From a hair off the line, they must be further off it than they were.
	bestSine := openedSine
	if sine, _, ok := sk.angleNow(c); ok {
		bestSine += sine
	}
	for _, across := range sk.waysToOpen(c) {
		grad := sk.turnGradient(c, across, params)
		norm := 0.0
		for _, d := range grad {
			norm += d * d
		}
		if norm == 0 {
			continue
		}
		at := slices.Clone(start)
		for i := range at {
			at[i] += by * grad[i] / norm
		}
		sk.setParamValues(params, at)
		if how := sk.solveStep(hgs, params, false); how == core.SolveOkay ||
			how == core.SolveRedundantOkay && redundantOkay {
			// The one way is as good as the other where they differ by
			// rounding alone.
			if sine, _, ok := sk.angleNow(c); ok && sine > bestSine*(1+1e-6) {
				best, bestSine = sk.paramValues(params), sine
			}
		}
		sk.setParamValues(params, start)
	}
	if best == nil {
		return false
	}
	sk.setParamValues(params, best)
	return true
}

// lockPlaces are where the locks of the block of groups hgs hold their
// points now, by equation. A lock holds its point wherever it is when the
// solve starts, which with the directions opened is no longer where it was
// locked: writeEqSystem has it hold these while Sketch.lockedAt is set.
func (sk *Sketch) lockPlaces(hgs []core.HGroup) map[core.HEquation]float64 {
	at := make(map[core.HEquation]float64)
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if c.Type != core.ConstraintWhereDragged || !sk.solvedIn(hgs, c) {
			continue
		}
		_ = catchPanic(func() {
			var eqs []core.Equation
			c.GenerateEquations(sk, &eqs, false)
			for _, eq := range eqs {
				at[eq.H] = core.EvalExpr(sk, eq.Expr.Left)
			}
		})
	}
	return at
}

// holdLocks has the locks among eqs hold where lockedAt says.
func (sk *Sketch) holdLocks(eqs []core.Equation) {
	if len(sk.lockedAt) == 0 {
		return
	}
	for i := range eqs {
		if v, ok := sk.lockedAt[eqs[i].H]; ok {
			eqs[i].Expr = eqs[i].Expr.Left.Minus(core.NewConstant(v))
		}
	}
}

// waysToOpen are the unit directions across the line that the two
// directions of angle c lie along in which the second may turn from the
// first: two in 3d, one in a workplane, and the one it is off the line by
// already where it is.
func (sk *Sketch) waysToOpen(c *core.Constraint) (ways []geom.Vector) {
	_ = catchPanic(func() {
		a, b := sk.angleDirections(c)
		if off := b.Minus(a.ScaledBy(a.Dot(b) / a.Dot(a))); off.Magnitude() > standstillSine*b.Magnitude() {
			ways = []geom.Vector{off.WithMagnitude(1)}
			return
		}
		if core.IsFreeIn3D(c.Workplane) {
			ways = []geom.Vector{b.NormalDir(0), b.NormalDir(1)}
			return
		}
		n := sk.MustEntity(c.Workplane).NormalEntity(sk).NormalN(sk)
		ways = []geom.Vector{n.Cross(b).WithMagnitude(1)}
	})
	return ways
}

// turnGradient is how fast the second direction of angle c turns from the
// first toward across, in radians, with each of params.
func (sk *Sketch) turnGradient(c *core.Constraint, across geom.Vector, params []core.HParam) []float64 {
	grad := make([]float64, len(params))
	_ = catchPanic(func() {
		a, b := sk.angleDirections(c)
		sign := 1.0
		if a.Dot(b) < 0 {
			sign = -1
		}
		if c.Other {
			sign = -sign
		}
		// Across the line, a direction's own length does not count.
		toward := func(h core.HEntity, length float64) *core.Expr {
			return sk.MustEntity(h).VectorGetExprs(sk).Dot(core.FromVector(across)).Times(core.NewConstant(1 / length))
		}
		turn := toward(c.EntityB, b.Magnitude()).Minus(toward(c.EntityA, sign*a.Magnitude()))
		for i, h := range params {
			grad[i] = core.EvalExpr(sk, turn.Derivative(h))
		}
	})
	return grad
}

// AwaitsValue reports whether hc is an angle that SettleConstraint made a
// reference only because its two directions lie along one line, which the
// other constraints let them leave, and its value was what it measured
// there: given another value, by SetConstraintText or EditConstraintValue,
// it holds. An angle the user made a reference doesn't.
func (sk *Sketch) AwaitsValue(hc core.HConstraint) bool {
	c := sk.Constraint(hc)
	return c != nil && c.Reference && sk.awaiting[hc] && sk.standsStill(c)
}

// holdValue makes angle c, which awaited the value just given it
// (AwaitsValue), hold that value where it has the directions open, and
// leaves it a reference otherwise.
func (sk *Sketch) holdValue(c *core.Constraint) {
	c.Reference = sk.askedOpen(c) <= standstillSine || !sk.canOpen(c)
	if !c.Reference {
		delete(sk.awaiting, c.H)
	}
}
