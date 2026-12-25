package sketch_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// axisLine is a line drawn 20 long off degrees from the axis a horizontal,
// or a vertical, has it square to, leaning to the right one's far end, or
// the near one where lean is negative.
type axisLine struct {
	vertical  bool
	lean, off float64
}

// way is a point u along the line and v to its left, from its start.
func (l axisLine) way(d *api.Doc, u, v float64) api.Vec {
	sin, cos := math.Sincos(l.off * math.Pi / 180)
	along, up := l.lean*sin, cos
	if l.vertical {
		along, up = up, along
	}
	return d.Sketch.UV(3+u*along-v*up, 4+u*up+v*along)
}

func (l axisLine) draw(d *api.Doc) api.Entity { return d.Sketch.Line(l.way(d, 0, 0), l.way(d, 20, 0)) }

func (l axisLine) constrain(d *api.Doc, of ...api.Entity) {
	if l.vertical {
		d.Constrain.Vertical(of...)
	} else {
		d.Constrain.Horizontal(of...)
	}
	d.Edit.Regen()
}

// check fails t unless line is on its axis, 20 long, and runs the way it
// leant; drawn right on the wrong axis it is turned counter-clockwise.
func (l axisLine) check(t *testing.T, name string, d *api.Doc, line api.Entity) {
	t.Helper()
	axis, want := d.Sketch.UV(1, 0), l.lean*20
	if l.off == 0 {
		want = -20
	}
	if l.vertical {
		axis = d.Sketch.UV(0, 1)
		if l.off == 0 {
			want = 20
		}
	}
	got := line.End().Pos().Minus(line.Start().Pos()).Dot(axis.Minus(d.Sketch.UV(0, 0)))
	if !d.Active().Solved() || math.Abs(got-want) > 1e-6 {
		t.Errorf("%s, %+v: solved %v, the line runs %g along its axis, not %g", name, l, d.Active().Solved(), got, want)
	}
}

// axisPlaces are what holds the line.
var axisPlaces = map[string]func(d *api.Doc, l axisLine) api.Entity{
	"free": func(d *api.Doc, l axisLine) api.Entity { return l.draw(d) },
	"on another's end": func(d *api.Doc, l axisLine) api.Entity {
		line, other := l.draw(d), d.Sketch.Line(d.Sketch.UV(-9, 1), l.way(d, 0, 0))
		d.Constrain.Coincident(other.End(), line.Start())
		return line
	},
	"one end locked": func(d *api.Doc, l axisLine) api.Entity {
		line := l.draw(d)
		d.Constrain.Lock(line.Start())
		return line
	},
	"of given length": func(d *api.Doc, l axisLine) api.Entity {
		line := l.draw(d)
		d.Constrain.Length(line, 20)
		return line
	},
	"in a chain": func(d *api.Doc, l axisLine) api.Entity {
		line := l.draw(d)
		before, after := d.Sketch.Line(l.way(d, -8, 5), l.way(d, 0, 0)), d.Sketch.Line(l.way(d, 20, 0), l.way(d, 27, 6))
		d.Constrain.Coincident(before.End(), line.Start())
		d.Constrain.Coincident(line.End(), after.Start())
		return line
	},
}

// axisPlanes make active the workplanes the line is drawn in.
var axisPlanes = map[string]func(d *api.Doc){
	"XY": func(d *api.Doc) { d.Sketch.InWorkplane(d.Workplane("XY")) },
	"YZ": func(d *api.Doc) { d.Sketch.InWorkplane(d.Workplane("YZ")) },
	"ZX": func(d *api.Doc) { d.Sketch.InWorkplane(d.Workplane("ZX")) },
	"a slanted plane": func(d *api.Doc) {
		d.Features.Sketch3D("")
		d.Features.SketchIn(d.Sketch.NewWorkplane(api.V(5, -3, 8), api.V(2, 1, -2), api.V(1, 2, 2)), "")
	},
}

// nearWrongAxis are lines on the wrong axis and near it, either way.
func nearWrongAxis() (all []axisLine) {
	for _, vertical := range []bool{false, true} {
		for _, off := range []float64{0, 1e-6, 1e-4, 0.01, 1, 5, 14} {
			all = append(all, axisLine{vertical, 1, off})
			if off > 0 {
				all = append(all, axisLine{vertical, -1, off})
			}
		}
	}
	return all
}

// Horizontal turns a line drawn upright, or nearly, and Vertical a level
// one: the least change that meets the equation leaves it no length. It
// keeps its length and goes the way it leans.
func TestUprightLineMadeHorizontal(t *testing.T) {
	t.Parallel()
	for place, draw := range axisPlaces {
		for plane, workplane := range axisPlanes {
			for _, l := range nearWrongAxis() {
				for _, points := range []bool{false, true} {
					d := api.New()
					workplane(d)
					line := draw(d, l)
					d.Edit.Regen()
					step(d)
					was := saved(t, d)
					of := []api.Entity{line}
					if points {
						of = []api.Entity{line.End(), line.Start()}
					}
					l.constrain(d, of...)
					l.check(t, fmt.Sprintf("%s in %s, by its ends %v", place, plane, points), d, line)
					made := saved(t, d)
					d.Edit.Undo()
					if !slices.Equal(saved(t, d), was) {
						t.Errorf("%s in %s, %+v: one step back is not the line as drawn", place, plane, l)
					}
					d.Edit.Redo()
					if !slices.Equal(saved(t, d), made) {
						t.Errorf("%s in %s, %+v: done again it is not what it was", place, plane, l)
					}
				}
			}
		}
	}
}

// The sides of a rectangle drawn on its end, made level and upright one
// after the other or in one go, take the rectangle round with them.
func TestRectangleSidesMadeHorizontal(t *testing.T) {
	t.Parallel()
	for _, l := range nearWrongAxis() {
		for _, atOnce := range []bool{false, true} {
			d := api.New()
			corners := []api.Vec{l.way(d, 0, 0), l.way(d, 20, 0), l.way(d, 20, 12), l.way(d, 0, 12)}
			var sides []api.Entity
			for i := range corners {
				sides = append(sides, d.Sketch.Line(corners[i], corners[(i+1)%4]))
			}
			for i := range sides {
				d.Constrain.Coincident(sides[i].End(), sides[(i+1)%4].Start())
			}
			d.Edit.Regen()
			level, upright := sides[0:3:3], sides[1:4:4]
			if l.vertical {
				level, upright = upright, level
			}
			constrain := func() {
				d.Constrain.Horizontal(level[0])
				d.Constrain.Vertical(upright[0])
				d.Constrain.Horizontal(level[2])
				d.Constrain.Vertical(upright[2])
			}
			if atOnce {
				d.Batch(constrain)
			} else {
				constrain()
			}
			d.Edit.Regen()
			l.check(t, "a rectangle", d, sides[0])
			for i, want := range []float64{20, 12, 20, 12} {
				if got := sides[i].Length(); math.Abs(got-want) > 1e-6 {
					t.Errorf("%+v, at once %v: side %d is %g long, not %g", l, atOnce, i, got, want)
				}
			}
		}
	}
}

// Further off the wrong axis the line is solved as the equation has it: each
// end goes straight to the height midway, no bit to the side.
func TestLineOffAxisLevelledStraight(t *testing.T) {
	t.Parallel()
	for off := 16.0; off <= 90; off += 2 {
		for _, lean := range []float64{1, -1} {
			d := api.New()
			line := axisLine{false, lean, off}.draw(d)
			d.Edit.Regen()
			a, b := line.Start().Pos(), line.End().Pos()
			d.Constrain.Horizontal(line)
			d.Edit.Regen()
			middle := (a.Y + b.Y) / 2
			for i, now := range []api.Vec{line.Start().Pos(), line.End().Pos()} {
				if was := []api.Vec{a, b}[i]; now.X != was.X || math.Abs(now.Y-middle) > 1e-12 {
					t.Errorf("%g° off, leaning %g: end %d went from %v to %v, not straight to %g", off, lean, i, was, now, middle)
				}
			}
		}
	}
}

// Two points no line joins have no length to keep, and go to one height
// straight. A line that is held where it is isn't turned.
func TestLinesKeptFromAxis(t *testing.T) {
	t.Parallel()
	for _, off := range []float64{0, 1e-3, 1, 10} {
		l := axisLine{false, 1, off}
		d := api.New()
		a, b := d.Sketch.Point(l.way(d, 0, 0)), d.Sketch.Point(l.way(d, 20, 0))
		d.Edit.Regen()
		x := []float64{a.Pos().X, b.Pos().X}
		d.Constrain.Horizontal(a, b)
		d.Edit.Regen()
		if got := []float64{a.Pos().X, b.Pos().X}; !d.Active().Solved() || !slices.Equal(got, x) {
			t.Errorf("%g° off: two points went along to %v from %v", off, got, x)
		}

		d = api.New()
		line := l.draw(d)
		d.Constrain.Lock(line.Start())
		d.Constrain.Lock(line.End())
		d.Edit.Regen()
		was := []api.Vec{line.Start().Pos(), line.End().Pos()}
		d.Constrain.Horizontal(line)
		d.Edit.Regen()
		if now := []api.Vec{line.Start().Pos(), line.End().Pos()}; d.Active().Solved() || !slices.Equal(now, was) {
			t.Errorf("%g° off: solved %v, a line locked at both ends went from %v to %v", off, d.Active().Solved(), was, now)
		}
	}
}

// The line turned, it stays level and solved as its end is dragged about,
// past its other end too.
func TestLevelledLineDragged(t *testing.T) {
	t.Parallel()
	d := api.New()
	line := axisLine{false, 1, 0.01}.draw(d)
	d.Constrain.Lock(line.Start())
	d.Constrain.Horizontal(line)
	for i := range 36 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 18)
		line.End().MoveTo(api.V(3+30*cos, 4+30*sin, 0))
		d.Edit.Regen()
		got := line.End().Pos()
		if !d.Active().Solved() || math.Abs(got.Y-4) > 1e-9 || math.Abs(got.X-3-30*cos) > 1e-6 {
			t.Errorf("dragged round by %d°: solved %v, the end at %v, not %g along", 10*i, d.Active().Solved(), got, 30*cos)
		}
	}
}
