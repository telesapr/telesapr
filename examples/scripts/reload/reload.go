// A linked part saved again, found changed on disk and read again.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/reload/reload.go
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/reload/reload.go
//
// The script saves a block as parts/block.tlspr where it runs and links
// it into the model. It then saves the block again, taller, as an edit in
// another window would. A link reads its file once, so the model still
// has the old block: Assembly.ChangedParts finds the link whose file
// changed, and Assembly.ReloadChanged reads it again, which the group
// list's "[reload]" does in the window. The script checks the volumes.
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
func block(h float64) string {
	part := api.New()
	part.Sketch.Rect(api.V(0, 0, 0), api.V(20, 20, 0))
	part.Features.Extrude(h, "block")
	path := filepath.Join("parts", "block.tlspr")
	must(part.File.Save(path))
	return path
}

func main() {
	must(os.MkdirAll("parts", 0o755))
	path := block(10)

	doc := api.Current()
	link, err := doc.Assembly.Link(path, "block")
	must(err)
	before := link.Analyze().Volume()

	// A height of more digits makes the file longer, so that it differs
	// where the times of the two saves might not.
	block(32.5)
	changed := doc.Assembly.ChangedParts()
	fmt.Printf("%d linked part changed on disk\n", len(changed))
	if len(changed) != 1 || len(link.AsLink().ChangedOnDisk()) != 1 || link.Analyze().Volume() != before {
		fmt.Fprintln(os.Stderr, "the change was not found, or was read without asking")
		os.Exit(1)
	}

	doc.Assembly.ReloadChanged()
	after := link.Analyze().Volume()
	fmt.Printf("volume %.0f mm³, read again %.0f mm³\n", before, after)
	if math.Abs(after-3.25*before) > 1e-6*after || len(doc.Assembly.ChangedParts()) != 0 {
		fmt.Fprintln(os.Stderr, "the part was not read again")
		os.Exit(1)
	}
}
