package api

import (
	"math"
	"testing"
)

// gearsFixture opens testdata/ui/mechanism/gears.tlspr, two discs and a
// rack on a plate with no gear or rack mate, the small disc driven by
// angle, and gives the discs' rims and a circle off each one's axis.
func gearsFixture(t *testing.T) (d *Doc, rims, marks [2]Entity, edge Entity) {
	t.Helper()
	d, err := Open("../../../testdata/ui/mechanism/gears.tlspr")
	if err != nil {
		t.Fatal(err)
	}
	gs := d.Groups()
	for i, r := range []float64{10, 30} {
		for _, e := range gs[len(gs)-3+i].Entities() {
			if e.Kind() != "circle" {
				continue
			}
			switch e.Radius() {
			case r:
				rims[i] = e
			case 1.5:
				marks[i] = e
			}
		}
	}
	for _, e := range gs[len(gs)-1].Entities() {
		if e.Kind() == "line" && math.Abs(e.Start().Pos().Y-e.End().Pos().Y) > 40 {
			edge = e
		}
	}
	return d, rims, marks, edge
}

// turnOf is where mark is about rim's axis, in degrees.
func turnOf(rim, mark Entity) float64 {
	p := mark.Center().Pos().Minus(rim.Center().Pos())
	return math.Atan2(p.Y, p.X) * 180 / math.Pi
}

// angleTo sets the drive and regenerates.
func angleTo(t *testing.T, d *Doc, expr string) {
	t.Helper()
	if err := d.Params.Set("angle", expr); err != nil {
		t.Fatal(err)
	}
	d.Edit.Regen()
}

// TestGearMateEdited gives a gear mate's ratio by a parameter, refuses
// ratios that are none, and takes the mate out of mesh and back: out,
// the driven gear turns alone, and back it goes on from where the parts
// are.
func TestGearMateEdited(t *testing.T) {
	t.Parallel()
	d, rims, marks, _ := gearsFixture(t)
	c := d.Assembly.Gear(rims[0], rims[1], 20, 60)
	if err := d.Params.Set("teeth", "20"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetExpr("teeth/60"); err != nil {
		t.Fatal(err)
	}
	angleTo(t, d, "720")
	wants := func(what string, want float64) {
		t.Helper()
		if off := math.Remainder(turnOf(rims[1], marks[1])-want, 360); math.Abs(off) > 1e-5 {
			t.Errorf("%s: the large gear is %g out", what, off)
		}
	}
	wants("20 teeth", -240)
	if err := d.Params.Set("teeth", "15"); err != nil {
		t.Fatal(err)
	}
	d.Edit.Regen()
	wants("15 teeth", -180)

	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		mustFail(t, "a ratio of none", "more than 0", func() { c.Set(bad) })
	}
	if err := c.SetExpr("0"); err == nil {
		t.Error("a ratio of 0 is taken")
	}
	if c.Expr() != "teeth/60" || math.Abs(c.Value()-0.25) > 1e-12 {
		t.Errorf("after ratios refused it is %q, %g", c.Expr(), c.Value())
	}

	c.SetReference(true)
	d.Edit.Regen()
	angleTo(t, d, "900")
	wants("out of mesh", -180)
	c.SetReference(false)
	d.Edit.Regen()
	wants("back in mesh", -180)
	angleTo(t, d, "720")
	wants("turned back in mesh", -135)
	angleTo(t, d, "0")
	wants("turned back on", 45)
}

// TestGearMateUndone makes each mate one step of undo.
func TestGearMateUndone(t *testing.T) {
	t.Parallel()
	d, rims, _, edge := gearsFixture(t)
	n := len(d.Host().Sketch().Constraints)
	step := func() { d.Host().(*SketchHost).BeginEval() }
	step()
	d.Assembly.Gear(rims[0], rims[1], 1, 3)
	step()
	r := d.Assembly.Rack(edge, rims[0], 0)
	if r.Expr() != "pi*20" {
		t.Errorf("the rack's travel is %q", r.Expr())
	}
	step()
	r.SetOther(true)
	if !r.Other() {
		t.Error("the rack isn't reversed")
	}
	for i, want := range []int{n + 2, n + 1, n} {
		d.Edit.Undo()
		if got := len(d.Host().Sketch().Constraints); got != want {
			t.Errorf("undone %d: %d constraints, want %d", i+1, got, want)
		}
	}
	for range 3 {
		d.Edit.Redo()
	}
	if got := len(d.Host().Sketch().Constraints); got != n+2 || !r.Other() {
		t.Errorf("redone: %d constraints, reversed %v", got, r.Other())
	}
}

// TestGearMotionStudy runs a study of the drive past a whole turn: each
// step is solved, and the drive gets its value back.
func TestGearMotionStudy(t *testing.T) {
	t.Parallel()
	d, rims, marks, edge := gearsFixture(t)
	d.Assembly.Gear(rims[0], rims[1], 20, 60)
	d.Assembly.Rack(rims[0], edge, 0)
	d.Edit.Regen()
	before, y := turnOf(rims[1], marks[1]), edge.Start().Pos().Y
	frames, err := d.Assembly.MotionStudy("angle", 0, 1080, 4, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range frames {
		if !f.Solved {
			t.Errorf("%v isn't solved", f.Values)
		}
	}
	d.Edit.Regen()
	if off := math.Remainder(turnOf(rims[1], marks[1])-before, 360); math.Abs(off) > 1e-5 {
		t.Errorf("after the study the large gear is %g out", off)
	}
	if off := edge.Start().Pos().Y - y; math.Abs(off) > 1e-5 {
		t.Errorf("after the study the rack is %g out", off)
	}
}
