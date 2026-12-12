// A turned canister with rounded edges, hollowed by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/canister/canister.go [thickness] [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/canister/canister.go
//
// Shell Solid hollows a solid whose last features are fillets: the
// inside of the solid before them, with the same edges rounded. Walls
// of thickness t round an edge rounded by r leave r - t inside, so that
// the wall is as thick at the rounding as beside it. Here a cylinder of
// radius 20, 50 high, is turned, the edge of its foot rounded by 6, and
// hollowed open at the top to walls 2 mm thick unless given. The script
// checks the solid against the volume by Pappus' theorem, prints it, and
// saves canister.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// rounded is the volume of a cylinder of radius big, h high, the edge of
// one end rounded by r.
func rounded(big, h, r float64) float64 {
	// What the fillet takes away is a square of side r less a quarter
	// disc, turned about the axis: each area by its centroid's way round.
	square := r * r * 2 * math.Pi * (big - r/2)
	quarter := math.Pi / 4 * r * r * 2 * math.Pi * (big - r + 4*r/(3*math.Pi))
	return math.Pi*big*big*h - square + quarter
}

func main() {
	thick, write := 2.0, true
	for _, a := range os.Args[1:] {
		if a == "-" {
			write = false
		} else if v, err := strconv.ParseFloat(a, 64); err == nil {
			thick = v
		}
	}
	big, h, r := 20.0, 50.0, 6.0
	doc := api.Current()
	doc.Edit.SetChordTolerance(0.02)
	doc.Features.SketchIn(doc.Workplane("ZX"), "profile")
	axis := doc.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, h+5))
	axis.SetConstruction(true)
	doc.Sketch.Polyline(true, api.V(0, 0, 0), api.V(big, 0, 0), api.V(big, 0, h), api.V(0, 0, h))
	body := doc.Features.Lathe(axis, "body")
	foot := body.Solid().EdgeAt(api.V(big, 0, 0))
	round := doc.Features.FilletSolid([]api.SolidEdge{foot}, r, "rounding")

	top := round.Solid().FaceAt(api.V(1, 1, h))
	can := doc.Features.ShellSolid([]api.SolidFace{top}, thick, "canister")
	if p := can.Problem(); p != "" {
		fmt.Fprintln(os.Stderr, p)
		os.Exit(1)
	}
	res := can.Analyze().Check()
	want := rounded(big, h, r) - rounded(big-thick, h-thick, math.Max(r-thick, 0))
	fmt.Printf("a canister of radius %g, %g high, its foot rounded by %g, hollowed to walls %g mm thick: %s, %.1f mm³ (%.1f by the formula)\n",
		big, h, r, thick, map[bool]string{true: "sound", false: "NOT sound"}[res.Sound()], res.Volume, want)
	// The round walls are drawn as chords, which cut inside them.
	if !res.Sound() || math.Abs(res.Volume-want) > 0.01*want {
		os.Exit(1)
	}
	if write {
		if err := doc.File.Save("canister.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
