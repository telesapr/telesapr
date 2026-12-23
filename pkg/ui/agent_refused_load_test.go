package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// refusedLoadApp is an application with a drawing that has a line that
// isn't saved, and other, a drawing saved in dir.
func refusedLoadApp(t *testing.T, guarded bool) (a *agentApp, dir, other string) {
	t.Helper()
	a = newAgentApp(t)
	dir = t.TempDir()
	other = filepath.Join(dir, "other.tlspr")
	a.on(func() {
		a.ss.SetAgentFiles(guarded, []string{dir})
		if err := a.ss.SaveToFile(other); err != nil {
			t.Error(err)
		}
	})
	a.on(func() { a.w.Submit("doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0))") })
	waitConsole(a)
	return a, dir, other
}

// waitFile is what the file at path has once it is there.
func waitFile(t *testing.T, path string) string {
	t.Helper()
	for range 1000 {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return string(data)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s was not written", filepath.Base(path))
	return ""
}

// What a script deferred before its load was refused runs when it is
// stopped, and writes nothing: the drawing that is open is the user's and
// not the file's. The next script writes as ever.
func TestRefusedLoadWritesNothing(t *testing.T) {
	t.Parallel()
	for _, guarded := range []bool{true, false} {
		t.Run("guarded "+strconv.FormatBool(guarded), func(t *testing.T) {
			t.Parallel()
			a, dir, other := refusedLoadApp(t, guarded)
			ctx := context.Background()
			own := filepath.Join(dir, "own.tlspr")
			a.on(func() {
				// The user's own file, which File > Save writes.
				if err := a.ss.SaveToFile(own); err != nil {
					t.Error(err)
				}
				a.ss.SaveFile = own
			})
			was := map[string][]byte{}
			for _, f := range []string{other, own} {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				was[f] = data
			}
			q := func(name string) string { return strconv.Quote(filepath.Join(dir, name)) }
			for i, deferred := range []string{
				"doc.File.Save(" + q("other.tlspr") + ")",
				"doc.File.Export(" + q("out.dxf") + ")",
				"doc.File.Export(" + q("out.go") + ")",
				"doc.File.Render(" + q("out.png") + `, 40, 30, "top")`,
				"doc.Assembly.ExportBOM(" + q("out.csv") + ")",
				"doc.Drawing.Export(" + q("out.svg") + ")",
				`doc.Edit.RunCommand("File > Save")`,
				"doc.File.ForgetChanges()",
				"doc.File.Load(" + q("other.tlspr") + ")",
			} {
				done := fmt.Sprintf("done%d", i)
				// The deferred calls run from the last to the first.
				res, err := a.r.Run(ctx, "func() {\n\tdefer os.WriteFile("+q(done)+", []byte(\"x\"), 0o644)\n"+
					"\tdefer "+deferred+"\n\tdoc.File.Load("+q("other.tlspr")+")\n}()")
				if err != nil || !strings.Contains(res.Error, agent.ErrUnsaved.Error()) {
					t.Errorf("%s: the load gave %+v, %v", deferred, res, err)
				}
				waitFile(t, filepath.Join(dir, done))
				for f, data := range was {
					if now, err := os.ReadFile(f); err != nil || !bytes.Equal(now, data) {
						t.Errorf("%s: %s was written over (%v)", deferred, filepath.Base(f), err)
					}
				}
				if out, _ := filepath.Glob(filepath.Join(dir, "out.*")); len(out) > 0 {
					t.Errorf("%s: wrote %s", deferred, out)
					_ = os.Remove(out[0])
				}
				a.on(func() {
					if !a.ss.SK.Unsaved || a.ss.SaveFile != own || len(a.ss.SK.Requests) != 4 {
						t.Errorf("%s: unsaved %v, file %q, %d requests", deferred, a.ss.SK.Unsaved, a.ss.SaveFile, len(a.ss.SK.Requests))
					}
				})
			}
			if _, err := a.r.Export(ctx, filepath.Join(dir, "tool.dxf")); err != nil {
				t.Errorf("an export after a refused load: %v", err)
			}
			if res, err := a.r.Run(ctx, "fmt.Println(doc.File.Save("+q("own.tlspr")+"), doc.File.Load("+q("other.tlspr")+"))"); err != nil || res.Output != "<nil> <nil>\n" {
				t.Errorf("saving and loading in the next script gave %+v, %v", res, err)
			}
		})
	}
}

// What a script deferred before its load was refused changes nothing in
// the drawing, whether it runs before what the script did is taken back or
// after, and undoes nothing of the user's: no step of undo is added or
// gone. What else was deferred runs, as a setting put back, and the script
// after draws as ever.
func TestRefusedLoadChangesNothing(t *testing.T) {
	t.Parallel()
	for _, guarded := range []bool{true, false} {
		t.Run("guarded "+strconv.FormatBool(guarded), func(t *testing.T) {
			t.Parallel()
			a, dir, other := refusedLoadApp(t, guarded)
			ctx := context.Background()
			// What the user undid can be done again.
			a.on(func() { a.w.Submit("doc.Sketch.Line(V(0, 0, 0), V(0, 10, 0))") })
			waitConsole(a)
			a.on(func() { a.w.Submit("doc.Edit.Undo()") })
			waitConsole(a)
			type state struct{ undo, redo, requests, groups, constraints int }
			now := func() (s state) {
				a.on(func() {
					sk := a.ss.SK
					s = state{sk.Undo.Cnt, sk.Redo.Cnt, len(sk.Requests), len(sk.Groups), len(sk.Constraints)}
				})
				return s
			}
			was := now()
			if was.undo == 0 || was.redo == 0 {
				t.Fatalf("nothing to undo or to redo: %+v", was)
			}
			for i, deferred := range []string{
				"doc.Sketch.Line(V(0, 0, 0), V(5, 5, 0))",
				`doc.Features.Sketch3D("late")`,
				"doc.With(func(sk *sketch.Sketch) { sk.Unsaved = true })",
				"doc.Batch(func() { doc.Sketch.Line(V(0, 0, 0), V(5, 5, 0)) })",
				"doc.Active().Requests()[0].Delete()",
				"doc.Edit.Undo()",
				"doc.Edit.Redo()",
				"func() { defer func() { recover() }(); doc.Sketch.Point(V(1, 1, 0)) }()",
			} {
				done := filepath.Join(dir, fmt.Sprintf("done%d", i))
				pct := 0.2 + 0.01*float64(i)
				for _, before := range []string{"", "\tdoc.Sketch.Line(V(0, 0, 0), V(7, 0, 0))\n"} {
					was := was
					code := "func() {\n\tdefer os.WriteFile(" + strconv.Quote(done) + ", []byte(\"x\"), 0o644)\n" +
						fmt.Sprintf("\tdefer doc.Edit.SetChordTolerance(%g)\n", pct) +
						"\tdefer " + deferred + "\n" + before + "\tdoc.File.Load(" + strconv.Quote(other) + ")\n}()"
					if strings.Contains(deferred, "sketch.") {
						if guarded {
							continue // which can't import it
						}
						code = "import \"github.com/telesapr/telesapr/pkg/sketch\"\n" + code
					}
					if before != "" {
						was.redo = 0 // A change taken back is as one made.
					}
					res, err := a.r.Run(ctx, code)
					if err != nil || !strings.Contains(res.Error, agent.ErrUnsaved.Error()) {
						t.Errorf("%s: the load gave %+v, %v", deferred, res, err)
						continue
					}
					waitFile(t, done)
					_ = os.Remove(done)
					if got := now(); got != was {
						t.Errorf("%s, after %q: %+v, was %+v", deferred, before, got, was)
					}
					a.on(func() {
						if a.ss.ChordTol != pct || !a.ss.SK.Unsaved {
							t.Errorf("%s: a chord tolerance of %g, want %g; unsaved %v", deferred, a.ss.ChordTol, pct, a.ss.SK.Unsaved)
						}
					})
					if before != "" {
						// Something to redo again.
						if res, err := a.r.Run(ctx, "doc.Sketch.Line(V(0, 0, 0), V(0, 10, 0))"); err != nil || res.Error != "" || res.Output != "" {
							t.Errorf("%s: the next script gave %+v, %v", deferred, res, err)
						}
						a.on(func() { a.ss.UndoUndo() })
					}
				}
			}
		})
	}
}

// A goroutine that a script of the user's left running is refused its load
// while a script of an AI program runs. That script has no part in it and
// goes on, and the user's scripts save afterwards, in a batch too.
func TestRefusedLoadOfGoroutine(t *testing.T) {
	t.Parallel()
	a, dir, other := refusedLoadApp(t, true)
	q := func(name string) string { return strconv.Quote(filepath.Join(dir, name)) }
	wait := func(name string) string {
		return "for {\n\tif _, err := os.Stat(" + q(name) + "); err == nil { break }\n\ttime.Sleep(5 * time.Millisecond)\n}\n"
	}
	a.on(func() {
		a.w.Submit("go func() {\n" + wait("go") + "os.WriteFile(" + q("loaded") + ", []byte(fmt.Sprint(doc.File.Load(" + strconv.Quote(other) + "))), 0o644)\n}()")
	})
	waitConsole(a)
	res, err := a.r.Run(context.Background(), "os.WriteFile("+q("go")+", []byte(\"x\"), 0o644)\n"+wait("loaded")+"fmt.Println(\"went on\")")
	if err != nil || res.Error != "" || res.Output != "went on\n" {
		t.Errorf("the AI program's script gave %+v, %v", res, err)
	}
	if said := waitFile(t, filepath.Join(dir, "loaded")); !strings.Contains(said, agent.ErrUnsaved.Error()) {
		t.Errorf("the goroutine's load gave %q", said)
	}
	a.on(func() {
		a.w.Submit("doc.File.Export(" + q("a.dxf") + ")\ndoc.Batch(func() { doc.File.Save(" + q("mine.tlspr") + ") })")
	})
	waitConsole(a)
	for _, name := range []string{"a.dxf", "mine.tlspr"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the user's script wrote no %s: %v", name, err)
		}
	}
}

// Changes a script let go are not those of the drawing that replaced
// theirs.
//
// Nor is what it draws in that one part of what it drew before, however
// many steps there were to undo.
func TestForgotChangesOfOtherDrawing(t *testing.T) {
	t.Parallel()
	a, _, _ := refusedLoadApp(t, true)
	line := "doc.Sketch.Line(V(0, 0, 0), V(0, 7, 0))\n"
	a.on(func() {
		for range 60 {
			a.ss.UndoRemember()
		}
	})
	res, err := a.r.Run(context.Background(), line+"doc.File.ForgetChanges()\nif err := doc.Edit.RunCommand(\"File > New\"); err != nil { panic(err) }\n"+line+"panic(\"no\")")
	if err != nil || !strings.HasSuffix(strings.SplitN(res.Error, "\n", 2)[0], "no") {
		t.Errorf("the script gave %+v, %v", res, err)
	}
	a.on(func() {
		if len(a.ss.SK.Requests) != 3 || a.ss.SK.Unsaved {
			t.Errorf("the new drawing has %d requests, unsaved %v", len(a.ss.SK.Requests), a.ss.SK.Unsaved)
		}
	})
}

// A mate that a script makes by the menu's command is a step within the
// script's, which is as it was after it.
func TestRollbackAroundMate(t *testing.T) {
	t.Parallel()
	a, dir, _ := refusedLoadApp(t, true)
	a.on(func() {
		ss, h := a.ss, a.ss.ScriptHost()
		point := func() { h.Changing(); ss.SK.AddRequestOfType(sketch.RequestDatumPoint, false) }
		had := len(ss.SK.Requests)
		for _, c := range []struct {
			name string
			mate func(d *api.Doc)
		}{
			{"made", func(d *api.Doc) { d.Sketch.Line(api.V(0, 0, 0), api.V(0, 7, 0)) }},
			{"refused", func(d *api.Doc) { panic(errors.New("no such face")) }},
		} {
			if err := h.Save(filepath.Join(dir, "mate.tlspr")); err != nil {
				t.Fatal(err)
			}
			h.BeginEval()
			point()
			if err := h.Save(filepath.Join(dir, "mate.tlspr")); err != nil {
				t.Fatal(err)
			}
			undo := ss.SK.Undo.Write
			err := h.collect(func() { ss.makeMate(c.name, c.mate) })
			h.Remembered(ss.SK.UndoPushedSince(undo))
			if (err != nil) != (c.name == "refused") {
				t.Errorf("%s: the mate's error is %v", c.name, err)
			}
			if ss.messageSink == nil {
				t.Errorf("%s: the script's messages go to dialogs after the mate", c.name)
			}
			h.EndEval()
			if !h.Rollback() || len(ss.SK.Requests) != had || !ss.SK.Unsaved || ss.messageSink != nil {
				t.Errorf("%s: %d requests of %d, unsaved %v after the script's step was taken back", c.name, len(ss.SK.Requests), had, ss.SK.Unsaved)
			}
		}
	})
}

// What the user does in the middle of a script isn't taken back with it,
// and the drawing isn't taken for saved then. A mate that crashes leaves
// the host fit for the next script.
func TestStepWithinStep(t *testing.T) {
	t.Parallel()
	a, dir, _ := refusedLoadApp(t, true)
	a.on(func() {
		ss, h := a.ss, a.ss.ScriptHost()
		point := func() { h.Changing(); ss.SK.AddRequestOfType(sketch.RequestDatumPoint, false) }
		save := func() {
			if err := h.Save(filepath.Join(dir, "step.tlspr")); err != nil {
				t.Fatal(err)
			}
		}
		save()
		h.BeginEval()
		point()
		ss.makeMate("user's", func(d *api.Doc) { d.Sketch.Line(api.V(0, 0, 0), api.V(0, 7, 0)) })
		h.EndEval()
		if !h.Rollback() || !ss.SK.Unsaved {
			t.Error("a drawing that the user changed while the script ran is taken for saved")
		}

		save()
		had := len(ss.SK.Requests)
		h.BeginEval()
		func() {
			defer func() {
				if r := recover(); r != "crash" {
					t.Errorf("the mate panicked with %v", r)
				}
			}()
			ss.makeMate("crashing", func(*api.Doc) { point(); panic("crash") })
		}()
		h.EndEval()
		if len(ss.SK.Requests) != had || ss.SK.Unsaved {
			t.Errorf("after the mate crashed: %d requests of %d, unsaved %v", len(ss.SK.Requests), had, ss.SK.Unsaved)
		}
		if ss.messageSink != nil || h.steps != 0 {
			t.Errorf("after the script the messages go to it still, %d steps run", h.steps)
		}
		h.BeginEval()
		point()
		h.EndEval()
		if !h.Rollback() || len(ss.SK.Requests) != had || ss.SK.Unsaved {
			t.Errorf("the next script: %d requests of %d, unsaved %v", len(ss.SK.Requests), had, ss.SK.Unsaved)
		}
	})
}

// A command that takes back a state it remembered, as one that refuses
// does, is not an undo of the script's step, with the undo stack full
// either.
func TestRefusedCommandKeepsStep(t *testing.T) {
	t.Parallel()
	a, _, _ := refusedLoadApp(t, true)
	if res, err := a.r.Run(context.Background(), "doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))\ndoc.Features.Extrude(5, \"plate\").AsExtrude().SetDraft(3)"); err != nil || res.Error != "" {
		t.Fatalf("the plate gave %+v, %v", res, err)
	}
	a.on(func() {
		ss, h := a.ss, a.ss.ScriptHost()
		for range sketch.MaxUndo + 1 {
			ss.UndoRemember()
		}
		had := len(ss.SK.Requests)
		h.Run(h.BeginEval)
		h.Run(func() {
			h.Changing()
			ss.SK.AddRequestOfType(sketch.RequestDatumPoint, false)
			// A side that is no line of the extrusion's sketch.
			h.Select([]sketch.Selection{{Entity: ss.SK.Requests[0].H.Entity(0)}})
			undo := ss.SK.Undo.Cnt
			if err := h.RunCommand("Features > Draft Selected Sides"); err == nil || !strings.Contains(err.Error(), "Can't draft") || ss.SK.Undo.Cnt != undo-1 {
				t.Errorf("drafting a reference plane: %v, %d to undo of %d", err, ss.SK.Undo.Cnt, undo)
			}
		})
		h.Run(h.EndEval)
		if !h.Rollback() || len(ss.SK.Requests) != had {
			t.Errorf("%d requests of %d after the step was taken back", len(ss.SK.Requests), had)
		}
	})
}

// An autosave while a script runs writes the backup, not the drawing's
// file: that has what the drawing is once the script failed.
func TestAutosaveInFailingScript(t *testing.T) {
	t.Parallel()
	a, dir, _ := refusedLoadApp(t, true)
	mine := filepath.Join(dir, "mine.tlspr")
	if res, err := a.r.Run(context.Background(), "doc.File.Save("+strconv.Quote(mine)+")"); err != nil || res.Error != "" {
		t.Fatalf("saving gave %+v, %v", res, err)
	}
	a.on(func() {
		h := a.ss.ScriptHost()
		h.Run(h.BeginEval)
		h.Run(func() { h.Changing(); a.ss.SK.AddRequestOfType(sketch.RequestDatumPoint, false) })
		a.ss.Autosave()
		h.Run(h.EndEval)
		if !h.Rollback() || a.ss.SK.Unsaved {
			t.Error("the saved drawing is unsaved after an autosave in the script that failed")
		}
	})
	if backups, _ := filepath.Glob(mine + "*"); len(backups) != 2 {
		backups, _ = filepath.Glob(filepath.Join(dir, "*"))
		t.Errorf("no backup was written: %s", backups)
	}
}

// A script that failed leaves a drawing that was saved so, as what it
// changed is taken back, but not one it, or the user, saved or changed
// in between.
func TestTakenBackStaysSaved(t *testing.T) {
	t.Parallel()
	a, dir, other := refusedLoadApp(t, true)
	ctx := context.Background()
	q := strconv.Quote(filepath.Join(dir, "mine.tlspr"))
	line := "doc.Sketch.Line(V(0, 0, 0), V(0, 7, 0))\n"
	failing := func(code string) (unsaved bool) {
		t.Helper()
		if res, err := a.r.Run(ctx, code); err != nil || res.Error == "" {
			t.Errorf("%q gave %+v, %v", code, res, err)
		}
		a.on(func() { unsaved = a.ss.SK.Unsaved })
		return unsaved
	}
	if !failing(line + `panic("no")`) {
		t.Error("a drawing with changes is saved after a script that failed")
	}
	for _, code := range []string{"", line, "doc.File.Load(\"missing.tlspr\")\n"} {
		if !failing("doc.File.ForgetChanges()\n" + code + `panic("no")`) {
			t.Errorf("%q: the changes the script let go are gone once it failed", code)
		}
	}
	if !failing("doc.File.ForgetChanges()\n" + line + "doc.File.Load(" + strconv.Quote(other) + ")") {
		t.Error("the changes the script let go are gone once its load was refused")
	}
	if res, err := a.r.Run(ctx, "doc.File.Save("+q+")"); err != nil || res.Error != "" {
		t.Fatalf("saving gave %+v, %v", res, err)
	}
	if failing("doc.File.ForgetChanges()\n" + line + `panic("no")`) {
		t.Error("a saved drawing is unsaved after a script that forgot changes there were none of")
	}
	for _, code := range []string{
		line + `panic("no")`,
		line + "doc.File.Load(" + strconv.Quote(other) + ")",
		"doc.Batch(func() {\n" + line + line + "doc.File.Load(" + strconv.Quote(other) + ")\n})",
		"doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))\ndoc.Features.Extrude(5, \"plate\")\n" + `panic("no")`,
	} {
		if failing(code) {
			t.Errorf("%q left a saved drawing unsaved", code)
		}
	}
	// Undo as a command takes back the step's own change, and the script's
	// failure then not the user's before it.
	requests := func() (n int) {
		a.on(func() { n = len(a.ss.SK.Requests) })
		return n
	}
	had := requests()
	if failing(line + "if err := doc.Edit.RunCommand(\"Edit > Undo\"); err != nil { fmt.Println(err) }\n" + `panic("no")`); requests() != had {
		t.Errorf("%d requests of %d after a script that undid its change and failed", requests(), had)
	}
	if !failing(line + "doc.File.Save(" + q + ")\n" + line + `panic("no")`) {
		t.Error("a drawing saved by the script that failed is taken for what it was before")
	}
	if res, err := a.r.Run(ctx, "doc.File.Save("+q+")"); err != nil || res.Error != "" {
		t.Fatalf("saving gave %+v, %v", res, err)
	}
	// The user draws between two statements of the script.
	started, resume := filepath.Join(dir, "started"), filepath.Join(dir, "resume")
	done := make(chan bool, 1)
	go func() {
		done <- failing(line + "os.WriteFile(" + strconv.Quote(started) + ", []byte(\"x\"), 0o644)\n" +
			"for {\n\tif _, err := os.Stat(" + strconv.Quote(resume) + "); err == nil { break }\n\ttime.Sleep(5 * time.Millisecond)\n}\n" +
			line + `panic("no")`)
	}()
	waitFile(t, started)
	a.on(func() { a.ss.UndoRemember() })
	if err := os.WriteFile(resume, []byte("x"), 0o644); err != nil {
		t.Error(err)
	}
	if !<-done {
		t.Error("a drawing the user changed is saved after the script that failed")
	}
}

// A load of a goroutine's while the program is still being told of the
// script before has no script to stop: it doesn't wait for one, and the
// scripts after write as ever.
func TestRefusedLoadAfterScript(t *testing.T) {
	t.Parallel()
	a, dir, other := refusedLoadApp(t, true)
	if res, err := a.r.Run(context.Background(), "1"); err != nil || res.Error != "" {
		t.Fatalf("a script gave %+v, %v", res, err)
	}
	stopped := false
	var err error
	a.on(func() {
		host := a.ss.ScriptHost()
		host.agentRun.Store(newAgentRun(false, func(error) { stopped = true }))
		defer host.agentRun.Store(nil)
		err = host.Load(other)
	})
	if e, ok := errors.AsType[refusedLoad](err); !ok || e.stopped || stopped {
		t.Errorf("the load gave %v, and stopped a script: %v", err, stopped)
	}
	if _, err := a.r.Export(context.Background(), filepath.Join(dir, "tool.dxf")); err != nil {
		t.Errorf("an export after it: %v", err)
	}
}

// A load of a goroutine's that reaches the event loop between a script's
// last statement and the end of its step is refused at once: it waits for
// no interpreter, stops no script, and what the script defined is there
// for the next.
func TestRefusedLoadAsScriptEnds(t *testing.T) {
	t.Parallel()
	for _, guarded := range []bool{true, false} {
		t.Run("guarded "+strconv.FormatBool(guarded), func(t *testing.T) {
			t.Parallel()
			a, dir, other := refusedLoadApp(t, guarded)
			ctx := context.Background()
			q := func(name string) string { return strconv.Quote(filepath.Join(dir, name)) }
			// The script's last statement holds the loop from a goroutine,
			// so that the load, posted next, comes before the step's end.
			res, err := a.r.Run(ctx, "kept := 7\n"+
				"held := make(chan bool)\n"+
				"func() {\n\tgo func() {\n\t\tdoc.Batch(func() { close(held); time.Sleep(300 * time.Millisecond) })\n\t}()\n\t<-held\n"+
				"\tgo func() {\n\t\tstart := time.Now()\n\t\terr := doc.File.Load("+strconv.Quote(other)+")\n"+
				"\t\tos.WriteFile("+q("loaded")+", []byte(fmt.Sprint(time.Since(start) < 4*time.Second, err)), 0o644)\n\t}()\n"+
				"\ttime.Sleep(100 * time.Millisecond)\n}()")
			if err != nil || res.Error != "" {
				t.Errorf("the script gave %+v, %v", res, err)
			}
			if said := waitFile(t, filepath.Join(dir, "loaded")); !strings.HasPrefix(said, "true") || !strings.Contains(said, agent.ErrUnsaved.Error()) {
				t.Errorf("the load, whether it was quick and its error: %q", said)
			}
			if res, err := a.r.Run(ctx, "fmt.Println(kept, doc.File.Save("+q("next.tlspr")+"))"); err != nil || res.Error != "" || res.Output != "7 <nil>\n" {
				t.Errorf("the next script gave %+v, %v", res, err)
			}
		})
	}
}

// A DXF file that a script can't import leaves the drawing as it was, with
// what there was to undo, to redo and to save.
func TestScriptImportDxfRefused(t *testing.T) {
	t.Parallel()
	a, dir, _ := refusedLoadApp(t, true)
	bad := filepath.Join(dir, "bad.dxf")
	if err := os.WriteFile(bad, []byte("not a dxf file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.on(func() {
		a.ss.UndoRemember()
		a.ss.UndoUndo()
		a.ss.SK.Unsaved = false
	})
	undo := 0
	a.on(func() { undo = a.ss.SK.Undo.Cnt })
	res, err := a.r.Run(context.Background(), "fmt.Println(doc.File.ImportDXF("+strconv.Quote(bad)+"))")
	if err != nil || res.Error != "" || !strings.Contains(res.Output, "bad.dxf") {
		t.Errorf("importing gave %+v, %v", res, err)
	}
	a.on(func() {
		if sk := a.ss.SK; sk.Unsaved || sk.Undo.Cnt != undo || sk.Redo.Cnt != 1 {
			t.Errorf("after the refused import: unsaved %v, %d to undo of %d, %d to redo", sk.Unsaved, sk.Undo.Cnt, undo, sk.Redo.Cnt)
		}
	})
}
