// The spline and points of path_on_cubic.script, made by a script
// (TestPathEquivalence/on_cubic).
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	c := doc.Sketch.Spline(V(-30, 0, 0), V(-23.333333333333332, 6.666666666666666, 0), V(-10, 20, 0), V(10, -20, 0), V(30, 0, 0), V(30, 0, 0), V(30, 0, 0))
	p := doc.Sketch.Point(V(0, 30, 0))
	doc.Edit.Regen()
	doc.Constrain.On(p, c)
}
