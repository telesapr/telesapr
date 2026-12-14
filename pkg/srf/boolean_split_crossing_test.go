package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestCrossingOnChord cuts arcs of radius 15 into chords beside a
// cylinder nearer than the chords sag: what a chord's hit on the
// cylinder is refined to is a crossing only where the arc has one.
func TestCrossingOnChord(t *testing.T) {
	t.Parallel()
	x, y := geom.Vector{X: 1}, geom.Vector{Y: 1}
	cyl := extrudedCurves(circleCurves(geom.Vector{}, x, y, 15), geom.Vector{Z: -5}, geom.Vector{Z: 5}, Tol(0.1, 20))
	var side *SSurface
	mid := geom.Vector{X: 15 * math.Sqrt2 / 2, Y: 15 * math.Sqrt2 / 2}
	for i := range cyl.Surface {
		s := &cyl.Surface[i]
		if onSurface(s, mid) && s.DegM+s.DegN == 3 {
			side = s
		}
	}
	if side == nil {
		t.Fatal("no side at 45°")
	}
	// Where a circle of the cylinder's radius whose centre is 0.01 aside
	// meets it: on the line halfway between their centres.
	const off = 0.01
	meets := math.Asin(off/2/15) * 180 / math.Pi
	for _, c := range []struct {
		name string
		// The arc's radius, and how far its centre lies from the axis
		// square to the direction of 45°.
		r, off float64
		// The chord's ends and the hit, in degrees from 45°.
		a, b, hit float64
		want      bool
	}{
		{name: "outside all along", r: 15.004, a: -3, b: 3, hit: -2},
		{name: "outside, past the chord", r: 15.004, a: -3, b: 3, hit: 3.2},
		{name: "crossing, found", r: 15, off: off, a: -2, b: 4, hit: meets, want: true},
		{name: "crossing, refined past the chord", r: 15, off: off, a: -2, b: 4, hit: 5, want: true},
		{name: "crossing the next chord", r: 15, off: off, a: 2, b: 8, hit: meets},
	} {
		dir := func(deg float64) geom.Vector {
			a := math.Pi/4 + deg*math.Pi/180
			return geom.Vector{X: math.Cos(a), Y: math.Sin(a)}
		}
		centre := dir(90).ScaledBy(c.off)
		arc := SCurve{IsExact: true, Exact: circleCurves(centre, x, y, c.r).Curves[0]}
		at := func(deg float64) geom.Vector { return centre.Plus(dir(deg).ScaledBy(c.r)) }
		got, ok := arc.crossingOnChord(side, nil, nil, at(c.a), at(c.b), dir(c.hit).ScaledBy(15))
		if ok != c.want {
			t.Errorf("%s: crosses %v, want %v", c.name, ok, c.want)
		}
		if ok && got.Minus(dir(meets).ScaledBy(15)).Magnitude() > 1e-5 {
			t.Errorf("%s: crosses at %v", c.name, got)
		}
	}
}
