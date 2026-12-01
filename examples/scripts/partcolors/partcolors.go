// An assembly whose parts keep their names and colours in glTF, made by
// a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/partcolors/partcolors.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/partcolors/partcolors.go
//
// A blue plate and a grey pin are saved under parts/ and linked into an
// assembly, the pin beside the plate. The plate keeps its own colours. The pin's link is given a
// colour of its own (SetColor), which draws every face of the pin red
// whatever colours its file has; AsLink().Colored says so, and
// AsLink().ClearColor would give the pin its own grey back. The
// assembly exported as binary glTF has a node for each part, named for
// its link, "plate" and "pin", each in its colour, which Blender or a
// viewer lists apart. The script checks the names and saves
// partcolors.tlspr and partcolors.glb, unless given "-".
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	must(os.MkdirAll("parts", 0o755))

	p := api.New()
	p.Sketch.Rect(api.V(0, 0, 0), api.V(60, 40, 0))
	p.Features.Extrude(5, "plate").SetColor(60, 110, 200)
	must(p.File.Save(filepath.Join("parts", "plate.tlspr")))

	n := api.New()
	n.Sketch.Circle(api.V(0, 0, 0), 4)
	n.Features.Extrude(20, "pin").SetColor(150, 150, 150)
	must(n.File.Save(filepath.Join("parts", "pin.tlspr")))

	doc := api.Current()
	_, err := doc.Assembly.Link(filepath.Join("parts", "plate.tlspr"), "plate")
	must(err)
	pin, err := doc.Assembly.Link(filepath.Join("parts", "pin.tlspr"), "pin")
	must(err)
	pin.AsLink().Move(api.V(80, 20, 0))
	pin.SetColor(220, 40, 40)
	if !pin.AsLink().Colored() {
		fmt.Fprintln(os.Stderr, "the pin keeps its own colours")
		os.Exit(1)
	}

	dir := "."
	if !write {
		d, err := os.MkdirTemp("", "partcolors")
		must(err)
		dir = d
	}
	glb := filepath.Join(dir, "partcolors.glb")
	must(doc.File.Export(glb))
	b, err := os.ReadFile(glb)
	must(err)
	if !write {
		// Gone before any check below can exit.
		must(os.RemoveAll(dir))
	}
	if len(b) < 20 || string(b[:4]) != "glTF" {
		fmt.Fprintln(os.Stderr, "partcolors.glb is not binary glTF")
		os.Exit(1)
	}
	var gltf struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	// The JSON chunk's length, little-endian, after the 12 bytes of header.
	jl := int(b[12]) | int(b[13])<<8 | int(b[14])<<16 | int(b[15])<<24
	must(json.Unmarshal(b[20:20+jl], &gltf))
	var names []string
	for _, nd := range gltf.Nodes {
		names = append(names, nd.Name)
	}
	if strings.Join(names, " ") != "plate pin" {
		fmt.Fprintf(os.Stderr, "the glTF nodes are %q, want plate and pin\n", names)
		os.Exit(1)
	}
	fmt.Printf("glTF nodes: %s\n", strings.Join(names, ", "))
	if write {
		must(doc.File.Save("partcolors.tlspr"))
	}
}
