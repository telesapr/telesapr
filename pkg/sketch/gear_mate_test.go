package sketch_test

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// discFile saves a disc of radius r about its origin with a hole on its
// axis, and another off it, on x, to see its turn by.
func discFile(t testing.TB, dir string, r float64) string {
	t.Helper()
	d := api.New()
	d.Sketch.Circle(api.V(0, 0, 0), r)
	d.Sketch.Circle(api.V(0, 0, 0), 2)
	d.Sketch.Circle(api.V(r/2, 0, 0), 1)
	d.Features.Extrude(4, "")
	path := filepath.Join(dir, fmt.Sprintf("disc%g.tlspr", r))
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// plateFile saves a plate with a hole on each of the points at.
func plateFile(t testing.TB, dir string, at ...api.Vec) string {
	t.Helper()
	d := api.New()
	d.Sketch.Rect(api.V(-100, -100, 0), api.V(200, 100, 0))
	for _, p := range at {
		d.Sketch.Circle(p, 2)
	}
	d.Features.Extrude(4, "")
	path := filepath.Join(dir, "plate.tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// circleAt is a circle of g of radius r whose centre is at z, and at x
// where x is a number.
func circleAt(t testing.TB, g api.Group, r, x, z float64) api.Entity {
	t.Helper()
	for _, e := range g.Entities() {
		if e.Kind() != "circle" || math.Abs(e.Radius()-r) > 1e-6 {
			continue
		}
		if p := e.Center().Pos(); math.Abs(p.Z-z) < 1e-6 && (math.IsNaN(x) || math.Abs(p.X-x) < 1e-6) {
			return e
		}
	}
	t.Fatalf("%s has no circle of radius %g at x %g, z %g", g.Name(), r, x, z)
	return api.Entity{}
}

var anyX = math.NaN()

// train is discs of the radii, each driven or free on an axle of a plate,
// the first at the origin and each next to the one before along x.
type train struct {
	d      *api.Doc
	plate  api.Group
	discs  []api.Group
	marks  []api.Entity // the holes off the discs' axes
	rims   []api.Entity
	radii  []float64
	driven api.DrivenMate
}

// newTrain makes a train, the disc drive on a driven hinge.
func newTrain(t testing.TB, drive int, radii ...float64) *train {
	t.Helper()
	dir := t.TempDir()
	var at []api.Vec
	x := 0.0
	for i, r := range radii {
		if i > 0 {
			x += radii[i-1] + r
		}
		at = append(at, api.V(x, 0, 0))
	}
	tr := &train{d: api.New(), radii: radii}
	link := func(path, name string) api.Group {
		g, err := tr.d.Assembly.LinkAt(path, name)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	tr.plate = link(plateFile(t, dir, at...), "plate")
	for i, r := range radii {
		g := link(discFile(t, dir, r), fmt.Sprintf("disc%d", i))
		g.AsLink().SetMoves(true)
		tr.discs = append(tr.discs, g)
	}
	tr.d.Sketch.Anywhere3D()
	for i, g := range tr.discs {
		axle, bore := circleAt(t, tr.plate, 2, at[i].X, 0), circleAt(t, g, 2, anyX, 0)
		if i == drive {
			tr.driven = tr.d.Assembly.HingeDriven(axle, bore)
		} else {
			tr.d.Assembly.Concentric(axle, bore)
		}
		lo, _ := endFaces(g)
		plo, _ := endFaces(tr.plate)
		tr.d.Assembly.Flush(plo, lo)
		tr.marks = append(tr.marks, circleAt(t, g, 1, anyX, 0))
		tr.rims = append(tr.rims, circleAt(t, g, radii[i], anyX, 0))
	}
	tr.d.Edit.Regen()
	return tr
}

// endFaces are g's lowest and highest flat faces across z.
func endFaces(g api.Group) (lo, hi api.Entity) {
	for _, e := range g.Entities() {
		if e.Kind() != "face" || math.Abs(e.FaceNormal().Z) < 0.99 {
			continue
		}
		if lo.H.V == 0 || e.FacePoint().Z < lo.FacePoint().Z {
			lo = e
		}
		if hi.H.V == 0 || e.FacePoint().Z > hi.FacePoint().Z {
			hi = e
		}
	}
	return lo, hi
}

// angle is where disc i's mark is about its axis, in degrees.
func (tr *train) angle(i int) float64 {
	p := tr.marks[i].Center().Pos().Minus(tr.rims[i].Center().Pos())
	return math.Atan2(p.Y, p.X) * 180 / math.Pi
}

// set gives the drive the value v and regenerates.
func (tr *train) set(t testing.TB, v float64) {
	t.Helper()
	if err := tr.d.Params.Set(tr.driven.Param, fmt.Sprint(v)); err != nil {
		t.Fatal(err)
	}
	tr.d.Edit.Regen()
}

// want requires every disc solved and turned from its angle in from by
// its rate for a degree of the drive, the drive at v.
func (tr *train) want(t testing.TB, v float64, from, rate []float64) {
	t.Helper()
	for i := range tr.discs {
		if !tr.discs[i].Solved() {
			t.Fatalf("drive %g: %s not solved", v, tr.discs[i].Name())
		}
		if off := math.Remainder(tr.angle(i)-from[i]-rate[i]*v, 360); math.Abs(off) > 1e-5 {
			t.Fatalf("drive %g: disc %d is %g out", v, i, off)
		}
	}
}

// Two gears of 1 to 3, the first driven round three times: the second
// goes once round the other way, the same whether the drive goes there
// in steps of any size or in one, back again, and past a save.
func TestGearCountsWholeTurns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		steps []float64
	}{
		{"small steps", seq(0, 1080, 20)},
		{"large steps", seq(0, 1080, 200)},
		{"one step", []float64{1080}},
		{"whole turns", []float64{360, 720, 1080, 360, 0}},
		{"back past the start", []float64{1080, 500, -790, 0}},
		{"a hundred turns", []float64{36000, 36100, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := newTrain(t, 0, 10, 30)
			c := tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 20, 60)
			tr.d.Edit.Regen()
			from, rate := []float64{tr.angle(0), tr.angle(1)}, []float64{1, -1.0 / 3}
			tr.want(t, 0, from, rate)
			if got := tr.discs[1].Dof(); got != 0 {
				t.Errorf("%d degrees of freedom left, want 0", got)
			}
			if c.Expr() != "20/60" {
				t.Errorf("the ratio is %q", c.Expr())
			}
			for _, v := range tc.steps {
				tr.set(t, v)
				tr.want(t, v, from, rate)
			}
		})
	}
}

// seq is from lo past its first step to hi by step, hi the last.
func seq(lo, hi, step float64) []float64 {
	var out []float64
	for v := lo + step; v < hi; v += step {
		out = append(out, v)
	}
	return append(out, hi)
}

// A train of three at 1 to 10 a pair, driven from either end or from
// the middle, in one go: the fast end goes a hundred times round for
// once of the slow one, which no nearest turn would tell.
func TestGearTrain(t *testing.T) {
	t.Parallel()
	for drive, rate := range [][]float64{{1, -10, 100}, {-0.1, 1, -10}, {0.01, -0.1, 1}} {
		t.Run(fmt.Sprint("driven by ", drive), func(t *testing.T) {
			t.Parallel()
			tr := newTrain(t, drive, 10, 10, 10)
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 10, 1)
			tr.d.Assembly.Gear(tr.rims[1], tr.rims[2], 10, 1)
			tr.d.Edit.Regen()
			from := []float64{tr.angle(0), tr.angle(1), tr.angle(2)}
			for _, v := range []float64{50, 1080, 400, 0} {
				tr.set(t, v)
				tr.want(t, v, from, rate)
			}
			tr.d.With(func(sk *sketch.Sketch) {
				if sk.FollowMeshSteps > 60 {
					t.Errorf("%d steps", sk.FollowMeshSteps)
				}
			})
		})
	}
}

// A mate made the same way turns the second part with the first, and
// turned about where the parts are goes on from there; a ratio changed
// counts from where the mate was made.
func TestGearSameWayAndRatio(t *testing.T) {
	t.Parallel()
	tr := newTrain(t, 0, 20, 10)
	c := tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 2, 1)
	c.SetOther(true)
	tr.d.Edit.Regen()
	from := []float64{tr.angle(0), tr.angle(1)}
	tr.set(t, 500)
	tr.want(t, 500, from, []float64{1, 2})
	at := tr.angle(1)
	c.SetOther(false)
	tr.d.Edit.Regen()
	if off := math.Remainder(tr.angle(1)-at, 360); math.Abs(off) > 1e-6 {
		t.Errorf("reversed, the second part jumped by %g", off)
	}
	tr.set(t, 0)
	if off := math.Remainder(tr.angle(1)-at-1000, 360); math.Abs(off) > 1e-5 {
		t.Errorf("reversed and turned back 500, the second part is %g out", off)
	}

	tr = newTrain(t, 0, 20, 10)
	c = tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 2, 1)
	tr.d.Edit.Regen()
	from = []float64{tr.angle(0), tr.angle(1)}
	tr.set(t, 700)
	if err := c.SetExpr("30/7"); err != nil {
		t.Fatal(err)
	}
	tr.d.Edit.Regen()
	tr.want(t, 700, from, []float64{1, -30.0 / 7})
}

// The turns are saved, and undone and redone, with the drawing.
func TestGearSavedAndUndone(t *testing.T) {
	t.Parallel()
	tr := newTrain(t, 0, 10, 30)
	step(tr.d)
	before := saved(t, tr.d)
	c := tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 20, 60)
	tr.d.Edit.Regen()
	undoRedo(t, tr.d, before)
	from, rate := []float64{tr.angle(0), tr.angle(1)}, []float64{1, -1.0 / 3}
	tr.set(t, 500)
	step(tr.d)
	tr.set(t, 1000)
	step(tr.d)
	tr.d.Edit.Undo()
	tr.d.Edit.Regen()
	tr.want(t, 500, from, rate)
	tr.set(t, 700)
	tr.want(t, 700, from, rate)

	path := filepath.Join(t.TempDir(), "gears.tlspr")
	if err := tr.d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	if err := tr.d.File.Load(path); err != nil {
		t.Fatal(err)
	}
	tr.want(t, 700, from, rate)
	tr.set(t, 1080)
	tr.want(t, 1080, from, rate)
	if c.Type().String() != "Gear" {
		t.Errorf("read back as %v", c.Type())
	}
}

// A drag of a gear nobody drives turns the other, round and round.
func TestGearDragged(t *testing.T) {
	t.Parallel()
	for _, noPlan := range []bool{false, true} {
		t.Run(fmt.Sprint("no plan ", noPlan), func(t *testing.T) {
			t.Parallel()
			tr := newTrain(t, -1, 10, 30)
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 3, 1)
			tr.d.Edit.Regen()
			tr.d.With(func(sk *sketch.Sketch) { sk.NoMechanismPlan = noPlan })
			if got := tr.discs[0].Dof(); got != 1 {
				t.Fatalf("%d degrees of freedom, want 1", got)
			}
			from1 := tr.angle(1)
			mark := tr.marks[0].Center()
			c := tr.rims[0].Center().Pos()
			for i := 1; i <= 30; i++ {
				a := float64(i) * 40 * math.Pi / 180
				mark.MoveTo(c.Plus(api.V(5*math.Cos(a), 5*math.Sin(a), 0)))
				tr.d.Edit.Regen()
			}
			if a := math.Remainder(tr.angle(0)-1200, 360); math.Abs(a) > 0.01 {
				t.Fatalf("the dragged disc is %g from where it was dragged", a)
			}
			if off := math.Remainder(tr.angle(1)-from1+3*1200, 360); math.Abs(off) > 0.1 {
				t.Errorf("the other is %g out", off)
			}
		})
	}
}

// A drive past its range fails, and brought back finds the gears where
// they were, no turn lost.
func TestGearPastRange(t *testing.T) {
	t.Parallel()
	tr := newTrain(t, 0, 10, 30)
	tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 20, 60)
	tr.d.Edit.Regen()
	from, rate := []float64{tr.angle(0), tr.angle(1)}, []float64{1, -1.0 / 3}
	tr.set(t, 700)
	tr.driven.SetRange(650, 800)
	tr.want(t, 700, from, rate)
	tr.set(t, 830)
	if tr.discs[0].Solved() {
		t.Fatal("past its range, solved")
	}
	for _, v := range []float64{790, 660} {
		tr.set(t, v)
		tr.want(t, v, from, rate)
	}
}

// What no gear mate can be made of is refused with the reason, and the
// drawing left as it was.
func TestGearRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, want string
		drive      int
		do         func(tr *train)
	}{
		{"one part", "which is one part", -1, func(tr *train) { tr.d.Assembly.Gear(tr.rims[0], tr.marks[0], 1, 2) }},
		{"not a circle", "two circles or arcs", -1, func(tr *train) { tr.d.Assembly.Gear(tr.rims[0], tr.marks[1].Center(), 1, 2) }},
		{"no teeth", "more than 0", -1, func(tr *train) { tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 0, 2) }},
		{"one shaft", "one shaft", -1, func(tr *train) { tr.d.Assembly.Gear(circleAt(t, tr.plate, 2, 0, 0), tr.rims[0], 1, 2) }},
		{"fixed parts", "moves in a mechanism", -1, func(tr *train) {
			for _, g := range tr.discs {
				g.AsLink().SetMoves(false)
			}
			tr.d.Edit.Regen()
			step(tr.d)
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 1, 2)
		}},
		{"in a workplane", "made in 3d", -1, func(tr *train) {
			tr.d.Sketch.InWorkplane(tr.d.Workplane("XY"))
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 1, 2)
		}},
		{"rack of circles", "a line segment", -1, func(tr *train) { tr.d.Assembly.Rack(tr.rims[0], tr.rims[1], 0) }},
		{"twice over", "hold both parts", 0, func(tr *train) {
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 1, 2)
			tr.d.Assembly.Gear(tr.rims[0], tr.rims[1], 1, 3)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := newTrain(t, tc.drive, 10, 30)
			defer func() {
				err, ok := recover().(error)
				if !ok || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%v, want %q", err, tc.want)
				}
				if ok && tc.name != "no teeth" && !errors.Is(err, sketch.ErrCannotMesh) {
					t.Errorf("%v is not ErrCannotMesh", err)
				}
			}()
			tc.do(tr)
		})
	}
}

// testdata/ui/mechanism/gears_meshed.tlspr, two gears of 1 to 3 and a
// rack on the small one, saved with the drive at three turns, opens as
// it was, and goes on from there and back to where the parts were
// meshed.
func TestGearsFixture(t *testing.T) {
	t.Parallel()
	d, err := api.Open(filepath.Join("..", "..", "testdata", "ui", "mechanism", "gears_meshed.tlspr"))
	if err != nil {
		t.Fatal(err)
	}
	gs := d.Groups()
	small, large, rack := gs[len(gs)-3], gs[len(gs)-2], gs[len(gs)-1]
	at := func(g api.Group, r float64) float64 {
		p := circleAt(t, g, 1.5, anyX, 4).Center().Pos().Minus(circleAt(t, g, r, anyX, 4).Center().Pos())
		return math.Atan2(p.Y, p.X) * 180 / math.Pi
	}
	edge := lineAlongY(t, rack)
	for _, v := range []float64{1080, 1500, 90, 0} {
		setParam(t, d, "angle", v)
		if !small.Solved() || small.Dof() != 0 {
			t.Fatalf("angle %g: solved %v, %d DOF", v, small.Solved(), small.Dof())
		}
		a, b := math.Remainder(at(small, 10)-v, 360), math.Remainder(at(large, 30)+v/3, 360)
		y := (edge.Start().Pos().Y + edge.End().Pos().Y) / 2
		if math.Abs(a) > 1e-5 || math.Abs(b) > 1e-5 || math.Abs(y+10*v*math.Pi/180) > 1e-5 {
			t.Errorf("angle %g: the gears are %g and %g out, the rack at %g", v, a, b, y)
		}
	}
}

// lineAlongY is an edge of g along y.
func lineAlongY(t testing.TB, g api.Group) api.Entity {
	t.Helper()
	for _, e := range g.Entities() {
		if e.Kind() == "line" && math.Abs(e.Start().Pos().Y-e.End().Pos().Y) > 40 {
			return e
		}
	}
	t.Fatalf("%s has no edge along y", g.Name())
	return api.Entity{}
}
