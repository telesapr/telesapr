package sketch_test

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// asked is a constraint on the angle between two lines and what it leaves
// that angle at, from lines near the angle from, in degrees.
type asked struct {
	name string
	from float64
	make func(d *api.Doc, a, b api.Entity) api.Constraint
	met  func(degrees float64) bool
	// takes is how many freedoms it takes in 3d; in a workplane, one.
	takes int
}

// farAsked are the constraints made where Newton's step goes far past:
// along one line, either way round, and square for a parallel.
func farAsked() (all []asked) {
	at := func(want float64) func(float64) bool {
		return func(got float64) bool { return math.Abs(got-want) < 1e-5 }
	}
	angle := func(v float64, l core.Limit) func(d *api.Doc, a, b api.Entity) api.Constraint {
		return func(d *api.Doc, a, b api.Entity) api.Constraint {
			c := d.Constrain.Angle(a, b, v)
			if l != core.LimitNone {
				c.SetLimit(l)
			}
			return c
		}
	}
	perpendicular := func(d *api.Doc, a, b api.Entity) api.Constraint { return d.Constrain.Perpendicular(a, b) }
	parallel := func(d *api.Doc, a, b api.Entity) api.Constraint { return d.Constrain.Parallel(a, b) }
	for _, from := range []float64{0, 180} {
		all = append(all, asked{"perpendicular", from, perpendicular, at(90), 1})
		for _, v := range []float64{5, 60, 90, 120, 175} {
			all = append(all, asked{fmt.Sprintf("angle %g", v), from, angle(v, core.LimitNone), at(v), 1})
		}
	}
	return append(all,
		asked{"minimum 30", 0, angle(30, core.LimitMin), at(30), 1},
		asked{"minimum 90", 0, angle(90, core.LimitMin), at(90), 1},
		asked{"maximum 150", 180, angle(150, core.LimitMax), at(150), 1},
		asked{"parallel", 90, parallel, func(got float64) bool { return min(got, 180-got) < 1e-5 }, 2})
}

// pairPlaces are two lines at an angle, 20 and 14 long, and what holds them.
var pairPlaces = map[string]func(d *api.Doc, degrees float64) (a, b api.Entity){
	"apart": func(d *api.Doc, degrees float64) (a, b api.Entity) { return linePair(d, api.V(3, 11, 0), degrees) },
	"apart in 3d": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		d.Sketch.Anywhere3D()
		return linePair(d, api.V(3, 11, 4), degrees)
	},
	"corner": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		a, b = linePair(d, api.V(0, 0, 0), degrees)
		d.Constrain.Coincident(a.Start(), b.Start())
		return a, b
	},
	"corner in 3d of given lengths": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		d.Sketch.Anywhere3D()
		a, b = linePair(d, api.V(0, 0, 0), degrees)
		d.Constrain.Coincident(a.Start(), b.Start())
		d.Constrain.Length(a, 20)
		d.Constrain.Length(b, 14)
		return a, b
	},
	"on the other": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		a, b = linePair(d, api.V(8, 0, 0), degrees)
		d.Constrain.On(b.Start(), a)
		return a, b
	},
	"other locked": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		a, b = linePair(d, api.V(0, 0, 0), degrees)
		d.Constrain.Coincident(a.Start(), b.Start())
		d.Constrain.Lock(a.Start())
		d.Constrain.Lock(a.End())
		return a, b
	},
	"arm": func(d *api.Doc, degrees float64) (a, b api.Entity) {
		a, b = linePair(d, api.V(20, 0, 0), degrees)
		d.Constrain.Coincident(a.End(), b.Start())
		d.Constrain.Lock(a.Start())
		d.Constrain.Length(a, 20)
		d.Constrain.Length(b, 14)
		return a, b
	},
}

// linePair draws a line 20 long from the origin and one 14 long from from,
// turned by degrees from the first.
func linePair(d *api.Doc, from api.Vec, degrees float64) (a, b api.Entity) {
	r := degrees * math.Pi / 180
	return d.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)),
		d.Sketch.Line(from, from.Plus(api.V(14*math.Cos(r), 14*math.Sin(r), 0)))
}

func lineEnds(a, b api.Entity) []api.Vec {
	return []api.Vec{a.Start().Pos(), a.End().Pos(), b.Start().Pos(), b.End().Pos()}
}

// Two lines at an angle where Newton's first step goes far past, or
// nowhere, up to 15° from one line, are turned to the angle a constraint asks for: they keep their
// lengths, no end goes further than such a turn takes it, and it is one
// step of undo. They stayed unsolved, or were left up to millions of times
// as long.
func TestLinesTurnedToConstraint(t *testing.T) {
	t.Parallel()
	for place, draw := range pairPlaces {
		for _, want := range farAsked() {
			t.Run(fmt.Sprintf("%s/%s from %g", place, want.name, want.from), func(t *testing.T) {
				t.Parallel()
				offs := []float64{0, 1e-6, 1e-3, 0.01, 1}
				if want.name != "parallel" {
					// Newton's step alone met these, and left the lines
					// up to 45 times as long.
					offs = append(offs, 4, 8, 14.9, 15)
				}
				for _, off := range offs {
					if want.from == 180 {
						off = -off
					}
					d := api.New()
					a, b := draw(d, want.from+off)
					d.Edit.Regen()
					if !d.Active().Solved() {
						t.Fatalf("%g off: not solved to start with", off)
					}
					left := d.Active().Dof() - 1
					if strings.Contains(place, "3d") {
						left = d.Active().Dof() - want.takes
					}
					step(d)
					var before []byte
					if off == 0 || math.Abs(off) == 0.01 {
						before = saved(t, d)
					}
					was := lineEnds(a, b)
					c := want.make(d, a, b)
					d.Edit.Regen()
					got := degreesBetween(a, b)
					if c.Other() {
						got = 180 - got
					}
					met := want.met(got)
					if c.Other() && c.Limit() != core.LimitNone {
						// The angle at the arm's elbow is the supplement:
						// the bound was met where it was.
						met = met || slices.Equal(lineEnds(a, b), was)
						left++
					}
					if !met || c.Reference() || !d.Active().Solved() || d.Active().Dof() != left {
						t.Errorf("%g off: %g°, reference %v, %s; want %d DOF", off, got, c.Reference(), d.Active().Describe(), left)
					}
					now := lineEnds(a, b)
					for i := range now {
						if far := now[i].Minus(was[i]).Magnitude(); far > 34 {
							t.Errorf("%g off: an end went %g, from %v to %v", off, far, was[i], now[i])
						}
					}
					if la, lb := a.Length(), b.Length(); math.Abs(la/20-1) > 0.03 || math.Abs(lb/14-1) > 0.03 {
						t.Errorf("%g off: %g and %g long, want 20 and 14", off, la, lb)
					}
					if off != 0 && math.Abs(off) != 0.01 {
						continue
					}
					after := saved(t, d)
					d.Edit.Undo()
					if !bytes.Equal(saved(t, d), before) {
						t.Errorf("%g off: undone, it is not what was before", off)
					}
					d.Edit.Redo()
					if !bytes.Equal(saved(t, d), after) {
						t.Errorf("%g off: done again, it is not what it was", off)
					}
				}
			})
		}
	}
}

// An equal angle turns the two lines along one line to the angle of the
// other two where those are held.
func TestLinesTurnedToEqualAngle(t *testing.T) {
	t.Parallel()
	for _, from := range []float64{0, 1e-3, 0.1, 1, 8, 14, 166, 179, 179.99, 180} {
		for _, first := range []bool{true, false} {
			d := api.New()
			a, b := linePair(d, api.V(3, 11, 0), from)
			o := api.V(60, 60, 0)
			e, f := d.Sketch.Line(o, o.Plus(api.V(10, 0, 0))), d.Sketch.Line(o, o.Plus(api.V(6, 8, 0)))
			for _, l := range []api.Entity{e, f} {
				d.Constrain.Lock(l.Start())
				d.Constrain.Lock(l.End())
			}
			if first {
				d.Constrain.EqualAngle(a, b, e, f)
			} else {
				d.Constrain.EqualAngle(e, f, a, b)
			}
			d.Edit.Regen()
			if got, want := degreesBetween(a, b), degreesBetween(e, f); !d.Active().Solved() || math.Abs(got-want) > 1e-5 ||
				math.Abs(a.Length()-20) > 1e-3 || math.Abs(b.Length()-14) > 1e-3 {
				t.Errorf("from %g, first %v: solved %v at %g°, want %g, %g and %g long",
					from, first, d.Active().Solved(), got, want, a.Length(), b.Length())
			}
		}
	}
}

// An edge of a linked part along another's, or near it, is turned to a
// minimum or a maximum angle, in 3d and in a workplane.
func TestPartTurnedToAngleBound(t *testing.T) {
	t.Parallel()
	for _, plane := range []string{"", "XY"} {
		t.Run(plane, func(t *testing.T) {
			t.Parallel()
			d, pa, pb := matePart(t)
			d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(pa.H); sk.SeedLinkAtOrigin(pb.H) })
			d.Edit.Regen()
			a, b := edgeAlong(t, pa, api.V(1, 0, 0)), edgeAlong(t, pb, api.V(1, 0, 0))
			if plane != "" {
				d.Sketch.InWorkplane(d.Workplane(plane))
			}
			for _, from := range []float64{0, 1e-3, 0.1, 1, 179, 179.99, 180} {
				placePart(d, pb, api.V(50, -20, 10), api.V(0, 0, 1), from)
				limit, want := core.LimitMin, 30.0
				if from > 90 {
					limit, want = core.LimitMax, 150
				}
				c := d.Constrain.Angle(a, b, want)
				c.SetLimit(limit)
				d.Edit.Regen()
				if got := degreesBetween(a, b); !d.Active().Solved() || math.Abs(got-want) > 1e-5 {
					t.Errorf("from %g: solved %v at %g°, want %g", from, d.Active().Solved(), got, want)
				}
				c.Delete()
			}
		})
	}
}

// What the other constraints keep the lines from is still not solved, and
// leaves them where they were, to the bit.
func TestLinesKeptFromTurning(t *testing.T) {
	t.Parallel()
	perpendicular := func(d *api.Doc, a, b api.Entity) { d.Constrain.Perpendicular(a, b) }
	bound := func(d *api.Doc, a, b api.Entity) { d.Constrain.Angle(a, b, 30).SetLimit(core.LimitMin) }
	atMost := "at most 5"
	for name, hold := range map[string]func(d *api.Doc, a, b api.Entity){
		"parallel": func(d *api.Doc, a, b api.Entity) { d.Constrain.Parallel(a, b) },
		"both level": func(d *api.Doc, a, b api.Entity) {
			d.Constrain.Horizontal(a)
			d.Constrain.Horizontal(b)
		},
		"held where they are": func(d *api.Doc, a, b api.Entity) {
			for _, p := range []api.Entity{a.Start(), a.End(), b.Start(), b.End()} {
				d.Constrain.Lock(p)
			}
		},
		atMost: func(d *api.Doc, a, b api.Entity) { d.Constrain.Angle(a, b, 5).SetLimit(core.LimitMax) },
	} {
		for _, from := range []float64{0, 1e-3, 1, 10} {
			if name == atMost && from > 5 {
				continue
			}
			for i, ask := range []func(d *api.Doc, a, b api.Entity){perpendicular, bound} {
				d := api.New()
				a, b := linePair(d, api.V(3, 11, 0), from)
				hold(d, a, b)
				d.Edit.Regen()
				if !d.Active().Solved() {
					t.Fatalf("%s from %g: not solved to start with", name, from)
				}
				was := lineEnds(a, b)
				ask(d, a, b)
				d.Edit.Regen()
				if d.Active().Solved() {
					t.Errorf("%s from %g: constraint %d is solved, at %g°", name, from, i, degreesBetween(a, b))
				}
				// Beside a bound the solve is tried without it first, which
				// moves them.
				if now := lineEnds(a, b); name != atMost && !slices.Equal(now, was) {
					t.Errorf("%s from %g: constraint %d left the lines at %v, not %v", name, from, i, now, was)
				}
			}
		}
	}
}

// The lines turned, the angle holds when it is given another value and when
// an end is dragged, and is set from near the line as it is made there.
func TestTurnedAngleEditedAndDragged(t *testing.T) {
	t.Parallel()
	d := api.New()
	a, b := linePair(d, api.V(0, 0, 0), 0.01)
	d.Constrain.Coincident(a.Start(), b.Start())
	c := d.Constrain.Angle(a, b, 90)
	d.Edit.Regen()
	check := func(what string, want float64) {
		t.Helper()
		if got := degreesBetween(a, b); !d.Active().Solved() || math.Abs(got-want) > 1e-5 || a.Length() > 60 || b.Length() > 60 {
			t.Errorf("%s: solved %v at %g°, want %g; %g and %g long", what, d.Active().Solved(), got, want, a.Length(), b.Length())
		}
	}
	check("made", 90)
	for _, v := range []float64{60, 1, 120, 0.5, 90, 179, 45} {
		c.Set(v)
		d.Edit.Regen()
		check(fmt.Sprintf("set to %g", v), v)
	}
	for i := range 36 {
		r := float64(i) * math.Pi / 18
		d.With(func(sk *sketch.Sketch) { sk.MovePointTo(b.End().H, api.V(14*math.Cos(r), 14*math.Sin(r), 0)) })
		d.Edit.Regen()
		check(fmt.Sprintf("dragged round by %d°", 10*i), 45)
	}
}
