package sketch_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestCheckThinWallSweep cuts round holes into a 40 x 30 x 10 block beside
// its side: where one only just reaches the side, and the wall there has no
// thickness, Check says that the solid touches itself along that one line,
// from the hole's floor to its mouth, however the block is turned; where a
// wall of 0.3 mm is left it finds nothing, nor beside a countersink, which
// comes to the side at a point.
func TestCheckThinWallSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Strings("cut", "counterbore", "countersink", "blind", "through", "pocket"),
			sweep.Floats("turned", 0, 17, 45),
			sweep.Floats("d", 8, 10, 12.3),
			sweep.Floats("deep", 2.5, 5, 6.1),
			sweep.Floats("chord", 0.02, 0.1),
			sweep.Floats("wall", 0, 0.3),
		},
		MaxFailRate: 0,
		Sample:      60,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		cut, d, deep := p.String("cut"), p.Float("d"), p.Float("deep")
		doc := api.New()
		doc.Edit.SetChordTolerance(p.Float("chord"))
		sin, cos := math.Sincos(p.Float("turned") * math.Pi / 180)
		at := func(x, y, z float64) api.Vec { return api.V(x*cos-y*sin, x*sin+y*cos, z) }
		doc.Features.SketchIn(doc.Workplane("XY"), "")
		doc.Sketch.Polyline(true, at(0, 0, 0), at(40, 0, 0), at(40, 30, 0), at(0, 30, 0))
		block := doc.Features.Extrude(10, "")
		doc.Features.SketchOnFace(block.Solid().FaceAt(at(5, 25, 10)), "")
		centre := at(17, d/2+p.Float("wall"), 10)
		if cut == "pocket" {
			doc.Sketch.Circle(centre, d/2)
			doc.Features.Extrude(-deep, "").SetCombine(api.Difference)
		} else {
			doc.Sketch.Point(centre)
			switch cut {
			case "counterbore":
				doc.Features.Hole(4, 0, "").AsHole().SetCounterbore(d, deep)
			case "countersink":
				doc.Features.Hole(4, 0, "").AsHole().SetCountersink(d, 90)
			case "blind":
				doc.Features.Hole(d, deep, "")
			default:
				deep = 10
				doc.Features.Hole(d, 0, "")
			}
		}
		doc.Edit.Regen()
		sk := doc.Host().Sketch()
		r := check.Group(sk, sk.Group(sk.ActiveGroup()))
		if p.Float("wall") > 0 || cut == "countersink" {
			if !r.Sound() {
				return fmt.Errorf("a wall is left, and not sound: %v", r.Faults())
			}
			return nil
		}
		if r.TopologyProblems != 1 || !strings.Contains(r.Topology[0].Msg, "touches itself along a line") {
			return fmt.Errorf("no wall is left, and %d problems: %v", r.TopologyProblems, r.Faults())
		}
		// The line runs along the side, down to the hole's floor.
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, e := range r.TopologyEdges.Edges {
			for _, v := range []api.Vec{e.A, e.B} {
				lo, hi = min(lo, v.Z), max(hi, v.Z)
				if off := v.DistanceTo(at(17, 0, v.Z)); off > 1e-5 {
					return fmt.Errorf("marked at %v, %g off the line", v, off)
				}
			}
		}
		if math.Abs(lo-(10-deep)) > 1e-5 || math.Abs(hi-10) > 1e-5 {
			return fmt.Errorf("marked from z %g to %g, want %g to 10", lo, hi, 10-deep)
		}
		return nil
	}).Require(t)
}

// TestCheckThinWallBetweenHolesSweep cuts two holes that only just meet
// into a plate, their centres along a line at each turn: Check finds the
// wall of no thickness between them, and nothing where 0.3 mm is left.
func TestCheckThinWallBetweenHolesSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("turned", 0, 17, 45, 63),
			sweep.Floats("d", 5, 8, 12),
			sweep.Floats("deep", 0, 5),
			sweep.Floats("chord", 0.02, 0.1),
			sweep.Floats("wall", 0, 0.3),
		},
		MaxFailRate: 0,
		Sample:      30,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		doc := api.New()
		doc.Edit.SetChordTolerance(p.Float("chord"))
		doc.Features.SketchIn(doc.Workplane("XY"), "")
		doc.Sketch.Rect(api.V(-30, -30, 0), api.V(30, 30, 0))
		doc.Features.Extrude(10, "")
		sin, cos := math.Sincos(p.Float("turned") * math.Pi / 180)
		apart := 4 + p.Float("d")/2 + p.Float("wall")
		for _, h := range []struct{ d, at float64 }{{8, 0}, {p.Float("d"), apart}} {
			doc.Features.SketchOnFace(doc.Active().Solid().FaceAt(api.V(-25, -25, 10)), "")
			doc.Sketch.Point(api.V(h.at*cos, h.at*sin, 10))
			doc.Features.Hole(h.d, p.Float("deep"), "")
		}
		doc.Edit.Regen()
		sk := doc.Host().Sketch()
		if r := check.Group(sk, sk.Group(sk.ActiveGroup())); r.Sound() != (p.Float("wall") > 0) {
			return fmt.Errorf("sound %v: %v", r.Sound(), r.Faults())
		}
		return nil
	}).Require(t)
}
