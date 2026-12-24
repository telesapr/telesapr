package sketch

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// An arc is its centre and two ends, anticlockwise about its normal from
// the first to the second. Whoever draws one thinks of other things: the
// points it passes through, the line it goes on from, the way round it
// goes. This file turns those into the centre and the ends.

// ErrArcShape is wrapped by the errors for points no arc goes through.
var ErrArcShape = errors.New("no arc has that shape")

// maxArcFlatness is the least distance between an arc drawn on from a
// line and that line, as a share of the distance between the arc's ends:
// an arc nearer to straight than this is drawn at it, its radius being
// without bound. It is within suggestTolerance of tangent.
const maxArcFlatness = 0.005

// ArcThrough is the centre of the arc from a to b through via, in the
// plane of normal n that a is in, and whether it goes clockwise about n.
func ArcThrough(a, b, via, n geom.Vector) (center geom.Vector, clockwise bool, err error) {
	ab, av := b.Minus(a), via.Minus(a)
	turn := av.Cross(ab).Dot(n)
	l := max(ab.Magnitude(), av.Magnitude())
	if ab.Magnitude() < geom.LengthEps || av.Magnitude() < geom.LengthEps ||
		via.Minus(b).Magnitude() < geom.LengthEps || math.Abs(turn) < 1e-6*l*l {
		return center, false, fmtArcShape("the three points are in a line, or two are in one place")
	}
	// The centre is square to the middles of both chords.
	w := av.Cross(ab)
	off := ab.Cross(w).ScaledBy(av.Dot(av)).Minus(av.Cross(w).ScaledBy(ab.Dot(ab)))
	return a.Plus(off.ScaledBy(1 / (2 * w.Dot(w)))), turn < 0, nil
}

func fmtArcShape(why string) error { return fmt.Errorf("%w: %s", ErrArcShape, why) }

// ArcAlong is the centre of the arc from a to b that sets off in the
// direction dir, in the plane of normal n that a is in, and whether it
// goes clockwise about n.
func ArcAlong(a, dir, b, n geom.Vector) (center geom.Vector, clockwise bool, err error) {
	ab := b.Minus(a)
	left := n.Cross(dir)
	if ab.Magnitude() < geom.LengthEps || left.Magnitude() < geom.LengthEps {
		return center, false, fmtArcShape("its ends are in one place")
	}
	left = left.WithMagnitude(1)
	side := ab.Dot(left)
	if least := maxArcFlatness * ab.Magnitude(); math.Abs(side) < least {
		side = math.Copysign(least, side)
	}
	return a.Plus(left.ScaledBy(ab.Dot(ab) / (2 * side))), side < 0, nil
}

// arcNormalNum is the direction arc e goes anticlockwise about.
func (sk *Sketch) arcNormalNum(e *core.Entity) geom.Vector {
	return e.NormalEntity(sk).NormalN(sk)
}

// ShapeArc gives the arc of request hr, as it is drawn, its centre and
// the end that was drawn first, which is point first of it, and the other
// end, going from first clockwise or anticlockwise about the arc's
// normal. An arc is stored anticlockwise, so the two points change places
// where it now goes the other way, and the constraints on them too. It
// returns the points that are now the first and the last.
func (sk *Sketch) ShapeArc(hr core.HRequest, first core.HEntity, center, from, to geom.Vector, clockwise bool) (first2, last core.HEntity) {
	start, end := hr.Entity(2), hr.Entity(3)
	first2, last = start, end
	if clockwise {
		first2, last = end, start
	}
	if first2 != first {
		sk.swapArcEnds(hr.Entity(0), start, end)
	}
	for _, p := range []struct {
		h  core.HEntity
		at geom.Vector
	}{{hr.Entity(1), center}, {first2, from}, {last, to}} {
		sk.PlacePointTo(p.h, p.at)
	}
	return first2, last
}

// swapArcEnds makes the constraints on end a of arc be on end b, and
// those on b on a.
func (sk *Sketch) swapArcEnds(arc, a, b core.HEntity) {
	other := func(h core.HEntity) core.HEntity {
		switch h {
		case a:
			return b
		case b:
			return a
		}
		return h
	}
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		c.PtA, c.PtB = other(c.PtA), other(c.PtB)
		if (c.Type == core.ConstraintArcLineTangent || c.Type == core.ConstraintCurveCurveTangent) && !sk.TangentToCircle(c) {
			if c.EntityA == arc {
				c.Other = !c.Other
			}
			if c.EntityB == arc {
				c.Other2 = !c.Other2
			}
		}
	}
}

// LeavingAt is the direction in which the one line or arc of group that
// ends at p goes on from there, leaving out request but; false where none
// ends there, or more than one.
func (sk *Sketch) LeavingAt(p geom.Vector, group core.HGroup, but core.HRequest) (dir geom.Vector, ok bool) {
	n := 0
	sk.others(but, group, func(e *core.Entity) {
		if e.Type != core.EntityLineSegment && e.Type != core.EntityArcOfCircle {
			return
		}
		a, b := e.EndpointStart(sk), e.EndpointFinish(sk)
		atStart := a.Equals(p)
		if !atStart && !b.Equals(p) {
			return
		}
		n++
		if e.Type == core.EntityLineSegment {
			dir = b.Minus(a)
		} else {
			dir = sk.arcNormalNum(e).Cross(p.Minus(sk.pointNum(e.Point[0])))
		}
		if atStart {
			dir = dir.ScaledBy(-1)
		}
	})
	return dir, n == 1 && dir.Magnitude() > geom.LengthEps
}

// ArcFrom draws in the active workplane an arc that goes on from the line
// or arc that point end is an end of, tangent to it, as far as to; it is
// constrained to be joined and tangent to it.
func (sk *Sketch) ArcFrom(end core.HEntity, to geom.Vector) (core.HRequest, error) {
	if !sk.LockedInWorkplane() {
		return core.HRequest{}, errors.New("an arc is drawn in a workplane, and none is active")
	}
	e := sk.Entity(end)
	if e == nil || !e.IsPoint() {
		return core.HRequest{}, selectionError("an arc goes on from the end of a line segment or an arc")
	}
	from := e.PointGetNum(sk)
	dir, ok := sk.LeavingAt(from, sk.ActiveGroup(), core.HRequest{})
	if !ok {
		return core.HRequest{}, selectionError("an arc goes on from a point where one line segment or arc of the active group ends")
	}
	n := sk.MustEntity(sk.ActiveWorkplane()).NormalEntity(sk).NormalN(sk)
	to = to.Minus(n.ScaledBy(to.Minus(from).Dot(n)))
	center, clockwise, err := ArcAlong(from, dir, to, n)
	if err != nil {
		return core.HRequest{}, err
	}
	hr := sk.AddRequestOfType(RequestArcOfCircle, false)
	first, _ := sk.ShapeArc(hr, hr.Entity(2), center, from, to, clockwise)
	sk.ConstrainCoincident(end, first)
	if s, ok := sk.suggestArcTangent(hr, sk.ActiveGroup()); ok {
		sk.ApplySuggestion(s)
	}
	return hr, nil
}

// ArcRadiusHeld reports whether a dimension holds the radius of circle or
// arc he, its own or that of one made equal to it.
func (sk *Sketch) ArcRadiusHeld(he core.HEntity) bool {
	seen := map[core.HEntity]bool{he: true}
	for queue := []core.HEntity{he}; len(queue) > 0; queue = queue[1:] {
		for i := range sk.Constraints {
			c := &sk.Constraints[i]
			if c.Reference || c.EntityA != queue[0] && c.EntityB != queue[0] {
				continue
			}
			switch c.Type {
			case core.ConstraintDiameter:
				if c.Limit == core.LimitNone {
					return true
				}
			case core.ConstraintEqualRadius:
				for _, h := range []core.HEntity{c.EntityA, c.EntityB} {
					if !seen[h] {
						seen[h] = true
						queue = append(queue, h)
					}
				}
			}
		}
	}
	return false
}

// CarriedByCenter is the points that go with point he when it is dragged,
// beside itself: those of the arcs it is the centre of, or is joined to
// the centre of. An arc whose centre moves alone changes its shape.
func (sk *Sketch) CarriedByCenter(he core.HEntity) []core.HEntity {
	seen := map[core.HEntity]bool{he: true}
	queue := []core.HEntity{he}
	var carried []core.HEntity
	for ; len(queue) > 0; queue = queue[1:] {
		if h := queue[0]; sk.isArcCentre(h) {
			arc := sk.MustEntity(h.Request().Entity(0))
			for _, p := range arc.Point[:3] {
				if p != he {
					carried = append(carried, p)
				}
			}
		}
		for i := range sk.Constraints {
			c := &sk.Constraints[i]
			if c.Type != core.ConstraintPointsCoincident || c.PtA != queue[0] && c.PtB != queue[0] {
				continue
			}
			for _, h := range []core.HEntity{c.PtA, c.PtB} {
				if !seen[h] {
					seen[h] = true
					queue = append(queue, h)
				}
			}
		}
	}
	return carried
}

// BendArc makes circle or arc he pass through p, as dragging its curve
// there does. Its centre stays and the radius changes; but an arc with an
// end that the constraints hold keeps that end, growing from it, and one
// with both ends held keeps both and bends between them. The solve then
// moves it as its constraints require.
func (sk *Sketch) BendArc(he core.HEntity, p geom.Vector) error {
	e, err := sk.entityOf(he)
	if err != nil {
		return err
	}
	if !e.IsCircle() {
		return selectionError("only a circle or an arc is bent")
	}
	n := sk.arcNormalNum(e)
	hc := e.Point[0]
	c := sk.pointNum(hc)
	p = p.Minus(n.ScaledBy(p.Minus(c).Dot(n)))
	r := p.Minus(c).Magnitude()
	if e.Type == core.EntityCircle {
		if r < geom.LengthEps {
			return fmtArcShape("its radius would be zero")
		}
		sk.MustEntity(e.Distance).DistanceForceTo(sk, r)
		sk.MarkGroupDirtyByEntity(he)
		return nil
	}

	ha, hb := e.Point[1], e.Point[2]
	a, b := sk.pointNum(ha), sk.pointNum(hb)
	held := func(h core.HEntity) bool { return sk.EntityFreedom(h) == FreedomFixed }
	heldA, heldB := held(ha), held(hb)
	switch {
	case held(hc) || !heldA && !heldB:
		old := a.Minus(c).Magnitude()
		if r < geom.LengthEps || old < geom.LengthEps {
			return fmtArcShape("its radius would be zero")
		}
		a, b = c.Plus(a.Minus(c).ScaledBy(r/old)), c.Plus(b.Minus(c).ScaledBy(r/old))
	case heldA && heldB:
		center, clockwise, err := ArcThrough(a, b, p, n)
		if err != nil {
			return err
		}
		if clockwise {
			return fmtArcShape("it would turn over")
		}
		c = center
	default:
		// The arc grown from the end held, so that the curve comes to p.
		o := a
		if heldB {
			o = b
		}
		d := p.Minus(o)
		along := 2 * d.Dot(c.Minus(o))
		if d.Magnitude() < geom.LengthEps || along < 1e-6*d.Dot(d) {
			return fmtArcShape("it would turn over")
		}
		k := d.Dot(d) / along
		grow := func(q geom.Vector) geom.Vector { return o.Plus(q.Minus(o).ScaledBy(k)) }
		a, b, c = grow(a), grow(b), grow(c)
	}
	sk.MovePointTo(hc, c)
	sk.MovePointTo(ha, a)
	sk.MovePointTo(hb, b)
	return nil
}

// TangentToCircle reports whether the tangent constraint c is of a whole
// circle, which touches anywhere along it, and not at an arc's end.
func (sk *Sketch) TangentToCircle(c *core.Constraint) bool {
	for _, h := range []core.HEntity{c.EntityA, c.EntityB} {
		if e := sk.Entity(h); e != nil && e.Type == core.EntityCircle {
			return true
		}
	}
	return false
}
