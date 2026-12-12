// The extrusion of path_group_source.script, made by a script
// (TestPathEquivalence/group_source): a rectangle's extrusion from
// testdata/ui/group_source.tlspr, made from a circle's sketch instead
// (ROADMAP F7).
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	if err := doc.File.Load("../../testdata/ui/group_source.tlspr"); err != nil {
		panic(err)
	}
	doc.Group("body").SetSource(doc.Group("round"))
}
