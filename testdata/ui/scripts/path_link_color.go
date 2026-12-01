// The link of path_link_color.script, made by a script
// (TestPathEquivalence/link_color): a plate drawn in a colour of its
// own over the part's colours, half see-through.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	g, err := doc.Assembly.Link("../../testdata/linkparams/plate.tlspr", "")
	if err != nil {
		panic(err)
	}
	g.SetColor(204, 51, 51)
	g.SetOpacity(0.5)
}
