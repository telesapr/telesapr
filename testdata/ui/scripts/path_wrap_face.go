// The wrap of path_wrap_face.script, made by a script
// (TestPathEquivalence/wrap_face): a rectangle raised from a cylinder,
// from testdata/ui/wrap_face.tlspr, laid onto the cone above it instead
// (ROADMAP F7).
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	if err := doc.File.Load("../../testdata/ui/wrap_face.tlspr"); err != nil {
		panic(err)
	}
	cone := doc.Group("body").Solid().FaceAt(V(8, 0, 30))
	doc.Group("label").AsWrap().SetFace(cone)
}
