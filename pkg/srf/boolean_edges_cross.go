package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// splitWhereEdgesCross splits the curved exact edges of either operand,
// copied into s and split against the other one's faces, where a straight
// edge of the other passes through them. An edge that runs into the corner
// between two faces is split there by its own crossing of the faces; the
// curve they meet in only touches the other operand's faces at that point,
// or its chord passes inside it, and was split there by luck. A notch cut
// along a ridged roller to the depth of its valleys has its bottom through
// each valley's circle: at five of eleven notches round the roller the
// circle was left whole, and the notch's two walls had no vertex to end at.
func (s *SShell) splitWhereEdgesCross(a, b *SShell) {
	type crossing struct{ p, dir geom.Vector }
	crossings := map[CurveSource][]crossing{}
	for i := range s.Curve {
		sc := &s.Curve[i]
		if !sc.IsExact || sc.Exact.Degree != 1 {
			continue
		}
		dir := sc.Exact.Ctrl[1].Minus(sc.Exact.Ctrl[0])
		for k := 1; k+1 < len(sc.Points); k++ {
			if sc.Points[k].Vertex {
				crossings[sc.Source] = append(crossings[sc.Source], crossing{sc.Points[k].P, dir})
			}
		}
	}
	for i := range s.Curve {
		sc := &s.Curve[i]
		if !sc.IsExact || sc.Exact.Degree < 2 {
			continue // a straight edge has no chord beside it
		}
		others := crossings[CurveSourceOrigB]
		if sc.Source == CurveSourceOrigB {
			others = crossings[CurveSourceOrigA]
		}
		if len(others) == 0 {
			continue
		}
		sA, sB := sc.SurfaceA(a, b), sc.SurfaceB(a, b)
		if sA == nil || sB == nil {
			continue
		}
		for _, x := range others {
			k, ok := sc.chordAt(x.p, s.Tol.ChordTolMm())
			if ok && goesThrough(sA, x.p, x.dir) && goesThrough(sB, x.p, x.dir) {
				sc.Points = slices.Insert(sc.Points, k, SCurvePt{P: x.p, Vertex: true})
			}
		}
	}
}

// chordAt is the chord of the exact curve c that p, a point of the curve,
// belongs inside, by the index of its end; false where p is off the curve
// or a point of it already.
func (c *SCurve) chordAt(p geom.Vector, tol float64) (int, bool) {
	for k := 1; k < len(c.Points); k++ {
		a, b := c.Points[k-1].P, c.Points[k].P
		d := b.Minus(a)
		if f := p.Minus(a).Dot(d); f <= 0 || f >= d.Dot(d) || p.DistanceToLine(a, d) > max(tol, d.Magnitude()/4) {
			continue
		}
		if p.EqualsTol(a, splitEndTol) || p.EqualsTol(b, splitEndTol) {
			return 0, false
		}
		t, _ := c.Exact.ClosestPointTo(p, true)
		return k, c.Exact.PointAt(t).EqualsTol(p, splitEndTol)
	}
	return 0, false
}

// goesThrough tells whether a line along dir goes through s at p, and not
// along it.
func goesThrough(s *SSurface, p, dir geom.Vector) bool {
	var uv geom.Point2d
	s.ClosestPointTo(p, &uv, true)
	n := s.NormalAt(uv.U, uv.V)
	return n.Magnitude() > geom.LengthEps &&
		math.Abs(n.Dot(dir)) > throughSin*n.Magnitude()*dir.Magnitude()
}

// throughSin is the sine of the least angle, some 3°, between a line and a
// face it goes through (goesThrough).
const throughSin = 0.05
