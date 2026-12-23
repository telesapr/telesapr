package api

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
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
// of it keep. The volumes are by rays cast through the two parts' own
// meshes at 0.01 %, with no Boolean. They hold for where the mate puts
// the cap, which is up to half a pitch along with the planes the ridges
// start in (startsClearOfJoins in pkg/sketch): other planes, other
// volumes.
func TestThreadsEngagedOverlapping(t *testing.T) {
	t.Parallel()
	engaged := capAndBarrel(t, -0.05)
	turns := map[float64]float64{225: 19.19, 270: 25.31, 360: 37.03}
	if sweep.Thin() {
		turns = map[float64]float64{225: 19.19}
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
// meet of the cap past the thread's engagement. The volumes are
// within 0.1 mm³ of those by rays, as TestThreadsEngagedOverlapping's.
func TestThreadsEngagedFaceToFace(t *testing.T) {
	t.Parallel()
	engaged := capAndBarrel(t, 0)
	for _, c := range []struct{ turn, pct, want float64 }{
		{225, 0.1, 7.20}, {225, 0.02, 7.20}, {270, 0.1, 13.94}, {315, 0.02, 20.67},
	} {
		if sweep.Thin() && (c.turn != 225 || c.pct != 0.1) {
			continue
		}
		barrel, lid := engaged(c.turn, c.pct)
		var x srf.SShell
		x.MakeFromIntersectionOf(barrel, lid)
		requireEngaged(t, fmt.Sprintf("%g at %g %%", c.turn, c.pct), &x, c.want, 0.02)
	}
	if sweep.Thin() {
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

// An M9x0.75 screw and nut clear of each other by less than the chord
// tolerance, the nut united with the screw, cut from it and intersected
// with it: chords of the one's crest pass through the other's flank, and
// from 0.2 % on the kernel kept whole flanks in a solid that wasn't
// closed, and didn't say so. Turned by -200° the two are free; by 100°
// the nut's end is 0.1 into the screw's shoulder, 12.38 mm³ of it.
func TestThreadsNearerThanTheTolerance(t *testing.T) {
	t.Parallel()
	linked := linkedPair(t, 4.5, 4.1, 10,
		ThreadOptions{Designation: "M9x0.75", Class: "6g"}, ThreadOptions{Designation: "M9x0.75", Class: "6H"})
	type near struct {
		tol    float64
		turn   string
		shared float64
	}
	// A case is all three Booleans, a second or two each.
	for _, c := range sweep.Pick([]near{
		{0.3, "-200", 0}, {0.2, "100", 12.38}, {0.5, "100", 12.38}, {0.3, "100", 12.38}, {0.5, "-200", 0}, {0.1, "-200", 0},
	}, 5) {
		t.Run(fmt.Sprintf("%g_%s", c.tol, c.turn), func(t *testing.T) {
			t.Parallel()
			_, screw, nut, turned := linked(c.tol)
			turned(c.turn)
			// Linked, the nut is put beside the screw, not joined with it.
			one, both := screw.Analyze().Check().Volume, nut.Analyze().Check().Volume
			made := func(how sketch.CombineAs) float64 {
				nut.SetCombine(how)
				r := nut.Analyze().Check()
				if nut.Problem() != "" || !r.Sound() {
					t.Errorf("combined as %d: %s, problem %q", how, r.String(), nut.Problem())
				}
				return r.Volume
			}
			union, less, shared := made(sketch.CombineUnion), made(sketch.CombineDifference), made(sketch.CombineIntersection)
			// Made at a finer tolerance than the parts, the solids are a
			// few thousandths larger.
			if math.Abs(shared-c.shared) > 0.1 || math.Abs(less+shared-one) > 0.005*one || math.Abs(union-less-(both-one)) > 0.005*one {
				t.Errorf("union %.2f, difference %.2f, intersection %.2f of %.2f and %.2f, want %.2f shared", union, less, shared, one, both-one, c.shared)
			}
		})
	}
}

// Screws and nuts whose trims are right at the chord tolerance asked for
// or near it, and whose flanks lie nearer each other than their chords
// sag: the meshes of their union crossed between the threads, at 8 edges
// to 2900, with nothing said, or the union was refused where that was so
// at finer tolerances too (the 4h screws in their 4H and 5H nuts at
// 0.5 %). The flanks are meshed finer there. Of 288 Booleans over six
// pairs, 0.1 to 0.5 % and four turns, 32 were unsound or refused before.
func TestCloseThreadsMeshedClear(t *testing.T) {
	t.Parallel()
	type pair struct {
		thread, screw, nut string
		r, bore, length    float64
		tol                float64
		turn               string
	}
	for _, c := range sweep.Pick([]pair{
		{"M9x0.75", "6g", "6H", 4.5, 4.1, 10, 0.2, "-200"},
		{"M9x0.75", "4h", "5H", 4.5, 4.1, 10, 0.2, "290"},
		{"M6", "4h", "4H", 3, 2.5, 8, 0.5, "37"},
		{"M9x0.75", "6g", "6H", 4.5, 4.1, 10, 0.2, "37"},
		{"M12xPh4.5P1.5", "6g", "6H", 6, 5.2, 10, 0.3, "37"},
		{"M9x0.75", "4h", "5H", 4.5, 4.1, 10, 0.5, "-200"},
		{"M30x0.75", "6g", "6H", 15, 14.6, 6, 0.2, "37"},
		{"M6", "6g", "6H", 3, 2.5, 8, 0.3, "290"},
	}, 5) {
		t.Run(fmt.Sprintf("%s_%s%s_%g_%s", c.thread, c.screw, c.nut, c.tol, c.turn), func(t *testing.T) {
			t.Parallel()
			_, screw, nut, turned := linkedPair(t, c.r, c.bore, c.length,
				ThreadOptions{Designation: c.thread, Class: c.screw}, ThreadOptions{Designation: c.thread, Class: c.nut})(c.tol)
			turned(c.turn)
			one, both := screw.Analyze().Check().Volume, nut.Analyze().Check().Volume
			made := func(how sketch.CombineAs) float64 {
				nut.SetCombine(how)
				r := nut.Analyze().Check()
				if nut.Problem() != "" || !r.Sound() {
					t.Errorf("combined as %d: %s, problem %q", how, r.String(), nut.Problem())
				}
				return r.Volume
			}
			union, less, shared := made(sketch.CombineUnion), made(sketch.CombineDifference), made(sketch.CombineIntersection)
			if math.Abs(less+shared-one) > 0.01*one || math.Abs(union-less-(both-one)) > 0.01*one {
				t.Errorf("union %.2f, difference %.2f, intersection %.2f of %.2f and %.2f", union, less, shared, one, both-one)
			}
		})
	}
}
