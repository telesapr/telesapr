package core

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// ConstraintGear ties the turn of one part about its axis to another's
// about its own, and ConstraintRack a part's turn to another's travel.
// The parts' angles alone can't say how: at a ratio of 1 to 3 the first
// back where it was may have the second at any of three places, and
// which of them depends on how many times it went round. So the turn of
// the first is an unknown of the solve, the constraint's param (ValP),
// in radians since the mate was made and past a whole turn as it goes;
// it is saved with the sketch as every param is. Two equations hold it:
// the first part stands where that turn puts it, and the second where
// the turn times the ratio does. Together they take one freedom.
//
// The turns are not counted in the frame of the drawing but from the
// line between the two centres, as teeth in mesh see them, and a rack's
// from the rack's own direction. So a planet carried round its sun, or
// a pinion that rolls along a rack held still, turns as it should, with
// no third part, the carrier, to name.
//
// EntityA is the first part's circle, or the pinion's; EntityB the
// second's circle, or a line of the rack along which it travels. ValA
// is how many turns the second makes for one of the first, or how far
// the rack goes in a turn, in mm; it has no sign, and which way the
// second goes follows from how the circles lie (Other2, set by Mesh)
// and from Other, which turns that about: a gear inside a ring, or
// pulleys on a belt. PhaseA is the angle, in degrees, of the line of
// centres in the first circle's frame where the turn is 0, and PhaseB
// that in the second's, or the rack's travel then.

// meshLeast is the least a line of centres may be, square to an axis,
// for the turn about the axis to be counted from it, in mm.
const meshLeast = 1e-6

// IsMesh reports whether the constraint is a gear or a rack mate.
func (c *ConstraintBase) IsMesh() bool {
	return c.Type == ConstraintGear || c.Type == ConstraintRack
}

// MeshRate is how far the second part goes, signed, for a radian of the
// first's turn: radians of its angle for a gear, mm for a rack.
func (c *ConstraintBase) MeshRate() float64 {
	r := c.ValA
	if c.Type == ConstraintRack {
		r /= 2 * math.Pi
	}
	if c.Other2 == (c.Type == ConstraintRack) {
		// Meshed from outside, gears go opposite ways about normals that
		// point the same way; a rack goes back for a pinion on the other
		// side of its line.
		r = -r
	}
	if c.Other {
		r = -r
	}
	return r
}

// meshAxis is the centre and the frame of circle h of a gear, where it
// is now.
func meshAxis(sk EntitySketch, h HEntity) (o, n, u, v geom.Vector) {
	e := mustEntity(sk, h)
	ne := e.NormalEntity(sk)
	return mustEntity(sk, e.Point[0]).PointGetNum(sk), ne.NormalN(sk), ne.NormalU(sk), ne.NormalV(sk)
}

// MeshLine is what the turns are counted from where the parts are now:
// for a gear from the first centre to the second, for a rack a unit
// vector along it; and from the rack's line's start to the pinion's
// centre.
func (c *Constraint) MeshLine(sk EntitySketch) (line, toPinion geom.Vector) {
	oa, _, _, _ := meshAxis(sk, c.EntityA)
	if c.Type == ConstraintGear {
		ob, _, _, _ := meshAxis(sk, c.EntityB)
		return ob.Minus(oa), geom.Vector{}
	}
	l := mustEntity(sk, c.EntityB)
	return l.VectorGetNum(sk).WithMagnitude(1), oa.Minus(mustEntity(sk, l.Point[0]).PointGetNum(sk))
}

// angleOf is the angle of line in the frame u, v, in radians from -π to
// π.
func angleOf(line, u, v geom.Vector) float64 {
	return math.Atan2(line.Dot(v), line.Dot(u))
}

// MeshAt is where the two parts are: the angle of the line of centres
// in the first's frame, in radians within half a turn of 0, and that in
// the second's, or the rack's travel in mm.
func (c *Constraint) MeshAt(sk EntitySketch) (a, b float64) {
	line, toPinion := c.MeshLine(sk)
	_, _, u, v := meshAxis(sk, c.EntityA)
	a = angleOf(line, u, v)
	if c.Type == ConstraintRack {
		return a, toPinion.Dot(line)
	}
	_, _, u, v = meshAxis(sk, c.EntityB)
	return a, angleOf(line, u, v)
}

// MeshRunsOut reports whether the line of centres is along either axis,
// as of two parts on one shaft: no turn can be counted from it then.
func (c *Constraint) MeshRunsOut(sk EntitySketch) bool {
	line, _ := c.MeshLine(sk)
	square := func(h HEntity) float64 {
		_, n, _, _ := meshAxis(sk, h)
		return line.Cross(n).Magnitude()
	}
	return square(c.EntityA) < meshLeast || c.Type == ConstraintGear && square(c.EntityB) < meshLeast
}

// MeshTurn is the first part's turn since the mate was made, in radians
// of its angle.
func (c *Constraint) MeshTurn(sk EntitySketch) float64 {
	if sk.Param(c.ValP) == nil {
		return 0
	}
	return paramVal(sk, c.ValP)
}

// SetMeshTurn gives the first part's turn the value t.
func (c *Constraint) SetMeshTurn(sk EntitySketch, t float64) {
	if sk.Param(c.ValP) != nil {
		setParamVal(sk, c.ValP, t)
	}
}

// MeshWants is where the mate puts the two parts at turn t of the
// first, as MeshAt has it, but whole turns kept.
func (c *Constraint) MeshWants(t float64) (a, b float64) {
	b = c.PhaseB
	if c.Type == ConstraintGear {
		b *= math.Pi / 180
	}
	return c.PhaseA*math.Pi/180 + t, b + c.MeshRate()*t
}

// Mesh meshes the two parts where they are: the phases are what the
// parts' places make them at the turn there is, and which way the
// second goes what the lie of the circles makes it. Of two gears, their
// rims go the same way where they are nearest each other; where they
// cross there, as a worm's and its wheel's, the gears go opposite ways
// about their normals. A pinion rolls on the side of the rack's line it
// is on.
func (c *Constraint) Mesh(sk EntitySketch) {
	line, toPinion := c.MeshLine(sk)
	_, na, _, _ := meshAxis(sk, c.EntityA)
	if c.Type == ConstraintRack {
		c.Other2 = na.Cross(line).Dot(toPinion) < -meshLeast
	} else {
		_, nb, _, _ := meshAxis(sk, c.EntityB)
		// The rims' ways at their nearest, each about its own normal,
		// the second's from the line of centres reversed.
		ra, rb := na.Cross(line), nb.Cross(line.ScaledBy(-1))
		c.Other2 = ra.Dot(rb) > 1e-6*ra.Magnitude()*rb.Magnitude()
	}
	t := c.MeshTurn(sk)
	a, b := c.MeshAt(sk)
	c.PhaseA = (a - t) * 180 / math.Pi
	c.PhaseB = b - c.MeshRate()*t
	if c.Type == ConstraintGear {
		c.PhaseB *= 180 / math.Pi
	}
}

// MeshOpposite reports whether a part stands half a turn from where the
// mate puts it: its equation, the line of centres in the half-plane at
// an angle, holds there too.
func (c *Constraint) MeshOpposite(sk EntitySketch) bool {
	a, b := c.MeshAt(sk)
	wa, wb := c.MeshWants(c.MeshTurn(sk))
	return math.Cos(a-wa) < 0 || c.Type == ConstraintGear && math.Cos(b-wb) < 0
}

// meshEquations appends the equations of a gear or a rack mate.
func (c *Constraint) meshEquations(sk EntitySketch, l *[]Equation) {
	turn := NewParam(c.ValP)
	rad := func(deg float64) *Expr { return NewConstant(deg * math.Pi / 180) }
	second := turn.Times(NewConstant(c.MeshRate()))

	ea, eb := mustEntity(sk, c.EntityA), mustEntity(sk, c.EntityB)
	oa := mustEntity(sk, ea.Point[0]).PointGetExprs(sk)
	// line has no part across the half-plane at angle in e's frame.
	at := func(e *Entity, line ExprVector, angle *Expr, index int) {
		ne := e.NormalEntity(sk)
		across := ne.NormalExprsV(sk).ScaledBy(angle.Cos()).Minus(ne.NormalExprsU(sk).ScaledBy(angle.Sin()))
		c.addEq(l, line.Dot(across), index)
	}
	if c.Type == ConstraintGear {
		line := mustEntity(sk, eb.Point[0]).PointGetExprs(sk).Minus(oa)
		at(ea, line, rad(c.PhaseA).Plus(turn), 0)
		at(eb, line, rad(c.PhaseB).Plus(second), 1)
		return
	}
	// The rack is rigid: the length of its line is a number.
	dir := eb.VectorGetExprs(sk).ScaledBy(NewConstant(1 / eb.VectorGetNum(sk).Magnitude()))
	at(ea, dir, rad(c.PhaseA).Plus(turn), 0)
	start := mustEntity(sk, eb.Point[0]).PointGetExprs(sk)
	c.addEq(l, oa.Minus(start).Dot(dir).Minus(NewConstant(c.PhaseB)).Minus(second), 1)
}
