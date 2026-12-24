package sketch_test

import (
	"errors"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

func at(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }

func samePlace(a, b geom.Vector) bool { return a.Minus(b).Magnitude() < 1e-6 }

func pointAt(sk *sketch.Sketch, h core.HEntity) geom.Vector { return sk.MustEntity(h).PointGetNum(sk) }

func solved(t *testing.T, sk *sketch.Sketch) {
	t.Helper()
	sk.GenerateAllTyped(sketch.GenerateAll)
	if how := sk.Group(sk.ActiveGroup()).Solved.How; how != core.SolveOkay {
		t.Fatalf("the solve is %v, want okay", how)
	}
}

func dimension(sk *sketch.Sketch, c core.Constraint) {
	c.Group, c.Workplane = sk.ActiveGroup(), sk.ActiveWorkplane()
	sk.AddConstraintRemember(&c, false)
}

// The centre and the way round of an arc through three points, and of one
// that sets off in a direction.
func TestArcFromPoints(t *testing.T) {
	t.Parallel()
	n := geom.Vector{Z: 1}
	for _, tc := range []struct {
		name      string
		via       geom.Vector
		center    geom.Vector
		clockwise bool
	}{
		{"half below", at(0, -5), at(0, 0), false},
		{"half above", at(0, 5), at(0, 0), true},
		{"shallow above", at(0, 1), at(0, -12), true},
		{"most of a circle below", at(0, -25), at(0, -12), false},
	} {
		c, cw, err := sketch.ArcThrough(at(-5, 0), at(5, 0), tc.via, n)
		if err != nil || !samePlace(c, tc.center) || cw != tc.clockwise {
			t.Errorf("%s: centre %v, clockwise %v, %v; want %v, %v", tc.name, c, cw, err, tc.center, tc.clockwise)
		}
	}
	if _, _, err := sketch.ArcThrough(at(-5, 0), at(5, 0), at(1, 0), n); !errors.Is(err, sketch.ErrArcShape) {
		t.Errorf("three points in a line: %v, want ErrArcShape", err)
	}

	for _, tc := range []struct {
		name      string
		to        geom.Vector
		center    geom.Vector
		clockwise bool
	}{
		{"quarter left", at(10, 10), at(0, 10), false},
		{"quarter right", at(10, -10), at(0, -10), true},
		{"back round", at(-10, 10), at(0, 10), false},
	} {
		c, cw, err := sketch.ArcAlong(at(0, 0), at(3, 0), tc.to, n)
		if err != nil || !samePlace(c, tc.center) || cw != tc.clockwise {
			t.Errorf("%s: centre %v, clockwise %v, %v; want %v, %v", tc.name, c, cw, err, tc.center, tc.clockwise)
		}
	}
	if _, _, err := sketch.ArcAlong(at(0, 0), at(3, 0), at(10, 0), n); err != nil {
		t.Errorf("straight on: %v, want a flat arc", err)
	}
}

// An arc drawn on from a line, either way round, is joined and tangent to
// it, and stays so when the line's far end moves.
func TestArcFromLine(t *testing.T) {
	t.Parallel()
	for _, to := range []geom.Vector{at(30, 15), at(35, -12), at(5, 20)} {
		sk := emptySketch(t)
		line := addRequest(sk, sketch.RequestLineSegment, at(0, 0), at(20, 0))
		solved(t, sk)
		hr, err := sk.ArcFrom(line.Entity(2), to)
		if err != nil {
			t.Fatal(err)
		}
		solved(t, sk)
		check := func(when string) {
			t.Helper()
			joint := pointAt(sk, line.Entity(2))
			if !samePlace(pointAt(sk, hr.Entity(2)), joint) && !samePlace(pointAt(sk, hr.Entity(3)), joint) {
				t.Errorf("%s: the arc to %v isn't joined to the line", when, to)
			}
			dir := joint.Minus(pointAt(sk, line.Entity(1))).WithMagnitude(1)
			if cos := joint.Minus(pointAt(sk, hr.Entity(1))).WithMagnitude(1).Dot(dir); math.Abs(cos) > 1e-6 {
				t.Errorf("%s: the arc to %v isn't tangent to the line: %g", when, to, cos)
			}
		}
		check("drawn")
		if !samePlace(pointAt(sk, hr.Entity(2)), to) && !samePlace(pointAt(sk, hr.Entity(3)), to) {
			t.Errorf("the arc doesn't end at %v", to)
		}
		sk.MovePointTo(line.Entity(1), at(0, 8))
		solved(t, sk)
		check("moved")
	}
	sk := emptySketch(t)
	if _, err := sk.ArcFrom(sk.MustEntity(sk.ActiveWorkplane()).Point[0], at(3, 3)); err == nil {
		t.Error("an arc was drawn on from the origin, where nothing ends")
	}
}

// Bending an arc keeps its centre, or the ends its constraints hold.
func TestBendArc(t *testing.T) {
	t.Parallel()
	lock := func(sk *sketch.Sketch, h core.HEntity) {
		sk.Constrain(core.ConstraintWhereDragged, h, core.NoEntity, core.NoEntity, core.NoEntity, false, false)
	}
	for _, tc := range []struct {
		name               string
		locked             []int
		to                 geom.Vector
		center, start, to2 geom.Vector
	}{
		{"free", nil, at(0, -15), at(0, 0), at(-15, 0), at(15, 0)},
		{"centre held", []int{1}, at(0, -15), at(0, 0), at(-15, 0), at(15, 0)},
		{"both ends held", []int{2, 3}, at(0, -5), at(0, 7.5), at(-10, 0), at(10, 0)},
		{"start held", []int{2}, at(20, 0), at(5, 0), at(-10, 0), at(20, 0)},
	} {
		sk := emptySketch(t)
		arc := addRequest(sk, sketch.RequestArcOfCircle, at(0, 0), at(-10, 0), at(10, 0))
		for _, i := range tc.locked {
			lock(sk, arc.Entity(i))
		}
		solved(t, sk)
		if err := sk.BendArc(arc.Entity(0), tc.to); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		solved(t, sk)
		for i, want := range []geom.Vector{tc.center, tc.start, tc.to2} {
			if got := pointAt(sk, arc.Entity(i+1)); !samePlace(got, want) {
				t.Errorf("%s: point %d is at %v, want %v", tc.name, i+1, got, want)
			}
		}
	}

	sk := emptySketch(t)
	arc := addRequest(sk, sketch.RequestArcOfCircle, at(0, 0), at(-10, 0), at(10, 0))
	lock(sk, arc.Entity(2))
	lock(sk, arc.Entity(3))
	solved(t, sk)
	if err := sk.BendArc(arc.Entity(0), at(0, 5)); !errors.Is(err, sketch.ErrArcShape) {
		t.Errorf("bent to the other side of its held ends: %v, want ErrArcShape", err)
	}
}

// A radius is held by the arc's own dimension or by that of an arc made
// equal to it, not by a reference.
func TestArcRadiusHeld(t *testing.T) {
	t.Parallel()
	sk := emptySketch(t)
	a := addRequest(sk, sketch.RequestArcOfCircle, at(0, 0), at(-10, 0), at(10, 0))
	b := addRequest(sk, sketch.RequestArcOfCircle, at(50, 0), at(40, 0), at(60, 0))
	dimension(sk, core.Constraint{Type: core.ConstraintDiameter, EntityA: a.Entity(0), ValA: 20, Reference: true})
	if sk.ArcRadiusHeld(a.Entity(0)) {
		t.Error("a reference dimension holds the radius")
	}
	dimension(sk, core.Constraint{Type: core.ConstraintDiameter, EntityA: a.Entity(0), ValA: 20})
	if !sk.ArcRadiusHeld(a.Entity(0)) || sk.ArcRadiusHeld(b.Entity(0)) {
		t.Error("the dimension doesn't hold just its arc's radius")
	}
	sk.Constrain(core.ConstraintEqualRadius, core.NoEntity, core.NoEntity, b.Entity(0), a.Entity(0), false, false)
	if !sk.ArcRadiusHeld(b.Entity(0)) {
		t.Error("an equal radius isn't held")
	}
}

// The middle of an arc is on it, half way along, however much of a circle
// the arc is, and follows it.
func TestArcMidpoint(t *testing.T) {
	t.Parallel()
	for _, deg := range []float64{20, 90, 180, 270, 340} {
		sk := emptySketch(t)
		on := func(r, deg float64) geom.Vector {
			return at(5+r*math.Cos(deg*math.Pi/180), 5+r*math.Sin(deg*math.Pi/180))
		}
		arc := addRequest(sk, sketch.RequestArcOfCircle, at(5, 5), on(10, 30), on(10, 30+deg))
		pt := sk.AddRequestOfType(sketch.RequestDatumPoint, false).Entity(0)
		sk.MustEntity(pt).PointForceTo(sk, at(6, 4))
		sk.Constrain(core.ConstraintWhereDragged, arc.Entity(1), core.NoEntity, core.NoEntity, core.NoEntity, false, false)
		c, implied, err := sk.MidpointConstraint(core.Constraint{Group: sk.ActiveGroup(), Workplane: sk.ActiveWorkplane()}, arc.Entity(0), pt)
		if err != nil {
			t.Fatal(err)
		}
		if len(implied) != 1 || implied[0].Type != core.ConstraintPtOnCircle {
			t.Errorf("implied %v, want the point on the arc", implied)
		}
		sk.AddConstraintRemember(&c, false)
		solved(t, sk)
		center, a, b, m := pointAt(sk, arc.Entity(1)), pointAt(sk, arc.Entity(2)), pointAt(sk, arc.Entity(3)), pointAt(sk, pt)
		_, _, sweep := sk.MustEntity(arc.Entity(0)).ArcGetAngles(sk)
		half := func(p, q geom.Vector) float64 {
			p, q = p.Minus(center), q.Minus(center)
			d := math.Atan2(p.X*q.Y-p.Y*q.X, p.Dot(q))
			if d < 0 {
				d += 2 * math.Pi
			}
			return d
		}
		if math.Abs(half(a, m)-sweep/2) > 1e-6 || math.Abs(half(m, b)-sweep/2) > 1e-6 {
			t.Errorf("an arc of %g°: its middle is %g and %g from its ends, of a sweep of %g", deg, half(a, m), half(m, b), sweep)
		}
	}
}

// A circle is made tangent to a line from either side, and to a circle or
// an arc from outside or in either of the two, and stays so when moved.
func TestCircleTangent(t *testing.T) {
	t.Parallel()
	circle := func(sk *sketch.Sketch, c geom.Vector, r float64) core.HEntity {
		hr := addRequest(sk, sketch.RequestCircle, c)
		sk.MustEntity(hr.Entity(64)).DistanceForceTo(sk, r)
		return hr.Entity(0)
	}
	base := func(sk *sketch.Sketch) core.Constraint {
		return core.Constraint{Group: sk.ActiveGroup(), Workplane: sk.ActiveWorkplane()}
	}
	for _, y := range []float64{12, -12} {
		sk := emptySketch(t)
		line := addRequest(sk, sketch.RequestLineSegment, at(-20, 0), at(20, 3))
		c := circle(sk, at(0, y), 9)
		nc, err := sk.TangentConstraint(base(sk), line.Entity(0), c)
		if err != nil {
			t.Fatal(err)
		}
		sk.AddConstraintRemember(&nc, false)
		touch := func(when string) {
			t.Helper()
			solved(t, sk)
			p, q := pointAt(sk, line.Entity(1)), pointAt(sk, line.Entity(2))
			o := pointAt(sk, sk.MustEntity(c).Point[0])
			d, r := o.DistanceToLine(p, q.Minus(p)), sk.MustEntity(c).CircleGetRadiusNum(sk)
			if math.Abs(d-r) > 1e-6 || (o.Y > 0) != (y > 0) {
				t.Errorf("%s: a circle from %g is %g from the line, of radius %g, at %v", when, y, d, r, o)
			}
		}
		touch("made")
		sk.MovePointTo(line.Entity(2), at(20, 9))
		touch("moved")
	}

	for _, tc := range []struct {
		name   string
		c      geom.Vector
		r      float64
		inside bool
	}{
		{"outside", at(22, 0), 9, false}, {"in the first", at(6, 0), 3, true}, {"round the first", at(6, 0), 17, true},
	} {
		for _, arc := range []bool{false, true} {
			sk := emptySketch(t)
			var a core.HEntity
			if arc {
				a = addRequest(sk, sketch.RequestArcOfCircle, at(0, 0), at(0, -10), at(0, 10)).Entity(0)
			} else {
				a = circle(sk, at(0, 0), 10)
			}
			b := circle(sk, tc.c, tc.r)
			nc, err := sk.TangentConstraint(base(sk), a, b)
			if err != nil {
				t.Fatal(err)
			}
			if nc.Other != tc.inside {
				t.Errorf("%s: inside %v, want %v", tc.name, nc.Other, tc.inside)
			}
			sk.AddConstraintRemember(&nc, false)
			solved(t, sk)
			ea, eb := sk.MustEntity(a), sk.MustEntity(b)
			ra, rb := ea.CircleGetRadiusNum(sk), eb.CircleGetRadiusNum(sk)
			want := ra + rb
			if tc.inside {
				want = math.Abs(ra - rb)
			}
			if d := pointAt(sk, ea.Point[0]).Minus(pointAt(sk, eb.Point[0])).Magnitude(); math.Abs(d-want) > 1e-6 {
				t.Errorf("%s, arc %v: %g apart with radii %g and %g", tc.name, arc, d, ra, rb)
			}
		}
	}

	sk := emptySketch(t)
	a, b := circle(sk, at(0, 0), 5), circle(sk, at(0, 0), 8)
	if _, err := sk.TangentConstraint(base(sk), a, b); !errors.Is(err, sketch.ErrConstraintSelection) {
		t.Errorf("circles about one centre: %v, want them refused", err)
	}
	line := addRequest(sk, sketch.RequestLineSegment, at(-20, 0), at(20, 3))
	if _, err := sk.TangentConstraint(base(sk), a, line.Entity(0), line.Entity(1)); !errors.Is(err, sketch.ErrConstraintSelection) {
		t.Errorf("a circle's tangent given an end: %v, want it refused", err)
	}
}

// A corner rounded to a radius that is held keeps it as the sketch moves,
// and one more corner is one more radius.
func TestTangentArcHoldsRadius(t *testing.T) {
	t.Parallel()
	sk := emptySketch(t)
	s := rectangle(sk, 30, 20)
	solved(t, sk)
	dof := sk.Group(sk.ActiveGroup()).Solved.Dof
	if err := sk.MakeTangentArc(s[0].Entity(2), sketch.TangentArcSettings{Manual: true, Radius: 5, Modify: true, HoldRadius: true}); err != nil {
		t.Fatal(err)
	}
	solved(t, sk)
	if got := sk.Group(sk.ActiveGroup()).Solved.Dof; got != dof {
		t.Errorf("%d DOF, want %d as before", got, dof)
	}
	sk.MovePointTo(s[1].Entity(2), at(70, 50))
	solved(t, sk)
	if r := drawnArcs(sk)[0].CircleGetRadiusNum(sk); math.Abs(r-5) > 1e-6 {
		t.Errorf("the radius is %g after a move, want 5", r)
	}
}

// A tangent circle is copied mirrored on its own side of the line, and
// its tangency goes when it is split.
func TestCircleTangentMirroredAndSplit(t *testing.T) {
	t.Parallel()
	build := func() (sk *sketch.Sketch, line, c core.HRequest) {
		sk = emptySketch(t)
		line = addRequest(sk, sketch.RequestLineSegment, at(-20, 0), at(20, 0))
		c = addRequest(sk, sketch.RequestCircle, at(0, 9))
		sk.MustEntity(c.Entity(64)).DistanceForceTo(sk, 9)
		nc, err := sk.TangentConstraint(core.Constraint{Group: sk.ActiveGroup(), Workplane: sk.ActiveWorkplane()}, line.Entity(0), c.Entity(0))
		if err != nil {
			t.Fatal(err)
		}
		sk.AddConstraintRemember(&nc, false)
		solved(t, sk)
		return sk, line, c
	}
	sk, line, c := build()
	sk.CopySelection([]sketch.Selection{{Entity: line.Entity(0)}, {Entity: c.Entity(0)}})
	pasted := sk.PasteClipboard(at(50, 0), 0, -1)
	where := map[core.HEntity]geom.Vector{}
	for _, p := range pasted {
		if e := sk.Entity(p.Entity); e != nil && e.IsPoint() {
			where[e.H] = e.PointGetNum(sk)
		}
	}
	solved(t, sk)
	if len(where) == 0 {
		t.Error("nothing was pasted")
	}
	for h, was := range where {
		if !samePlace(pointAt(sk, h), was) {
			t.Errorf("a pasted point went from %v to %v: its constraints don't hold where it was put", was, pointAt(sk, h))
		}
	}

	sk, _, c = build()
	cut := addRequest(sk, sketch.RequestLineSegment, at(0, 9), at(20, 9))
	solved(t, sk)
	if err := sk.SplitLinesOrCurves([]sketch.Selection{{Entity: c.Entity(0)}, {Entity: cut.Entity(0)}}, geom.Point2d{}); err != nil {
		t.Fatal(err)
	}
	solved(t, sk)
	if n := len(drawnArcs(sk)); n != 1 {
		t.Errorf("%d arcs, want 1", n)
	}
}
