package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// fittedStraddleSamples is how many places along each piece of a fitted
// path the profile's motion is looked at; the places are inside the
// piece, so that a corner between pieces, whose mitre turns the profile
// at once, is no motion here (its joint is the corner's to refuse).
const fittedStraddleSamples = 128

// fittedStraddleStep is the step along the path's parameter, a piece
// to one, over which the motion's velocity is taken: a quarter of the
// spacing of the places, so it stays inside the piece.
const fittedStraddleStep = 0.25 / fittedStraddleSamples

// fittedStraddle is a point where the profile, the loop set as drawn at
// the path's start, moves forward through its own plane in one part and
// back in another somewhere along the fitted path, and whether there is
// one: a profile reaching past the centre of the path's curvature, where
// its plane turns faster than that part of it moves on. At each place
// the motion is rigid, so the velocity of the profile's points along
// its plane's normal is linear over the plane, as turnStraddle's is;
// scaled to a length in the plane, it is sought past straddleEps both
// ways over the profile's curves.
func fittedStraddle(sp *topo.SweepPath, sbls *srf.SBezierLoopSet) (geom.Vector, bool) {
	n0 := sbls.Normal.WithMagnitude(1)
	q0 := sbls.Point
	eu := n0.NormalDir(0)
	ev := n0.Cross(eu)
	for piece := range len(sp.Pieces()) {
		for k := range fittedStraddleSamples {
			s := float64(piece) + (float64(k)+0.5)/fittedStraddleSamples
			m := sp.Motion(s)
			back, on := sp.Motion(s-fittedStraddleStep), sp.Motion(s+fittedStraddleStep)
			n := m(q0.Plus(n0)).Minus(m(q0))
			// The velocity along the normal, up to a positive factor.
			g := func(q geom.Vector) float64 { return on(q).Minus(back(q)).Dot(n) }
			g0 := g(q0)
			gu, gv := g(q0.Plus(eu))-g0, g(q0.Plus(ev))-g0
			grad := geom.Vector{X: gu, Y: gv}.Magnitude()
			if grad < 1e-12*max(1, math.Abs(g0)) {
				// Moved along without turning: every point alike.
				continue
			}
			scaled := func(q geom.Vector) float64 { return g(q) / grad }
			hi, okHi := loopSetReaches(sbls, scaled, 1)
			if !okHi {
				continue
			}
			lo, okLo := loopSetReaches(sbls, scaled, -1)
			if !okLo {
				continue
			}
			return m(zeroBetween(scaled, hi, lo)), true
		}
	}
	return geom.Vector{}, false
}

// refuseStraddlingFitted sets the group's problem and reports true where
// one of the profile's loop sets, moved to each path's start by starts,
// straddles along one of the fitted paths.
func (g *Group) refuseStraddlingFitted(prof *srf.SBezierLoopSetSet, paths []*topo.SweepPath, starts []srf.Rigid) bool {
	for k, sp := range paths {
		for i := range prof.Sets {
			set := &prof.Sets[i]
			if starts != nil {
				set = srf.TransformedLoopSet(set, starts[k])
			}
			if at, ok := fittedStraddle(sp, set); ok {
				g.setProblem(&at, "%v: %s", ErrProfileStraddles, fittedStraddleAdvice)
				return true
			}
		}
	}
	return false
}

// fittedStraddleAdvice is what the problem tells the user to do about a
// fitted sweep that straddles.
const fittedStraddleAdvice = "the path bends too tightly for the profile there: bend it more gently, or make the profile smaller"
