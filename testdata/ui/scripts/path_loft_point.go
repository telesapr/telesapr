// The loft of path_loft_point.script, made by a script
// (TestPathEquivalence/loft_point): the point of
// testdata/ui/loft_point.tlspr, the active sketch, lofted to the square.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	if err := doc.File.Load("../../testdata/ui/loft_point.tlspr"); err != nil {
		panic(err)
	}
	doc.Features.Loft(doc.Group("tip"), doc.Group("base"), "")
}
