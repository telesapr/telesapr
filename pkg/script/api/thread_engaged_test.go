package api

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// capAndBarrel saves a cap and a barrel with triple-start threads of
// the clearance given, and gives back what links them by a screw mate
// turned by so many degrees at the chord tolerance pct, and the shells
// of the two there.
func capAndBarrel(t *testing.T, clearance float64) func(turn, pct float64) (barrel, lid *srf.SShell) {
	t.Helper()
	lathe := func(d *Doc, pts ...Vec) Group {
		d.Features.SketchIn(d.Workplane("ZX"), "profile")
		axis := d.Sketch.Line(V(0, 0, -5), V(0, 0, 80))
		axis.SetConstruction(true)
		d.Sketch.Polyline(true, pts...)
		return d.Features.Lathe(axis, "body")
	}
	dir := t.TempDir()
	capFile, barrelFile := filepath.Join(dir, "cap.tlspr"), filepath.Join(dir, "barrel.tlspr")
	o := ThreadOptions{Designation: "M12xPh4.5P1.5", LevelStarts: true, Clearance: clearance}

	d := New()
	g := lathe(d, V(5.2, 0, 0), V(6.75, 0, 0), V(6.75, 0, 60), V(0, 0, 60), V(0, 0, 57), V(5.2, 0, 57))
	inside := o
	inside.Length = 6
	d.Features.ThreadOnFace(g.Solid().FaceAt(V(5.2, 0, 20)), inside)
	if err := d.File.Save(capFile); err != nil {
		t.Fatal(err)
	}
	d = New()
	g = lathe(d, V(0, 0, -20), V(4.6, 0, -20), V(4.6, 0, -6), V(6, 0, -6), V(6, 0, 1), V(0, 0, 1))
	o.FullLength = true
	d.Features.ThreadOnFace(g.Solid().FaceAt(V(6, 0, -3)), o)
	if err := d.File.Save(barrelFile); err != nil {
		t.Fatal(err)
	}

	rim := func(g Group) (c Entity) {
		for _, e := range g.Entities() {
			if e.Kind() == "circle" && math.Abs(e.Center().Pos().X) < 1e-6 {
				c = e
			}
		}
		return c
	}
	return func(turn, pct float64) (barrel, lid *srf.SShell) {
		t.Helper()
		sk := sketch.NewSketch()
		sk.NewFile()
		d := NewDoc(NewSketchHost(sk, ""))
		d.Edit.SetChordTolerance(pct)
		gb, err := d.Assembly.LinkAt(barrelFile, "barrel")
		if err != nil {
			t.Fatal(err)
		}
		gc, err := d.Assembly.LinkAt(capFile, "cap")
		if err != nil {
			t.Fatal(err)
		}
		gc.AsLink().SetOffset(V(0, 0, -4))
		d.Sketch.Anywhere3D()
		mate := d.Assembly.Screw(rim(gb), rim(gc), 0)
		if err := d.Params.Set(mate.Turn, fmt.Sprint(turn)); err != nil {
			t.Fatal(err)
		}
		gc.Solid()
		return &sk.Group(gb.H).ThisShell, &sk.Group(gc.H).ThisShell
	}
}

// requireEngaged checks that the Boolean made x sound, of volume want
// within tol of it.
func requireEngaged(t *testing.T, what string, x *srf.SShell, want, tol float64) {
	t.Helper()
	if x.BooleanFailed {
		t.Errorf("%s: the Boolean failed", what)
		return
	}
	var m srf.SMesh
	x.TriangulateInto(&m)
	if r := check.Solid(x, &m); !r.Sound() {
		t.Errorf("%s: %s", what, strings.Join(r.Faults(), "; "))
	}
	if v := m.CalculateVolume(); math.Abs(v-want) > tol*want {
		t.Errorf("%s: volume %.3f, want %.3f", what, v, want)
	}
}

// A cap and a barrel whose threads overlap by 0.05 mm, screwed one into
// the other: they share a ring between the cap's bore and the barrel's
// root cylinder 0.038 mm outside it, closer than the chord tolerance,
// where the two's chords cross though the trims are right. The Boolean
// is made at a finer tolerance there, which the result and what is made
// of it keep. The volumes are those at 0.02 %, where the chords never
// crossed.
func TestThreadsEngagedOverlapping(t *testing.T) {
	t.Parallel()
	engaged := capAndBarrel(t, -0.05)
	turns := map[float64]float64{225: 15.93, 270: 21.99, 360: 33.13}
	if testing.Short() {
		turns = map[float64]float64{225: 15.93}
	}
	for turn, want := range turns {
		barrel, lid := engaged(turn, 0.1)
		var x, u srf.SShell
		x.MakeFromIntersectionOf(barrel, lid)
		requireEngaged(t, fmt.Sprintf("%g, intersection", turn), &x, want, 0.03)
		u.MakeFromUnionOf(barrel, lid)
		vol := func(s *srf.SShell) float64 {
			var m srf.SMesh
			s.TriangulateInto(&m)
			return m.CalculateVolume()
		}
		requireEngaged(t, fmt.Sprintf("%g, union", turn), &u, vol(barrel)+vol(lid)-want, 0.02)

		// Moved, and joined with a part drawn at the coarse tolerance.
		var moved, far, both srf.SShell
		moved.MakeFromTransformationOf(&x, geom.Vector{X: 1}, geom.QuaternionFromAxisAngle(geom.Vector{Z: 1}, 0.3), 1)
		far.MakeFromTransformationOf(barrel, geom.Vector{X: 40}, geom.QuaternionFromAxisAngle(geom.Vector{Z: 1}, 0), 1)
		both.MakeFromUnionOf(&far, &moved)
		requireEngaged(t, fmt.Sprintf("%g, with another part", turn), &both, vol(barrel)+want, 0.02)
		if a, b := both.Tol.ChordTolMm(), barrel.Tol.ChordTolMm(); a >= b {
			t.Errorf("%g: the union's chord tolerance is %g, the parts' %g", turn, a, b)
		}
	}
}

// The same of clearance 0, whose flanks lie on each other and whose
// crests lie on the roots: the parts share only what the barrel's ridges
// meet of the cap past the thread's engagement. The volumes are where
// those of overlaps of 0.02 and 0.01 mm tend to.
func TestThreadsEngagedFaceToFace(t *testing.T) {
	t.Parallel()
	engaged := capAndBarrel(t, 0)
	for _, c := range []struct{ turn, pct, want float64 }{
		{225, 0.1, 2.94}, {225, 0.02, 2.94}, {270, 0.1, 9.47}, {315, 0.02, 16.3},
	} {
		if testing.Short() && (c.turn != 225 || c.pct != 0.1) {
			continue
		}
		barrel, lid := engaged(c.turn, c.pct)
		var x srf.SShell
		x.MakeFromIntersectionOf(barrel, lid)
		requireEngaged(t, fmt.Sprintf("%g at %g %%", c.turn, c.pct), &x, c.want, 0.02)
	}
	if testing.Short() {
		return
	}
	// The union would keep the gap between bore and root, closed turn by
	// turn along edges both parts share: it is refused, not made unsound.
	barrel, lid := engaged(225, 0.1)
	var u srf.SShell
	u.MakeFromUnionOf(barrel, lid)
	var m srf.SMesh
	u.TriangulateInto(&m)
	if r := check.Solid(&u, &m); !u.BooleanFailed && !r.Sound() {
		t.Error("the union is unsound and not said to have failed")
	}
}
