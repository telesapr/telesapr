package srf

import (
	"math"
	"testing"
)

// TestWrapSymmetric: every number ends within half a period either side
// of 0, the upper end kept, a huge one in no time, and what has no place
// there is NaN.
func TestWrapSymmetric(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ v, want float64 }{
		{0, 0}, {180, 180}, {-180, 180}, {181, -179}, {540, 180}, {-540, 180},
		{360*1000 + 90, 90}, {360*1000 + 180, 180}, {-360*1000 - 180, 180}, {-360*1001 - 180, 180},
	} {
		if got := WrapSymmetric(c.v, 360); got != c.want {
			t.Errorf("%g wraps to %g, want %g", c.v, got, c.want)
		}
	}
	if got := WrapSymmetric(1e300, 360); math.Abs(got) > 180 {
		t.Errorf("1e300 wraps to %g", got)
	}
	for _, v := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		if got := WrapSymmetric(v, 360); !math.IsNaN(got) {
			t.Errorf("%g wraps to %g", v, got)
		}
	}
}
