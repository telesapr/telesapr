// A bracket's outline of lines and arcs: arcs that go on from a line, an
// arc through three points, corners rounded without changing the size,
// and a hole tangent to an edge, made by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/arcs/arcs.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/arcs/arcs.go
//
// Sketch.ArcFrom draws an arc on from the end of a line, tangent to it;
// Sketch.ArcThrough one from a point to another through a third;
// Sketch.TangentArc rounds a corner, whose dimensions stay on it; and
// Entity.BendTo pulls an arc's curve to a point, as dragging it does. The
// script checks the arcs' radii and the plate's size, prints them, and
// saves arcs.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	doc := api.Current()
	ok := true
	check := func(what string, got, want float64) {
		fmt.Printf("%-28s %.3f\n", what, got)
		if math.Abs(got-want) > 1e-6 {
			ok = false
		}
	}

	// A hook: a line, an arc on from its end, and a line back.
	shank := doc.Sketch.Line(api.V(0, 0, 0), api.V(40, 0, 0))
	bend := doc.Sketch.ArcFrom(shank.End(), api.V(40, 24, 0))
	check("the bend's radius", bend.Radius(), 12)
	doc.Constrain.Radius(bend, 12)

	doc.Constrain.Lock(shank.Start())
	doc.Constrain.Horizontal(shank)

	// A shallow arch over 40 mm, 8 high.
	arch := doc.Sketch.ArcThrough(api.V(0, 40, 0), api.V(20, 48, 0), api.V(40, 40, 0))
	check("the arch's radius", arch.Radius(), 29)
	// Its ends held, a pull at the curve bends it between them.
	doc.Constrain.Lock(arch.Start())
	doc.Constrain.Lock(arch.End())
	arch.BendTo(api.V(20, 80, 0))
	check("the arch's radius, bent", arch.Radius(), 25)
	doc.Constrain.Radius(arch, 25)
	// A point half way along it is at its crown.
	crown := doc.Sketch.Point(api.V(20, 77, 0))
	doc.Constrain.Midpoint(crown, arch)
	doc.Edit.Regen()
	check("the crown's height", crown.Pos().Y, 80)

	// A plate 50 x 30, two corners rounded: it stays 50 x 30.
	sides := doc.Sketch.Rect(api.V(70, 0, 0), api.V(120, 30, 0))
	doc.Constrain.Length(sides[0], 50)
	doc.Constrain.Length(sides[1], 30)
	left, right := math.Inf(1), math.Inf(-1)
	for _, i := range []int{0, 2} {
		doc.Sketch.TangentArc(sides[i].End(), 6, true)
	}
	for _, s := range sides {
		for _, p := range s.Points() {
			left, right = min(left, p.Pos().X), max(right, p.Pos().X)
		}
	}
	check("the plate's length", right-left, 50)

	// A hole that touches the hook's shank from below.
	hole := doc.Sketch.Circle(api.V(20, -9, 0), 8)
	doc.Constrain.Tangent(hole, shank)
	doc.Constrain.Diameter(hole, 16)
	doc.Edit.Regen()
	check("the hole, from the shank", shank.Start().Pos().Y-hole.Center().Pos().Y, 8)

	if !ok {
		fmt.Fprintln(os.Stderr, "the arcs are wrong")
		os.Exit(1)
	}
	if write {
		if err := doc.File.Save("arcs.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
