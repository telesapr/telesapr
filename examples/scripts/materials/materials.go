// The weight of a pen: parts that know their own density, linked into an
// assembly, and a barrel of resin with a brass liner joined in it.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/materials/materials.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/materials/materials.go
//
// The script makes two parts in a folder "parts" where it runs. The
// barrel is a resin rod with a brass rod joined through it, then bored:
// each material weighs at its own density, and the bore takes brass
// alone. The tip is steel. Both are linked into pen.tlspr, and the pen is
// linked here: it weighs what its parts' files say, two levels down. A
// density set on the link goes before them, and 0 gives them back. The
// script prints the masses and checks them against the closed forms,
// and saves materials.tlspr, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/telesapr/telesapr/pkg/script/api"
)

const (
	resin = 1.2 // g/cm³
	brass = 8.5
	steel = 7.85
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// near fails the script where a mass is more than 1% off, about what
// the triangles of round faces are short by.
func near(what string, got, want float64) {
	if math.Abs(got-want) > 0.01*want {
		fmt.Fprintf(os.Stderr, "%s: %g g, want %g\n", what, got, want)
		os.Exit(1)
	}
}

// rod extrudes a circle about the origin by length.
func rod(doc *api.Doc, radius, length float64, name string) api.Group {
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Circle(api.V(0, 0, 0), radius)
	return doc.Features.Extrude(length, name)
}

// grams is the mass of a ring between two radii, in g.
func grams(outer, inner, length, density float64) float64 {
	return math.Pi * (outer*outer - inner*inner) * length * density / 1000
}

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	must(os.MkdirAll("parts", 0o755))

	// The liner is joined after the resin, so what the two share is
	// brass: it is a whole rod, in a barrel with a hole.
	barrel := api.New()
	rod(barrel, 6, 60, "resin").SetDensity(resin)
	rod(barrel, 4, 60, "liner").SetDensity(brass)
	bore := rod(barrel, 3, 60, "bore")
	bore.SetCombine(api.Difference)
	r := bore.Analyze().MassProperties()
	for _, m := range r.Parts[0].Materials {
		fmt.Printf("barrel: %.0f mm³ at %g g/cm³, %.2f g\n", m.Volume, m.Density, m.Mass)
	}
	barrelMass := grams(6, 4, 60, resin) + grams(4, 3, 60, brass)
	near("the barrel", r.Mass, barrelMass)
	must(barrel.File.Save(filepath.Join("parts", "barrel.tlspr")))

	tip := api.New()
	rod(tip, 6, -10, "tip").SetDensity(steel)
	must(tip.File.Save(filepath.Join("parts", "tip.tlspr")))
	tipMass := grams(6, 0, 10, steel)

	pen := api.New()
	for _, name := range []string{"barrel", "tip"} {
		_, err := pen.Assembly.LinkAt(filepath.Join("parts", name+".tlspr"), "")
		must(err)
	}
	must(pen.File.Save(filepath.Join("parts", "pen.tlspr")))

	doc := api.Current()
	link, err := doc.Assembly.LinkAt(filepath.Join("parts", "pen.tlspr"), "")
	must(err)
	mean, several := link.AsLink().FileDensity()
	r = link.Analyze().MassProperties()
	fmt.Printf("the pen: %.2f g, %.2f g/cm³ in the mean, centre %.2f mm up\n", r.Mass, mean, r.CenterOfMass.Z)
	near("the pen", r.Mass, barrelMass+tipMass)
	if !several || link.Density() != 0 {
		fmt.Fprintln(os.Stderr, "the pen's densities are not its file's")
		os.Exit(1)
	}
	for _, it := range doc.Assembly.BillOfMaterials() {
		fmt.Printf("%d %s, %.2f g\n", it.Count, it.Part, it.Mass)
	}

	link.SetDensity(resin) // a printed model of the pen
	printed := link.Analyze().MassProperties().Mass
	fmt.Printf("printed in resin: %.2f g\n", printed)
	near("printed", printed, grams(6, 3, 60, resin)+grams(6, 0, 10, resin))
	link.SetDensity(0) // what its file says again
	near("the pen again", link.Analyze().MassProperties().Mass, barrelMass+tipMass)

	if write {
		must(doc.File.Save("materials.tlspr"))
	}
}
