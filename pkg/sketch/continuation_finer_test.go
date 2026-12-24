package sketch_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// angledLine is a drawing whose one dimension to edit is the angle of a
// line from the horizontal. The line goes from the origin to a vertical
// 100 to the right, so that its end is at a height of 100 times the
// angle's tangent, or as far below: the angle is the same there.
type angledLine struct {
	d     *api.Doc
	sk    *sketch.Sketch
	angle api.Constraint
	// near is the line's end at the origin, far its other.
	near, far api.Entity
}

// rightTriangle is an angledLine drawn at deg as the hypotenuse of a right
// triangle, whose base the angle is taken to and whose sides are free to
// go to the other side of any of its corners.
func rightTriangle(deg float64) *angledLine {
	d, sk, _ := followDoc(false)
	l := &angledLine{d: d, sk: sk}
	d.Batch(func() {
		s := d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(100, 0, 0), api.V(100, 100*tan(deg), 0))
		d.Constrain.Horizontal(s[0])
		d.Constrain.Vertical(s[1])
		d.Constrain.Length(s[0], 100)
		l.near, l.far = s[2].End(), s[2].Start()
		l.angle = d.Constrain.Angle(s[2], s[0], deg)
	})
	d.Edit.Regen()
	return l
}

// lineToOneApart is an angledLine drawn at deg whose angle is taken to a
// line it shares no point with, and so to no corner.
func lineToOneApart(deg float64) *angledLine {
	d, sk, _ := followDoc(false)
	l := &angledLine{d: d, sk: sk}
	d.Batch(func() {
		flat := d.Sketch.Line(api.V(0, -50, 0), api.V(100, -50, 0))
		d.Constrain.Horizontal(flat)
		d.Constrain.Lock(flat.Start())
		d.Constrain.Length(flat, 100)
		up := d.Sketch.Line(api.V(100, -60, 0), api.V(100, -300, 0))
		d.Constrain.Vertical(up)
		d.Constrain.Lock(up.Start())
		d.Constrain.Length(up, 240)
		line := d.Sketch.Line(api.V(0, 0, 0), api.V(100, 100*tan(deg), 0))
		l.near, l.far = line.Start(), line.End()
		d.Constrain.Lock(l.near)
		d.Constrain.On(l.far, up)
		l.angle = d.Constrain.Angle(line, flat, deg)
	})
	d.Edit.Regen()
	return l
}

func tan(deg float64) float64 { return math.Tan(deg * math.Pi / 180) }

// set edits the angle to deg and says what is wrong with the sketch
// after it: that it does not solve, or that the line's far end is not up
// and to the right where deg puts it.
func (l *angledLine) set(deg float64) error {
	l.angle.Set(deg)
	l.d.Edit.Regen()
	return l.wrong(deg)
}

func (l *angledLine) wrong(deg float64) error {
	if !activeSolved(l.sk) {
		return fmt.Errorf("not solved")
	}
	run := l.far.Pos().Minus(l.near.Pos())
	if want := api.V(100, 100*tan(deg), 0); run.Minus(want).Magnitude() > 1e-4*want.Magnitude() {
		return fmt.Errorf("the line runs %v, want %v", run, want)
	}
	if note := l.sk.Group(l.sk.ActiveGroup()).SolveNote; note != "" {
		return fmt.Errorf("the group notes %q", note)
	}
	return nil
}

// A large edit of an angle, from any to any, solves and leaves the
// sketch the way up it was: a steep one, where a few degrees double the
// height of what it holds, as well as a shallow one, and whether or not
// the two lines share a corner.
func TestFollowSteepAngle(t *testing.T) {
	t.Parallel()
	steep := []float64{45, 60, 70, 75, 80, 85, 88}
	shallow := []float64{70, 60, 50, 40, 30, 20, 10, 5}
	for _, shape := range []struct {
		name string
		draw func(deg float64) *angledLine
	}{{"triangle", rightTriangle}, {"apart", lineToOneApart}} {
		for _, way := range []struct {
			name     string
			from, to []float64
		}{{"down", steep, shallow}, {"up", shallow, steep}} {
			for _, from := range way.from {
				t.Run(fmt.Sprintf("%s/%s/%g", shape.name, way.name, from), func(t *testing.T) {
					t.Parallel()
					for _, to := range way.to {
						l := shape.draw(from)
						if err := l.wrong(from); err != nil {
							t.Fatalf("drawn at %g: %v", from, err)
						}
						if err := l.set(to); err != nil {
							t.Errorf("%g to %g: %v", from, to, err)
						}
					}
				})
			}
		}
	}
}

// An edit no sketch satisfies fails and says so, and the edit after it is
// followed from what the sketch measures, which is not the value that
// failed.
func TestFollowAfterFailedEdit(t *testing.T) {
	t.Parallel()
	for _, from := range []float64{60, 80, 88} {
		for _, to := range []float64{70, 50, 20, 5} {
			l := rightTriangle(from)
			// Past upright the far end would be left of the origin.
			if err := l.set(95); err == nil || !strings.Contains(err.Error(), "not solved") {
				t.Fatalf("%g to 95: %v, want it not solved", from, err)
			}
			if err := l.set(to); err != nil {
				t.Errorf("%g to 95, then to %g: %v", from, to, err)
			}
		}
	}
}

// An angle given by a parameter goes where the parameter's new value puts
// it as an angle typed does; where one step does it, as a regeneration
// solves, no more are taken.
func TestFollowSteepAngleByParameter(t *testing.T) {
	t.Parallel()
	for _, from := range []float64{60, 75, 80, 88} {
		for _, to := range []float64{70, 30, 5} {
			l := rightTriangle(from)
			if err := l.d.Params.Set("lean", fmt.Sprint(from)); err != nil {
				t.Fatal(err)
			}
			if err := l.angle.SetExpr("lean"); err != nil {
				t.Fatal(err)
			}
			l.d.Edit.Regen()
			if err := l.d.Params.Set("lean", fmt.Sprint(to)); err != nil {
				t.Fatal(err)
			}
			l.d.Edit.Regen()
			if err := l.wrong(to); err != nil {
				t.Errorf("%g to %g: %v", from, to, err)
			}
			if from == 60 && to == 70 && (l.sk.FollowSteps != 0 || l.sk.FollowedFiner != 0) {
				t.Errorf("60 to 70 took %d steps and was followed again %d times, want one solve", l.sk.FollowSteps, l.sk.FollowedFiner)
			}
		}
	}
}

// Finer steps are for an edit that needs them: one that solves the way up
// it was, a regeneration and an undo take none.
func TestFollowFinerOnlyWhereNeeded(t *testing.T) {
	t.Parallel()
	l := rightTriangle(60)
	l.sk.UndoRemember()
	if err := l.set(30); err != nil {
		t.Fatal(err)
	}
	if l.sk.Followed != 1 || l.sk.FollowedFiner != 0 {
		t.Errorf("60 to 30 followed %d solves, %d again in finer steps; want 1 and 0", l.sk.Followed, l.sk.FollowedFiner)
	}
	l = rightTriangle(85)
	l.sk.UndoRemember()
	if err := l.set(30); err != nil {
		t.Fatal(err)
	}
	l.d.Edit.Regen()
	if !l.sk.UndoUndo() {
		t.Fatal("no undo")
	}
	if err := l.wrong(85); err != nil {
		t.Errorf("undone to 85: %v", err)
	}
	if l.sk.FollowedFiner != 1 {
		t.Errorf("an edit, a regeneration and an undo followed %d solves in finer steps, want 1", l.sk.FollowedFiner)
	}
}
