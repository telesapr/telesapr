package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestBisectCrossingEnds bisects the crossing of a plane along chords up
// to 1e13 mm long, over which t's last bit is a step of a millimetre: the
// step never came under LengthEps/10, and the loop had no end.
func TestBisectCrossingEnds(t *testing.T) {
	t.Parallel()
	plane := FromPlane(geom.Vector{}, geom.Vector{Y: 1}, geom.Vector{Z: 1})
	const crossing = 2.0 / 3
	for _, span := range []float64{1, 1e6, 2.6e9, 2.5e13} {
		var last float64
		_, ok := plane.bisectCrossing(func(u float64) geom.Vector {
			last = u
			// A millimetre to either side and never on the plane, which
			// would end the search early.
			if u < crossing {
				return geom.Vector{X: -1}
			}
			return geom.Vector{X: 1}
		}, span)
		if !ok {
			t.Errorf("span %g: no crossing found", span)
		}
		if math.Abs(last-crossing) > max(1e-15, geom.LengthEps/span) {
			t.Errorf("span %g: crossing at %v of the chord, want %v", span, last, crossing)
		}
	}
}

// TestMarchStaysNearPatches marches along the line where two flat patches
// meet, with no seed ahead. The chord's error is none there, so each step
// was eight times the last, and the march, 300 steps long, ran to points
// past any size; it ends now within marchReach of its seed.
func TestMarchStaysNearPatches(t *testing.T) {
	t.Parallel()
	a := FromPlane(geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10})
	b := FromPlane(geom.Vector{Y: 5, Z: -5}, geom.Vector{X: 10}, geom.Vector{Z: 10})
	a.Tol, b.Tol = Tol(0.1, 20), Tol(0.1, 20)
	start := geom.Vector{Y: 5}
	for _, back := range []bool{false, true} {
		pts, reached := a.marchFrom(&b, start, geom.Vector{X: 1}, nil, nil, back)
		if reached {
			t.Errorf("back %v: reached a seed, where there is none", back)
		}
		if len(pts) < 2 {
			t.Errorf("back %v: %d points, want the march to leave its seed", back, len(pts))
		}
		for _, p := range pts {
			if d := p.P.Minus(start).Magnitude(); !(d <= marchReach(&a, &b)) {
				t.Fatalf("back %v: a point %g mm from the seed, over %g", back, d, marchReach(&a, &b))
			}
		}
	}
}
