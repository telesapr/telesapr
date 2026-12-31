package sketch

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// The order type (flip.go) says when a corner turned over, but not when
// the whole figure turned half round, which turns no corner; and a corner
// put back by a reflection is put back wherever the solve had thrown it.
// Both come of one Newton step, near where the equations lose a freedom:
// an arc of radius 25 across a line of 50 has its centre on the line at
// every solution, and a drag of its end by a few millimetres turned the
// figure over or round in most directions. What a drag asks for is the
// solution near the one before. So a step of a drag that fails, turns
// something over, or moves the sketch far more than the point was moved,
// is solved again with damped steps (solver.System.Damped), and the
// nearer of the two solutions is kept; where neither will do, the step is
// taken in quarters.

// farRatio is how many times as far as the dragged point any param may
// move before the solve is taken as thrown off. A lever dragged by its
// short end passes it too, and is then solved twice, to one solution.
const farRatio = 3

// nearerRatio is how much nearer the damped solve's solution has to be
// for it to be kept in place of one that turned nothing over: solutions
// that are one, but for where along its freedom the sketch rests, are
// left as Newton found them.
const nearerRatio = 0.5

// quarters is how many parts a drag's step is cut into where neither
// solve of the whole of it will do. The steps are cut by the size of all
// the sketch and its origin (blockSize), which says nothing of a small
// figure in a large sketch or far from the origin.
const quarters = 4

// startFrom notes, for keepNear, that the solve to come starts where the
// sketch is now, the solution before it being from.
func (f *following) startFrom(sk *Sketch, from []float64) {
	if f.drag {
		f.from, f.guess = from, sk.paramValues(f.params)
	}
}

// keepNear checks the solve of a drag's step just made, which ended how,
// against the solution before it, and solves it again by solve with
// damped steps where it was thrown off. Where neither solves, the sketch
// is left at the solution before, if it was one: the point then stays
// behind the mouse, and the next move starts from a sketch that holds. It
// returns how the solve kept ended, which is the last one solve made.
func (f *following) keepNear(sk *Sketch, how core.SolveResult, solve func() core.SolveResult) core.SolveResult {
	if !f.drag {
		return how
	}
	first := sk.paramValues(f.params)
	far := farthest(f.from, first)
	turned := f.turnsOver(sk)
	if solvedOkay(how) && !turned && far <= farRatio*farthest(f.from, f.guess) {
		return how
	}
	sk.FollowedNear++
	sk.setParamValues(f.params, f.guess)
	again := sk.solveDamped(solve)
	if over := f.turnsOver(sk); solvedOkay(again) {
		near := farthest(f.from, sk.paramValues(f.params))
		if !over && (!solvedOkay(how) || turned || near < nearerRatio*far) {
			return again
		}
	}
	if !solvedOkay(how) || turned {
		if again = f.inQuarters(sk, solve); solvedOkay(again) {
			return again
		}
	}
	if !solvedOkay(how) {
		sk.setParamValues(f.params, f.from)
		if back := solve(); solvedOkay(back) {
			return back
		}
	}
	// Solved again, so that what is reported is of the solution kept.
	sk.setParamValues(f.params, first)
	return solve()
}

// inQuarters takes the sketch from the solution before to where the drag
// puts its points in equal parts, each solved by solve with damped steps
// from the one before. It ends at the first that fails or turns the
// sketch over, and says so by a result that is not solved.
func (f *following) inQuarters(sk *Sketch, solve func() core.SolveResult) core.SolveResult {
	at := slices.Clone(f.from)
	how := core.SolveDidntConverge
	for q := 1; q <= quarters; q++ {
		// Only the params of the points dragged differ.
		for i, from := range f.from {
			if to := f.guess[i]; to != from {
				at[i] = from + (to-from)*float64(q)/quarters
			}
		}
		sk.setParamValues(f.params, at)
		if how = sk.solveDamped(solve); !solvedOkay(how) {
			return how
		}
		if f.turnsOver(sk) {
			return core.SolveDidntConverge
		}
		at = sk.paramValues(f.params)
	}
	return how
}

// solveDamped is solve with damped steps.
func (sk *Sketch) solveDamped(solve func() core.SolveResult) core.SolveResult {
	sk.damped = true
	defer func() { sk.damped = false }()
	return solve()
}

// turnsOver reports whether the sketch is turned over from the last
// orientation.
func (f *following) turnsOver(sk *Sketch) bool {
	corners, arcs := turnedOver(f.last, f.shape.orientation(sk))
	return len(corners) > 0 || len(arcs) > 0
}

// farthest is the most any param differs by between a and b.
func farthest(a, b []float64) float64 {
	var d float64
	for i := range a {
		d = max(d, math.Abs(a[i]-b[i]))
	}
	return d
}
