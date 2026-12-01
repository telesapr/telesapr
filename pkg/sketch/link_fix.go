package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// Placing a linked part. A link group places its part by seven params,
// a move (0 to 2) and a turn (3 to 6, a quaternion); a model comes in
// off the middle of the view (generateLinked), where it does not cover
// what is drawn. The calls here put a part where its file drew it, move
// it to a given place, and hold it where it is by a lock on its origin
// and a same orientation of its normal, the pair an assembly otherwise
// adds by hand for each part.
//
// The landing at the origin needs no flag of its own: the params are
// saved with the file and keep their values at every regeneration, so a
// part seeded at the origin stays there until it is moved.

// ErrLinkNoOrigin is the error of a link whose part has no origin of
// its own to hold: one whose file could not be read, or a board.
var ErrLinkNoOrigin = errors.New("the linked part has no origin of its own to hold")

// ErrLinkTurned is FixLink's error for a part turned by other than
// quarter turns about the axes: a same orientation holds a normal to a
// reference plane's only at such turns.
var ErrLinkTurned = errors.New("the part is turned by other than quarter turns about the axes, which a same orientation with a reference plane can't hold")

// ErrLinkNotFixed is FreeLink's error for a part nothing holds.
var ErrLinkNotFixed = errors.New("the part is not held where it is")

// ErrLinkFixed is FixLink's error for a part already held.
var ErrLinkFixed = errors.New("the part is already held where it is")

// SeedLinkAtOrigin gives the new link group hg the placement of its
// file: no move and no turn, so that the part lies in the assembly's
// coordinates where it was drawn. It is the seed a group is added with
// (Link at Origin), before its first regeneration; on a group that has
// been generated it moves the part there, as PlaceLinkAtOrigin does.
func (sk *Sketch) SeedLinkAtOrigin(hg core.HGroup) {
	for i, v := range []float64{0, 0, 0, 1, 0, 0, 0} {
		sk.SeedParam(hg.Param(i), v)
	}
}

// PlaceLinkAtOrigin moves and turns the part of link group hg back to
// where its file drew it, and regenerates from hg. The caller remembers
// the undo state.
func (sk *Sketch) PlaceLinkAtOrigin(hg core.HGroup) error {
	if _, err := sk.linkGroup(hg); err != nil {
		return err
	}
	sk.SeedLinkAtOrigin(hg)
	sk.MarkGroupDirty(hg, false)
	return nil
}

// LinkOffset is how far link group hg moves its part from where its
// file drew it, in mm.
func (sk *Sketch) LinkOffset(hg core.HGroup) (geom.Vector, error) {
	if _, err := sk.linkGroup(hg); err != nil {
		return geom.Vector{}, err
	}
	val := func(i int) float64 {
		if p := sk.Param(hg.Param(i)); p != nil {
			return p.Val
		}
		return 0
	}
	return geom.Vector{X: val(0), Y: val(1), Z: val(2)}, nil
}

// SetLinkOffset puts the part of link group hg offset from where its
// file drew it, keeping its turn, and regenerates from hg. A part held
// by FixLink is held at its new place: the lock holds a point where the
// solve finds it. The caller remembers the undo state.
func (sk *Sketch) SetLinkOffset(hg core.HGroup, offset geom.Vector) error {
	if _, err := sk.linkGroup(hg); err != nil {
		return err
	}
	if s := offset.X + offset.Y + offset.Z; math.IsNaN(s) || math.IsInf(s, 0) {
		return fmt.Errorf("an offset of %v", offset)
	}
	sk.SeedParam(hg.Param(0), offset.X)
	sk.SeedParam(hg.Param(1), offset.Y)
	sk.SeedParam(hg.Param(2), offset.Z)
	sk.MarkGroupDirty(hg, false)
	return nil
}

// LinkOrigin is the part's origin and the normal of its XY plane, as
// link group hg copies them from the file it links: a model's
// reference XY plane, or the origin and first normal a STEP file or a
// mesh comes in with.
func (sk *Sketch) LinkOrigin(hg core.HGroup) (origin, normal core.HEntity, err error) {
	g, err := sk.linkGroup(hg)
	if err != nil {
		return core.HEntity{}, core.HEntity{}, err
	}
	in0, in1 := HRequestReferenceXY.Entity(1), HRequestReferenceXY.Entity(32)
	if !slices.ContainsFunc(g.ImpEntity, func(e core.Entity) bool { return e.H == in1 }) {
		in0, in1 = importedOrigin(g.ImpEntity)
	}
	copied := func(in core.HEntity) (core.HEntity, bool) {
		id, ok := g.Remap[core.EntityKey{Input: in}]
		if !ok || in.V == 0 {
			return core.HEntity{}, false
		}
		he := g.H.Entity(int(id.V))
		return he, sk.Entity(he) != nil
	}
	origin, okO := copied(in0)
	normal, okN := copied(in1)
	if !okO || !okN {
		return core.HEntity{}, core.HEntity{}, ErrLinkNoOrigin
	}
	return origin, normal, nil
}

// importedOrigin is the origin and the XY normal of what a link of a
// STEP file or a mesh imports: the first normal, unturned, at a point
// at the origin. Zero handles when there is none.
func importedOrigin(imp []core.Entity) (origin, normal core.HEntity) {
	for i := range imp {
		n := &imp[i]
		if !n.IsNormal() || n.Point[0].V == 0 {
			continue
		}
		q := n.ActNormal
		if math.Abs(q.W-1) > 1e-12 || q.X != 0 || q.Y != 0 || q.Z != 0 {
			continue
		}
		j := slices.IndexFunc(imp, func(e core.Entity) bool { return e.H == n.Point[0] })
		if j >= 0 && imp[j].IsPoint() && imp[j].ActPoint.Magnitude() == 0 {
			return imp[j].H, n.H
		}
	}
	return core.HEntity{}, core.HEntity{}
}

// LinkFixConstraints are the constraints of link group hg that hold its
// part where it is: a lock on its origin and a same orientation of its
// normal, whether FixLink added them or the user did.
func (sk *Sketch) LinkFixConstraints(hg core.HGroup) []core.HConstraint {
	origin, normal, err := sk.LinkOrigin(hg)
	if err != nil {
		return nil
	}
	var hs []core.HConstraint
	for i := range sk.Constraints {
		c := &sk.Constraints[i]
		switch {
		case c.Type == core.ConstraintWhereDragged && c.PtA == origin,
			c.Type == core.ConstraintSameOrientation && (c.EntityA == normal || c.EntityB == normal):
			hs = append(hs, c.H)
		}
	}
	return hs
}

// LinkFixed reports whether the part of link group hg is held where it
// is: its origin locked and its normal held in orientation.
func (sk *Sketch) LinkFixed(hg core.HGroup) bool {
	var locked, turned bool
	for _, hc := range sk.LinkFixConstraints(hg) {
		switch sk.Constraint(hc).Type {
		case core.ConstraintWhereDragged:
			locked = true
		case core.ConstraintSameOrientation:
			turned = true
		}
	}
	return locked && turned
}

// FixLink holds the part of link group hg where it now is: it locks
// the part's origin where it is, and gives the part's normal the same
// orientation as the reference plane it lies along, both constraints of
// hg. A part turned by other than quarter turns about the axes is
// refused (ErrLinkTurned), as is one with no origin (ErrLinkNoOrigin)
// and one already held. The caller remembers the undo state.
func (sk *Sketch) FixLink(hg core.HGroup) ([]core.HConstraint, error) {
	origin, normal, err := sk.LinkOrigin(hg)
	if err != nil {
		return nil, err
	}
	if sk.LinkFixed(hg) {
		return nil, ErrLinkFixed
	}
	ref, ok := sk.alignedReference(normal)
	if !ok {
		return nil, ErrLinkTurned
	}
	var cs []core.Constraint
	if !sk.hasLinkConstraint(hg, core.ConstraintWhereDragged) {
		cs = append(cs, core.Constraint{Group: hg, Workplane: core.NoEntity,
			Type: core.ConstraintWhereDragged, PtA: origin})
	}
	if !sk.hasLinkConstraint(hg, core.ConstraintSameOrientation) {
		c := core.Constraint{Group: hg, Workplane: core.NoEntity,
			Type: core.ConstraintSameOrientation, EntityA: normal, EntityB: ref}
		sk.AlignSameOrientation(&c, hg)
		cs = append(cs, c)
	}
	hs, err := sk.AddConstraints(cs)
	if err != nil {
		return hs, fmt.Errorf("fixing the part: %w", err)
	}
	sk.MarkGroupDirty(hg, false)
	return hs, nil
}

// hasLinkConstraint reports whether one of the constraints that hold
// link group hg's part is of type typ.
func (sk *Sketch) hasLinkConstraint(hg core.HGroup, typ core.ConstraintType) bool {
	for _, hc := range sk.LinkFixConstraints(hg) {
		if sk.Constraint(hc).Type == typ {
			return true
		}
	}
	return false
}

// FreeLink takes away what holds the part of link group hg where it
// is: every lock on its origin and same orientation of its normal,
// those FixLink added and those added by hand, and returns how many it
// removed. A part nothing holds is ErrLinkNotFixed. The caller
// remembers the undo state.
func (sk *Sketch) FreeLink(hg core.HGroup) (int, error) {
	if _, _, err := sk.LinkOrigin(hg); err != nil {
		return 0, err
	}
	hs := sk.LinkFixConstraints(hg)
	if len(hs) == 0 {
		return 0, ErrLinkNotFixed
	}
	for _, hc := range hs {
		sk.RemoveConstraint(hc)
	}
	sk.MarkGroupDirty(hg, false)
	return len(hs), nil
}

// alignedReference is the normal of the reference plane that normal
// lies along: parallel to it either way, its own x direction along the
// plane's x or y. A same orientation of the two then holds normal as it
// is. False when normal lies along none.
func (sk *Sketch) alignedReference(normal core.HEntity) (core.HEntity, bool) {
	const eps = 1e-6
	n := sk.MustEntity(normal)
	nn, nu := n.NormalN(sk).WithMagnitude(1), n.NormalU(sk).WithMagnitude(1)
	for _, hr := range referenceRequests {
		ref := sk.Entity(hr.Entity(32))
		if ref == nil {
			continue
		}
		rn, ru, rv := ref.NormalN(sk), ref.NormalU(sk), ref.NormalV(sk)
		if math.Abs(math.Abs(nn.Dot(rn))-1) > eps {
			continue
		}
		if math.Abs(math.Abs(nu.Dot(ru))-1) < eps || math.Abs(math.Abs(nu.Dot(rv))-1) < eps {
			return ref.H, true
		}
	}
	return core.HEntity{}, false
}
