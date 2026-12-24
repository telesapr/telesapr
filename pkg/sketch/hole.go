package sketch

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/thread"
)

// A hole group drills the solid so far at every point drawn in its
// sketch (OpA), square to the sketch's workplane: a sketch in a workplane
// holding datum points and nothing else is enough. Points marked as
// construction are passed over, so a point that only places others makes
// no hole.
//
// The sizes are the group's values, so that each may be an expression:
// the diameter ValA, the depth ValB of the full diameter (0 is through
// the solid), and for a counterbore or a countersink the head's diameter
// ValC, and the counterbore's depth Extent. What is no length is in
// Group.Hole. Each hole is a turned solid the group takes away; the holes
// that run into each other are joined first. The group makes no entities.

// HoleKind is the shape of a hole's mouth.
type HoleKind int

const (
	// HolePlain is a hole of one diameter.
	HolePlain HoleKind = iota
	// HoleCounterbore has a wider, flat-bottomed bore at its mouth, for
	// the head of a cap screw.
	HoleCounterbore
	// HoleCountersink has a cone at its mouth, for a countersunk screw.
	HoleCountersink
)

// holeKindNames are the kinds' names on the screen and in scripts.
var holeKindNames = [...]string{HolePlain: "plain", HoleCounterbore: "counterbore", HoleCountersink: "countersink"}

func (k HoleKind) String() string {
	if k >= 0 && int(k) < len(holeKindNames) {
		return holeKindNames[k]
	}
	return fmt.Sprintf("HoleKind(%d)", int(k))
}

// HoleShape is what a hole group is besides its lengths.
type HoleShape struct {
	Kind HoleKind
	// Sink is the angle of the countersink's cone, in degrees.
	Sink float64
	// Tip is the angle of the drill's point at the bottom of a blind
	// hole, in degrees, beyond the hole's depth; 0 is a flat bottom.
	Tip float64
	// Flip drills along the workplane's normal, not against it.
	Flip bool
	// Size and Fit are the screw thread whose sizes the hole was given,
	// "" for none (HoleSize says whether it has them still).
	Size string
	Fit  thread.HoleFit
}

const (
	// DefaultHoleSink is the cone of metric countersunk screws.
	DefaultHoleSink = 90
	// DefaultHoleTip is the point of a common twist drill.
	DefaultHoleTip = 118
)

// NewHole starts a group of plain holes of the diameter and depth in mm,
// 0 being through the solid, at the points of the active sketch. They go
// into the solid, on whichever side of the sketch it lies; where it lies
// on both, against the workplane's normal. It is what the interface and
// scripts add with AddGroupAfterActive.
func (sk *Sketch) NewHole(diameter, depth float64, name string) (Group, error) {
	g := NewGroup()
	g.Type = GroupHole
	g.Name = name
	if name == "" {
		g.Name = "hole"
	}
	g.MeshCombine = CombineDifference
	g.ValA, g.ValB = diameter, depth
	g.Hole = HoleShape{Sink: DefaultHoleSink, Tip: DefaultHoleTip}
	src := sk.Group(sk.Active)
	if src == nil {
		return g, errNoHoleSketch
	}
	g.OpA = src.H
	pts, dir, err := g.holePlaces(sk)
	if err != nil {
		return g, err
	}
	solid := sk.solidAt(sk.Active)
	if solid == nil {
		return g, errors.New("there is no solid to drill")
	}
	if solidReach(solid, pts[0].at, dir) <= holeTouch && solidReach(solid, pts[0].at, dir.ScaledBy(-1)) > holeTouch {
		g.Hole.Flip = true
	}
	_, err = g.holeShell(sk, solid)
	return g, err
}

// NewHoleFor is NewHole for a screw of the thread size names, as "M6":
// its clearance hole, or the hole for its tap.
func (sk *Sketch) NewHoleFor(size string, fit thread.HoleFit, depth float64, name string) (Group, error) {
	spec, err := thread.Parse(size)
	if err != nil {
		return NewGroup(), err
	}
	d, err := thread.HoleDiameter(spec, fit)
	if err != nil {
		return NewGroup(), err
	}
	g, err := sk.NewHole(d, depth, name)
	g.Hole.Size, g.Hole.Fit = spec.String(), fit
	return g, err
}

// holeGroup is the hole group hg, for a change of it.
func (sk *Sketch) holeGroup(hg core.HGroup) (*Group, error) {
	g := sk.Group(hg)
	if g == nil {
		return nil, fmt.Errorf("no group %08x", hg.V)
	}
	if g.Type != GroupHole {
		return nil, fmt.Errorf("%s is not a hole", g.DescriptionString())
	}
	return g, nil
}

// HoleSize is the screw thread the hole group is sized for and the fit,
// ok being false once its diameter is another.
func (g *Group) HoleSize() (size string, fit thread.HoleFit, ok bool) {
	if g.Hole.Size == "" || g.ExprA != "" {
		return "", 0, false
	}
	spec, err := thread.Parse(g.Hole.Size)
	if err != nil {
		return "", 0, false
	}
	d, err := thread.HoleDiameter(spec, g.Hole.Fit)
	if err != nil || math.Abs(d-g.ValA) > 1e-6 {
		return "", 0, false
	}
	return g.Hole.Size, g.Hole.Fit, true
}

// SetHoleSize gives the hole group hg the sizes for a screw of the thread
// size names: its diameter by the fit, and the head's of a counterbore or
// a countersink. The caller remembers the undo state, as of every setter
// here.
func (sk *Sketch) SetHoleSize(hg core.HGroup, size string, fit thread.HoleFit) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	spec, err := thread.Parse(size)
	if err != nil {
		return err
	}
	trial := *g
	if trial.ValA, err = thread.HoleDiameter(spec, fit); err != nil {
		return err
	}
	trial.ExprA = ""
	trial.Hole.Size, trial.Hole.Fit = spec.String(), fit
	if err := trial.sizeHoleHead(spec); err != nil {
		return err
	}
	*g = trial
	sk.MarkGroupDirty(hg, false)
	return nil
}

// sizeHoleHead gives the group the head sizes for a screw of thread spec.
func (g *Group) sizeHoleHead(spec thread.Spec) error {
	switch g.Hole.Kind {
	case HoleCounterbore:
		d, depth, err := thread.Counterbore(spec, g.Hole.Fit)
		if err != nil {
			return err
		}
		g.ValC, g.ExprC, g.Extent, g.ExprExtent = d, "", depth, ""
	case HoleCountersink:
		d, err := thread.Countersink(spec)
		if err != nil {
			return err
		}
		g.ValC, g.ExprC, g.Hole.Sink = d, "", DefaultHoleSink
	case HolePlain:
	}
	return nil
}

// SetHoleKind gives the holes of group hg another mouth. A head takes the
// sizes for the screw the hole is sized for, where they are listed, and
// else twice the hole's diameter, and a counterbore its diameter as depth;
// a plain hole has none.
func (sk *Sketch) SetHoleKind(hg core.HGroup, kind HoleKind) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	if kind < HolePlain || kind > HoleCountersink {
		return fmt.Errorf("no kind of hole %d", int(kind))
	}
	if g.Hole.Kind == kind {
		return nil
	}
	g.headOf(kind)
	sk.MarkGroupDirty(hg, false)
	return nil
}

// headOf gives the group a mouth of kind, of the sizes SetHoleKind says.
func (g *Group) headOf(kind HoleKind) {
	size, _, sized := g.HoleSize()
	g.Hole.Kind = kind
	g.Hole.Sink = DefaultHoleSink
	g.ValC, g.ExprC, g.Extent, g.ExprExtent = 0, "", 0, ""
	if kind == HolePlain {
		return
	}
	g.ValC = 2 * g.ValA
	if kind == HoleCounterbore {
		g.Extent = g.ValA
	}
	if spec, err := thread.Parse(size); sized && err == nil {
		// A screw no head is listed for keeps the plain rule.
		_ = g.sizeHoleHead(spec)
	}
}

// SetHoleLength sets a length of the hole group hg to v mm: its diameter
// GroupCopies, its depth GroupPitch, and its head's diameter GroupValC and
// depth GroupExtent. SetGroupText sets the same from typed text.
func (sk *Sketch) SetHoleLength(hg core.HGroup, f GroupValue, v float64) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	if err := checkGroupValue(g, f, v); err != nil {
		return err
	}
	val, expr := g.Value(f)
	*val, *expr = v, ""
	sk.MarkGroupDirty(hg, false)
	return nil
}

// SetHoleCounterbore gives the holes of group hg a counterbore, diameter
// wide and depth deep in mm; with both 0, that SetHoleKind gives.
func (sk *Sketch) SetHoleCounterbore(hg core.HGroup, diameter, depth float64) error {
	return sk.setHoleHead(hg, HoleCounterbore, diameter, depth, func(trial *Group) error {
		if err := checkHoleValue(trial, GroupExtent, depth); err != nil {
			return err
		}
		trial.Extent, trial.ExprExtent = depth, ""
		return nil
	})
}

// SetHoleCountersink gives the holes of group hg a countersink, diameter
// wide at the mouth in mm and of angle degrees; with both 0, that
// SetHoleKind gives.
func (sk *Sketch) SetHoleCountersink(hg core.HGroup, diameter, angle float64) error {
	return sk.setHoleHead(hg, HoleCountersink, diameter, angle, func(trial *Group) error {
		if err := checkHoleSink(angle); err != nil {
			return err
		}
		trial.Hole.Sink = angle
		return nil
	})
}

// setHoleHead makes the heads of group hg of kind, diameter wide, and set
// gives them their other size, size; with both 0 they are remade as
// SetHoleKind makes them. Nothing changes where a size is refused.
func (sk *Sketch) setHoleHead(hg core.HGroup, kind HoleKind, diameter, size float64, set func(*Group) error) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	trial := *g
	trial.headOf(kind)
	if diameter != 0 || size != 0 {
		if err := checkGroupValue(&trial, GroupValC, diameter); err != nil {
			return err
		}
		trial.ValC = diameter
		if err := set(&trial); err != nil {
			return err
		}
	}
	*g = trial
	sk.MarkGroupDirty(hg, false)
	return nil
}

func checkHoleSink(angle float64) error {
	if !(angle > 0 && angle < 180) {
		return fmt.Errorf("a countersink's angle is between 0 and 180 degrees, not %g", angle)
	}
	return nil
}

// SetHoleSink sets the angle of a countersink's cone, in degrees.
func (sk *Sketch) SetHoleSink(hg core.HGroup, angle float64) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	if err := checkHoleSink(angle); err != nil {
		return err
	}
	g.Hole.Sink = angle
	sk.MarkGroupDirty(hg, false)
	return nil
}

// SetHoleTip sets the angle of the drill's point at the bottom of blind
// holes, in degrees; 0 is a flat bottom.
func (sk *Sketch) SetHoleTip(hg core.HGroup, angle float64) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	if !(angle >= 0 && angle <= 180) {
		return fmt.Errorf("a drill's point is between 0 (a flat bottom) and 180 degrees, not %g", angle)
	}
	g.Hole.Tip = angle
	sk.MarkGroupDirty(hg, false)
	return nil
}

// SetHoleFlip drills to the other side of the sketch: along its
// workplane's normal with flip, against it without.
func (sk *Sketch) SetHoleFlip(hg core.HGroup, flip bool) error {
	g, err := sk.holeGroup(hg)
	if err != nil {
		return err
	}
	g.Hole.Flip = flip
	sk.MarkGroupDirty(hg, false)
	return nil
}

// checkHoleValue says what is wrong with v as the length f of a hole.
func checkHoleValue(g *Group, f GroupValue, v float64) error {
	switch {
	case f == GroupPitch && v < 0:
		return errors.New("a hole's depth must be more than zero, or zero to go through")
	case f == GroupCopies && v <= 0:
		return errors.New("a hole's diameter must be more than zero")
	case f == GroupValC && g.Hole.Kind == HolePlain, f == GroupExtent && g.Hole.Kind != HoleCounterbore:
		return errors.New("only a counterbore or a countersink has a head, and only a counterbore a depth of it")
	case (f == GroupValC || f == GroupExtent) && v <= 0:
		return errors.New("a hole's head must be more than zero wide and deep")
	}
	return nil
}

var errNoHoleSketch = errors.New("the active group must be a sketch in a workplane with a point at each hole")

// holeTouch is how little of a solid beyond a sketch, in mm, is none.
const holeTouch = 1e-4

// holePlace is where a hole starts, and the point's request, which names
// the hole's faces.
type holePlace struct {
	at geom.Vector
	of core.HRequest
}

// holePlaces are the places of the group's holes and the direction they
// go in.
func (g *Group) holePlaces(sk *Sketch) ([]holePlace, geom.Vector, error) {
	src := sk.Group(g.OpA)
	if src == nil || src.Type != GroupDrawingWorkplane {
		return nil, geom.Vector{}, errNoHoleSketch
	}
	var pts []holePlace
	for i := range sk.Requests {
		r := &sk.Requests[i]
		if r.Group != src.H || r.Type != RequestDatumPoint || r.Construction {
			continue
		}
		p := sk.Entity(r.H.Entity(0))
		if p == nil {
			continue
		}
		at := p.PointGetNum(sk)
		twice := false
		for _, q := range pts {
			twice = twice || q.at.Minus(at).Magnitude() < holeTouch
		}
		if !twice {
			pts = append(pts, holePlace{at: at, of: r.H})
		}
	}
	if len(pts) == 0 {
		return nil, geom.Vector{}, fmt.Errorf("the sketch %s has no points: draw a datum point at each hole", src.DescriptionString())
	}
	dir := sk.MustEntity(src.H.Entity(0)).NormalEntity(sk).NormalN(sk)
	if !g.Hole.Flip {
		dir = dir.ScaledBy(-1)
	}
	return pts, dir, nil
}

// solidReach is how far group solid's running solid lies beyond the plane
// through at square to dir, at the most, by the box round it.
func solidReach(solid *Group, at, dir geom.Vector) float64 {
	reach := math.Inf(-1)
	see := func(p geom.Vector) { reach = max(reach, p.Minus(at).Dot(dir)) }
	for i := range solid.RunningShell.Surface {
		s := &solid.RunningShell.Surface[i]
		// A surface lies within the hull of its control points.
		for a := 0; a <= s.DegM; a++ {
			for b := 0; b <= s.DegN; b++ {
				see(s.Ctrl[a][b])
			}
		}
	}
	for _, tr := range solid.RunningMesh.Triangles {
		see(tr.A)
		see(tr.B)
		see(tr.C)
	}
	return reach
}

// The parts of a hole's outline, which number its faces.
const (
	holeMouth = iota
	holeHead
	holeStep
	holeWall
	holeBottom
)

// holeCorner is a corner of a hole's outline, r from its axis and z along
// it from the mouth; part is the outline's part that ends there.
type holeCorner struct {
	r, z float64
	part int
}

// holeOutline is the outline of one hole from its axis at the mouth to
// its axis at the bottom, through being how deep a through hole goes.
func (g *Group) holeOutline(through float64) ([]holeCorner, error) {
	d, depth := g.ValA, g.ValB
	for _, v := range []float64{d, depth, g.ValC, g.Extent, g.Hole.Sink, g.Hole.Tip} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("a size of the hole is not a number")
		}
	}
	if d <= 0 {
		return nil, errors.New("a hole's diameter must be more than zero")
	}
	if depth < 0 {
		return nil, errors.New("a hole's depth must be more than zero, or zero to go through")
	}
	blind := depth > 0
	if !blind {
		depth = through
	}
	r := d / 2
	out := []holeCorner{{0, 0, holeMouth}}
	if g.Hole.Kind != HolePlain {
		head := g.ValC / 2
		if head <= r {
			return nil, fmt.Errorf("the head's diameter, %.4g mm, must be more than the hole's, %.4g mm", 2*head, d)
		}
		deep := g.Extent
		if g.Hole.Kind == HoleCountersink {
			if err := checkHoleSink(g.Hole.Sink); err != nil {
				return nil, err
			}
			deep = (head - r) / math.Tan(g.Hole.Sink*math.Pi/360)
		}
		if deep <= 0 {
			return nil, errors.New("a counterbore's depth must be more than zero")
		}
		if deep >= depth && blind {
			return nil, fmt.Errorf("the head goes %.4g mm deep, and the hole only %.4g mm", deep, depth)
		}
		// A head deeper than the solid still ends in the air past it.
		depth = max(depth, deep+1)
		out = append(out, holeCorner{head, 0, holeMouth})
		if g.Hole.Kind == HoleCounterbore {
			out = append(out, holeCorner{head, deep, holeHead})
		}
		out = append(out, holeCorner{r, deep, holeStep})
	} else {
		out = append(out, holeCorner{r, 0, holeMouth})
	}
	out = append(out, holeCorner{r, depth, holeWall})
	end := depth
	if tip := g.Hole.Tip; blind && tip > 0 && tip < 180 {
		end += r / math.Tan(tip*math.Pi/360)
	}
	return append(out, holeCorner{0, end, holeBottom}), nil
}

// holeShell is what the group's holes take from group solid's running
// solid.
func (g *Group) holeShell(sk *Sketch, solid *Group) (*srf.SShell, error) {
	pts, dir, err := g.holePlaces(sk)
	if err != nil {
		return nil, err
	}
	if solid == nil {
		return nil, errors.New("there is no solid to drill")
	}
	through := math.Inf(-1)
	for _, p := range pts {
		through = max(through, solidReach(solid, p.at, dir))
	}
	if through <= holeTouch {
		return nil, errors.New("the solid does not lie on the side of the sketch the holes go to: drill to the other side")
	}
	outline, err := g.holeOutline(through + 1)
	if err != nil {
		return nil, err
	}
	widest := 0.0
	for _, c := range outline {
		widest = max(widest, c.r)
	}

	// Holes clear of each other go into one shell as they are; one that
	// runs into another is joined to it.
	out := &srf.SShell{Tol: sk.tol}
	out.PaceBy(sk.kernelPace())
	var joined []holePlace
	for i, p := range pts {
		alone := true
		for j, q := range pts {
			alone = alone && (i == j || q.at.Minus(p.at).Magnitude() > 2*widest+holeTouch)
		}
		if alone {
			g.drill(out, p, dir, outline)
		} else {
			joined = append(joined, p)
		}
	}
	for _, p := range joined {
		one := &srf.SShell{Tol: sk.tol}
		one.PaceBy(sk.kernelPace())
		g.drill(one, p, dir, outline)
		// The quarters of its flat ends, which lie in the planes of the
		// others', are made whole before they are joined.
		one.MergeCoincidentSurfaces()
		if len(out.Surface) == 0 {
			out = one
			continue
		}
		both := &srf.SShell{Tol: sk.tol}
		both.PaceBy(sk.kernelPace())
		both.MakeFromUnionOf(out, one)
		if both.BooleanFailed {
			return nil, errors.New("holes that run into each other can't be joined: move their points apart or together")
		}
		out = both
	}
	return out, nil
}

// drill adds the hole at p to sh.
func (g *Group) drill(sh *srf.SShell, p holePlace, dir geom.Vector, outline []holeCorner) {
	u := dir.NormalDir(0).WithMagnitude(1)
	at := func(c holeCorner) geom.Vector {
		return p.at.Plus(u.ScaledBy(c.r)).Plus(dir.ScaledBy(c.z))
	}
	set := srf.SBezierLoopSet{Normal: dir.Cross(u), Point: p.at}
	var parts []int
	for i := 1; i < len(outline); i++ {
		set.Outer.Curves = append(set.Outer.Curves, srf.SBezierFrom2(at(outline[i-1]), at(outline[i])))
		parts = append(parts, outline[i].part)
	}
	set.Outer.Curves = append(set.Outer.Curves, srf.SBezierFrom2(at(outline[len(outline)-1]), at(outline[0])))
	first := len(sh.Surface)
	sh.MakeFromRevolutionOf(&set, p.at, dir, g.Color, shellGroup{g: g})
	// A face is named by the point it is at and its part of the outline,
	// so that it keeps its name when other points come and go and when
	// the hole gets another mouth.
	for i := first; i < len(sh.Surface); i++ {
		k := i - first
		origin := srf.LocalOriginBit | (p.of.V&holeFacePoints)<<5 | uint32(parts[k/4])<<2
		sh.Surface[i].Origin = origin | uint32(k%4)
		// The quarters of a turned face are one face.
		sh.Surface[i].Sheet = srf.OriginFor(g.H.V, int(origin))
	}
}

// generateHoleShell makes what the group's holes take away.
func (g *Group) generateHoleShell(sk *Sketch) {
	sh, err := g.holeShell(sk, sk.solidBefore(g))
	if err != nil {
		g.setProblem(nil, "%s", err)
		return
	}
	g.ThisShell = *sh
}

// holeFacePoints are the bits of a point's request in its hole's faces.
const holeFacePoints = 0x3ff

// holeFaceName names the face numbered local of hole group hg, as drill
// numbers it: by its part of the hole and the point the hole is at.
func (sk *Sketch) holeFaceName(hg core.HGroup, local uint32) (string, bool) {
	g := sk.Group(hg)
	if g == nil || g.Type != GroupHole || local&srf.LocalOriginBit == 0 {
		return "", false
	}
	parts := [...]string{holeMouth: "mouth", holeHead: "head", holeStep: "step", holeWall: "wall", holeBottom: "bottom"}
	part := int(local >> 2 & 7)
	if part >= len(parts) {
		return "", false
	}
	for i := range sk.Requests {
		r := &sk.Requests[i]
		if r.Group == g.OpA && r.Type == RequestDatumPoint && r.H.V&holeFacePoints == local>>5&holeFacePoints {
			return fmt.Sprintf("%s of the hole of %s at %s", parts[part], sk.anyGroupName(hg), sk.entityName(r.H.Entity(0))), true
		}
	}
	return "", false
}
