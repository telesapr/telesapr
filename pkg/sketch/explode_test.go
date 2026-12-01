package sketch_test

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// A linked STL's triangles carry no face, yet hiding it from the list
// of parts leaves them out of what is shown, and PartMesh finds them,
// in the display and moved in the exploded view; the block's triangles
// are its own.
func TestHideAndLightMeshPart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cube := api.New()
	cube.Sketch.Rect(api.V(40, 0, 0), api.V(44, 4, 0))
	cube.Features.Extrude(4, "")
	stl := filepath.Join(dir, "cube.stl")
	if err := cube.File.Export(stl); err != nil {
		t.Fatal(err)
	}
	d := api.New()
	b := block(d, 0, 0, 10, 10, 10)
	mesh := linkPart(t, d, stl)
	mesh.SetCombine(api.Assemble)

	sk := d.Host().(*api.SketchHost).Sketch()
	g := sk.Group(mesh.H)
	g.GenerateDisplayItems(sk)
	whole := len(g.DisplayMesh.Triangles)
	if pm := sk.PartMesh(g, &g.DisplayMesh, mesh.H); pm == nil || len(pm.Triangles) != 12 {
		t.Fatalf("the STL part lights %v", pm)
	}
	if pm := sk.PartMesh(g, &g.DisplayMesh, b.H); pm == nil || len(pm.Triangles) != whole-12 {
		t.Errorf("the block lights %v of %d", pm, whole-12)
	}

	if err := sk.HidePart(mesh.H, true); err != nil {
		t.Fatal(err)
	}
	shown, _ := sk.ShownDisplay(g)
	if len(shown.Triangles) != whole-12 {
		t.Errorf("%d triangles shown with the STL hidden, want %d", len(shown.Triangles), whole-12)
	}
	for _, tr := range shown.Triangles {
		if tr.A.X > 39 {
			t.Fatalf("a triangle of the hidden STL shown at %v", tr.A)
		}
	}
	if err := sk.HidePart(mesh.H, false); err != nil {
		t.Fatal(err)
	}

	if err := sk.SetExplode(""); err != nil {
		t.Fatal(err)
	}
	m, _, parts, ok := sk.ExplodedDisplay(g)
	if !ok || len(parts) != 2 {
		t.Fatalf("exploded %v into %+v", ok, parts)
	}
	pm := sk.PartMesh(g, m, mesh.H)
	if pm == nil || len(pm.Triangles) != 12 {
		t.Fatalf("the moved STL lights %v", pm)
	}
	for _, tr := range pm.Triangles {
		if tr.A.X < 40+parts[1].Move.X-1e-6 {
			t.Fatalf("a lit triangle at %v, not where the STL is drawn", tr.A)
		}
	}
}

// The parts of triangles, a linked STL and a link forced to a mesh, are
// taken apart as the others are, and the lines and points of every
// part, and a cosmetic thread on one, go with it: the sketch a part is
// extruded from, a link's own points. A sketch after the assembly, the
// thread's, stays.
func TestExplodedViewMeshPartsAndSketches(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cube := api.New()
	cube.Sketch.Rect(api.V(40, 0, 0), api.V(44, 4, 0))
	cube.Features.Extrude(4, "")
	stl := filepath.Join(dir, "cube.stl")
	if err := cube.File.Export(stl); err != nil {
		t.Fatal(err)
	}
	boxPath := filepath.Join(dir, "box.tlspr")
	saveBox(t, boxPath, 4, 4)

	d := api.New()
	block(d, 0, 0, 10, 10, 10)
	besideSketch := d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(20, 0, 0), api.V(30, 10, 0))
	beside := d.Features.Extrude(10, "beside")
	beside.SetCombine(api.Assemble)
	mesh := linkPart(t, d, stl)
	mesh.SetCombine(api.Assemble)
	forced := linkPart(t, d, boxPath)
	forced.SetCombine(api.Assemble)
	forced.SetForceToMesh(true)
	d.Features.SketchIn(d.Workplane("XY"), "")
	rod := d.Sketch.Circle(api.V(-20, 5, 0), 3)
	rodPart := d.Features.Extrude(20, "rod")
	rodPart.SetCombine(api.Assemble)
	d.Features.Thread(rod, api.ThreadOptions{Designation: "M6", Length: 10, Cosmetic: true})

	sk := d.Host().(*api.SketchHost).Sketch()
	g := sk.Group(d.Active().H)
	g.GenerateDisplayItems(sk)
	if err := sk.SetExplode(""); err != nil {
		t.Fatal(err)
	}
	m, _, parts, ok := sk.ExplodedDisplay(g)
	if !ok || len(parts) != 5 {
		t.Fatalf("exploded %v into %d parts: %+v", ok, len(parts), parts)
	}
	if parts[2].Group != mesh.H || parts[2].Name != "cube" || parts[3].Group != forced.H || parts[3].Name != "box" {
		t.Fatalf("parts %+v", parts)
	}
	// The STL's cube, centred at (42, 2, 2), moves away from the
	// ground's centre (5, 5, 5) by that distance.
	want := geom.Vector{X: 37, Y: -3, Z: -3}
	if parts[2].Move.Minus(want).Magnitude() > 1e-9 {
		t.Errorf("the mesh moved by %v, want %v", parts[2].Move, want)
	}
	cubeAt := 0
	for _, tr := range m.Triangles {
		c := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
		if c.X > 77-1e-6 && c.X < 81+1e-6 && c.Y > -3-1e-6 && c.Y < 1+1e-6 && c.Z > -3-1e-6 && c.Z < 1+1e-6 {
			cubeAt++
		}
	}
	if cubeAt != 12 {
		t.Errorf("%d of the cube's 12 triangles where it moved to", cubeAt)
	}
	if parts[3].Move.Magnitude() < 1 {
		t.Errorf("the link forced to a mesh moved by %v", parts[3].Move)
	}

	for _, c := range []struct {
		name string
		h    core.HGroup
		want geom.Vector
	}{
		{"the block beside", beside.H, parts[1].Move},
		{"its sketch", besideSketch.H, parts[1].Move},
		{"the STL", mesh.H, parts[2].Move},
		{"the forced link", forced.H, parts[3].Move},
		{"the rod", rodPart.H, parts[4].Move},
	} {
		if mv, ok := sk.ExplodedMoveOf(g, c.h); !ok || mv.Minus(c.want).Magnitude() > 1e-9 {
			t.Errorf("%s's lines move by %v (%v), want %v", c.name, mv, ok, c.want)
		}
	}
	if mv, ok := sk.ExplodedMoveOf(g, d.Active().H); ok {
		t.Errorf("the thread's sketch moves by %v", mv)
	}
	bands := sk.ThreadBands(g.H)
	if len(bands) != 1 {
		t.Fatalf("%d threads", len(bands))
	}
	if mv := sk.ExplodedThreadMove(g, bands[0]); mv.Minus(parts[4].Move).Magnitude() > 1e-9 {
		t.Errorf("the thread moves by %v, want the rod's %v", mv, parts[4].Move)
	}

	sk.ClearExplode()
	if mv, ok := sk.ExplodedMoveOf(g, beside.H); ok {
		t.Errorf("the block beside's lines move by %v with the view off", mv)
	}
	if mv := sk.ExplodedThreadMove(g, bands[0]); mv != (geom.Vector{}) {
		t.Errorf("the thread moves by %v with the view off", mv)
	}
}

// An assembly of a ground block, a block beside it with a hole cut
// through it after the assembly, a pin standing in the ground's middle
// and a linked box: exploded, the ground stays, the block beside it and
// the link move away from the ground's centre by the factor times
// their distance, the pin, centred on the ground, goes up by its size,
// and the hole goes with its block. The model is not changed: its
// display mesh, its volume and its undo history are as before.
func TestExplodedView(t *testing.T) {
	t.Parallel()
	boxPath := filepath.Join(t.TempDir(), "box.tlspr")
	saveBox(t, boxPath, 4, 4)

	d := api.New()
	ground := block(d, 0, 0, 10, 10, 10)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(20, 0, 0), api.V(30, 10, 0))
	d.Features.Extrude(10, "beside").SetCombine(api.Assemble)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(4, 4, 0), api.V(6, 6, 0))
	d.Features.Extrude(10, "pin").SetCombine(api.Assemble)
	link := linkPart(t, d, boxPath)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(api.V(25, 5, 0), 2)
	hole := d.Features.Extrude(10, "hole")
	hole.SetCombine(api.Difference)
	volume := hole.Analyze().Check().Volume

	sk := d.Host().(*api.SketchHost).Sketch()
	// The box's centre where the link puts it.
	lp := sk.AssemblyParts(hole.H)[3]
	linkCentre := lp.Q.Rotate(geom.Vector{X: 2, Y: 2, Z: 2}).Plus(lp.Offset)
	g := sk.Group(hole.H)
	g.GenerateDisplayItems(sk)
	shown := len(g.DisplayMesh.Triangles)
	if _, _, _, ok := sk.ExplodedDisplay(g); ok {
		t.Fatal("exploded with the view off")
	}

	d.File.ForgetChanges()
	d.View.SetExplode("1.5")
	e := d.View.Explode()
	if !e.On || e.Factor != "1.5" || len(e.Parts) != 4 {
		t.Fatalf("exploded view %+v", e)
	}
	want := []geom.Vector{{}, {X: 30}, {Z: 1.5 * math.Sqrt(4+4+100)}, linkCentre.Minus(geom.Vector{X: 5, Y: 5, Z: 5}).ScaledBy(1.5)}
	for i, p := range e.Parts {
		if p.Move.Minus(want[i]).Magnitude() > 1e-9 {
			t.Errorf("part %d %s moved by %v, want %v", i, p.Name, p.Move, want[i])
		}
	}
	if e.Parts[0].Group.H != ground.H || e.Parts[3].Group.H != link.H {
		t.Errorf("parts %v and %v", e.Parts[0].Group, e.Parts[3].Group)
	}

	m, o, _, ok := sk.ExplodedDisplay(g)
	if !ok || len(m.Triangles) != shown || len(o.Outlines) == 0 {
		t.Fatalf("exploded display: %v, %d triangles of %d, %d outlines", ok, len(m.Triangles), shown, len(o.Outlines))
	}
	// The block beside, its hole with it, ends at x 30 + 30.
	if _, hi := meshBounds(m); math.Abs(hi.X-max(60, linkCentre.X+2+want[3].X)) > 1e-6 {
		t.Errorf("exploded bounds reach x %g", hi.X)
	}
	var holeAt int
	for _, tr := range m.Triangles {
		c := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
		if math.Abs(math.Hypot(c.X-55, c.Y-5)-2) < 0.1 && c.Z > 0 && c.Z < 10 {
			holeAt++
		}
	}
	if holeAt == 0 {
		t.Error("the hole did not move with its block")
	}

	if len(g.DisplayMesh.Triangles) != shown || math.Abs(hole.Analyze().Check().Volume-volume) > 1e-9 {
		t.Error("the exploded view changed the model")
	}
	if d.File.Unsaved() {
		t.Error("the exploded view counts as a change")
	}

	if err := sk.SetExplode("-1"); err == nil {
		t.Error("a negative factor taken")
	}
	if err := sk.SetExplode("nonsense("); err == nil {
		t.Error("a bad factor taken")
	}
	d.View.ClearExplode()
	if e := d.View.Explode(); e.On || len(e.Parts) != 0 {
		t.Errorf("off: %+v", e)
	}
}

// One solid is no assembly: nothing is exploded.
func TestExplodedViewOfOnePart(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := block(d, 0, 0, 10, 10, 10)
	d.View.SetExplode("")
	sk := d.Host().(*api.SketchHost).Sketch()
	g := sk.Group(b.H)
	g.GenerateDisplayItems(sk)
	if _, _, parts, ok := sk.ExplodedDisplay(g); ok || len(parts) != 0 {
		t.Errorf("one part exploded: %v", parts)
	}
}
