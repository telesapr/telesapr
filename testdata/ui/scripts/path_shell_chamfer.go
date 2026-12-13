// The shell of path_shell_chamfer.script, made by a script
// (TestPathEquivalence/shell_chamfer): a cylinder, its top's edge cut
// back by 3, hollowed open at that top to walls of the thickness the menu
// starts with, 1.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	doc.Sketch.Circle(V(-2, 7, 0), 10)
	doc.Features.Extrude(20, "")
	f := doc.Features.Chamfer([]Entity{doc.Entity(0x80030005)}, 3, "")
	doc.Features.ShellSolid([]SolidFace{f.Solid().FaceAt(V(-2, 7, 20))}, 1, "")
}
