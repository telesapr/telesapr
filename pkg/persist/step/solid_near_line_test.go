package step

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// slantedSector is a quarter of a cylinder of radius r standing on z = 0,
// its top the slanted plane z = h + k (x - y). The top's edge on the
// cylinder is an exact B-spline of two pieces that meet at the angle
// knot. Its volume is pi r^2 h / 4: the slant adds as much as it takes.
func slantedSector(t *testing.T, r, h, k, knot float64) *Shape {
	t.Helper()
	top := func(p geom.Vector) geom.Vector { return geom.Vector{X: p.X, Y: p.Y, Z: h + k*(p.X-p.Y)} }
	at := func(rho, a float64) geom.Vector { return geom.Vector{X: rho * math.Cos(a), Y: rho * math.Sin(a)} }
	// Where the tangents at a piece's ends meet: the middle control
	// point of its arc, with the weight of half its turn.
	w0, w1 := math.Cos(knot/2), math.Cos((math.Pi/2-knot)/2)
	pts := []geom.Vector{at(r, 0), at(r/w0, knot/2), at(r, knot), at(r/w1, (knot+math.Pi/2)/2), at(r, math.Pi/2)}
	for i := range pts {
		pts[i] = top(pts[i])
	}
	arc, err := newBsplineCurve(2, []float64{0, 0, 0, 0.5, 0.5, 1, 1, 1}, pts, []float64{1, w0, 1, w1, 1})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := geom.Vector{X: 1}, geom.Vector{Y: 1}, geom.Vector{Z: 1}
	base := frame{x: x, y: y, z: z}
	straight := func(a, b geom.Vector) *Edge {
		return &Edge{Start: a, End: b, Curve: &line{p: a, d: b.Minus(a)}, Sense: true}
	}
	o0, a0, b0 := geom.Vector{}, at(r, 0), at(r, math.Pi/2)
	o1, a1, b1 := top(o0), pts[0], pts[4]
	bottom := &Edge{Start: a0, End: b0, Curve: &ellipse{f: base, a: r, b: r}, Sense: true}
	rim := &Edge{Start: a1, End: b1, Curve: arc, Sense: true}
	oa0, ob0, oa1, ob1 := straight(o0, a0), straight(o0, b0), straight(o1, a1), straight(o1, b1)
	oo, aa, bb := straight(o0, o1), straight(a0, a1), straight(b0, b1)
	face := func(s Surface, es ...OrientedEdge) *Face {
		return &Face{Surf: s, Sense: true, Bounds: []*Bound{{Edges: es}}}
	}
	up := geom.Vector{X: -k, Y: k, Z: 1}.WithMagnitude(1)
	ux := geom.Vector{X: 1, Z: k}.WithMagnitude(1)
	return &Shape{Kind: "MANIFOLD_SOLID_BREP", Faces: []*Face{
		face(&cone{f: base, r: r}, OrientedEdge{bottom, true}, OrientedEdge{bb, true}, OrientedEdge{rim, false}, OrientedEdge{aa, false}),
		face(&plane{frame{o: o1, x: ux, y: up.Cross(ux), z: up}}, OrientedEdge{oa1, true}, OrientedEdge{rim, true}, OrientedEdge{ob1, false}),
		face(&plane{frame{x: y, y: x, z: z.ScaledBy(-1)}}, OrientedEdge{ob0, true}, OrientedEdge{bottom, false}, OrientedEdge{oa0, false}),
		face(&plane{frame{x: x, y: z, z: y.ScaledBy(-1)}}, OrientedEdge{oa0, true}, OrientedEdge{aa, true}, OrientedEdge{oa1, false}, OrientedEdge{oo, false}),
		face(&plane{frame{x: z, y: y, z: x.ScaledBy(-1)}}, OrientedEdge{oo, true}, OrientedEdge{ob1, true}, OrientedEdge{bb, false}, OrientedEdge{ob0, false}),
	}}
}

// TestSolidKnotNearGridLine reads solids whose curved edge crosses a
// line of its cylinder's grid within a few thousandths of a millimetre
// of a knot of its own: the quarter's grid has a line at 45 degrees, half
// a turn from the middle of what its bounds leave. The knot, within the
// cell's reach of the line and not on it, broke the bound's run in two,
// and the cell closed neither half rightly: "the bounds in a cell
// cross", which cost the thread of a fountain pen's section, and the
// whole pen it was in, their faces.
func TestSolidKnotNearGridLine(t *testing.T) {
	t.Parallel()
	const r, h, tol = 3.5, 2, 0.002
	want := math.Pi * r * r * h / 4
	for _, k := range []float64{-0.4, -0.02, 0, 0.02, 0.4} {
		for _, off := range []float64{-5e-3, -1.9e-3, -1.1e-3, -5e-4, -1e-5, 0, 1e-5, 5e-4, 1.1e-3, 1.9e-3, 5e-3} {
			t.Run(fmt.Sprintf("slope %g off %g", k, off), func(t *testing.T) {
				t.Parallel()
				sh, err := buildSolid(slantedSector(t, r, h, k, math.Pi/4+off/r), srf.OriginFor(9, 0), fineMesh(tol))
				if err != nil {
					t.Fatal(err)
				}
				if rep := solidReport(sh); !rep.Sound() || rep.Faces != 5 || math.Abs(rep.Volume-want) > 30*tol {
					t.Errorf("%s, want 5 faces and volume %.6g", rep.String(), want)
				}
			})
		}
	}
}
