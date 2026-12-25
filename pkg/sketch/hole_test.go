package sketch_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// holeBlock is a block 60 by 40 by 20 standing on z = 0, with a sketch on
// its top at z = 20 holding the points at.
func holeBlock(t *testing.T, at ...api.Vec) (*api.Doc, api.Group) {
	t.Helper()
	d := api.New()
	d.Sketch.Rect(api.V(-30, -20, 0), api.V(30, 20, 0))
	block := d.Features.Extrude(20, "")
	d.Features.SketchOnFace(block.Solid().FaceAt(api.V(0, 0, 20)), "")
	for _, p := range at {
		d.Sketch.Point(p)
	}
	return d, block
}

// drillTip is the volume of a drill's point of the angle, r wide.
func drillTip(r, angle float64) float64 {
	return math.Pi * r * r * r / math.Tan(angle*math.Pi/360) / 3
}

// checkHoles sees that the holes g took want mm³ from a block of 48000
// and left it sound.
func checkHoles(t *testing.T, g api.Group, want float64) {
	t.Helper()
	if p := g.Problem(); p != "" {
		t.Fatal(p)
	}
	r := g.Analyze().Check()
	if !r.Sound() || !nearRel(60*40*20-r.Volume, want, 0.05) {
		t.Fatalf("%s, taken %g, want %g", r.String(), 60*40*20-r.Volume, want)
	}
}

// TestHoleKinds drills a block through and blind, plain, counterbored and
// countersunk, each the volume it should be, and comes back from the file
// and from undo as it was.
func TestHoleKinds(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t, api.V(-15, 0, 20), api.V(15, 0, 20))
	step(d)
	before := saved(t, d)
	g := d.Features.Hole(8, 0, "")
	through := math.Pi * 16 * 20
	checkHoles(t, g, 2*through)
	undoRedo(t, d, before)
	h := g.AsHole()

	h.SetDepth(10)
	d.Edit.Regen()
	checkHoles(t, g, 2*(math.Pi*16*10+drillTip(4, 118)))
	h.SetTip(0)
	d.Edit.Regen()
	checkHoles(t, g, 2*math.Pi*16*10)

	h.SetCounterbore(14, 6)
	d.Edit.Regen()
	checkHoles(t, g, 2*(math.Pi*16*10+math.Pi*(49-16)*6))
	if kind, dia, deep := h.Head(); kind != "counterbore" || dia != 14 || deep != 6 {
		t.Fatalf("head %s %g %g", kind, dia, deep)
	}
	// The cone is 4 deep, from 16 wide to 8.
	h.SetCountersink(16, 90)
	h.SetDepth(0)
	d.Edit.Regen()
	cone := math.Pi * 4 / 3 * (64 + 32 + 16)
	checkHoles(t, g, 2*(cone+math.Pi*16*16))

	if err := g.SetExpr(sketch.GroupCopies, "3+3"); err != nil {
		t.Fatal(err)
	}
	d.Edit.Regen()
	back := roundTrip(t, d).Group(g.Name())
	if back.Kind() != "hole" || back.AsHole().Diameter() != 6 || back.Expr(sketch.GroupCopies) != "3+3" {
		t.Fatalf("reopened: %s, %g", back.Kind(), back.AsHole().Diameter())
	}
	if kind, dia, angle := back.AsHole().Head(); kind != "countersink" || dia != 16 || angle != 90 {
		t.Fatalf("reopened: head %s %g %g", kind, dia, angle)
	}
	if got := g.Solid().FaceAt(api.V(-15, 3, 10)).Name(); !strings.HasPrefix(got, "wall of the hole of ") {
		t.Fatalf("the hole's wall is named %q", got)
	}
	for _, e := range g.Solid().Edges() {
		if e.Name() == "" {
			t.Fatal("an edge with no name")
		}
	}
}

// TestHoleSizeSweep drills pairs of holes of every kind at sizes,
// tolerances and places across a block, each sound and of its volume.
func TestHoleSizeSweep(t *testing.T) {
	t.Parallel()
	for _, tol := range []float64{0.5, 0.1} {
		for _, kind := range []string{"plain", "counterbore", "countersink"} {
			for _, dia := range []float64{3.4, 4.3, 6.6, 9} {
				for _, tip := range []float64{118, 90, 0} {
					for _, x := range []float64{0, 3.7} {
						t.Run(fmt.Sprintf("%g/%s/%g/%g/%g", tol, kind, dia, tip, x), func(t *testing.T) {
							t.Parallel()
							d, _ := holeBlock(t, api.V(x, 1.3, 20), api.V(x-20, -2.1, 20))
							d.Edit.SetChordTolerance(tol)
							g := d.Features.Hole(dia, 12, "")
							r, head := dia/2, dia*0.95
							one := math.Pi * r * r * 12
							switch kind {
							case "counterbore":
								g.AsHole().SetCounterbore(2*head, 4)
								one += math.Pi * (head*head - r*r) * 4
							case "countersink":
								g.AsHole().SetCountersink(2*head, 90)
								k := head - r
								one += math.Pi*k/3*(head*head+head*r+r*r) - math.Pi*r*r*k
							}
							if g.AsHole().SetTip(tip); tip > 0 {
								one += drillTip(r, tip)
							}
							d.Edit.Regen()
							checkHoles(t, g, 2*one)
						})
					}
				}
			}
		}
	}
}

// TestHoleForScrew sizes holes for screws and their heads, and says so
// until the diameter is another.
func TestHoleForScrew(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t, api.V(0, 0, 20))
	g := d.Features.HoleFor("M6", "", 0, "")
	h := g.AsHole()
	if s, f := h.Size(); h.Diameter() != 6.6 || s != "M6" || f != "medium" {
		t.Fatalf("%g for %q %q", h.Diameter(), s, f)
	}
	h.SetCounterbore(0, 0)
	if kind, dia, deep := h.Head(); kind != "counterbore" || dia != 11 || deep != 6 {
		t.Fatalf("head %s %g %g", kind, dia, deep)
	}
	h.SetSize("M8", "fine")
	if _, dia, deep := h.Head(); h.Diameter() != 8.4 || dia != 15 || deep != 8 {
		t.Fatalf("for M8: %g, head %g %g", h.Diameter(), dia, deep)
	}
	h.SetCountersink(0, 0)
	if _, dia, angle := h.Head(); dia != 17.92 || angle != 90 {
		t.Fatalf("sunk head %g %g", dia, angle)
	}
	h.SetDiameter(9.2)
	if s, _ := h.Size(); s != "" {
		t.Fatalf("still for %s", s)
	}
	h.SetPlain()
	d.Edit.Regen()
	checkHoles(t, g, math.Pi*4.6*4.6*20)
}

// TestHolePlaces passes over a construction point and one drawn twice,
// joins holes that run into each other, and follows a point taken away.
func TestHolePlaces(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t, api.V(-20, 0, 20), api.V(-20, 0, 20))
	d.Sketch.Point(api.V(0, 0, 20)).SetConstruction(true)
	a := d.Sketch.Point(api.V(10, 0, 20))
	d.Sketch.Point(api.V(16, 0, 20))
	g := d.Features.Hole(10, 0, "")
	one := math.Pi * 25 * 20
	// Two circles of radius 5 whose centres are 6 apart.
	lens := 20 * (2*25*math.Acos(0.6) - 3*8)
	checkHoles(t, g, 3*one-lens)
	name := ""
	for _, f := range g.Solid().Faces() {
		if f == g.Solid().FaceAt(api.V(-20, 5, 10)) {
			name = f.Name()
		}
	}
	a.Delete()
	d.Edit.Regen()
	checkHoles(t, g, 2*one)
	if got := g.Solid().FaceAt(api.V(-20, 5, 10)).Name(); name == "" || got != name {
		t.Fatalf("the hole's wall was %q and is %q", name, got)
	}
}

// TestHoleSide drills from under a block as from over it, and says so
// where the solid is on the other side.
func TestHoleSide(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Sketch.Rect(api.V(-30, -20, 0), api.V(30, 20, 0))
	d.Features.Extrude(20, "")
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Point(api.V(0, 0, 0))
	g := d.Features.Hole(8, 0, "")
	checkHoles(t, g, math.Pi*16*20)
	if !g.AsHole().Flipped() {
		t.Fatal("drilled away from the solid")
	}
	g.AsHole().SetFlipped(false)
	d.Edit.Regen()
	if p := g.Problem(); !strings.Contains(p, "other side") {
		t.Fatalf("problem %q", p)
	}
	if v := g.Analyze().Check().Volume; !nearRel(v, 48000, 1e-9) {
		t.Fatalf("the solid so far did not pass through: %g", v)
	}
}

// TestHoleMesh drills a solid made of triangles.
func TestHoleMesh(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t, api.V(0, 0, 20))
	g := d.Features.Hole(8, 0, "")
	forceToMesh(d, g)
	checkHoles(t, g, math.Pi*16*20)
}

// TestHoleCopies repeats a hole.
func TestHoleCopies(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t, api.V(-20, 0, 20))
	d.Features.Hole(6, 0, "")
	g := d.Features.Translate(4, api.V(12, 0, 0), "")
	checkHoles(t, g, 4*math.Pi*9*20)
}

func TestHoleRefusals(t *testing.T) {
	t.Parallel()
	d, _ := holeBlock(t)
	refused := func(what, want string, f func()) {
		t.Helper()
		defer func() {
			t.Helper()
			err, ok := recover().(error)
			if !ok || !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: %v, want an error saying %q", what, err, want)
			}
		}()
		f()
	}
	refused("no point", "no points", func() { d.Features.Hole(5, 0, "") })
	d.Sketch.Point(api.V(0, 0, 20))
	refused("no diameter", "diameter must be more", func() { d.Features.Hole(0, 0, "") })
	refused("a depth below 0", "depth must be more", func() { d.Features.Hole(5, -1, "") })
	refused("no such fit", "unknown fit", func() { d.Features.HoleFor("M5", "snug", 0, "") })
	refused("no such size", "no clearance hole", func() { d.Features.HoleFor("M7.5x1", "fine", 0, "") })
	h := d.Features.Hole(5, 8, "").AsHole()
	refused("a head narrower than nothing", "wide and deep", func() { h.SetCounterbore(-1, 2) })
	refused("a flat countersink", "between 0 and 180", func() { h.SetCountersink(10, 180) })
	refused("a tip past flat", "between 0", func() { h.SetTip(200) })
	h.SetCounterbore(4, 2)
	d.Edit.Regen()
	if p := d.Group("hole").Problem(); !strings.Contains(p, "must be more than the hole's") {
		t.Fatalf("problem %q", p)
	}
	h.SetCounterbore(9, 9)
	d.Edit.Regen()
	if p := d.Group("hole").Problem(); !strings.Contains(p, "only 8 mm") {
		t.Fatalf("problem %q", p)
	}
	empty := api.New()
	empty.Sketch.Point(api.V(0, 0, 0))
	refused("no solid", "no solid", func() { empty.Features.Hole(5, 0, "") })
}
