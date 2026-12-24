package sketch

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// An arc is its centre and its two ends, and the solver's least change
// that puts the centre elsewhere leaves the ends about where they were: a
// half circle whose centre is put on the origin comes out as most of a
// circle three times its size. What is meant is that the arc goes there.
// So where a new coincidence joins an arc's centre to a point off it, the
// figure the arc is part of is moved there first, whole, and the solve
// starts from a sketch that holds already.

// noteJoin remembers the new constraint c for the next solve of its
// group, when it puts an arc's centre on a point that is elsewhere.
func (sk *Sketch) noteJoin(c *core.Constraint) {
	if c.Type != core.ConstraintPointsCoincident {
		return
	}
	a, b := sk.Entity(c.PtA), sk.Entity(c.PtB)
	if a == nil || b == nil || !a.IsPoint() || !b.IsPoint() ||
		!sk.isArcCentre(c.PtA) && !sk.isArcCentre(c.PtB) {
		return
	}
	var apart bool
	if catchPanic(func() { apart = !a.PointGetNum(sk).Equals(b.PointGetNum(sk)) }) == nil && apart {
		sk.joins = append(sk.joins, c.H)
	}
}

// isArcCentre reports whether point he is the centre of an arc that a
// request draws.
func (sk *Sketch) isArcCentre(he core.HEntity) bool {
	if !he.IsFromRequest() {
		return false
	}
	e := sk.Entity(he.Request().Entity(0))
	return e != nil && e.Type == core.EntityArcOfCircle && e.Point[0] == he
}

// carryJoins moves the figures of the joins noted in the block of groups
// hgs, solved for params: a figure with an arc's centre goes to the
// point it is joined to, and two such meet halfway. A figure held in
// place, or one joined to itself, is left for the solver to bend.
func (sk *Sketch) carryJoins(hgs []core.HGroup, params []core.HParam) {
	if len(sk.joins) == 0 {
		return
	}
	unknown := make(map[core.HParam]bool, len(params))
	for _, h := range params {
		unknown[h] = true
	}
	sk.joins = slices.DeleteFunc(sk.joins, func(hc core.HConstraint) bool {
		c := sk.Constraint(hc)
		if c == nil || !sk.solvedIn(hgs, c) {
			return c == nil
		}
		_ = catchPanic(func() { sk.carryJoin(c, unknown) })
		return true
	})
}

func (sk *Sketch) carryJoin(c *core.Constraint, unknown map[core.HParam]bool) {
	figA, freeA := sk.figureOf(c.PtA, c.H, unknown)
	figB, freeB := sk.figureOf(c.PtB, c.H, unknown)
	if slices.Contains(figA, c.PtB) {
		return
	}
	moveA := freeA && sk.isArcCentre(c.PtA)
	moveB := freeB && sk.isArcCentre(c.PtB)
	d := sk.pointNum(c.PtB).Minus(sk.pointNum(c.PtA))
	switch {
	case moveA && moveB:
		sk.shiftPoints(figA, d.ScaledBy(0.5))
		sk.shiftPoints(figB, d.ScaledBy(-0.5))
	case moveA:
		sk.shiftPoints(figA, d)
	case moveB:
		sk.shiftPoints(figB, d.ScaledBy(-1))
	}
}

// shiftPoints moves points by d.
func (sk *Sketch) shiftPoints(points []core.HEntity, d geom.Vector) {
	for _, h := range points {
		sk.MustEntity(h).PointForceTo(sk, sk.pointNum(h).Plus(d))
	}
}

// figureOf is the points of the figure point he is part of: those of the
// curves it is on, and those that constraints other than but tie to them
// so that they must move together. It is free when all of them are
// unknowns of the solve and none is locked: then the whole of it can be
// moved, and every constraint on it holds as before.
func (sk *Sketch) figureOf(he core.HEntity, but core.HConstraint, unknown map[core.HParam]bool) (points []core.HEntity, free bool) {
	free = true
	seen := make(map[core.HEntity]bool)
	var queue []core.HEntity
	add := func(h core.HEntity) {
		if h.V != 0 && !seen[h] {
			seen[h] = true
			queue = append(queue, h)
		}
	}
	add(he)
	for len(queue) > 0 {
		h := queue[0]
		queue = queue[1:]
		e := sk.Entity(h)
		if e == nil {
			continue
		}
		switch {
		case e.IsPoint():
			if !pointUnknown(e, unknown) {
				free = false
				continue
			}
			points = append(points, h)
			if h.IsFromRequest() {
				add(h.Request().Entity(0))
			}
		case h.IsFromRequest() && h == h.Request().Entity(0) && !e.IsWorkplane():
			for _, p := range sk.MovablePoints(h) {
				add(p)
			}
		default:
			// A workplane, or what another group made.
			free = false
			continue
		}
		for i := range sk.Constraints {
			c := &sk.Constraints[i]
			if c.H == but || c.Reference || holdsWhenMoved(c.Type) {
				continue
			}
			refs := [...]core.HEntity{c.PtA, c.PtB, c.EntityA, c.EntityB, c.EntityC, c.EntityD}
			if !slices.Contains(refs[:], h) {
				continue
			}
			if c.Type == core.ConstraintWhereDragged {
				free = false
			}
			for _, r := range refs {
				add(r)
			}
		}
	}
	return points, free
}

// holdsWhenMoved reports whether a constraint of type t between two
// figures holds still when one of them is moved without turning.
func holdsWhenMoved(t core.ConstraintType) bool {
	switch t {
	case core.ConstraintEqualLengthLines, core.ConstraintLengthRatio, core.ConstraintLengthDifference,
		core.ConstraintArcArcLenRatio, core.ConstraintArcLineLenRatio,
		core.ConstraintArcArcDifference, core.ConstraintArcLineDifference,
		core.ConstraintEqualLineArcLen, core.ConstraintEqualRadius, core.ConstraintDiameter,
		core.ConstraintParallel, core.ConstraintPerpendicular, core.ConstraintAngle,
		core.ConstraintEqualAngle, core.ConstraintSameOrientation, core.ConstraintArcLineTangent,
		core.ConstraintCubicLineTangent, core.ConstraintCurveCurveTangent, core.ConstraintComment:
		return true
	}
	return false
}
