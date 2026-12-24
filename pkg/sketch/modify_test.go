package sketch_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/internal/golden"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestModifyTools runs the tangent arc and split tools on sketches built
// on a fixture, and requires the goldens in testdata/modify.
// Until the SolveSpace comparison was frozen, the saves were those SolveSpace wrote
// after the same steps (testdata/edit, from a SolveSpace harness).
func TestModifyTools(t *testing.T) {
	t.Parallel()
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	for _, tc := range []struct {
		name    string
		wantErr bool
		run     func(sk *sketch.Sketch) error
	}{
		{"tangent", false, func(sk *sketch.Sketch) error {
			return tangentCorner(sk, sketch.TangentArcSettings{Radius: 10})
		}},
		{"tangent_modify", false, func(sk *sketch.Sketch) error {
			return tangentCorner(sk, sketch.TangentArcSettings{Radius: 10, Modify: true})
		}},
		{"tangent_manual", false, func(sk *sketch.Sketch) error {
			return tangentCorner(sk, sketch.TangentArcSettings{Radius: 4, Manual: true})
		}},
		{"tangent_arc", false, func(sk *sketch.Sketch) error {
			return tangentLineArc(sk, -15, sketch.TangentArcSettings{Radius: 10})
		}},
		{"tangent_arc_modify", false, func(sk *sketch.Sketch) error {
			return tangentLineArc(sk, -15, sketch.TangentArcSettings{Radius: 10, Modify: true})
		}},
		{"tangent_fail", true, func(sk *sketch.Sketch) error {
			return tangentLineArc(sk, 0, sketch.TangentArcSettings{Radius: 10})
		}},
		{"split_lines", false, func(sk *sketch.Sketch) error {
			a := addRequest(sk, sketch.RequestLineSegment, v(-20, -5), v(30, 10))
			b := addRequest(sk, sketch.RequestLineSegment, v(0, -20), v(4, 25))
			sk.Constrain(core.ConstraintVertical, core.NoEntity, core.NoEntity, b.Entity(0), core.NoEntity, false, false)
			sk.GenerateAllTyped(sketch.GenerateAll)
			return sk.SplitLinesOrCurves(selectEntities(a.Entity(0), b.Entity(0)), geom.Point2d{})
		}},
		{"split_circle_line", false, func(sk *sketch.Sketch) error {
			a := addRequest(sk, sketch.RequestCircle, v(5, 5))
			sk.MustEntity(a.Entity(64)).DistanceForceTo(sk, 12)
			b := addRequest(sk, sketch.RequestLineSegment, v(-30, 0), v(30, 8))
			sk.GenerateAllTyped(sketch.GenerateAll)
			return sk.SplitLinesOrCurves(selectEntities(b.Entity(0), a.Entity(0)), sk.ProjectPoint(v(20, 6)))
		}},
		{"split_arc_cubic", false, func(sk *sketch.Sketch) error {
			a := addRequest(sk, sketch.RequestArcOfCircle, v(0, 0), v(20, 0), v(-20, 0))
			b := addRequest(sk, sketch.RequestCubic, v(-10, -5), v(-5, 30), v(5, 30), v(12, 25))
			sk.GenerateAllTyped(sketch.GenerateAll)
			return sk.SplitLinesOrCurves(selectEntities(a.Entity(0), b.Entity(0)), sk.ProjectPoint(v(-10, 15)))
		}},
		{"split_point", false, func(sk *sketch.Sketch) error {
			a := addRequest(sk, sketch.RequestLineSegment, v(-20, -5), v(30, 10))
			p := addRequest(sk, sketch.RequestDatumPoint)
			sk.MustEntity(p.Entity(0)).PointForceTo(sk, v(5, 3))
			sk.Constrain(core.ConstraintPtOnLine, p.Entity(0), core.NoEntity, a.Entity(0), core.NoEntity, false, false)
			sk.GenerateAllTyped(sketch.GenerateAll)
			return sk.SplitLinesOrCurves(selectEntities(a.Entity(0), p.Entity(0)), geom.Point2d{})
		}},
		{"split_periodic", false, func(sk *sketch.Sketch) error {
			a := addRequest(sk, sketch.RequestCubicPeriodic, v(0, 0), v(20, 0), v(20, 20))
			b := addRequest(sk, sketch.RequestLineSegment, v(-10, 5), v(40, 8))
			sk.GenerateAllTyped(sketch.GenerateAll)
			return sk.SplitLinesOrCurves(selectEntities(a.Entity(0), b.Entity(0)), sk.ProjectPoint(v(0, 5)))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := openCorpus("request/line_segment/normal.tlspr")
			if err != nil {
				t.Fatal(err)
			}
			sk := doc.Sketch
			if err := tc.run(sk); (err != nil) != tc.wantErr {
				t.Fatalf("error %v, want error %v", err, tc.wantErr)
			}
			sk.GenerateAllTyped(sketch.GenerateAll)
			// As a save regenerates again.
			sk.GenerateAll()
			golden.Check(t, fixtures.Path("modify/"+tc.name+".tlspr"), tlspr.Encode(doc.Sketch, tlspr.Options{}))
		})
	}
}

// addRequest adds a request of type typ with its points at pts, as a
// SolveSpace harness does with GraphicsWindow::AddRequest and PointForceTo.
func addRequest(sk *sketch.Sketch, typ sketch.RequestType, pts ...geom.Vector) core.HRequest {
	hr := sk.AddRequestOfType(typ, false)
	for i, p := range pts {
		sk.MustEntity(hr.Entity(1+i)).PointForceTo(sk, p)
	}
	return hr
}

func selectEntities(hs ...core.HEntity) []sketch.Selection {
	var sel []sketch.Selection
	for _, h := range hs {
		sel = append(sel, sketch.Selection{Entity: h})
	}
	return sel
}

// tangentCorner rounds the corner where two lines meet.
func tangentCorner(sk *sketch.Sketch, s sketch.TangentArcSettings) error {
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	a := addRequest(sk, sketch.RequestLineSegment, v(0, 0), v(40, 5))
	b := addRequest(sk, sketch.RequestLineSegment, v(0, 0), v(3, 30))
	sk.ConstrainCoincident(a.Entity(1), b.Entity(1))
	sk.GenerateAllTyped(sketch.GenerateAll)
	return sk.MakeTangentArc(a.Entity(1), s)
}

// tangentLineArc rounds the corner where a line, from (-30, y0), meets
// an arc.
func tangentLineArc(sk *sketch.Sketch, y0 float64, s sketch.TangentArcSettings) error {
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	a := addRequest(sk, sketch.RequestLineSegment, v(-30, y0), v(0, 0))
	b := addRequest(sk, sketch.RequestArcOfCircle, v(0, 20), v(0, 0), v(20, 20))
	sk.ConstrainCoincident(a.Entity(2), b.Entity(2))
	sk.GenerateAllTyped(sketch.GenerateAll)
	return sk.MakeTangentArc(a.Entity(2), s)
}

// emptySketch is a drawing with one empty sketch in a workplane.
func emptySketch(t *testing.T) *sketch.Sketch {
	t.Helper()
	doc, err := openCorpus("request/line_segment/normal.tlspr")
	if err != nil {
		t.Fatal(err)
	}
	sk := doc.Sketch
	var drawn []sketch.Selection
	for i := range sk.Requests {
		if r := &sk.Requests[i]; r.Group == sk.ActiveGroup() {
			drawn = append(drawn, sketch.Selection{Entity: r.H.Entity(0)})
		}
	}
	sk.DeleteSelection(drawn)
	return sk
}

// drawnArcs are the active group's arcs that are not construction.
func drawnArcs(sk *sketch.Sketch) []*core.Entity {
	var arcs []*core.Entity
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Group == sk.ActiveGroup() && e.Type == core.EntityArcOfCircle && !e.Construction {
			arcs = append(arcs, e)
		}
	}
	return arcs
}

// checkOneCircle requires n arcs of radius r about one centre, in a
// group that solves with nothing redundant.
func checkOneCircle(t *testing.T, sk *sketch.Sketch, n int, r float64) {
	t.Helper()
	if how := sk.Group(sk.ActiveGroup()).Solved.How; how != core.SolveOkay {
		t.Errorf("the group's solve is %v, want okay", how)
	}
	arcs := drawnArcs(sk)
	if len(arcs) != n {
		t.Fatalf("%d arcs, want %d", len(arcs), n)
	}
	c := sk.MustEntity(arcs[0].Point[0]).PointGetNum(sk)
	for _, a := range arcs {
		if got := a.CircleGetRadiusNum(sk); math.Abs(got-r) > 1e-6 {
			t.Errorf("an arc's radius is %g, want %g", got, r)
		}
		if d := sk.MustEntity(a.Point[0]).PointGetNum(sk).Minus(c).Magnitude(); d > 1e-6 {
			t.Errorf("an arc's centre is %g off the first's", d)
		}
	}
}

// An arc split in two stays the arc it was: about one centre, with its
// dimension, tangent to what it was tangent to at either end, in its
// style, and it stays so when the dimension is changed.
func TestSplitArcKeepsConstraints(t *testing.T) {
	t.Parallel()
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	sk := emptySketch(t)
	arc := addRequest(sk, sketch.RequestArcOfCircle, v(50, 10), v(30, 10), v(70, 10))
	left := addRequest(sk, sketch.RequestLineSegment, v(30, 10), v(30, 40))
	right := addRequest(sk, sketch.RequestLineSegment, v(70, 10), v(70, 40))
	cut := addRequest(sk, sketch.RequestLineSegment, v(50, 0), v(50, -30))
	style := core.HStyle{V: core.StyleConstruction}
	sk.Request(arc).Style = style
	none := core.NoEntity
	sk.ConstrainCoincident(arc.Entity(2), left.Entity(1))
	sk.ConstrainCoincident(arc.Entity(3), right.Entity(1))
	sk.Constrain(core.ConstraintArcLineTangent, none, none, arc.Entity(0), left.Entity(0), false, false)
	sk.Constrain(core.ConstraintArcLineTangent, none, none, arc.Entity(0), right.Entity(0), true, false)
	sk.AddConstraintRemember(&core.Constraint{Type: core.ConstraintDiameter, Group: sk.ActiveGroup(),
		Workplane: sk.ActiveWorkplane(), EntityA: arc.Entity(0), ValA: 40}, false)
	sk.GenerateAllTyped(sketch.GenerateAll)
	checkOneCircle(t, sk, 1, 20)

	if err := sk.SplitLinesOrCurves(selectEntities(arc.Entity(0), cut.Entity(0)), geom.Point2d{}); err != nil {
		t.Fatal(err)
	}
	sk.GenerateAllTyped(sketch.GenerateAll)
	checkOneCircle(t, sk, 2, 20)

	for _, a := range drawnArcs(sk) {
		if a.Style != style {
			t.Errorf("a half's style is %v, want the arc's, %v", a.Style, style)
		}
	}
	var diameter core.HConstraint
	tangents := 0
	for i := range sk.Constraints {
		switch c := &sk.Constraints[i]; c.Type {
		case core.ConstraintDiameter:
			diameter = c.H
		case core.ConstraintArcLineTangent:
			tangents++
		}
	}
	if diameter.V == 0 || tangents != 2 {
		t.Fatalf("after the split: diameter %v, %d tangents, want one and 2", diameter, tangents)
	}
	if err := sk.SetConstraintText(diameter, "50"); err != nil {
		t.Fatal(err)
	}
	sk.GenerateAllTyped(sketch.GenerateAll)
	checkOneCircle(t, sk, 2, 25)
}

// A circle cut twice by one line, through its centre or beside it, is
// two arcs of its diameter, with nothing redundant.
func TestSplitCircleTwice(t *testing.T) {
	t.Parallel()
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	for name, x := range map[string]float64{"halves": 50, "beside": 57} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sk := emptySketch(t)
			circle := addRequest(sk, sketch.RequestCircle, v(50, 10))
			sk.MustEntity(circle.Entity(64)).DistanceForceTo(sk, 14)
			sk.AddConstraintRemember(&core.Constraint{Type: core.ConstraintDiameter, Group: sk.ActiveGroup(),
				Workplane: sk.ActiveWorkplane(), EntityA: circle.Entity(0), ValA: 28}, false)
			up := addRequest(sk, sketch.RequestLineSegment, v(x, 12), v(x, 40))
			down := addRequest(sk, sketch.RequestLineSegment, v(x, 8), v(x, -20))
			sk.GenerateAllTyped(sketch.GenerateAll)
			if err := sk.SplitLinesOrCurves(selectEntities(circle.Entity(0), up.Entity(0)), geom.Point2d{}); err != nil {
				t.Fatal(err)
			}
			sk.GenerateAllTyped(sketch.GenerateAll)
			checkOneCircle(t, sk, 1, 14)
			if err := sk.SplitLinesOrCurves(selectEntities(drawnArcs(sk)[0].H, down.Entity(0)), geom.Point2d{}); err != nil {
				t.Fatal(err)
			}
			sk.GenerateAllTyped(sketch.GenerateAll)
			checkOneCircle(t, sk, 2, 14)
		})
	}
}

// Rounding a corner with trimmed copies makes the arc of the radius
// asked for, and leaves the corner where it was.
func TestTangentArcKeepsRadiusAndCorner(t *testing.T) {
	t.Parallel()
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	sk := emptySketch(t)
	a := addRequest(sk, sketch.RequestLineSegment, v(-40, 20), v(-20, 19))
	b := addRequest(sk, sketch.RequestLineSegment, v(-20, 19), v(-17.9, 40))
	sk.ConstrainCoincident(a.Entity(2), b.Entity(1))
	sk.GenerateAllTyped(sketch.GenerateAll)
	if err := sk.MakeTangentArc(a.Entity(2), sketch.TangentArcSettings{Manual: true, Radius: 5}); err != nil {
		t.Fatal(err)
	}
	sk.GenerateAllTyped(sketch.GenerateAll)
	checkOneCircle(t, sk, 1, 5)
	if d := sk.MustEntity(a.Entity(2)).PointGetNum(sk).Minus(v(-20, 19)).Magnitude(); d > 1e-6 {
		t.Errorf("the corner moved by %g", d)
	}
}

// rectangle draws a rectangle of w by h from 10,10, its corners joined
// and its sides level and upright, and returns its sides, anticlockwise
// from the bottom.
func rectangle(sk *sketch.Sketch, w, h float64) [4]core.HRequest {
	v := func(x, y float64) geom.Vector { return geom.Vector{X: 10 + x, Y: 10 + y} }
	ps := []geom.Vector{v(0, 0), v(w, 0), v(w, h), v(0, h)}
	var s [4]core.HRequest
	for i := range s {
		s[i] = addRequest(sk, sketch.RequestLineSegment, ps[i], ps[(i+1)%4])
	}
	for i := range s {
		sk.ConstrainCoincident(s[i].Entity(2), s[(i+1)%4].Entity(1))
		level := core.ConstraintHorizontal
		if i%2 == 1 {
			level = core.ConstraintVertical
		}
		sk.Constrain(level, core.NoEntity, core.NoEntity, s[i].Entity(0), core.NoEntity, false, false)
	}
	return s
}

// boundsOf is the size of the box round the points of the active
// group's lines that are not construction.
func boundsOf(sk *sketch.Sketch) (w, h float64) {
	lo, hi := math.Inf(1), math.Inf(-1)
	loY, hiY := lo, hi
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Group != sk.ActiveGroup() || e.Type != core.EntityLineSegment || e.Construction {
			continue
		}
		for _, p := range []geom.Vector{e.EndpointStart(sk), e.EndpointFinish(sk)} {
			lo, hi, loY, hiY = min(lo, p.X), max(hi, p.X), min(loY, p.Y), max(hiY, p.Y)
		}
	}
	return hi - lo, hiY - loY
}

// Corners rounded by trimming leave a constrained rectangle its size,
// and the arcs their radius: its dimensions, a lock on a corner and the
// equal length of its sides still mean the rectangle's corners.
func TestTangentArcTrimKeepsSize(t *testing.T) {
	t.Parallel()
	none := core.NoEntity
	dims := func(sk *sketch.Sketch, s [4]core.HRequest, w, h float64) {
		sk.Constrain(core.ConstraintWhereDragged, s[0].Entity(1), none, none, none, false, false)
		for i, v := range []float64{w, h} {
			sk.AddConstraintRemember(&core.Constraint{Type: core.ConstraintPtPtDistance, Group: sk.ActiveGroup(),
				Workplane: sk.ActiveWorkplane(), PtA: s[i].Entity(1), PtB: s[i].Entity(2), ValA: v}, false)
		}
	}
	for _, tc := range []struct {
		name      string
		w, h      float64
		constrain func(sk *sketch.Sketch, s [4]core.HRequest)
	}{
		{"dimensions", 30, 20, func(sk *sketch.Sketch, s [4]core.HRequest) { dims(sk, s, 30, 20) }},
		{"equal sides", 25, 25, func(sk *sketch.Sketch, s [4]core.HRequest) {
			sk.Constrain(core.ConstraintEqualLengthLines, none, none, s[0].Entity(0), s[1].Entity(0), false, false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sk := emptySketch(t)
			s := rectangle(sk, tc.w, tc.h)
			tc.constrain(sk, s)
			sk.GenerateAllTyped(sketch.GenerateAll)
			dof := sk.Group(sk.ActiveGroup()).Solved.Dof
			for n, side := range []int{0, 1, 2, 3} {
				end := s[side].Entity(2)
				corner := map[int]geom.Vector{0: {X: 10 + tc.w, Y: 10}, 1: {X: 10 + tc.w, Y: 10 + tc.h},
					2: {X: 10, Y: 10 + tc.h}, 3: {X: 10, Y: 10}}[side]
				if !sk.MustEntity(end).PointGetNum(sk).Equals(corner) {
					t.Fatalf("corner %d is at %v, want %v", side, sk.MustEntity(end).PointGetNum(sk), corner)
				}
				if err := sk.MakeTangentArc(end, sketch.TangentArcSettings{Manual: true, Radius: 4, Modify: true}); err != nil {
					t.Fatalf("corner %d: %v", side, err)
				}
				sk.GenerateAllTyped(sketch.GenerateAll)
				g := sk.Group(sk.ActiveGroup())
				if g.Solved.How != core.SolveOkay || g.Solved.Dof != dof+n+1 {
					t.Errorf("after %d corners the solve is %v with %d DOF, want okay with %d", n+1, g.Solved.How, g.Solved.Dof, dof+n+1)
				}
				if w, h := boundsOf(sk); math.Abs(w-tc.w) > 1e-6 || math.Abs(h-tc.h) > 1e-6 {
					t.Errorf("after %d corners the rectangle is %g x %g, want %g x %g", n+1, w, h, tc.w, tc.h)
				}
				for _, a := range drawnArcs(sk) {
					if r := a.CircleGetRadiusNum(sk); math.Abs(r-4) > 1e-6 {
						t.Errorf("after %d corners an arc's radius is %g, want 4", n+1, r)
					}
				}
			}
		})
	}
}

// An arc whose centre is put on a point goes there as it is, with the
// lines joined to it, or halfway where another arc's centre comes to
// meet it; one that is locked is left to the solver.
func TestArcCentreCarriesArc(t *testing.T) {
	t.Parallel()
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	pos := func(sk *sketch.Sketch, h core.HEntity) geom.Vector { return sk.MustEntity(h).PointGetNum(sk) }
	check := func(t *testing.T, sk *sketch.Sketch, what string, h core.HEntity, want geom.Vector) {
		t.Helper()
		if d := pos(sk, h).Minus(want).Magnitude(); d > 1e-6 {
			t.Errorf("%s is at %v, want %v", what, pos(sk, h), want)
		}
	}
	t.Run("onto the origin", func(t *testing.T) {
		t.Parallel()
		sk := emptySketch(t)
		arc := addRequest(sk, sketch.RequestArcOfCircle, v(-12, 20), v(-20, 20), v(-4, 20))
		line := addRequest(sk, sketch.RequestLineSegment, v(-4, 20), v(6, 25))
		sk.ConstrainCoincident(arc.Entity(3), line.Entity(1))
		sk.GenerateAllTyped(sketch.GenerateAll)
		origin := sk.MustEntity(sk.ActiveWorkplane()).Point[0]
		sk.ConstrainCoincident(arc.Entity(1), origin)
		sk.GenerateAllTyped(sketch.GenerateAll)
		check(t, sk, "the centre", arc.Entity(1), v(0, 0))
		check(t, sk, "the start", arc.Entity(2), v(-8, 0))
		check(t, sk, "the end", arc.Entity(3), v(8, 0))
		check(t, sk, "the line's far end", line.Entity(2), v(18, 5))
	})
	t.Run("concentric", func(t *testing.T) {
		t.Parallel()
		sk := emptySketch(t)
		a := addRequest(sk, sketch.RequestArcOfCircle, v(-30, 20), v(-40, 20), v(-20, 20))
		b := addRequest(sk, sketch.RequestArcOfCircle, v(-10, -20), v(-30, -20), v(10, -20))
		sk.GenerateAllTyped(sketch.GenerateAll)
		sk.ConstrainCoincident(a.Entity(1), b.Entity(1))
		sk.GenerateAllTyped(sketch.GenerateAll)
		check(t, sk, "the first's start", a.Entity(2), v(-30, 0))
		check(t, sk, "the first's end", a.Entity(3), v(-10, 0))
		check(t, sk, "the second's start", b.Entity(2), v(-40, 0))
		check(t, sk, "the second's end", b.Entity(3), v(0, 0))
	})
	t.Run("locked", func(t *testing.T) {
		t.Parallel()
		sk := emptySketch(t)
		a := addRequest(sk, sketch.RequestArcOfCircle, v(30, 20), v(20, 20), v(40, 20))
		b := addRequest(sk, sketch.RequestArcOfCircle, v(35, 24), v(15, 24), v(55, 24))
		sk.Constrain(core.ConstraintWhereDragged, b.Entity(2), core.NoEntity, core.NoEntity, core.NoEntity, false, false)
		sk.GenerateAllTyped(sketch.GenerateAll)
		sk.ConstrainCoincident(a.Entity(1), b.Entity(1))
		sk.GenerateAllTyped(sketch.GenerateAll)
		check(t, sk, "the locked end", b.Entity(2), v(15, 24))
		if r := sk.MustEntity(a.Entity(0)).CircleGetRadiusNum(sk); math.Abs(r-10) > 1e-6 {
			t.Errorf("the free arc's radius is %g, want 10", r)
		}
		check(t, sk, "the shared centre", a.Entity(1), pos(sk, b.Entity(1)))
	})
}

// Several corners rounded at once are one step, with one dimension for
// the radius that the others are equal to; a corner that can't be
// rounded leaves the sketch as it was.
func TestTangentArcsAtOnce(t *testing.T) {
	t.Parallel()
	for _, modify := range []bool{true, false} {
		sk := emptySketch(t)
		s := rectangle(sk, 30, 20)
		sk.GenerateAllTyped(sketch.GenerateAll)
		dof, undo := sk.Group(sk.ActiveGroup()).Solved.Dof, sk.Undo.Cnt
		var points []core.HEntity
		for _, side := range s {
			points = append(points, side.Entity(1), side.Entity(2))
		}
		settings := sketch.TangentArcSettings{Manual: true, Radius: 4, Modify: modify, HoldRadius: true}
		if err := sk.MakeTangentArcs(points, settings); err != nil {
			t.Fatal(err)
		}
		sk.GenerateAllTyped(sketch.GenerateAll)
		g := sk.Group(sk.ActiveGroup())
		if n := sk.Undo.Cnt - undo; n != 1 || g.Solved.How != core.SolveOkay || g.Solved.Dof != dof {
			t.Errorf("modify %v: %d undo steps, solve %v, %d DOF; want 1, okay, %d", modify, n, g.Solved.How, g.Solved.Dof, dof)
		}
		if w, h := boundsOf(sk); math.Abs(w-30) > 1e-6 || math.Abs(h-20) > 1e-6 {
			t.Errorf("modify %v: the rectangle is %g x %g", modify, w, h)
		}
		arcs := drawnArcs(sk)
		if len(arcs) != 4 {
			t.Errorf("modify %v: %d arcs, want 4", modify, len(arcs))
		}
		for _, a := range arcs {
			if r := a.CircleGetRadiusNum(sk); math.Abs(r-4) > 1e-6 {
				t.Errorf("modify %v: an arc's radius is %g, want 4", modify, r)
			}
		}
		sk.UndoUndo()
		if n := len(drawnArcs(sk)); n != 0 {
			t.Errorf("modify %v: %d arcs after undo", modify, n)
		}

		// A radius of 12 fits one corner of the rectangle's 20 mm
		// side, and not the next beside it.
		settings.Radius = 12
		before := len(sk.Requests)
		undo = sk.Undo.Cnt
		if err := sk.MakeTangentArcs(points, settings); err == nil {
			t.Errorf("modify %v: rounded with a radius too large for two corners of a side", modify)
		}
		if len(sk.Requests) != before || sk.Undo.Cnt != undo || len(drawnArcs(sk)) != 0 {
			t.Errorf("modify %v: a refused rounding changed the sketch", modify)
		}
	}
}
