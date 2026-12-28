package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// waitRunner is blockRunner with a way to do several steps.
func waitRunner(t *testing.T) (r *uiScriptRunner, do func(lines ...string)) {
	t.Helper()
	r = blockRunner(t)
	return r, func(lines ...string) {
		t.Helper()
		for _, l := range lines {
			r.step(l)
			r.settle()
		}
	}
}

func dialogs(r *uiScriptRunner) int { return len(r.ss.Platform.(*headless.Platform).DialogsShown) }

// TestShellWaitsForFaces chooses Shell Solid with nothing selected: no
// message box, a prompt on the canvas, and Enter makes the shell of the
// face clicked, as one step of undo.
func TestShellWaitsForFaces(t *testing.T) {
	t.Parallel()
	r, do := waitRunner(t)
	sk := r.ss.SK
	before := sk.Active
	do("menu Features|Shell Solid")
	if n := dialogs(r); n != 0 {
		t.Fatalf("%d message boxes", n)
	}
	if p := r.ss.GW.prompt(); !strings.Contains(p, "click the faces to open") || !strings.Contains(p, "Enter") {
		t.Errorf("the canvas says %q", p)
	}
	do("key ret")
	if sk.Active != before {
		t.Fatal("Enter made something of nothing")
	}
	do("click-face top face of g003-extrude")
	if !shows(r.ss, "top face of g003-extrude") || !shows(r.ss, "[make the shell]") {
		t.Error("the browser doesn't list the face picked")
	}
	do("key ret")
	if g := sk.Group(sk.Active); g == nil || g.Type != sketch.GroupShell || r.ss.GW.prompt() != "" {
		t.Fatalf("active group %+v, prompt %q", g, r.ss.GW.prompt())
	}
	do("key z ctrl")
	if sk.Active != before {
		t.Errorf("one undo leaves group %v active, want %v", sk.Active, before)
	}
}

// TestWaitingSaysWhyNot picks a face for a chamfer: the browser says why
// it won't do, and [pick again] goes on waiting without it.
func TestWaitingSaysWhyNot(t *testing.T) {
	t.Parallel()
	r, do := waitRunner(t)
	do("menu Features|Chamfer Edges", "click-face top face of g003-extrude")
	if !shows(r.ss, "neither a line segment nor a circle") || shows(r.ss, "[make the chamfer]") {
		t.Error("the browser doesn't say why a face is not an edge")
	}
	do("click-tw [pick again]")
	if len(r.ss.GW.selection) != 0 || r.ss.GW.waitingCommand() != cmdGroupChamfer {
		t.Errorf("%d selected, waiting for command %d", len(r.ss.GW.selection), r.ss.GW.waitingCommand())
	}
}

// TestSketchOnFaceAtOnce makes the sketch with the click on the face.
func TestSketchOnFaceAtOnce(t *testing.T) {
	t.Parallel()
	r, do := waitRunner(t)
	do("menu Features|Sketch On Face", "click-face top face of g003-extrude")
	sk := r.ss.SK
	if g := sk.Group(sk.Active); g.Type != sketch.GroupDrawingWorkplane {
		t.Errorf("the active group is a %v", g.Type)
	}
}

// TestWaitingEnds checks what a command stops waiting at: Esc, the way
// home, a drawing tool, another drawing.
func TestWaitingEnds(t *testing.T) {
	t.Parallel()
	for _, end := range []string{"key esc", "click-tw home", "key r", "click-tw (cancel operation)"} {
		r, do := waitRunner(t)
		do("menu Features|Shell Solid", "click-face top face of g003-extrude", end)
		if c := r.ss.GW.waitingCommand(); c != cmdNone {
			t.Errorf("after %q command %d still waits", end, c)
		}
	}
	r, do := waitRunner(t)
	do("menu Features|Shell Solid")
	r.ss.NewFile()
	r.ss.AfterNewFile()
	if c := r.ss.GW.waitingCommand(); c != cmdNone {
		t.Errorf("in a new drawing command %d still waits", c)
	}
}

// TestNoSolidIsSaid keeps the message where nothing could be clicked.
func TestNoSolidIsSaid(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	r.step("answer ok")
	r.ss.MenuFeatures(cmdGroupFillet, "")
	if r.ss.GW.waitingCommand() != cmdNone || dialogs(r) != 1 {
		t.Errorf("with no solid: waiting %d, %d message boxes", r.ss.GW.waitingCommand(), dialogs(r))
	}
}
