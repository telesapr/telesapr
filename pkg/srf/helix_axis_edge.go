package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// axisSide is a stretch of a helix's axis that bounds one of its
// surfaces: from and to are heights along the axis from its point, in
// the order the surface's trim runs.
type axisSide struct {
	surf     core.HSSurface
	from, to float64
}

// trimAlongAxis trims the surfaces of a helix that meet along its axis
// where the profile has a line on it, from height a to height b, which
// sweeps no surface of its own. prev and next are the sections of the
// surfaces that the curves before and after the line sweep, hs0 and hs1
// the caps, and heights how far along the axis each section starts, with
// the end of the last.
//
// The curve before the line ends on the axis and sweeps it from a as far
// as the helix goes; the one after starts there and sweeps it from b. So
// the two surfaces bound each other along the axis, but the line's length
// apart, and what is left over at either end bounds a cap. The four
// together run along the axis and back, once each way over every
// stretch, whichever of the line and the helix is longer and whether or
// not they point the same way. The axis is cut where any section starts,
// so that each stretch is between two surfaces, one trimmed each way.
func (s *SShell) trimAlongAxis(pt, axis geom.Vector, a, b float64, prev, next []core.HSSurface, hs0, hs1 core.HSSurface, heights []float64) {
	first, last := heights[0], heights[len(heights)-1]
	sides := []axisSide{{hs0, a + first, b + first}, {hs1, b + last, a + last}}
	for j := range prev {
		sides = append(sides,
			axisSide{prev[j], a + heights[j+1], a + heights[j]},
			axisSide{next[j], b + heights[j], b + heights[j+1]})
	}
	cuts := make([]float64, 0, 2*len(sides))
	for _, sd := range sides {
		cuts = append(cuts, sd.from, sd.to)
	}
	slices.Sort(cuts)
	cuts = slices.CompactFunc(cuts, func(x, y float64) bool { return math.Abs(y-x) < geom.LengthEps })
	for i := 1; i < len(cuts); i++ {
		lo, hi := cuts[i-1], cuts[i]
		var up, down core.HSSurface
		for _, sd := range sides {
			mid := (lo + hi) / 2
			switch {
			case mid < math.Min(sd.from, sd.to) || mid > math.Max(sd.from, sd.to):
			case sd.from < sd.to:
				up = sd.surf
			default:
				down = sd.surf
			}
		}
		at := SBezierFrom2(pt.Plus(axis.ScaledBy(lo)), pt.Plus(axis.ScaledBy(hi)))
		sc := SCurve{IsExact: true, Exact: at, SurfA: up, SurfB: down}
		sc.Points = makePwlSCurvePoints(&sc.Exact, s.Tol, 0)
		s.addCurveTrimming(sc, false)
	}
}

// axisRun is how many curves of sbl from the i-th on lie on the axis one
// after another, 0 where the i-th doesn't start such a run; and the
// heights along the axis where the run starts and ends.
func axisRun(sbl *SBezierLoop, i int, pt, axis geom.Vector) (n int, a, b float64) {
	nc := len(sbl.Curves)
	if isOnAxisLine(&sbl.Curves[(i-1+nc)%nc], pt, axis) {
		return 0, 0, 0
	}
	for n < nc && isOnAxisLine(&sbl.Curves[(i+n)%nc], pt, axis) {
		n++
	}
	if n == 0 {
		return 0, 0, 0
	}
	height := func(p geom.Vector) float64 { return p.Minus(pt).Dot(axis) }
	return n, height(sbl.Curves[i].Start()), height(sbl.Curves[(i+n-1)%nc].Finish())
}
