// The link of path_density_link.script, made by a script
// (TestPathEquivalence/density_link): a model of two materials, given a
// density of the link's own in place of its file's.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	g, err := doc.Assembly.Link("../../testdata/solid/materials.tlspr", "")
	if err != nil {
		panic(err)
	}
	g.SetDensity(2.7)
}
