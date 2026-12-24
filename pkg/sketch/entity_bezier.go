package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/ttf"
)

// GenerateEntityBeziers populates the supplied SBezierList with the
// piecewise-rational Bezier representation of this entity. Used by
// Group::AssembleLoops to convert sketch entities into trim curves for
// SShell::MakeFromExtrusionOf and friends.
func GenerateEntityBeziers(e *core.Entity, beziers *srf.SBezierList, rt EntityBezierResolver) {
	if beziers == nil {
		return
	}
	first := beziers.Len()

	switch e.Type {
	case core.EntityLineSegment:
		a, errA := rt.Point(e.Point[0])
		b, errB := rt.Point(e.Point[1])
		if errA != nil || errB != nil {
			return
		}
		sb := srf.SBezierFrom2(a, b)
		sb.Entity = e.H.V
		beziers.Add(sb)

	case core.EntityCubic:
		computeInterpolatingSpline(e, beziers, rt, false)

	case core.EntityCubicPeriodic:
		computeInterpolatingSpline(e, beziers, rt, true)

	case core.EntityCircle, core.EntityArcOfCircle:
		center, errC := rt.Point(e.Point[0])
		if errC != nil {
			return
		}
		q, errN := rt.Normal(e.Normal)
		if errN != nil {
			return
		}
		r, errR := rt.Radius(e.Distance)
		if e.Type == core.EntityArcOfCircle {
			// An arc's radius is the distance from its center to its
			// start point.
			pa, errA := rt.Point(e.Point[1])
			if errA != nil {
				return
			}
			r, errR = pa.Minus(center).Magnitude(), nil
		}
		if errR != nil {
			return
		}
		u, v := q.RotationU(), q.RotationV()

		if r < geom.LengthEps {
			// If a circle or an arc gets dragged through zero radius,
			// then we just don't generate anything.
			break
		}

		var thetaa, dtheta float64
		if e.Type == core.EntityCircle {
			thetaa = 0
			dtheta = 2 * math.Pi
		} else {
			var ok bool
			thetaa, dtheta, ok = arcGetAngles(e, rt, center, u, v)
			if !ok {
				return
			}
		}
		var n int
		switch {
		case dtheta > 3*math.Pi/2+0.01:
			n = 4
		case dtheta > math.Pi+0.01:
			n = 3
		case dtheta > math.Pi/2+0.01:
			n = 2
		default:
			n = 1
		}
		dtheta /= float64(n)

		for range n {
			c, s := libm.Cos(thetaa), libm.Sin(thetaa)
			// The start point of the curve, and the tangent vector at
			// that start point.
			p0 := center.Plus(u.ScaledBy(r * c)).Plus(v.ScaledBy(r * s))
			t0 := u.ScaledBy(-r * s).Plus(v.ScaledBy(r * c))

			thetaa += dtheta

			c, s = libm.Cos(thetaa), libm.Sin(thetaa)
			p2 := center.Plus(u.ScaledBy(r * c)).Plus(v.ScaledBy(r * s))
			t2 := u.ScaledBy(-r * s).Plus(v.ScaledBy(r * c))

			// The control point must lie on both tangents.
			p1 := geom.AtIntersectionOfLines(p0, p0.Plus(t0), p2, p2.Plus(t2))

			sb := srf.SBezierFrom3(p0, p1, p2)
			sb.Weight[1] = libm.Cos(dtheta / 2)
			beziers.Add(sb)
		}

	case core.EntityTTFText:
		topLeft, errT := rt.Point(e.Point[0])
		botLeft, errB := rt.Point(e.Point[1])
		q, errN := rt.Normal(e.Normal)
		if errT != nil || errB != nil || errN != nil {
			return
		}
		n := q.RotationN()
		v := topLeft.Minus(botLeft)
		u := v.Cross(n).WithMagnitude(v.Magnitude())

		// `ExtraPoints` is storing kerning boolean
		var text srf.SBezierList
		rt.FontList().PlotString(e.Font, e.Str, srf.OutlineInto{List: &text}, e.ExtraPoints != 0, botLeft, u, v)
		beziers.Curves = append(beziers.Curves, srf.UniteOutlines(text.Curves, botLeft, u, v)...)
	}

	// Record our style for all of the Beziers that we just created.
	for i := first; i < beziers.Len(); i++ {
		beziers.Curves[i].AuxA = int(rt.StyleForEntity(e.H).V)
		beziers.Curves[i].Sheet = e.H.V
	}
}

// arcGetAngles returns the arc's start angle and sweep in the (u, v)
// basis of its normal.
func arcGetAngles(e *core.Entity, rt EntityBezierResolver, c, u, v geom.Vector) (thetaa, dtheta float64, ok bool) {
	pa, errA := rt.Point(e.Point[1])
	pb, errB := rt.Point(e.Point[2])
	if errA != nil || errB != nil {
		return 0, 0, false
	}
	c2 := c.Project2d(u, v)
	pa2 := pa.Project2d(u, v).Minus(c2)
	pb2 := pb.Project2d(u, v).Minus(c2)

	thetaa = libm.Atan2(pa2.V, pa2.U)
	thetab := libm.Atan2(pb2.V, pb2.U)
	dtheta = thetab - thetaa
	// If the endpoints are coincident, call it a full arc, not a zero arc;
	// useful concept to have when splitting
	for dtheta < 1e-6 {
		dtheta += 2 * math.Pi
	}
	for dtheta > 2*math.Pi {
		dtheta -= 2 * math.Pi
	}
	return thetaa, dtheta, true
}

// computeInterpolatingSpline adds the C2 cubic spline through the
// entity's on-curve points.
func computeInterpolatingSpline(e *core.Entity, sbl *srf.SBezierList, rt EntityBezierResolver, periodic bool) {
	n := 4 + e.ExtraPoints
	if periodic {
		n = 3 + e.ExtraPoints
	}
	pts := make([]geom.Vector, n)
	for i := range pts {
		p, err := rt.Point(e.Point[i])
		if err != nil {
			return
		}
		pts[i] = p
	}
	for _, c := range core.SplineBeziers(pts, periodic) {
		sbl.Add(srf.SBezierFrom4(c[0], c[1], c[2], c[3]))
	}
}

// EntityBezierResolver is the lookup interface that
// GenerateEntityBeziers needs to evaluate entity points, normals,
// and radii at solve time. The sketch.Runtime satisfies this
// interface.
type EntityBezierResolver interface {
	Point(core.HEntity) (geom.Vector, error)
	Normal(core.HEntity) (geom.Quaternion, error)
	Radius(core.HEntity) (float64, error)
	// StyleForEntity is the style the entity draws in.
	StyleForEntity(core.HEntity) core.HStyle
	// FontList is the font list text entities are drawn with.
	FontList() *ttf.FontList
}
