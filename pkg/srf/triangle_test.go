package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestTriangleContainsPointNearItsSides asks of triangles down to a
// thousandth of a millimetre across, turned every way, whether they contain
// a point beside a side: within LengthEps, whatever the triangle's size. A
// mesh Boolean asks it to tell whether a piece lies on a face of the other
// mesh, and a triangle that small claimed all within a thousandth.
func TestTriangleContainsPointNearItsSides(t *testing.T) {
	t.Parallel()
	for _, size := range []float64{1e-3, 1e-2, 0.1, 1, 10, 1000} {
		for turn := 0.1; turn < 6; turn += 0.7 {
			u := geom.Vector{X: math.Cos(turn), Y: math.Sin(turn) * 0.6, Z: math.Sin(turn) * 0.8}
			v := geom.Vector{X: -math.Sin(turn), Y: math.Cos(turn) * 0.6, Z: math.Cos(turn) * 0.8}
			at := func(x, y float64) geom.Vector { return u.ScaledBy(x).Plus(v.ScaledBy(y)) }
			tr := STriangle{A: at(0, 0), B: at(size, 0), C: at(size/3, size)}
			for _, off := range []float64{-size / 10, -5e-7, 5e-7, 2e-6, 5e-6, 1e-4} {
				if got, want := tr.ContainsPoint(at(size/3, -off)), off < geom.LengthEps; got != want {
					t.Errorf("size %g turned %.1f: a point %g outside: %v, want %v", size, turn, off, got, want)
				}
			}
		}
	}
}

// TestNeedleIsNotCrossedPastItsPoint sends an edge past the point of
// slivers a mesh Boolean leaves. The lines of the sides there are within
// LengthEps of each other a good way past the point, and the edge was said
// to cross the triangle.
func TestNeedleIsNotCrossedPastItsPoint(t *testing.T) {
	t.Parallel()
	for _, long := range []float64{0.1, 1, 7} {
		for _, wide := range []float64{5e-6, 1e-5, 1e-4, 1e-2} {
			tr := STriangle{B: geom.Vector{X: long, Y: -wide / 2}, C: geom.Vector{X: long, Y: wide / 2}}
			up := geom.Vector{Z: 1}
			for _, tc := range []struct {
				x, y float64
				want bool
			}{
				{long / 2, 0, true},
				{long / 2, wide/4 + 5e-7, true},
				{long / 2, wide/4 + 2e-6, false},
				{-5e-7, 0, true},
				{-2e-6, 0, false},
				{-1e-4, 0, false},
				{-5e-3, 0, false},
				{long + 5e-7, 0, true},
				{long + 2e-6, 0, false},
			} {
				p := geom.Vector{X: tc.x, Y: tc.y}
				if got := tr.edgeCrossesWithin(up, 0, p.Minus(up), p.Plus(up)); got != tc.want {
					t.Errorf("%g long, %g wide: crossed at %g %g: %v, want %v", long, wide, tc.x, tc.y, got, tc.want)
				}
			}
		}
	}
}
