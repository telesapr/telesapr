package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// A horizontal says that the two ends of a line are at one height, and a
// line of no length has them so too. The least change that puts them there
// moves each straight up or down, so of a line drawn upright nothing is
// left: solved, and a point. So a line on the wrong axis, or near it, is
// turned to the right one first, as lines at an angle are
// (turn_lines.go), the way it leans. The lines of one solve are turned
// together, and an outline that a line closes is turned whole where it is
// free to: with one side turned alone it is pulled out of shape. Two points that no line joins are
// left to the solve: to line them up is to move each straight to the
// other's height, and nothing is lost where they meet.

const (
	// wrongAxisSine is the sine of the angle from the wrong axis within
	// which a line is turned, 15°: the solve would leave no more than
	// that share of its length. Further off it is solved as ever.
	wrongAxisSine = 0.25881904510252074

	// noLean is the lean, as a share of the length, below which a line is
	// taken to be drawn right on the wrong axis: what rounding leaves.
	noLean = 1e-12
)

// aim is the angle from the u axis of workplane, in radians, at which line
// is held while it is turned.
type aim struct {
	line, workplane core.HEntity
	angle           float64
}

// equation holds the line of a at its angle: it has no part square to it.
// Unlike the angle's own equation it is as steep wherever the line stands.
func (a *aim) equation(sk *Sketch, h core.HEquation) core.Equation {
	e := sk.MustEntity(a.line)
	au, av := sk.MustEntity(e.Point[0]).PointGetExprsInWorkplaneUV(sk, a.workplane)
	bu, bv := sk.MustEntity(e.Point[1]).PointGetExprsInWorkplaneUV(sk, a.workplane)
	sin, cos := math.Sincos(a.angle)
	return core.Equation{
		H: h,
		Expr: bv.Minus(av).Times(core.NewConstant(cos)).
			Minus(bu.Minus(au).Times(core.NewConstant(sin))),
	}
}

// aimEquation is the handle of the equations of aims, counted up from it,
// clear of those of heldLengths.
const aimEquation = lengthEquation + 0x10000

// inPlane are the parts of v along the axes of workplane.
func (sk *Sketch) inPlane(v geom.Vector, workplane core.HEntity) (along, up float64) {
	n := sk.MustEntity(workplane).NormalEntity(sk)
	return v.Dot(n.NormalU(sk)), v.Dot(n.NormalV(sk))
}

// lineNow is the way line runs from its first end to its second, along the
// axes of workplane.
func (sk *Sketch) lineNow(line, workplane core.HEntity) (along, up float64) {
	e := sk.MustEntity(line)
	return sk.inPlane(sk.pointNum(e.Point[1]).Minus(sk.pointNum(e.Point[0])), workplane)
}

// turningToAxis is turningOf for a horizontal or vertical c: ok only for a
// line near the wrong axis. It turns to the end of the right one that it
// leans to. One that leans to neither turns counter-clockwise, whichever
// end is its first, so that all sides of a figure go one way round.
func (sk *Sketch) turningToAxis(c *core.Constraint) (t turning, ok bool) {
	err := catchPanic(func() {
		if t.line = c.EntityA; t.line == core.NoEntity {
			if t.line, ok = sk.lineBetween(c.PtA, c.PtB); !ok {
				return
			}
		}
		along, up := sk.lineNow(t.line, c.Workplane)
		lean, off, axis := along, up, 0.0
		if c.Type == core.ConstraintVertical {
			lean, off, axis = up, along, math.Pi/2
		}
		l := math.Hypot(lean, off)
		if ok = l > core.LengthEps && math.Abs(lean) < wrongAxisSine*l; !ok {
			return
		}
		t.at, t.past = math.Atan2(up, along), math.Inf(1)
		if math.Abs(lean) <= noLean*l {
			t.to = t.at + math.Pi/2
			return
		}
		if lean < 0 {
			axis += math.Pi
		}
		t.to = t.at + math.Remainder(axis-t.at, 2*math.Pi)
	})
	return t, ok && err == nil
}

// lineBetween is a line that runs between points pa and pb.
func (sk *Sketch) lineBetween(pa, pb core.HEntity) (core.HEntity, bool) {
	a, b := sk.pointNum(pa), sk.pointNum(pb)
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Type != core.EntityLineSegment || e.Group != sk.MustEntity(pa).Group {
			continue
		}
		p, q := sk.pointNum(e.Point[0]), sk.pointNum(e.Point[1])
		if p.Equals(a) && q.Equals(b) || p.Equals(b) && q.Equals(a) {
			return e.H, true
		}
	}
	return core.NoEntity, false
}

// turnToAxes turns those lines of the horizontals and verticals cs of the
// block of groups hgs, solved for params, that are near the wrong axis, and
// returns the constraints whose line was turned. All cs are left out
// meanwhile, and after.
func (sk *Sketch) turnToAxes(cs []*core.Constraint, hgs []core.HGroup, params []core.HParam) (turned []*core.Constraint) {
	var alone []*core.Constraint
	for _, c := range cs {
		switch t, ok := sk.axisTurn(c); {
		case !ok:
		case sk.turnOutline(c, t, hgs, params):
			turned = append(turned, c)
		default:
			alone = append(alone, c)
		}
	}
	if len(alone) == 0 {
		return turned
	}
	if sk.turnInPlane(alone, hgs, params) {
		return append(turned, alone...)
	}
	if len(alone) > 1 {
		for i := range alone {
			if sk.turnInPlane(alone[i:i+1], hgs, params) {
				turned = append(turned, alone[i])
			}
		}
	}
	return turned
}

// axisTurn is turningToAxis for a constraint that is left out, and for no
// other type of it.
func (sk *Sketch) axisTurn(c *core.Constraint) (turning, bool) {
	if c.Type != core.ConstraintHorizontal && c.Type != core.ConstraintVertical {
		return turning{}, false
	}
	return sk.turningToAxis(c)
}

// turnOutline turns the figure the line of t is part of as t, about its
// middle, where the line closes an outline and the figure is free. It
// reports whether every constraint holds with it there, that of the turn
// with them; where one doesn't, the sketch is left as it was.
func (sk *Sketch) turnOutline(c *core.Constraint, t turning, hgs []core.HGroup, params []core.HParam) bool {
	line := sk.MustEntity(t.line)
	if !sk.closesOutline(line) {
		return false
	}
	unknown := make(map[core.HParam]bool, len(params))
	for _, h := range params {
		unknown[h] = true
	}
	points, free := sk.figureOf(line.Point[0], c.H, unknown)
	if !free {
		return false
	}
	start := slices.Clone(sk.Params)
	var middle geom.Vector
	for _, h := range points {
		middle = middle.Plus(sk.pointNum(h).ScaledBy(1 / float64(len(points))))
	}
	normal := sk.MustEntity(c.Workplane).NormalEntity(sk).NormalN(sk)
	places := make([]geom.Vector, len(points))
	for i, h := range points {
		places[i] = sk.pointNum(h).RotatedAbout(middle, normal, t.to-t.at)
		sk.MustEntity(h).PointForceTo(sk, places[i])
	}
	c.Reference = false
	holds := solvedOkay(sk.solveStep(hgs, params, false))
	c.Reference = true
	for i, h := range points {
		holds = holds && sk.pointNum(h).Equals(places[i])
	}
	if !holds {
		copy(sk.Params, start)
	}
	return holds
}

// closesOutline reports whether the two ends of line are joined by other
// curves too, end to end.
func (sk *Sketch) closesOutline(line *core.Entity) bool {
	if !line.H.IsFromRequest() {
		return false
	}
	seen := map[core.HEntity]bool{line.Point[0]: true}
	queue := []core.HEntity{line.Point[0]}
	for len(queue) > 0 {
		h := queue[0]
		queue = queue[1:]
		var next []core.HEntity
		if h.IsFromRequest() && h.Request() != line.H.Request() {
			next = sk.MovablePoints(h.Request().Entity(0))
		}
		for i := range sk.Constraints {
			if c := &sk.Constraints[i]; c.Type == core.ConstraintPointsCoincident && !c.Reference {
				switch h {
				case c.PtA:
					next = append(next, c.PtB)
				case c.PtB:
					next = append(next, c.PtA)
				}
			}
		}
		for _, n := range next {
			if n == line.Point[1] {
				return true
			}
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return false
}

// turnInPlane turns the lines of the constraints cs together, a step at a
// time, and reports whether they came to their axes. They keep their
// lengths if they can, and the sketch is left as it was where they don't
// come there.
func (sk *Sketch) turnInPlane(cs []*core.Constraint, hgs []core.HGroup, params []core.HParam) bool {
	var turns []turning
	var lines []core.HEntity
	most := 0.0
	for _, c := range cs {
		t, ok := sk.axisTurn(c)
		if !ok || slices.Contains(lines, t.line) {
			continue
		}
		turns, lines = append(turns, t), append(lines, t.line)
		sk.aims = append(sk.aims, aim{line: t.line, workplane: c.Workplane})
		most = max(most, math.Abs(t.to-t.at))
	}
	start := slices.Clone(sk.Params)
	sk.lockedAt = sk.lockPlaces(hgs)
	sk.heldLengths = sk.lengthsOf(lines, hgs, params)
	defer func() { sk.lockedAt, sk.heldLengths, sk.aims = nil, nil, nil }()
	n := math.Ceil(most / turnStep)
	turn := func() bool {
		for step := 1.0; step <= n; step++ {
			for i, t := range turns {
				sk.aims[i].angle = t.at + (t.to-t.at)*step/n
			}
			if !solvedOkay(sk.solveStep(hgs, params, false)) || slices.ContainsFunc(sk.aims, sk.missed) {
				return false
			}
		}
		return true
	}
	if turn() {
		return true
	}
	copy(sk.Params, start)
	if len(sk.heldLengths) > 0 {
		sk.heldLengths = nil
		if turn() {
			return true
		}
		copy(sk.Params, start)
	}
	return false
}

// missed reports whether the line of a points away from its angle, or is
// left without a length, which is at every angle.
func (sk *Sketch) missed(a aim) bool {
	along, up := sk.lineNow(a.line, a.workplane)
	sin, cos := math.Sincos(a.angle)
	return along*cos+up*sin <= core.LengthEps
}
