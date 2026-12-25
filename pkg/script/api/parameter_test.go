package api

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// plate draws a plate whose width, height and hole come from three
// parameters, and repeats it n times; it returns the plate's sketch
// group, its extrusion and the step and repeat.
func plate(t *testing.T, d *Doc) (Group, Group, Group) {
	t.Helper()
	for _, p := range [][2]string{{"width", "40"}, {"height", "width/2"}, {"hole", "height/4"}, {"n", "2"}} {
		if err := d.Params.Set(p[0], p[1]); err != nil {
			t.Fatal(err)
		}
	}
	sides := d.Sketch.Rect(V(0, 0, 0), V(30, 20, 0))
	for _, c := range []struct {
		c    Constraint
		expr string
	}{
		{d.Constrain.Length(sides[0], 30), "width"},
		{d.Constrain.Length(sides[1], 20), "height"},
	} {
		if err := c.c.SetExpr(c.expr); err != nil {
			t.Fatal(err)
		}
	}
	d.Constrain.Coincident(sides[0].Start(), d.Origin())
	hole := d.Sketch.Circle(V(10, 10, 0), 3)
	if err := d.Constrain.Diameter(hole, 6).SetExpr("hole"); err != nil {
		t.Fatal(err)
	}
	d.Constrain.Distance(hole.Center(), sides[0], 10)
	d.Constrain.Distance(hole.Center(), sides[3], 10)
	sk := d.Active()
	ex := d.Features.Extrude(5, "plate")
	rep := d.Features.Translate(3, V(0, 0, 10), "stack")
	if err := rep.SetExpr(sketch.GroupCopies, "n+1"); err != nil {
		t.Fatal(err)
	}
	return sk, ex, rep
}

func TestParameters(t *testing.T) {
	t.Parallel()
	d := New()
	sk, ex, rep := plate(t, d)
	check := func(width, height, hole float64, copies int) {
		t.Helper()
		lo, hi := ex.Analyze().Bounds()
		if !near(hi.X-lo.X, width) || !near(hi.Y-lo.Y, height) {
			t.Errorf("plate is %g by %g, want %g by %g", hi.X-lo.X, hi.Y-lo.Y, width, height)
		}
		if got := rep.Value(sketch.GroupCopies); int(got) != copies {
			t.Errorf("%v copies, want %d", got, copies)
		}
		want := (width*height - math.Pi*hole*hole/4) * 5 * float64(copies)
		if v := rep.Analyze().Volume(); math.Abs(v-want) > want*0.01 {
			t.Errorf("volume %g, want about %g", v, want)
		}
	}
	check(40, 20, 5, 3)

	if err := d.Params.Set("width", "60"); err != nil {
		t.Fatal(err)
	}
	check(60, 30, 7.5, 3)
	if p, ok := d.Params.Get("hole"); !ok || p.Value != 7.5 || p.Expr != "height/4" || p.Err != "" {
		t.Errorf("hole is %+v", p)
	}
	if got := len(d.Params.List()); got != 4 {
		t.Errorf("%d parameters", got)
	}
	if rep.Expr(sketch.GroupCopies) != "n+1" || rep.Expr(sketch.GroupScale) != "" {
		t.Errorf("copies %q", rep.Expr(sketch.GroupCopies))
	}
	var hole Constraint
	for _, c := range sk.Constraints() {
		if c.Expr() == "hole" {
			hole = c
		}
	}
	if !hole.Valid() || !near(hole.Value(), 7.5) {
		t.Fatalf("hole dimension %v", hole)
	}

	// Rename and delete.
	if err := d.Params.Rename("n", "count"); err != nil {
		t.Fatal(err)
	}
	if got := rep.Expr(sketch.GroupCopies); got != "count+1" {
		t.Errorf("copies %q after the rename", got)
	}
	if got := strings.Join(d.Params.Users("height"), "; "); got != "parameter hole; constraint c00a-pt-pt-distance" {
		t.Errorf("users of height: %s", got)
	}
	if err := d.Params.Delete("height"); err == nil {
		t.Error("a used parameter was deleted")
	}
	if err := d.Params.Set("spare", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Params.Delete("spare"); err != nil {
		t.Fatal(err)
	}

	// The table and the expressions come back from a file, and a save
	// of the reopened file is the same.
	path := filepath.Join(t.TempDir(), "plate.tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"param width = 60\n", "param height = width/2\n", "value = hole\n", "copies = count+1\n"} {
		if !bytes.Contains(saved, []byte(want)) {
			t.Errorf("the file has no %q", want)
		}
	}
	e, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(t.TempDir(), "again.tlspr")
	if err := e.File.Save(again); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(again); !bytes.Equal(b, saved) {
		t.Error("a save of the reopened file differs")
	}
	if err := e.Params.Set("count", "0"); err != nil {
		t.Fatal(err)
	}
	if g := e.Group("stack"); int(g.Value(sketch.GroupCopies)) != 1 {
		t.Errorf("reopened copies %v", g.Value(sketch.GroupCopies))
	}

	// Undo takes a parameter change, one step of a script, back.
	d.h.(interface{ BeginEval() }).BeginEval()
	if err := d.Params.Set("width", "80"); err != nil {
		t.Fatal(err)
	}
	d.Edit.Undo()
	check(60, 30, 7.5, 3)
}

func TestParameterMisuse(t *testing.T) {
	t.Parallel()
	d := New()
	for _, tc := range []struct{ name, expr, want string }{
		{"9", "1", "can't name"},
		{"a", "b", "unknown parameter"},
		{"a", "1/0", "not a number"},
	} {
		if err := d.Params.Set(tc.name, tc.expr); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("SetParameter(%q, %q) = %v", tc.name, tc.expr, err)
		}
	}
	if err := d.Params.Set("a", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Params.Set("b", "a"); err != nil {
		t.Fatal(err)
	}
	if err := d.Params.Set("a", "b"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("cycle gave %v", err)
	}
	if err := d.Params.Rename("zz", "y"); err == nil {
		t.Error("rename of a missing parameter")
	}
	if err := d.Params.Delete("zz"); err == nil {
		t.Error("delete of a missing parameter")
	}
	if _, ok := d.Params.Get("zz"); ok {
		t.Error("a missing parameter was found")
	}

	line := d.Sketch.Line(V(0, 0, 0), V(10, 0, 0))
	length := d.Constrain.Length(line, 10)
	if err := length.SetExpr("q*2"); err == nil {
		t.Error("an unknown name was taken")
	}
	if err := length.SetExpr("a*20"); err != nil {
		t.Fatal(err)
	}
	if !near(line.Length(), 20) || length.Expr() != "a*20" {
		t.Errorf("line %g, expr %q", line.Length(), length.Expr())
	}
	if err := length.SetExpr("2*"); err == nil {
		t.Error("a bad expression was taken")
	}
	if errs := d.Params.Errors(); len(errs) != 0 {
		t.Errorf("errors %v", errs)
	}
	d.With(func(sk *sketch.Sketch) {
		sk.Constraint(length.H).Expr = "gone"
		sk.MarkGroupDirty(sk.Constraint(length.H).Group, false)
	})
	if errs := d.Params.Errors(); len(errs) != 1 || !strings.Contains(errs[0], `unknown parameter "gone"`) {
		t.Errorf("errors %v", errs)
	}

	g := d.Active()
	for name, fn := range map[string]func(){
		"copies of a sketch": func() { _ = g.SetExpr(sketch.GroupCopies, "2") },
		"value of a horizontal": func() {
			_ = d.Constrain.Horizontal(line).SetExpr("1")
		},
	} {
		func() {
			defer func() {
				if _, ok := recover().(error); !ok {
					t.Errorf("%s did not fail", name)
				}
			}()
			fn()
		}()
	}
	if err := g.SetExpr(sketch.GroupScale, "0"); err == nil {
		t.Error("a scale of 0 was taken")
	}
}

// Entities tell how much of them their constraints fix, as the
// drawing colours them.
func TestEntityFree(t *testing.T) {
	t.Parallel()
	d := New()
	line := d.Sketch.Line(V(0, 0, 0), V(10, 5, 0))
	if f := line.Free(); f != sketch.FreedomFree {
		t.Errorf("an unconstrained line is %v", f)
	}
	d.Constrain.Coincident(line.Start(), d.Origin())
	if f := line.Free(); f != sketch.FreedomPartly {
		t.Errorf("a line held at one end is %v", f)
	}
	if f := line.Start().Free(); f != sketch.FreedomFixed {
		t.Errorf("the held end is %v", f)
	}
	d.Constrain.Horizontal(line)
	d.Constrain.Length(line, 10)
	if f := line.Free(); f != sketch.FreedomFixed {
		t.Errorf("a fully constrained line is %v", f)
	}
	if s := sketch.FreedomPartly.String(); s != "partly free" {
		t.Errorf("String %q", s)
	}
	if s := sketch.FreedomUnknown.String() + sketch.FreedomFixed.String() + sketch.FreedomFree.String(); s != "unknownfixedfree" {
		t.Errorf("String %q", s)
	}
	// Over-constrained: the group does not solve, so nothing is known.
	d.Constrain.Length(line, 12).SetReference(false)
	if f := line.Free(); f != sketch.FreedomUnknown {
		t.Errorf("a line of a group that did not solve is %v", f)
	}
}

// A group that does not solve names the constraints to blame.
func TestConflicts(t *testing.T) {
	t.Parallel()
	d := New()
	line := d.Sketch.Line(V(0, 0, 0), V(10, 5, 0))
	g := d.Active()
	d.Constrain.Horizontal(line)
	if c := g.Conflicts(); len(c) != 0 {
		t.Errorf("a solved group has conflicts %v", c)
	}
	a := d.Constrain.Length(line, 10)
	d.Constrain.Vertical(line)
	b := d.Constrain.Length(line, 12)
	b.SetReference(false)
	got := g.Conflicts()
	if g.Solved() || len(got) == 0 {
		t.Fatalf("solved %v, conflicts %v", g.Solved(), got)
	}
	names := map[uint32]bool{}
	for _, c := range got {
		names[c.H.V] = true
	}
	if !names[a.H.V] && !names[b.H.V] {
		t.Errorf("conflicts %v name neither length", got)
	}
}

// Without a window there is no menu to run a command from.
func TestRunCommandWithoutWindow(t *testing.T) {
	t.Parallel()
	d := New()
	if err := d.Edit.RunCommand("View > Zoom To Fit"); err == nil || !strings.Contains(err.Error(), "no window") {
		t.Errorf("RunCommand: %v", err)
	}
	if c := Commands(); c != nil {
		t.Errorf("commands %v with no interface", c)
	}
	if c := d.Host().Commands(); c != nil {
		t.Errorf("the bare host has commands %v", c)
	}
}

func TestMeasure(t *testing.T) {
	t.Parallel()
	d := New()
	a := d.Sketch.Line(V(0, 0, 0), V(30, 40, 0))
	b := d.Sketch.Line(V(0, 0, 0), V(10, 0, 0))
	c := d.Sketch.Circle(V(100, 0, 0), 5)
	for _, tc := range []struct {
		what string
		m    sketch.Measurement
		kind sketch.MeasureKind
		v    float64
	}{
		{"length", d.Analyze.Measure(a), sketch.MeasureLength, 50},
		{"radius", d.Analyze.Measure(c), sketch.MeasureRadius, 5},
		{"distance", d.Analyze.Measure(a.End(), b.End()), sketch.MeasureDistance, math.Hypot(20, 40)},
		{"point to circle", d.Analyze.Measure(b.End(), c), sketch.MeasureDistance, 85},
		{"point to line", d.Analyze.Measure(b.End(), a), sketch.MeasureDistance, 8},
		{"angle", d.Analyze.Measure(a, b), sketch.MeasureAngle, math.Atan2(40, 30) * 180 / math.Pi},
		// Signed along the line's vector, which points from its end to its start.
		{"projected distance", d.Analyze.Measure(a.End(), c.Center(), b), sketch.MeasureDistance, -70},
	} {
		if tc.m.What != tc.what || tc.m.Kind != tc.kind || !near(tc.m.Value, tc.v) {
			t.Errorf("%s: %+v, want %v", tc.what, tc.m, tc.v)
		}
	}
	// Nothing was constrained.
	if n := len(d.Active().Constraints()); n != 0 {
		t.Errorf("measuring added %d constraints", n)
	}
	func() {
		defer func() {
			if _, ok := recover().(error); !ok {
				t.Error("measuring three lines did not fail")
			}
		}()
		d.Analyze.Measure(a, b, a)
	}()
	ex := d.Features.Extrude(10, "")
	var faces []Entity
	for _, e := range ex.Entities() {
		if e.Kind() == "face" {
			faces = append(faces, e)
		}
	}
	if len(faces) < 2 {
		t.Fatalf("faces %v", faces)
	}
	if m := d.Analyze.Measure(faces[0], faces[1]); m.Kind != sketch.MeasureAngle {
		t.Errorf("two faces: %+v", m)
	}
	if m := d.Analyze.Measure(a.Start(), faces[1]); m.What != "point to plane" {
		t.Errorf("point and face: %+v", m)
	}
}

// Typed text is in the document's unit; numbers the package takes are
// millimetres whatever it is.
func TestDocumentUnits(t *testing.T) {
	t.Parallel()
	d := New()
	if d.View.Units() != core.UnitMM {
		t.Fatalf("a new document is in %v", d.View.Units())
	}
	d.View.SetUnits(core.UnitInches)
	if err := d.Params.Set("w", "0.5"); err != nil {
		t.Fatal(err)
	}
	a := d.Sketch.Line(V(0, 0, 0), V(20, 0, 0))
	b := d.Sketch.Line(V(0, 10, 0), V(20, 10, 0))
	if err := d.Constrain.Length(a, 20).SetExpr("w*2"); err != nil {
		t.Fatal(err)
	}
	if err := d.Constrain.Length(b, 20).SetExpr("1/4"); err != nil {
		t.Fatal(err)
	}
	c := d.Constrain.Length(d.Sketch.Line(V(0, 20, 0), V(20, 20, 0)), 10) // mm, as every number here
	if !near(a.Length(), 25.4) || !near(b.Length(), 6.35) || !near(c.Value(), 10) {
		t.Fatalf("lengths %v %v %v", a.Length(), b.Length(), c.Value())
	}
	path := filepath.Join(t.TempDir(), "inch.tlspr")
	if err := d.File.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"telesapr 2\n", "units inch\n", "value = w*2\n", "value = 1/4\n", "value = 0.3937007874015748\n"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("the file has no %q", want)
		}
	}
	e, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if e.View.Units() != core.UnitInches {
		t.Errorf("reopened in %v", e.View.Units())
	}
	check := d.View.SetUnits(core.UnitMM)
	if len(check) != 1 || check[0] != "w" {
		t.Errorf("to check %v", check)
	}
	if !near(a.Length(), 25.4) || !near(b.Length(), 6.35) {
		t.Errorf("sizes changed: %v %v", a.Length(), b.Length())
	}
	var exprs []string
	for _, c := range d.Active().Constraints() {
		if x := c.Expr(); x != "" {
			exprs = append(exprs, x)
		}
	}
	if strings.Join(exprs, "; ") != "(w*2)*25.4; (1/4)*25.4" {
		t.Errorf("expressions %v", exprs)
	}
}

// Measuring from a face goes by the face's outward normal, however its
// sketch was drawn: a point outside a side is at a positive distance,
// and opposite sides are at 180 degrees (roadmap 14.5). Drawn one way
// round, the face entities' own normals point into the block.
func TestMeasureFacesOutward(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		d := New()
		corners := []Vec{V(0, 0, 0), V(10, 0, 0), V(10, 10, 0), V(0, 10, 0)}
		if reverse {
			corners = []Vec{V(0, 0, 0), V(0, 10, 0), V(10, 10, 0), V(10, 0, 0)}
		}
		d.Sketch.Polyline(true, corners...)
		ex := d.Features.Extrude(5, "")
		d.Features.SketchIn(d.Workplane("XY"), "")
		p := d.Sketch.Point(V(20, 5, 0))
		var dists []float64
		var sides []Entity
		for _, f := range ex.Faces() {
			m := d.Analyze.Measure(p, f)
			dists = append(dists, math.Round(m.Value*1e6)/1e6)
			if math.Abs(m.Value-10) < 1e-6 || math.Abs(m.Value+20) < 1e-6 {
				sides = append(sides, f)
			}
		}
		slices.Sort(dists)
		if want := []float64{-20, -5, -5, -5, 0, 10}; !slices.Equal(dists, want) {
			t.Errorf("reverse %v: distances %v, want %v", reverse, dists, want)
		}
		if len(sides) != 2 || !near(d.Analyze.Measure(sides[0], sides[1]).Value, 180) {
			t.Errorf("reverse %v: %d sides, angle %v", reverse, len(sides), d.Analyze.Measure(sides[0], sides[1]).Value)
		}
	}
}

// Two square holes that touch at a corner: four faces meet along the
// line there, and the solid is not a manifold. Check says so where it
// is, and marks that edge (roadmap 14.3). The top and bottom faces'
// loops pass through that corner twice, which the topology's sharpest
// left turn sorts out: the edge is the only problem, every loop closes.
func TestCheckTouchingHoles(t *testing.T) {
	t.Parallel()
	d := New()
	d.Sketch.Rect(V(0, 0, 0), V(20, 20, 0))
	d.Sketch.Rect(V(4, 4, 0), V(10, 10, 0))
	d.Sketch.Rect(V(10, 10, 0), V(16, 16, 0))
	r := d.Features.Extrude(5, "").Analyze().Check()
	if r.Sound() || r.TopologyProblems != 1 || !near(r.Volume, 1640) {
		t.Fatalf("%s", r.String())
	}
	p := r.Topology[0]
	if !strings.Contains(p.Msg, "from (10, 10, 0) to (10, 10, 5) mm, where 4 faces meet") &&
		!strings.Contains(p.Msg, "from (10, 10, 5) to (10, 10, 0) mm, where 4 faces meet") {
		t.Errorf("problem %q", p.Msg)
	}
	if len(r.TopologyEdges.Edges) != 1 {
		t.Errorf("%d edges marked", len(r.TopologyEdges.Edges))
	}
}

// A prism cut from a disc with two of its corners on the rim leaves a
// sliver between its side and the rim that hangs on the rest by the lines
// through the corners. Where the disc's side passes over a corner whole
// its shell has two faces at the line, as everywhere, and only the mesh
// tells; the first corner of some lies on a seam of the side, where the
// shell has an edge of four faces. Check says that the solid touches
// itself, and where, and marks both lines.
func TestCheckSliverOnTwoLines(t *testing.T) {
	t.Parallel()
	for _, from := range []float64{0, 0.3} {
		for _, turn := range []float64{0.25, 0.6, 1.2} {
			d := New()
			const in, r, tall = 12, 23.5, 10
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Circle(V(0, 0, 0), r)
			d.Features.Extrude(tall, "")
			d.Features.SketchIn(d.Workplane("XY"), "")
			at := func(r, a float64) Vec { return V(r*math.Cos(from+a), r*math.Sin(from+a), 0) }
			d.Sketch.Polyline(true, at(in, 0), at(r, 0), at(r, turn))
			g := d.Features.Extrude(15, "")
			g.SetCombine(Difference)
			c := g.Analyze().Check()
			if c.NakedEdges+c.SelfIntersecting > 0 || c.BooleanFailed || c.TopologyProblems != 2 {
				t.Errorf("from %g turn %g: %s %q", from, turn, c.String(), c.Faults())
				continue
			}
			if text := c.Faults()[0]; !strings.HasPrefix(text,
				"2 problems with its topology, the first: the solid touches itself along ") {
				t.Errorf("from %g turn %g: says %q", from, turn, text)
			}
			long := 0.0
			for _, e := range c.TopologyEdges.Edges {
				long += e.B.Minus(e.A).Magnitude()
				if off := math.Hypot(e.A.X, e.A.Y) - r; math.Abs(off) > 1e-6 {
					t.Errorf("from %g turn %g: a marked edge %g off the rim", from, turn, off)
				}
			}
			if !near(long, 2*tall) {
				t.Errorf("from %g turn %g: %g mm marked, want %d", from, turn, long, 2*tall)
			}
		}
	}
}

// The fillet round an extruded circle's top is one face, not one per
// quarter of the circle: its patches share a sheet (roadmap 14.1).
func TestFilletCircleOneFace(t *testing.T) {
	t.Parallel()
	d := New()
	d.Sketch.Circle(V(0, 0, 0), 10)
	ex := d.Features.Extrude(10, "")
	var rim Entity
	for _, e := range ex.Entities() {
		if e.Kind() == "circle" && e.Center().Pos().Z == 10 {
			rim = e
		}
	}
	f := d.Features.Fillet([]Entity{rim}, 2, "")
	if r := f.Analyze().Check(); !r.Sound() || r.Faces != 4 {
		t.Errorf("faces %d: %s", r.Faces, r.String())
	}
}
