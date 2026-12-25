package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// TestFanBesideHole meshes a disc of radius 5 with a hole beside its rim.
// The bridge to the hole leaves it for the rim's points, which make an ear
// each and turn by more than half a turn about the hole's: fanned from the
// middle of them, as points of a convex rim are, the triangles lay over the
// hole, in 7 of the 1728 discs here, and the hole's side crossed the face.
func TestFanBesideHole(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 0.4, 1, 2.3, 4),
			sweep.Floats("wall", 0.05, 0.2, 0.7),
			sweep.Floats("angle", 0.13, 0.26, 0.39, 0.52, 0.65, 0.78, 0.91, 1.04, 1.17, 1.3, 1.43, 1.56, 1.69, 1.82, 1.95, 2.08, 2.21, 2.34, 2.47, 2.6, 2.73, 2.86, 2.99, 3.12),
			sweep.Floats("sides", 32, 48),
			sweep.Floats("holesides", 12, 16, 24),
		},
		MaxFailRate: 0,
		Sample:      1728,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		r, wall, angle, sides := p.Float("r"), p.Float("wall"), p.Float("angle"), int(p.Float("sides"))
		holeSides := int(p.Float("holesides"))
		flat := FromPlane(geom.Vector{X: -5, Y: -5}, geom.Vector{X: 10}, geom.Vector{Y: 10})
		// In uv, the face's 10 mm being 1.
		ring := func(x, y, r, turn float64, sides int) SContour {
			var c SContour
			for k := range sides + 1 {
				a := turn * 2 * math.Pi * float64(k%sides) / float64(sides)
				c.AddPoint(geom.Vector{X: 0.5 + (x+r*math.Cos(a))/10, Y: 0.5 + (y+r*math.Sin(a))/10})
			}
			return c
		}
		e := 5 - r - wall
		area := func(r float64, sides int) float64 {
			return float64(sides) / 2 * r * r * math.Sin(2*math.Pi/float64(sides)) / 100
		}
		poly := SPolygon{Contours: []SContour{ring(0, 0, 5, 1, sides), ring(e*math.Cos(angle), e*math.Sin(angle), r, -1, holeSides)}}
		var m SMesh
		poly.UvTriangulateInto(&m, &flat)
		got := 0.0
		for i := range m.Triangles {
			got += m.Triangles[i].Area()
		}
		if want := area(5, sides) - area(r, holeSides); math.Abs(got-want) > 1e-9 {
			return fmt.Errorf("the triangles cover %g, the face is %g", got, want)
		}
		return nil
	}).Require(t)
}
