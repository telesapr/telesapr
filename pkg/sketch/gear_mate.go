package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/telesapr/telesapr/pkg/core"
)

// ErrCannotMesh is the error AddGearMate, AddRackMate and
// SetMeshReversed wrap: parts, or what is picked of them, that no gear
// or rack mate can be made of.
var ErrCannotMesh = errors.New("can't be meshed")

// GearMate is what a gear mate is made of: a circle or an arc of each
// part, on the axis it turns about, and how many turns B makes for one
// of A, TeethA/TeethB. Two gears that mesh from outside turn opposite
// ways; SameWay is for a gear inside a ring, or two pulleys on a belt.
type GearMate struct {
	A, B           core.HEntity
	TeethA, TeethB float64
	SameWay        bool
}

// RackMate is what a rack mate is made of: a circle or an arc of the
// pinion, a line of the rack along the way it travels, and Travel, how
// far it goes in one turn of the pinion, in mm; 0 is the circle's own
// length round, as of a pinion's pitch circle. The two go as a pinion
// rolls on the side of the line it is on, or the other way with
// Reversed.
type RackMate struct {
	Pinion, Rack core.HEntity
	Travel       float64
	Reversed     bool
}

// AddGearMate ties the turns of two parts by a ratio, in the active
// group (core.ConstraintGear), counted from where the parts are now. The
// ratio is kept as it is given, "20/60". Both parts must turn in one
// mechanism, or one of them in it and the other be the ground, as a ring
// gear held still: the whole turns are counted by the mechanism's solve
// (mechanism_mesh.go). It fails, and changes nothing, where they don't,
// where the two are on one shaft, and where both parts' turns are held
// already. The caller remembers the undo state.
func (sk *Sketch) AddGearMate(m GearMate) (core.HConstraint, error) {
	for _, n := range [...]float64{m.TeethA, m.TeethB} {
		if !(n > 0) || math.IsInf(n, 0) {
			return core.HConstraint{}, fmt.Errorf("a gear's teeth are a number more than 0, not %g", n)
		}
	}
	for _, h := range []core.HEntity{m.A, m.B} {
		if e := sk.Entity(h); e == nil || !e.IsCircle() {
			return core.HConstraint{}, fmt.Errorf("%w: a gear mate is of two circles or arcs", ErrCannotMesh)
		}
	}
	c := core.Constraint{Type: core.ConstraintGear, EntityA: m.A, EntityB: m.B, Other: m.SameWay}
	c.ValA = m.TeethA / m.TeethB
	if m.TeethB != 1 {
		num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
		c.Expr = num(m.TeethA) + "/" + num(m.TeethB)
	}
	return sk.addMesh(c)
}

// AddRackMate ties the turn of a pinion to the travel of a rack, in the
// active group (core.ConstraintRack), as AddGearMate does two turns.
// Either may be the ground: a pinion rolls along a rack held still.
func (sk *Sketch) AddRackMate(m RackMate) (core.HConstraint, error) {
	if !(m.Travel >= 0) || math.IsInf(m.Travel, 0) {
		return core.HConstraint{}, fmt.Errorf("a rack's travel in a turn is a length more than 0, not %g", m.Travel)
	}
	p, r := sk.Entity(m.Pinion), sk.Entity(m.Rack)
	if p == nil || r == nil || !p.IsCircle() || r.Type != core.EntityLineSegment {
		return core.HConstraint{}, fmt.Errorf("%w: a rack mate is of a circle or an arc and a line segment", ErrCannotMesh)
	}
	if !(r.VectorGetNum(sk).Magnitude() > core.LengthEps) {
		return core.HConstraint{}, fmt.Errorf("%w: the rack's line has no length to travel along", ErrCannotMesh)
	}
	c := core.Constraint{Type: core.ConstraintRack, EntityA: m.Pinion, EntityB: m.Rack, Other: m.Reversed, ValA: m.Travel}
	if m.Travel == 0 {
		// By the diameter, in the document's unit: the number a pinion is
		// known by, to be typed over.
		d := math.Round(2*p.CircleGetRadiusNum(sk)/sk.Units.MmPer()*1e6) / 1e6
		if d <= 0 {
			return core.HConstraint{}, fmt.Errorf("%w: the pinion's circle has no size", ErrCannotMesh)
		}
		c.Expr = "pi*" + strconv.FormatFloat(d, 'f', -1, 64)
		c.ValA = math.Pi * d * sk.Units.MmPer()
	}
	return sk.addMesh(c)
}

// addMesh adds the gear or rack mate c in the active group, its parts
// meshed where they are.
func (sk *Sketch) addMesh(c core.Constraint) (none core.HConstraint, err error) {
	c.Group, c.Workplane = sk.ActiveGroup(), core.FreeIn3D
	if !core.IsFreeIn3D(sk.ActiveWorkplane()) {
		return none, fmt.Errorf("%w in a workplane: the mate is made in 3d", ErrCannotMesh)
	}
	ga, gb := sk.entityGroup(c.EntityA), sk.entityGroup(c.EntityB)
	if ga == gb {
		return none, fmt.Errorf("%w: both are of %s, which is one part", ErrCannotMesh, sk.GroupName(ga))
	}
	for _, he := range []core.HEntity{c.EntityA, c.EntityB} {
		if on, later := sk.EntityAfter(he, c.Group); later {
			return none, fmt.Errorf("%w: %s comes after the active group %s in the history", ErrCannotMesh,
				sk.GroupName(on), sk.GroupName(c.Group))
		}
	}
	// Whole turns are counted by a mechanism's solve, which sees every
	// step of its drives: a part solved in a group of its own is only
	// ever seen where it ended.
	block := sk.mateBlock(c.Group, []core.Constraint{c})
	moving := 0
	for _, hg := range []core.HGroup{ga, gb} {
		switch {
		case !movesInMechanism(sk.Group(hg)):
		case !slices.Contains(block, hg):
			return none, fmt.Errorf("%w here: %s moves in a mechanism that %s is not of; make the mate with %s the active group",
				ErrCannotMesh, sk.GroupName(hg), sk.GroupName(c.Group), sk.GroupName(hg))
		default:
			moving++
		}
	}
	if moving == 0 {
		return none, fmt.Errorf("%w: neither %s nor %s moves in a mechanism; set the parts that turn to do so first",
			ErrCannotMesh, sk.GroupName(ga), sk.GroupName(gb))
	}
	if c.MeshRunsOut(sk) {
		return none, fmt.Errorf("%w: their centres are on one shaft, or the rack's line is along the pinion's axis, and a turn is counted from the line between them",
			ErrCannotMesh)
	}
	h := sk.AddConstraintRemember(&c, false)
	old, duplicate := sk.SettleConstraint(h)
	if duplicate {
		return old, nil
	}
	if sk.Constraint(h).Reference {
		sk.RemoveConstraint(h)
		return none, fmt.Errorf("%w: the other mates hold both parts already, and leave neither free to follow the other", ErrCannotMesh)
	}
	return h, nil
}

// SetMeshReversed turns about which way the second part of gear or rack
// mate hc goes: for a gear, reversed is the same way as the first, as
// inside a ring or on a belt. The parts stay where they are, and are
// counted on from there.
func (sk *Sketch) SetMeshReversed(hc core.HConstraint, reversed bool) error {
	c := sk.Constraint(hc)
	if c == nil {
		return fmt.Errorf("reversing constraint %08x: %w", hc.V, ErrNoConstraint)
	}
	if !c.IsMesh() {
		return fmt.Errorf("%s is no gear or rack mate: %w", c.DescriptionString(), ErrCannotMesh)
	}
	if c.Other == reversed {
		return nil
	}
	c.Other = reversed
	c.Mesh(sk)
	sk.MarkGroupDirty(c.Group, false)
	return nil
}

// checkMeshValue says why gear or rack mate c can't take the value v:
// at none the second part would follow no turn of the first. Which way
// it goes is the mate's own (SetMeshReversed), not the value's sign.
// Another constraint's value is not looked at.
func checkMeshValue(c *core.Constraint, v float64) error {
	if !c.IsMesh() || v > core.LengthEps && !math.IsInf(v, 0) {
		return nil
	}
	what := "gear ratio"
	if c.Type == core.ConstraintRack {
		what = "rack's travel in a turn"
	}
	return fmt.Errorf("a %s is a number more than 0, not %g", what, v)
}
