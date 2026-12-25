package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestMarchKeepsSeedPastNarrowSlot checks that a march ending at a seed
// leaves a seed further along for a later curve, though it lies nearer
// than twice the chord tolerance: the two sides of a slot 0.043 mm wide,
// cut through the pen cap at a chord tolerance of 0.05 mm, gave seeds
// that near, and a march from just outside the slot to its near side
// took the far side's seed with it, so the curve across the slot's end
// was never marched and the Boolean failed.
func TestMarchKeepsSeedPastNarrowSlot(t *testing.T) {
	t.Parallel()
	// Two planes meeting along the x axis: z = 0 and y = 0.
	s := FromPlane(geom.Vector{X: -1, Y: -1}, geom.Vector{X: 2}, geom.Vector{Y: 2})
	b := FromPlane(geom.Vector{X: -1, Z: -1}, geom.Vector{X: 2}, geom.Vector{Z: 2})
	for _, tc := range []struct {
		chord float64
		far   float64 // where the far seed lies along -x
	}{
		{0.05, 0.046},
		{0.02, 0.046},
		{0.1, 0.15},
	} {
		s.Tol, b.Tol = Tol(tc.chord, 20), Tol(tc.chord, 20)
		near := geom.Vector{X: -0.0033}
		far := geom.Vector{X: -tc.far}
		seeds := []SPoint{{P: far}, {P: near}}
		// startv points along +x, so the march goes along -x.
		pts, reached := s.marchFrom(&b, geom.Vector{}, geom.Vector{X: 1}, seeds, nil, false)
		if !reached || !pts[len(pts)-1].P.Equals(near) {
			t.Fatalf("chord %g: march ended at %v (reached %v), want the near seed", tc.chord, pts[len(pts)-1].P, reached)
		}
		if seeds[1].Tag != 1 {
			t.Errorf("chord %g: the near seed, where the march ended, isn't tagged", tc.chord)
		}
		if seeds[0].Tag != 0 {
			t.Errorf("chord %g: the seed %g mm further on was taken with the near one", tc.chord, tc.far-0.0033)
		}
	}
}

// TestMarchTakesSeedFoundTwice checks that a seed a hair from the one a
// march ends at, the same crossing found from both patches' edges, is
// taken with it, as are seeds about a march that went nowhere.
func TestMarchTakesSeedFoundTwice(t *testing.T) {
	t.Parallel()
	start, npc, end := geom.Vector{}, geom.Vector{X: -0.05}, geom.Vector{X: -0.0033}
	if beyondSeed(start, npc, end, end.Plus(geom.Vector{X: -4e-4}), 0.03) {
		t.Errorf("a seed 4e-4 mm past the end, at a chord tolerance of 0.03 mm, is taken for another crossing")
	}
	if !beyondSeed(start, npc, end, geom.Vector{X: -0.046}, 0.05) {
		t.Errorf("a seed 0.043 mm past the end, at a chord tolerance of 0.05 mm, is taken for the same crossing")
	}
	if beyondSeed(start, start, end, geom.Vector{X: -0.15}, 0.1) {
		t.Errorf("a step that went nowhere told a seed beyond the end")
	}
}

// TestMarchToTouch marches the curve two rounds tangent to one plane meet in,
// a bar's corner and a cutter's, between the point where they touch and the
// end of the cutter's. From its far end the march comes to the touch, however
// long its steps are there. From the touch the normals tell nothing of the way
// on: it may fail to arrive, but doesn't take a step to no number for having
// done so, with one chord for the curve (marchStrays).
func TestMarchToTouch(t *testing.T) {
	t.Parallel()
	for _, r := range []float64{4, 2, 5} {
		for _, chord := range []float64{0.2, 0.08, 0.04, 0.02, 0.008} {
			quarter := func(c, from, to geom.Vector) SBezier {
				sb := SBezierFrom3(c.Plus(from), c.Plus(from).Plus(to), c.Plus(to))
				sb.Weight[1] = math.Sqrt2 / 2
				return sb
			}
			bar := quarter(geom.Vector{}, geom.Vector{Y: -5}, geom.Vector{X: 5})
			cut := quarter(geom.Vector{Y: r - 5, Z: r}, geom.Vector{Y: -r}, geom.Vector{Z: -r})
			s := FromExtrusionOf(&bar, geom.Vector{Z: -5}, geom.Vector{Z: 25})
			b := FromExtrusionOf(&cut, geom.Vector{X: -20}, geom.Vector{X: 20})
			s.Tol, b.Tol = Tol(chord, 200), Tol(chord, 200)
			touch := geom.Vector{Y: -5, Z: r}
			end := geom.Vector{X: math.Sqrt(25 - (r-5)*(r-5)), Y: r - 5}

			arrived := false
			for _, back := range []bool{false, true} {
				if pts, ok := s.marchFrom(&b, end, geom.Vector{X: 1}, []SPoint{{P: touch}}, nil, back); ok {
					arrived = true
					if len(pts) < 4 || s.marchStrays(&b, pts) {
						t.Errorf("round %g at %g: the march to the touch strays from the curve, %d points", r, chord, len(pts))
					}
				}
				if pts, ok := s.marchFrom(&b, touch, geom.Vector{X: 1}, []SPoint{{P: end}}, nil, back); ok && s.marchStrays(&b, pts) {
					t.Errorf("round %g at %g: the march from the touch strays from the curve, %d points", r, chord, len(pts))
				}
			}
			if !arrived {
				t.Errorf("round %g at %g: no march came to the touch", r, chord)
			}
			if !s.marchStrays(&b, []SCurvePt{{P: touch}, {P: end}}) {
				t.Errorf("round %g at %g: one chord from end to end isn't told from the curve", r, chord)
			}
		}
	}
}
