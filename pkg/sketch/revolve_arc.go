package sketch

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// This file draws the arcs a partial revolve takes the points of its
// sketch along.
//
// An arc runs from its first point to its last counterclockwise about
// its normal, so which way round it goes is the normal's to say: a
// revolve dragged through zero to a negative angle would leave the arc
// going the long way round. The angle is known only once the group is
// solved, so orientRevolveArcs then turns the normals to suit it.

// makeRevolveArc makes the arc that the revolve takes point in along, from
// its copy at one end to the one at the other, about the line through pt
// along axis. A point on the axis stays where it is, and has none. The
// arc's centre is construction: the axis may lie far from the solid, and
// the model's size, which the chord tolerance is a part of, doesn't count it.
func (g *Group) makeRevolveArc(sk *Sketch, el *[]core.Entity, in core.HEntity, pt, axis geom.Vector) {
	ep := sk.MustEntity(in)
	p := ep.ActPoint
	centre := pt.Plus(axis.ScaledBy(p.Minus(pt).Dot(axis) / axis.Dot(axis)))
	out := p.Minus(centre)
	if out.Magnitude() < core.LengthEps {
		return
	}
	construction, style := ep.Construction, ep.Style

	g.CopyEntity(sk, el, ep, 0, RemapLatheArcCenter,
		core.NoParam, core.NoParam, core.NoParam,
		core.NoParam, core.NoParam, core.NoParam, core.NoParam, core.NoParam,
		CopyAsNumeric)
	c := &(*el)[len(*el)-1]
	c.NumPoint = centre
	c.Construction = true
	ch := c.H

	u := out.WithMagnitude(1)
	v := axis.WithMagnitude(1).Cross(u)
	n := core.Entity{
		H:         g.RemapEntity(in, RemapPtToNormal),
		Group:     g.H,
		Style:     style,
		Type:      core.EntityNormalNCopy,
		NumNormal: geom.QuaternionFromBasis(u, v)}
	// Where the normal is drawn.
	n.Point[0] = ch
	arc := core.Entity{
		H:            g.RemapEntity(in, RemapPtToArc),
		Group:        g.H,
		Construction: construction,
		Style:        style,
		Type:         core.EntityArcOfCircle,
		Normal:       n.H}
	arc.Point[0] = ch
	arc.Point[1] = g.RemapEntity(in, RemapLatheStart)
	arc.Point[2] = g.RemapEntity(in, RemapLatheEnd)
	*el = append(*el, n, arc)
}

// orientRevolveArcs turns the normals of a revolve's arcs so that each
// arc goes the way the revolve turns, as its angle now has it.
func (g *Group) orientRevolveArcs(sk *Sketch) {
	if g.Type != GroupRevolve {
		return
	}
	angle, axis := sk.Param(g.H.Param(3)), sk.Entity(g.Predef.EntityB)
	if angle == nil || axis == nil {
		return
	}
	along := axis.VectorGetNum(sk)
	if angle.Val < 0 {
		along = along.Negated()
	}
	for key, id := range g.Remap {
		if key.CopyNumber != RemapPtToNormal {
			continue
		}
		n := sk.Entity(g.H.Entity(int(id.V)))
		if n == nil {
			continue
		}
		if q := n.NumNormal; q.RotationN().Dot(along) < 0 {
			n.NumNormal = geom.QuaternionFromBasis(q.RotationU(), q.RotationV().Negated())
		}
	}
}
