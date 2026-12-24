// A cover plate with drilled holes, made by a script: four counterbored
// for the screws that hold it, two countersunk, and one tapped blind.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/hole/hole.go [screw] [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/hole/hole.go
//
// Features > Hole drills the solid at every point of a sketch, so each
// kind of hole is one sketch of points and one group. The screw's name,
// "M5" unless given, sets the clearance hole and the counterbore for its
// head. The script checks the solid, prints the sizes and the volume, and
// saves hole.tlspr, unless given "-".
package main

import (
	"fmt"
	"os"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	screw, write := "M5", true
	for _, a := range os.Args[1:] {
		if a == "-" {
			write = false
		} else {
			screw = a
		}
	}
	doc := api.Current()

	const long, wide, thick = 80.0, 50.0, 12.0
	doc.Sketch.Rect(api.V(-long/2, -wide/2, 0), api.V(long/2, wide/2, 0))
	plate := doc.Features.Extrude(thick, "plate")

	// Each kind of hole has its points in a sketch on the plate's top.
	on := func(name string, at ...api.Vec) {
		doc.Features.SketchOnFace(plate.Solid().FaceAt(api.V(0, 0, thick)), name)
		for _, p := range at {
			doc.Sketch.Point(p)
		}
	}

	on("corners", api.V(-32, -17, thick), api.V(32, -17, thick), api.V(32, 17, thick), api.V(-32, 17, thick))
	bolts := doc.Features.HoleFor(screw, "medium", 0, "bolts")
	bolts.AsHole().SetCounterbore(0, 0)

	on("sides", api.V(-14, 0, thick), api.V(14, 0, thick))
	hinge := doc.Features.HoleFor("M4", "fine", 0, "hinge")
	hinge.AsHole().SetCountersink(0, 0)

	on("middle", api.V(0, 0, thick))
	tapped := doc.Features.HoleFor("M8", "tap", 8, "tapped")

	for _, g := range []api.Group{bolts, hinge, tapped} {
		if p := g.Problem(); p != "" {
			fmt.Fprintf(os.Stderr, "%s: %s\n", g.Name(), p)
			os.Exit(1)
		}
		size, fit := g.AsHole().Size()
		kind, head, _ := g.AsHole().Head()
		fmt.Printf("%s: %s %s, %g mm, %s", g.Name(), size, fit, g.AsHole().Diameter(), kind)
		if head > 0 {
			fmt.Printf(" %g mm", head)
		}
		fmt.Println()
	}
	r := tapped.Analyze().Check()
	fmt.Printf("the plate: %s, %.1f mm³\n", map[bool]string{true: "sound", false: "NOT sound"}[r.Sound()], r.Volume)
	if !r.Sound() {
		os.Exit(1)
	}
	if write {
		if err := doc.File.Save("hole.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
