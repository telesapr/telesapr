// A pointed stake, made by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/stake/stake.go [point] [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/stake/stake.go
//
// Loft runs from the closed loop of one sketch to the point of another,
// where that is all the other holds: here from the top of a square post,
// 20 mm wide and 100 mm high, to a point 40 mm above it unless given. The
// script checks the volume, the post's and a third of the point's height
// over it, prints it and saves stake.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	point, write := 40.0, true
	for _, a := range os.Args[1:] {
		if a == "-" {
			write = false
		} else if v, err := strconv.ParseFloat(a, 64); err == nil {
			point = v
		}
	}
	const side, height = 20.0, 100.0
	doc := api.Current()

	doc.Sketch.Rect(api.V(-side/2, -side/2, 0), api.V(side/2, side/2, 0))
	doc.Features.Extrude(height, "post")

	doc.Features.Sketch3D("")
	origin := doc.Sketch.Point(api.V(0, 0, height))
	top := doc.Features.SketchAt(origin, api.V(1, 0, 0), api.V(0, 1, 0), "top")
	doc.Sketch.Rect(api.V(-side/2, -side/2, height), api.V(side/2, side/2, height))

	// A point alone in its sketch is what the loft runs to.
	tip := doc.Features.Sketch3D("tip")
	doc.Sketch.Point(api.V(0, 0, height+point))

	stake := doc.Features.Loft(top, tip, "stake")
	if p := stake.Problem(); p != "" {
		fmt.Fprintln(os.Stderr, p)
		os.Exit(1)
	}
	r := stake.Analyze().Check()
	want := side * side * (height + point/3)
	fmt.Printf("stake with a point of %g mm: %s, %.1f mm³ (%.1f)\n",
		point, map[bool]string{true: "sound", false: "NOT sound"}[r.Sound()], r.Volume, want)
	if !r.Sound() || math.Abs(r.Volume-want) > 1e-6*want {
		os.Exit(1)
	}
	if write {
		if err := doc.File.Save("stake.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
