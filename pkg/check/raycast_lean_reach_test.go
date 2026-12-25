package check

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestLeanSweepReach: the edges and angles a ray can't meet are left out
// (edgeReach) without a change to the crossings found, for rays along the
// axis, square to it and any other way.
func TestLeanSweepReach(t *testing.T) {
	t.Parallel()
	// A square in a plane that leans to the z axis, 5 from it.
	n := geom.Vector{X: 0.2, Y: 1, Z: 0.3}.WithMagnitude(1)
	u := n.NormalDir(0).WithMagnitude(1)
	v := n.Cross(u)
	at := func(a, b float64) geom.Vector {
		return geom.Vector{X: 5}.Plus(u.ScaledBy(a)).Plus(v.ScaledBy(b))
	}
	ring := []geom.Vector{at(-1, -1), at(1, -1), at(1.2, 1), at(-0.8, 1.1)}
	set := srf.SBezierLoopSet{Normal: n, Point: ring[0]}
	for i := range ring {
		set.Outer.Curves = append(set.Outer.Curves, srf.SBezierFrom2(ring[i], ring[(i+1)%len(ring)]))
	}
	axis := geom.Vector{Z: 1}
	for _, rise := range []float64{-9, 14} {
		culled, ok := newLeanSweep(&set, geom.Vector{}, axis, 0.4, 0.4+5*math.Pi, 1, 1+rise)
		if !ok {
			t.Fatal("no sweep")
		}
		whole := *culled
		whole.reach = slices.Repeat([]edgeReach{{zLo: -1e9, zHi: 1e9, rHi: 1e9}}, len(whole.edges))
		rnd := rand.New(rand.NewPCG(1, 2))
		found := 0
		for i := range 600 {
			q := geom.Vector{X: 14*rnd.Float64() - 7, Y: 14*rnd.Float64() - 7, Z: 24*rnd.Float64() - 12}
			d := [3]geom.Vector{axis, {X: 1}, {X: rnd.NormFloat64(), Y: rnd.NormFloat64(), Z: rnd.NormFloat64()}}[i%3]
			got, want := culled.movedCrossings(q, d, nil), whole.movedCrossings(q, d, nil)
			if !slices.Equal(got, want) {
				t.Fatalf("rise %g, ray %v along %v: crossings %v, want %v", rise, q, d, got, want)
			}
			found += len(want)
		}
		if found < 300 {
			t.Errorf("rise %g: only %d crossings met", rise, found)
		}
	}
}
