package sketch_test

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// lineAt is g's line segment whose ends are both at y and z, where they
// are now.
func lineAt(t testing.TB, g api.Group, y, z float64) api.Entity {
	t.Helper()
	for _, e := range g.Entities() {
		if e.Kind() != "line" {
			continue
		}
		on := func(p api.Vec) bool { return math.Abs(p.Y-y) < 1e-6 && math.Abs(p.Z-z) < 1e-6 }
		if on(e.Start().Pos()) && on(e.End().Pos()) {
			return e
		}
	}
	t.Fatalf("%s has no line at y %g, z %g", g.Name(), y, z)
	return api.Entity{}
}

// barLink links a bar of 80 x 10 x 4 as a moving part.
func barLink(t testing.TB, d *api.Doc, name string) api.Group {
	t.Helper()
	b := api.New()
	b.Sketch.Rect(api.V(0, 0, 0), api.V(80, 10, 0))
	b.Sketch.Circle(api.V(5, 5, 0), 2)
	b.Sketch.Circle(api.V(25, 5, 0), 2)
	b.Features.Extrude(4, "")
	path := filepath.Join(t.TempDir(), "bar.tlspr")
	if err := b.File.Save(path); err != nil {
		t.Fatal(err)
	}
	g, err := d.Assembly.LinkAt(path, name)
	if err != nil {
		t.Fatal(err)
	}
	g.AsLink().SetMoves(true)
	return g
}

// slide puts bar g on the plate's edge at y -100, free along it only,
// and returns its edge there.
func slide(t testing.TB, tr *train, g api.Group) api.Entity {
	t.Helper()
	tr.d.Sketch.Anywhere3D()
	edge := lineAt(t, g, 0, 0)
	tr.d.Assembly.Cylindrical(lineAt(t, tr.plate, -100, 0), edge)
	lo, _ := endFaces(g)
	plo, _ := endFaces(tr.plate)
	tr.d.Assembly.Flush(plo, lo)
	tr.d.Edit.Regen()
	if !g.Solved() {
		t.Fatal("the slide isn't solved")
	}
	return edge
}

// A rack goes the length of the pinion's circle for a turn of it, as it
// rolls, the drive in steps or in one go; and with the drive on the rack
// the pinion turns, whole turns and all, and a gear on the pinion.
func TestRackMate(t *testing.T) {
	t.Parallel()
	for _, reversed := range []bool{false, true} {
		t.Run(fmt.Sprint("pinion drives, reversed ", reversed), func(t *testing.T) {
			t.Parallel()
			tr := newTrain(t, 0, 10)
			edge := slide(t, tr, barLink(t, tr.d, "rack"))
			c := tr.d.Assembly.Rack(tr.rims[0], edge, 0)
			c.SetOther(reversed)
			tr.d.Edit.Regen()
			if c.Expr() != "pi*20" || math.Abs(c.Value()-20*math.Pi) > 1e-9 {
				t.Errorf("travel %q, %g", c.Expr(), c.Value())
			}
			x0, a0 := edge.Start().Pos().X, tr.angle(0)
			for _, v := range []float64{100, 1080, 5000, -720, 0} {
				tr.set(t, v)
				tr.want(t, v, []float64{a0}, []float64{1})
				want := 10 * v * math.Pi / 180
				if reversed {
					want = -want
				}
				if got := edge.Start().Pos().X - x0; math.Abs(got-want) > 1e-5 {
					t.Fatalf("drive %g: the rack went %g, want %g", v, got, want)
				}
			}
		})
	}
	t.Run("rack drives", func(t *testing.T) {
		t.Parallel()
		tr := newTrain(t, -1, 10, 30)
		edge := slide(t, tr, barLink(t, tr.d, "rack"))
		tr.d.Assembly.Rack(edge, tr.rims[0], 60)
		tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 1, 3)
		at := tr.d.Constrain.Raw(core.ConstraintProjPtDistance, lineAt(t, tr.plate, -100, 0).Start(), edge.Start(),
			lineAt(t, tr.plate, -100, 0), api.Entity{}, false, false)
		x0 := edge.Start().Pos().X
		if err := tr.d.Params.Set("s", fmt.Sprint(at.Value())); err != nil {
			t.Fatal(err)
		}
		if err := at.SetExpr("s"); err != nil {
			t.Fatal(err)
		}
		tr.driven.Param = "s"
		tr.d.Edit.Regen()
		s0, from := at.Value(), []float64{tr.angle(0), tr.angle(1)}
		sign := 1.0
		tr.set(t, s0+10)
		if edge.Start().Pos().X < x0 {
			sign = -1
		}
		for _, mm := range []float64{20, 300, 45, 0} {
			tr.set(t, s0+mm)
			tr.want(t, mm, from, []float64{sign * 6, -sign * 2})
		}
	})
}

// A pinion rolls along a rack held still, turning as it goes: the turn is
// counted from the rack, and the travel from the pinion.
func TestPinionRollsAlongRack(t *testing.T) {
	t.Parallel()
	tr := newTrain(t, -1, 10)
	carriage := barLink(t, tr.d, "carriage")
	edge := slide(t, tr, carriage)
	d := tr.d
	pin, err := d.Assembly.LinkAt(discFile(t, t.TempDir(), 10), "pinion")
	if err != nil {
		t.Fatal(err)
	}
	pin.AsLink().SetMoves(true)
	d.Sketch.Anywhere3D()
	drive := d.Assembly.HingeDriven(circleAt(t, carriage, 2, edge.Start().Pos().X+5, 0), circleAt(t, pin, 2, anyX, 0))
	lo, _ := endFaces(pin)
	clo, _ := endFaces(carriage)
	d.Assembly.Flush(clo, lo)
	rim := circleAt(t, pin, 10, anyX, 0)
	d.Assembly.Rack(rim, lineAt(t, tr.plate, -100, 0), 0)
	d.Edit.Regen()
	x0 := rim.Center().Pos().X
	for _, v := range []float64{90, 1080, -360, 0} {
		if err := d.Params.Set(drive.Param, fmt.Sprint(v)); err != nil {
			t.Fatal(err)
		}
		d.Edit.Regen()
		// Above the line it rolls on, a pinion that turns anticlockwise goes
		// back.
		if got, want := rim.Center().Pos().X-x0, -10*v*math.Pi/180; !pin.Solved() || math.Abs(got-want) > 1e-5 {
			t.Fatalf("turned %g: it went %g, want %g (solved %v)", v, got, want, pin.Solved())
		}
	}
}

// A planet on an arm that carries it round a sun held still turns twice
// for once of the arm, and inside a ring held still the other way twice:
// both counted from the line of centres, which the arm turns.
func TestPlanetGear(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		teethA float64
		inside bool
		rate   float64
		noPlan bool
	}{
		{"round a sun", 10, false, 2, false},
		{"round a sun, no plan", 10, false, 2, true},
		{"in a ring", 30, true, -2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			d := api.New()
			plate, err := d.Assembly.LinkAt(plateFile(t, dir, api.V(0, 0, 0)), "plate")
			if err != nil {
				t.Fatal(err)
			}
			arm := barLink(t, d, "arm")
			planet, err := d.Assembly.LinkAt(discFile(t, dir, 10), "planet")
			if err != nil {
				t.Fatal(err)
			}
			planet.AsLink().SetMoves(true)
			d.Sketch.Anywhere3D()
			sun := circleAt(t, plate, 2, 0, 0)
			drive := d.Assembly.HingeDriven(sun, circleAt(t, arm, 2, 5, 0))
			lo, _ := endFaces(arm)
			plo, _ := endFaces(planet)
			glo, _ := endFaces(plate)
			d.Assembly.Flush(glo, lo)
			d.Edit.Regen()
			d.Assembly.Concentric(circleAt(t, arm, 2, 20, 0), circleAt(t, planet, 2, anyX, 0))
			d.Assembly.Flush(glo, plo)
			d.Edit.Regen()
			rim := circleAt(t, planet, 10, anyX, 0)
			mate := d.Assembly.Gear(sun, rim, tc.teethA, 10)
			mate.SetOther(tc.inside)
			d.Edit.Regen()
			mark := circleAt(t, planet, 1, anyX, 0)
			angle := func() float64 {
				p := mark.Center().Pos().Minus(rim.Center().Pos())
				return math.Atan2(p.Y, p.X) * 180 / math.Pi
			}
			d.With(func(sk *sketch.Sketch) { sk.NoMechanismPlan = tc.noPlan })
			a0 := angle()
			for _, v := range []float64{45, 360, 1000, 0} {
				if err := d.Params.Set(drive.Param, fmt.Sprint(v)); err != nil {
					t.Fatal(err)
				}
				d.Edit.Regen()
				if off := math.Remainder(angle()-a0-tc.rate*v, 360); !planet.Solved() || math.Abs(off) > 1e-4 {
					t.Fatalf("arm at %g: the planet is %g out (solved %v)", v, off, planet.Solved())
				}
			}
		})
	}
}
