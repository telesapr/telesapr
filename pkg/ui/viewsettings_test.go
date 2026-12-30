package ui

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestTurntableStaysUpright turns the view every way with the turntable
// navigation: the level axis of the screen stays square to the upright
// one, Z or Y as set.
func TestTurntableStaysUpright(t *testing.T) {
	t.Parallel()
	for _, y := range []bool{false, true} {
		ss, _ := newTestApp(t)
		gw := ss.GW
		ss.AnimationSpeed = 0
		ss.TurntableNav, ss.TurntableY = true, y
		gw.standUpright()
		before := gw.view.ProjRight
		gw.MouseMiddleOrRightDown(0, 0)
		for _, p := range [][2]float64{{10, 5}, {60, 40}, {90, -70}, {-150, -20}, {-40, 80}} {
			gw.MouseMoved(p[0], p[1], false, true, false, false, false)
			if d := gw.view.ProjRight.Dot(gw.uprightAxis()); math.Abs(d) > 1e-9 {
				t.Errorf("Y upright %v, at %v: the screen's right leans %g to the axis", y, p, d)
			}
		}
		if gw.view.ProjRight.Equals(before) {
			t.Error("the view has not turned")
		}
	}
}

// TestZoomAboutMiddle zooms with the wheel, the pointer off the middle:
// what is under the pointer stays, or what is in the middle.
func TestZoomAboutMiddle(t *testing.T) {
	t.Parallel()
	for _, middle := range []bool{false, true} {
		ss, _ := newTestApp(t)
		gw := ss.GW
		ss.ZoomAboutMiddle = middle
		gw.currentMousePosition = geom.Point2d{U: 200, V: 100}
		camera := gw.Camera()
		fixed := gw.currentMousePosition
		if middle {
			fixed = gw.freeArea(&camera).Mid
		}
		before, scale := gw.UnProjectPoint(fixed), gw.view.Scale
		gw.MouseScroll(3)
		if gw.view.Scale <= scale {
			t.Error("the view is no larger")
		}
		if after := gw.UnProjectPoint(fixed); !after.Equals(before) {
			t.Errorf("about the middle %v: %v is where %v was", middle, after, before)
		}
	}
}

// TestLabelScale scales the labels sized in pixels, and not a text sized
// in mm.
func TestLabelScale(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	was := ss.defaultTextHeight()
	ss.LabelScale = 200
	if h := ss.defaultTextHeight(); h != 2*was {
		t.Errorf("a label at 200%% is %g px high, and %g at 100%%", h, was)
	}
	s := ss.SK.StyleGet(hstyle(core.StyleConstraint))
	s.TextHeightAs, s.TextHeight = core.UnitsMM, 5
	if h, want := ss.defaultTextHeight(), 5*ss.GW.view.Scale; h != want {
		t.Errorf("a text of 5 mm is %g px high at 200%%, not %g", h, want)
	}
}

// TestCanvasTextWeight checks that what the window writes over the drawing
// is larger than a dimension and as heavy as text, at any label scale and
// whatever the constraint style's height; that a dimension's text is
// heavier than its lines; and that a text sized in mm keeps the width its
// style gives it.
func TestCanvasTextWeight(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	hs := hstyle(core.StyleConstraint)
	line := ss.styleStroke(hs)
	for _, scale := range []int{100, 200} {
		ss.LabelScale = scale
		h := ss.canvasTextHeight()
		if want := canvasCapHeight * float64(scale) / 100; h != want || h <= ss.defaultTextHeight() {
			t.Errorf("at %d%% the window writes %g px high, want %g, more than a dimension's %g", scale, h, want, ss.defaultTextHeight())
		}
		if s := ss.canvasTextStroke(line); s.Width != h*canvasTextWeight || !s.Color.Equals(line.Color) || s.Layer != render.LayerFront {
			t.Errorf("at %d%% the window writes in %+v", scale, s)
		}
		if s := ss.labelStroke(line, hs); s.Width <= line.Width || s.Width != ss.defaultTextHeight()*canvasTextWeight {
			t.Errorf("at %d%% a dimension's text is %g px wide, its lines %g", scale, s.Width, line.Width)
		}
	}
	// A style's own wide stroke is kept.
	wide := line
	wide.Width = 10
	if s := ss.labelStroke(wide, hs); s.Width != 10 {
		t.Errorf("a stroke of 10 px is made %g", s.Width)
	}
	st := ss.SK.StyleGet(hs)
	st.TextHeightAs, st.TextHeight = core.UnitsMM, 5
	if s := ss.labelStroke(line, hs); s.Width != line.Width {
		t.Errorf("a text sized in mm is drawn %g px wide, its style's is %g", s.Width, line.Width)
	}
	if h := ss.canvasTextHeight(); h != 2*canvasCapHeight {
		t.Errorf("a constraint style in mm makes what the window writes %g px high", h)
	}
}

// TestKeepDrawingTool draws shapes with the tool kept: another begins with
// the click after one's last, and Esc leaves what is done.
func TestKeepDrawingTool(t *testing.T) {
	t.Parallel()
	click := func(gw *graphicsWindow, x, y float64) {
		gw.MouseMoved(x, y, false, false, false, false, false)
		gw.MouseLeftDown(x, y, false, false)
		gw.MouseLeftUp(x, y, false, false)
	}
	for _, tc := range []struct {
		tool   Command
		typ    sketch.RequestType
		n      int
		clicks [][2]float64
	}{
		{tool: cmdCircle, typ: sketch.RequestCircle, n: 2, clicks: [][2]float64{{-200, 0}, {-170, 0}, {100, 50}, {150, 50}}},
		{tool: cmdRectangle, typ: sketch.RequestLineSegment, n: 8, clicks: [][2]float64{{-200, -90}, {-120, -40}, {60, 50}, {150, 90}}},
		{tool: cmdDatumPoint, typ: sketch.RequestDatumPoint, n: 3, clicks: [][2]float64{{-200, 0}, {-170, 30}, {100, 50}}},
		{tool: cmdArcCenter, typ: sketch.RequestArcOfCircle, n: 2, clicks: [][2]float64{{-200, 0}, {-150, 0}, {-200, 50}, {100, 50}, {150, 50}, {100, 90}}},
	} {
		for _, keep := range []bool{false, true} {
			ss, _ := newTestApp(t)
			gw := ss.GW
			ss.KeepDrawingTool = keep
			gw.MenuSketch(tc.tool)
			for _, p := range tc.clicks {
				click(gw, p[0], p[1])
			}
			// One more is begun, and given up.
			if keep && (gw.pending.operation != pendingCommand || gw.pending.command != tc.tool) {
				t.Errorf("command %d: the tool is not kept", tc.tool)
			}
			gw.MenuEdit(cmdUnselectAll)
			if gw.pending.operation != pendingNone {
				t.Errorf("command %d: Esc doesn't end the tool", tc.tool)
			}
			click(gw, 220, -120)
			n := 0
			for i := range ss.SK.Requests {
				if ss.SK.Requests[i].Type == tc.typ {
					n++
				}
			}
			if keep && n != tc.n || !keep && n >= tc.n {
				t.Errorf("command %d, kept %v: %d requests, and %d are drawn with the tool kept", tc.tool, keep, n, tc.n)
			}
		}
	}
}

// TestTurntableTiltsAlike tilts the view by the same move of the mouse
// from every side: the angle to the upright axis changes by the same.
func TestTurntableTiltsAlike(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	gw := ss.GW
	ss.TurntableNav = true
	for side := range 8 {
		a := float64(side) * math.Pi / 4
		gw.view.ProjRight = geom.Vector{X: math.Cos(a), Y: math.Sin(a)}
		gw.view.ProjUp = geom.Vector{Z: 1}
		gw.MouseMiddleOrRightDown(0, 0)
		gw.MouseMoved(0, 100, false, true, false, false, false)
		gw.MouseRightUp(0, 100)
		// 0.3° to the pixel.
		if tilt := math.Acos(gw.view.ProjUp.Z) * 180 / math.Pi; math.Abs(tilt-30) > 1e-6 {
			t.Errorf("seen from %d°, 100 pixels tilt the view by %g°, not 30°", side*45, tilt)
		}
	}
}
