// A linked sub-assembly older than its part, found and regenerated.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/outofdate/outofdate.go
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/outofdate/outofdate.go
//
// The script saves a block as parts/block.tlspr where it runs, and a
// sub-assembly, parts/sub.tlspr, that links it; the model links the
// sub-assembly. It then saves the block again, taller, as an edit in
// another window would, and reads the sub-assembly again. The
// sub-assembly's file still holds the solid it was saved with, the old
// block: Assembly.OutOfDateParts finds the link, and LinkGroup.OutOfDate
// names the block. SetRegenerate has the link regenerate the
// sub-assembly, which then takes the taller block, as the link screen's
// "[regenerate it here]" does in the window. The script checks the
// volumes.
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

// block saves a block of 20 x 20 x h as parts/block.tlspr.
func block(h float64) {
	part := api.New()
	part.Sketch.Rect(api.V(0, 0, 0), api.V(20, 20, 0))
	part.Features.Extrude(h, "block")
	must(part.File.Save(filepath.Join("parts", "block.tlspr")))
}

func main() {
	must(os.MkdirAll("parts", 0o755))
	block(10)
	sub := api.New()
	_, err := sub.Assembly.Link(filepath.Join("parts", "block.tlspr"), "block")
	must(err)
	subPath := filepath.Join("parts", "sub.tlspr")
	must(sub.File.Save(subPath))

	doc := api.Current()
	g, err := doc.Assembly.Link(subPath, "sub")
	must(err)
	link := g.AsLink()
	before := g.Analyze().Volume()

	// A height of more digits makes the file longer, so that it differs
	// where the times of the two saves might not.
	block(32.5)
	doc.Assembly.ReloadChanged()
	stale := doc.Assembly.OutOfDateParts()
	fmt.Printf("%d linked model older than its parts: %d part changed\n", len(stale), len(link.OutOfDate()))
	if len(stale) != 1 || len(link.OutOfDate()) != 1 || g.Analyze().Volume() != before {
		fmt.Fprintln(os.Stderr, "the sub-assembly was not found out of date")
		os.Exit(1)
	}

	link.SetRegenerate(true)
	after := g.Analyze().Volume()
	fmt.Printf("volume %.0f mm³, regenerated %.0f mm³\n", before, after)
	if math.Abs(after-3.25*before) > 1e-6*after || len(doc.Assembly.OutOfDateParts()) != 0 {
		fmt.Fprintln(os.Stderr, "the sub-assembly was not regenerated")
		os.Exit(1)
	}
}
