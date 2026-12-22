package sketch_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// flushBlocks is a row of blocks 10 by 10 side by side along x, united,
// with ends at cuts: one block where cuts are two.
func flushBlocks(d *api.Doc, cuts ...float64) api.Group {
	var g api.Group
	for i := 0; i+1 < len(cuts); i++ {
		if i > 0 {
			d.Features.SketchIn(d.Workplane("XY"), "")
		}
		d.Sketch.Rect(api.V(cuts[i], 0, 0), api.V(cuts[i+1], 10, 0))
		g = d.Features.Extrude(10, "")
	}
	return g
}

// topEdges are the edges round the top of a flushBlocks, or the one
// along its front.
func topEdges(g api.Group, front bool) []api.SolidEdge {
	var out []api.SolidEdge
	for _, e := range g.Solid().Edges() {
		a, b := e.Ends()
		if math.Abs(a.Z-10) < 1e-6 && math.Abs(b.Z-10) < 1e-6 && (!front || math.Abs(a.Y)+math.Abs(b.Y) < 1e-6) {
			out = append(out, e)
		}
	}
	return out
}

// An edge that comes in pieces, as the ones two flush blocks united
// share, is chamfered and rounded from end to end as the one block's
// is, also where a piece is shorter than the distance. Only the first
// piece was cut, and twice the distance past it, with nothing said.
func TestChamferEdgeInPieces(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			{Name: "cuts", Values: []any{
				[]float64{0, 10, 40}, []float64{0, 10, 20}, []float64{0, 10, 15},
				[]float64{0, 1, 39, 40}, []float64{0, 10, 20, 40},
			}},
			{Name: "kind", Values: []any{"chamfer", "two", "fillet"}},
			{Name: "edges", Values: []any{"front", "top"}},
			sweep.Floats("size", 1, 2),
		},
		MaxFailRate: 0,
	}.Run(func(p sweep.Point) error {
		cuts, _ := p.Value("cuts").([]float64)
		kind, edges := p.String("kind"), p.String("edges")
		size := p.Float("size")
		took := func(cuts ...float64) (float64, error) {
			d := api.New()
			g := flushBlocks(d, cuts...)
			es := topEdges(g, edges == "front")
			before := g.Analyze().Check().Volume
			var c api.Group
			if kind == "fillet" {
				c = d.Features.FilletSolid(es, size, "")
			} else {
				c = d.Features.ChamferSolid(es, size, "")
				if kind == "two" {
					c.AsChamfer().SetSecondDistance(size / 2)
				}
			}
			r := c.Analyze().Check()
			if c.Problem() != "" || !r.Sound() {
				return 0, fmt.Errorf("%q, %s", c.Problem(), r.String())
			}
			return before - r.Volume, nil
		}
		got, err := took(cuts...)
		if err != nil {
			return err
		}
		l := cuts[len(cuts)-1]
		var want float64
		switch {
		case kind == "chamfer" && edges == "front":
			want = size * size / 2 * l
		case kind == "two" && edges == "front":
			want = size * size / 4 * l
		case kind == "chamfer":
			want = size*size*(l+10) - 4*size*size*size/3
		case kind == "two":
			// Which face is an edge's first goes by the faces'
			// identities, which the blocks have more of: sound is enough,
			// between the two ways round at the corners.
			want = size * size / 2 * (l + 10)
			if got >= want || got < want-4*size*size*size/3 {
				return fmt.Errorf("took %g of at most %g", got, want)
			}
			return nil
		default:
			if want, err = took(0, l); err != nil {
				return err
			}
		}
		if math.Abs(got-want) > 1e-6*want {
			return fmt.Errorf("took %g, want %g", got, want)
		}
		return nil
	}).Require(t)
}

// A line along one of the pieces, as each block's own lines are, or
// along all of the edge picks the whole edge.
func TestChamferLineOnEdgeInPieces(t *testing.T) {
	t.Parallel()
	for _, ends := range [][2]float64{{0, 10}, {10, 40}, {40, 0}} {
		d := api.New()
		g := flushBlocks(d, 0, 10, 40)
		d.Features.Sketch3D("")
		l := d.Sketch.Line(api.V(ends[0], 0, 10), api.V(ends[1], 0, 10))
		c := d.Features.Chamfer([]api.Entity{l}, 2, "")
		r := c.Analyze().Check()
		if took := g.Analyze().Check().Volume - r.Volume; c.Problem() != "" || !r.Sound() || math.Abs(took-80) > 1e-6 {
			t.Errorf("a line from %g to %g: %q, %s, took %g, want 80", ends[0], ends[1], c.Problem(), r.String(), took)
		}
	}
}

// Where the edit of the faces can't make the chamfer, here of a line
// along part of another edge too, the wedge cuts all the pieces too.
func TestChamferWedgeOnEdgeInPieces(t *testing.T) {
	t.Parallel()
	took := func(join float64) float64 {
		d := api.New()
		d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(join, 0, 0), api.V(join, 10, 0), api.V(0, 10, 0))
		g := d.Features.Extrude(10, "")
		if join < 40 {
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(api.V(join, 0, 0), api.V(40, 10, 0))
			g = d.Features.Extrude(10, "")
		}
		d.Features.Sketch3D("")
		part := d.Sketch.Line(api.V(15, 10, 0), api.V(25, 10, 0))
		c := d.Features.Chamfer([]api.Entity{part}, 2, "")
		c.AsChamfer().SetEdges([]api.Entity{part}, topEdges(g, true)[:1])
		r := c.Analyze().Check()
		if c.Problem() != "" || !r.Sound() {
			t.Fatalf("joined at %g: %q, %s", join, c.Problem(), r.String())
		}
		return g.Analyze().Check().Volume - r.Volume
	}
	one := took(40)
	if want := 0.5 * 4 * (40 + 10); math.Abs(one-want) > 1e-6 {
		t.Fatalf("one block's wedges took %g, want %g", one, want)
	}
	for _, join := range []float64{10, 30} {
		if got := took(join); math.Abs(got-one) > 1e-4*one {
			t.Errorf("joined at %g the wedge took %g, want %g", join, got, one)
		}
	}
}
