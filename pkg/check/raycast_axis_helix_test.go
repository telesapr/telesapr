package check_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// axisProfiles are profiles with a side on the y axis, 3 long, as points
// one after another: a triangle, a rectangle, and the triangle with the
// side in two pieces.
var axisProfiles = map[string][][2]float64{
	"triangle":  {{0, 0}, {0, 3}, {5, 1}},
	"rectangle": {{0, 0}, {0, 3}, {2, 3}, {2, 0}},
	"two lines": {{0, 0}, {0, 1}, {0, 3}, {5, 1}},
}

// TestOracleHelixAboutItsSide winds a profile about a side of its own, to
// the right and the left, at pitches that leave a gap between the turns,
// shorter than the side and longer. The side sweeps no face: the two beside
// it meet along the axis, the side's length apart, and what is left over at
// the ends bounds the caps. Each is a closed solid of the volume Pappus
// gives, and agrees with the oracle ray by ray. The side swept a face of no
// width, which left the solid open along the axis (SolveSpace issue 738).
func TestOracleHelixAboutItsSide(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Strings("profile", "triangle", "rectangle", "two lines"),
			sweep.Floats("pitch", 3.2, 4, 6, 12, -4),
			sweep.Floats("turns", 0.2, 0.75, 1, 2.3),
			sweep.Floats("chord", 0.1, 0.02),
		},
		Sample:   20,
		Parallel: true,
	}.Run(func(p sweep.Point) error {
		pts, pitch, turns, chord := axisProfiles[p.String("profile")], p.Float("pitch"), p.Float("turns"), p.Float("chord")
		d := api.New()
		d.Edit.SetChordTolerance(chord)
		d.Features.SketchIn(d.Workplane("XY"), "")
		axis := d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		moment := 0.0
		for i, a := range pts {
			b := pts[(i+1)%len(pts)]
			d.Sketch.Line(api.V(a[0], a[1], 0), api.V(b[0], b[1], 0))
			moment += (a[0]*b[1] - b[0]*a[1]) * (a[0] + b[0]) / 6
		}
		d.Features.Helix(axis, 360*turns, turns*pitch, "")
		if p := d.Active().Problem(); p != "" {
			return fmt.Errorf("refused: %s", p)
		}
		sk := d.Host().Sketch()
		r := check.Group(sk, sk.Group(sk.ActiveGroup()))
		if !r.Sound() {
			return fmt.Errorf("not sound: %v", r.Faults())
		}
		if want := math.Abs(moment) * 2 * math.Pi * turns; !near(r.Volume, want, 0.12*chord) {
			return fmt.Errorf("the volume %g, want %g", r.Volume, want)
		}
		o, err := check.NewOracle(sk, sk.ActiveGroup())
		if err != nil {
			return err
		}
		if diffs := o.Diff(meshOf(d), 8, 2*chord); len(diffs) != 0 {
			return fmt.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
		}
		return nil
	}).Require(t)
}
