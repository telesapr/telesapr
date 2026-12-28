package topo_test

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A little way from an edge's middle along a side's Into lies that side's
// face, and as far the other way it doesn't: at straight and round edges,
// that stick out and that go in.
func TestEdgeSides(t *testing.T) {
	t.Parallel()
	tol := srf.DefaultTolerance
	for name, sh := range map[string]*srf.SShell{
		"box":      box(tol),
		"cylinder": cylinder(10, 20, tol),
		"hole":     plateWithHole(5, 10, tol),
		"pocket":   pocketed(tol),
		"boss":     bossOnPlate(5, 10, tol),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tp, err := topo.Build(sh)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range tp.SolidEdges() {
				mid, sides, ok := tp.EdgeSides(e)
				if !ok {
					t.Errorf("edge %d has no sides", e)
					continue
				}
				fs := tp.EdgeFaces(e)
				for i, s := range sides {
					const step = 0.05
					if d := toFace(tp, fs[i], mid.Plus(s.Into.ScaledBy(step))); d > 0.01 {
						t.Errorf("edge %d: into face %d is %g off it", e, fs[i], d)
					}
					if d := toFace(tp, fs[i], mid.Minus(s.Into.ScaledBy(step))); d < 0.01 {
						t.Errorf("edge %d: away from face %d is on it", e, fs[i])
					}
				}
			}
		})
	}
}

// toFace is how far p is from the nearest face, or far when that is not
// want.
func toFace(tp *topo.Topology, want int, p geom.Vector) float64 {
	f, d := tp.FaceAt(p)
	if f != want {
		return 1
	}
	return d
}
