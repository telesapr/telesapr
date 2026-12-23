package sketch_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// pillar adds a block from x0, y0 to x1, y1, h high, to the solid.
func pillar(d *api.Doc, x0, y0, x1, y1, h float64) api.Group {
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(x0, y0, 0), api.V(x1, y1, 0))
	return d.Features.Extrude(h, "")
}

// byWedge chamfers the edge from a to b of g by 2, cut by a wedge: on a
// triangle mesh, or on the faces, which the edit refuses for a line along
// part of another edge, from pa to pb, picked with it. It gives what the
// chamfer took off for the edge.
func byWedge(d *api.Doc, g, first api.Group, mesh bool, a, b, pa, pb api.Vec) (float64, error) {
	first.SetForceToMesh(mesh)
	before := g.Analyze().Check().Volume
	d.Features.Sketch3D("")
	edges := []api.Entity{d.Sketch.Line(a, b)}
	if !mesh {
		edges = append(edges, d.Sketch.Line(pa, pb))
	}
	c := d.Features.Chamfer(edges, 2, "")
	r := c.Analyze().Check()
	if c.Problem() != "" || !r.Sound() {
		return 0, fmt.Errorf("%q, %s", c.Problem(), r.String())
	}
	took := before - r.Volume
	if !mesh {
		took -= 2 * pb.Minus(pa).Magnitude()
	}
	return took, nil
}

// A wedge cuts its edge and nothing of another part of the solid that
// stands near it: past the edge's end, or across a gap from one of the
// faces, taller or not.
func TestChamferWedgeBesideAnotherPart(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			{Name: "where", Values: []any{"end", "side", "corner"}},
			sweep.Floats("gap", 0.01, 0.3, 1, 3, 5),
			sweep.Floats("height", 9, 10, 20),
			{Name: "mesh", Values: []any{false, true}},
		},
		MaxFailRate: 0,
	}.Run(func(p sweep.Point) error {
		gap, h := p.Float("gap"), p.Float("height")
		if p.String("where") == "side" && gap < 0.2 {
			return nil // refused: narrower than what tells the edge's own sides
		}
		mesh, _ := p.Value("mesh").(bool)
		d := api.New()
		first := block(d, 0, 0, 20, 10, 10)
		var g api.Group
		switch p.String("where") {
		case "end":
			g = pillar(d, 20+gap, -5, 30, 10, h)
		case "side":
			g = pillar(d, -5, -10, 25, -gap, h)
		default:
			g = pillar(d, 20+gap, -10, 30, -gap, h)
		}
		took, err := byWedge(d, g, first, mesh, api.V(0, 0, 10), api.V(20, 0, 10), api.V(5, 10, 0), api.V(10, 10, 0))
		if err == nil && math.Abs(took-40) > 1e-6 {
			err = fmt.Errorf("took %g, want 40", took)
		}
		return err
	}).Require(t)
}

// Where the end face leans out from the edge's end, the wedge reaches as
// far as the face does and no farther, whatever stands past it.
func TestChamferWedgeLeaningEnd(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("lean", -6, 3, 10, 60),
			sweep.Floats("gap", 0, 0.5, 2),
			{Name: "mesh", Values: []any{false, true}},
		},
		MaxFailRate: 0,
	}.Run(func(p sweep.Point) error {
		lean, gap := p.Float("lean"), p.Float("gap")
		mesh, _ := p.Value("mesh").(bool)
		// Drawn on the front, the end leans out by lean over the height.
		solid := func(d *api.Doc, pts ...api.Vec) api.Group {
			d.Features.SketchIn(d.Workplane("ZX"), "")
			d.Sketch.Polyline(true, pts...)
			return d.Features.Extrude(10, "")
		}
		d := api.New()
		first := solid(d, api.V(0, 0, 0), api.V(20+lean, 0, 0), api.V(20, 0, 10), api.V(0, 0, 10))
		g := first
		if gap > 0 {
			// Another with its side along the first's end.
			g = solid(d, api.V(20+lean+gap, 0, 0), api.V(100, 0, 0), api.V(100, 0, 15), api.V(20+gap-lean/2, 0, 15))
		}
		y := 0.0
		took, err := byWedge(d, g, first, mesh, api.V(0, y, 10), api.V(20, y, 10), api.V(5, y+10, 0), api.V(10, y+10, 0))
		// The end's plane over the triangle, whose centroid is a third of
		// the distance down.
		if want := 2 * (20 + lean/10*2/3); err == nil && math.Abs(took-want) > 1e-6 {
			err = fmt.Errorf("took %g, want %g", took, want)
		}
		return err
	}).Require(t)
}

// A curved end is followed, bulging or hollow: the wedge takes the same
// with another part past it as with none, and says so where a hollow end
// and another part are both within its reach.
func TestChamferWedgeCurvedEnd(t *testing.T) {
	t.Parallel()
	for _, mesh := range []bool{false, true} {
		for _, bulge := range []bool{true, false} {
			solid := func(part float64) (*api.Doc, api.Group, api.Group) {
				d := api.New()
				d.Edit.SetChordTolerance(0.01)
				d.Sketch.Polyline(false, api.V(20, 20, 0), api.V(0, 20, 0), api.V(0, 0, 0), api.V(20, 0, 0))
				// The end's circle, of radius 12.5, is 7.5 off the ends' line.
				if bulge {
					d.Sketch.Arc(api.V(12.5, 10, 0), api.V(20, 0, 0), api.V(20, 20, 0))
				} else {
					d.Sketch.Arc(api.V(27.5, 10, 0), api.V(20, 20, 0), api.V(20, 0, 0))
				}
				first := d.Features.Extrude(10, "")
				g := first
				if part > 0 {
					g = pillar(d, part, -5, 40, 25, 15)
				}
				return d, g, first
			}
			took := func(part float64) (float64, error) {
				d, g, first := solid(part)
				return byWedge(d, g, first, mesh, api.V(0, 0, 10), api.V(20, 0, 10), api.V(5, 20, 0), api.V(10, 20, 0))
			}
			// The strip's end is on the circle: x to it over the triangle.
			want := 0.0
			const n = 2000
			for i := range n {
				y := 2 * (float64(i) + 0.5) / n
				x := 12.5 + math.Sqrt(12.5*12.5-(y-10)*(y-10))
				if !bulge {
					x = 40 - x
				}
				want += x * (2 - y) * 2 / n
			}
			parts := []float64{0, 26}
			if bulge {
				parts = []float64{0, 25.5, 28}
			}
			for _, part := range parts {
				got, err := took(part)
				if err != nil || math.Abs(got-want) > 0.02 {
					t.Errorf("mesh %v, bulging %v, a part at %g: took %g, want %g (%v)", mesh, bulge, part, got, want, err)
				}
			}
		}
	}
}

// A wedge ends flush with the end face where a lower step stands against
// it, and is refused where a post stands on the face it would cut.
func TestChamferWedgeTouchingPart(t *testing.T) {
	t.Parallel()
	for _, mesh := range []bool{false, true} {
		d := api.New()
		first := block(d, 0, 0, 20, 10, 10)
		g := pillar(d, 20, 0, 30, 10, 9)
		got, err := byWedge(d, g, first, mesh, api.V(0, 0, 10), api.V(20, 0, 10), api.V(5, 10, 0), api.V(10, 10, 0))
		if err != nil || math.Abs(got-40) > 1e-6 {
			t.Errorf("mesh %v: beside a step it took %g, want 40 (%v)", mesh, got, err)
		}

		d = api.New()
		first = block(d, 0, 0, 20, 10, 10)
		g = pillar(d, 3, 1, 5, 5, 15)
		refusedWith(t, "stands on a face", func() {
			_, _ = byWedge(d, g, first, mesh, api.V(0, 0, 10), api.V(20, 0, 10), api.V(5, 10, 0), api.V(10, 10, 0))
		})
	}
}

// Two edges that meet at a corner are cut to it, with another part close
// by both.
func TestChamferWedgesAtCornerBesidePart(t *testing.T) {
	t.Parallel()
	for _, gap := range []float64{0.3, 1, 50} {
		d := api.New()
		first := block(d, 0, 0, 20, 10, 10)
		pillar(d, 20+gap, -20, 90, 10, 20)
		g := pillar(d, 0, -20, 20+gap, -gap, 20)
		first.SetForceToMesh(true)
		before := g.Analyze().Check().Volume
		d.Features.Sketch3D("")
		c := d.Features.Chamfer([]api.Entity{
			d.Sketch.Line(api.V(0, 0, 10), api.V(20, 0, 10)),
			d.Sketch.Line(api.V(20, 0, 10), api.V(20, 10, 10)),
		}, 2, "")
		// The prisms less the pyramid both take.
		want := 2*20 + 2*10 - 8.0/3
		if got := before - sound(t, c, "a corner"); math.Abs(got-want) > 1e-6 {
			t.Errorf("a gap of %g: took %g, want %g", gap, got, want)
		}
	}
}

// On a triangle mesh an edge that runs on round a rounded corner is
// refused, as on the faces; a prism's flat sides are not taken for one.
func TestChamferMeshRoundedCorner(t *testing.T) {
	t.Parallel()
	for _, r := range []float64{1, 3, 8} {
		for _, tol := range []float64{0.01, 0.1} {
			d := api.New()
			d.Edit.SetChordTolerance(tol)
			for _, s := range d.Sketch.Rect(api.V(0, 0, 0), api.V(30, 20, 0)) {
				d.Sketch.TangentArc(s.Start(), r, true)
			}
			g := d.Features.Extrude(10, "")
			g.SetForceToMesh(true)
			d.Features.Sketch3D("")
			l := d.Sketch.Line(api.V(r, 0, 10), api.V(30-r, 0, 10))
			refusedWith(t, "goes on round a corner", func() { d.Features.Chamfer([]api.Entity{l}, 0.5, "") })
		}
	}
	for _, sides := range []int{3, 6, 24} {
		d := api.New()
		pts := make([]api.Vec, sides)
		for i := range pts {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(sides))
			pts[i] = api.V(20*cos, 20*sin, 0)
		}
		d.Sketch.Polyline(true, pts...)
		g := d.Features.Extrude(10, "")
		g.SetForceToMesh(true)
		d.Features.Sketch3D("")
		up := api.V(0, 0, 10)
		l := d.Sketch.Line(pts[0].Plus(up), pts[1].Plus(up))
		length := pts[1].Minus(pts[0]).Magnitude()
		// The strip widens or narrows along the sides next to it.
		slope := math.Tan(math.Pi*2/float64(sides) - math.Pi/2)
		want := 0.125*length + 2*slope*0.125/3*0.5*-1
		if got := tookBy(t, d.Features.Chamfer([]api.Entity{l}, 0.5, ""), g, "a prism"); math.Abs(got-want) > 1e-6 {
			t.Errorf("%d sides: took %g, want %g", sides, got, want)
		}
	}
}
