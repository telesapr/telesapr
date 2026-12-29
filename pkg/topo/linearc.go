package topo

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// curveKind is what a curve of a profile is, for what moves a profile's
// curves in: only a line's and an arc's copies at a distance are again
// a line and an arc.
type curveKind int

const (
	otherCurve curveKind = iota
	lineCurve
	arcCurve
)

// lineOrArc is what sb, a curve in the plane of normal n, is, whatever
// degree it is written with, and an arc's centre. It asks points all
// along the curve: a spline's middle can lie on the line through its
// ends, and an arc goes through the ends and the middle of any curve
// that bends.
func lineOrArc(sb *srf.SBezier, n geom.Vector) (curveKind, geom.Vector) {
	if sb.Degree == 1 {
		return lineCurve, geom.Vector{}
	}
	a, b := sb.Start(), sb.Finish()
	along := b.Minus(a)
	if along.Magnitude() < geom.LengthEps {
		return otherCurve, geom.Vector{}
	}
	// More points than a curve of the highest degree can have on a line
	// without lying on it.
	const parts = 8
	var pts [parts - 1]geom.Vector
	straight := true
	for i := range pts {
		pts[i] = sb.PointAt(float64(i+1) / parts)
		straight = straight && pts[i].DistanceToLine(a, along) < geom.LengthEps
	}
	if straight {
		return lineCurve, geom.Vector{}
	}
	c, ok := circleThrough(a, pts[parts/2-1], b, n)
	if !ok {
		return otherCurve, geom.Vector{}
	}
	r := a.Minus(c).Magnitude()
	for _, p := range pts {
		if math.Abs(p.Minus(c).Magnitude()-r) > geom.LengthEps {
			return otherCurve, geom.Vector{}
		}
	}
	return arcCurve, c
}
