// The duplicate of path_link_duplicate.script, made by a script
// (TestPathEquivalence/link_duplicate): a plate regenerated in its
// configuration "long", 80 mm wide, and a copy of it 80 mm along x.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	g, err := doc.Assembly.Link("../../testdata/linkparams/plate.tlspr", "")
	if err != nil {
		panic(err)
	}
	l := g.AsLink()
	l.SetConfiguration("long")
	l.Duplicate(V(80, 0, 0))
}
