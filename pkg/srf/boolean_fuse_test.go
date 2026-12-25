package srf

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// TestFuseVerticesChained fuses three vertices in a row, each within
// LengthEps of the next and the outer two not of each other: all three come
// out as one point. Left as near enough to the middle one, the outer two were
// one point for the mesh and two for the topology, by the order they were
// asked about in, and a cut bar's face had a loop that didn't close.
func TestFuseVerticesChained(t *testing.T) {
	t.Parallel()
	at := geom.Vector{X: 17.510995728, Y: 6.593361812, Z: 9.927956302}
	s := &SShell{Tol: Tol(0.05, 200)}
	for i, off := range []float64{0, 0.8e-6, -0.8e-6} {
		p := at.Plus(geom.Vector{Y: off})
		q := geom.Vector{X: float64(10 * i)}
		s.addCurveAs(SCurve{Points: []SCurvePt{{Vertex: true, P: p}, {Vertex: true, P: q}}}, core.HSCurve{V: uint32(i + 1)})
	}
	s.fuseVertices(&SShell{}, &SShell{})
	for i := range s.Curve {
		if p := s.Curve[i].Points[0].P; !p.EqualsTol(at, fuseSame) {
			t.Errorf("curve %d starts %.2g from where the first does", i, p.Minus(at).Magnitude())
		}
	}
}
