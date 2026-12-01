// An assembly drawn apart in an exploded view.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/explode/explode.go
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/explode/explode.go
//
// The script draws a plate and, as parts of an assembly (Solid Model
// as Assemble), two posts standing on it and a pin between them. View >
// Explode Parts (View.SetExplode) then draws each part moved away from
// the plate, the first part, by the factor times the distance between
// their centres. It is a way of looking: the model does not move, and
// the exploded view is neither saved nor undone. The script prints
// where each part is drawn moved, and saves nothing.
package main

import (
	"fmt"
	"os"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	doc := api.Current()

	// The plate, its top on the XY plane: the first part, which stays.
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(60, 40, 0))
	doc.Features.Extrude(-5, "plate")

	// Each part sketched anew in the XY plane and assembled.
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(5, 15, 0), api.V(15, 25, 0))
	doc.Features.Extrude(20, "post left").SetCombine(api.Assemble)
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(45, 15, 0), api.V(55, 25, 0))
	doc.Features.Extrude(20, "post right").SetCombine(api.Assemble)
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Circle(api.V(30, 20, 0), 3)
	doc.Features.Extrude(30, "pin").SetCombine(api.Assemble)

	doc.View.SetExplode("1")
	e := doc.View.Explode()
	for _, p := range e.Parts {
		fmt.Printf("%s drawn moved by %.1f, %.1f, %.1f mm\n", p.Name, p.Move.X, p.Move.Y, p.Move.Z)
	}
	if len(e.Parts) != 4 {
		fmt.Fprintf(os.Stderr, "%d parts, want 4\n", len(e.Parts))
		os.Exit(1)
	}
}
