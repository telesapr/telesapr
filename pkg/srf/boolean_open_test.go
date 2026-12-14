package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestTrimsOpen asks of sound solids with edges split this way and that,
// and of the same with a face or a trim taken away, whether their faces
// close.
func TestTrimsOpen(t *testing.T) {
	t.Parallel()
	tol := Tol(0.1, 20)
	block := extrudedBox(geom.Vector{X: -6, Y: -6}, geom.Vector{X: 6, Y: 6, Z: 6}, tol)
	ring := lathedProfile([]geom.Vector{{X: 3, Z: -1}, {X: 5, Z: -1}, {X: 5, Z: 7}, {X: 3, Z: 7}}, tol)
	turned := &SShell{Tol: tol}
	turned.MakeFromTransformationOf(ring, geom.Vector{X: 2, Z: 3}, geom.QuaternionFromAxisAngle(geom.Vector{X: 1}, math.Pi/3), 1)
	solids := map[string]*SShell{"block": block, "ring": ring}
	for name, op := range map[string]SurfaceCombineAs{"union": SurfaceUnion, "difference": SurfaceDiff, "intersection": SurfaceInter} {
		out := &SShell{Tol: tol}
		out.MakeFromBoolean(block, turned, op)
		if out.BooleanFailed || !meshIsSound(out) {
			t.Fatalf("%s: unsound as made", name)
		}
		solids[name] = out
	}
	for name, s := range solids {
		if s.trimsOpen() {
			t.Errorf("%s: open, but it is sound", name)
		}
		for i := range s.Surface {
			trims := s.Surface[i].Trim
			s.Surface[i].Trim = nil
			if len(trims) > 0 && !s.trimsOpen() {
				t.Errorf("%s: closed without face %d", name, i)
			}
			if len(trims) > 1 {
				s.Surface[i].Trim = trims[1:]
				if !s.trimsOpen() {
					t.Errorf("%s: closed without a trim of face %d", name, i)
				}
			}
			s.Surface[i].Trim = trims
		}
	}
}
