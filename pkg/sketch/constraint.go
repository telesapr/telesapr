package sketch

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/solver"
)

// This file ports the part of solvespace/src/constraint.cpp that makes
// constraints: MenuConstrain, which turns the selection into one, is
// user interface.

// DeleteAllConstraintsFor deletes the constraints of the given type on
// entityA and ptA; used when auto-removing constraints that would
// become redundant.
func (sk *Sketch) DeleteAllConstraintsFor(typ core.ConstraintType, entityA, ptA core.HEntity) {
	kept := sk.Constraints[:0]
	for _, c := range sk.Constraints {
		if c.Type == typ && c.EntityA == entityA && c.PtA == ptA {
			continue
		}
		kept = append(kept, c)
	}
	sk.Constraints = kept
}

// AddConstraintRemember adds c with a new handle, and its params, and
// marks its group dirty.
func (sk *Sketch) AddConstraintRemember(c *core.Constraint, rememberForUndo bool) core.HConstraint {
	if rememberForUndo {
		sk.UndoRemember()
	}

	// A constraint copied from another held nothing yet. A turn is where
	// it is measured to be, not at a value it is to be turned to, so that
	// the way there is counted (mechanism_mesh.go).
	c.Held, c.HasHeld = 0, false
	if c.Type == core.ConstraintAxisAngle && c.Limit == core.LimitNone {
		c.HasHeld = catchPanic(func() { c.Held = c.AxisAngleNum(sk) }) == nil
	}
	c.H = sk.AddConstraint(*c)
	GenerateConstraint(sk.Constraint(c.H), &sk.Params)
	sk.Constraint(c.H).SeedParam(sk)
	if nc := sk.Constraint(c.H); nc.IsMesh() {
		// Meshed where the parts are, from no turn: a param left by a
		// constraint of the same handle, deleted, may still be there.
		nc.SetMeshTurn(sk, 0)
		nc.Mesh(sk)
	}
	sk.noteJoin(c)

	sk.MarkGroupDirty(c.Group, false)
	sk.Group(c.Group).DofCheckOk = false
	return c.H
}

// equalConstraint returns the handle of a constraint other than skip
// that has the same base as c: the same kind, entities and value. The
// label and the offset are not compared, but for a comment, whose
// offset is where it is. Values are equal within the tolerance the
// solver holds a dimension to: a dimension measured where an equal one
// holds the sketch (core.Constraint.ModifyToSatisfy) reads its value
// only as closely as the solve that placed the geometry met it, and a
// solve that starts satisfied moves nothing.
func (sk *Sketch) equalConstraint(c *core.Constraint, skip core.HConstraint) (core.HConstraint, bool) {
	for i := range sk.Constraints {
		cc := &sk.Constraints[i]
		base := c.ConstraintBase
		if math.Abs(base.ValA-cc.ValA) <= solver.ConvergeTolerance {
			base.ValA = cc.ValA
		}
		if cc.H != skip && base.Equals(&cc.ConstraintBase) &&
			(c.Type != core.ConstraintComment || c.Disp.Offset == cc.Disp.Offset) {
			return cc.H, true
		}
	}
	return core.HConstraint{}, false
}

// SettleConstraint finishes a constraint hc that was just added. If the
// sketch had an equal one, hc is removed again and the handle of the old
// one is returned with duplicate set. Otherwise, a dimension that would
// make its group redundant becomes a reference dimension, so that the
// group still solves; a bound is left alone, because it is made at the
// distance as it stands and another bound or a dimension may hold that
// already. A group that allows redundancy keeps the dimension as it is. An
// angle between directions along one line looks redundant there whatever
// it is: it is kept where the sketch lets them turn and its value has them
// (standstill.go), and where its value is what it measures, at which it
// holds nothing to first order, it is a reference until it is given another
// (AwaitsValue).
func (sk *Sketch) SettleConstraint(hc core.HConstraint) (existing core.HConstraint, duplicate bool) {
	c := sk.Constraint(hc)
	if c == nil {
		return hc, false
	}
	if old, ok := sk.equalConstraint(c, hc); ok {
		sk.RemoveConstraint(hc)
		return old, true
	}
	if !c.IsInequality() && c.HasLabel() && !isLinkMate(sk, c) {
		g := sk.Group(c.Group)
		if g != nil && !g.AllowRedundant {
			if how, rank := sk.TestRankForGroup(sk.refreshLent(c)); how == core.SolveRedundantOkay && !sk.addsRank(c, rank) {
				sk.settleRedundant(c)
			}
		}
	}
	sk.noteStandstill(c)
	return hc, false
}

// settleRedundant makes dimension c, which the rank test finds redundant,
// a reference, unless it only stands still where it is.
func (sk *Sketch) settleRedundant(c *core.Constraint) {
	free := sk.standsStill(c) && sk.canOpen(c)
	if free && sk.askedOpen(c) > standstillSine {
		return
	}
	c.Reference = true
	if free {
		if sk.awaiting == nil {
			sk.awaiting = make(map[core.HConstraint]bool)
		}
		sk.awaiting[c.H] = true
	}
}

// isLinkMate reports whether c is a mate's zero distance in a link
// group (isMateConstraint), as Concentric puts a centre on an axis by:
// an incidence by another name, never made a reference. The rank test
// at the position the parts are in when it is made says nothing of it:
// parts stacked as their links put them lie in a line, where the
// closing mate's distance along the bars moves nothing to first order,
// and parts not yet flagged are held where they are. Kept, it holds
// what it asks or the solve says it can't, as a coincidence does; made
// a reference, the loop it closes stayed open and the group solved.
func isLinkMate(sk *Sketch, c *core.Constraint) bool {
	g := sk.Group(c.Group)
	return g != nil && g.Type == GroupLinked && core.IsFreeIn3D(c.Workplane) && isMateConstraint(c)
}

// addsRank reports whether dimension c, with which its group's rank is
// rank, raises it: whether it fixes something the rest did not, in a
// mechanism whose mates over-determine each other already, as the hinge
// closing a planar loop does (Group.Solved.Implied). There every
// dimension made after would find the group redundant, and only the
// rank without it tells. In any other group it doesn't count: one that
// is redundant already fails to solve, and a dimension added to it is
// made a reference, as ever.
func (sk *Sketch) addsRank(c *core.Constraint, rank int) bool {
	hg := sk.solverGroupOf(c)
	g := sk.Group(hg)
	if !movesInMechanism(g) || !g.Solved.Implied {
		return false
	}
	c.Reference = true
	_, without := sk.TestRankForGroup(hg)
	c.Reference = false
	if c.IsMesh() {
		// The mate's own unknown is found by one of its two equations,
		// whatever the parts do.
		without++
	}
	return rank > without
}

// AddConstraints adds cs, and returns the handle of each: the one made,
// or the one the sketch had already when it has an equal constraint,
// which is then not added twice. A dimension that would make its group
// redundant is made a reference dimension (SettleConstraint), as the
// window does, so that every way of adding a constraint ends the same.
// A constraint in a group that does not exist is an error, and none of cs
// after it is added.
func (sk *Sketch) AddConstraints(cs []core.Constraint) ([]core.HConstraint, error) {
	hs := make([]core.HConstraint, 0, len(cs))
	for i := range cs {
		c := cs[i]
		if sk.Group(c.Group) == nil {
			return hs, fmt.Errorf("adding constraint %d: group %v does not exist", i, c.Group)
		}
		if old, ok := sk.equalConstraint(&c, core.HConstraint{}); ok {
			hs = append(hs, old)
			continue
		}
		h := sk.AddConstraintRemember(&c, false)
		sk.SettleConstraint(h)
		hs = append(hs, h)
	}
	return hs, nil
}

// DuplicateConstraint adds a second constraint equal to hc, in its group
// and workplane, with a new handle. AddConstraints never adds one equal
// to another; a DXF import does, where its drawing meets the same point
// twice (Constrain), and a script that draws such a drawing again says
// so with this.
func (sk *Sketch) DuplicateConstraint(hc core.HConstraint) (core.HConstraint, error) {
	c := sk.Constraint(hc)
	if c == nil {
		return core.HConstraint{}, fmt.Errorf("duplicating constraint %08x: %w", hc.V, ErrNoConstraint)
	}
	dup := *c
	return sk.AddConstraintRemember(&dup, false), nil
}

// Constrain adds a constraint of the given type in the active group and
// workplane.
func (sk *Sketch) Constrain(typ core.ConstraintType, ptA, ptB, entityA, entityB core.HEntity,
	other, other2 bool) core.HConstraint {
	c := core.Constraint{
		Group:     sk.ActiveGroup(),
		Workplane: sk.ActiveWorkplane(),
		Type:      typ,
		PtA:       ptA,
		PtB:       ptB,
		EntityA:   entityA,
		EntityB:   entityB,
		Other:     other,
		Other2:    other2}
	return sk.AddConstraintRemember(&c, false)
}

// TryConstrain is Constrain, except that a constraint that would be
// redundant isn't added; it then returns no constraint.
func (sk *Sketch) TryConstrain(typ core.ConstraintType, ptA, ptB, entityA, entityB core.HEntity,
	other, other2 bool) core.HConstraint {
	howBefore, rankBefore := sk.TestRankForGroup(sk.ActiveGroup())
	hc := sk.Constrain(typ, ptA, ptB, entityA, entityB, other, other2)
	howAfter, rankAfter := sk.TestRankForGroup(sk.ActiveGroup())
	// There are two cases where the constraint is clearly redundant:
	//   * If the group wasn't overconstrained and now it is;
	//   * If the group was overconstrained, and adding the constraint doesn't change rank at all.
	if (howBefore == core.SolveOkay && howAfter == core.SolveRedundantOkay) ||
		(howBefore == core.SolveRedundantOkay && howAfter == core.SolveRedundantOkay &&
			rankBefore == rankAfter) {
		sk.RemoveConstraint(hc)
		hc = core.HConstraint{}
	}
	return hc
}

// RemoveConstraint deletes constraint hc.
func (sk *Sketch) RemoveConstraint(hc core.HConstraint) {
	for i := range sk.Constraints {
		if sk.Constraints[i].H == hc {
			sk.Constraints = append(sk.Constraints[:i], sk.Constraints[i+1:]...)
			return
		}
	}
}

// ConstrainCoincident makes points ptA and ptB coincident.
func (sk *Sketch) ConstrainCoincident(ptA, ptB core.HEntity) core.HConstraint {
	return sk.Constrain(core.ConstraintPointsCoincident, ptA, ptB,
		core.NoEntity, core.NoEntity, false, false)
}

// ConstrainArcLineTangent sets which end of arc c makes tangent to
// line: the one they share, else arcEndpoint.
func (sk *Sketch) ConstrainArcLineTangent(c *core.Constraint, line, arc, arcEndpoint *core.Entity) error {
	l0 := sk.MustEntity(line.Point[0]).PointGetNum(sk)
	l1 := sk.MustEntity(line.Point[1]).PointGetNum(sk)
	a1 := sk.MustEntity(arc.Point[1]).PointGetNum(sk)
	a2 := sk.MustEntity(arc.Point[2]).PointGetNum(sk)
	switch {
	case l0.Equals(a1) || l1.Equals(a1):
		c.Other = false

	case l0.Equals(a2) || l1.Equals(a2):
		c.Other = true

	case arcEndpoint != nil:
		p := arcEndpoint.PointGetNum(sk)
		switch {
		case a1.Equals(p):
			c.Other = false

		case a2.Equals(p):
			c.Other = true

		default:
			return errors.New("the point you selected does not belong to the arc. " +
				"The arc and line segment do not share an end point.\n\n" +
				"Select the end point of the arc at which you want " +
				"it to be tangent to the line")
		}

	default:
		return errors.New("the tangent arc and line segment must share an " +
			"endpoint. Constrain them with Constrain -> " +
			"On Point before constraining tangent.\n\n" +
			"Alternatively select the end point of the arc " +
			"at which you want it to be tangent to the line")
	}
	return nil
}

// ConstrainCubicLineTangent sets which end of cubic c makes tangent to
// line.
func (sk *Sketch) ConstrainCubicLineTangent(c *core.Constraint, line, cubic, curveEndpoint *core.Entity) error {
	l0 := sk.MustEntity(line.Point[0]).PointGetNum(sk)
	l1 := sk.MustEntity(line.Point[1]).PointGetNum(sk)
	as := cubic.CubicGetStartNum(sk)
	af := cubic.CubicGetFinishNum(sk)

	switch {
	case l0.Equals(as) || l1.Equals(as):
		c.Other = false

	case l0.Equals(af) || l1.Equals(af):
		c.Other = true

	case curveEndpoint != nil:
		p := curveEndpoint.PointGetNum(sk)
		switch {
		case as.Equals(p):
			c.Other = false

		case af.Equals(p):
			c.Other = true

		default:
			return errors.New("the point you selected is not an end point of the cubic spline. " +
				"The spline and line segment do not share an end point.\n\n" +
				"Select the end point of the spline at which you want " +
				"it to be tangent to the line")
		}

	default:
		return errors.New("the tangent cubic spline and line segment must share an " +
			"endpoint. Constrain them with Constrain -> " +
			"On Point before constraining tangent.\n\n" +
			"Alternatively select the end point of the cubic spline " +
			"at which you want it to be tangent to the line")
	}
	return nil
}

// ConstrainCurveCurveTangent sets at which ends c makes curves eA and
// eB tangent: the ends they share, else epA and epB.
func (sk *Sketch) ConstrainCurveCurveTangent(c *core.Constraint, eA, eB, epA, epB *core.Entity) error {
	as, af := eA.EndpointStart(sk), eA.EndpointFinish(sk)
	bs, bf := eB.EndpointStart(sk), eB.EndpointFinish(sk)
	switch {
	case as.Equals(bs):
		c.Other, c.Other2 = false, false

	case as.Equals(bf):
		c.Other, c.Other2 = false, true

	case af.Equals(bs):
		c.Other, c.Other2 = true, false

	case af.Equals(bf):
		c.Other, c.Other2 = true, true

	case epA != nil && epB != nil:
		pa, pb := epA.PointGetNum(sk), epB.PointGetNum(sk)
		switch {
		case (as.Equals(pa) && bs.Equals(pb)) || (as.Equals(pb) && bs.Equals(pa)):
			c.Other, c.Other2 = false, false

		case (as.Equals(pa) && bf.Equals(pb)) || (as.Equals(pb) && bf.Equals(pa)):
			c.Other, c.Other2 = false, true

		case (af.Equals(pa) && bs.Equals(pb)) || (af.Equals(pb) && bs.Equals(pa)):
			c.Other, c.Other2 = true, false

		case (af.Equals(pa) && bf.Equals(pb)) || (af.Equals(pb) && bf.Equals(pa)):
			c.Other, c.Other2 = true, true

		default:
			return errors.New("the points you selected are not end points of the two curves. " +
				"The curves do not share an end point.\n\n" +
				"Select the end points of both curves at which you want " +
				"them to be tangent to each other")
		}

	default:
		return errors.New("the curves must share an endpoint. Constrain them " +
			"with Constrain -> On Point before constraining " +
			"tangent.\n\n" +
			"Alternatively select the end points of both " +
			"curves at which you want the curves to be tangent")
	}
	return nil
}
