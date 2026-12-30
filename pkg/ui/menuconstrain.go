package ui

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// constraining is one command of the Constrain menu: the constraint
// template (the active group and workplane), the selection it works
// on, and the constraints it added.
type constraining struct {
	ss      *Application
	gw      *graphicsWindow
	sk      *sketch.Sketch
	gs      *groupedSelection
	c       core.Constraint
	newcons []*core.Constraint
	// limit makes the dimensions added bounds (Minimum and Maximum
	// Dimension).
	limit core.Limit
	// planes are the workplanes standing for the faces selected that no
	// entity names, as a chamfer's (takeSolidFaces).
	planes []core.HEntity
	// remembered is set once the undo state is, which a command does once.
	remembered bool
}

// remember remembers the undo state, unless the command has.
func (k *constraining) remember() {
	if !k.remembered {
		k.ss.UndoRemember()
		k.remembered = true
	}
}

// takesSolidFaces reports whether command id takes the faces selected that
// no entity names: where it takes a face of an extrusion, a distance from
// a point, a point on faces, and two faces parallel or perpendicular.
func (k *constraining) takesSolidFaces(id Command) bool {
	gs := k.gs
	n := len(gs.solidFace)
	if n == 0 || len(gs.solidEdge) > 0 || gs.constraints > 0 {
		return false
	}
	switch id {
	case cmdDistanceDia, cmdRefDistance, cmdMinDistance, cmdMaxDistance:
		return n == 1 && gs.points == 1 && gs.n == 1
	case cmdOnEntity:
		return gs.points == 1 && gs.n == 1+gs.faces
	case cmdParallel, cmdPerpendicular:
		return n+gs.faces == 2 && gs.n == gs.faces
	}
	return false
}

// takeSolidFaces finds or makes the workplanes that stand for the faces
// selected that no entity names (Sketch.FacePlane), where command id takes
// them. It reports false, having said why, for one that can't be taken.
func (k *constraining) takeSolidFaces(id Command) bool {
	if !k.takesSolidFaces(id) {
		return true
	}
	for _, face := range k.gs.solidFace {
		if err := k.sk.CheckFacePlane(face); err != nil {
			k.ss.Error("The constraint can't be made to %s: %s.", k.sk.FaceName(face), err.Error())
			return false
		}
	}
	k.remember()
	for _, face := range k.gs.solidFace {
		wp, err := k.sk.FacePlane(face)
		if err != nil {
			k.ss.Report(err)
			return false
		}
		k.planes = append(k.planes, wp)
	}
	return true
}

// twoFaces are the two faces selected, for a constraint of their
// directions: a face's entity, or the normal of the workplane that stands
// for one.
func (k *constraining) twoFaces() (a, b core.HEntity, ok bool) {
	gs := k.gs
	if gs.faces+len(k.planes) != 2 || gs.n != gs.faces {
		return a, b, false
	}
	fs := slices.Clone(gs.face)
	for _, wp := range k.planes {
		fs = append(fs, k.sk.MustEntity(wp).Normal)
	}
	return fs[0], fs[1], true
}

// add adds a constraint made from the template and keeps it.
func (k *constraining) add(nc core.Constraint, remember bool) {
	if k.limit != core.LimitNone && nc.CanLimit() {
		nc.Limit = k.limit
	}
	if remember {
		k.remember()
	}
	k.ss.addConstraint(&nc, false)
	k.newcons = append(k.newcons, &nc)
}

// errorf shows why a constraint can't be made.
func (k *constraining) errorf(msg string) { k.ss.Error("%s%s", msg, k.gs.solidFaceNote()) }

// MenuConstrain runs a Constrain menu command: it adds the constraint
// the selection asks for, drops it again if the sketch already has it,
// marks it a reference when it would be redundant, and edits the
// dimension at once if the setting says so.
func (ss *Application) MenuConstrain(id Command) {
	gw := ss.GW
	sk := ss.SK
	gw.GroupSelection()
	k := &constraining{ss: ss, gw: gw, sk: sk, gs: &gw.gs, c: core.Constraint{
		Group:     gw.activeGroupH(),
		Workplane: gw.ActiveWorkplane()}}
	if !k.takeSolidFaces(id) {
		return
	}
	k.run(id)
	newcons := k.newcons

	for _, nc := range newcons {
		if old, dup := sk.SettleConstraint(nc.H); dup {
			// Oops, we already have this exact constraint, and it
			// removed the one we just added. Select the old one, to
			// give feedback.
			gw.ClearSelection()
			gw.MakeSelectedConstraint(old)
			return
		}

		if (id == cmdDistanceDia || id == cmdMinDistance || id == cmdMaxDistance ||
			id == cmdAngle || id == cmdRatio || id == cmdDifference) &&
			ss.ImmediatelyEditDimension {
			gw.EditConstraint(nc.H)
		}
	}

	gw.ClearSelection()
}

// run adds the constraints command id asks for.
func (k *constraining) run(id Command) {
	switch id {
	case cmdDistanceDia, cmdRefDistance:
		k.constrainDistance(id)

	case cmdMinDistance, cmdMaxDistance:
		k.constrainBound(id)

	case cmdOnEntity:
		k.constrainOnEntity()

	case cmdOnSegment:
		k.constrainOnSegment()

	case cmdEqual:
		k.constrainEqual()

	case cmdRatio, cmdDifference:
		k.constrainRatioOrDifference(id)

	case cmdAtMidpoint:
		k.constrainAtMidpoint()

	case cmdSymmetric:
		k.constrainSymmetric()

	case cmdVertical, cmdHorizontal:
		k.constrainHorizontalOrVertical(id)

	case cmdOrientedSame:
		k.constrainOrientedSame()

	case cmdOtherAngle:
		k.constrainOtherAngle()
		return

	case cmdReference:
		k.constrainReference()
		return

	case cmdAngle, cmdRefAngle:
		k.constrainAngle(id)

	case cmdParallel:
		k.constrainParallel()

	case cmdPerpendicular:
		k.constrainPerpendicular()

	case cmdWhereDragged:
		k.constrainWhereDragged()

	case cmdComment:
		k.constrainComment()

	default:
		panic("ui: unexpected menu ID")
	}
}

// constrainDistance adds the constraint of cmdDistanceDia, cmdRefDistance.
func (k *constraining) constrainDistance(id Command) {
	ss := k.ss
	sk := k.sk
	gs := k.gs
	c := k.c

	switch {
	case gs.points == 2 && gs.n == 2:
		c.Type = core.ConstraintPtPtDistance
		c.PtA = gs.point[0]
		c.PtB = gs.point[1]
	case gs.lineSegments == 1 && gs.n == 1:
		c.Type = core.ConstraintPtPtDistance
		e := sk.Entity(gs.entity[0])
		c.PtA = e.Point[0]
		c.PtB = e.Point[1]
	case gs.vectors == 1 && gs.points == 2 && gs.n == 3:
		c.Type = core.ConstraintProjPtDistance
		c.PtA = gs.point[0]
		c.PtB = gs.point[1]
		c.EntityA = gs.vector[0]
	case gs.workplanes == 1 && gs.points == 1 && gs.n == 2:
		c.Type = core.ConstraintPtPlaneDistance
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
	case gs.lineSegments == 1 && gs.points == 1 && gs.n == 2:
		c.Type = core.ConstraintPtLineDistance
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
	case gs.faces == 1 && gs.points == 1 && gs.n == 2:
		c.Type = core.ConstraintPtFaceDistance
		c.PtA = gs.point[0]
		c.EntityA = gs.face[0]
	case len(k.planes) == 1 && gs.points == 1 && gs.n == 1:
		c.Type = core.ConstraintPtPlaneDistance
		c.PtA = gs.point[0]
		c.EntityA = k.planes[0]
	case gs.circlesOrArcs == 1 && gs.n == 1:
		c.Type = core.ConstraintDiameter
		c.EntityA = gs.entity[0]
		arc := sk.Entity(gs.entity[0])
		if arc.Type == core.EntityArcOfCircle && !ss.ArcDimDefaultDiameter {
			c.Other = true
		}
	default:
		k.errorf("Bad selection for distance / diameter constraint. This " +
			"constraint can apply to:\n\n" +
			"    * two points (distance between points)\n" +
			"    * a line segment (length)\n" +
			"    * two points and a line segment or normal (projected distance)\n" +
			"    * a workplane and a point (minimum distance)\n" +
			"    * a line segment and a point (minimum distance)\n" +
			"    * a plane face and a point (minimum distance)\n" +
			"    * a circle or an arc (diameter)\n")
		return
	}
	if c.Type == core.ConstraintPtPtDistance || c.Type == core.ConstraintProjPtDistance {
		a := sk.Entity(c.PtA).PointGetNum(sk)
		b := sk.Entity(c.PtB).PointGetNum(sk)
		c.Disp.Offset = sk.DistanceLabelOffset(a, b)
	} else {
		c.Disp.Offset = geom.Vector{}
	}
	if id == cmdRefDistance {
		c.Reference = true
	}
	c.ValA = 0
	c.ModifyToSatisfy(sk)
	sk.ClearNewLabel(&c)
	k.add(c, true)
}

// constrainBound adds the constraint of cmdMinDistance, cmdMaxDistance:
// the dimension Distance / Diameter or Angle would make of the
// selection, as a bound, made at what it measures, which the user then
// edits to the bound; or, with one dimension selected, makes that one
// a bound, or a dimension again when it is that bound already.
func (k *constraining) constrainBound(id Command) {
	ss := k.ss
	sk := k.sk
	gs := k.gs
	limit := core.LimitMin
	if id == cmdMaxDistance {
		limit = core.LimitMax
	}
	if gs.constraints == 1 && gs.n == 0 {
		c := sk.Constraint(gs.constraint[0])
		if !c.CanLimit() {
			k.errorf("Only a distance, a diameter or an angle can be a minimum or a maximum.")
			return
		}
		ss.UndoRemember()
		// A dimension an expression drives, as a driven mate's angle,
		// keeps its drive: the bound is put beside it, at its value now,
		// for the user to change.
		if c.Expr != "" && c.Limit == core.LimitNone {
			if _, err := sk.AddBoundOf(c.H, limit, c.ValA); err != nil {
				ss.Report(err)
			}
			return
		}
		if c.Limit == limit {
			limit = core.LimitNone
		}
		if err := sk.SetConstraintLimit(gs.constraint[0], limit); err != nil {
			ss.Report(err)
		}
		return
	}
	k.limit = limit
	if gs.vectors == 2 && gs.n == 2 {
		k.constrainAngle(cmdAngle)
		return
	}
	k.constrainDistance(cmdDistanceDia)
}

// constrainOnSegment adds the constraint of cmdOnSegment.
func (k *constraining) constrainOnSegment() {
	gs := k.gs
	c := k.c

	if gs.points != 1 || gs.lineSegments != 1 || gs.n != 2 {
		k.errorf("Bad selection for on segment constraint. This " +
			"constraint can apply to:\n\n" +
			"    * a point and a line segment (point between the segment's ends)\n")
		return
	}
	c.Type = core.ConstraintPtOnSegment
	c.PtA = gs.point[0]
	c.EntityA = gs.entity[0]
	k.add(c, true)
}

// constrainOnEntity adds the constraint of cmdOnEntity.
func (k *constraining) constrainOnEntity() {
	gs := k.gs
	c := k.c

	var pending []core.Constraint
	switch {
	case gs.points >= 2 && gs.points == gs.n:
		c.Type = core.ConstraintPointsCoincident
		c.PtA = gs.point[0]
		for k := 1; k < gs.points; k++ {
			c.PtB = gs.point[k]
			pending = append(pending, c)
		}
	case gs.points == 1 && gs.workplanes == 1 && gs.n == 2:
		c.Type = core.ConstraintPtInPlane
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
		pending = append(pending, c)
	case gs.points == 1 && gs.lineSegments == 1 && gs.n == 2:
		c.Type = core.ConstraintPtOnLine
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
		pending = append(pending, c)
	case gs.points == 1 && gs.circlesOrArcs == 1 && gs.n == 2:
		c.Type = core.ConstraintPtOnCircle
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
		pending = append(pending, c)
	case gs.points == 1 && gs.cubics+gs.periodicCubics == 1 && gs.n == 2:
		c.Type = core.ConstraintPtOnCubic
		c.PtA = gs.point[0]
		c.EntityA = gs.entity[0]
		pending = append(pending, c)
	case gs.points == 1 && gs.faces+len(k.planes) >= 1 && gs.n == gs.points+gs.faces:
		c.Type = core.ConstraintPtOnFace
		c.PtA = gs.point[0]
		for _, he := range gs.face {
			c.EntityA = he
			pending = append(pending, c)
		}
		c.Type = core.ConstraintPtInPlane
		for _, he := range k.planes {
			c.EntityA = he
			pending = append(pending, c)
		}
	default:
		k.errorf("Bad selection for on point / curve / plane constraint. " +
			"This constraint can apply to:\n\n" +
			"    * two or more points (points coincident)\n" +
			"    * a point and a workplane (point in plane)\n" +
			"    * a point and a line segment (point on line)\n" +
			"    * a point and a circle, arc or cubic (point on curve)\n" +
			"    * a point and one to three plane faces (point on face(s))\n")
		return
	}
	for _, nc := range pending {
		k.add(nc, true)
	}
}

// constrainEqual adds the constraint of cmdEqual.
func (k *constraining) constrainEqual() {
	ss := k.ss
	sk := k.sk
	gs := k.gs
	c := k.c

	// The shared classification reads the selection as the scripts do,
	// whatever order it was picked in; anything in it that is not a
	// line segment, a circle, an arc or a point makes it a bad one.
	var pending []core.Constraint
	if gs.n == len(gs.entity)+len(gs.point) {
		es := append(slices.Clone(gs.entity), gs.point...)
		pending, _ = sk.EqualConstraints(c, es)
	}
	if len(pending) == 0 {
		k.errorf("Bad selection for equal length / radius constraint. " +
			"This constraint can apply to:\n\n" +
			"    * two or more line segments (equal length)\n" +
			"    * two line segments and two points (equal point-line distances)\n" +
			"    * a line segment and two points (equal point-line distances)\n" +
			"    * a line segment, and a point and line segment " +
			"(point-line distance equals length)\n" +
			"    * two or more circles or arcs (equal radius)\n" +
			"    * a line segment and an arc (line segment length equals arc length)\n")
		return
	}
	ss.UndoRemember()
	for _, nc := range pending {
		if nc.Type == core.ConstraintEqualAngle {
			// Infer the nearest supplementary angle from the sketch.
			a1 := sk.Entity(c.EntityA).VectorGetNum(sk)
			b1 := sk.Entity(c.EntityB).VectorGetNum(sk)
			a2 := sk.Entity(c.EntityC).VectorGetNum(sk)
			b2 := sk.Entity(c.EntityD).VectorGetNum(sk)
			if a1.Dot(b1)*a2.Dot(b2) < 0 {
				nc.Other = true
			}
		}
		k.add(nc, false)
	}
}

// constrainRatioOrDifference adds the constraint of cmdRatio, cmdDifference.
func (k *constraining) constrainRatioOrDifference(id Command) {
	sk := k.sk
	gs := k.gs
	c := k.c

	ratio := id == cmdRatio
	switch {
	case gs.lineSegments == 2 && gs.n == 2:
		c.Type = core.ConstraintLengthDifference
		if ratio {
			c.Type = core.ConstraintLengthRatio
		}
		c.EntityA = gs.entity[0]
		c.EntityB = gs.entity[1]
	case gs.arcs == 2 && gs.n == 2:
		c.Type = core.ConstraintArcArcDifference
		if ratio {
			c.Type = core.ConstraintArcArcLenRatio
		}
		c.EntityA = gs.entity[0]
		c.EntityB = gs.entity[1]
	case gs.lineSegments == 1 && gs.arcs == 1 && gs.n == 2:
		c.Type = core.ConstraintArcLineDifference
		if ratio {
			c.Type = core.ConstraintArcLineLenRatio
		}
		if sk.Entity(gs.entity[0]).Type == core.EntityArcOfCircle {
			c.EntityA = gs.entity[1]
			c.EntityB = gs.entity[0]
		} else {
			c.EntityA = gs.entity[0]
			c.EntityB = gs.entity[1]
		}
	default:
		what := "difference"
		if ratio {
			what = "ratio"
		}
		k.errorf("Bad selection for length " + what + " constraint. This " +
			"constraint can apply to:\n\n" +
			"    * two line segments\n" +
			"    * two arcs\n" +
			"    * one arc and one line segment\n")
		return
	}
	c.ValA = 0
	c.ModifyToSatisfy(sk)
	sk.ClearNewLabel(&c)
	k.add(c, true)
}

// constrainAtMidpoint adds the constraint of cmdAtMidpoint.
func (k *constraining) constrainAtMidpoint() {
	ss := k.ss
	sk := k.sk
	gs := k.gs
	c := k.c

	switch {
	case gs.lineSegments+gs.arcs == 1 && (gs.points == 1 || gs.workplanes == 1) && gs.n == 2:
		var line, other core.HEntity
		switch {
		case gs.points == 1:
			line, other = gs.entity[0], gs.point[0]
		case sk.Entity(gs.entity[0]).IsWorkplane():
			line, other = gs.entity[1], gs.entity[0]
		default:
			line, other = gs.entity[0], gs.entity[1]
		}
		nc, implied, err := sk.MidpointConstraint(c, line, other)
		if err != nil {
			ss.Report(err)
			return
		}
		// If a point is at-midpoint, then no reason to also constrain
		// it on-line; so auto-remove that. Handle as one undo group.
		ss.UndoRemember()
		sk.DeleteImplied(implied)
		k.add(nc, false)
	default:
		k.errorf("Bad selection for at midpoint constraint. This " +
			"constraint can apply to:\n\n" +
			"    * a line segment or an arc and a point (point at midpoint)\n" +
			"    * a line segment or an arc and a workplane (midpoint on plane)\n")
		return
	}
}

// constrainSymmetric adds the constraint of cmdSymmetric.
func (k *constraining) constrainSymmetric() {
	ss := k.ss
	gw := k.gw
	sk := k.sk
	gs := k.gs
	c := k.c

	// a and b are the points, or a is the line segment, and about is
	// what they are symmetric about.
	var a, b, about core.HEntity
	switch {
	case gs.points == 2 && ((gs.workplanes == 1 && gs.n == 3) || gs.n == 2):
		if gs.entities > 0 {
			about = gs.entity[0]
		}
		a, b = gs.point[0], gs.point[1]
	case gs.lineSegments == 1 && ((gs.workplanes == 1 && gs.n == 2) || gs.n == 1):
		if sk.Entity(gs.entity[0]).IsWorkplane() {
			a, about = gs.entity[1], gs.entity[0]
		} else {
			a = gs.entity[0]
		}
	case gw.LockedInWorkplane() && gs.lineSegments == 2 && gs.n == 2:
		l0 := sk.Entity(gs.entity[0])
		l1 := sk.Entity(gs.entity[1])
		if l1.Group != gw.activeGroupH() || (l1.Construction && !l0.Construction) {
			l0, l1 = l1, l0
		}
		a, about = l1.H, l0.H
	case gw.LockedInWorkplane() && gs.lineSegments == 1 && gs.points == 2 && gs.n == 3:
		a, b, about = gs.point[0], gs.point[1], gs.entity[0]
	default:
		k.errorf("Bad selection for symmetric constraint. This constraint " +
			"can apply to:\n\n" +
			"    * two points or a line segment " +
			"(symmetric about workplane's coordinate axis)\n" +
			"    * line segment, and two points or a line segment " +
			"(symmetric about line segment)\n" +
			"    * workplane, and two points or a line segment " +
			"(symmetric about workplane)\n")
		return
	}
	if about == core.NoEntity && core.IsFreeIn3D(c.Workplane) {
		// Horizontal / vertical symmetry, implicit symmetry plane normal
		// to the workplane
		k.errorf("A workplane must be active when constraining " +
			"symmetric without an explicit symmetry plane.")
		return
	}
	nc, implied, err := sk.SymmetricConstraint(c, a, b, about)
	if err != nil {
		ss.Report(err)
		return
	}
	if len(implied) > 0 {
		// If this line segment is already constrained horiz or vert,
		// then auto-remove that redundant constraint. Handle as one
		// undo group.
		ss.UndoRemember()
		sk.DeleteImplied(implied)
		k.add(nc, false)
		return
	}
	k.add(nc, true)
}

// constrainHorizontalOrVertical adds the constraint of cmdVertical, cmdHorizontal.
func (k *constraining) constrainHorizontalOrVertical(id Command) {
	ss := k.ss
	gs := k.gs
	c := k.c

	if id == cmdHorizontal {
		c.Type = core.ConstraintHorizontal
	} else {
		c.Type = core.ConstraintVertical
	}
	if core.IsFreeIn3D(c.Workplane) {
		k.errorf("Activate a workplane (with Sketch -> In Workplane) before " +
			"applying a horizontal or vertical constraint.")
		return
	}
	var pending []core.Constraint
	switch {
	case gs.lineSegments > 0 && gs.lineSegments == gs.n:
		for _, enti := range gs.entity {
			c.EntityA = enti
			pending = append(pending, c)
		}
	case gs.points >= 2 && gs.n == gs.points:
		c.PtA = gs.point[0]
		for k := 1; k < gs.points; k++ {
			c.PtB = gs.point[k]
			pending = append(pending, c)
		}
	default:
		k.errorf("Bad selection for horizontal / vertical constraint. " +
			"This constraint can apply to:\n\n" +
			"    * two or more points\n" +
			"    * one or more line segments\n")
		return
	}
	ss.UndoRemember()
	for _, nc := range pending {
		k.add(nc, false)
	}
}

// constrainOrientedSame adds the constraint of cmdOrientedSame.
func (k *constraining) constrainOrientedSame() {
	ss := k.ss
	gw := k.gw
	sk := k.sk
	gs := k.gs
	c := k.c

	if gs.anyNormals == 2 && gs.n == 2 {
		c.Type = core.ConstraintSameOrientation
		c.EntityA = gs.anyNormal[0]
		c.EntityB = gs.anyNormal[1]
	} else {
		k.errorf("Bad selection for same orientation constraint. This " +
			"constraint can apply to:\n\n" +
			"    * two normals\n")
		return
	}
	ss.UndoRemember()
	sk.AlignSameOrientation(&c, gw.activeGroupH())
	k.add(c, false)
}

// constrainOtherAngle adds the constraint of cmdOtherAngle.
func (k *constraining) constrainOtherAngle() {
	ss := k.ss
	sk := k.sk
	gs := k.gs

	if gs.constraints == 1 && gs.n == 0 {
		cc := sk.Constraint(gs.constraint[0])
		if cc.Type == core.ConstraintAngle {
			ss.UndoRemember()
			cc = sk.Constraint(gs.constraint[0])
			cc.Other = !cc.Other
			cc.ModifyToSatisfy(sk)
			return
		}
		if cc.Type == core.ConstraintEqualAngle {
			ss.UndoRemember()
			cc = sk.Constraint(gs.constraint[0])
			cc.Other = !cc.Other
			sk.MarkGroupDirty(cc.Group, false)
			return
		}
	}
	k.errorf("Must select an angle constraint.")
}

// constrainReference adds the constraint of cmdReference.
func (k *constraining) constrainReference() {
	ss := k.ss
	sk := k.sk
	gs := k.gs

	if gs.constraints == 1 && gs.n == 0 {
		cc := sk.Constraint(gs.constraint[0])
		if cc.HasLabel() && cc.Type != core.ConstraintComment {
			ss.UndoRemember()
			cc = sk.Constraint(gs.constraint[0])
			cc.Reference = !cc.Reference
			sk.MarkGroupDirty(cc.Group, true)
			return
		}
	}
	k.errorf("Must select a constraint with associated label.")
}

// constrainAngle adds the constraint of cmdAngle, cmdRefAngle.
func (k *constraining) constrainAngle(id Command) {
	sk := k.sk
	gs := k.gs
	c := k.c

	switch {
	case gs.vectors == 3 && gs.n == 3:
		c.Type = core.ConstraintEqualAngle
		c.EntityA = gs.vector[0]
		c.EntityB = gs.vector[1]
		c.EntityC = gs.vector[1]
		c.EntityD = gs.vector[2]
	case gs.vectors == 4 && gs.n == 4:
		c.Type = core.ConstraintEqualAngle
		c.EntityA = gs.vector[0]
		c.EntityB = gs.vector[1]
		c.EntityC = gs.vector[2]
		c.EntityD = gs.vector[3]
	case gs.vectors == 2 && gs.n == 2:
		c.Type = core.ConstraintAngle
		c.EntityA = gs.vector[0]
		c.EntityB = gs.vector[1]
		c.ValA = 0
	default:
		k.errorf("Bad selection for angle constraint. This constraint " +
			"can apply to:\n\n" +
			"Angle between:\n" +
			"    * two line segments\n" +
			"    * a line segment and a normal\n" +
			"    * two normals\n" +
			"\nEqual angles:\n" +
			"    * four line segments or normals " +
			"(equal angle between A,B and C,D)\n" +
			"    * three line segments or normals " +
			"(equal angle between A,B and B,C)\n")
		return
	}

	ea := sk.Entity(c.EntityA)
	eb := sk.Entity(c.EntityB)
	if ea.Type == core.EntityLineSegment && eb.Type == core.EntityLineSegment {
		a0 := sk.Entity(ea.Point[0]).PointGetNum(sk)
		a1 := sk.Entity(ea.Point[1]).PointGetNum(sk)
		b0 := sk.Entity(eb.Point[0]).PointGetNum(sk)
		b1 := sk.Entity(eb.Point[1]).PointGetNum(sk)
		switch {
		case a0.Equals(b0) || a1.Equals(b1):
			// okay, vectors should be drawn in same sense
		case a0.Equals(b1) || a1.Equals(b0):
			// vectors are in opposite sense
			c.Other = true
		}
		// Otherwise no shared point; not clear which intersection to
		// draw.
	}
	if id == cmdRefAngle {
		c.Reference = true
	}
	c.ModifyToSatisfy(sk)
	sk.ClearNewLabel(&c)
	k.add(c, true)
}

// constrainParallel adds the constraint of cmdParallel.
func (k *constraining) constrainParallel() {
	ss := k.ss
	gw := k.gw
	sk := k.sk
	gs := k.gs
	c := k.c

	var pending []core.Constraint
	f0, f1, twoFaces := k.twoFaces()
	switch {
	case twoFaces:
		nc, err := sk.ParallelConstraint(c, f0, f1)
		if err != nil {
			ss.Report(err)
			return
		}
		pending = append(pending, nc)
	case gs.vectors > 1 && gs.vectors == gs.n:
		for k := 1; k < len(gs.vector); k++ {
			nc, err := sk.ParallelConstraint(c, gs.vector[0], gs.vector[k])
			if err != nil {
				ss.Report(err)
				return
			}
			pending = append(pending, nc)
		}
	case gs.lineSegments == 1 && gs.arcs == 1 && (gs.n == 2 || (gs.points == 1 && gs.n == 3)):
		nc, err := sk.TangentConstraint(c, gs.entity[0], gs.entity[1], gs.point[:gs.points]...)
		if err != nil {
			ss.Report(err)
			return
		}
		pending = append(pending, nc)
	case gs.lineSegments == 1 && gs.cubics == 1 && (gs.n == 2 || (gs.points == 1 && gs.n == 3)):
		nc, err := sk.TangentConstraint(c, gs.entity[0], gs.entity[1], gs.point[:gs.points]...)
		if err != nil {
			ss.Report(err)
			return
		}
		pending = append(pending, nc)
	case gs.circlesOrArcs-gs.arcs > 0 && gs.circlesOrArcs+gs.lineSegments == 2 && gs.n == 2:
		nc, err := sk.TangentConstraint(c, gs.entity[0], gs.entity[1])
		if err != nil {
			ss.Report(err)
			return
		}
		pending = append(pending, nc)
	case gs.cubics+gs.arcs == 2 && (gs.n == 2 || (gs.points == 2 && gs.n == 4)):
		if !gw.LockedInWorkplane() {
			k.errorf("Curve-curve tangency must apply in workplane.")
			return
		}
		nc, err := sk.TangentConstraint(c, gs.entity[0], gs.entity[1], gs.point[:gs.points]...)
		if err != nil {
			ss.Report(err)
			return
		}
		pending = append(pending, nc)
	default:
		k.errorf("Bad selection for parallel / tangent constraint. This " +
			"constraint can apply to:\n\n" +
			"    * two faces\n" +
			"    * two or more line segments (parallel)\n" +
			"    * one or more line segments and one or more normals (parallel)\n" +
			"    * two or more normals (parallel)\n" +
			"    * two line segments, arcs, or beziers, that share " +
			"an endpoint (tangent)\n" +
			"    * two line segments, arcs, or beziers, that do not share " +
			"an endpoint and the end point(s) of the curve(s) (tangent)\n" +
			"    * a circle and a line segment, an arc or a circle (tangent)\n")
		return
	}
	k.remember()
	for _, nc := range pending {
		k.add(nc, false)
	}
}

// constrainPerpendicular adds the constraint of cmdPerpendicular.
func (k *constraining) constrainPerpendicular() {
	gs := k.gs
	c := k.c

	a, b, twoFaces := k.twoFaces()
	switch {
	case twoFaces:
	case gs.vectors == 2 && gs.n == 2:
		a, b = gs.vector[0], gs.vector[1]
	default:
		k.errorf("Bad selection for perpendicular constraint. This " +
			"constraint can apply to:\n\n" +
			"    * two faces\n" +
			"    * two line segments\n" +
			"    * a line segment and a normal\n" +
			"    * two normals\n")
		return
	}
	nc, err := k.sk.PerpendicularConstraint(c, a, b)
	if err != nil {
		k.ss.Report(err)
		return
	}
	k.add(nc, true)
}

// constrainWhereDragged adds the constraint of cmdWhereDragged.
func (k *constraining) constrainWhereDragged() {
	gs := k.gs
	c := k.c

	if gs.points == 1 && gs.n == 1 {
		c.Type = core.ConstraintWhereDragged
		c.PtA = gs.point[0]
	} else {
		k.errorf("Bad selection for lock point where dragged constraint. " +
			"This constraint can apply to:\n\n" +
			"    * a point\n")
		return
	}
	k.add(c, true)
}

// constrainComment adds the constraint of cmdComment.
func (k *constraining) constrainComment() {
	ss := k.ss
	gw := k.gw
	gs := k.gs
	c := k.c

	if gs.points == 1 && gs.n == 1 {
		c.Group = gw.activeGroupH()
		c.Workplane = gw.ActiveWorkplane()
		nc, err := k.sk.CommentConstraint(c, gs.point[0], "NEW COMMENT -- DOUBLE-CLICK TO EDIT")
		if err != nil {
			ss.Report(err)
			return
		}
		k.add(nc, true)
	} else {
		gw.pending.operation = pendingCommand
		gw.pending.command = cmdComment
		gw.pending.description = "click center of comment text"
		ss.ScheduleShowTW()
	}
}
