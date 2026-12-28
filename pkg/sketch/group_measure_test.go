package sketch_test

import (
	"errors"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/topo"
)

// measured is a model whose last group has a measure.
type measured struct {
	name string
	make func(t *testing.T, d *api.Doc) api.Group
	// to are measures a drag takes it to.
	to []float64
}

// offAxis is a square off the z axis, to be turned about it.
func offAxis(d *api.Doc) (axis api.Entity) {
	axis = d.Sketch.Line(api.V(0, 0, 0), api.V(0, 30, 0))
	axis.SetConstruction(true)
	d.Sketch.Rect(api.V(8, 0, 0), api.V(12, 4, 0))
	return axis
}

// upright is an edge of the block that runs along z.
func upright(t *testing.T, g api.Group) []api.SolidEdge {
	t.Helper()
	for _, e := range g.Solid().Edges() {
		if a, b := e.Ends(); math.Abs(a.Z-b.Z) > 1 {
			return []api.SolidEdge{e}
		}
	}
	t.Fatal("no upright edge")
	return nil
}

var measuredModels = []measured{
	{name: "extrude", to: []float64{25, -7}, make: func(t *testing.T, d *api.Doc) api.Group {
		return block(d, 0, 0, 20, 10, 10)
	}},
	{name: "extrude down", to: []float64{-25, 7}, make: func(t *testing.T, d *api.Doc) api.Group {
		return block(d, 0, 0, 20, 10, -10)
	}},
	{name: "two-sided", to: []float64{25, 4}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := block(d, 0, 0, 20, 10, 10)
		g.SetTwoSided(true)
		return g
	}},
	{name: "held", to: []float64{25, -7}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := block(d, 0, 0, 20, 10, 10)
		g.AsExtrude().SetDepth(12)
		return g
	}},
	{name: "skewed", to: []float64{25, 5}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := block(d, 0, 0, 20, 10, 10)
		g.AsExtrude().SetSkewed(true)
		slideEnd(d, g, 3)
		return g
	}},
	{name: "skewed two-sided", to: []float64{25}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := block(d, 0, 0, 20, 10, 10)
		g.AsExtrude().SetSkewed(true)
		g.SetTwoSided(true)
		slideEnd(d, g, 3)
		return g
	}},
	{name: "revolve", to: []float64{120, -45}, make: func(t *testing.T, d *api.Doc) api.Group {
		return d.Features.Revolve(offAxis(d), 90, "")
	}},
	{name: "revolve two-sided", to: []float64{120}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := d.Features.Revolve(offAxis(d), 90, "")
		g.SetTwoSided(true)
		return g
	}},
	{name: "helix", to: []float64{500, 200}, make: func(t *testing.T, d *api.Doc) api.Group {
		return d.Features.Helix(offAxis(d), 400, 9, "")
	}},
	{name: "fillet", to: []float64{4, 0.5}, make: func(t *testing.T, d *api.Doc) api.Group {
		return d.Features.FilletSolid(upright(t, block(d, 0, 0, 20, 10, 10)), 2, "")
	}},
	{name: "chamfer", to: []float64{4, 0.5}, make: func(t *testing.T, d *api.Doc) api.Group {
		return d.Features.ChamferSolid(upright(t, block(d, 0, 0, 20, 10, 10)), 2, "")
	}},
	{name: "chamfer of two distances", to: []float64{4, 0.5}, make: func(t *testing.T, d *api.Doc) api.Group {
		g := d.Features.ChamferSolid(upright(t, block(d, 0, 0, 20, 10, 10)), 2, "")
		g.AsChamfer().SetSecondDistance(1)
		return g
	}},
	{name: "shell", to: []float64{2, 0.5}, make: func(t *testing.T, d *api.Doc) api.Group {
		b := block(d, 0, 0, 20, 10, 10)
		return d.Features.Shell([]api.Entity{b.Solid().FaceAt(api.V(10, 5, 10)).Entity()}, 1, "")
	}},
}

// slideEnd moves the end of a skewed extrusion aside by x.
func slideEnd(d *api.Doc, g api.Group, x float64) {
	d.With(func(sk *sketch.Sketch) {
		sk.Param(g.H.Param(0)).Val += x / 2
		sk.MarkGroupDirty(g.H, false)
	})
	d.Edit.Regen()
}

// The places a measure shows at lie on the solid's boundary, where they
// are said to: on an edge of a rounded, cut or hollowed solid, in the end
// face of one swept, whatever the measure; and a drag of the measure
// moves the solid there.
func TestMeasurePlacesAreOnTheSolid(t *testing.T) {
	t.Parallel()
	for _, m := range measuredModels {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			g := m.make(t, d)
			places := measurePlaces(d, g)
			if len(places) == 0 {
				t.Fatal("the measure shows nowhere")
			}
			check := func(want float64) {
				t.Helper()
				if p := g.Problem(); p != "" {
					t.Fatalf("problem at %g: %s", want, p)
				}
				d.With(func(sk *sketch.Sketch) {
					grp := sk.Group(g.H)
					got := grp.Measured(sk)
					if math.Abs(got-want) > 1e-9 {
						t.Errorf("measured %g, want %g", got, want)
					}
					tp, err := grp.Topology()
					if err != nil {
						t.Fatal(err)
					}
					for i, p := range places {
						if off := offSolid(tp, p, want); off > 1e-3 {
							t.Errorf("at %g place %d is %g off the solid", want, i, off)
						}
					}
				})
			}
			d.With(func(sk *sketch.Sketch) { check(sk.Group(g.H).Measured(sk)) })
			for _, v := range m.to {
				var err error
				d.With(func(sk *sketch.Sketch) { err = sk.DragMeasure(g.H, v) })
				if err != nil {
					t.Fatal(err)
				}
				d.Edit.Regen()
				check(v)
			}
		})
	}
}

func measurePlaces(d *api.Doc, g api.Group) (out []sketch.MeasurePlace) {
	d.With(func(sk *sketch.Sketch) { out = sk.MeasurePlaces(g.H) })
	return out
}

// offSolid is how far place p is from where it should be on the solid with
// the measure at v: from an edge for one that runs along a face, else from
// a face that ends the solid there.
func offSolid(tp *topo.Topology, p sketch.MeasurePlace, v float64) float64 {
	at := p.At(v)
	if p.Normal != (geom.Vector{}) {
		_, off := tp.EdgeAt(at, false)
		return off
	}
	f, off := tp.FaceAt(at)
	if f < 0 {
		return math.Inf(1)
	}
	return off
}

// A drag leaves a free depth free and a held one held, and doesn't drop an
// expression or move what a dimension holds.
func TestDragMeasureKeepsWhatHolds(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 20, 10, 10)
	drag := func(v float64) (err error) {
		d.With(func(sk *sketch.Sketch) {
			if err = sk.CheckMeasureDrag(ex.H); err == nil {
				err = sk.DragMeasure(ex.H, v)
			}
		})
		d.Edit.Regen()
		return err
	}
	depth := func(want float64, held bool) {
		t.Helper()
		if e := ex.AsExtrude(); math.Abs(e.Depth()-want) > 1e-9 || e.DepthHeld() != held {
			t.Errorf("depth %g, held %v; want %g, %v", e.Depth(), e.DepthHeld(), want, held)
		}
	}
	if err := drag(15); err != nil {
		t.Fatal(err)
	}
	depth(15, false)
	ex.AsExtrude().SetDepth(16)
	if err := drag(17); err != nil {
		t.Fatal(err)
	}
	depth(17, true)
	if err := drag(0); err == nil {
		t.Error("a depth of 0 was taken")
	}
	depth(17, true)
	if err := ex.SetExpr(sketch.GroupExtent, "2*9"); err != nil {
		t.Fatal(err)
	}
	if err := drag(30); !errors.Is(err, sketch.ErrMeasureDriven) {
		t.Errorf("a drag of an expression: %v", err)
	}
	depth(18, true)
	ex.AsExtrude().FreeDepth()
	for _, e := range ex.Entities() {
		if e.Kind() == "line" && math.Abs(e.Start().Pos().Z-e.End().Pos().Z) > 1 {
			d.Constrain.Length(e, 21)
			break
		}
	}
	d.Edit.Regen()
	if err := drag(30); !errors.Is(err, sketch.ErrMeasureFixed) {
		t.Errorf("a drag against a dimension: %v", err)
	}
	depth(21, false)
}
