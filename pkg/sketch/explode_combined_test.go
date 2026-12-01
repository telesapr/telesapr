package sketch_test

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// cubeFile writes a block to dir as an STL, a mesh, or as a model, a
// solid, and gives its path: the rectangle from a to b in workplane
// plane, extruded by depth.
func cubeFile(t *testing.T, dir string, mesh bool, plane string, a, b api.Vec, depth float64) string {
	t.Helper()
	d := api.New()
	d.Features.SketchIn(d.Workplane(plane), "")
	d.Sketch.Rect(a, b)
	d.Features.Extrude(depth, "")
	path := filepath.Join(dir, "cube.tlspr")
	if mesh {
		path = filepath.Join(dir, "cube.stl")
		if err := d.File.Export(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// areaIn is the area of the triangles of m whose centres are in the
// box from lo to hi.
func areaIn(m *srf.SMesh, lo, hi geom.Vector) float64 {
	const eps = 1e-6
	a := 0.0
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		c := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
		if c.X > lo.X-eps && c.X < hi.X+eps && c.Y > lo.Y-eps && c.Y < hi.Y+eps && c.Z > lo.Z-eps && c.Z < hi.Z+eps {
			a += tr.Area()
		}
	}
	return a
}

// meshArea is the area of m's triangles.
func meshArea(m *srf.SMesh) float64 {
	a := 0.0
	for i := range m.Triangles {
		a += m.Triangles[i].Area()
	}
	return a
}

var meshOrModel = map[bool]string{true: "stl", false: "model"}

// A link unioned with the parts before it, an STL or a model, is a
// part of its own in the exploded view: what is left of it, outside the
// block it is joined to, moves with it, the triangles the Boolean cut
// among them.
func TestExplodedViewUnionedLink(t *testing.T) {
	t.Parallel()
	for _, mesh := range []bool{true, false} {
		t.Run(meshOrModel[mesh], func(t *testing.T) {
			t.Parallel()
			path := cubeFile(t, t.TempDir(), mesh, "XZ", api.V(28, 0, 2), api.V(34, 0, 6), 4)
			d := api.New()
			block(d, 0, 0, 10, 10, 10)
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(api.V(20, -2, 0), api.V(30, 10, 0))
			d.Features.Extrude(10, "beside").SetCombine(api.Assemble)
			link, err := d.Assembly.LinkAt(path, "")
			if err != nil {
				t.Fatal(err)
			}
			link.SetCombine(api.Union)
			// The ground, the block beside and what is left of the cube.
			if v := link.Analyze().Check().Volume; math.Abs(v-1000-1200-64) > 1e-6 {
				t.Fatalf("volume %g", v)
			}

			sk := d.Host().(*api.SketchHost).Sketch()
			g := sk.Group(link.H)
			g.GenerateDisplayItems(sk)
			if err := sk.SetExplode(""); err != nil {
				t.Fatal(err)
			}
			m, _, parts, ok := sk.ExplodedDisplay(g)
			if !ok || len(parts) != 3 || parts[2].Group != link.H || parts[2].Name != "cube" {
				t.Fatalf("exploded %v into %+v", ok, parts)
			}
			// What is left of the cube, x 30 to 34, centred at (32, 2, 4).
			want := geom.Vector{X: 27, Y: -3, Z: -1}
			if parts[2].Move.Minus(want).Magnitude() > 1e-9 {
				t.Errorf("the link moved by %v, want %v", parts[2].Move, want)
			}
			mv := parts[2].Move
			lo, hi := geom.Vector{X: 30, Z: 2}, geom.Vector{X: 34, Y: 4, Z: 6}
			if a := areaIn(m, lo.Plus(mv), hi.Plus(mv)); math.Abs(a-80) > 1e-6 {
				t.Errorf("%g mm² of the cube where it moved to, want 80", a)
			}
			if a := areaIn(m, lo, hi); a > 1e-6 {
				t.Errorf("%g mm² of the cube left where it was", a)
			}
			if pm := sk.PartMesh(g, m, link.H); pm == nil || math.Abs(meshArea(pm)-80) > 1e-6 {
				t.Errorf("the moved link lights %v", pm)
			}
		})
	}
}

// A link cut from the parts before it, an STL or a model, is no part:
// the faces it leaves, the walls of a hole down a post, move with the
// post, though most are in the box of a smaller part, a tube round its
// foot.
func TestExplodedViewCutByLink(t *testing.T) {
	t.Parallel()
	for _, mesh := range []bool{true, false} {
		t.Run(meshOrModel[mesh], func(t *testing.T) {
			t.Parallel()
			path := cubeFile(t, t.TempDir(), mesh, "XY", api.V(19, 19, 0), api.V(21, 21, 0), 40)
			d := api.New()
			block(d, -30, 0, -20, 10, 10)
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(api.V(18, 18, 0), api.V(22, 22, 0))
			post := d.Features.Extrude(30, "post")
			post.SetCombine(api.Assemble)
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Rect(api.V(14, 14, 0), api.V(26, 26, 0))
			d.Sketch.Rect(api.V(16, 16, 0), api.V(24, 24, 0))
			d.Features.Extrude(12, "tube").SetCombine(api.Assemble)
			link, err := d.Assembly.LinkAt(path, "")
			if err != nil {
				t.Fatal(err)
			}
			link.SetCombine(api.Difference)
			// The ground, the post with its hole and the tube.
			if v := link.Analyze().Check().Volume; math.Abs(v-1000-480+120-960) > 1e-6 {
				t.Fatalf("volume %g", v)
			}

			sk := d.Host().(*api.SketchHost).Sketch()
			g := sk.Group(link.H)
			g.GenerateDisplayItems(sk)
			if err := sk.SetExplode("5"); err != nil {
				t.Fatal(err)
			}
			m, _, parts, ok := sk.ExplodedDisplay(g)
			if !ok || len(parts) != 3 || parts[1].Group != post.H {
				t.Fatalf("exploded %v into %+v", ok, parts)
			}
			mv := parts[1].Move
			// The walls, their centres off the post's ends.
			lo, hi := geom.Vector{X: 19, Y: 19, Z: 0.01}, geom.Vector{X: 21, Y: 21, Z: 29.99}
			if a := areaIn(m, lo.Plus(mv), hi.Plus(mv)); math.Abs(a-240) > 1e-6 {
				t.Errorf("%g mm² of the hole's walls moved with the post, want 240", a)
			}
			if a := areaIn(m, lo.Plus(parts[2].Move), hi.Plus(parts[2].Move)); a > 1e-6 {
				t.Errorf("%g mm² of the hole's walls moved with the tube", a)
			}
		})
	}
}
