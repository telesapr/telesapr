package core

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A point on a cubic is on it at the constraint's own param t (ValP):
// the whole part of t is the segment of the spline, counted from 0, and
// the rest the place along that. The control points of a segment are
// linear in the curve's points, so its equations are the segment's
// polynomial in t. A solve writes those of the segment t is on as it
// starts; where it ends on another, SettleCubicParam says so, and the
// solve is run again on that one. An open curve ends at its ends: a point
// that would pass one is held there, as one on a segment is.

// onCubicTol is how near a curve a point counts as on it: more than the
// solver leaves in an equation.
const onCubicTol = 10 * atBound

// cubicCurve is a cubic as a point on it sees it: in the constraint's
// workplane, or in space.
type cubicCurve struct {
	periodic bool
	points   []ExprVector
	beziers  [][4]geom.Vector
}

func vectorNum(sk EntitySketch, v ExprVector) geom.Vector {
	return geom.Vector{X: EvalExpr(sk, v.X), Y: EvalExpr(sk, v.Y), Z: EvalExpr(sk, v.Z)}
}

// cubicCurve is the cubic the constraint's point is on; ok is false for
// one with too many points to have a curve.
func (c *Constraint) cubicCurve(sk EntitySketch) (cc cubicCurve, ok bool) {
	e := mustEntity(sk, c.EntityA)
	cc.periodic = e.Type == EntityCubicPeriodic
	n := 4 + e.ExtraPoints
	if cc.periodic {
		n = 3 + e.ExtraPoints
	}
	nums := make([]geom.Vector, n)
	for i := range n {
		x := mustEntity(sk, e.Point[i]).PointGetExprsInWorkplane(sk, c.Workplane)
		cc.points = append(cc.points, x)
		nums[i] = vectorNum(sk, x)
	}
	cc.beziers = SplineBeziers(nums, cc.periodic)
	return cc, len(cc.beziers) > 0
}

// segment is the segment of the curve t is on, and the t it starts at.
func (cc *cubicCurve) segment(t float64) (k int, t0 float64) {
	n := len(cc.beziers)
	t0 = math.Floor(t)
	if !cc.periodic {
		t0 = min(max(t0, 0), float64(n-1))
		return int(t0), t0
	}
	k = int(math.Mod(t0, float64(n)))
	if k < 0 {
		k += n
	}
	return k, t0
}

// at is the curve's point and derivatives at t.
func (cc *cubicCurve) at(t float64) (p, d, dd geom.Vector) {
	k, t0 := cc.segment(t)
	u, b := t-t0, cc.beziers[k]
	v := 1 - u
	p = b[0].ScaledBy(v * v * v).Plus(b[1].ScaledBy(3 * v * v * u)).Plus(b[2].ScaledBy(3 * v * u * u)).Plus(b[3].ScaledBy(u * u * u))
	d0, d1, d2 := b[1].Minus(b[0]), b[2].Minus(b[1]), b[3].Minus(b[2])
	d = d0.ScaledBy(3 * v * v).Plus(d1.ScaledBy(6 * v * u)).Plus(d2.ScaledBy(3 * u * u))
	dd = d1.Minus(d0).ScaledBy(6 * v).Plus(d2.Minus(d1).ScaledBy(6 * u))
	return p, d, dd
}

// nearest is the t of the curve's point nearest p.
func (cc *cubicCurve) nearest(p geom.Vector) float64 {
	const steps = 32
	n := float64(len(cc.beziers))
	dist := func(t float64) float64 {
		q, _, _ := cc.at(t)
		return q.Minus(p).Magnitude()
	}
	best, bestD := 0.0, math.Inf(1)
	for i := range steps*len(cc.beziers) + 1 {
		if t := float64(i) / steps; dist(t) < bestD {
			best, bestD = t, dist(t)
		}
	}
	// Newton's steps on the square of the distance, each taken only if
	// it comes nearer.
	for range 20 {
		q, d, dd := cc.at(best)
		r := q.Minus(p)
		slope, bend := r.Dot(d), d.Dot(d)+r.Dot(dd)
		if bend <= 0 {
			bend = d.Dot(d)
		}
		if bend == 0 {
			break
		}
		t := best - slope/bend
		if !cc.periodic {
			t = min(max(t, 0), n)
		}
		dt := dist(t)
		if t == best || dt >= bestD {
			break
		}
		best, bestD = t, dt
	}
	return best
}

// ptOnCubicEquations appends the equations of a ConstraintPtOnCubic
// constraint: the point on the curve at t, on the segment t is on now,
// and t at an end where the point is held there.
func (c *Constraint) ptOnCubicEquations(sk EntitySketch, l *[]Equation) {
	cc, ok := c.cubicCurve(sk)
	if !ok {
		return
	}
	k, t0 := cc.segment(paramVal(sk, c.ValP))

	// The segment in powers of u, each a sum of the curve's points: the
	// weight of each point is what the segment's control points come to
	// with that point at 1 and the others at 0, three points at a time.
	var power [4]ExprVector
	for m := range power {
		power[m] = NewExprVector(NewConstant(0), NewConstant(0), NewConstant(0))
	}
	for first := 0; first < len(cc.points); first += 3 {
		unit := make([]geom.Vector, len(cc.points))
		for i := first; i < min(first+3, len(unit)); i++ {
			unit[i] = [3]geom.Vector{{X: 1}, {Y: 1}, {Z: 1}}[i-first]
		}
		b := SplineBeziers(unit, cc.periodic)[k]
		w := [4]geom.Vector{
			b[0],
			b[1].Minus(b[0]).ScaledBy(3),
			b[0].Plus(b[2]).Minus(b[1].ScaledBy(2)).ScaledBy(3),
			b[3].Minus(b[0]).Plus(b[1].Minus(b[2]).ScaledBy(3)),
		}
		for i := first; i < min(first+3, len(unit)); i++ {
			for m := range power {
				if by := w[m].Element(i - first); by != 0 {
					power[m] = power[m].Plus(cc.points[i].ScaledBy(NewConstant(by)))
				}
			}
		}
	}
	u := NewParam(c.ValP).Minus(NewConstant(t0))
	on := power[3]
	for m := 2; m >= 0; m-- {
		on = on.ScaledBy(u).Plus(power[m])
	}
	c.addEqVector(l, on.Minus(mustEntity(sk, c.PtA).PointGetExprsInWorkplane(sk, c.Workplane)), 0)

	switch c.Bound {
	case BoundStart:
		c.addEq(l, NewParam(c.ValP), 3)
	case BoundEnd:
		c.addEq(l, NewParam(c.ValP).Minus(NewConstant(float64(len(cc.beziers)))), 3)
	}
}

// crossedCubicEnd is Crossed for a point on a cubic: how far past an
// end of an open one its t is. A closed one has no ends.
func (c *Constraint) crossedCubicEnd(sk EntitySketch) (by float64, bound int) {
	cc, ok := c.cubicCurve(sk)
	if !ok || cc.periodic || sk.Param(c.ValP) == nil {
		return math.Inf(-1), BoundFree
	}
	length := func(b [4]geom.Vector) (l float64) {
		for i := range 3 {
			l += b[i+1].Minus(b[i]).Magnitude()
		}
		return l
	}
	t, n := paramVal(sk, c.ValP), len(cc.beziers)
	if t < float64(n)/2 {
		return -t * length(cc.beziers[0]), BoundStart
	}
	return (t - float64(n)) * length(cc.beziers[n-1]), BoundEnd
}

// SettleCubicParam gives a point on a cubic its place on the curve: the
// one its param holds where the curve is at the point there, and else
// that of the curve's point nearest it. It reports whether the param
// changed, after a solve that is to say that it left the segment its
// equations were of. It does nothing for other constraints, or before the
// param is made.
func (c *Constraint) SettleCubicParam(sk EntitySketch) bool {
	if c.Type != ConstraintPtOnCubic || sk.Param(c.ValP) == nil {
		return false
	}
	cc, ok := c.cubicCurve(sk)
	if !ok {
		return false
	}
	p := vectorNum(sk, mustEntity(sk, c.PtA).PointGetExprsInWorkplane(sk, c.Workplane))
	was := paramVal(sk, c.ValP)
	if q, _, _ := cc.at(was); q.Minus(p).Magnitude() <= onCubicTol {
		return false
	}
	t := cc.nearest(p)
	setParamVal(sk, c.ValP, t)
	return t != was
}
