// The gear and rack mates of path_mate_gear.script, made by a script
// (TestPathEquivalence/mate_gear): the rims of gears.tlspr's discs, in
// the ratio of their diameters, and the rack's edge, the travel the
// small rim's length round, as the window takes them.
package main

import . "github.com/telesapr/telesapr/pkg/script/api"

func main() {
	doc := Current()
	if err := doc.File.Load("../../testdata/ui/mechanism/gears.tlspr"); err != nil {
		panic(err)
	}
	small, large, edge := doc.Entity(0x8004001d), doc.Entity(0x8005001d), doc.Entity(0x8006002e)
	doc.Assembly.Gear(small, large, 2*small.Radius(), 2*large.Radius())
	doc.Assembly.Rack(small, edge, 0)
}
