package api

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// notchedRoller is a roller of n ridges, each 2 long and 1 high over its
// valleys at the radius r, less v-shaped notches cut along it to the depth
// of the valleys, their sides 50° off the radius, the first turned by from
// degrees and the rest turn apart.
func notchedRoller(chord, r float64, n, notches int, from, turn float64) Group {
	d := New()
	d.Edit.SetChordTolerance(chord)
	d.Features.SketchIn(d.Workplane("XY"), "profile")
	axis := d.Sketch.Line(V(0, 0, 0), V(2*float64(n), 0, 0))
	at := V(0, 0, 0)
	to := func(x, y float64) {
		p := V(x, y, 0)
		d.Sketch.Line(at, p)
		at = p
	}
	to(0, r)
	for k := range n {
		to(2*float64(k)+1, r+1)
		to(2*float64(k)+2, r)
	}
	to(2*float64(n), 0)
	d.Features.Lathe(axis, "roller")
	d.Features.SketchIn(d.Workplane("YZ"), "notches")
	for k := range notches {
		sin, cos := math.Sincos((from + turn*float64(k)) * math.Pi / 180)
		// In the workplane's plane, x = 0: across the roller.
		p := func(rad, across float64) Vec { return V(0, rad*cos-across*sin, rad*sin+across*cos) }
		w := 1.5 * math.Tan(50*math.Pi/180)
		d.Sketch.Line(p(r, 0), p(r+1.5, w))
		d.Sketch.Line(p(r+1.5, w), p(r+1.5, -w))
		d.Sketch.Line(p(r+1.5, -w), p(r, 0))
	}
	g := d.Features.Extrude(2*float64(n), "cut")
	g.SetCombine(Difference)
	return g
}

// notchedRollerVolume is its volume: that of the discs of every radius from
// r to r+1, each less the notches' share, a triangle and a circle's
// segment, by Simpson's rule along half a ridge.
func notchedRollerVolume(r float64, n, notches int) float64 {
	tan := math.Tan(50 * math.Pi / 180)
	area := func(rad float64) float64 {
		// The notch's side leaves (r, 0) at 50° off the radius and meets
		// the circle at (x, y).
		a := 1 + tan*tan
		x := (r*tan*tan + math.Sqrt(r*r*tan*tan*tan*tan-a*(r*r*tan*tan-rad*rad))) / a
		half := math.Atan2((x-r)*tan, x)
		// The sector over the notch less the two triangles to its bottom.
		cut := rad*rad*half - r*rad*math.Sin(half)
		return math.Pi*rad*rad - float64(notches)*cut
	}
	const m = 400
	sum := area(r) + area(r+1)
	for i := 1; i < m; i++ {
		sum += float64(2+2*(i%2)) * area(r+float64(i)/m)
	}
	return 2 * float64(n) * sum / (3 * m)
}

// TestNotchedRollerSweep cuts notches along a ridged roller to the depth of
// its valleys. A notch's bottom runs through every valley's circle, where
// its two walls' curves over the ridges either side begin: a curve from a
// vertex to an ordinary crossing, at the ridge. The vertex is a seed beside
// a single crossing now (vertexSeeds), and the valley's circle, whose
// chord passes inside that point, is split there (splitWhereEdgesCross).
// With the first alone some notches were lost at some tolerances.
func TestNotchedRollerSweep(t *testing.T) {
	t.Parallel()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("chord", 2, 1, 0.5, 0.2, 0.1, 0.05),
			sweep.Floats("r", 3, 6.94),
			sweep.Floats("from", 0, 7, 45),
			sweep.Floats("turn", 60, 64.84),
		},
		Sample:   24,
		Parallel: true,
	}
	grid.Run(func(p sweep.Point) error {
		const ridges, notches = 3, 5
		r, chord := p.Float("r"), p.Float("chord")
		g := notchedRoller(chord, r, ridges, notches, p.Float("from"), p.Float("turn"))
		rep := g.Analyze().Check()
		if !rep.Sound() {
			return fmt.Errorf("not sound: %s", rep.Summary())
		}
		// The mesh's chords cut off up to the tolerance from the ridges.
		want := notchedRollerVolume(r, ridges, notches)
		if off := want - rep.Volume; off < -1e-3*want || off > 2*math.Pi*(r+1)*6*2*r*1.3*chord/100+1e-3*want {
			return fmt.Errorf("volume %g, want %g", rep.Volume, want)
		}
		return nil
	}).Require(t)
}
