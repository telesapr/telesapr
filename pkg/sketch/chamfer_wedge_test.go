package sketch_test

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// tookBy is what the chamfer c took from the solid of g, which it must
// have made soundly.
func tookBy(t *testing.T, c, g api.Group, what string) float64 {
	t.Helper()
	return g.Analyze().Check().Volume - sound(t, c, what)
}

// A line along part of an edge is chamfered as far as it goes: the cut
// stops square at an end within the edge.
func TestChamferPartOfAnEdge(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		a, b float64
		d2   float64
	}{
		{"from an end", 0, 10, 0}, {"to an end", 25, 40, 0}, {"inside", 12, 20, 0},
		{"the other way", 20, 12, 0}, {"shorter than the cut", 12, 13, 0}, {"two distances", 12, 20, 3},
	} {
		for _, mesh := range []bool{false, true} {
			if mesh && c.d2 != 0 {
				continue // a triangle mesh has no faces to tell the distances by
			}
			d := api.New()
			g := block(d, 0, 0, 40, 20, 10)
			g.SetForceToMesh(mesh)
			d.Features.Sketch3D("")
			l := d.Sketch.Line(api.V(c.a, 0, 10), api.V(c.b, 0, 10))
			ch := d.Features.Chamfer([]api.Entity{l}, 2, "")
			d2 := 2.0
			if c.d2 != 0 {
				d2 = c.d2
				ch.AsChamfer().SetSecondDistance(d2)
			}
			want := 0.5 * 2 * d2 * math.Abs(c.b-c.a)
			if got := tookBy(t, ch, g, c.name); math.Abs(got-want) > 1e-6 {
				t.Errorf("%s (mesh %v): took %g, want %g", c.name, mesh, got, want)
			}
		}
	}
}

// Two lines end to end along part of an edge are cut as one.
func TestChamferPartsOfAnEdge(t *testing.T) {
	t.Parallel()
	d := api.New()
	g := block(d, 0, 0, 40, 20, 10)
	d.Features.Sketch3D("")
	l := []api.Entity{
		d.Sketch.Line(api.V(5, 0, 10), api.V(15, 0, 10)),
		d.Sketch.Line(api.V(15, 0, 10), api.V(22, 0, 10)),
	}
	if got := tookBy(t, d.Features.Chamfer(l, 2, ""), g, "two lines"); math.Abs(got-34) > 1e-6 {
		t.Errorf("took %g, want 34", got)
	}
}

// On a triangle mesh, which only wedges cut, an edge that runs into a
// wall is cut up to it and the wall is left whole, and so is an inside
// corner's leg; two edges that meet at an inside corner are refused,
// where each would stop short of the other.
func TestChamferWedgeStopsAtTheSolid(t *testing.T) {
	t.Parallel()
	d := api.New()
	low := block(d, 0, 0, 20, 10, 10)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(20, 0, 0), api.V(30, 10, 0))
	g := d.Features.Extrude(20, "")
	low.SetForceToMesh(true)
	d.Features.Sketch3D("")
	l := d.Sketch.Line(api.V(0, 0, 10), api.V(20, 0, 10))
	if got := tookBy(t, d.Features.Chamfer([]api.Entity{l}, 2, ""), g, "to a wall"); math.Abs(got-40) > 1e-6 {
		t.Errorf("to a wall: took %g, want 40", got)
	}

	d = api.New()
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(40, 0, 0), api.V(40, 10, 0), api.V(10, 10, 0), api.V(10, 30, 0), api.V(0, 30, 0))
	g = d.Features.Extrude(10, "")
	g.SetForceToMesh(true)
	d.Features.Sketch3D("")
	along := d.Sketch.Line(api.V(40, 10, 10), api.V(10, 10, 10))
	up := d.Sketch.Line(api.V(10, 10, 10), api.V(10, 30, 10))
	refusedWith(t, "can't make", func() { d.Features.Chamfer([]api.Entity{along, up}, 2, "") })
	if got := tookBy(t, d.Features.Chamfer([]api.Entity{along}, 2, ""), g, "to an inside corner"); math.Abs(got-60) > 1e-6 {
		t.Errorf("to an inside corner: took %g, want 60", got)
	}
}

// A chamfer goes on round the rounded corners of a block's top. One as
// wide as their radius or wider can't, and says why: a wedge would cut
// the picked side alone, across the corners.
func TestChamferWiderThanRoundedCorner(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Edit.SetChordTolerance(0.005)
	for _, s := range d.Sketch.Rect(api.V(0, 0, 0), api.V(30, 20, 0)) {
		d.Sketch.TangentArc(s.Start(), 2, true)
	}
	g := d.Features.Extrude(10, "")
	l := lineAlong(t, g, api.V(2, 0, 10), api.V(28, 0, 10))
	for _, size := range []float64{2, 3} {
		refusedWith(t, "smaller than the corner's radius", func() { d.Features.Chamfer([]api.Entity{l}, size, "") })
	}
	c := d.Features.Chamfer([]api.Entity{l}, 1, "")
	made := tookBy(t, c, g, "at 1")
	// All the way round: the straight sides and the corners' cones.
	if want := 0.5*(2*26+2*16) + math.Pi*(2-1.0/3); math.Abs(made-want) > 0.01*want {
		t.Errorf("at 1: took %g, want %g", made, want)
	}
	c.AsChamfer().SetDistance(3)
	if p := c.Problem(); !strings.Contains(p, "smaller than the corner's radius") {
		t.Errorf("made 3 wide after all: problem %q", p)
	}
	if got := g.Analyze().Check().Volume - c.Analyze().Check().Volume; math.Abs(got) > 1e-9 {
		t.Errorf("refused, it took %g", got)
	}
}

// A line drawn before the corner at its end was rounded runs on past the
// edge that is left. The chamfer is that edge's, on round the corner and
// along the side past it, and one too wide for the corner is refused.
func TestChamferLinePastRoundedCorner(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := block(d, 0, 0, 20, 10, 10)
	back := lineAlong(t, b, api.V(0, 10, 0), api.V(20, 10, 0))
	left := lineAlong(t, b, api.V(0, 0, 0), api.V(0, 10, 0))
	f := d.Features.Fillet([]api.Entity{back}, 0.5, "")
	for _, size := range []float64{0.5, 1} {
		refusedWith(t, "smaller than the corner's radius", func() { d.Features.Chamfer([]api.Entity{left}, size, "") })
	}
	c := d.Features.Chamfer([]api.Entity{left}, 0.3, "")
	name := f.Solid().EdgeAt(api.V(0, 5, 0))
	got := tookBy(t, c, f, "at 0.3")
	d.Activate(f)
	if want := tookBy(t, d.Features.ChamferSolid([]api.SolidEdge{name}, 0.3, ""), f, "of the edge"); math.Abs(got-want) > 1e-9 || want < 0.5*0.09*18 {
		t.Errorf("at 0.3: took %g, the edge itself %g", got, want)
	}
}
