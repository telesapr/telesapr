package api

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// A STEP file of a box and a threaded rod given as triangles alone, read
// as a solid: the box keeps its faces, the rod is named and made of its
// triangles, and the whole is sound. Cut down the rod's axis, or beside
// it, the solid is closed or the Boolean is said to have failed, as it
// does for one such cut in seven: never open with nothing said.
func TestLinkStepFlatPart(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("a thread and four cuts through its triangles, some seconds of processor")
	}
	d := New()
	d.Sketch.Circle(V(0, 0, 0), 4.5)
	rod := d.Features.Extrude(5, "rod")
	g := d.Features.ThreadOnFace(rod.Solid().FaceAt(V(4.5, 0, 2)), ThreadOptions{Designation: "M9x1", Length: 3}).AsThread().Finished()
	volume := g.Analyze().Check().Volume
	var points, tris bytes.Buffer
	n := 0
	d.read(func(sk *sketch.Sketch) {
		group := g.get(sk)
		group.GenerateDisplayItems(sk)
		for _, tr := range group.DisplayMesh.Triangles {
			if n > 0 {
				points.WriteByte(',')
				tris.WriteByte(',')
			}
			for k, p := range []Vec{tr.A, tr.B, tr.C} {
				if k > 0 {
					points.WriteByte(',')
				}
				// Beside the box, which reaches from the origin.
				fmt.Fprintf(&points, "(%.9f,%.9f,%.9f)", p.X+100, p.Y, p.Z)
			}
			fmt.Fprintf(&tris, "(%d,%d,%d)", n+1, n+2, n+3)
			n += 3
		}
	})
	box, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "step", "shapes", "box.step"))
	if err != nil {
		t.Fatal(err)
	}
	end := strings.LastIndex(string(box), "ENDSEC;")
	text := string(box[:end]) + fmt.Sprintf("#90001=COORDINATES_LIST('',%d,(%s));\n"+
		"#90002=TRIANGULATED_FACE('',#90001,0,(),$,(),(%s));\n#90003=TESSELLATED_SOLID('rod',(#90002),$);\n",
		n, points.String(), tris.String()) + string(box[end:])
	path := filepath.Join(t.TempDir(), "two.step")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	back := New()
	l, err := back.Assembly.LinkStep(path, "two", true)
	if err != nil {
		t.Fatal(err)
	}
	if p := l.AsLink().Problem(); !strings.Contains(p, fmt.Sprintf("shape 2 is made of %d flat triangles", n/3)) {
		t.Errorf("problem %q", p)
	}
	r := l.Analyze().Check()
	if !r.Sound() || r.Faces != 6+n/3 || r.Volume < volume {
		t.Fatalf("linked: %s, want 6 faces and %d triangles", r.String(), n/3)
	}
	back.Features.SketchIn(back.Workplane("XY"), "")
	back.Sketch.Rect(V(0, -20, 0), V(20, 20, 0))
	cut := back.Features.Extrude(20, "cut")
	cut.SetCombine(Difference)
	offsets := []float64{0, 0.031, 0.7, 2.1}
	failed := 0
	for _, at := range offsets {
		// Off the bottom of the tool, so that no faces lie level.
		l.AsLink().SetOffset(V(-100-at, 0, 1))
		r := cut.Analyze().Check()
		if r.BooleanFailed {
			failed++
		} else if r.NakedEdges > 0 {
			t.Errorf("cut %g off the axis, open with nothing said: %s", at, r.String())
		}
	}
	if failed == len(offsets) {
		t.Error("no cut succeeded")
	}
}
