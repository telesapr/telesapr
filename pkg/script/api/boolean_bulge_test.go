package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Booleans where a curve crosses the other solid's faces within one of
// its chords: a bolt's head with its corners turned off, and a disc a
// little wider than a block (roadmap K3, pkg/srf/boolean_bulge.go).

// ngon draws a regular polygon of n sides, flat to flat 2*half, in the
// active sketch at the height z, its first corner at the angle start in
// degrees.
func ngon(d *Doc, n int, half, start, z float64) {
	r := half / math.Cos(math.Pi/float64(n))
	pts := make([]Vec, n)
	for i := range pts {
		s, c := math.Sincos(start*math.Pi/180 + 2*math.Pi*float64(i)/float64(n))
		pts[i] = V(r*c, r*s, z)
	}
	d.Sketch.Polyline(true, pts...)
}

// ngonDiscArea is the area a disc of radius r shares with a concentric
// regular polygon of n sides, flat to flat 2*half, the disc no wider than
// the polygon's corners.
func ngonDiscArea(n int, half, r float64) float64 {
	if r <= half {
		return math.Pi * r * r
	}
	return math.Pi*r*r - float64(n)*(r*r*math.Acos(half/r)-half*math.Sqrt(r*r-half*half))
}

// soundNear reports what is wrong with g's solid: not sound, or its
// volume further than slack from want.
func soundNear(g Group, want, slack float64) error {
	r := g.Analyze().Check()
	switch {
	case g.Problem() != "":
		return fmt.Errorf("problem %s", g.Problem())
	case !r.Sound() || r.Triangles == 0:
		return fmt.Errorf("not sound: %s", r.Summary())
	case math.Abs(r.Volume-want) > slack:
		return fmt.Errorf("volume %.4f, want %.4f within %.4f", r.Volume, want, slack)
	}
	return nil
}

// TestBevelledHexHead turns the corners off a hexagonal head with a cone
// whose circle on the head's top is from a little narrower than its flats
// are apart to nearly as wide as its corners. Wider by less than its
// chords sag, the circle passes out through each flat and in again within
// one chord, which crossed the flat nowhere; as wide as the flats are
// apart, as a drawn nut's is, it touches each at a point. Wider by a
// hundred-thousandth to a thousandth, the two crossings lie nearer each other
// than the tolerance: the sides of the curve between them were told alike,
// and a march down the flat from one ended at once at the other, behind it.
// At 1.15 the bevel is 0.02 mm deep, a cone the ray cast took for flat.
// Wider by less than LengthEps the circle touches the flat, and the head's top
// edge the cone, a line that touches as a circle does.
func TestBevelledHexHead(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("wide", 0.96, 0.99, 0.9999, 1, 1.0000001, 1.000003, 1.00001, 1.00003, 1.0001, 1.0003, 1.001,
				1.003, 1.0063, 1.01, 1.02, 1.04, 1.08, 1.12, 1.145, 1.1497, 1.153),
			sweep.Floats("start", 0, 10, 30),
			sweep.Floats("chord", 2, 1, 0.5, 0.2, 0.1, 0.05),
		},
		Sample:   96,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		const half, high = 5.0, 4.0
		corner := half / math.Cos(math.Pi/6)
		in := half * p.Float("wide")
		deep := 0.8 * (corner - in)
		d := New()
		d.Edit.SetChordTolerance(p.Float("chord"))
		d.Features.SketchIn(d.Workplane("XY"), "")
		ngon(d, 6, half, p.Float("start"), 0)
		d.Features.Extrude(high, "head")
		d.Features.SketchIn(d.Workplane("ZX"), "")
		axis := d.Sketch.Line(V(0, 0, 0), V(0, 0, high))
		axis.SetConstruction(true)
		d.Sketch.Polyline(true, V(-in, 0, high), V(-corner, 0, high), V(-corner, 0, high-deep))
		g := d.Features.Lathe(axis, "bevel")
		g.SetCombine(Difference)
		// The bevel's sections are the hexagon less discs from in to corner.
		want := ngonDiscArea(6, half, corner) * (high - deep)
		const n = 2000
		for i := range n {
			want += ngonDiscArea(6, half, in+(corner-in)*(float64(i)+0.5)/n) * deep / n
		}
		// The bevel's chords sag inside its cone, by 0.55 mm^3 at 1 %.
		return soundNear(g, want, (0.0002+0.0018*p.Float("chord"))*want)
	}).Require(t)
}

// TestDiscThroughBlockSides joins a square block with a disc a little
// wider than it, inside its height or through it: the disc's circles pass
// out through each side and in again, and thinned to the chord between
// the two crossings lay on the line where the side cuts the disc's end.
// Wider by 0.0001 or 0.001 the disc stands out of the side in a lens 0.0005
// or 0.005 mm deep. The sides of its curves were told alike at 1 and 2 %, and
// Check took the circle and the line across the lens for one edge of four
// faces.
func TestDiscThroughBlockSides(t *testing.T) {
	t.Parallel()
	ops := map[string]sketch.CombineAs{"union": Union, "difference": Difference, "intersection": Intersection}
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("wide", 1.000003, 1.00001, 1.0001, 1.0003, 1.001, 1.003, 1.006, 1.01, 1.02, 1.04),
			sweep.Floats("start", 45, 65, 80),
			sweep.Strings("op", "union", "difference", "intersection"),
			sweep.Bools("through"),
			sweep.Floats("chord", 2, 1, 0.5, 0.2, 0.1, 0.05),
		},
		Sample:   120,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		const half, high = 5.0, 4.0
		z, tall := 1.0, 2.0
		if p.Bool("through") {
			z, tall = -1, 6
		}
		r := half * p.Float("wide")
		d := New()
		d.Edit.SetChordTolerance(p.Float("chord"))
		d.Features.SketchIn(d.Workplane("XY"), "")
		ngon(d, 4, half, p.Float("start"), 0)
		d.Features.Extrude(high, "block")
		d.Features.Sketch3D("")
		centre := d.Sketch.Point(V(0, 0, z))
		d.Features.SketchAt(centre, V(1, 0, 0), V(0, 1, 0), "")
		d.Sketch.Circle(V(0, 0, z), r)
		g := d.Features.Extrude(tall, "disc")
		g.SetCombine(ops[p.String("op")])
		block, disc := 4*half*half*high, math.Pi*r*r*tall
		shared := ngonDiscArea(4, half, r) * min(tall, high)
		want := shared
		switch p.String("op") {
		case "union":
			want = block + disc - shared
		case "difference":
			want = block - shared
		}
		// Chords that sag by a tolerance c take two thirds of c off the rim: for
		// one of 1 % of the 10 mm across, 2.7 % of the disc.
		return soundNear(g, want, (0.0005+0.027*p.Float("chord"))*disc)
	}).Require(t)
}
