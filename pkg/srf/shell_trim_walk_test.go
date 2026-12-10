package srf

import (
	"fmt"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestTrimRangeOfFollowsTheTrim takes the points of a curve along x
// from 0 to 5 that trims in either direction take, with the finish
// among the curve's points and off them: the points trimRangeOf gives
// are those the edges makeTrimEdgesInto makes run through, from the
// start towards the trim's finish, or on to the curve's end in the
// trim's direction where the finish is not found. A backwards trim
// whose finish is off the curve took the start's other side.
func TestTrimRangeOfFollowsTheTrim(t *testing.T) {
	t.Parallel()
	sc := &SCurve{}
	for i := range 6 {
		sc.Points = append(sc.Points, SCurvePt{P: geom.Vector{X: float64(i)}})
	}
	x := func(v float64) geom.Vector { return geom.Vector{X: v} }
	for _, c := range []struct {
		start, finish float64
		backwards     bool
		want          []float64
	}{
		{1, 3, false, []float64{1, 2, 3}},
		{1, 3.5, false, []float64{1, 2, 3, 4, 5}},
		{3, 1, true, []float64{3, 2, 1}},
		{3, 1.5, true, []float64{3, 2, 1, 0}},
	} {
		t.Run(fmt.Sprintf("%g to %g backwards %v", c.start, c.finish, c.backwards), func(t *testing.T) {
			t.Parallel()
			stb := &STrimBy{StartP: x(c.start), FinishP: x(c.finish), Backwards: c.backwards}
			var got []float64
			for _, cp := range trimRangeOf(sc, stb) {
				got = append(got, cp.P.X)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("trimRangeOf took %v, want %v", got, c.want)
			}
			var sel SEdgeList
			(&SSurface{}).makeTrimEdgesInto(&sel, false, sc, stb, nil)
			var walked []float64
			for i, e := range sel.Edges {
				if i == 0 {
					walked = append(walked, e.A.X)
				}
				walked = append(walked, e.B.X)
			}
			if !slices.Equal(walked, c.want) {
				t.Errorf("makeTrimEdgesInto walked %v, want %v", walked, c.want)
			}
		})
	}
}
