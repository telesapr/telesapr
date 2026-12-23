package sketch

import (
	"math"
	"slices"
	"testing"
)

// Three level starts leave three planes 30° apart as far from the joins
// as each other, and rounding, which differs between processors, must
// not pick among them: a Screw mate puts a part by where its ridges
// start.
func TestStartsClearOfJoinsTied(t *testing.T) {
	t.Parallel()
	for _, sweep := range []float64{0.7, 5.8, 8.4, 23.1} {
		var angles []float64
		for i := range 3 {
			turn := float64(i) * 2 * math.Pi / 3
			angles = append(angles, turn, turn+sweep)
		}
		want := startsClearOfJoins(angles)
		if want[0] >= math.Pi/6 {
			t.Errorf("swept %g: the first plane is at %g, not the first of the three", sweep, want[0])
		}
		for i := range angles {
			for _, off := range []float64{-1e-14, 1e-14} {
				moved := slices.Clone(angles)
				moved[i] += off
				if got := startsClearOfJoins(moved); !slices.Equal(got, want) {
					t.Errorf("swept %g, angle %d off by %g: planes %v, want %v", sweep, i, off, got, want)
				}
			}
		}
	}
}
