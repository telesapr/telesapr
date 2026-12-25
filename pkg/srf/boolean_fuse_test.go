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

// TestSnapToPlanesKeepsRound moves a cutter whose side stands a hair off a
// block's onto it: what is moved is the side's points, by as much as it is
// off. A chord's end on the round the side runs into, 0.1 mm off the side at a coarse tolerance,
// was taken onto the block with it, and the round's end face and the side
// overlapped there.
func TestSnapToPlanesKeepsRound(t *testing.T) {
	t.Parallel()
	tol := Tol(0.6, 20)
	const off = 0.001
	line := func(x0, y0, x1, y1 float64) SBezier {
		return SBezierFrom2(geom.Vector{X: x0, Y: y0}, geom.Vector{X: x1, Y: y1})
	}
	outline := func(curves ...SBezier) *SBezierList { return &SBezierList{Curves: curves} }
	a := extrudedCurves(outline(line(0, 0, 20, 0), line(20, 0, 20, 10), line(20, 10, 0, 10), line(0, 10, 0, 0)),
		geom.Vector{}, geom.Vector{Z: 10}, tol)
	for _, r := range []float64{1, 2, 4} {
		// A side at y = off, and a round from it at x = 10 up to a wall.
		round := SBezierFrom3(geom.Vector{X: 10, Y: off}, geom.Vector{X: 10 + r, Y: off}, geom.Vector{X: 10 + r, Y: off + r})
		round.Weight[1] = 0.7071067811865476
		b := extrudedCurves(outline(line(-5, off, 10, off), round, line(10+r, off+r, 10+r, 20), line(10+r, 20, -5, 20), line(-5, 20, -5, off)),
			geom.Vector{Z: 2}, geom.Vector{Z: 12}, tol)
		moved := snapToPlanes(a, b)
		if moved == b {
			t.Fatalf("round %g: nothing moved", r)
		}
		for i := range b.Curve {
			for k, p := range b.Curve[i].Points {
				q := moved.Curve[i].Points[k].P
				want := p.P
				if want.Y < off+1e-9 {
					want.Y = 0
				}
				if !q.EqualsTol(want, 1e-9) {
					t.Errorf("round %g: the point %v went to %v", r, p.P, q)
				}
			}
		}
	}
}
