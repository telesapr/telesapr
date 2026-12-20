package ui

import (
	"bytes"
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/goid"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// scriptConsole runs lines on the application as a console does, and
// returns what it showed.
func scriptConsole(t *testing.T, ss *Application, lines ...string) string {
	t.Helper()
	var out bytes.Buffer
	host := ss.ScriptHost()
	host.Messages = &out
	e, err := script.New(script.Options{Host: host, Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.REPL(context.Background(), strings.NewReader(strings.Join(lines, "\n")), &out, false); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// A script draws on the application's sketch; each of its lines is a
// step of undo, and the windows follow.
func TestScriptHostDraws(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	got := scriptConsole(t, ss,
		`sides := doc.Sketch.Rect(V(0, 0, 0), V(30, 20, 0))`,
		`doc.Constrain.Length(sides[0], 40)`,
		`math.Round(sides[0].Length())`,
		`ex := doc.Features.Extrude(10, "box")`,
		`doc.Active()`,
		`math.Round(ex.Analyze().Volume())`,
	)
	if want := "c009-pt-pt-distance = 40\n40\ng003-box\n8000\n"; got != want {
		t.Errorf("the console showed %q, want %q", got, want)
	}
	sk := ss.SK
	if got := sk.Undo.Cnt; got != 3 {
		t.Errorf("%d steps of undo, want 3: the rectangle, its length and the extrusion", got)
	}
	if g := sk.Group(sk.Active); g == nil || g.Name != "box" || g.Type != sketch.GroupExtrude {
		t.Errorf("the active group is %+v, want the extrusion", g)
	}
	if !sk.Unsaved {
		t.Error("the sketch isn't marked as changed")
	}
	// Nothing is left for the event loop to regenerate, and no dialog
	// was shown: the headless one would have panicked.
	if sk.RegenerationPending() {
		t.Error("a regeneration is still pending after the script")
	}
	if ss.messageSink != nil {
		t.Error("messages still go to the script after it ended")
	}
	p.RunDueTimers(100)

	ss.UndoUndo()
	if g := ss.SK.Group(ss.SK.Active); g == nil || g.Type != sketch.GroupDrawingWorkplane {
		t.Errorf("after undo the active group is %+v, want the sketch", g)
	}
	if n := len(ss.SK.Groups); n != 2 {
		t.Errorf("after undo there are %d groups, want 2", n)
	}
}

// What the application would say in a dialog goes to the script: as
// the error of the call that failed, or else to its output.
func TestScriptHostMessages(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	dir := t.TempDir()
	got := scriptConsole(t, ss,
		`doc.File.Export("`+filepath.Join(dir, "none", "x.stl")+`")`,
		`doc.Sketch.Circle(V(0, 0, 0), 5)`,
		`doc.Features.Extrude(3, "disc")`,
		`doc.File.Export("`+filepath.Join(dir, "disc.xyz")+`")`,
		`doc.File.Export("`+filepath.Join(dir, "disc.stl")+`")`,
		`doc.File.Save("`+filepath.Join(dir, "disc.tlspr")+`")`,
		`doc.File.Unsaved()`,
		`doc.File.Load("`+filepath.Join(dir, "none.tlspr")+`")`,
	)
	want := "active group mesh is empty; nothing to export\n" +
		"circle r004-circle, radius 5.000\n" +
		"g003-disc\n" +
		"can't tell what to export from the name '" + filepath.Join(dir, "disc.xyz") + "'\n" +
		"nil\nnil\nfalse\n" +
		"couldn't read from file '" + filepath.Join(dir, "none.tlspr") + "'\n"
	if got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
	// The file that couldn't be loaded left the sketch as it was.
	if ss.SaveFile != filepath.Join(dir, "disc.tlspr") || len(ss.SK.Groups) != 3 {
		t.Errorf("the sketch's file is %q, with %d groups", ss.SaveFile, len(ss.SK.Groups))
	}
	if got := scriptConsole(t, ss, `doc.File.Load("`+filepath.Join(dir, "disc.tlspr")+`")`, `doc.Groups()`); got !=
		"nil\n0: g002-sketch-in-plane\n1: g003-disc\n" {
		t.Errorf("loading the saved sketch showed %q", got)
	}
	if ss.ExportMode {
		t.Error("the application is still in export mode after the script's export")
	}
}

func TestScriptHostSelection(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	got := scriptConsole(t, ss,
		`a := doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0))`,
		`b := doc.Sketch.Line(V(0, 0, 0), V(0, 10, 0))`,
		`len(doc.Edit.Selection())`,
		`doc.Edit.Select(a, b.End())`,
		`doc.Edit.Selection()`,
	)
	want := "0\n0: line r004-line-segment\n1: point (0.000, 10.000, 0.000) of r005-line-segment\n"
	if got != want {
		t.Errorf("the console showed %q, want %q", got, want)
	}
	if n := len(ss.GW.selection); n != 2 {
		t.Errorf("%d things are selected in the graphics window, want 2", n)
	}
}

// Edges and faces of the solid, which no entity need draw, selected
// by a script as picking them on the model does: the menu's fillet
// takes the edges, the menu's shell the face, and the script reads the
// selection back.
func TestScriptHostSelectsSolid(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	got := scriptConsole(t, ss,
		`sides := doc.Sketch.Rect(V(0, 0, 0), V(20, 10, 0))`,
		`ex := doc.Features.Extrude(10, "block")`,
		`s := ex.Solid()`,
		`doc.Edit.SelectEdges(s.EdgeAt(V(10, 0, 10)), s.EdgeAt(V(20, 5, 10)))`,
		`len(doc.Edit.Selection()) + len(doc.Edit.SelectedFaces())`,
		`doc.Edit.SelectedEdges()[1].Describe()`,
		`doc.Edit.RunCommand("Features > Fillet Edges")`,
		`doc.Active().Kind() + " " + doc.Active().Problem()`,
		`len(doc.Edit.SelectedEdges())`,
		`doc.Edit.Undo()`,
		`doc.Edit.SelectFaces(s.FaceAt(V(10, 5, 10)))`,
		`doc.Edit.SelectedFaces()[0].Name()`,
		`doc.Edit.RunCommand("Features > Shell Solid")`,
		`doc.Active().Kind() + " " + doc.Active().Problem()`,
		`len(sides)`,
	)
	want := "0\n" +
		"\"the edge between side face of g003-block from r004-line-segment and top face of g003-block\"\n" +
		"nil\n\"fillet \"\n0\ntrue\n" +
		"\"top face of g003-block\"\n" +
		"nil\n\"shell \"\n4\n"
	if got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
}

// The edges round a face, selected by a script and by the context
// menu's entry, are the same; they replace the faces selected, and the
// menu's chamfer takes them.
func TestScriptHostSelectsFaceEdges(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	got := scriptConsole(t, ss,
		`doc.Sketch.Rect(V(0, 0, 0), V(20, 10, 0))`,
		`s := doc.Features.Extrude(10, "block").Solid()`,
		`top := s.FaceAt(V(10, 5, 10))`,
		`doc.Edit.SelectFaceEdges(top)`,
		`len(doc.Edit.SelectedEdges())`,
		`doc.Edit.SelectFaceEdges(top, s.FaceAt(V(0, 5, 5)))`,
		`len(doc.Edit.SelectedEdges())`,
		`doc.Edit.SelectFaces(top)`,
	)
	if want := "4\n7\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("the console showed:\n%s\nwant it to end with:\n%s", got, want)
	}
	// The entry of the context menu, on the face the script selected.
	ss.SelectFaceEdges()
	ss.GW.GroupSelection()
	gs := ss.GW.gs
	if len(gs.solidEdge) != 4 || len(ss.GW.selectedFaceIDs()) != 0 {
		t.Fatalf("the entry selected %d edges and %d faces, want 4 and 0", len(gs.solidEdge), len(ss.GW.selectedFaceIDs()))
	}
	got = scriptConsole(t, ss,
		`doc.Edit.RunCommand("Features > Chamfer Edges")`,
		`doc.Active().Kind() + " " + doc.Active().Problem()`,
		`doc.Edit.Undo()`,
	)
	if want := "nil\n\"chamfer \"\ntrue\n"; got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
}

// loopPlatform is a headless platform with an event loop on another
// goroutine, as the windowed one has.
type loopPlatform struct {
	*headless.Platform
	posted chan func()
	done   chan struct{}

	// mu keeps a post from racing stop: a goroutine of the agent's
	// server can still post while a test ends, and a post after stop
	// is dropped, as a window's closed loop drops it, rather than sent
	// on the closed channel.
	mu      sync.RWMutex
	stopped bool
}

func (p *loopPlatform) PostToLoop(fn func()) {
	// A read lock, so that a function on the loop can post while
	// another goroutine waits to.
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.stopped {
		p.posted <- fn
	}
}

func (p *loopPlatform) LoopDone() <-chan struct{} { return p.done }

// stop ends the loop: what was posted before still runs, and LoopDone
// is closed.
func (p *loopPlatform) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.stopped {
		p.stopped = true
		close(p.posted)
		close(p.done)
	}
}

// A script on a goroutine of its own works on the sketch through the
// event loop, where a call made from inside another runs in place and
// a panic comes back to the script.
func TestScriptHostRunsOnLoop(t *testing.T) {
	t.Parallel()
	p := &loopPlatform{Platform: headless.New(), posted: make(chan func(), 16), done: make(chan struct{})}
	stopped := make(chan struct{})
	var ss *Application
	go func() {
		defer close(stopped)
		for fn := range p.posted {
			fn()
		}
	}()
	// The application is made on the loop too.
	made := make(chan struct{})
	p.PostToLoop(func() {
		ss = New(p)
		ss.Init()
		close(made)
	})
	<-made

	host := ss.ScriptHost()
	doc := api.NewDoc(host)
	var onLoop, nested int64
	host.Run(func() {
		onLoop = goid.Current()
		host.Run(func() { nested = goid.Current() })
	})
	if onLoop == goid.Current() || nested != onLoop {
		t.Fatalf("Run ran on goroutine %d, nested on %d; the test is on %d", onLoop, nested, goid.Current())
	}

	lines := doc.Sketch.Rect(api.V(0, 0, 0), api.V(4, 3, 0))
	if got := lines[1].Length(); got < 2.999 || got > 3.001 {
		t.Errorf("the rectangle's side is %g long, want 3", got)
	}
	func() {
		defer func() {
			if r := recover(); r == nil || !strings.Contains(r.(error).Error(), "isn't a point") {
				t.Errorf("a failed call panicked with %v in the script's goroutine", r)
			}
		}()
		lines[0].Pos()
	}()
	// The loop survived the panic.
	if !lines[0].Valid() {
		t.Error("the line is gone after a failed call")
	}

	p.stop()
	<-stopped
	func() {
		defer func() {
			if r, _ := recover().(error); !errors.Is(r, ErrLoopEnded) {
				t.Errorf("a call after the loop ended panicked with %v", r)
			}
		}()
		p.posted = make(chan func(), 1)
		lines[0].Valid()
	}()
}

// A script's chord tolerance is the application's setting, which the
// regenerations after it keep: set on the sketch alone, the application
// put its own back at the next one.
func TestScriptHostChordTolerance(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	got := scriptConsole(t, ss,
		`doc.Edit.SetChordTolerance(0.01)`,
		`doc.Sketch.Rect(V(0, 0, 0), V(30, 20, 0))`,
		`doc.Features.Extrude(10, "")`,
		`doc.Edit.ChordTolerance()`,
	)
	if want := "0.01\n"; !strings.HasSuffix(got, want) || ss.ChordTol != 0.01 || ss.SK.ChordTolPct != 0.01 {
		t.Errorf("the console showed %q; the setting is %g, the sketch's %g", got, ss.ChordTol, ss.SK.ChordTolPct)
	}
}

// Deleting the sketch of the active extrusion takes the extrusion with
// it; the group before them becomes active, not the first sketch, so
// that new groups come at the end. A tangent arc in a step is part of
// the step's undo.
func TestScriptHostDeleteActiveAndUndo(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	got := scriptConsole(t, ss,
		`first := doc.Active()`,
		`doc.Sketch.Rect(V(0, 0, 0), V(10, 10, 0)); box := doc.Features.Extrude(5, "box")`,
		`second := doc.Features.SketchIn(first.Workplane(), "second"); doc.Sketch.Circle(V(20, 20, 0), 3); doc.Features.Extrude(5, "pin")`,
		`second.Delete()`,
		`doc.Active() == box`,
		`doc.Features.SketchIn(first.Workplane(), "third"); ls := doc.Sketch.Polyline(false, V(0, 0, 0), V(20, 0, 0), V(20, 20, 0)); doc.Sketch.TangentArc(ls[0].End(), 5, true)`,
	)
	if !strings.HasSuffix(got, "Choose Edit -> Undo to undelete all elements.\ntrue\n") {
		t.Fatalf("the console showed %q", got)
	}
	n := ss.SK.Undo.Cnt
	if n != 4 {
		t.Errorf("%d steps of undo, want 4: the box, the pin, the delete and the rounded corner", n)
	}
	ss.UndoUndo()
	if g := ss.SK.Group(ss.SK.Active); g == nil || g.Name != "box" {
		t.Fatalf("one undo after the rounded corner leaves %+v active, want the box", g)
	}
}

// TestScriptHostAddsSolidAtRead adds an extrusion between two groups
// from a script in the window, then makes it a cut. It is made at the
// next read, with the combine mode the script gave it, as SketchHost
// makes it: made at once, the groups after it were made with the
// extrusion as the union it starts as, and the change to a cut, which
// regenerates only as far as the active group, left them so, as a
// tube modelled over MCP on 2026-11-14 showed.
func TestScriptHostAddsSolidAtRead(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	box := func(x0, y0, x1, y1 float64, name string) api.Group {
		doc.Features.SketchAt(doc.Origin(), api.V(1, 0, 0), api.V(0, 1, 0), name+"-outline")
		doc.Sketch.Rect(api.V(x0, y0, 0), api.V(x1, y1, 0))
		return doc.Features.Extrude(10, name)
	}
	block := box(0, 0, 20, 20, "block")
	hole := box(2, 2, 6, 6, "hole")
	hole.SetCombine(api.Difference)
	doc.Activate(block)
	slot := box(18, 10, 24, 14, "slot")
	if p := ss.SK.AddedPending(); p != slot.H {
		t.Fatalf("the slot was made as it was added: pending %v", p)
	}
	slot.SetCombine(api.Difference)
	// 80 mm³ of the slot is in the block.
	if v := hole.Analyze().Volume(); math.Abs(v-(4000-160-80)) > 1e-6 {
		t.Errorf("the hole after the slot reads %g mm³, want %d", v, 4000-160-80)
	}
}
