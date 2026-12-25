package sketch_test

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// degreesBetween is the angle between two lines as their directions run.
func degreesBetween(a, b api.Entity) float64 {
	u, v := a.End().Pos().Minus(a.Start().Pos()), b.End().Pos().Minus(b.Start().Pos())
	return math.Atan2(u.Cross(v).Magnitude(), u.Dot(v)) * 180 / math.Pi
}

func paramsOf(d *api.Doc) (ps []core.Param) {
	d.With(func(sk *sketch.Sketch) { ps = slices.Clone(sk.Params) })
	return ps
}

// anglesFromLine makes angles between a and b, which lie along one line
// however place puts them, and checks that each holds, is met, and takes
// one freedom of the dof there are, and that it is one step of undo, that
// comes back the same.
func anglesFromLine(t *testing.T, d *api.Doc, a, b api.Entity, dof int) {
	t.Helper()
	at := math.Round(degreesBetween(a, b)*1000) / 1000
	if at != 0 && at != 180 {
		t.Fatalf("the lines start %g° apart", at)
	}
	for _, want := range []float64{1, 30, 90, 150, 179} {
		step(d)
		before := saved(t, d)
		c := d.Constrain.Angle(a, b, want)
		d.Edit.Regen()
		g := d.Active()
		// A corner drawn end to start is measured the other way round.
		got := degreesBetween(a, b)
		if c.Other() {
			got = 180 - got
		}
		if c.Reference() || !g.Solved() || g.Dof() != dof-1 || math.Abs(got-want) > 1e-5 {
			t.Errorf("from %g° to %g°: reference %v, solved %v with %d DOF at %g°; want it to hold, with %d",
				at, want, c.Reference(), g.Solved(), g.Dof(), got, dof-1)
		}
		after := saved(t, d)
		d.Edit.Undo()
		if !bytes.Equal(saved(t, d), before) {
			t.Errorf("%g° undone is not what was before", want)
		}
		d.Edit.Redo()
		if !bytes.Equal(saved(t, d), after) {
			t.Errorf("%g° done again is not what it was", want)
		}
		d.Edit.Undo()
	}
}

// An angle between two directions that lie along one line holds, though
// its equation has no gradient there and the rank test takes it for
// redundant: between the edges of linked parts, and between lines drawn
// in 3d and in a workplane, whichever way they run.
func TestAngleFromStandstill(t *testing.T) {
	t.Parallel()
	for _, along := range []api.Vec{api.V(1, 0, 0), api.V(0, 1, 0), api.V(0, 0, 1)} {
		for _, start := range []float64{0, 180} {
			t.Run(fmt.Sprintf("parts/%v/%g", along, start), func(t *testing.T) {
				t.Parallel()
				d, a, b := matePart(t)
				d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
				d.Edit.Regen()
				ea, eb := edgeAlong(t, a, along), edgeAlong(t, b, along)
				placePart(d, b, api.V(50, -20, 10), api.V(along.Y, along.Z, along.X), start)
				anglesFromLine(t, d, eb, ea, 6)
			})
		}
	}
	for _, free := range []bool{true, false} {
		for _, along := range []api.Vec{api.V(20, 0, 0), api.V(0, 20, 0), api.V(3, -17, 0), api.V(-0.3, 0.1, 0), api.V(800, 700, 0)} {
			for _, apart := range []api.Vec{api.V(0, 0, 0), api.V(2, 9, 0)} {
				for _, back := range []bool{false, true} {
					t.Run(fmt.Sprintf("lines/%v/%v/%v/%v", free, along, apart, back), func(t *testing.T) {
						t.Parallel()
						d := api.New()
						dof, dir := 8, along
						if free {
							d.Sketch.Anywhere3D()
							dof, dir = 12, along.Plus(api.V(0, 0, along.X/3))
						}
						a := d.Sketch.Line(api.V(1, 2, 0), api.V(1, 2, 0).Plus(dir))
						from := a.End().Pos().Plus(apart)
						to := from.Plus(dir.ScaledBy(0.7))
						if back {
							from, to = to, from
						}
						anglesFromLine(t, d, a, d.Sketch.Line(from, to), dof)
					})
				}
			}
		}
	}
}

// So it does where the rest is held: a straight arm of two bars of given
// lengths, the first level and locked at its end, and parts seen in a
// workplane, or set to move in a mechanism.
func TestAngleFromStandstillHeldRound(t *testing.T) {
	t.Parallel()
	for _, folded := range []bool{false, true} {
		t.Run(fmt.Sprintf("arm/%v", folded), func(t *testing.T) {
			t.Parallel()
			d := api.New()
			tip := api.V(50, 0, 0)
			if folded {
				tip = api.V(-10, 0, 0)
			}
			a, b := d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), d.Sketch.Line(api.V(20, 0, 0), tip)
			d.Constrain.Lock(a.Start())
			d.Constrain.Coincident(a.End(), b.Start())
			d.Constrain.Horizontal(a)
			d.Constrain.Length(a, 20)
			d.Constrain.Length(b, 30)
			d.Edit.Regen()
			anglesFromLine(t, d, a, b, 1)
			if !near3(a.Start().Pos(), api.V(0, 0, 0)) || !near3(a.End().Pos(), api.V(20, 0, 0)) {
				t.Errorf("the first bar went from %v to %v", a.Start().Pos(), a.End().Pos())
			}
		})
	}
	for name, set := range map[string]func(d *api.Doc, a, b api.Group){
		"seen in a workplane": func(d *api.Doc, a, b api.Group) { d.Sketch.InWorkplane(d.Workplane("YZ")) },
		"in a mechanism": func(d *api.Doc, a, b api.Group) {
			a.AsLink().SetMoves(true)
			b.AsLink().SetMoves(true)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, a, b := matePart(t)
			d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
			d.Edit.Regen()
			ea, eb := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(0, 0, 1))
			set(d, a, b)
			d.Edit.Regen()
			anglesFromLine(t, d, eb, ea, b.Dof())
		})
	}
}

// Only what turns the two directions moves: a line drawn apart stays where
// it is to the bit, and so does everything while the angle is only made.
func TestAngleFromStandstillMovesNoOther(t *testing.T) {
	t.Parallel()
	d := api.New()
	a, b := d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), d.Sketch.Line(api.V(0, 10, 0), api.V(20, 10, 0))
	other := d.Sketch.Line(api.V(-7, 3, 0), api.V(-9, 31, 0))
	d.Constrain.Length(a, 20)
	d.Edit.Regen()
	was := paramsOf(d)
	d.With(func(sk *sketch.Sketch) {
		if _, err := sk.AddConstraints([]core.Constraint{{Type: core.ConstraintAngle, ValA: 40, Group: sk.ActiveGroup(),
			Workplane: sk.ActiveWorkplane(), EntityA: a.H, EntityB: b.H}}); err != nil {
			t.Error(err)
		}
		if !slices.Equal(sk.Params, was) {
			t.Error("making the angle moved the sketch")
		}
	})
	from, to := other.Start().Pos(), other.End().Pos()
	d.Edit.Regen()
	if got := degreesBetween(a, b); math.Abs(got-40) > 1e-6 || other.Start().Pos() != from || other.End().Pos() != to {
		t.Errorf("at %g°, the other line from %v to %v; want 40, and it left from %v to %v",
			got, other.Start().Pos(), other.End().Pos(), from, to)
	}
}

// An angle that the other constraints fix is still found redundant and
// made a reference, though its place is singular as well, and judging it
// leaves the sketch as it was.
func TestAngleFixedAlongLineStaysReference(t *testing.T) {
	t.Parallel()
	line := func(d *api.Doc, x0, y0, x1, y1 float64) api.Entity {
		return d.Sketch.Line(api.V(x0, y0, 0), api.V(x1, y1, 0))
	}
	for name, build := range map[string]func(d *api.Doc) (a, b api.Entity){
		"both level": func(d *api.Doc) (a, b api.Entity) {
			a, b = line(d, 0, 0, 20, 0), line(d, 0, 10, 30, 10)
			d.Constrain.Horizontal(a)
			d.Constrain.Horizontal(b)
			return a, b
		},
		"parallel": func(d *api.Doc) (a, b api.Entity) {
			a, b = line(d, 0, 0, 20, 7), line(d, 40, 17, 20, 10)
			d.Constrain.Parallel(a, b)
			return a, b
		},
		"parallel in 3d": func(d *api.Doc) (a, b api.Entity) {
			d.Sketch.Anywhere3D()
			a, b = line(d, 0, 0, 20, 7), line(d, 40, 17, 20, 10)
			d.Constrain.Parallel(a, b)
			return a, b
		},
		"square to one line": func(d *api.Doc) (a, b api.Entity) {
			a, b = line(d, 0, 0, 20, 0), line(d, 0, 10, 30, 10)
			c := line(d, 5, 0, 5, 9)
			d.Constrain.Perpendicular(a, c)
			d.Constrain.Perpendicular(c, b)
			return a, b
		},
		"at angles that sum to nothing": func(d *api.Doc) (a, b api.Entity) {
			a, b = line(d, 0, 0, 20, 0), line(d, 0, 10, 30, 10)
			c := line(d, 0, 0, 20, 20)
			d.Constrain.Angle(a, c, 45)
			d.Constrain.Angle(b, c, 45)
			return a, b
		},
		// The equal sides hold it on the parallelogram only: a little off,
		// where they aren't equal, they would seem not to.
		"sides of a parallelogram": func(d *api.Doc) (a, b api.Entity) {
			a = line(d, 0, 0, 20, 0)
			r := line(d, 20, 0, 26, 12)
			b = line(d, 26, 12, 6, 12)
			l := line(d, 6, 12, 0, 0)
			for _, p := range [][2]api.Entity{{a.End(), r.Start()}, {r.End(), b.Start()}, {b.End(), l.Start()}, {l.End(), a.Start()}} {
				d.Constrain.Coincident(p[0], p[1])
			}
			d.Constrain.Equal(a, b)
			d.Constrain.Equal(r, l)
			return a, b
		},
		"held where they are": func(d *api.Doc) (a, b api.Entity) {
			a, b = line(d, 0, 0, 20, 0), line(d, 0, 10, 30, 10)
			for _, p := range []api.Entity{a.Start(), a.End(), b.Start(), b.End()} {
				d.Constrain.Lock(p)
			}
			return a, b
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			a, b := build(d)
			d.Edit.Regen()
			g := d.Active()
			if !g.Solved() {
				t.Fatalf("not solved to start with: %s", g.Describe())
			}
			dof, was := g.Dof(), paramsOf(d)
			c := d.Constrain.Angle(a, b, 30)
			if now := paramsOf(d); !slices.Equal(now, was) {
				t.Error("the sketch was moved")
			}
			d.Edit.Regen()
			if !c.Reference() || !g.Solved() || g.Dof() != dof {
				t.Errorf("reference %v, solved %v with %d DOF; want a reference, and %d", c.Reference(), g.Solved(), g.Dof(), dof)
			}
			c.Set(30)
			d.Edit.Regen()
			if !c.Reference() || !g.Solved() {
				t.Errorf("given a value: reference %v, solved %v", c.Reference(), g.Solved())
			}
		})
	}
}

// An angle made at what it measures, along one line, holds nothing there
// and is a reference, as before; it holds once it is given another value,
// which one the user made a reference doesn't.
func TestAngleAwaitsItsValue(t *testing.T) {
	t.Parallel()
	for _, start := range []float64{0, 180} {
		for _, text := range []string{"", "20+15"} {
			d := api.New()
			a := d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0))
			b := d.Sketch.Line(api.V(0, 10, 0), api.V(20*math.Cos(start*math.Pi/180), 10, 0))
			c := d.Constrain.Angle(a, b, start)
			d.Edit.Regen()
			if g := d.Active(); start == 0 && !c.Reference() || !g.Solved() {
				t.Errorf("made at %g°: reference %v, solved %v; want a reference", start, c.Reference(), g.Solved())
			}
			if text == "" {
				c.Set(35)
			} else if err := c.SetExpr(text); err != nil {
				t.Fatal(err)
			}
			d.Edit.Regen()
			if got := degreesBetween(a, b); c.Reference() || !d.Active().Solved() || d.Active().Dof() != 7 || math.Abs(got-35) > 1e-6 {
				t.Errorf("made at %g° and set to 35: reference %v, solved %v at %g°", start, c.Reference(), d.Active().Solved(), got)
			}
		}
	}
	d := api.New()
	a, b := d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), d.Sketch.Line(api.V(0, 10, 0), api.V(20, 10, 0))
	c := d.Constrain.Angle(a, b, 25)
	c.SetReference(true)
	d.Edit.Regen()
	c.Set(50)
	d.Edit.Regen()
	if !c.Reference() {
		t.Error("an angle the user made a reference holds once it is set")
	}
}

// A minimum angle made a plain one again where the lines still lie along
// one line holds too, and is not taken for redundant there.
func TestAngleUnboundFromStandstill(t *testing.T) {
	t.Parallel()
	for _, end := range []float64{20, -20} {
		d := api.New()
		a, b := d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), d.Sketch.Line(api.V(0, 10, 0), api.V(end, 10, 0))
		c := d.Constrain.Angle(a, b, 30)
		c.SetLimit(core.LimitMin)
		c.SetLimit(core.LimitNone)
		d.Edit.Regen()
		if got := degreesBetween(a, b); c.Reference() || !d.Active().Solved() || math.Abs(got-30) > 1e-5 {
			t.Errorf("to %g: reference %v, solved %v at %g°; want it to hold 30°", end, c.Reference(), d.Active().Solved(), got)
		}
	}
}
