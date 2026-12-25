package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// A linked part is placed by a move, in mm, and a turn, a quaternion,
// whose components are numbers near 1. Newton's step is the least change
// of these that would do if the equations were linear, and to it a
// hundredth of either is as much: so it brings a part to a mate mostly by
// turning it, by the more the further off the mate is, where the turn is
// far from linear, and does not converge. One distance of 7 mm to a
// corner of a part 50 mm off is not found, nor a point put on a point a
// metre away. And no step at all turns a part to what it stands square to
// when the two are to be parallel, nor away from what it lies along when
// they are to be square: to first order nothing does.
//
// So a part whose solve fails is solved for once more, with its turns
// weighed against its moves so that it turns only where it must, and
// from where the directions it is held by are at the angles asked for. A
// solve that finds its solution is left as it was.

// turnScale is what a turn counts as in that solve: a change of 1 in a
// quaternion's component as a move of 1/turnScale mm, a metre.
const turnScale = 1e-3

// solveLinksAgain solves the block of groups hgs for params once more by
// solve, after a solve that failed, when parts are placed in it, and leaves
// it as that solve did where this one fails too. A drag's solve is not
// repeated: the next is at the next move of the mouse.
func (sk *Sketch) solveLinksAgain(hgs []core.HGroup, params []core.HParam, solve func() core.SolveResult) {
	if sk.pulling || len(sk.hooks().DraggedParams()) > 0 {
		return
	}
	if !slices.ContainsFunc(hgs, func(hg core.HGroup) bool { return sk.Group(hg).Type == GroupLinked }) {
		return
	}
	found := sk.paramValues(params)
	sk.turnToAngles(hgs)
	sk.stiffTurns = true
	how := solve()
	sk.stiffTurns = false
	if !solvedOkay(how) {
		sk.setParamValues(params, found)
		solve()
	}
}

// turnScales are the scales of the turns of the parts among hgs, for
// solver.System.Scale.
func (sk *Sketch) turnScales(hgs []core.HGroup) map[core.HParam]float64 {
	scales := make(map[core.HParam]float64)
	for _, hg := range hgs {
		if sk.Group(hg).Type != GroupLinked {
			continue
		}
		for i := 3; i < 7; i++ {
			scales[hg.Param(i)] = turnScale
		}
	}
	return scales
}

// turnToAngles turns each part of hgs of which a parallel, perpendicular
// or angle constraint holds a direction, about that direction's own
// middle, the least that puts it at the angle asked for; a parallel
// either way round. For a constraint in a workplane that is a turn about
// the plane's normal, by the angle the plane sees. A part whose point is
// to be on a line, and which is pinned to that line by another, is turned
// onto it (turnOntoLine).
func (sk *Sketch) turnToAngles(hgs []core.HGroup) {
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		if c.Reference || !sk.solvedIn(hgs, c) || c.Limit != core.LimitNone && !sk.isCrossed(c) {
			continue
		}
		switch c.Type {
		case core.ConstraintParallel, core.ConstraintPerpendicular, core.ConstraintAngle:
			_ = catchPanic(func() { sk.turnToAngle(c, hgs) })
		case core.ConstraintPtOnLine:
			_ = catchPanic(func() { sk.turnOntoLine(c, hgs) })
		}
	}
}

// turnToAngle is turnToAngles for constraint c.
func (sk *Sketch) turnToAngle(c *core.Constraint, hgs []core.HGroup) {
	a, b := sk.MustEntity(c.EntityA), sk.MustEntity(c.EntityB)
	if a.Group == b.Group {
		return
	}
	placed := func(e *core.Entity) bool { return sk.isPlacedIn(hgs, e) }
	part, other := a, b
	if !placed(a) {
		part, other = b, a
	}
	if !placed(part) {
		return
	}
	u, v := part.VectorGetNum(sk), other.VectorGetNum(sk)
	free := core.IsFreeIn3D(c.Workplane)
	if !free {
		u, v = core.ProjectVectorInto(sk, u, c.Workplane), core.ProjectVectorInto(sk, v, c.Workplane)
	}
	across := u.Cross(v)
	at := math.Atan2(across.Magnitude(), u.Dot(v))
	want := math.Pi / 2
	switch c.Type {
	case core.ConstraintParallel:
		want = 0
		if at > math.Pi/2 {
			want = math.Pi
		}
	case core.ConstraintAngle:
		want = c.ValA * math.Pi / 180
		if c.Other {
			want = math.Pi - want
		}
	}
	if math.Abs(at-want) > core.LengthEps {
		if across.Magnitude() <= core.LengthEps*u.Magnitude()*v.Magnitude() {
			// Along one line, they open about any axis across it.
			if across = u.NormalDir(0); !free {
				across = sk.MustEntity(c.Workplane).NormalEntity(sk).NormalN(sk)
			}
		}
		r := geom.QuaternionFromAxisAngle(across.WithMagnitude(1), at-want)
		sk.turnPart(linkParams(part.Group), part.VectorGetRefPoint(sk), r)
	}
	if c.Type == core.ConstraintParallel && free {
		sk.seedParallel(c)
	}
}

// seedParallel gives the param of parallel c in 3d its value where the two
// directions are: how many times the second the first is
// (core.VectorsParallel3d).
func (sk *Sketch) seedParallel(c *core.Constraint) {
	a, b := sk.MustEntity(c.EntityA).VectorGetNum(sk), sk.MustEntity(c.EntityB).VectorGetNum(sk)
	sk.MustParam(c.ValP).Val = a.Dot(b) / b.Dot(b)
}

// isPlacedIn reports whether e is of a part that the block of groups hgs
// places.
func (sk *Sketch) isPlacedIn(hgs []core.HGroup, e *core.Entity) bool {
	return slices.Contains(hgs, e.Group) && sk.Group(e.Group).Type == GroupLinked
}

// turnOntoLine turns the part of hgs that constraint c, a point on a line
// in 3d, places, about a point of it that a coincidence pins to that line,
// so that the point is on the line too, as a hinge's second end is. Pinned
// so, the part can't be moved to the line, and with the point square to it
// no turn brings it nearer to first order. It goes to the side it is
// nearer to, and from square to the line's own way.
func (sk *Sketch) turnOntoLine(c *core.Constraint, hgs []core.HGroup) {
	if !core.IsFreeIn3D(c.Workplane) {
		return
	}
	line, point := sk.MustEntity(c.EntityA), sk.MustEntity(c.PtA)
	placed := func(e *core.Entity) bool { return sk.isPlacedIn(hgs, e) }
	if line.Group == point.Group || !placed(line) && !placed(point) {
		return
	}
	start := sk.pointNum(line.Point[0])
	dir := sk.pointNum(line.Point[1]).Minus(start)
	for i := range sk.Constraints {
		p := &sk.Constraints[i]
		if p.Type != core.ConstraintPointsCoincident || !core.IsFreeIn3D(p.Workplane) || !sk.solvedIn(hgs, p) {
			continue
		}
		a, b := sk.MustEntity(p.PtA), sk.MustEntity(p.PtB)
		if a.Group != point.Group {
			a, b = b, a
		}
		if a.Group != point.Group || b.Group != line.Group {
			continue
		}
		pin := a.PointGetNum(sk)
		arm := point.PointGetNum(sk).Minus(pin)
		if !pin.Equals(b.PointGetNum(sk)) || pin.Minus(start).Cross(dir).Magnitude() > core.LengthEps*dir.Magnitude() ||
			arm.Magnitude() < core.LengthEps {
			continue
		}
		across := arm.Cross(dir)
		turn := math.Atan2(across.Magnitude(), arm.Dot(dir))
		if turn > math.Pi/2+core.LengthEps {
			turn -= math.Pi
		}
		if across.Magnitude() > core.LengthEps*arm.Magnitude()*dir.Magnitude() {
			part := point.Group
			if !placed(point) {
				part, turn = line.Group, -turn
			}
			sk.turnPart(linkParams(part), pin, geom.QuaternionFromAxisAngle(across.WithMagnitude(1), turn))
		}
		c.ModifyToSatisfy(sk)
		return
	}
}

// linkParams are the params that place the part of link group hg: its
// move and its turn.
func linkParams(hg core.HGroup) []core.HParam {
	ps := make([]core.HParam, 7)
	for i := range ps {
		ps[i] = hg.Param(i)
	}
	return ps
}

// turnPart turns the part placed by params, a move and a turn, by r about
// the point at.
func (sk *Sketch) turnPart(params []core.HParam, at geom.Vector, r geom.Quaternion) {
	var t geom.Vector
	var q geom.Quaternion
	vals := []*float64{&t.X, &t.Y, &t.Z, &q.W, &q.X, &q.Y, &q.Z}
	for k, v := range vals {
		*v = sk.MustParam(params[k]).Val
	}
	t = at.Plus(r.Rotate(t.Minus(at)))
	q = r.Times(q)
	for k, v := range vals {
		sk.MustParam(params[k]).Val = *v
	}
}
