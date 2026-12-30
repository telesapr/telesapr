// A block with a chamfered edge, and a strut whose sloping end stays a
// set distance off the chamfer's face, made by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/strut/strut.go [chamfer] [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/strut/strut.go
//
// No entity makes a chamfer's face, so a constraint takes the workplane in
// it, which Constrain.FacePlane finds or makes. The strut's end is parallel
// to the face and 2 mm off it. When the chamfer is cut deeper (10 mm unless
// given, from 6), the strut's end follows. The script checks the gap before
// and after, looks at the block in the section view, cut parallel to the
// same face, and saves strut.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	deep, write := 10.0, true
	for _, a := range os.Args[1:] {
		if a == "-" {
			write = false
		} else if v, err := strconv.ParseFloat(a, 64); err == nil {
			deep = v
		}
	}
	doc := api.Current()
	// A 40 x 30 block, 20 high, its upper edge at y = 0 cut by 6 mm.
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
	block := doc.Features.Extrude(20, "block")
	block.AsExtrude().SetDepth(20)
	edge := block.Solid().EdgeAt(api.V(20, 0, 20))
	chamfer := doc.Features.ChamferSolid([]api.SolidEdge{edge}, 6, "chamfer")
	face := func(c float64) api.SolidFace { return chamfer.Solid().FaceAt(api.V(20, c/2, 20-c/2)) }

	// The strut's side, in the YZ plane: its far end upright at y = -30.
	doc.Features.SketchIn(doc.Workplane("YZ"), "strut-side")
	pts := []api.Vec{api.V(0, -30, 20), api.V(0, -30, 30), api.V(0, 0, 30), api.V(0, -10, 20)}
	var side [4]api.Entity
	for i, p := range pts {
		side[i] = doc.Sketch.Line(p, pts[(i+1)%4])
	}
	for i := range side {
		doc.Constrain.Coincident(side[i].End(), side[(i+1)%4].Start())
	}
	doc.Constrain.Lock(side[0].Start())
	doc.Constrain.Vertical(side[0])
	doc.Constrain.Length(side[0], 10)
	doc.Constrain.Horizontal(side[1])
	doc.Constrain.Horizontal(side[3])

	// Both corners of its end 2 mm off the chamfer's face.
	plane := doc.Constrain.FacePlane(face(6))
	doc.Constrain.Distance(side[2].Start(), plane, 2)
	doc.Constrain.Distance(side[2].End(), plane, 2)
	strut := doc.Features.Extrude(12, "strut")

	check := func(c float64) {
		// The face runs from (y, z) = (0, 20-c) to (c, 20).
		off := func(p api.Vec) float64 { return p.Minus(api.V(0, 0, 20-c)).Dot(api.V(0, -math.Sqrt2/2, math.Sqrt2/2)) }
		a, b := off(side[2].Start().Pos()), off(side[2].End().Pos())
		r := strut.Analyze().Check()
		fmt.Printf("chamfer %g mm: the strut's end %.3f and %.3f mm off its face, %s\n",
			c, a, b, map[bool]string{true: "sound", false: "NOT sound"}[r.Sound()])
		if !r.Sound() || math.Abs(a-2) > 1e-6 || math.Abs(b-2) > 1e-6 {
			os.Exit(1)
		}
	}
	check(6)
	chamfer.AsChamfer().SetDistance(deep)
	check(deep)

	// Cut 1 mm under the face, the section view shows a strip of the
	// block 40 mm long.
	doc.View.SetSectionOnFace(face(deep), "-1", false)
	s := doc.View.Section()
	fmt.Printf("cut parallel to %s: %.1f mm²\n", s.PlaneName, s.Area)
	if s.Err != "" || !s.Closed {
		os.Exit(1)
	}

	if write {
		if err := doc.File.Save("strut.tlspr"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
}
