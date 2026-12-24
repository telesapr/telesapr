package sketch_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// Distances of a chain go onto the line of the first, keeping their place
// along it, whichever of a point, a line or an axis they are measured by;
// one across them stands as far off, on its own side.
func TestLineUpDimensions(t *testing.T) {
	t.Parallel()
	d := api.New()
	bottom := d.Sketch.Line(api.V(0, 0, 0), api.V(30, 0, 0))
	next := d.Sketch.Line(api.V(30, 4, 0), api.V(80, 4, 0))
	side := d.Sketch.Line(api.V(0, 0, 0), api.V(0, 40, 0))
	hole := d.Sketch.Circle(api.V(60, 20, 0), 3)
	first := d.Constrain.Length(bottom, 30)
	second := d.Constrain.Length(next, 50)
	fromSide := d.Constrain.Distance(hole.Center(), side, 60)
	across := d.Constrain.Length(side, 40)
	first.SetLabelOffset(api.V(3, -10, 0))
	second.SetLabelOffset(api.V(-6, 7, 0))
	fromSide.SetLabelOffset(api.V(1, 2, 0))
	across.SetLabelOffset(api.V(-3, 5, 0))
	size := across.Value()
	d.Constrain.LineUp(first, second, fromSide, across)
	for name, tc := range map[string]struct {
		c    api.Constraint
		want geom.Vector
	}{
		"first":     {first, api.V(3, -10, 0)},
		"second":    {second, api.V(-6, -14, 0)},  // from y = 4 to -10
		"from side": {fromSide, api.V(1, -30, 0)}, // from y = 20
		"across":    {across, api.V(-10, 5, 0)},   // on the left still
	} {
		if off := tc.c.LabelOffset(); off.Minus(tc.want).Magnitude() > 1e-9 {
			t.Errorf("%s: the label is %v off, not %v", name, off, tc.want)
		}
	}
	if math.Abs(across.Value()-size) > 1e-12 {
		t.Error("a size changed")
	}

	diameter := d.Constrain.Diameter(hole, 6)
	sk := d.Host().(*api.SketchHost).Sketch()
	for name, hcs := range map[string][]core.HConstraint{
		"one alone":  {first.H},
		"a diameter": {first.H, second.H, diameter.H},
		"gone":       {first.H, {V: 999}},
	} {
		if err := sk.LineUpDimensions(hcs); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if off := second.LabelOffset(); off.Minus(api.V(-6, -14, 0)).Magnitude() > 1e-9 {
		t.Errorf("a refusal moved a label to %v", off)
	}
}
