// A part duplicated into a row, as Assembly > Duplicate Part does, made by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/duplicate/duplicate.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/duplicate/duplicate.go
//
// The script saves a plate, its length the parameter L, with a
// configuration long, as parts/plate.tlspr where it runs. It links the
// plate in its long configuration and duplicates it twice, each copy
// one plate width along x from the one before it: LinkGroup.Duplicate
// makes a link group of the same file with the same configuration and
// settings, turned as the part is, and LinkGroup.Extent measures the
// width. The window's menu entry moves the copy along the screen's
// right by that width; a script gives the offset it wants. The copies
// stand right after the part in the list of groups, and carry none of
// the part's mates. The script checks the volumes, prints the bill of
// materials, one line of three plates, and saves the row as
// duplicate.tlspr unless given "-".
package main

import (
	"fmt"
	"math"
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

// plate saves a plate L x 30 x 10, L 40 or, in the configuration long,
// 80, in parts.
func plate() string {
	p := api.New()
	must(p.Params.Set("L", "40"))
	sides := p.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
	must(p.Constrain.Length(sides[0], 40).SetExpr("L"))
	p.Constrain.Length(sides[1], 30)
	p.Features.Extrude(10, "plate")
	must(p.Params.AddConfiguration("short"))
	must(p.Params.AddConfiguration("long"))
	must(p.Params.Set("L", "80"))
	must(p.Params.ActivateConfiguration("short"))
	path := filepath.Join("parts", "plate.tlspr")
	must(p.File.Save(path))
	return path
}

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	must(os.MkdirAll("parts", 0o755))
	path := plate()

	doc := api.Current()
	first, err := doc.Assembly.Link(path, "plate")
	must(err)
	part := first.AsLink()
	part.SetConfiguration("long")

	// Each copy is a plate's width on from the one it is made from.
	width := part.Extent(api.V(1, 0, 0))
	second := part.Duplicate(api.V(width, 0, 0))
	third := second.AsLink().Duplicate(api.V(width, 0, 0))

	for i, g := range []api.Group{first, second, third} {
		l := g.AsLink()
		fmt.Printf("plate %d: %s, at x = %.0f\n", i+1, l.Configuration(), l.Offset().X)
	}
	if got := third.AsLink().Offset().X - part.Offset().X; math.Abs(got-2*width) > 1e-6 {
		fmt.Fprintf(os.Stderr, "the third plate is %g mm from the first, want %g\n", got, 2*width)
		os.Exit(1)
	}

	groups := doc.Groups()
	parts := groups[len(groups)-1].Analyze().MassProperties().Parts
	for i, p := range parts {
		if math.Abs(p.Volume-24000) > 1e-6*24000 {
			fmt.Fprintf(os.Stderr, "plate %d: %g mm³, want 24000\n", i+1, p.Volume)
			os.Exit(1)
		}
	}
	if len(parts) != 3 {
		fmt.Fprintf(os.Stderr, "%d parts, want 3\n", len(parts))
		os.Exit(1)
	}

	fmt.Println("bill of materials:")
	items := doc.Assembly.BillOfMaterials()
	for _, it := range items {
		fmt.Printf("  %d %s %s\n", it.Count, it.Part, it.Variant())
	}
	if len(items) != 1 || items[0].Count != 3 {
		fmt.Fprintf(os.Stderr, "%d lines in the bill, want one of 3\n", len(items))
		os.Exit(1)
	}
	if write {
		must(doc.File.Save("duplicate.tlspr"))
	}
}
