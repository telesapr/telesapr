package sketch_test

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// An assembly of three blocks (roadmap 16.10): the first made by an
// extrusion, the second assembled overlapping it by 2 x 10 x 10, the
// third assembled touching the second face to face. Only the first two
// interfere, by their shells, with the volume they share.
func TestInterferences(t *testing.T) {
	t.Parallel()
	d := api.New()
	block(d, 0, 0, 10, 10, 10)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(8, 0, 0), api.V(18, 10, 0))
	b := d.Features.Extrude(10, "second")
	b.SetCombine(api.Assemble)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(18, 0, 0), api.V(28, 10, 0))
	c := d.Features.Extrude(10, "third")
	c.SetCombine(api.Assemble)

	found, meshOnly := d.Assembly.Interferences()
	if len(meshOnly) != 0 || len(found) != 1 {
		t.Fatalf("%d interferences, %d mesh-only parts", len(found), len(meshOnly))
	}
	if f := found[0]; f.B.H != b.H || math.Abs(f.Volume-200) > 1e-6 {
		t.Errorf("%s and %s share %g mm³", f.A, f.B, f.Volume)
	}
	// A part linked twice, at one place: all its volume, though every
	// face lies on another.
	l := api.New()
	one, err := l.Assembly.Link("../../testdata/solid/chamfer-parameter.tlspr", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Assembly.Link("../../testdata/solid/chamfer-parameter.tlspr", ""); err != nil {
		t.Fatal(err)
	}
	want := one.Analyze().Check().Volume
	if found, _ := l.Assembly.Interferences(); len(found) != 1 || math.Abs(found[0].Volume-want) > 1e-3*want {
		t.Errorf("the part linked twice: %+v, want %g", found, want)
	}

	// Without the overlapping block, nothing.
	b.Delete()
	if found, _ := d.Assembly.Interferences(); len(found) != 0 {
		t.Errorf("%d interferences without the second block", len(found))
	}
}

// A bolted joint as a copied model draws one: a plate, its hole cut
// after it, a nut touching its underside and a shank through both, the
// shank filling the nut's hole exactly. Nothing interferes: the hole
// cut after the plate is a hole in the plate part, the nut only
// touches, though moved up it would cut a sliver of the plate, and the
// shank lies on the nut's hole, where the Boolean of their shells
// fails and their meshes share next to nothing.
func TestInterferencesOfABoltedJoint(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Sketch.Rect(api.V(-10, -10, 0), api.V(10, 10, 0))
	d.Features.Extrude(4, "plate").SetCombine(api.Assemble)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(api.V(0, 0, 0), 1.7)
	d.Features.Extrude(4, "hole").SetCombine(api.Difference)
	at := func(name string) {
		d.Features.SketchAt(above(d, -4), api.V(1, 0, 0), api.V(0, 1, 0), name)
	}
	at("nut profile")
	var hex []api.Vec
	for k := range 6 {
		a := float64(k) * math.Pi / 3
		hex = append(hex, api.V(3.2*math.Cos(a), 3.2*math.Sin(a), -4))
	}
	d.Sketch.Polyline(true, hex...)
	d.Sketch.Circle(api.V(0, 0, -4), 1.5)
	d.Features.Extrude(4, "nut").SetCombine(api.Assemble)
	at("shank profile")
	d.Sketch.Circle(api.V(0, 0, -4), 1.5)
	d.Features.Extrude(12, "shank").SetCombine(api.Assemble)

	found, _ := d.Assembly.Interferences()
	for _, f := range found {
		t.Errorf("%s and %s share %g mm³ (approximate %v)", f.A.Name(), f.B.Name(), f.Volume, f.Approximate)
	}
}

// A linked part that is an assembly of its own, of blocks standing in
// each other: a block assembled beside it shares volume with the one
// block it reaches.
func TestInterferencesOfALinkedAssembly(t *testing.T) {
	t.Parallel()
	sub := api.New()
	block(sub, 0, 0, 10, 10, 10)
	sub.Features.SketchIn(sub.Workplane("XY"), "")
	sub.Sketch.Rect(api.V(5, 0, 0), api.V(15, 10, 0))
	sub.Features.Extrude(10, "").SetCombine(api.Assemble)
	path := filepath.Join(t.TempDir(), "sub.tlspr")
	if err := sub.File.Save(path); err != nil {
		t.Fatal(err)
	}

	d := api.New()
	l, err := d.Assembly.Link(path, "sub")
	if err != nil {
		t.Fatal(err)
	}
	// The link comes in off the middle of the view: the block is put
	// where its pieces are, 2 into the second of them.
	lo, hi := l.Analyze().Bounds()
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(hi.X-2, lo.Y, 0), api.V(hi.X+8, hi.Y, 0))
	b := d.Features.Extrude(hi.Z-lo.Z, "beside")
	b.SetCombine(api.Assemble)
	found, _ := d.Assembly.Interferences()
	if len(found) != 1 || found[0].Failed || found[0].Approximate {
		t.Fatalf("interferences %+v", found)
	}
	if want := 2 * (hi.Y - lo.Y) * (math.Min(hi.Z, hi.Z-lo.Z) - math.Max(lo.Z, 0)); math.Abs(found[0].Volume-want) > 1e-6*want {
		t.Errorf("the block shares %g with the link, want %g", found[0].Volume, want)
	}
}

// An M8 screw and its nut, of clearance 0, linked side by side: in
// phase their ridges collide; 0.45 of a pitch along, the nut's ridges
// lie midway between the screw's and their flanks only touch. In phase
// the Boolean of their shells is made at a finer chord tolerance than
// the drawing's; 0.45 along it fails on the flanks lying on each other,
// and their surfaces tell what their meshes share from a skin. The volume,
// and that of a collision thinner than such a skin, are checked against
// the oracles of the two in pkg/check (TestInterferencesOfAThreadByOracle).
func TestInterferencesOfAThread(t *testing.T) {
	t.Parallel()
	d := api.New()
	if _, err := d.Assembly.Link("../../testdata/thread/screw_m8.tlspr", "screw"); err != nil {
		t.Fatal(err)
	}
	nut, err := d.Assembly.Link("../../testdata/thread/nut_m8.tlspr", "nut")
	if err != nil {
		t.Fatal(err)
	}
	found, _ := d.Assembly.Interferences()
	if len(found) != 1 || found[0].Failed || math.Abs(found[0].Volume-20.86) > 0.5 {
		t.Errorf("in phase: %+v, want 20.86 mm³", found)
	}
	nut.AsLink().Move(api.V(0, 0, 0.45*1.25))
	if found, _ := d.Assembly.Interferences(); len(found) != 0 {
		t.Errorf("0.45 of a pitch along, where the flanks touch: %+v", found)
	}
}
