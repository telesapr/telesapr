package ui

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// handleApp is a window on a model build makes, seen from above and aside.
func handleApp(t *testing.T, build func(doc *api.Doc)) (*uiScriptRunner, *api.Doc) {
	t.Helper()
	r := newUIScriptRunner(t)
	doc := api.NewDoc(r.ss.ScriptHost())
	build(doc)
	w := r.gw()
	w.Width, w.Height = 1000, 800
	lookFrom(r, geom.Vector{X: 1, Y: -2, Z: 1.4})
	return r, doc
}

// lookFrom turns the view to look from eye, z up, at all of the model.
func lookFrom(r *uiScriptRunner, eye geom.Vector) {
	v := &r.ss.GW.view
	v.ProjRight = geom.Vector{Z: 1}.Cross(eye).WithMagnitude(1)
	v.ProjUp = eye.Cross(v.ProjRight).WithMagnitude(1)
	r.ss.GW.ZoomToFit(false, false)
	r.ss.GW.Invalidate(true)
	r.settle()
}

func steps(r *uiScriptRunner, lines ...string) {
	for _, l := range lines {
		r.step(l)
		r.settle()
	}
}

func shown(t *testing.T, r *uiScriptRunner) measureHandle {
	t.Helper()
	h, ok := r.ss.GW.shownHandle()
	if !ok {
		t.Fatal("no handle is shown")
	}
	return h
}

func handleBlock(doc *api.Doc) api.Group {
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
	return doc.Features.Extrude(20, "")
}

// uprightEdge is the block's upright edge nearest the eye.
func uprightEdge(t *testing.T, g api.Group) []api.SolidEdge {
	t.Helper()
	e := g.Solid().EdgeAt(api.V(40, 0, 10))
	return []api.SolidEdge{e}
}

// Every kind of measure has a handle, whose arrow follows the pointer to
// the value the group then has, the one a script's call with that value
// gives.
func TestHandleDragIsTheScriptCall(t *testing.T) {
	t.Parallel()
	ring := func(doc *api.Doc) api.Group {
		axis := doc.Sketch.Line(api.V(0, -5, 0), api.V(0, 40, 0))
		axis.SetConstruction(true)
		doc.Sketch.Rect(api.V(20, 0, 0), api.V(30, 10, 0))
		return doc.Features.Revolve(axis, 90, "")
	}
	for _, tc := range []struct {
		name, handle, to string
		build            func(doc *api.Doc) api.Group
		call             func(g api.Group)
	}{
		{"depth", "depth", "35", func(doc *api.Doc) api.Group {
			g := handleBlock(doc)
			g.AsExtrude().SetDepth(20)
			return g
		}, func(g api.Group) { g.AsExtrude().SetDepth(35) }},
		{"depth down", "depth", "-15", func(doc *api.Doc) api.Group {
			g := handleBlock(doc)
			g.AsExtrude().SetDepth(20)
			return g
		}, func(g api.Group) { g.AsExtrude().SetDepth(-15) }},
		{"two-sided depth", "depth", "60", func(doc *api.Doc) api.Group {
			g := handleBlock(doc)
			g.SetTwoSided(true)
			g.AsExtrude().SetDepth(20)
			return g
		}, func(g api.Group) { g.AsExtrude().SetDepth(60) }},
		{"angle", "angle", "150", func(doc *api.Doc) api.Group {
			g := ring(doc)
			g.AsRevolve().SetAngle(90)
			return g
		}, func(g api.Group) { g.AsRevolve().SetAngle(150) }},
		{"radius", "radius", "8", func(doc *api.Doc) api.Group {
			return doc.Features.FilletSolid(uprightEdge(t, handleBlock(doc)), 3, "")
		}, func(g api.Group) { g.AsFillet().SetRadius(8) }},
		{"distance", "distance", "8", func(doc *api.Doc) api.Group {
			return doc.Features.ChamferSolid(uprightEdge(t, handleBlock(doc)), 3, "")
		}, func(g api.Group) { g.AsChamfer().SetDistance(8) }},
		{"thickness", "thickness", "4", func(doc *api.Doc) api.Group {
			top := handleBlock(doc).Solid().FaceAt(api.V(20, 15, 20))
			return doc.Features.ShellSolid([]api.SolidFace{top}, 2, "")
		}, func(g api.Group) { g.AsShell().SetThickness(4) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			volume := func(drag bool) float64 {
				var g api.Group
				r, _ := handleApp(t, func(doc *api.Doc) { g = tc.build(doc) })
				if drag {
					undo := r.ss.SK.Undo.Cnt
					steps(r, "drag-handle "+tc.handle+" to "+tc.to)
					if n := r.ss.SK.Undo.Cnt - undo; n != 1 {
						t.Errorf("the drag is %d steps of undo, want one", n)
					}
				} else {
					tc.call(g)
				}
				if out := r.b.String(); out != "" {
					t.Errorf("wrote %q", out)
				}
				if got := measureOf(r); math.Abs(got-scriptFloat(tc.to)) > 1e-9 {
					t.Errorf("drag %v: the measure is %.12g, want %s", drag, got, tc.to)
				}
				rep := g.Analyze().Check()
				if !rep.Sound() {
					t.Errorf("drag %v: %s", drag, rep.String())
				}
				return rep.Volume
			}
			if d, s := volume(true), volume(false); math.Abs(d-s) > 1e-9*math.Abs(s) {
				t.Errorf("dragged, the volume is %.15g, and by a script %.15g", d, s)
			}
		})
	}
}

func measureOf(r *uiScriptRunner) float64 {
	return r.ss.SK.Group(r.ss.GW.activeGroupH()).Measured(r.ss.SK)
}

// A free depth stays free when it is dragged, and takes the value a new
// extrusion of that depth has; typed, it is held.
func TestHandleKeepsADepthFree(t *testing.T) {
	t.Parallel()
	var g api.Group
	r, _ := handleApp(t, func(doc *api.Doc) { g = handleBlock(doc) })
	steps(r, "drag-handle depth to 35")
	if e := g.AsExtrude(); math.Abs(e.Depth()-35) > 1e-9 || e.DepthHeld() || g.Dof() != 1 {
		t.Errorf("dragged: depth %g, held %v, dof %d", e.Depth(), e.DepthHeld(), g.Dof())
	}
	steps(r, "click-handle depth")
	if w := r.gw(); !w.EditorVisible || w.EditorText != "35" {
		t.Fatalf("the editor: open %v, %q", w.EditorVisible, w.EditorText)
	}
	steps(r, "edit 12.5")
	if e := g.AsExtrude(); e.Depth() != 12.5 || !e.DepthHeld() {
		t.Errorf("typed: depth %g, held %v", e.Depth(), e.DepthHeld())
	}
}

// Esc during a drag puts back the value, the solid and the steps of undo
// there were, and the button, still down, then does nothing. A drag that
// ends where it started is no step either.
func TestHandleDragTakenBack(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"esc", "back"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			var g api.Group
			r, _ := handleApp(t, func(doc *api.Doc) { g = handleBlock(doc) })
			sk := r.ss.SK
			before, undo := g.Analyze().Check().Volume, sk.Undo.Cnt
			sk.Unsaved = false
			params := append([]core.Param(nil), sk.Params...)
			h := shown(t, r)
			steps(r, "drag-handle depth 0 -90 hold")
			if v := g.Analyze().Check().Volume; math.Abs(v-before) < 1 {
				t.Fatalf("the drag moved nothing: %g", v)
			}
			if how == "esc" {
				steps(r, "key esc", "move 500 100 L", "move 300 300 L", "up L 300 300")
			} else {
				base, _ := h.headBase()
				xs, ys := r.windowXY(middleOf(base, h.tip))
				steps(r, "move "+xs+" "+ys+" L", "up L "+xs+" "+ys)
			}
			if op := r.ss.GW.pending.operation; op != pendingNone || len(r.ss.GW.selection) > 0 {
				t.Errorf("after: pending %d, selected %v", op, r.ss.GW.selection)
			}
			if v := g.Analyze().Check().Volume; math.Abs(v-before) > 1e-9 {
				t.Errorf("the volume is %g, was %g", v, before)
			}
			if sk.Undo.Cnt != undo || sk.Redo.Cnt != 0 || sk.Unsaved {
				t.Errorf("%d steps of undo, %d of redo, unsaved %v; want %d, 0, false", sk.Undo.Cnt, sk.Redo.Cnt, sk.Unsaved, undo)
			}
			for i := range params {
				if params[i].Val != sk.Params[i].Val {
					t.Errorf("param %d is %.17g, was %.17g", i, sk.Params[i].Val, params[i].Val)
				}
			}
		})
	}
}

// A radius the solid has no room for stops the drag at the last that made
// a fillet, and the window says why; the solid is rounded all along, with
// the solids made on the thread and off it.
func TestHandleStopsWhereTheSolidDoes(t *testing.T) {
	t.Parallel()
	for name, late := range map[string]bool{"on the thread": false, "off the thread": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var g api.Group
			r, _ := handleApp(t, func(doc *api.Doc) {
				g = doc.Features.FilletSolid(uprightEdge(t, handleBlock(doc)), 3, "")
			})
			ss := r.ss
			ss.BackgroundShells, ss.DragSolidsLate = late, late
			group := func() *sketch.Group { return ss.SK.Group(g.H) }
			faces := func() int { return len(group().RunningShell.Surface) }
			want := faces()
			wait := func() {
				if late {
					waitShells(t, ss, r.p)
					r.settle()
				}
			}
			head := middleOfHead(t, r)
			at := func(f float64) string {
				// Along the arrow, by so many pixels.
				h := head.tip.Minus(head.base).WithMagnitude(f)
				xs, ys := r.windowXY(middleOf(head.base, head.tip).Plus(h))
				return xs + " " + ys
			}
			steps(r, "move "+at(0), "down L "+at(0))
			stopped := ""
			for i := 1; i <= 40; i++ {
				steps(r, "move "+at(float64(20*i))+" L")
				wait()
				if n := faces(); n != want {
					t.Fatalf("at step %d the solid has %d faces, want %d: %s", i, n, want, group().Problem.Msg)
				}
				if s := ss.GW.handle.watch.stopped; s != "" {
					stopped = s
				}
			}
			if !strings.HasPrefix(stopped, "The radius stops at ") {
				t.Errorf("the window says %q", stopped)
			}
			steps(r, "up L "+at(800))
			wait()
			if ss.GW.handle.watch != nil {
				t.Error("the drag is still watched")
			}
			radius := g.AsFillet().Radius()
			if radius < 15 || radius > 30 {
				t.Errorf("the radius is %g, want near the 30 the block has room for", radius)
			}
			if rep := g.Analyze().Check(); !rep.Sound() || g.Problem() != "" || faces() != want {
				t.Errorf("%s, problem %q, %d faces", rep.String(), g.Problem(), faces())
			}
			steps(r, "key z ctrl")
			if got := g.AsFillet().Radius(); got != 3 {
				t.Errorf("undone, the radius is %g, want 3", got)
			}
		})
	}
}

type headPlace struct{ base, tip geom.Point2d }

func middleOfHead(t *testing.T, r *uiScriptRunner) headPlace {
	t.Helper()
	h := shown(t, r)
	base, _ := h.headBase()
	return headPlace{base, h.tip}
}

// A measure an expression gives isn't dragged, and the expression stays;
// one a dimension holds has no arrow, as the dimension is there.
func TestHandleLeavesWhatHoldsAlone(t *testing.T) {
	t.Parallel()
	var g api.Group
	r, doc := handleApp(t, func(doc *api.Doc) {
		g = handleBlock(doc)
		if err := doc.Params.Set("h", "15"); err != nil {
			t.Fatal(err)
		}
		if err := g.SetExpr(sketch.GroupExtent, "h*2"); err != nil {
			t.Fatal(err)
		}
	})
	undo := r.ss.SK.Undo.Cnt
	steps(r, "drag-handle depth 0 -80")
	if e := g.Expr(sketch.GroupExtent); e != "h*2" || r.ss.SK.Undo.Cnt != undo || r.gw().EditorVisible {
		t.Errorf("pulled: %q, %d more steps, editor %v", e, r.ss.SK.Undo.Cnt-undo, r.gw().EditorVisible)
	}
	steps(r, "click-handle depth")
	if text := r.gw().EditorText; text != "h*2" {
		t.Errorf("the editor has %q", text)
	}
	steps(r, "edit h+1")
	if e := g.Expr(sketch.GroupExtent); e != "h+1" || math.Abs(g.AsExtrude().Depth()-16) > 1e-9 {
		t.Errorf("typed: %q, depth %g", e, g.AsExtrude().Depth())
	}

	g.AsExtrude().FreeDepth()
	for _, e := range g.Entities() {
		if e.Kind() == "line" && math.Abs(e.Start().Pos().Z-e.End().Pos().Z) > 1 {
			doc.Constrain.Length(e, 21)
			break
		}
	}
	steps(r, "handle")
	if out := r.b.String(); !strings.HasSuffix(out, "handle none\n") {
		t.Errorf("with the depth dimensioned: %q", out)
	}
}

// What the pointer is on: the head wins over the model; an edge, a point
// or a dimension right under the value's box is picked through it; the
// shaft gives way to anything.
func TestHandlePicking(t *testing.T) {
	t.Parallel()
	r, _ := handleApp(t, func(doc *api.Doc) { handleBlock(doc) })
	gw := r.ss.GW
	hover := func(p geom.Point2d) handlePart {
		xs, ys := r.windowXY(p)
		steps(r, "move "+xs+" "+ys)
		return gw.handle.hover
	}
	h := shown(t, r)
	base, _ := h.headBase()
	if got := hover(middleOf(base, h.tip)); got != handleHead || !gw.hover.IsEmpty() || r.gw().Cursor != platform.CursorHand {
		t.Errorf("on the head: part %d, cursor %d, the model's hover empty %v", got, r.gw().Cursor, gw.hover.IsEmpty())
	}
	if got := hover(middleOf(h.labelLo, h.labelHi)); got != handleLabel {
		t.Errorf("on the value: part %d", got)
	}
	// The shaft starts in the middle of the top face.
	if got := hover(middleOf(h.tail, base)); got != handleNone || gw.hover.IsEmpty() || r.gw().Cursor != platform.CursorPointer {
		t.Errorf("on the shaft, over the top face: part %d, cursor %d, the model's hover empty %v", got, r.gw().Cursor, gw.hover.IsEmpty())
	}
	// Every place outside the handle picks what it does without one.
	size := 24
	var got [2][]Selection
	for i, off := range []bool{false, true} {
		r.ss.HideHandles = off
		for u := range size {
			for v := range size {
				p := geom.Point2d{U: (float64(u)+0.5)/float64(size)*700 - 300, V: (float64(v)+0.5)/float64(size)*700 - 350}
				if h.at(p) == handleHead || h.at(p) == handleLabel {
					continue
				}
				if hover(p) != handleNone {
					t.Errorf("at %v the handle is hovered", p)
				}
				s := gw.hover
				s.At = nil
				got[i] = append(got[i], s)
			}
		}
	}
	picked := 0
	for i := range got[0] {
		if got[0][i] != got[1][i] {
			t.Errorf("place %d picks %v with the handle and %v without", i, got[0][i], got[1][i])
		}
		if !got[0][i].IsEmpty() {
			picked++
		}
	}
	if picked < 50 {
		t.Errorf("only %d places pick anything", picked)
	}
	r.ss.HideHandles = false

	// Zoom out until the back edge of the top face runs under the value's
	// box: on the edge it is the edge that is picked, off it the value.
	var on, off geom.Point2d
	for range 60 {
		gw.view.Scale *= 0.96
		gw.Invalidate(true)
		r.settle()
		h = shown(t, r)
		for x := 2.0; x < 39; x++ {
			on = gw.ProjectPoint(geom.Vector{X: x, Y: 30, Z: 20})
			off = geom.Point2d{U: on.U, V: on.V + 8}
			if h.at(on) == handleLabel && h.at(off) == handleLabel {
				break
			}
		}
		if h.at(on) == handleLabel && h.at(off) == handleLabel {
			break
		}
	}
	if h.at(on) != handleLabel {
		t.Fatal("no zoom puts the edge under the value")
	}
	if got := hover(on); got != handleNone || gw.hover.IsEmpty() {
		t.Errorf("on an edge under the value: part %d", got)
	}
	if got := hover(off); got != handleLabel {
		t.Errorf("beside an edge under the value: part %d", got)
	}
}

// The handle is shown where it can be used, and nowhere it would be wrong
// or in the way.
func TestHandleShownWhenQuiet(t *testing.T) {
	t.Parallel()
	is := func(t *testing.T, r *uiScriptRunner, want bool, when string) {
		t.Helper()
		if _, ok := r.ss.GW.shownHandle(); ok != want {
			t.Errorf("%s: shown %v, want %v", when, ok, want)
		}
	}
	var block api.Group
	r, doc := handleApp(t, func(doc *api.Doc) { block = handleBlock(doc) })
	ss := r.ss
	is(t, r, true, "the list of groups")
	ss.TW.GoToScreen(screenConfiguration)
	is(t, r, false, "the preferences")
	ss.GW.showTextWindow = false
	is(t, r, true, "the preferences, with the property browser hidden")
	ss.GW.showTextWindow = true
	ss.TW.GoToScreen(screenListOfGroups)
	steps(r, "click-tw g003-extrude")
	is(t, r, true, "its own screen")
	steps(r, "click-tw home", "click-tw g002-sketch-in-plane")
	is(t, r, false, "another group's screen")
	steps(r, "click-tw home", "key c")
	is(t, r, false, "a tool")
	steps(r, "key esc", "menu Features|Fillet Edges")
	is(t, r, false, "a feature that waits")
	steps(r, "key esc")
	is(t, r, true, "nothing going on")
	ss.HideHandles = true
	is(t, r, false, "turned off")
	ss.HideHandles = false

	doc.View.SetSection(doc.Workplane("XY"), "10", false)
	r.settle()
	_, below := ss.GW.shownHandle()
	doc.View.SetSection(doc.Workplane("XY"), "10", true)
	r.settle()
	_, above := ss.GW.shownHandle()
	if below == above {
		t.Errorf("a section keeping one half and the other: shown %v and %v", below, above)
	}
	doc.View.ClearSection()
	is(t, r, true, "the section off")
	block.SetSuppress(api.SuppressSolid)
	r.settle()
	is(t, r, false, "suppressed")
}

// The handle is painted in the window, and not in a picture or a
// screenshot.
func TestHandleNotInPictures(t *testing.T) {
	t.Parallel()
	r, _ := handleApp(t, func(doc *api.Doc) { handleBlock(doc) })
	dir := t.TempDir()
	take := func(name string) (picture, shot, frame []byte) {
		t.Helper()
		pic := filepath.Join(dir, name+"-picture.png")
		if err := r.ss.writePicture(pic, r.ss.GW.Camera()); err != nil {
			t.Fatal(err)
		}
		r.ss.ScreenshotFile = filepath.Join(dir, name+"-shot.png")
		shotFile := r.ss.ScreenshotFile
		r.gw().Render()
		return mustRead(t, pic), mustRead(t, shotFile), bytes.Clone(r.gw().Frame.Pix)
	}
	picOn, shotOn, frameOn := take("on")
	r.ss.HideHandles = true
	picOff, shotOff, frameOff := take("off")
	if !bytes.Equal(picOn, picOff) {
		t.Error("the handle is in a picture")
	}
	if !bytes.Equal(shotOn, shotOff) {
		t.Error("the handle is in a screenshot")
	}
	if bytes.Equal(frameOn, frameOff) {
		t.Error("the handle is not in the window")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A drag gives round numbers of the drawing's unit, which read back as
// they are shown.
func TestRoundMeasure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		v, px    float64
		positive bool
		want     float64
	}{
		{12.345, 0.13, false, 12.4},
		{12.345, 0.06, false, 12.3},
		{12.345, 0.004, false, 12.345},
		{-12.345, 0.5, false, -12.5},
		{37, 0.9, false, 37},
		{37, 6, false, 40},
		{0.3, 1, true, 1},
		{-4, 0.1, true, 0.1},
		{0.3, 1, false, 0},
	} {
		if got := roundMeasure(tc.v, tc.px, tc.positive); got != tc.want {
			t.Errorf("roundMeasure(%g, %g, %v) = %.17g, want %g", tc.v, tc.px, tc.positive, got, tc.want)
		}
	}
	r, _ := handleApp(t, func(doc *api.Doc) { handleBlock(doc) })
	r.ss.SetDocumentUnits(core.UnitInches)
	steps(r, "drag-handle depth 0 -50")
	inches := measureOf(r) / 25.4
	if n := inches * 1000; math.Abs(n-math.Round(n)) > 1e-6 {
		t.Errorf("in inches a drag gives %.12g", inches)
	}
}

// The pointer on a handle's own place asks for the measure it has, from
// any side and in perspective, and a pointer moved to where another
// measure's would be asks for that one.
func TestMeasureNear(t *testing.T) {
	t.Parallel()
	r, _ := handleApp(t, func(doc *api.Doc) {
		axis := doc.Sketch.Line(api.V(0, -5, 0), api.V(0, 40, 0))
		axis.SetConstruction(true)
		doc.Sketch.Rect(api.V(20, 0, 0), api.V(30, 10, 0))
		doc.Features.Revolve(axis, 90, "").AsRevolve().SetAngle(90)
	})
	ss := r.ss
	g := ss.SK.Group(ss.GW.activeGroupH())
	at := ss.SK.MeasurePlaces(g.H)[0].At
	for _, tangent := range []float64{0, 0.3e-3} {
		ss.CameraTangentSetting, ss.UsePerspectiveProj = tangent, tangent != 0
		for _, eye := range []geom.Vector{{X: 1, Y: -2, Z: 1.4}, {X: -1, Y: 2, Z: 0.7}, {X: 0.2, Y: 1.5, Z: -1}} {
			lookFrom(r, eye)
			for _, to := range []float64{20, 60, 90, 130, 200} {
				got := ss.GW.measureNear(g, at, 90, ss.GW.ProjectPoint(at(to)))
				// Seen flat, an arc passes some places twice: then the
				// nearer value is as good.
				if d := ss.GW.ProjectPoint(at(got)).DistanceTo(ss.GW.ProjectPoint(at(to))); math.Abs(got-to) > 1 && d > 2 && to != 200 {
					t.Errorf("from %v, tangent %g: to %g gives %g, %g pixels off", eye, tangent, to, got, d)
				}
			}
		}
	}
}

// TestHandleLabelClearOfArrow puts the arrow's tip near either side of the
// window, where its value goes to the side the arrow comes from: the box
// covers none of the arrow.
func TestHandleLabelClearOfArrow(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	gw := r.ss.GW
	camera := gw.Camera()
	area := gw.freeArea(&camera)
	for _, c := range []struct{ tipU, du, dv float64 }{
		{area.left() + 5, -60, -36}, {area.left() + 5, -60, 36},
		{area.right() - 5, 60, -36}, {area.right() - 5, 60, 36},
	} {
		h := measureHandle{label: "50.00 mm", tip: geom.Point2d{U: c.tipU}}
		h.tail = geom.Point2d{U: c.tipU - c.du, V: -c.dv}
		gw.placeLabel(&h)
		for i := range 21 {
			f := float64(i) / 20
			p := geom.Point2d{U: h.tail.U + f*c.du, V: h.tail.V + f*c.dv}
			if p.U >= h.labelLo.U && p.U <= h.labelHi.U && p.V >= h.labelLo.V && p.V <= h.labelHi.V {
				t.Errorf("tip at %.0f, along %.0f, %.0f: the box covers the arrow at %.2f", c.tipU, c.du, c.dv, f)
				break
			}
		}
	}
}
