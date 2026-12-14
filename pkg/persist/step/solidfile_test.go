package step

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// tetrahedron is one of triangles, of volume 36, its corner at p.
func tetrahedron(p geom.Vector) *Shape {
	a, b, c := p.Plus(geom.Vector{X: 6}), p.Plus(geom.Vector{Y: 6}), p.Plus(geom.Vector{Z: 6})
	return &Shape{Kind: "TESSELLATED_SOLID", Name: "wedge", Tris: [][3]geom.Vector{{p, b, a}, {p, a, c}, {p, c, b}, {a, b, c}}}
}

// TestSolidInPart reads models as solids of which one shape can't be:
// it goes in as its triangles and is named, the others keep their faces,
// and the whole takes part in a Boolean. One that does not close, or
// with no exact shape beside it, leaves the file to the mesh.
func TestSolidInPart(t *testing.T) {
	t.Parallel()
	const r, h, tol = 3.5, 2, 0.002
	sector := slantedSector(t, r, h, 0.1, 0.6)
	model := func(shapes ...*Shape) *Model {
		m := &Model{Shapes: shapes}
		for i := range shapes {
			m.Placements = append(m.Placements, Placement{Shape: i, T: Identity()})
		}
		return m
	}
	wedge := tetrahedron(geom.Vector{X: 20})
	// Placed twice, the wedge is named once.
	m := model(wedge, sector)
	again := Identity()
	again.T = geom.Vector{X: 20}
	m.Placements = append(m.Placements, Placement{Shape: 0, T: again})
	s, err := m.Solid(fineMesh(tol))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Flat) != 1 || s.Flat[0].Name != `"wedge"` || s.Flat[0].Shape != 0 || s.Flat[0].Triangles != 4 || s.Flat[0].Err == nil {
		t.Errorf("flat %+v", s.Flat)
	}
	if s.Faces != 7 || s.Exact != 5 {
		t.Errorf("%d of %d faces exact, want 5 of 7", s.Exact, s.Faces)
	}
	want := math.Pi*r*r*h/4 + 2*36
	if rep := solidReport(s.Shell); !rep.Sound() || rep.Faces != 5+2*4 || math.Abs(rep.Volume-want) > 30*tol {
		t.Errorf("%s, want 13 faces and volume %.6g", rep.String(), want)
	}
	// Both wedges' tips cut off at half their height, above the sector.
	tool, cut := srf.SShell{Tol: fineMesh(tol)}, srf.SShell{Tol: fineMesh(tol)}
	tool.MakePrism([]geom.Vector{{X: -9, Y: -9, Z: 3}, {X: 59, Y: -9, Z: 3}, {X: 59, Y: 9, Z: 3}, {X: -9, Y: 9, Z: 3}},
		geom.Vector{}, geom.Vector{Z: 9}, DefaultColor)
	cut.MakeFromDifferenceOf(s.Shell, &tool)
	want -= 2 * 36.0 / 8
	if rep := solidReport(&cut); !rep.Sound() || math.Abs(rep.Volume-want) > 30*tol {
		t.Errorf("cut: %s, want volume %.6g", rep.String(), want)
	}

	if _, err := model(wedge).Solid(fineMesh(tol)); err == nil {
		t.Error("triangles alone read as a solid")
	}
	open := tetrahedron(geom.Vector{X: 20})
	open.Tris = open.Tris[:3]
	if _, err := model(sector, open).Solid(fineMesh(tol)); err == nil || !strings.Contains(err.Error(), "naked") {
		t.Errorf("a shape that does not close: %v", err)
	}
	openShell := tetrahedron(geom.Vector{X: 20})
	openShell.Kind = "TESSELLATED_SHELL"
	if _, err := model(sector, openShell).Solid(fineMesh(tol)); err == nil {
		t.Error("an open shell read as a solid")
	}
}
