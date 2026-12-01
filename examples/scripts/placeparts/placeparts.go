// Linked parts placed where they were drawn and fixed there.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/placeparts/placeparts.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/placeparts/placeparts.go
//
// The script draws a base plate, its top on the XY plane, and a post
// standing on it, each in the assembly's own coordinates, and saves
// each as a file in a folder "parts" where it runs. Assembly.LinkAt (Assembly > Link at
// Origin) brings each in where its file drew it, with no move and no
// turn, so the post stands on the plate without a mate; Fix (Assembly >
// Fix Part Where It Is) holds each there by a lock on its origin and a
// same orientation. A second post is linked and placed by SetOffset at
// the plate's other end, then fixed. The parts touch but don't overlap,
// which Interferences confirms. Assembly.Parts (Assembly > Parts) lists
// the three, each fixed; the first post is isolated, the others hidden
// from the view, and ShowAllParts shows them again. The model is saved
// as placeparts.tlspr unless given "-".
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// part saves a block from (x0, y0) to (x1, y1) on the XY plane, h
// high, or h deep below it, as parts/name.tlspr, drawn where it sits in
// the assembly.
func part(name string, x0, y0, x1, y1, h float64) string {
	doc := api.New()
	doc.Sketch.Rect(api.V(x0, y0, 0), api.V(x1, y1, 0))
	doc.Features.Extrude(h, name)
	path := filepath.Join("parts", name+".tlspr")
	must(doc.File.Save(path))
	return path
}

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	must(os.MkdirAll("parts", 0o755))
	base := part("base", 0, 0, 100, 40, -5)
	post := part("post", 5, 15, 15, 25, 40)

	doc := api.Current()
	b, err := doc.Assembly.LinkAt(base, "base")
	must(err)
	p, err := doc.Assembly.LinkAt(post, "post")
	must(err)
	q, err := doc.Assembly.LinkAt(post, "post2")
	must(err)
	// The second post at the plate's other end: 80 mm along x from
	// where its file drew it.
	q.AsLink().SetOffset(api.V(80, 0, 0))
	for _, g := range []api.Group{b, p, q} {
		g.AsLink().Fix()
		fmt.Printf("%s at %v, fixed %v\n", g.Name(), g.AsLink().Offset(), g.AsLink().Fixed())
		if !g.AsLink().Fixed() || !g.Solved() {
			fmt.Fprintf(os.Stderr, "%s isn't held\n", g.Name())
			os.Exit(1)
		}
	}
	found, _ := doc.Assembly.Interferences()
	if len(found) != 0 {
		fmt.Fprintf(os.Stderr, "%d parts overlap\n", len(found))
		os.Exit(1)
	}
	for _, pt := range doc.Assembly.Parts() {
		fmt.Printf("%s: %s, %d DOF\n", pt.Label, pt.State, pt.DOF)
		if pt.State != "fixed" {
			fmt.Fprintf(os.Stderr, "%s is %s, not fixed\n", pt.Label, pt.State)
			os.Exit(1)
		}
	}
	p.AsLink().Isolate()
	if b.AsLink().Shown() || !p.AsLink().Shown() {
		fmt.Fprintln(os.Stderr, "the post isolated, yet the base is shown")
		os.Exit(1)
	}
	doc.Assembly.ShowAllParts()
	if write {
		must(doc.File.Save("placeparts.tlspr"))
	}
}
