package api

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Gear ties the turn of b's part to the turn of a's: b's part makes
// teethA/teethB turns for one of a's, the other way, as two gears that
// mesh from outside do. Each of a and b is a circle or an arc on the
// axis its part turns about; its size doesn't matter. teethA and teethB
// are the numbers of teeth, or any two numbers in the ratio, as two
// pulleys' diameters; Constraint.SetExpr changes the ratio later, with
// parameters too. For a gear inside a ring gear, or two pulleys on one
// belt, which turn the same way, call SetOther(true) on the mate made.
//
// The mate counts whole turns: with a's part on a driven hinge run from
// 0 to 1080 degrees, at 1 to 3 b's makes one whole turn, whether the
// drive goes there in steps or in one. The turns are counted from where
// the parts are when the mate is made, and from the line between the two
// centres, so that a planet gear turns as it should on an arm that
// carries it round.
//
// It is one constraint, and holds the turns only: where the axes are is
// for a hinge each, or another mate. It doesn't check that the teeth
// mesh, nor that the centres are the right distance apart. It is made in
// 3d, of parts that move in one mechanism (LinkGroup.SetMoves); one of
// the two may be the ground, as a ring gear held still.
func (m AssemblyMenu) Gear(a, b Entity, teethA, teethB float64) Constraint {
	return m.d.mesh(a, b, func(sk *sketch.Sketch) (core.HConstraint, error) {
		return sk.AddGearMate(sketch.GearMate{A: a.H, B: b.H, TeethA: teethA, TeethB: teethB})
	})
}

// Rack ties the travel of a rack to the turn of its pinion: travel mm
// for a turn, the length round the pinion's pitch circle, math.Pi times
// its diameter; 0 takes the length round the circle given. One of a and
// b is a circle or an arc on the pinion's axis, the other a line segment
// of the rack along the way it travels; either may come first. The two
// go as a pinion rolls along the side of the line it is on;
// SetOther(true) on the mate made has them go the other way.
//
// Like Gear it counts whole turns from where the parts are when it is
// made, holds nothing else, checks no teeth, and is made in 3d of parts
// that move in one mechanism. Either may be the ground: on a rack held
// still the pinion rolls along.
func (m AssemblyMenu) Rack(a, b Entity, travel float64) Constraint {
	return m.d.mesh(a, b, func(sk *sketch.Sketch) (core.HConstraint, error) {
		pinion, rack := a, b
		if a.get(sk).Type == core.EntityLineSegment {
			pinion, rack = b, a
		}
		return sk.AddRackMate(sketch.RackMate{Pinion: pinion.H, Rack: rack.H, Travel: travel})
	})
}

// mesh adds the gear or rack mate of a and b that add makes, as one
// step of undo, the parts where the mates so far have them.
func (d *Doc) mesh(a, b Entity, add func(sk *sketch.Sketch) (core.HConstraint, error)) (out Constraint) {
	d.change(func(sk *sketch.Sketch) {
		sk = d.settled(sk)
		sk.Active = sk.ActiveGroup()
		a.get(sk)
		b.get(sk)
		h, err := add(sk)
		if err != nil {
			fail("%w", err)
		}
		out = Constraint{d, h}
	})
	return out
}
