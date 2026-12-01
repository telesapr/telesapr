// The link of path_link_origin.script, made by a script
// (TestPathEquivalence/link_origin): a plate linked at its origin,
// placed at 10, 20, 30 and fixed there.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	g, err := doc.Assembly.LinkAt("../../testdata/linkparams/plate.tlspr", "")
	if err != nil {
		panic(err)
	}
	l := g.AsLink()
	l.SetOffset(V(10, 20, 30))
	l.Fix()
}
