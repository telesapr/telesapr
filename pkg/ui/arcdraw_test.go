package ui

import (
	"fmt"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// An arc's end clicked where the arc starts, or near enough to a point
// there to be put on it, places nothing and leaves the arc being drawn:
// an arc of no radius can't be solved. A right click there cancels it.
func TestArcEndOnItsStart(t *testing.T) {
	t.Parallel()
	do := func(r *uiScriptRunner, lines ...string) {
		for _, l := range lines {
			r.step(l)
			r.settle()
		}
	}
	arcs := func(r *uiScriptRunner) int {
		n := 0
		for i := range r.ss.SK.Entities {
			if r.ss.SK.Entities[i].Type == core.EntityArcOfCircle {
				n++
			}
		}
		return n
	}
	for _, tc := range []struct{ name, x, y string }{
		{"same place", "200", "200"},
		{"near the point it starts on", "206", "203"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newUIScriptRunner(t)
			at := " " + tc.x + " " + tc.y
			do(r, "key s", "move 100 200", "down L 100 200", "up L 100 200",
				"move 200 200", "down L 200 200", "up L 200 200", "key esc",
				"key a", "move 200 200", "down L 200 200", "up L 200 200",
				"move 260 260", "move"+at, "down L"+at, "up L"+at)
			if op := r.ss.GW.pending.operation; op != pendingDraggingNewArcPoint {
				t.Fatalf("after the click the pending operation is %d, want the arc's", op)
			}
			do(r, "down R"+at, "up R"+at)
			if n := arcs(r); n != 0 {
				t.Errorf("a right click left %d arcs, want none", n)
			}

			do(r, "key a", "move 200 200", "down L 200 200", "up L 200 200",
				"move 260 260", "move"+at, "down L"+at, "up L"+at,
				"move 260 260", "move 300 200", "down L 300 200", "up L 300 200")
			if n := arcs(r); n != 1 {
				t.Fatalf("%d arcs, want 1", n)
			}
			g := r.ss.SK.Group(r.ss.GW.activeGroupH())
			if g.Solved.How != core.SolveOkay {
				t.Errorf("the group's solve is %v, want okay", g.Solved.How)
			}
		})
	}
}

// drawing is a script runner for drawing at places in mm: 5 pixels each,
// from the middle of the window, with y up.
type drawing struct{ *uiScriptRunner }

func newDrawing(t *testing.T) *drawing { return &drawing{newUIScriptRunner(t)} }

func (d *drawing) do(lines ...string) {
	for _, l := range lines {
		d.step(l)
		d.settle()
	}
}

func (d *drawing) pixel(x, y float64) string { return fmt.Sprintf(" %g %g", 300+5*x, 300-5*y) }

// click moves to x, y by way of near it, as a hand does, and clicks.
func (d *drawing) click(x, y float64) {
	d.do("move"+d.pixel(x+1, y+1), "move"+d.pixel(x, y), "move"+d.pixel(x, y), "down L"+d.pixel(x, y), "up L"+d.pixel(x, y))
}

func (d *drawing) line(ax, ay, bx, by float64) {
	d.do("key s")
	d.click(ax, ay)
	d.click(bx, by)
	d.do("key esc")
}

func (d *drawing) drag(fx, fy, tx, ty float64) {
	d.do("move"+d.pixel(fx, fy), "move"+d.pixel(fx, fy), "down L"+d.pixel(fx, fy))
	for i := 1; i <= 8; i++ {
		t := float64(i) / 8
		d.do("move" + d.pixel(fx+t*(tx-fx), fy+t*(ty-fy)) + " L")
	}
	d.do("up L" + d.pixel(tx, ty))
}

// arcs are the arcs drawn, as their centre, start and end.
func (d *drawing) arcs() (out [][3]geom.Vector) {
	sk := d.ss.SK
	for i := range sk.Entities {
		if e := &sk.Entities[i]; e.Type == core.EntityArcOfCircle {
			var a [3]geom.Vector
			for k := range a {
				a[k] = sk.Entity(e.Point[k]).PointGetNum(sk)
			}
			out = append(out, a)
		}
	}
	return out
}

func (d *drawing) constraints(typ core.ConstraintType) (n int) {
	for i := range d.ss.SK.Constraints {
		if d.ss.SK.Constraints[i].Type == typ {
			n++
		}
	}
	return n
}

func (d *drawing) wantArc(t *testing.T, center, start, end geom.Vector) {
	t.Helper()
	arcs := d.arcs()
	if len(arcs) != 1 {
		t.Fatalf("%d arcs, want 1", len(arcs))
	}
	for k, want := range []geom.Vector{center, start, end} {
		if arcs[0][k].Minus(want).Magnitude() > 0.02 {
			t.Errorf("point %d of the arc is at %v, want %v", k+1, arcs[0][k], want)
		}
	}
	if how := d.ss.SK.Group(d.ss.GW.activeGroupH()).Solved.How; how != core.SolveOkay {
		t.Errorf("the solve is %v, want okay", how)
	}
}

func mm(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }

// An arc started at the end of a line goes on along it, to either side,
// and is made tangent; with Ctrl it is a half circle.
func TestArcGoesOnFromLine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		x, y               float64
		ctrl               bool
		center, start, end geom.Vector
		tangents           int
	}{
		{"left", 20, 30, false, mm(10, 30), mm(10, 20), mm(20, 30), 1},
		{"right", 20, 10, false, mm(10, 10), mm(20, 10), mm(10, 20), 1},
		{"ctrl", 20, 30, true, mm(15, 25), mm(10, 20), mm(20, 30), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := newDrawing(t)
			d.line(-20, 20, 10, 20)
			d.do("key a")
			d.click(10, 20)
			if tc.ctrl {
				d.do("move"+d.pixel(19, 29)+" ctrl", "move"+d.pixel(tc.x, tc.y)+" ctrl",
					"down L"+d.pixel(tc.x, tc.y)+" ctrl", "up L"+d.pixel(tc.x, tc.y)+" ctrl")
			} else {
				d.click(tc.x, tc.y)
			}
			d.wantArc(t, tc.center, tc.start, tc.end)
			if n := d.constraints(core.ConstraintArcLineTangent); n != tc.tangents {
				t.Errorf("%d tangent constraints, want %d", n, tc.tangents)
			}
			if n := d.constraints(core.ConstraintPointsCoincident); n != 1 {
				t.Errorf("%d coincidences, want the arc's with the line", n)
			}
		})
	}
}

// Arcs through three points and from the centre, each way round, and what
// Esc and a right click leave part way.
func TestArcOtherWays(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, menu string, points ...float64) *drawing {
		d := newDrawing(t)
		d.do("menu Sketch|" + menu)
		for i := 0; i < len(points); i += 2 {
			d.click(points[i], points[i+1])
		}
		return d
	}
	const through, center = "Arc Through Three Points", "Arc From Center"
	t.Run("through below", func(t *testing.T) {
		t.Parallel()
		run(t, through, -20, 10, 20, 10, 0, 0).wantArc(t, mm(0, 25), mm(-20, 10), mm(20, 10))
	})
	t.Run("through above", func(t *testing.T) {
		t.Parallel()
		run(t, through, -20, 10, 20, 10, 0, 20).wantArc(t, mm(0, -5), mm(20, 10), mm(-20, 10))
	})
	t.Run("center left round", func(t *testing.T) {
		t.Parallel()
		d := run(t, center, 10, 10, 30, 10)
		d.do("move"+d.pixel(29, 16), "move"+d.pixel(10, 32))
		d.click(-15, 10)
		d.wantArc(t, mm(10, 10), mm(30, 10), mm(-10, 10))
	})
	t.Run("center right round", func(t *testing.T) {
		t.Parallel()
		d := run(t, center, 10, 10, 30, 10)
		d.do("move"+d.pixel(29, 4), "move"+d.pixel(12, -12), "move"+d.pixel(-12, 12))
		d.click(10, 40)
		d.wantArc(t, mm(10, 10), mm(10, 30), mm(30, 10))
	})
	t.Run("esc and right click", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			menu   string
			points []float64
			key    string
			left   int
		}{
			{through, []float64{-20, 10, 20, 10}, "key esc", 0},
			{through, []float64{-20, 10, 20, 10}, "", 1},
			{center, []float64{10, 10}, "key esc", 0},
			{center, []float64{10, 10}, "", 0},
			{center, []float64{10, 10, 30, 10}, "key esc", 0},
		} {
			d := run(t, tc.menu, tc.points...)
			d.do("move" + d.pixel(5, -10))
			if tc.key != "" {
				d.do(tc.key)
			} else {
				d.do("down R"+d.pixel(5, -10), "up R"+d.pixel(5, -10))
			}
			if n := len(d.arcs()); n != tc.left || d.ss.GW.pending.operation != pendingNone {
				t.Errorf("%s after %v, %q: %d arcs, pending %d; want %d and none", tc.menu, tc.points, tc.key, n, d.ss.GW.pending.operation, tc.left)
			}
		}
	})
}

// The hint for an arc's end says which way it goes as the screen shows it.
func TestArcHintFromBehind(t *testing.T) {
	t.Parallel()
	for _, behind := range []bool{false, true} {
		d := newDrawing(t)
		want := "click end of arc (draws anti-clockwise)"
		if behind {
			d.ss.GW.view.ProjRight = d.ss.GW.view.ProjRight.ScaledBy(-1)
			want = "click end of arc (draws clockwise)"
		}
		d.do("key a")
		d.click(20, 20)
		if got := d.ss.GW.pending.description; got != want {
			t.Errorf("from behind %v: %q, want %q", behind, got, want)
		}
	}
}

// Dragging an arc's curve changes its radius, and moves the whole of it
// where a dimension holds that; dragging its centre moves it.
func TestDragArc(t *testing.T) {
	t.Parallel()
	draw := func(t *testing.T, radius bool) *drawing {
		d := newDrawing(t)
		d.do("key a")
		d.click(0, 10)
		d.click(20, 10)
		if radius {
			sk := d.ss.SK
			for i := range sk.Entities {
				if e := &sk.Entities[i]; e.Type == core.EntityArcOfCircle {
					sk.AddConstraintRemember(&core.Constraint{Type: core.ConstraintDiameter, Group: e.Group, Workplane: e.Workplane,
						EntityA: e.H, ValA: 20, Other: true}, false)
					break
				}
			}
		}
		d.wantArc(t, mm(10, 10), mm(0, 10), mm(20, 10))
		return d
	}
	t.Run("curve", func(t *testing.T) {
		t.Parallel()
		d := draw(t, false)
		d.drag(10, 0, 10, -5)
		d.wantArc(t, mm(10, 10), mm(-5, 10), mm(25, 10))
	})
	t.Run("curve of a radius held", func(t *testing.T) {
		t.Parallel()
		d := draw(t, true)
		d.drag(10, 0, 10, -5)
		d.wantArc(t, mm(10, 5), mm(0, 5), mm(20, 5))
	})
	t.Run("centre", func(t *testing.T) {
		t.Parallel()
		d := draw(t, false)
		d.drag(10, 10, 15, 20)
		d.wantArc(t, mm(15, 20), mm(5, 20), mm(25, 20))
	})
}
