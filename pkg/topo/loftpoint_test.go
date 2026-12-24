package topo_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A cone over any outline holds a third of its base times its height,
// wherever the tip is, and is sound at every tolerance.
func TestPointedLoft(t *testing.T) {
	t.Parallel()
	halfMoon := []srf.SBezier{circle(8, 0, 0)[0], srf.SBezierFrom2(v(0, 8, 0), v(3, 3, 0)), srf.SBezierFrom2(v(3, 3, 0), v(8, 0, 0))}
	wavy := []srf.SBezier{
		srf.SBezierFrom4(v(0, 0, 0), v(5, -6, 0), v(9, 6, 0), v(14, 0, 0)),
		srf.SBezierFrom4(v(14, 0, 0), v(18, 9, 0), v(6, 8, 0), v(0, 0, 0)),
	}
	for name, loop := range map[string][]srf.SBezier{
		"square": square(10, 0), "circle": circle(5, 0, 0), "half moon": halfMoon, "wavy": wavy,
	} {
		// The area, by the fan of a fine polygon.
		area := 0.0
		for _, sb := range loop {
			for k := range 2000 {
				p, q := sb.PointAt(float64(k)/2000), sb.PointAt(float64(k+1)/2000)
				area += (p.X*q.Y - q.X*p.Y) / 2
			}
		}
		area = math.Abs(area)
		for _, tip := range []geom.Vector{v(0, 0, 12), v(0, 0, -7), v(30, 5, 9)} {
			for _, chord := range []float64{0.05, 0.005, 0.0005} {
				sh, err := topo.MakePointedLoft(loop, tip, core.NewRGBA(100, 100, 100, 255), 1<<30, srf.Tol(chord, 1000))
				if err != nil {
					t.Fatalf("%s to %v: %v", name, tip, err)
				}
				var m srf.SMesh
				sh.TriangulateInto(&m)
				r := check.Solid(sh, &m)
				if !r.Sound() {
					t.Errorf("%s to %v at %g: %s", name, tip, chord, r.String())
					continue
				}
				if want := area * math.Abs(tip.Z) / 3; math.Abs(r.Volume-want) > 0.6*chord*want+1e-5*want+chord*40 {
					t.Errorf("%s to %v at %g: volume %g, want %g", name, tip, chord, r.Volume, want)
				}
				if tp, _ := topo.Build(sh); len(tp.Faces) != len(loop)+1 || tp.Euler() != 2 {
					t.Errorf("%s to %v: %d faces, Euler %d", name, tip, len(tp.Faces), tp.Euler())
				}
			}
		}
	}
	for name, tip := range map[string]geom.Vector{"inside": v(1, 1, 0), "beside": v(40, 0, 0)} {
		if _, err := topo.MakePointedLoft(square(10, 0), tip, core.RGBA{}, 0, srf.Tolerance{}); err == nil {
			t.Errorf("a tip in the profile's plane, %s: no error", name)
		}
	}
}
