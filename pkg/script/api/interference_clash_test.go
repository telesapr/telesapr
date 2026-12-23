package api

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// savedCapAndBarrel saves a cap and a barrel threaded for each other with the
// options o and class each, a pen's, and gives their files.
func savedCapAndBarrel(t *testing.T, o ThreadOptions, capClass, barrelClass string) (capFile, barrelFile string) {
	t.Helper()
	turned := func(d *Doc, pts ...Vec) Group {
		d.Features.SketchIn(d.Workplane("ZX"), "profile")
		axis := d.Sketch.Line(V(0, 0, -5), V(0, 0, 80))
		axis.SetConstruction(true)
		d.Sketch.Polyline(true, pts...)
		return d.Features.Lathe(axis, "body")
	}
	save := func(d *Doc, name string) string {
		file := filepath.Join(t.TempDir(), name)
		if err := d.File.Save(file); err != nil {
			t.Fatal(err)
		}
		return file
	}
	c := New()
	body := turned(c, V(5.2, 0, 0), V(6.75, 0, 0), V(6.75, 0, 60), V(0, 0, 60), V(0, 0, 57), V(5.2, 0, 57))
	o.Length, o.Class = 6, capClass
	c.Features.ThreadOnFace(body.Solid().FaceAt(V(5.2, 0, 20)), o)
	b := New()
	body = turned(b, V(0, 0, -20), V(4.6, 0, -20), V(4.6, 0, -6), V(6, 0, -6), V(6, 0, 1), V(0, 0, 1))
	o.Length, o.FullLength, o.Class = 0, true, barrelClass
	b.Features.ThreadOnFace(body.Solid().FaceAt(V(6, 0, -3)), o)
	return save(c, "cap.tlspr"), save(b, "barrel.tlspr")
}

// axisRim is a circle of g about the z axis.
func axisRim(g Group) (c Entity) {
	for _, e := range g.Entities() {
		if e.Kind() == "circle" && math.Abs(e.Center().Pos().X) < 1e-6 {
			c = e
		}
	}
	return c
}

// A cap and a barrel of three starts, threads a twentieth of a
// millimetre too large for each other, screwed together: they collide at
// every turn, whether the Boolean of their shells succeeds, at a fine
// chord tolerance, or fails, at the coarse one a new document has, whose
// meshes share no thicker a skin than parts that touch would. With
// classes 6g and 6H, two turns out, nothing does; with a clearance of 0
// the flanks lie on each other and share nothing, and from half a turn
// on the barrel's end runs into the cap past its thread.
func TestInterferencesOfACapAndBarrel(t *testing.T) {
	t.Parallel()
	const designation = "M12xPh4.5P1.5"
	for _, c := range []struct {
		name        string
		o           ThreadOptions
		capClass    string
		barrelClass string
		tol         float64
		turns       []string
		least, most []float64
		slow        bool
	}{
		{name: "coarse", o: ThreadOptions{Clearance: -0.05}, tol: 0.1, turns: []string{"225", "270"},
			least: []float64{18.5, 24.5}, most: []float64{21, 27.5}},
		{name: "coarse, other turns", o: ThreadOptions{Clearance: -0.05}, tol: 0.1, turns: []string{"180", "315", "360"},
			least: []float64{13, 30, 36}, most: []float64{15, 34, 41}, slow: true},
		{name: "fine", o: ThreadOptions{Clearance: -0.05}, tol: 0.02, turns: []string{"180", "225", "270", "315", "360"},
			least: []float64{13, 18.5, 24.5, 30, 36}, most: []float64{15, 20.5, 26.5, 33, 39}, slow: true},
		{name: "classes", capClass: "6H", barrelClass: "6g", tol: 0.1, turns: []string{"0", "-720"}, slow: true},
		{name: "no clearance", tol: 0.1, turns: []string{"90", "225", "360"},
			least: []float64{0, 6.7, 26}, most: []float64{0, 7.7, 28.5}, slow: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if c.slow && sweep.Thin() {
				t.Skip("the Booleans of two threads at each turn")
			}
			c.o.Designation, c.o.LevelStarts = designation, true
			capFile, barrelFile := savedCapAndBarrel(t, c.o, c.capClass, c.barrelClass)
			d := New()
			d.Edit.SetChordTolerance(c.tol)
			barrel, err := d.Assembly.LinkAt(barrelFile, "barrel")
			if err != nil {
				t.Fatal(err)
			}
			lid, err := d.Assembly.LinkAt(capFile, "cap")
			if err != nil {
				t.Fatal(err)
			}
			lid.AsLink().SetOffset(V(0, 0, -4))
			d.Sketch.Anywhere3D()
			mate := d.Assembly.Screw(axisRim(barrel), axisRim(lid), 0)
			for i, turn := range c.turns {
				if err := d.Params.Set(mate.Turn, turn); err != nil {
					t.Fatal(err)
				}
				found, _ := d.Assembly.Interferences()
				at := fmt.Sprintf("turned %s: %+v", turn, found)
				if c.most == nil || c.most[i] == 0 {
					if len(found) != 0 {
						t.Errorf("%s, want none", at)
					}
					continue
				}
				if len(found) != 1 || found[0].Failed || found[0].Volume < c.least[i] || found[0].Volume > c.most[i] {
					t.Errorf("%s, want one of %g to %g mm³", at, c.least[i], c.most[i])
				}
			}
		})
	}
}

// threadedPair saves a screw and a nut of designation des with threads
// as screw and nut say, on a shank of radius r with a shoulder at z 0
// and in a hole of radius bore whose end is at -0.1, each length along,
// and returns a drawing of the two mated at the chord tolerance asked
// for, and what interferes there with the nut turned.
func threadedPair(t *testing.T, r, bore, length float64, screw, nut ThreadOptions) func(tol float64) func(turn string) []Interference {
	t.Helper()
	linked := linkedPair(t, r, bore, length, screw, nut)
	return func(tol float64) func(turn string) []Interference {
		d, _, _, turned := linked(tol)
		return func(turn string) []Interference {
			turned(turn)
			found, _ := d.Assembly.Interferences()
			return found
		}
	}
}

// linkedPair is the drawing of threadedPair, with the groups of the two
// parts and what turns the nut.
func linkedPair(t *testing.T, r, bore, length float64, screw, nut ThreadOptions) func(tol float64) (d *Doc, gs, gn Group, turned func(turn string)) {
	t.Helper()
	part := func(name string, at float64, o ThreadOptions, profile ...Vec) string {
		d := New()
		d.Features.SketchIn(d.Workplane("ZX"), "profile")
		axis := d.Sketch.Line(V(0, 0, -15), V(0, 0, 30))
		axis.SetConstruction(true)
		d.Sketch.Polyline(true, profile...)
		body := d.Features.Lathe(axis, "body")
		o.FullLength = true
		d.Datums.Name("thread", d.Features.ThreadOnFace(body.Solid().FaceAt(V(at, 0, -length/2)), o).AsThread().Circle())
		file := filepath.Join(t.TempDir(), name+".tlspr")
		if err := d.File.Save(file); err != nil {
			t.Fatal(err)
		}
		return file
	}
	files := [][2]string{
		{part("screw", r, screw, V(0, 0, -length), V(r, 0, -length), V(r, 0, 0), V(r+1, 0, 0), V(r+1, 0, 30), V(0, 0, 30)), "screw"},
		{part("nut", bore, nut, V(bore, 0, -length-5), V(r+2, 0, -length-5), V(r+2, 0, -0.1), V(bore, 0, -0.1)), "nut"},
	}
	return func(tol float64) (d *Doc, gs, gn Group, turned func(turn string)) {
		d = New()
		d.Edit.SetChordTolerance(tol)
		var err error
		if gs, err = d.Assembly.LinkAt(files[0][0], files[0][1]); err != nil {
			t.Fatal(err)
		}
		if gn, err = d.Assembly.LinkAt(files[1][0], files[1][1]); err != nil {
			t.Fatal(err)
		}
		d.Sketch.Anywhere3D()
		mate := d.Assembly.Screw(d.Datums.Get("screw.thread"), d.Datums.Get("nut.thread"), 0)
		return d, gs, gn, func(turn string) {
			if err := d.Params.Set(mate.Turn, turn); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A screw and a nut of M9x0.75, 6g and 6H, screwed together at chord
// tolerances wider than the gap between their threads, where chords of
// the one pass through the other: the Boolean of their shells kept faces
// of both that share nothing, a solid that isn't closed, with a volume of
// 110 mm³ between threads free of each other, and of half as much again
// as is shared where the nut's end runs into the screw's shoulder. No
// answer says more than is shared, whether it is exact or marked
// approximate.
func TestInterferencesAtACoarseTolerance(t *testing.T) {
	t.Parallel()
	pair := threadedPair(t, 4.5, 4.1, 10,
		ThreadOptions{Designation: "M9x0.75", Class: "6g"}, ThreadOptions{Designation: "M9x0.75", Class: "6H"})
	// Turned back 200° the two are free; on by 100° the nut's end is 0.1
	// into the shoulder, 12.4 mm³ of it.
	for _, tol := range []float64{0.1, 0.2, 0.3, 0.5} {
		if sweep.Thin() && tol != 0.3 {
			continue
		}
		turned := pair(tol)
		if found := turned("-200"); len(found) != 0 {
			t.Errorf("at %g %%, free of each other: %+v", tol, found)
		}
		if found := turned("100"); len(found) != 1 || found[0].Failed || math.Abs(found[0].Volume-12.4) > 0.6 {
			t.Errorf("at %g %%, an end in the shoulder: %+v, want 12.4 mm³", tol, found)
		}
	}
}

// An M6x0.5 screw and nut each a little too large for the other, at a
// chord tolerance of 0.23 mm, nearly the height of the thread: every
// point of a ridge is as near its other flank as that, whose surface
// counted in how deep the point lies, and the pair was left out as only
// touching.
func TestInterferencesOfAFineThreadAtACoarseTolerance(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ clearance, least, most float64 }{{-0.02, 2, 4}, {-0.05, 7, 9.5}} {
		o := ThreadOptions{Designation: "M6x0.5", Clearance: c.clearance}
		found := threadedPair(t, 3, 2.73, 6, o, o)(0.5)("-200")
		if len(found) != 1 || found[0].Failed || found[0].Volume < c.least || found[0].Volume > c.most {
			t.Errorf("at a clearance of %g: %+v, want one of %g to %g mm³", c.clearance, found, c.least, c.most)
		}
	}
}
