package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/golden"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// requireSameConstraint builds a model twice with build, selects what
// pick names in the window and runs the Constrain menu command, and
// has a script add the same constraint with script; the saved files
// must be the same, which they are only if both reach the same
// Sketch call.
func requireSameConstraint(t *testing.T, cmd Command,
	build func(doc *api.Doc) []api.Entity, pickFrom func(es []api.Entity) []api.Entity,
	script func(doc *api.Doc, es []api.Entity)) {
	t.Helper()
	win, _ := newTestApp(t)
	wdoc := api.NewDoc(win.ScriptHost())
	wes := build(wdoc)
	win.GW.ClearSelection()
	for _, e := range pickFrom(wes) {
		win.GW.MakeSelectedEntity(e.H)
	}
	win.MenuConstrain(cmd)

	scr, _ := newTestApp(t)
	sdoc := api.NewDoc(scr.ScriptHost())
	script(sdoc, build(sdoc))

	got := string(tlspr.Encode(win.SK, tlspr.Options{}))
	want := string(tlspr.Encode(scr.SK, tlspr.Options{}))
	if got != want {
		t.Errorf("the window and the script save different files, at %s", golden.FirstDifference([]byte(want), []byte(got)))
	}
	if len(win.SK.Constraints) == 0 {
		t.Errorf("the window added no constraint")
	}
}

func all(es []api.Entity) []api.Entity { return es }

// A line segment and an arc that share no end are made tangent at the
// end point selected with them, in the window, and the end point given
// to Tangent in a script.
func TestTangentAtEndMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		line := doc.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
		arc := doc.Sketch.Arc(api.V(20, 0, 0), api.V(30, 0, 0), api.V(20, 10, 0))
		return []api.Entity{line, arc, arc.End()}
	}
	requireSameConstraint(t, cmdParallel, build, all, func(doc *api.Doc, es []api.Entity) {
		doc.Constrain.Tangent(es[0], es[1], es[2])
	})
}

// Two arcs with no shared end are tangent at the two end points
// selected, and the two a script gives.
func TestTangentCurvesAtEndsMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		a := doc.Sketch.Arc(api.V(0, 0, 0), api.V(10, 0, 0), api.V(0, 10, 0))
		b := doc.Sketch.Arc(api.V(30, 0, 0), api.V(40, 0, 0), api.V(30, 10, 0))
		return []api.Entity{a, b, a.End(), b.Start()}
	}
	requireSameConstraint(t, cmdParallel, build, all, func(doc *api.Doc, es []api.Entity) {
		doc.Constrain.Tangent(es[0], es[1], es[2], es[3])
	})
}

// A circle is made tangent to a line segment, an arc and a circle, and a
// point put half way along an arc, alike by the window and by a script.
func TestCircleTangentMatchesScript(t *testing.T) {
	t.Parallel()
	for _, other := range []func(doc *api.Doc) api.Entity{
		func(doc *api.Doc) api.Entity { return doc.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0)) },
		func(doc *api.Doc) api.Entity { return doc.Sketch.Arc(api.V(0, 0, 0), api.V(5, 0, 0), api.V(0, 5, 0)) },
		func(doc *api.Doc) api.Entity { return doc.Sketch.Circle(api.V(0, 0, 0), 5) },
	} {
		build := func(doc *api.Doc) []api.Entity {
			return []api.Entity{doc.Sketch.Circle(api.V(5, 9, 0), 4), other(doc)}
		}
		requireSameConstraint(t, cmdParallel, build, all, func(doc *api.Doc, es []api.Entity) {
			doc.Constrain.Tangent(es[0], es[1])
		})
	}
	build := func(doc *api.Doc) []api.Entity {
		return []api.Entity{doc.Sketch.Arc(api.V(0, 0, 0), api.V(5, 0, 0), api.V(0, 5, 0)), doc.Sketch.Point(api.V(4, 4, 0))}
	}
	requireSameConstraint(t, cmdAtMidpoint, build, all, func(doc *api.Doc, es []api.Entity) {
		doc.Constrain.Midpoint(es[1], es[0])
	})
}

// Two faces are made parallel and perpendicular alike by the window
// and by a script.
func TestFacesMatchScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		doc.Sketch.Rect(api.V(0, 0, 0), api.V(10, 10, 0))
		ext := doc.Features.Extrude(5, "")
		faces := ext.Faces()
		doc.Features.SketchIn(doc.Workplane("XY"), "")
		return faces
	}
	requireSameConstraint(t, cmdParallel, build,
		func(es []api.Entity) []api.Entity { return es[:2] },
		func(doc *api.Doc, es []api.Entity) { doc.Constrain.Parallel(es[0], es[1]) })
	requireSameConstraint(t, cmdPerpendicular, build,
		func(es []api.Entity) []api.Entity { return []api.Entity{es[0], es[2]} },
		func(doc *api.Doc, es []api.Entity) { doc.Constrain.Perpendicular(es[0], es[2]) })
}

// A line segment's midpoint in a workplane, and the point at a middle
// that drops its on-line constraint, are the same in both.
func TestMidpointMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		line := doc.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
		return []api.Entity{line, doc.Workplane("XY")}
	}
	requireSameConstraint(t, cmdAtMidpoint, build, all,
		func(doc *api.Doc, es []api.Entity) { doc.Constrain.Midpoint(es[1], es[0]) })
}

// A whole line segment is symmetric about the workplane's axis and
// loses its horizontal constraint, in the window and in a script.
func TestSymmetricLineMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		doc.Features.SketchIn(doc.Workplane("XY"), "")
		line := doc.Sketch.Line(api.V(-5, 0, 0), api.V(5, 0, 0))
		doc.Constrain.Horizontal(line)
		return []api.Entity{line}
	}
	requireSameConstraint(t, cmdSymmetric, build, all,
		func(doc *api.Doc, es []api.Entity) { doc.Constrain.Symmetric(es[0], api.Entity{}, api.Entity{}) })
}

// A comment on a selected point reads the same in both.
func TestCommentOnPointMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		return []api.Entity{doc.Sketch.Point(api.V(1, 2, 0))}
	}
	requireSameConstraint(t, cmdComment, build, all,
		func(doc *api.Doc, es []api.Entity) {
			doc.Constrain.CommentOn(es[0], "NEW COMMENT -- DOUBLE-CLICK TO EDIT")
		})
}

// An angle made of two lines drawn along one direction, where it holds
// nothing yet, opens its editor as any new dimension does, and holds what
// is typed there: what a script gets that makes it at 0 and sets it. Each
// of the two is a step of undo.
func TestAngleOfAlignedLinesMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		return []api.Entity{doc.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), doc.Sketch.Line(api.V(0, 10, 0), api.V(20, 10, 0))}
	}
	file := func(ss *Application) string { return string(tlspr.Encode(ss.SK, tlspr.Options{})) }

	win, _ := newTestApp(t)
	es := build(api.NewDoc(win.ScriptHost()))
	win.GW.ClearSelection()
	for _, e := range es {
		win.GW.MakeSelectedEntity(e.H)
	}
	before := file(win)
	win.ImmediatelyEditDimension = true
	win.MenuConstrain(cmdAngle)
	win.SK.GenerateAll()
	made := file(win)
	if !win.GW.window.IsEditorVisible() {
		t.Fatal("the editor is not open")
	}
	win.GW.EditControlDone("30")
	win.SK.GenerateAll()

	scr, _ := newTestApp(t)
	sdoc := api.NewDoc(scr.ScriptHost())
	ses := build(sdoc)
	c := sdoc.Constrain.Angle(ses[0], ses[1], 0)
	sdoc.Edit.Regen()
	if file(scr) != made {
		t.Error("the angle made differs from a script's")
	}
	c.Set(30)
	sdoc.Edit.Regen()
	edited := file(win)
	if want := file(scr); edited != want {
		t.Errorf("the window and the script save different files, at %s", golden.FirstDifference([]byte(want), []byte(edited)))
	}
	if g := win.SK.Group(win.SK.ActiveGroup()); win.SK.Constraints[0].Reference || !g.IsSolvedOkay() || g.Solved.Dof != 7 {
		t.Errorf("reference %v, solved %v with %d DOF; want it to hold, with 7",
			win.SK.Constraints[0].Reference, g.IsSolvedOkay(), g.Solved.Dof)
	}
	win.SK.UndoUndo()
	if file(win) != made {
		t.Error("one step back is not the angle as it was made")
	}
	win.SK.UndoUndo()
	if file(win) != before {
		t.Error("two steps back is not the lines alone")
	}
	win.SK.UndoRedo()
	win.SK.UndoRedo()
	if file(win) != edited {
		t.Error("both done again is not what it was")
	}
}

// A perpendicular of two lines drawn along one direction turns them square
// in the window as in a script, their lengths kept, in one step of undo.
func TestPerpendicularOfAlignedLinesMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		return []api.Entity{doc.Sketch.Line(api.V(0, 0, 0), api.V(20, 0, 0)), doc.Sketch.Line(api.V(0, 10, 0), api.V(20, 10, 0))}
	}
	file := func(ss *Application) string { return string(tlspr.Encode(ss.SK, tlspr.Options{})) }

	win, _ := newTestApp(t)
	es := build(api.NewDoc(win.ScriptHost()))
	win.GW.ClearSelection()
	for _, e := range es {
		win.GW.MakeSelectedEntity(e.H)
	}
	before := file(win)
	win.MenuConstrain(cmdPerpendicular)
	win.SK.GenerateAll()

	scr, _ := newTestApp(t)
	sdoc := api.NewDoc(scr.ScriptHost())
	ses := build(sdoc)
	sdoc.Constrain.Perpendicular(ses[0], ses[1])
	sdoc.Edit.Regen()
	made := file(win)
	if want := file(scr); made != want {
		t.Errorf("the window and the script save different files, at %s", golden.FirstDifference([]byte(want), []byte(made)))
	}
	u, v := ses[0].End().Pos().Minus(ses[0].Start().Pos()), ses[1].End().Pos().Minus(ses[1].Start().Pos())
	if !sdoc.Active().Solved() || math.Abs(u.Dot(v)) > 1e-6 || math.Abs(u.Magnitude()-20) > 1e-6 || math.Abs(v.Magnitude()-20) > 1e-6 {
		t.Errorf("solved %v, the lines run %v and %v; want them square and 20 long", sdoc.Active().Solved(), u, v)
	}
	win.SK.UndoUndo()
	if file(win) != before {
		t.Error("one step back is not the lines alone")
	}
	win.SK.UndoRedo()
	if file(win) != made {
		t.Error("done again it is not what it was")
	}
}

// differsPast describes the first line where two saved files differ by more
// than tol in a number, or at all in anything else; "" where none does. The
// last bit of a solved coordinate can differ between the two ways, as it does
// on arm64, where one saves 9.999999999999998 and the other 10.
func differsPast(tol float64, want, got string) string {
	ws, gs := strings.Split(want, "\n"), strings.Split(got, "\n")
	if len(ws) != len(gs) {
		return fmt.Sprintf("their lengths: want %d lines, got %d", len(ws), len(gs))
	}
	near := func(a, b string) bool {
		if a == b {
			return true
		}
		x, errA := strconv.ParseFloat(a, 64)
		y, errB := strconv.ParseFloat(b, 64)
		return errA == nil && errB == nil && math.Abs(x-y) <= tol
	}
	for i := range ws {
		if !slices.EqualFunc(strings.Fields(ws[i]), strings.Fields(gs[i]), near) {
			return fmt.Sprintf("line %d: want %q, got %q", i+1, ws[i], gs[i])
		}
	}
	return ""
}

// Horizontal on two lines drawn upright turns them in the window as in a
// script, their lengths kept, in one step of undo.
func TestHorizontalOfUprightLinesMatchesScript(t *testing.T) {
	t.Parallel()
	build := func(doc *api.Doc) []api.Entity {
		return []api.Entity{doc.Sketch.Line(api.V(0, 0, 0), api.V(0, 20, 0)), doc.Sketch.Line(api.V(9, 0, 0), api.V(9.2, 15, 0))}
	}
	file := func(ss *Application) string { return string(tlspr.Encode(ss.SK, tlspr.Options{})) }

	win, _ := newTestApp(t)
	es := build(api.NewDoc(win.ScriptHost()))
	win.GW.ClearSelection()
	for _, e := range es {
		win.GW.MakeSelectedEntity(e.H)
	}
	lengths := []float64{es[0].Length(), es[1].Length()}
	before := file(win)
	win.MenuConstrain(cmdHorizontal)
	win.SK.GenerateAll()

	scr, _ := newTestApp(t)
	sdoc := api.NewDoc(scr.ScriptHost())
	ses := build(sdoc)
	sdoc.Batch(func() {
		sdoc.Constrain.Horizontal(ses[0])
		sdoc.Constrain.Horizontal(ses[1])
	})
	sdoc.Edit.Regen()
	if diff := differsPast(1e-9, file(scr), file(win)); diff != "" {
		t.Errorf("the window and the script save different files, at %s", diff)
	}
	level := func(what string, es []api.Entity) {
		for i, e := range es {
			if v := e.End().Pos().Minus(e.Start().Pos()); math.Abs(v.Y) > 1e-9 || math.Abs(v.Magnitude()-lengths[i]) > 1e-6 {
				t.Errorf("%s: line %d runs %v; want it level and %g long", what, i, v, lengths[i])
			}
		}
	}
	if !sdoc.Active().Solved() {
		t.Error("the script's sketch is not solved")
	}
	level("the script", ses)
	level("the window", es)
	win.SK.UndoUndo()
	if file(win) != before {
		t.Error("one step back is not the lines alone")
	}
	win.SK.UndoRedo()
	level("done again", es)
}
