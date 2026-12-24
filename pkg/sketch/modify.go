package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/srf"
)

// This file is the editing tools: rounding a corner with a tangent arc,
// and splitting lines and curves where they intersect. The selection is
// passed in, and what can't be done is an error.

// TangentArcSettings are the user's settings for MakeTangentArc.
type TangentArcSettings struct {
	// Manual uses Radius; otherwise the radius is chosen automatically.
	Manual bool
	Radius float64
	// Modify trims the original entities instead of making them
	// construction and adding trimmed copies. What is constrained to the
	// corner keeps to it: to a point left there (keepCorner).
	Modify bool
	// HoldRadius dimensions the arc's radius, where Manual gives it; else
	// it changes with what the arc rounds.
	HoldRadius bool
}

// isReasonable is true for NaN and huge values, despite its name.
func isReasonable(x float64) bool {
	return math.IsNaN(x) || x > 1e11 || x < -1e11
}

// LockedInWorkplane is whether the active group sketches in a
// workplane.
func (sk *Sketch) LockedInWorkplane() bool {
	return !core.IsFreeIn3D(sk.ActiveWorkplane())
}

// parametricCurve is a line or arc by its parametric equation, for
// finding tangent arcs numerically.
type parametricCurve struct {
	isLine                    bool
	p0, p1                    geom.Vector
	u, v                      geom.Vector
	r, theta0, theta1, dtheta float64
}

func (sk *Sketch) makeParametricCurve(he core.HEntity, reverse bool) parametricCurve {
	pc := parametricCurve{}
	e := sk.MustEntity(he)
	switch e.Type {
	case core.EntityLineSegment:
		pc.isLine = true
		pc.p0 = e.EndpointStart(sk)
		pc.p1 = e.EndpointFinish(sk)
		if reverse {
			pc.p0, pc.p1 = pc.p1, pc.p0
		}

	case core.EntityArcOfCircle:
		pc.isLine = false
		pc.p0 = sk.MustEntity(e.Point[0]).PointGetNum(sk)
		pe := sk.MustEntity(e.Point[1]).PointGetNum(sk)
		pc.r = pe.Minus(pc.p0).Magnitude()
		pc.theta0, pc.theta1, pc.dtheta = e.ArcGetAngles(sk)
		if reverse {
			pc.theta0, pc.theta1 = pc.theta1, pc.theta0
			pc.dtheta = -pc.dtheta
		}
		wrkpln := sk.MustEntity(e.Workplane).NormalEntity(sk)
		pc.u = wrkpln.NormalU(sk)
		pc.v = wrkpln.NormalV(sk)

	default:
		panic("Unexpected entity type")
	}
	return pc
}

func (pc *parametricCurve) lengthForAuto() float64 {
	if pc.isLine {
		// Allow a third of the line to disappear with auto radius
		return pc.p1.Minus(pc.p0).Magnitude() / 3
	}
	// But only a twentieth of the arc; shorter means fewer numerical
	// problems since the curve is more linear over shorter sections.
	return (math.Abs(pc.dtheta) * pc.r) / 20
}

func (pc *parametricCurve) pointAt(t float64) geom.Vector {
	if pc.isLine {
		return pc.p0.Plus(pc.p1.Minus(pc.p0).ScaledBy(t))
	}
	theta := pc.theta0 + pc.dtheta*t
	return pc.p0.Plus(pc.u.ScaledBy(pc.r * libm.Cos(theta)).Plus(pc.v.ScaledBy(pc.r * libm.Sin(theta))))
}

func (pc *parametricCurve) tangentAt(t float64) geom.Vector {
	if pc.isLine {
		return pc.p1.Minus(pc.p0)
	}
	theta := pc.theta0 + pc.dtheta*t
	tv := pc.u.ScaledBy(-pc.r * libm.Sin(theta)).Plus(pc.v.ScaledBy(pc.r * libm.Cos(theta)))
	tv = tv.ScaledBy(pc.dtheta)
	return tv
}

// createRequestTrimmedTo changes or copies entity orig and connects it
// to arc: at t on this curve, to the arc's finish if arcFinish. With
// reuseOrig, orig's finish is moved if pointf, else its start.
func (sk *Sketch) createRequestTrimmedTo(pc *parametricCurve, t float64,
	reuseOrig bool, orig, arc core.HEntity, arcFinish, pointf bool) {
	var e *core.Entity
	if pc.isLine {
		if reuseOrig {
			e = sk.MustEntity(orig)
			i := 0
			if pointf {
				i = 1
			}
			sk.MustEntity(e.Point[i]).PointForceTo(sk, pc.pointAt(t))
			sk.constrainPointIfCoincident(e.Point[i])
		} else {
			hr := sk.AddRequestOfType(RequestLineSegment, false)
			e = sk.MustEntity(hr.Entity(0))
			sk.MustEntity(e.Point[0]).PointForceTo(sk, pc.pointAt(t))
			sk.MustEntity(e.Point[1]).PointForceTo(sk, pc.pointAt(1))
			sk.constrainPointIfCoincident(e.Point[0])
			sk.constrainPointIfCoincident(e.Point[1])
			sk.Constrain(core.ConstraintPtOnLine,
				hr.Entity(1), core.NoEntity, orig, core.NoEntity, false, false)
		}
		sk.Constrain(core.ConstraintArcLineTangent,
			core.NoEntity, core.NoEntity,
			arc, e.H, arcFinish, false)
	} else {
		if reuseOrig {
			e = sk.MustEntity(orig)
			i := 1
			if pointf {
				i = 2
			}
			sk.MustEntity(e.Point[i]).PointForceTo(sk, pc.pointAt(t))
			sk.constrainPointIfCoincident(e.Point[i])
		} else {
			hr := sk.AddRequestOfType(RequestArcOfCircle, false)
			e = sk.MustEntity(hr.Entity(0))
			sk.MustEntity(e.Point[0]).PointForceTo(sk, pc.p0)
			if pc.dtheta > 0 {
				sk.MustEntity(e.Point[1]).PointForceTo(sk, pc.pointAt(t))
				sk.MustEntity(e.Point[2]).PointForceTo(sk, pc.pointAt(1))
			} else {
				sk.MustEntity(e.Point[2]).PointForceTo(sk, pc.pointAt(t))
				sk.MustEntity(e.Point[1]).PointForceTo(sk, pc.pointAt(1))
			}
			sk.constrainPointIfCoincident(e.Point[0])
			sk.constrainPointIfCoincident(e.Point[1])
			sk.constrainPointIfCoincident(e.Point[2])
		}
		// The tangency constraint alone is enough to fully constrain it,
		// so there's no need for more.
		sk.Constrain(core.ConstraintCurveCurveTangent,
			core.NoEntity, core.NoEntity,
			arc, e.H, arcFinish, pc.dtheta < 0)
	}
}

// constrainPointIfCoincident constrains hpt coincident to a point in
// its group and workplane that is numerically coincident with it, if
// one exists.
func (sk *Sketch) constrainPointIfCoincident(hpt core.HEntity) {
	pt := sk.MustEntity(hpt)
	ptv := pt.PointGetNum(sk)

	// The entities are walked in handle order and the first taken.
	var found core.HEntity
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.H == pt.H {
			continue
		}
		if !e.IsPoint() {
			continue
		}
		if e.Group != pt.Group {
			continue
		}
		if e.Workplane != pt.Workplane {
			continue
		}

		ev := e.PointGetNum(sk)
		if !ev.Equals(ptv) {
			continue
		}

		if found.V == 0 || e.H.V < found.V {
			found = e.H
		}
	}
	if found.V != 0 {
		sk.ConstrainCoincident(hpt, found)
	}
}

// MakeTangentArc rounds the corner at point hpt, where two
// non-construction line segments or arcs join, with a tangent arc.
func (sk *Sketch) MakeTangentArc(hpt core.HEntity, settings TangentArcSettings) error {
	return sk.MakeTangentArcs([]core.HEntity{hpt}, settings)
}

// MakeTangentArcs rounds the corners at the points given, as
// MakeTangentArc does each, in one step: all of them or, where one can't
// be rounded, none. Points at one corner, as the ends of its two lines
// are, round it once. A radius to hold is a dimension on the first arc,
// which the others are equal to.
func (sk *Sketch) MakeTangentArcs(points []core.HEntity, settings TangentArcSettings) error {
	if !sk.LockedInWorkplane() {
		return errors.New("must be sketching in workplane to create tangent arc")
	}
	// The rounding of one corner may change the points of another, but
	// not where it is.
	var corners []geom.Vector
	for _, hpt := range points {
		p := sk.MustEntity(hpt).PointGetNum(sk)
		if !slices.ContainsFunc(corners, p.Equals) {
			corners = append(corners, p)
		}
	}
	sk.PushFromCurrentOnto(&sk.Undo)
	var arcs []core.HEntity
	for i, p := range corners {
		arc, err := sk.roundSketchCorner(p, settings)
		if err != nil {
			if i == 0 {
				sk.UndoDropNewest(1)
				return err
			}
			sk.PopOntoCurrentFrom(&sk.Undo)
			return fmt.Errorf("no corner is rounded, for the one at (%.4g, %.4g, %.4g): %w", p.X, p.Y, p.Z, err)
		}
		arcs = append(arcs, arc)
	}
	sk.UndoClearStack(&sk.Redo)
	sk.revision.Change++

	if !settings.Manual || !settings.HoldRadius {
		return nil
	}
	for i, arc := range arcs {
		c := core.Constraint{Type: core.ConstraintDiameter, Group: sk.ActiveGroup(), Workplane: sk.ActiveWorkplane(),
			EntityA: arc, ValA: 2 * settings.Radius, Other: true}
		if i > 0 {
			c.Type, c.EntityA, c.EntityB, c.ValA, c.Other = core.ConstraintEqualRadius, arcs[0], arc, 0, false
		} else {
			sk.ClearNewLabel(&c)
		}
		sk.AddConstraintRemember(&c, false)
		sk.SettleConstraint(c.H)
	}
	return nil
}

// roundSketchCorner rounds the corner at pshared for MakeTangentArcs, and
// returns the arc. It changes nothing where it fails.
func (sk *Sketch) roundSketchCorner(pshared geom.Vector, settings TangentArcSettings) (arc core.HEntity, err error) {

	// First, find two requests (that are not construction, and that are
	// in our group and workplane) that generate entities that have an
	// endpoint at our vertex to be rounded.
	c := 0
	var hreq [2]core.HRequest
	var hent [2]core.HEntity
	var pointf [2]bool
	for i := range sk.Requests {
		r := &sk.Requests[i]
		if r.Group != sk.ActiveGroup() {
			continue
		}
		if r.Workplane != sk.ActiveWorkplane() {
			continue
		}
		if r.Construction {
			continue
		}
		if r.Type != RequestLineSegment && r.Type != RequestArcOfCircle {
			continue
		}

		e := sk.MustEntity(r.H.Entity(0))
		ps := e.EndpointStart(sk)
		pf := e.EndpointFinish(sk)

		if ps.Equals(pshared) || pf.Equals(pshared) {
			if c < 2 {
				// We record the entity and request handles, and whether
				// the vertex to be rounded is the start or finish of
				// this entity.
				hent[c] = e.H
				hreq[c] = r.H
				pointf[c] = pf.Equals(pshared)
			}
			c++
		}
	}
	if c != 2 {
		return arc, errors.New("to create a tangent arc, select a point where two " +
			"non-construction lines or circles in this group and " +
			"workplane join")
	}

	wrkpl := sk.MustEntity(sk.ActiveWorkplane())
	wn := wrkpl.NormalEntity(sk).NormalN(sk)

	// Based on these two entities, we make the objects that we'll use to
	// numerically find the tangent arc.
	var pc [2]parametricCurve
	pc[0] = sk.makeParametricCurve(hent[0], pointf[0])
	pc[1] = sk.makeParametricCurve(hent[1], pointf[1])

	var pinter geom.Vector
	r, vv := 0.0, 0.0
	// We now do Newton iterations to find the tangent arc, and its
	// positions t back along the two curves, starting from shared point
	// of the curves at t = 0. Lots of iterations helps convergence, and
	// this is still ~10 ms for everything.
	iters := 1000
	t := [2]float64{0, 0}
	var tp [2]float64
	for i := range iters + 20 {
		p0 := pc[0].pointAt(t[0])
		p1 := pc[1].pointAt(t[1])
		t0 := pc[0].tangentAt(t[0])
		t1 := pc[1].tangentAt(t[1])

		pinter = geom.AtIntersectionOfLines(p0, p0.Plus(t0), p1, p1.Plus(t1))

		// The sign of vv determines whether shortest distance is
		// clockwise or anti-clockwise.
		v := wn.Cross(t0).WithMagnitude(1)
		vv = t1.Dot(v)

		dot := t0.WithMagnitude(1).Dot(t1.WithMagnitude(1))
		theta := libm.Acos(dot)

		if settings.Manual {
			r = settings.Radius
		} else {
			r = 200 / sk.view().Scale
			// Set the radius so that no more than one third of the
			// line segment disappears.
			r = geom.Min(r, pc[0].lengthForAuto()*libm.Tan(theta/2))
			r = geom.Min(r, pc[1].lengthForAuto()*libm.Tan(theta/2))
		}
		// We are source-stepping the radius, to improve convergence. So
		// ramp that for most of the iterations, and then do a few at
		// the end with that constant for polishing.
		if i < iters {
			r *= 0.1 + 0.9*float64(i)/float64(iters)
		}

		// The distance from the intersection of the lines to the endpoint
		// of the arc, along each line.
		el := r / libm.Tan(theta/2)

		// Compute the endpoints of the arc, for each curve
		pa0 := pinter.Plus(t0.WithMagnitude(el))
		pa1 := pinter.Plus(t1.WithMagnitude(el))

		tp[0] = t[0]
		tp[1] = t[1]

		// And convert those points to parameter values along the curve.
		t[0] += pa0.Minus(p0).DivProjected(t0)
		t[1] += pa1.Minus(p1).DivProjected(t1)
	}

	// Stupid check for convergence, and for an out of range result (as
	// we would get, for example, if the line is too short to fit the
	// rounding arc).
	if math.Abs(tp[0]-t[0]) > 1e-3 || math.Abs(tp[1]-t[1]) > 1e-3 ||
		t[0] < 0.01 || t[1] < 0.01 ||
		t[0] > 0.99 || t[1] > 0.99 ||
		isReasonable(t[0]) || isReasonable(t[1]) {
		return arc, errors.New("couldn't round this corner. Try a smaller radius, or try " +
			"creating the desired geometry by hand with tangency " +
			"constraints")
	}

	// Compute the location of the center of the arc
	center := pc[0].pointAt(t[0])
	v0inter := pinter.Minus(center)
	var a, b int
	if vv < 0 {
		a, b = 1, 2
		center = center.Minus(v0inter.Cross(wn).WithMagnitude(r))
	} else {
		a, b = 2, 1
		center = center.Plus(v0inter.Cross(wn).WithMagnitude(r))
	}

	// Trim the original entities, or make them construction and trim
	// copies, according to user preference; but one whose length a
	// constraint holds is copied in any case, as the constraint is on
	// the whole of it.
	var trim [2]bool
	for i := range trim {
		trim[i] = settings.Modify && !sk.lengthConstrained(hent[i])
		if !trim[i] {
			sk.Request(hreq[i]).Construction = true
		}
	}
	sk.keepCorner(pshared, hent, pointf, trim)

	// Create and position the new tangent arc.
	harc := sk.AddRequestOfType(RequestArcOfCircle, false)
	earc := sk.MustEntity(harc.Entity(0))
	hearc := earc.H

	sk.MustEntity(earc.Point[0]).PointForceTo(sk, center)
	sk.MustEntity(earc.Point[a]).PointForceTo(sk, pc[0].pointAt(t[0]))
	sk.MustEntity(earc.Point[b]).PointForceTo(sk, pc[1].pointAt(t[1]))

	// Modify or duplicate the original entities and connect them to the
	// tangent arc.
	sk.createRequestTrimmedTo(&pc[0], t[0], trim[0],
		hent[0], hearc, b == 1, pointf[0])
	sk.createRequestTrimmedTo(&pc[1], t[1], trim[1],
		hent[1], hearc, a == 1, pointf[1])
	// The points on a trimmed line, the corners kept on it among them,
	// are at other places along it now.
	for i := range sk.Constraints {
		if c := &sk.Constraints[i]; c.EntityA == hent[0] || c.EntityA == hent[1] {
			c.SeedParam(sk)
		}
	}
	return hearc, nil
}

// lengthConstrained reports whether a constraint holds the length of
// line or arc he, or the place of its middle, by the entity and not by
// its ends: trimmed, it would mean another length.
func (sk *Sketch) lengthConstrained(he core.HEntity) bool {
	return slices.ContainsFunc(sk.Constraints, func(c core.Constraint) bool {
		if !slices.Contains([]core.HEntity{c.EntityA, c.EntityB, c.EntityC, c.EntityD}, he) {
			return false
		}
		switch c.Type {
		case core.ConstraintEqualLengthLines, core.ConstraintLengthRatio, core.ConstraintLengthDifference,
			core.ConstraintArcArcLenRatio, core.ConstraintArcLineLenRatio,
			core.ConstraintArcArcDifference, core.ConstraintArcLineDifference,
			core.ConstraintEqualLineArcLen, core.ConstraintEqLenPtLineD,
			core.ConstraintAtMidpoint:
			return true
		}
		return false
	})
}

// keepCorner readies the corner at pshared, where the ends of hent that
// pointf says meet (its finish, or its start), for its rounding: the ends
// of those to be trimmed are freed to move back along them. What else is
// constrained to such an end, a dimension or another point, meant the
// corner, so it goes to a point that stays there: the end of the one not
// trimmed, or a new one, which the lines and circles of the two hold.
func (sk *Sketch) keepCorner(pshared geom.Vector, hent [2]core.HEntity, pointf, trim [2]bool) {
	if !trim[0] && !trim[1] {
		return
	}
	var end [2]core.HEntity
	for i, he := range hent {
		e := sk.MustEntity(he)
		k := 0
		if e.Type == core.EntityArcOfCircle {
			k = 1
		}
		if pointf[i] {
			k++
		}
		end[i] = e.Point[k]
	}
	freed := func(h core.HEntity) bool { return trim[0] && h == end[0] || trim[1] && h == end[1] }
	isEnd := func(h core.HEntity) bool { return h == end[0] || h == end[1] }
	joinsEnds := func(c *core.Constraint) bool {
		return c.Type == core.ConstraintPointsCoincident && isEnd(c.PtA) && isEnd(c.PtB)
	}

	var corner core.HEntity
	switch {
	case !trim[0]:
		corner = end[0]
	case !trim[1]:
		corner = end[1]
	case slices.ContainsFunc(sk.Constraints, func(c core.Constraint) bool {
		return !joinsEnds(&c) && (freed(c.PtA) || freed(c.PtB))
	}):
		corner = sk.AddRequestOfType(RequestDatumPoint, false).Entity(0)
		sk.MustEntity(corner).PointForceTo(sk, pshared)
	}

	kept := make([]core.Constraint, 0, len(sk.Constraints))
	for _, c := range sk.Constraints {
		if joinsEnds(&c) {
			continue
		}
		a, b := c.PtA, c.PtB
		if freed(a) {
			c.PtA = corner
		}
		if freed(b) {
			c.PtB = corner
		}
		// Both ends on one other point are one constraint now.
		if (c.PtA != a || c.PtB != b) && c.Type == core.ConstraintPointsCoincident &&
			slices.ContainsFunc(kept, func(k core.Constraint) bool {
				return k.Type == c.Type && k.Workplane == c.Workplane &&
					(k.PtA == c.PtA && k.PtB == c.PtB || k.PtA == c.PtB && k.PtB == c.PtA)
			}) {
			continue
		}
		kept = append(kept, c)
	}
	sk.Constraints = kept
	if corner.V == 0 {
		return
	}
	for i, he := range hent {
		if !trim[i] {
			continue
		}
		on := core.ConstraintPtOnLine
		if sk.MustEntity(he).Type == core.EntityArcOfCircle {
			on = core.ConstraintPtOnCircle
		}
		sk.Constrain(on, corner, core.NoEntity, he, core.NoEntity, false, false)
	}
}

// splitLine splits line segment he at pinter into two, and returns the
// point where they join.
func (sk *Sketch) splitLine(he core.HEntity, pinter geom.Vector) core.HEntity {
	// Save the original endpoints, since we're about to delete this
	// entity.
	e01 := sk.MustEntity(he)
	hep0, hep1 := e01.Point[0], e01.Point[1]
	p0 := sk.MustEntity(hep0).PointGetNum(sk)
	p1 := sk.MustEntity(hep1).PointGetNum(sk)

	if p0.Equals(pinter) {
		return hep0
	}

	if p1.Equals(pinter) {
		return hep1
	}

	// Add the two line segments this one gets split into.
	r0i := sk.AddRequestOfType(RequestLineSegment, false)
	ri1 := sk.AddRequestOfType(RequestLineSegment, false)

	e0i := sk.MustEntity(r0i.Entity(0))
	ei1 := sk.MustEntity(ri1.Entity(0))
	e0iPt, ei1Pt := e0i.Point, ei1.Point

	sk.MustEntity(e0iPt[0]).PointForceTo(sk, p0)
	sk.MustEntity(e0iPt[1]).PointForceTo(sk, pinter)
	sk.MustEntity(ei1Pt[0]).PointForceTo(sk, pinter)
	sk.MustEntity(ei1Pt[1]).PointForceTo(sk, p1)

	sk.ReplacePointInConstraints(hep0, e0iPt[0])
	sk.ReplacePointInConstraints(hep1, ei1Pt[1])
	sk.ConstrainCoincident(e0iPt[1], ei1Pt[0])
	return e0iPt[1]
}

// splitCircle splits circle or arc he at pinter: a circle into a 360
// degree arc, an arc into two about one centre. It returns the point at
// the split. Where the original is about to be deleted, its constraints
// go to what replaces it.
func (sk *Sketch) splitCircle(he core.HEntity, pinter geom.Vector) core.HEntity {
	circle := sk.MustEntity(he)
	if circle.Type == core.EntityCircle {
		// Start with an unbroken circle, split it into a 360 degree arc.
		center := sk.MustEntity(circle.Point[0]).PointGetNum(sk)

		hr := sk.AddRequestOfType(RequestArcOfCircle, false)

		arcPt := sk.MustEntity(hr.Entity(0)).Point

		sk.MustEntity(arcPt[0]).PointForceTo(sk, center)
		sk.MustEntity(arcPt[1]).PointForceTo(sk, pinter)
		sk.MustEntity(arcPt[2]).PointForceTo(sk, pinter)

		if sk.splitDeletes(he) {
			sk.ReplacePointInConstraints(circle.Point[0], arcPt[0])
			sk.replaceArcInConstraints(he, hr.Entity(0), hr.Entity(0))
		}
		sk.ConstrainCoincident(arcPt[1], arcPt[2])
		return arcPt[1]
	}

	// Start with an arc, break it in to two arcs
	hc, hs, hf := circle.Point[0], circle.Point[1], circle.Point[2]
	center := sk.MustEntity(hc).PointGetNum(sk)
	start := sk.MustEntity(hs).PointGetNum(sk)
	finish := sk.MustEntity(hf).PointGetNum(sk)

	hr0 := sk.AddRequestOfType(RequestArcOfCircle, false)
	hr1 := sk.AddRequestOfType(RequestArcOfCircle, false)

	arc0Pt := sk.MustEntity(hr0.Entity(0)).Point
	arc1Pt := sk.MustEntity(hr1.Entity(0)).Point

	sk.MustEntity(arc0Pt[0]).PointForceTo(sk, center)
	sk.MustEntity(arc0Pt[1]).PointForceTo(sk, start)
	sk.MustEntity(arc0Pt[2]).PointForceTo(sk, pinter)

	sk.MustEntity(arc1Pt[0]).PointForceTo(sk, center)
	sk.MustEntity(arc1Pt[1]).PointForceTo(sk, pinter)
	sk.MustEntity(arc1Pt[2]).PointForceTo(sk, finish)

	sk.ReplacePointInConstraints(hs, arc0Pt[1])
	sk.ReplacePointInConstraints(hf, arc1Pt[2])
	if sk.splitDeletes(he) {
		sk.ReplacePointInConstraints(hc, arc0Pt[0])
		sk.replaceArcInConstraints(he, hr0.Entity(0), hr1.Entity(0))
	}
	sk.ConstrainCoincident(arc0Pt[2], arc1Pt[1])
	// The two stay parts of one circle. Where they close one, sharing
	// both ends, one centre for both is redundant with their radii, and
	// equal radii hold them instead, but for two halves, whose radii
	// don't change as a centre leaves the line between the ends.
	if sk.TryConstrain(core.ConstraintPointsCoincident, arc0Pt[0], arc1Pt[0],
		core.NoEntity, core.NoEntity, false, false).V == 0 {
		sk.TryConstrain(core.ConstraintEqualRadius, core.NoEntity, core.NoEntity,
			hr0.Entity(0), hr1.Entity(0), false, false)
	}
	return arc0Pt[2]
}

// splitDeletes reports whether splitEntity deletes entity he when it has
// split it: he is a request's own, of the active group, and not
// construction.
func (sk *Sketch) splitDeletes(he core.HEntity) bool {
	if !he.IsFromRequest() || he != he.Request().Entity(0) {
		return false
	}
	r := sk.Request(he.Request())
	return r.Group == sk.ActiveGroup() && !r.Construction
}

// replaceArcInConstraints moves the constraints on circle or arc he that
// still mean the same once it is split in two: on its radius to the part
// at its start, tangent at an end to the part with that end. Those on
// its length are left, to go with it.
func (sk *Sketch) replaceArcInConstraints(he, atStart, atFinish core.HEntity) {
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		part := func(finish bool) core.HEntity {
			if finish {
				return atFinish
			}
			return atStart
		}
		a, b := atStart, atStart
		switch c.Type {
		case core.ConstraintDiameter, core.ConstraintEqualRadius, core.ConstraintPtOnCircle:
		case core.ConstraintArcLineTangent, core.ConstraintCurveCurveTangent:
			if sk.MustEntity(he).Type == core.EntityCircle {
				// It touches the circle somewhere, which may be on either
				// part and is at no end of them.
				continue
			}
			if sk.TangentToCircle(c) {
				break
			}
			a, b = part(c.Other), part(c.Other2)
		default:
			continue
		}
		if c.EntityA == he {
			c.EntityA = a
		}
		if c.EntityB == he {
			c.EntityB = b
		}
	}
}

// splitCubic splits cubic he at pinter into cubic segments, and returns
// the point at the split.
func (sk *Sketch) splitCubic(he core.HEntity, pinter geom.Vector) core.HEntity {
	// Save the original endpoints, since we're about to delete this
	// entity.
	e01 := sk.MustEntity(he)
	var sbl srf.SBezierList
	GenerateEntityBeziers(e01, &sbl, &Runtime{Sketch: sk})

	hep0 := e01.Point[0]
	hep1 := e01.Point[3+e01.ExtraPoints]
	var hep0n, hep1n, hepin core.HEntity // the new start and finish points, and the intersection point

	// The curve may consist of multiple cubic segments. So find which
	// one contains the intersection point.
	for i := range sbl.Curves {
		sb := &sbl.Curves[i]
		if sb.Degree != 3 {
			panic("Expected a cubic bezier")
		}

		t, _ := sb.ClosestPointTo(pinter, false)
		if pinter.Equals(sb.PointAt(t)) {
			// Split that segment at the intersection.
			var b0i, bi1 srf.SBezier
			b01 := *sb
			b01.SplitAt(t, &b0i, &bi1)

			// Add the two cubic segments this one gets split into.
			r0i := sk.AddRequestOfType(RequestCubic, false)
			ri1 := sk.AddRequestOfType(RequestCubic, false)

			e0iPt := sk.MustEntity(r0i.Entity(0)).Point
			ei1Pt := sk.MustEntity(ri1.Entity(0)).Point

			for j := range 4 {
				sk.MustEntity(e0iPt[j]).PointForceTo(sk, b0i.Ctrl[j])
			}
			for j := range 4 {
				sk.MustEntity(ei1Pt[j]).PointForceTo(sk, bi1.Ctrl[j])
			}

			sk.ConstrainCoincident(e0iPt[3], ei1Pt[0])
			if i == 0 {
				hep0n = e0iPt[0]
			}
			hep1n = ei1Pt[3]
			hepin = e0iPt[3]
		} else {
			r := sk.AddRequestOfType(RequestCubic, false)
			ePt := sk.MustEntity(r.Entity(0)).Point

			for j := range 4 {
				sk.MustEntity(ePt[j]).PointForceTo(sk, sb.Ctrl[j])
			}

			if i == 0 {
				hep0n = ePt[0]
			}
			hep1n = ePt[3]
		}
	}

	sk.ReplacePointInConstraints(hep0, hep0n)
	sk.ReplacePointInConstraints(hep1, hep1n)
	return hepin
}

// splitEntity splits line, circle or cubic he at pinter, deletes the
// request it came from (unless that's construction or in another
// group), and returns the point at the split.
func (sk *Sketch) splitEntity(he core.HEntity, pinter geom.Vector) (core.HEntity, error) {
	e := sk.MustEntity(he)
	before := make(map[core.HRequest]bool, len(sk.Requests))
	for i := range sk.Requests {
		before[sk.Requests[i].H] = true
	}

	var ret core.HEntity
	switch {
	case e.IsCircle():
		ret = sk.splitCircle(he, pinter)

	case e.Type == core.EntityLineSegment:
		ret = sk.splitLine(he, pinter)

	case e.Type == core.EntityCubic || e.Type == core.EntityCubicPeriodic:
		ret = sk.splitCubic(he, pinter)

	default:
		return core.NoEntity, errors.New("couldn't split this entity; lines, circles, or cubics only")
	}

	// Finally, delete the request that generated the original entity.
	// If the user wants to keep the old entities around, they can just
	// mark them construction first. Only delete the original request if we
	// actually made a split (i.e. the split point is not from the
	// original request).
	if hr := he.Request(); sk.splitDeletes(he) && hr != ret.Request() {
		// What replaces it is drawn in its style.
		style := sk.Request(hr).Style
		for i := range sk.Requests {
			if r := &sk.Requests[i]; !before[r.H] {
				r.Style = style
			}
		}
		sk.Request(hr).Tag = 1
		sk.DeleteTaggedRequests()
	}

	return ret, nil
}

// SplitLinesOrCurves splits the selected entities where they intersect:
// two lines, circles, arcs or cubics, or one of them and a point on it.
// Of several intersections it takes the one the view shows closest to
// mouse, in the default view's screen coordinates.
func (sk *Sketch) SplitLinesOrCurves(selection []Selection, mouse geom.Point2d) error {
	if !sk.LockedInWorkplane() {
		return errors.New("must be sketching in workplane to split")
	}

	// The counts of the selection used here.
	var points, lineSegments, circlesOrArcs, cubics, periodicCubics int
	var point, entity []core.HEntity
	for _, s := range selection {
		if s.Entity.V == 0 {
			continue
		}
		e := sk.MustEntity(s.Entity)
		if e.IsPoint() {
			points++
			point = append(point, s.Entity)
		} else {
			entity = append(entity, s.Entity)
		}
		switch e.Type {
		case core.EntityLineSegment:
			lineSegments++
		case core.EntityCubic:
			cubics++
		case core.EntityCubicPeriodic:
			periodicCubics++
		case core.EntityArcOfCircle, core.EntityCircle:
			circlesOrArcs++
		}
	}
	n := lineSegments + circlesOrArcs + cubics + periodicCubics
	if !((n == 2 && points == 0) || (n == 1 && points == 1)) {
		return errors.New("select two entities that intersect each other " +
			"(e.g. two lines/circles/arcs or a line/circle/arc and a point)")
	}

	splitAtPoint := points == 1
	ha := entity[0]
	var hb core.HEntity
	if splitAtPoint {
		hb = point[0]
	} else {
		hb = entity[1]
	}

	ea := sk.MustEntity(ha)
	eb := sk.MustEntity(hb)
	var pi geom.Vector

	// First, decide the point where we're going to make the split.
	foundInters := false
	if splitAtPoint {
		// One of the entities is a point, and this point must be on the
		// other entity. Verify that a corresponding point-coincident
		// constraint exists for the point/entity.
		var p0, p1 geom.Vector
		if ea.Type == core.EntityLineSegment {
			p0 = ea.EndpointStart(sk)
			p1 = ea.EndpointFinish(sk)
		}

		for i := range sk.Constraints {
			sk.Constraints[i].Tag = 0
		}

		for i := range sk.Constraints {
			c := &sk.Constraints[i]
			if c.PtA.Request() == hb.Request() &&
				c.EntityA.Request() == ha.Request() {
				pi = sk.MustEntity(c.PtA).PointGetNum(sk)

				if ea.Type == core.EntityLineSegment && !pi.OnLineSegment(p0, p1, geom.LengthEps) {
					// The point isn't between line endpoints, so there
					// isn't an actual intersection.
					continue
				}

				c.Tag = 1
				foundInters = true
				break
			}
		}
	} else {
		// Compute the possibly-rational Bezier curves for each of these
		// non-point entities...
		rt := &Runtime{Sketch: sk}
		var sbla, sblb srf.SBezierList
		GenerateEntityBeziers(ea, &sbla, rt)
		GenerateEntityBeziers(eb, &sblb, rt)
		// ... and then compute the points where they intersect, based on
		// those curves.
		var inters srf.SPointList
		sbla.AllIntersectionsWith(&sblb, &inters, sk.tol)

		// If there's multiple points, then take the one closest to the
		// mouse pointer.
		if len(inters.Points) > 0 {
			dmin := geom.VeryPositive
			for _, sp := range inters.Points {
				d := sk.ProjectPoint(sp.P).DistanceTo(mouse)
				if d < dmin {
					dmin = d
					pi = sp.P
				}
			}

			foundInters = true
		}
	}

	// Then, actually split the entities.
	if !foundInters {
		return errors.New("can't split; no intersection found")
	}

	sk.UndoRemember()

	// Remove any constraints we're going to replace.
	kept := sk.Constraints[:0]
	for _, c := range sk.Constraints {
		if c.Tag == 0 {
			kept = append(kept, c)
		}
	}
	sk.Constraints = kept

	// A failed split is reported and the rest carries on.
	hia, err := sk.splitEntity(ha, pi)
	// splitEntity adds the coincident constraints to join the split
	// halves of each original entity; and then we add the constraint to
	// join the two entities together at the split point.
	if splitAtPoint {
		// Remove datum point, as it has now been superseded by the split
		// point.
		for i := range sk.Requests {
			sk.Requests[i].Tag = 0
		}
		for i := range sk.Requests {
			r := &sk.Requests[i]
			if r.H == hb.Request() {
				if r.Type == RequestDatumPoint {
					// Delete datum point.
					r.Tag = 1
					sk.FixConstraintsForRequestBeingDeleted(r.H)
				} else {
					// Add constraint if not datum point, but endpoint of
					// line/arc etc.
					sk.ConstrainCoincident(hia, hb)
				}
				break
			}
		}
		keptR := sk.Requests[:0]
		for _, r := range sk.Requests {
			if r.Tag == 0 {
				keptR = append(keptR, r)
			}
		}
		sk.Requests = keptR
	} else {
		// Split second non-point entity and add constraint.
		hib, errB := sk.splitEntity(hb, pi)
		if err == nil {
			err = errB
		}
		if hia.V != 0 && hib.V != 0 {
			sk.ConstrainCoincident(hia, hib)
		}
	}
	return err
}
