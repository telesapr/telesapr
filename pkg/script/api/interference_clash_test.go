package api

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"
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
			least: []float64{15, 21}, most: []float64{17.5, 24}},
		{name: "coarse, other turns", o: ThreadOptions{Clearance: -0.05}, tol: 0.1, turns: []string{"180", "315", "360"},
			least: []float64{12, 26, 31}, most: []float64{14, 30, 36}, slow: true},
		{name: "fine", o: ThreadOptions{Clearance: -0.05}, tol: 0.02, turns: []string{"180", "225", "270", "315", "360"},
			least: []float64{12, 15, 21, 26, 31}, most: []float64{14, 17, 23, 29, 35}, slow: true},
		{name: "classes", capClass: "6H", barrelClass: "6g", tol: 0.1, turns: []string{"0", "-720"}, slow: true},
		{name: "no clearance", tol: 0.1, turns: []string{"90", "225", "360"},
			least: []float64{0, 2.5, 22}, most: []float64{0, 3.5, 24.5}, slow: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if c.slow && testing.Short() {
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
