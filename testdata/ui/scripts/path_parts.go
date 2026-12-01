// The parts of path_parts.script, made by a script
// (TestPathEquivalence/parts): two plates linked at their origin, the
// first fixed, then the second.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	a, err := doc.Assembly.LinkAt("../../testdata/linkparams/plate.tlspr", "")
	if err != nil {
		panic(err)
	}
	b, err := doc.Assembly.LinkAt("../../testdata/linkparams/plate.tlspr", "")
	if err != nil {
		panic(err)
	}
	a.AsLink().Fix()
	b.AsLink().Fix()
}
