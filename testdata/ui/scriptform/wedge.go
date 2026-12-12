// The script of the ext_script_form_units scenario: a wedge whose form
// asks for lengths, an angle and a bounded number.
package main

import (
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/script/api"
)

var Form = api.Form{
	Title: "Wedge",
	Fields: []api.Field{
		{Name: "width", Label: "Width", Quantity: api.QuantityLength, Value: 40.0, Min: 10, Max: 100},
		{Name: "depth", Label: "Depth", Quantity: api.QuantityLength, Value: 12.5, Min: 0},
		{Name: "lean", Label: "Lean", Quantity: api.QuantityAngle, Value: 30.0, Min: 5, Max: 60},
		{Name: "count", Label: "Wedges", Value: 1, Min: 1, Max: 8},
	},
}

func main() {
	doc := api.Current()
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	w := Form.Float("width")
	h := w * math.Tan(Form.Float("lean")*math.Pi/180)
	doc.Sketch.Polyline(true, api.V(0, 0, 0), api.V(w, 0, 0), api.V(w, h, 0))
	doc.Features.Extrude(Form.Float("depth"), "wedge")
	fmt.Printf("%d of width %.6g mm, depth %.6g mm, lean %g degrees\n", Form.Int("count"), w, Form.Float("depth"), Form.Float("lean"))
}
