// The constraints of path_face_plane.script to a chamfer's face, made by a
// script (TestPathEquivalence/face_plane): the first makes the workplane
// that stands for the face, and the second takes it too.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	doc.Sketch.Rect(V(-20, 20, 0), V(16, -6, 0))
	doc.Features.Extrude(20, "")
	c := doc.Features.Chamfer([]Entity{doc.Entity(0x8003001f)}, 5, "")
	var slope SolidFace
	for _, f := range c.Solid().Faces() {
		if f.Name() == "face 0 of g004-chamfer" {
			slope = f
		}
	}
	doc.Features.Sketch3D("")
	p := doc.Sketch.Point(V(-30, 30, 0))
	q := doc.Sketch.Point(V(-30, 10, 0))
	doc.Constrain.On(p, doc.Constrain.FacePlane(slope))
	doc.Constrain.Distance(q, doc.Constrain.FacePlane(slope), 7)
}
