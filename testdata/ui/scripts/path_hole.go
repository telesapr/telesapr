// The holes of path_hole.script, made by a script
// (TestPathEquivalence/hole): two points under an extrusion and a
// counterbored hole for an M4 screw at each, 8 deep.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	doc.Sketch.Rect(V(-20, 20, 0), V(16, -6, 0))
	doc.Features.Extrude(20, "")
	doc.Features.SketchAt(doc.Entity(0x80030021), V(1, 0, 0), V(0, 1, 0), "")
	doc.Sketch.Point(V(-10, 12, 0))
	doc.Sketch.Point(V(4, 4, 0))
	hole := doc.Features.HoleFor("M4", "fine", 8, "").AsHole()
	hole.SetCounterbore(0, 0)
}
