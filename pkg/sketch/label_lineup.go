package sketch

import (
	"errors"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// LineUpDimensions puts distance dimensions hcs at the distance the first
// stands at: one that measures the same way as the first goes onto the
// first's line, as those of a chain of holes do, and one that measures
// another way stands as far off what it measures, on the side it is on.
// Each stays where it is along its line. What the sketch holds is not
// changed; the caller remembers the state for undo.
func (sk *Sketch) LineUpDimensions(hcs []core.HConstraint) error {
	if len(hcs) < 2 {
		return errors.New("lining up takes two dimensions or more")
	}
	type label struct {
		c *core.Constraint
		// at is where the label is, and off how far it is, square to the
		// direction dir it measures in, from what it measures.
		at, dir, off geom.Vector
	}
	labels := make([]label, len(hcs))
	for i, hc := range hcs {
		c := sk.Constraint(hc)
		if c == nil {
			return fmt.Errorf("constraint %08x: %w", hc.V, ErrNoConstraint)
		}
		at, dir, ok := sk.distanceLine(c)
		if !ok {
			return fmt.Errorf("%s is not a distance that is drawn along a line", c.DescriptionString())
		}
		labels[i] = label{c, at, dir, c.Disp.Offset.Minus(dir.ScaledBy(c.Disp.Offset.Dot(dir)))}
	}
	first := labels[0]
	for _, l := range labels[1:] {
		if l.dir.Cross(first.dir).Magnitude() < 1e-6 {
			to := first.at.Minus(l.at)
			l.c.Disp.Offset = l.c.Disp.Offset.Plus(to).Minus(l.dir.ScaledBy(to.Dot(l.dir)))
			continue
		}
		side := l.off
		if side.Magnitude() < geom.LengthEps {
			// On what it measures: to the left of it, in the plane of the two.
			side = l.dir.Cross(first.dir).Cross(l.dir)
		}
		l.c.Disp.Offset = l.c.Disp.Offset.Plus(side.WithMagnitude(first.off.Magnitude())).Minus(l.off)
	}
	return nil
}

// distanceLine is where a distance's label is, and the way the distance is
// measured; ok is false for any other constraint, and for a distance of
// nothing, which has no direction.
func (sk *Sketch) distanceLine(c *core.Constraint) (at, dir geom.Vector, ok bool) {
	switch c.Type {
	case core.ConstraintPtPtDistance, core.ConstraintProjPtDistance, core.ConstraintPtLineDistance,
		core.ConstraintPtPlaneDistance, core.ConstraintPtFaceDistance:
	default:
		return at, dir, false
	}
	a, b, ok := sk.labelEnds(c)
	if !ok {
		return at, dir, false
	}
	dir = b.Minus(a)
	if c.Type == core.ConstraintProjPtDistance {
		e := sk.Entity(c.EntityA)
		if e == nil {
			return at, dir, false
		}
		dir = e.VectorGetNum(sk)
	}
	if dir.Magnitude() < geom.LengthEps {
		return at, dir, false
	}
	return a.Plus(b).ScaledBy(0.5).Plus(c.Disp.Offset), dir.WithMagnitude(1), true
}
