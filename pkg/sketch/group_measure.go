package sketch

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A group's measure is the one number that says how big what it makes
// is: an extrusion's depth, a revolve's or helix's angle, a fillet's
// radius, a chamfer's distance, a shell's thickness. The window draws an
// arrow at it to drag; where that arrow goes and what a drag changes are
// worked out here, from what the group is made from.

// ErrMeasureDriven is why a measure given by an expression isn't dragged:
// the number is worked out again from the expression, and a plain number
// in its place would drop it.
var ErrMeasureDriven = errors.New("an expression gives this value")

// ErrMeasureFixed is why an extent that isn't held isn't dragged: a
// dimension or another constraint of the group holds it.
var ErrMeasureFixed = errors.New("a constraint holds this value")

// Measure is which of the group's values is its measure, and whether it
// has one.
func (g *Group) Measure() (GroupValue, bool) {
	switch g.Type {
	case GroupExtrude, GroupRevolve, GroupHelix:
		return GroupExtent, g.HasExtent()
	case GroupFillet, GroupChamfer, GroupShell:
		return GroupPitch, true
	}
	return 0, false
}

// Measured is the group's measure as it is now, in millimetres or
// degrees, signed, held or not; 0 for a group that has none.
func (g *Group) Measured(sk *Sketch) float64 {
	switch f, ok := g.Measure(); {
	case !ok:
		return 0
	case f == GroupExtent && g.Extent != 0:
		return g.Extent
	case f == GroupExtent:
		return g.MeasuredExtent(sk)
	default:
		return g.ValB
	}
}

// extentParams are the params an extent that isn't held is made of.
func (g *Group) extentParams() []core.HParam {
	switch g.Type {
	case GroupExtrude:
		return []core.HParam{g.H.Param(0), g.H.Param(1), g.H.Param(2)}
	case GroupRevolve, GroupHelix:
		return []core.HParam{g.H.Param(3)}
	}
	return nil
}

// MeasureParams are the params the solver is to keep near where a drag of
// the group's measure puts them; none for a measure that is no param.
func (g *Group) MeasureParams() []core.HParam {
	if f, ok := g.Measure(); !ok || f != GroupExtent || g.Extent != 0 {
		return nil
	}
	return g.extentParams()
}

// CheckMeasureDrag says why the measure of group hg can't be dragged:
// ErrMeasureDriven, ErrMeasureFixed, or that it has none.
func (sk *Sketch) CheckMeasureDrag(hg core.HGroup) error {
	g := sk.Group(hg)
	if g == nil {
		return fmt.Errorf("no group %08x", hg.V)
	}
	f, ok := g.Measure()
	if !ok {
		return errors.New("the group has no measure of its own")
	}
	if _, expr := g.Value(f); *expr != "" {
		return ErrMeasureDriven
	}
	if f != GroupExtent || g.Extent != 0 {
		return nil
	}
	free := sk.GroupFreedom(hg)
	if free == nil {
		return nil // the group isn't solved, so nothing says it is held
	}
	// A skewed extrusion's end may slide though its depth is held: the
	// param that tells is the one nearest the normal.
	h := g.H.Param(3)
	if g.Type == GroupExtrude {
		n := sk.MustEntity(g.Predef.EntityB).NormalEntity(sk).NormalN(sk)
		x, y, z := math.Abs(n.X), math.Abs(n.Y), math.Abs(n.Z)
		switch {
		case x >= y && x >= z:
			h = g.H.Param(0)
		case y >= z:
			h = g.H.Param(1)
		default:
			h = g.H.Param(2)
		}
	}
	if !free[h] {
		return ErrMeasureFixed
	}
	return nil
}

// DragMeasure makes the measure of group hg v, in millimetres or degrees,
// as a drag of its arrow does: a value that is held or typed stays so, at
// v, and an extent left free stays free, its end put at v, as dragging a
// point of the end does. An expression is not dropped: that is
// ErrMeasureDriven.
func (sk *Sketch) DragMeasure(hg core.HGroup, v float64) error {
	g := sk.Group(hg)
	if g == nil {
		return fmt.Errorf("no group %08x", hg.V)
	}
	f, ok := g.Measure()
	if !ok {
		return errors.New("the group has no measure of its own")
	}
	val, expr := g.Value(f)
	if *expr != "" {
		return ErrMeasureDriven
	}
	if err := checkGroupValue(g, f, v); err != nil {
		return err
	}
	if f == GroupExtent && g.Extent == 0 {
		sk.moveExtent(g, v)
	} else {
		*val = v
	}
	sk.MarkGroupDirty(hg, false)
	return nil
}

// moveExtent puts the params of g's extent, which isn't held, at v. A
// skewed extrusion's end keeps how far it is to the side.
func (sk *Sketch) moveExtent(g *Group, v float64) {
	if g.Type != GroupExtrude {
		if p := sk.Param(g.H.Param(3)); p != nil {
			p.Val = v * math.Pi / 180 / 4
		}
		return
	}
	n := sk.MustEntity(g.Predef.EntityB).NormalEntity(sk).NormalN(sk)
	to := sk.extentStep(g)
	to = to.Minus(n.ScaledBy(n.Dot(to))).Plus(n.ScaledBy(v / 2))
	for i, c := range []float64{to.X, to.Y, to.Z} {
		if p := sk.Param(g.H.Param(i)); p != nil {
			p.Val = c
		}
	}
}

// extentStep is an extrusion's translation params.
func (sk *Sketch) extentStep(g *Group) geom.Vector {
	var p geom.Vector
	for i, c := range []*float64{&p.X, &p.Y, &p.Z} {
		if q := sk.Param(g.H.Param(i)); q != nil {
			*c = q.Val
		}
	}
	return p
}

// MeasurePlace is a place on the model where a group's measure shows: a
// point that moves as the measure changes.
type MeasurePlace struct {
	// At is where the point is with the measure at v.
	At func(v float64) geom.Vector
	// Normal is the outward normal of the face the point runs along, or
	// zero for one that runs through space.
	Normal geom.Vector
}

// MeasurePlaces are the places the measure of group hg shows at: the
// middle of the far end of an extrusion, a revolve or a helix; where a
// fillet or a chamfer ends on either face of each edge that has the
// group's own size; where a shell's walls end in the faces it opens.
// None when the group has no measure, or nothing to make it from.
func (sk *Sketch) MeasurePlaces(hg core.HGroup) []MeasurePlace {
	g := sk.Group(hg)
	if g == nil {
		return nil
	}
	switch g.Type {
	case GroupExtrude, GroupRevolve, GroupHelix:
		if !g.HasExtent() {
			return nil
		}
		at := sk.extentEnd(g)
		if at == nil {
			return nil
		}
		return []MeasurePlace{{At: at}}
	case GroupFillet, GroupChamfer:
		return sk.edgePlaces(g)
	case GroupShell:
		return sk.wallPlaces(g)
	}
	return nil
}

// extentEnd is where the middle of g's profile goes with g's extent at v,
// or nil when the profile has no closed loop.
func (sk *Sketch) extentEnd(g *Group) func(v float64) geom.Vector {
	src := sk.Group(g.OpA)
	if src == nil {
		return nil
	}
	mid, ok := loopsMiddle(&src.PolyLoops)
	if !ok {
		return nil
	}
	// Both ends of a two-sided one move, each by half.
	share := 1.0
	if g.Subtype == GroupTwoSided || g.Subtype == GroupTwoSkewed {
		share = 0.5
	}
	if g.Type == GroupExtrude {
		n := sk.MustEntity(g.Predef.EntityB).NormalEntity(sk).NormalN(sk)
		step := sk.extentStep(g)
		aside := step.Minus(n.ScaledBy(n.Dot(step))).ScaledBy(2 * share)
		mid = mid.Plus(aside)
		return func(v float64) geom.Vector { return mid.Plus(n.ScaledBy(v * share)) }
	}
	at := func(i int) float64 {
		if p := sk.Param(g.H.Param(i)); p != nil {
			return p.Val
		}
		return 0
	}
	centre := geom.Vector{X: at(0), Y: at(1), Z: at(2)}
	axis := geom.Vector{X: at(4), Y: at(5), Z: at(6)}.WithMagnitude(1)
	off := func(p geom.Vector) float64 { return p.Minus(centre).Cross(axis).Magnitude() }
	if off(mid) < geom.LengthEps {
		// A profile about the axis: its middle doesn't move, its rim does.
		for i := range src.PolyLoops.Contours {
			for _, p := range src.PolyLoops.Contours[i].Points {
				if off(p.P) > off(mid) {
					mid = p.P
				}
			}
		}
		if off(mid) < geom.LengthEps {
			return nil
		}
	}
	// A helix climbs by its pitch a turn, or, with no pitch of its own, by
	// as much as it does whatever its angle.
	climb, perDegree := 0.0, 0.0
	if g.Type == GroupHelix {
		if g.ValB != 0 {
			perDegree = g.ValB / 360
		} else {
			climb = 2 * at(7)
		}
	}
	return func(v float64) geom.Vector {
		p := mid.Minus(centre).RotatedAroundAxis(axis, share*v*math.Pi/180)
		return centre.Plus(p).Plus(axis.ScaledBy(share * (climb + perDegree*v)))
	}
}

// loopsMiddle is the middle of the box round closed loops, measured in
// their plane; false when there are none.
func loopsMiddle(loops *srf.SPolygon) (geom.Vector, bool) {
	n := loops.Normal
	if n.Magnitude() == 0 {
		return geom.Vector{}, false
	}
	n = n.WithMagnitude(1)
	u, v := n.NormalDir(0), n.NormalDir(1)
	var b profileBounds
	up := 0.0
	for i := range loops.Contours {
		for _, p := range loops.Contours[i].Points {
			b.add(p.P, u, v)
			up = p.P.Dot(n)
		}
	}
	if b.n == 0 {
		return geom.Vector{}, false
	}
	return u.ScaledBy((b.minU + b.maxU) / 2).Plus(v.ScaledBy((b.minV + b.maxV) / 2)).Plus(n.ScaledBy(up)), true
}

// solidFor is the topology of the solid g works on; nil where it has no
// faces to name.
func (sk *Sketch) solidFor(g *Group) *topo.Topology {
	prev := g.PreviousGroup(sk)
	if prev == nil || len(prev.RunningShell.Surface) == 0 || prev.IsForcedToMesh(sk) {
		return nil
	}
	tp, err := prev.Topology()
	if err != nil {
		return nil
	}
	return tp
}

// edgePlaces are the places a fillet or a chamfer ends at on the faces of
// its edges, in the edges' order.
func (sk *Sketch) edgePlaces(g *Group) []MeasurePlace {
	tp := sk.solidFor(g)
	if tp == nil {
		return nil
	}
	segs, err := sk.chamferSegments(g.PreviousGroup(sk), g.Edges, g.SolidEdges)
	if err != nil {
		return nil
	}
	var out []MeasurePlace
	for i, s := range segs {
		if _, _, own := g.EdgeRadius(i); own {
			continue
		}
		e, err := tp.PickEdge(s.pick(0))
		if err != nil {
			continue
		}
		mid, sides, ok := tp.EdgeSides(e)
		if !ok {
			continue
		}
		// A chamfer's distance is measured along the face, a fillet's
		// radius off it: the fillet ends r/tan(a/2) from an edge of angle a.
		scale := 1.0
		if g.Type == GroupFillet {
			half := math.Acos(max(-1, min(1, sides[0].Into.Dot(sides[1].Into)))) / 2
			if scale = 1 / math.Tan(half); scale < 1e-3 || scale > 1e3 {
				continue
			}
		}
		for k, side := range sides {
			if g.Type == GroupChamfer && !g.firstDistanceOn(i, sides, k) {
				continue
			}
			into := side.Into.ScaledBy(scale)
			out = append(out, MeasurePlace{Normal: side.N,
				At: func(v float64) geom.Vector { return mid.Plus(into.ScaledBy(v)) }})
		}
	}
	return out
}

// firstDistanceOn reports whether chamfer g's first distance on its edge
// i lies on side k: on both when it has no second, else on the face of
// the lower identity, as topo puts it there.
func (g *Group) firstDistanceOn(i int, sides [2]topo.EdgeSide, k int) bool {
	second, _, own := g.EdgeSecond(i)
	if !own {
		second = g.ValC
	}
	first := 0
	if sides[1].Face < sides[0].Face {
		first = 1
	}
	return second == 0 || k == first
}

// wallPlaces are where the walls a shell leaves end in the flat faces it
// opens, in the faces' order.
func (sk *Sketch) wallPlaces(g *Group) []MeasurePlace {
	tp := sk.solidFor(g)
	if tp == nil {
		return nil
	}
	open := map[srf.FaceID]bool{}
	for _, id := range g.SolidFaces {
		open[id] = true
	}
	var out []MeasurePlace
	for _, id := range g.SolidFaces {
		for _, f := range tp.FacesWithID(id) {
			if _, flat := tp.PlaneOf(f); !flat {
				continue
			}
			for _, e := range tp.FaceEdges(f) {
				mid, sides, ok := tp.EdgeSides(e)
				if !ok {
					continue
				}
				cut, wall := sides[0], sides[1]
				if cut.Face != id {
					cut, wall = wall, cut
				}
				// How fast the wall's inside moves along the opening as
				// the wall thickens; slowly or the other way where the
				// wall leans over it.
				lean := -cut.Into.Dot(wall.N)
				if cut.Face != id || open[wall.Face] || lean < 0.2 {
					continue
				}
				into := cut.Into.ScaledBy(1 / lean)
				out = append(out, MeasurePlace{Normal: cut.N,
					At: func(v float64) geom.Vector { return mid.Plus(into.ScaledBy(v)) }})
			}
		}
	}
	return out
}
