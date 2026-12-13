// A turned pen case with chamfered edges, hollowed by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/pencase/pencase.go [thickness] [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/pencase/pencase.go
//
// Shell Solid hollows a solid whose last features are chamfers: the
// inside of the solid before them, chamfered again so that the wall is as
// thick at the chamfer, measured square to it, as beside it. Inside the
// chamfer is narrower than outside: at a square edge cut back by d, walls
// of thickness t leave d - (2 - √2)t, and where that is nothing the edge
// stays sharp. Here a cylinder of radius 7, 120 long, is turned, the edge
// of its closed end cut back by 3 and that of its mouth by 0.4, and
// hollowed open at the mouth to walls 1.2 mm thick unless given. The
// mouth's chamfer is less than the walls hide, so the bore runs straight
// out past it. The script checks the solid against the volume by the
// formula, prints it, and saves pencase.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// cut is the volume a chamfer cut back by d takes off the end of a
// cylinder of radius big: a triangle turned about the axis, its area by
// its centroid's way round.
func cut(big, d float64) float64 {
	return d * d / 2 * 2 * math.Pi * (big - d/3)
}

func main() {
	thick, write := 1.2, true
	for _, a := range os.Args[1:] {
		if a == "-" {
			write = false
		} else if v, err := strconv.ParseFloat(a, 64); err == nil {
			thick = v
		}
	}
	big, long, foot, mouth := 7.0, 120.0, 3.0, 0.4
	doc := api.Current()
	doc.Edit.SetChordTolerance(0.01)
	doc.Features.SketchIn(doc.Workplane("ZX"), "profile")
	axis := doc.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, long+5))
	axis.SetConstruction(true)
	doc.Sketch.Polyline(true, api.V(0, 0, 0), api.V(big, 0, 0), api.V(big, 0, long), api.V(0, 0, long))
	s := doc.Features.Lathe(axis, "body").Solid()
	ends := []api.SolidEdge{s.EdgeAt(api.V(big, 0, 0)), s.EdgeAt(api.V(big, 0, long))}
	edges := doc.Features.ChamferSolid(ends, foot, "edges")
	edges.AsChamfer().SetEdgeDistance(1, mouth)

	open := edges.Solid().FaceAt(api.V(1, 1, long))
	pen := doc.Features.ShellSolid([]api.SolidFace{open}, thick, "case")
	if p := pen.Problem(); p != "" {
		fmt.Fprintln(os.Stderr, p)
		os.Exit(1)
	}
	res := pen.Analyze().Check()
	inside := math.Max(foot-(2-math.Sqrt2)*thick, 0)
	bore := big - thick
	want := math.Pi*big*big*long - cut(big, foot) - cut(big, mouth) - math.Pi*bore*bore*(long-thick) + cut(bore, inside)
	fmt.Printf("a case of radius %g, %g long, its closed end cut back by %g and inside by %.2f, walls %g mm thick: %s, %.1f mm³ (%.1f by the formula)\n",
		big, long, foot, inside, thick, map[bool]string{true: "sound", false: "NOT sound"}[res.Sound()], res.Volume, want)
	// The round walls are drawn as chords, which cut inside them.
	if !res.Sound() || math.Abs(res.Volume-want) > 0.01*want {
		os.Exit(1)
	}
	if write {
		if err := doc.File.Save("pencase.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
