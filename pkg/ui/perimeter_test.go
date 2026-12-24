package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// Measure Perimeter gives the length in the drawing's unit with its
// decimals, as a dimension does. It gave 124.99 mm as 0.12 m.
func TestMeasurePerimeterUnits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		unit core.Unit
		mm   float64
		want string
	}{
		{core.UnitMM, 124.99, "124.99 mm"},
		{core.UnitMM, 125.01, "125.01 mm"},
		{core.UnitMM, 4.5, "4.50 mm"},
		{core.UnitMeters, 1250, "1.25"},
		{core.UnitInches, 254, "10.000 in"},
		{core.UnitFeetInches, 25.4 * 18.5, `1'-6 1/2"`},
	} {
		ss, p := newTestApp(t)
		doc := api.NewDoc(ss.ScriptHost())
		l := doc.Sketch.Line(api.V(0, 0, 0), api.V(c.mm, 0, 0))
		ss.ViewUnits = c.unit
		ss.GW.MakeSelectedEntity(l.H)
		p.DialogResponses = []platform.Response{platform.ResponseOK}
		ss.MenuAnalyze(cmdPerimeter)
		d := p.DialogsShown[len(p.DialogsShown)-1]
		if said := d.Message + d.Description; !strings.Contains(said, ":"+c.want) {
			t.Errorf("%g mm in unit %v: %q, want %q in it", c.mm, c.unit, said, c.want)
		}
	}
}
