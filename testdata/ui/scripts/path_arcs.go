// The arcs of path_arcs.script, made by a script
// (TestPathEquivalence/arcs): on from a line, through three points, and
// about a centre.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	line := doc.Sketch.Line(V(-20, 20, 0), V(0, 20, 0))
	doc.Constrain.Horizontal(line)
	doc.Sketch.ArcFrom(line.End(), V(10, 10, 0))
	doc.Sketch.ArcThrough(V(-20, -20, 0), V(0, -40, 0), V(20, -20, 0))
	doc.Sketch.Arc(V(30, 30, 0), V(42, 30, 0), V(30, 42, 0))
}
