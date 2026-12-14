package sketch_test

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// setbacks are how far a chamfer of a block's edge along x at y = 0,
// z = h cuts back on the front face (y = 0) and on the top (z = h):
// read from the solid's vertices at x = 0.
func setbacks(t *testing.T, g api.Group, h float64) (front, top float64) {
	t.Helper()
	front, top = -1, -1
	for _, v := range g.Solid().Vertices() {
		p := v.Pos()
		if math.Abs(p.X) > 1e-9 {
			continue
		}
		switch {
		case math.Abs(p.Y) < 1e-9 && p.Z < h-1e-9 && p.Z > 1e-9:
			front = h - p.Z
		case math.Abs(p.Z-h) < 1e-9 && p.Y > 1e-9 && p.Y < 5:
			top = p.Y
		}
	}
	if front < 0 || top < 0 {
		t.Fatalf("no chamfer at the block's end: front %g, top %g", front, top)
	}
	return front, top
}

// A chamfer of two distances (roadmap 28.1): the first on the edge's
// face of the lower identity, the second on the other; swapping them
// turns it round.
func TestChamferTwoDistances(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 10, 10, 5)
	edge := lineAlong(t, ex, api.V(0, 0, 5), api.V(10, 0, 5))
	c := d.Features.Chamfer([]api.Entity{edge}, 1, "")
	before := saved(t, d)
	step(d)
	c.AsChamfer().SetSecondDistance(2)
	if p := c.Problem(); p != "" {
		t.Fatal(p)
	}
	undoRedo(t, d, before)
	r := c.Analyze().Check()
	if !r.Sound() || math.Abs(r.Volume-(500-0.5*1*2*10)) > 1e-6 {
		t.Fatalf("chamfer of 1 and 2: %s", r.String())
	}
	frontID := c.Solid().FaceAt(api.V(5, 0, 1)).ID()
	topID := c.Solid().FaceAt(api.V(5, 8, 5)).ID()
	front, top := setbacks(t, c, 5)
	wantFront, wantTop := 1.0, 2.0
	if topID < frontID {
		wantFront, wantTop = 2, 1
	}
	if math.Abs(front-wantFront) > 1e-9 || math.Abs(top-wantTop) > 1e-9 {
		t.Fatalf("set back %g on the front and %g on the top, want %g and %g", front, top, wantFront, wantTop)
	}
	c.AsChamfer().SwapDistances()
	if c.AsChamfer().Distance() != 2 || c.AsChamfer().SecondDistance() != 1 {
		t.Fatalf("swapped: %g and %g", c.AsChamfer().Distance(), c.AsChamfer().SecondDistance())
	}
	if f, tp := setbacks(t, c, 5); math.Abs(f-wantTop) > 1e-9 || math.Abs(tp-wantFront) > 1e-9 {
		t.Fatalf("swapped: set back %g on the front and %g on the top", f, tp)
	}
	c.AsChamfer().SwapDistances()

	// In the file, in the document's unit, with an expression.
	if err := c.SetExpr(sketch.GroupValC, "1+1"); err != nil {
		t.Fatal(err)
	}
	d.Edit.Regen()
	back := roundTrip(t, d)
	bc := back.Group(c.Name())
	if bc.AsChamfer().SecondDistance() != 2 || bc.Expr(sketch.GroupValC) != "1+1" {
		t.Fatalf("reopened: %g, %q", bc.AsChamfer().SecondDistance(), bc.Expr(sketch.GroupValC))
	}

	// Back to one distance.
	c.AsChamfer().SetSecondDistance(0)
	if v := c.Analyze().Check().Volume; math.Abs(v-495) > 1e-6 {
		t.Fatalf("one distance again: %g", v)
	}

	// In inches: a quarter and a half of one, which read back exactly.
	d = api.New()
	ex = block(d, 0, 0, 30, 30, 30)
	c = d.Features.Chamfer([]api.Entity{lineAlong(t, ex, api.V(0, 0, 30), api.V(30, 0, 30))}, 6.35, "")
	c.AsChamfer().SetSecondDistance(12.7)
	d.View.SetUnits(core.UnitInches)
	back = roundTrip(t, d)
	if v := back.Group(c.Name()).AsChamfer().SecondDistance(); v != 12.7 {
		t.Fatalf("reopened in inches: %g mm", v)
	}
}

// Where chamfers of two distances meet at a corner, the local edit
// can't cut them; the wedges do.
func TestChamferTwoDistancesCorner(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 10, 10, 10)
	edges := []api.Entity{
		lineAlong(t, ex, api.V(0, 0, 10), api.V(10, 0, 10)),
		lineAlong(t, ex, api.V(10, 0, 10), api.V(10, 10, 10)),
		lineAlong(t, ex, api.V(10, 0, 0), api.V(10, 0, 10)),
	}
	c := d.Features.Chamfer(edges, 1, "")
	c.AsChamfer().SetSecondDistance(2)
	r := c.Analyze().Check()
	// Three prisms of 1*10 each, less what they share at the corner.
	if c.Problem() != "" || !r.Sound() || r.Volume > 1000-30+4 || r.Volume < 1000-30 {
		t.Fatalf("chamfered corner: %q %s", c.Problem(), r.String())
	}
}

// Two edges chamfered by two distances meet above a third left sharp:
// at a block's top corner, cutting, and at the foot of a block standing
// on a plate, filling, where the block's upright edge stays sharp and a
// side face grows out to the mitre.
func TestChamferTwoDistancesPair(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 10, 10, 10)
	c := d.Features.Chamfer([]api.Entity{
		lineAlong(t, ex, api.V(0, 0, 10), api.V(10, 0, 10)),
		lineAlong(t, ex, api.V(10, 0, 10), api.V(10, 10, 10)),
	}, 1, "")
	before := saved(t, d)
	step(d)
	c.AsChamfer().SetSecondDistance(2)
	undoRedo(t, d, before)
	// Two prisms of 1*2/2*10 less the pyramid both take at the corner.
	if r := c.Analyze().Check(); c.Problem() != "" || !r.Sound() || math.Abs(r.Volume-(1000-20+4.0/3)) > 1e-6 {
		t.Fatalf("top corner: %q %s", c.Problem(), r.String())
	}

	d = api.New()
	plate := block(d, 0, 0, 20, 20, 5)
	d.Features.SketchOnFace(plate.Solid().FaceAt(api.V(15, 15, 5)), "")
	d.Sketch.Rect(api.V(5, 5, 5), api.V(10, 10, 5))
	up := d.Features.Extrude(10, "")
	c = d.Features.Chamfer([]api.Entity{
		lineAlong(t, up, api.V(5, 10, 5), api.V(10, 10, 5)),
		lineAlong(t, up, api.V(10, 5, 5), api.V(10, 10, 5)),
	}, 1, "")
	c.AsChamfer().SetSecondDistance(2)
	// OpenCASCADE's makeChamfer of the same, either way round
	// (testdata/topo/chamfer-corners.txt has the corner's other cases).
	r := c.Analyze().Check()
	if c.Problem() != "" || !r.Sound() || r.Volume < 2250+9 || r.Volume > 2250+12 {
		t.Fatalf("foot: %q %s", c.Problem(), r.String())
	}
}

// A circular edge chamfered by two distances is cut by a cone of
// another angle: a triangle of legs a across and b along the axis
// turned about it, whose centroid is a third of a in from the rim.
func TestChamferTwoDistancesCircle(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Edit.SetChordTolerance(0.002)
	d.Sketch.Circle(api.V(0, 0, 0), 5)
	ex := d.Features.Extrude(10, "")
	var rim api.Entity
	for _, e := range ex.Entities() {
		if e.Kind() == "circle" && math.Abs(e.Center().Pos().Z-10) < 1e-9 {
			rim = e
		}
	}
	before := ex.Analyze().Check().Volume
	c := d.Features.Chamfer([]api.Entity{rim}, 1, "")
	c.AsChamfer().SetSecondDistance(2)
	r := c.Analyze().Check()
	took := before - r.Volume
	cut := func(a, b float64) float64 { return 2 * math.Pi * (5 - a/3) * a * b / 2 }
	if c.Problem() != "" || !r.Sound() ||
		math.Abs(took-cut(1, 2)) > 0.005*cut(1, 2) && math.Abs(took-cut(2, 1)) > 0.005*cut(2, 1) {
		t.Fatalf("%q, %s: took %g, want %g or %g", c.Problem(), r.String(), took, cut(1, 2), cut(2, 1))
	}
	c.AsChamfer().SwapDistances()
	took2 := before - c.Analyze().Check().Volume
	if math.Abs(took2-took) < 0.1 {
		t.Fatalf("swapping the distances took %g, as before", took2)
	}
}

// The rim where a cylinder meets a ball, which only the rolling ball
// cuts, chamfered by two distances: the second was ignored there, with
// nothing said (seen 2026-12-13). The cut is the solid less its section
// with the corner cut off straight, turned: the same after a swap as
// with the distances given the other way round, and after saving and
// loading.
func TestChamferTwoDistancesBall(t *testing.T) {
	t.Parallel()
	// A rod of 4, its end domed to a ball of 6.
	z := math.Sqrt(20)
	d := api.New()
	d.Edit.SetChordTolerance(0.005)
	d.Features.SketchIn(d.Workplane("ZX"), "")
	axis := d.Sketch.Line(api.V(0, 0, -9), api.V(0, 0, 15))
	axis.SetConstruction(true)
	d.Sketch.Arc(api.V(0, 0, 0), api.V(0, 0, 6), api.V(4, 0, z))
	d.Sketch.Polyline(false, api.V(4, 0, z), api.V(4, 0, -6), api.V(0, 0, -6), api.V(0, 0, 6))
	g := d.Features.Lathe(axis, "")
	if p := g.Problem(); p != "" {
		t.Fatal(p)
	}
	// cut is what distances down along the cylinder and across the ball
	// take from the domed rod: pi times the integral of the radius
	// squared, down the cylinder, up the cone and back along the ball.
	cut := func(down, across float64) float64 {
		a0 := math.Atan2(z, 4)
		a1 := a0 + 2*math.Asin(across/12)
		r, h := 6*math.Cos(a1), 6*math.Sin(a1)
		ball := func(a float64) float64 { return 216 * (math.Sin(a) - math.Pow(math.Sin(a), 3)/3) }
		return math.Pi * (-16*down + (h-z+down)*(16+4*r+r*r)/3 + ball(a0) - ball(a1)) * -1
	}
	before := g.Analyze().Volume()
	c := d.Features.ChamferSolid([]api.SolidEdge{g.Solid().EdgeAt(api.V(4, 0, z))}, 1, "")
	took := func(g api.Group) float64 {
		t.Helper()
		if r := g.Analyze().Check(); g.Problem() != "" || !r.Sound() {
			t.Fatalf("%q, %s", g.Problem(), r.String())
		}
		return before - g.Analyze().Volume()
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.01*want }
	if got := took(c); !near(got, cut(1, 1)) {
		t.Errorf("at 1 took %g, want %g", got, cut(1, 1))
	}
	c.AsChamfer().SetSecondDistance(2.5)
	down, across := 1.0, 2.5
	if s := c.Solid(); s.FaceAt(api.V(0, 0, 6)).ID() < s.FaceAt(api.V(4, 0, 0)).ID() {
		down, across = across, down
	}
	one := took(c)
	if !near(one, cut(down, across)) {
		t.Errorf("at 1 and 2.5 took %g, want %g", one, cut(down, across))
	}
	// Not roundTrip: a lathe's chamfer comes back with other last digits,
	// at one distance too (ROADMAP.md).
	file := filepath.Join(t.TempDir(), "ball.tlspr")
	if err := d.File.Save(file); err != nil {
		t.Fatal(err)
	}
	back, err := api.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	back.Edit.SetChordTolerance(0.005)
	if got := took(back.Group(c.Name())); math.Abs(got-one) > 1e-4 {
		t.Errorf("loaded, took %g, saved %g", got, one)
	}
	c.AsChamfer().SwapDistances()
	if got := took(c); !near(got, cut(across, down)) {
		t.Errorf("swapped, took %g, want %g", got, cut(across, down))
	}
}

func TestChamferTwoDistancesRefused(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 10, 10, 5)
	edge := lineAlong(t, ex, api.V(0, 0, 5), api.V(10, 0, 5))
	c := d.Features.Chamfer([]api.Entity{edge}, 1, "")
	for name, tc := range map[string]struct {
		fn   func()
		want string
	}{
		"negative":       {func() { c.AsChamfer().SetSecondDistance(-1) }, "more than zero"},
		"swap one":       {func() { c.AsChamfer().SwapDistances() }, "has one distance"},
		"not a chamfer":  {func() { ex.AsChamfer().SetSecondDistance(1) }, "chamfer"},
		"read extrusion": {func() { ex.AsChamfer().SecondDistance() }, "chamfer"},
	} {
		func() {
			defer func() {
				err, ok := recover().(error)
				if !ok || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%s: %v, want an error saying %q", name, err, tc.want)
				}
			}()
			tc.fn()
		}()
	}
	if err := c.SetExpr(sketch.GroupValC, "-1"); err == nil {
		t.Error("a second distance of -1 was taken")
	}
	// Wider than the face.
	c.AsChamfer().SetSecondDistance(20)
	if p := c.Problem(); p == "" {
		t.Error("a second distance wider than the face made no problem")
	}
}

// The second distance, the swap and the same are the sketch's, which
// refuses a group that is not a chamfer and a swap of one distance.
func TestChamferDistancesOnSketch(t *testing.T) {
	t.Parallel()
	d := api.New()
	ex := block(d, 0, 0, 10, 10, 5)
	sk := d.Host().Sketch()
	if err := sk.SetChamferSecondDistance(ex.H, 2); err == nil || !strings.Contains(err.Error(), "not a chamfer") {
		t.Errorf("an extrusion's second distance: %v", err)
	}
	if err := sk.SwapChamferDistances(ex.H); err == nil {
		t.Error("swapped an extrusion's distances")
	}
	c := d.Features.Chamfer([]api.Entity{lineAlong(t, ex, api.V(0, 0, 5), api.V(10, 0, 5))}, 1, "")
	if err := sk.SwapChamferDistances(c.H); err == nil || !strings.Contains(err.Error(), "one distance") {
		t.Errorf("swap of one distance: %v", err)
	}
	if err := sk.SetChamferSecondDistance(c.H, -1); err == nil {
		t.Error("a negative second distance")
	}
	if err := sk.SetChamferSecondDistance(c.H, 3); err != nil {
		t.Fatal(err)
	}
	if err := sk.SwapChamferDistances(c.H); err != nil {
		t.Fatal(err)
	}
	if g := sk.Group(c.H); g.ValB != 3 || g.ValC != 1 {
		t.Errorf("after the swap %g, %g", g.ValB, g.ValC)
	}
	if err := sk.SameChamferDistances(c.H); err != nil {
		t.Fatal(err)
	}
	if g := sk.Group(c.H); g.ValC != 0 || g.ExprC != "" {
		t.Errorf("after same %g %q", g.ValC, g.ExprC)
	}
}
