package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// ErrMateHeld is the error CheckMate wraps: a mate that the group it is
// made in can't bring about.
var ErrMateHeld = errors.New("the active group moves neither part")

// mateTolerance is how far from what a mate asks parts held where they
// are may be for it to hold already, in mm, or as a sine for two
// directions: what the mates of the script interface compare by too.
const mateTolerance = 1e-6

// CheckMate reports whether the mate of the constraints cs, not yet
// added, can be made in the active group: an error wrapping ErrMateHeld
// where it asks something of parts the group's solve holds still, and
// they are not already where it asks them to be. A group's solve moves
// what the group itself places, its linked part, and the other parts of
// the mechanism it is one of, or that takes its mates
// (Sketch.Mechanism); every group before is the ground. Such a mate
// would leave the part where it stands and the group unsolved, with no
// word of it but there. The error names the group to make the mate in.
//
// A mate that holds where the parts are is made as ever, whatever can
// move: it says nothing false, and flagging a part to move later gives
// it its work. The constraints are those a mate is made of
// (mateMiss), their values set; their group is the active one. One that
// names something made after it is left to the adding of it to refuse.
func (sk *Sketch) CheckMate(cs []core.Constraint) error {
	active := sk.ActiveGroup()
	for i := range cs {
		for _, he := range mateEntities(&cs[i]) {
			if _, later := sk.EntityAfter(he, active); later {
				return nil
			}
		}
	}
	block := sk.mateBlock(active, cs)
	for i := range cs {
		c := &cs[i]
		if slices.ContainsFunc(mateEntities(c), func(he core.HEntity) bool {
			h := sk.entityGroup(he)
			return slices.Contains(block, h) && !sk.LinkFixed(h)
		}) {
			continue
		}
		if sk.mateMiss(c) <= mateTolerance {
			continue
		}
		return fmt.Errorf("%w (%s), and they aren't where the mate puts them; %s",
			ErrMateHeld, sk.GroupName(active), sk.mateAdvice(c, active))
	}
	return nil
}

// MateHolds reports whether the parts stand where constraint hc of a mate
// puts them, whether or not the group holds them there.
func (sk *Sketch) MateHolds(hc core.HConstraint) bool {
	c := sk.Constraint(hc)
	return c != nil && sk.mateMiss(c) <= mateTolerance
}

// mateBlock is the groups whose placement the solve of the mate cs,
// made in group active, may change: the mechanism active is a part of,
// or the one its mates are lent to (mechanismLayout), which is found
// with cs in place, or else active alone.
func (sk *Sketch) mateBlock(active core.HGroup, cs []core.Constraint) []core.HGroup {
	if movesInMechanism(sk.Group(active)) {
		return sk.Mechanism(active)
	}
	// With handles past those there are, taken off again below.
	next := uint32(1)
	for i := range sk.Constraints {
		next = max(next, sk.Constraints[i].H.V+1)
	}
	was := sk.Constraints
	tried := slices.Clone(was)
	for i, c := range cs {
		c.H, c.Group = core.HConstraint{V: next + uint32(i)}, active
		tried = append(tried, c)
	}
	sk.Constraints = tried
	lent := sk.mechanismLayout().lent
	sk.Constraints = was
	if h, ok := lent[core.HConstraint{V: next}]; ok {
		return sk.Mechanism(h)
	}
	return []core.HGroup{active}
}

// mateEntities are the entities constraint c names, but its workplane.
func mateEntities(c *core.Constraint) []core.HEntity {
	var hs []core.HEntity
	for _, he := range []core.HEntity{c.PtA, c.PtB, c.EntityA, c.EntityB} {
		if he.V != 0 {
			hs = append(hs, he)
		}
	}
	return hs
}

// mateAdvice is what to do about constraint c of a mate that can't be
// made in group active: which group to make it in, the one that places
// the later of its parts, whose solve has the other before it, or
// between links, what to set to move for one solve to place both.
func (sk *Sketch) mateAdvice(c *core.Constraint, active core.HGroup) string {
	var groups []core.HGroup
	for _, he := range mateEntities(c) {
		if h := sk.entityGroup(he); h.V != 0 && !slices.Contains(groups, h) {
			groups = append(groups, h)
		}
	}
	later := slices.MaxFunc(groups, func(a, b core.HGroup) int {
		return slices.Index(sk.GroupOrder, a) - slices.Index(sk.GroupOrder, b)
	})
	name := sk.GroupName(later)
	switch {
	case len(groups) == 1:
		return "both are of " + name + ", which is one part"
	case sk.LinkFixed(later):
		return name + " is fixed where it is: free it, and make it with that the active group"
	}
	advice := "make it with " + name + " the active group"
	if a := sk.Group(active); a.Type == GroupLinked && sk.Group(later).Type == GroupLinked {
		move := "that part"
		if !a.LinkMoves {
			move = "both groups' parts"
		}
		advice += ", or set " + move + " to move in a mechanism first"
	}
	return advice
}

// mateMiss is how far the parts are from where constraint c of a mate
// puts them, as they stand: a distance in mm, or for directions made
// parallel the sine of the angle between them. Seen in a workplane, it
// is what is seen there.
func (sk *Sketch) mateMiss(c *core.Constraint) float64 {
	seen := func(v geom.Vector) geom.Vector {
		if core.IsFreeIn3D(c.Workplane) {
			return v
		}
		return core.ProjectVectorInto(sk, v, c.Workplane)
	}
	point := func(h core.HEntity) geom.Vector { return sk.MustEntity(h).PointGetNum(sk) }
	var p geom.Vector
	if c.PtA.V != 0 {
		p = point(c.PtA)
	}
	switch c.Type {
	case core.ConstraintPointsCoincident:
		return seen(point(c.PtB).Minus(p)).Magnitude()
	case core.ConstraintProjPtDistance:
		along := sk.MustEntity(c.EntityA).VectorGetNum(sk).WithMagnitude(1)
		return math.Abs(point(c.PtB).Minus(p).Dot(along) - c.ValA)
	case core.ConstraintPtOnLine:
		l := sk.MustEntity(c.EntityA)
		dir := seen(sk.MustEntity(l.Point[1]).PointGetNum(sk).Minus(point(l.Point[0]))).WithMagnitude(1)
		return seen(p.Minus(point(l.Point[0]))).Cross(dir).Magnitude()
	case core.ConstraintPtOnFace:
		f := sk.MustEntity(c.EntityA)
		return math.Abs(p.Minus(f.FaceGetPointNum(sk)).Dot(f.FaceGetNormalNum(sk).WithMagnitude(1)))
	case core.ConstraintPtInPlane:
		w := sk.MustEntity(c.EntityA)
		return math.Abs(p.Minus(w.WorkplaneGetOffset(sk)).Dot(w.NormalEntity(sk).NormalN(sk).WithMagnitude(1)))
	case core.ConstraintParallel:
		u := seen(sk.MustEntity(c.EntityA).VectorGetNum(sk)).WithMagnitude(1)
		v := seen(sk.MustEntity(c.EntityB).VectorGetNum(sk)).WithMagnitude(1)
		return u.Cross(v).Magnitude()
	}
	panic(fmt.Sprintf("sketch: %v is not a constraint of a mate", c.Type))
}
