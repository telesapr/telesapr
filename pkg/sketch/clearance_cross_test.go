package sketch_test

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// lathed lathes the closed outline pts, in the XZ plane, about the z
// axis.
func lathed(d *api.Doc, name string, pts ...api.Vec) api.Group {
	lo, hi := pts[0].Z, pts[0].Z
	for _, p := range pts {
		lo, hi = math.Min(lo, p.Z), math.Max(hi, p.Z)
	}
	d.Features.SketchIn(d.Workplane("ZX"), name+"-profile")
	axis := d.Sketch.Line(api.V(0, 0, lo), api.V(0, 0, hi))
	axis.SetConstruction(true)
	d.Sketch.Polyline(true, pts...)
	return d.Features.Lathe(axis, name)
}

func rz(r, z float64) api.Vec { return api.V(r, 0, z) }

// rod is the outline of a cylinder of radius r from z0 to z1.
func rodOutline(r, z0, z1 float64) []api.Vec {
	return []api.Vec{rz(0, z0), rz(r, z0), rz(r, z1), rz(0, z1)}
}

// steppedBarrel is a barrel 97 long bored 3.05 in radius at its top,
// down to a step at 19.8 into a narrower bore.
var steppedBarrel = []api.Vec{
	rz(0, -62), rz(6.4, -62), rz(6.4, 0), rz(4.8, 0), rz(4.8, 34.7), rz(3.05, 34.7),
	rz(3.05, 19.8), rz(1.75, 19.8), rz(1.75, 13), rz(0, 13),
}

// linkedOutlines links, at a chord tolerance of pct, a part turned from
// each outline and saved by itself, at a new document's tolerance.
func linkedOutlines(t *testing.T, pct float64, outlines ...[]api.Vec) *api.Doc {
	t.Helper()
	dir := t.TempDir()
	d := api.New()
	d.Edit.SetChordTolerance(pct)
	for i, pts := range outlines {
		p := api.New()
		name := fmt.Sprintf("part%d", i)
		lathed(p, name, pts...)
		file := filepath.Join(dir, name+".tlspr")
		if err := p.File.Save(file); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Assembly.LinkAt(file, name); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// A rod 0.05 clear all round of a bore that ends in a step: the gap is
// that within what it says it may be off, at every chord tolerance. The
// linked barrel kept the points its curves were saved with, cut at its
// own tolerance, coarser than the assembly's: its mesh cut 0.06 into the
// bore where it ends on the step, and the gap was 0, give or take 0.016.
func TestClearanceInASteppedBore(t *testing.T) {
	t.Parallel()
	for _, pct := range []float64{0.2, 0.1, 0.05, 0.02, 0.01, 0.005} {
		cs := linkedOutlines(t, pct, steppedBarrel, rodOutline(3, 20, 34)).Assembly.Clearances(0.2)
		if len(cs) != 1 {
			t.Errorf("at %g %%: %d gaps: %+v", pct, len(cs), cs)
			continue
		}
		c := cs[0]
		if math.Abs(c.Gap-0.05) > c.Tolerance+1e-9 {
			t.Errorf("at %g %%: a gap of %g ± %g, want 0.05", pct, c.Gap, c.Tolerance)
		}
		if !c.Refined || math.Abs(c.Gap-0.05) > 1e-6 {
			t.Errorf("at %g %%: a gap of %g, refined %t, want it followed to 0.05", pct, c.Gap, c.Refined)
		}
	}
}

// The chord tolerance isn't what a mesh strays by where a curve runs out
// of segments: a rod and bore 400 across, a quarter of them cut into 7 at
// most, stray far further than the hundredth of a millimetre asked for,
// and the gap between them says so.
func TestClearanceToleranceOutOfSegments(t *testing.T) {
	t.Parallel()
	d := linkedOutlines(t, 0.001, []api.Vec{rz(200, 0), rz(300, 0), rz(300, 20), rz(200, 20)}, rodOutline(190, 5, 15))
	d.Edit.SetMaxSegments(7)
	cs := d.Assembly.Clearances(0)
	if len(cs) != 1 {
		t.Fatalf("%d gaps: %+v", len(cs), cs)
	}
	if c := cs[0]; math.Abs(c.Gap-10) > 1e-6 || c.Tolerance < 0.5 || c.Tolerance > 5 {
		t.Errorf("a gap of %g ± %g, want 10 with the meshes' stray", c.Gap, c.Tolerance)
	}
}

// Parts that touch or overlap are 0 apart, though their surfaces don't
// cross: a rod the size of its bore; one 0.03 larger, its ends short of
// the bore's, so that nothing of either goes through the other's face; a
// ball inside a block; and a block 0.05 clear of one wall of an inside
// corner and 0.02 into the other.
func TestClearanceOfPartsThatMeet(t *testing.T) {
	t.Parallel()
	for _, pct := range []float64{0.2, 0.1, 0.02} {
		for _, r := range []float64{3.05, 3.08} {
			cs := linkedOutlines(t, pct, steppedBarrel, rodOutline(r, 20, 34)).Assembly.Clearances(0.2)
			if len(cs) != 1 || cs[0].Gap > 1e-9 {
				t.Errorf("a rod of radius %g in a bore of 3.05 at %g %%: %+v, want a gap of 0", r, pct, cs)
			}
		}
	}

	d := linkedOutlines(t, 0.1, rodOutline(10, 0, 20), rodOutline(3, 8, 12))
	for _, below := range []float64{0, 0.2, 10} {
		cs := d.Assembly.Clearances(below)
		if len(cs) != 1 || cs[0].Gap != 0 || cs[0].PA != cs[0].PB {
			t.Errorf("a rod inside another, gaps below %g: %+v, want one of 0 at one point", below, cs)
			continue
		}
		if p := cs[0].PA; math.Hypot(p.X, p.Y) > 3+1e-6 || p.Z < 8-1e-6 || p.Z > 12+1e-6 {
			t.Errorf("a rod inside another, gaps below %g: at %v, not a point of both", below, p)
		}
	}

	d = api.New()
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(20, 0, 0), api.V(20, 5, 0), api.V(5, 5, 0), api.V(5, 20, 0), api.V(0, 20, 0))
	d.Features.Extrude(10, "corner").SetCombine(api.Assemble)
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(api.V(4.98, 5.05, 0), api.V(12, 12, 0))
	d.Features.Extrude(8, "block").SetCombine(api.Assemble)
	if cs := d.Assembly.Clearances(0); len(cs) != 1 || cs[0].Gap != 0 {
		t.Errorf("a block in a corner: %+v, want a gap of 0", cs)
	}
}

// A part deep inside another is 0 from it, past the gap asked for too,
// whatever the two are made of, shells or meshes, and where only one of
// the part's two solids is inside.
func TestClearanceOfAPartInside(t *testing.T) {
	t.Parallel()
	for _, mesh := range [][2]bool{{false, false}, {false, true}, {true, false}, {true, true}} {
		d := api.New()
		outer := block(d, 0, 0, 20, 20, 20)
		outer.SetTwoSided(true)
		outer.SetForceToMesh(mesh[0])
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(21, 5, 0), api.V(25, 15, 0))
		d.Sketch.Rect(api.V(5, 5, 0), api.V(15, 15, 0))
		pair := d.Features.Extrude(10, "pair")
		pair.SetTwoSided(true)
		pair.SetCombine(api.Assemble)
		pair.SetForceToMesh(mesh[1])
		for _, below := range []float64{0, 0.5, 2} {
			cs := d.Assembly.Clearances(below)
			if len(cs) != 1 || cs[0].Gap != 0 {
				t.Errorf("meshes %v, gaps below %g: %+v, want one of 0", mesh, below, cs)
				continue
			}
			if p := cs[0].PA; p != cs[0].PB || p.X < 5-1e-9 || p.X > 15+1e-9 || math.Abs(p.Z) > 5+1e-9 {
				t.Errorf("meshes %v, gaps below %g: at %v and %v, not a point of both", mesh, below, p, cs[0].PB)
			}
		}
		if cs := d.Assembly.ClearancesWithin(0.5); len(cs) != 1 || cs[0].Gap != 0 {
			t.Errorf("meshes %v, by solids: %+v, want the solid inside alone", mesh, cs)
		}
	}
}

// A rod in the lower of two discs that touch, linked as one part, is
// inside it, though the faces between the discs lie on each other; a ring
// in another's hollow is clear of it.
func TestClearanceInsideSolidsAndHollows(t *testing.T) {
	t.Parallel()
	e := api.New()
	lathed(e, "lower", rodOutline(30, 0, 10)...)
	lathed(e, "upper", rodOutline(30, 10, 20)...).SetCombine(api.Assemble)
	path := filepath.Join(t.TempDir(), "stack.tlspr")
	if err := e.File.Save(path); err != nil {
		t.Fatal(err)
	}
	d := api.New()
	if _, err := d.Assembly.LinkAt(path, "stack"); err != nil {
		t.Fatal(err)
	}
	lathed(d, "rod", rodOutline(2, 4, 6)...).SetCombine(api.Assemble)
	if cs := d.Assembly.Clearances(0.5); len(cs) != 1 || cs[0].Gap != 0 {
		t.Errorf("a rod in a stack: %+v, want a gap of 0", cs)
	}

	d = api.New()
	hollowRing(t, d)
	lathed(d, "inner", rz(9, 4), rz(11, 4), rz(11, 6), rz(9, 6)).SetCombine(api.Assemble)
	if cs := d.Assembly.Clearances(0); len(cs) != 1 || math.Abs(cs[0].Gap-2) > 1e-6 {
		t.Errorf("a ring in a hollow: %+v, want a gap of 2", cs)
	}
	if cs := d.Assembly.Clearances(0.5); len(cs) != 0 {
		t.Errorf("a ring in a hollow, gaps below 0.5: %+v, want none", cs)
	}
}
