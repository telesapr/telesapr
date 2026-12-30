package ui

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// A program measures the drawing on screen, looks inside it through a
// section that leaves the user's view as it was, and exports and opens
// files only as the user allows, each shown in the console as the
// script that would do the same; an open never replaces changes that
// aren't saved.
func TestAgentFiles(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	ctx := context.Background()
	dir := t.TempDir()
	// Guarded, as by default, with the test's folder allowed: the tools
	// keep to it as the program's scripts do.
	a.on(func() { a.ss.SetAgentFiles(true, []string{dir}) })
	if res, err := a.r.Run(ctx, "doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))\ndoc.Features.Extrude(5, \"plate\")"); err != nil || res.Error != "" {
		t.Fatalf("the plate gave %+v, %v", res, err)
	}

	if m, err := a.r.Measure(ctx, agent.Measuring{}); err != nil || !strings.Contains(m.Text, "g003-plate") || !strings.Contains(m.Text, "1000") ||
		m.Data.Group != "g003-plate" || m.Data.Volume != 1000 || !m.Data.Sound {
		t.Errorf("the plate measures as %+v, %v", m, err)
	}

	whole, err := a.r.Render(ctx, agent.Picture{View: "isometric", Width: 200, Height: 150})
	if err != nil {
		t.Fatal(err)
	}
	cut, err := a.r.Render(ctx, agent.Picture{View: "isometric", Width: 200, Height: 150, Section: "YZ", SectionOffset: "5"})
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(cut.PNG)); err != nil || img.Bounds().Dx() != 200 {
		t.Errorf("the section doesn't decode as 200 wide: %v", err)
	}
	if !strings.Contains(cut.Caption, "cut by a plane parallel to YZ at 5") || !strings.Contains(cut.Caption, "solid bounds (") {
		t.Errorf("the section's caption is %q", cut.Caption)
	}
	if bytes.Equal(whole.PNG, cut.PNG) {
		t.Errorf("the section is drawn as the whole plate")
	}
	var section bool
	a.on(func() { section = a.ss.SK.Section != nil })
	if section {
		t.Errorf("the picture's section was left on")
	}
	if _, err := a.r.Render(ctx, agent.Picture{Section: "XX"}); err == nil || !strings.Contains(err.Error(), "XY") {
		t.Errorf("a section by no workplane: %v", err)
	}

	a.on(func() {
		a.ss.AgentConfirm = true
		a.p.DialogResponses = []platform.Response{platform.ResponseNo, platform.ResponseYes}
	})
	start := 0
	a.on(func() { start = len(a.w.Texts) })
	stl := filepath.Join(dir, "plate.stl")
	if _, err := a.r.Export(ctx, stl); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a refused export: %v", err)
	}
	if _, err := os.Stat(stl); err == nil {
		t.Errorf("the refused export wrote %s", stl)
	}
	if text, err := a.r.Export(ctx, stl); err != nil || !strings.HasPrefix(text, "wrote "+stl) {
		t.Errorf("the allowed export says %q, %v", text, err)
	}
	shown := a.shown(start)
	if !strings.Contains(shown, "asked to export to "+stl+"; it was refused") ||
		!strings.Contains(shown, "ai> doc.File.Export("+strconv.Quote(stl)+")") {
		t.Errorf("the console shows\n%s", shown)
	}

	saved := filepath.Join(dir, "plate.tlspr")
	if _, err := a.r.Open(ctx, saved); err == nil || err.Error() != agent.ErrUnsaved.Error() {
		t.Errorf("opening over unsaved changes: %v", err)
	}
	a.on(func() { a.ss.AgentConfirm = false })
	if res, err := a.r.Run(ctx, "doc.File.Save("+strconv.Quote(saved)+")"); err != nil || res.Error != "" {
		t.Fatalf("the save gave %+v, %v", res, err)
	}
	if text, err := a.r.Open(ctx, saved); err != nil || !strings.HasPrefix(text, "opened "+saved+"\n") {
		t.Errorf("opening the saved plate: %q, %v", text, err)
	}
	var file string
	a.on(func() { file = a.ss.SaveFile })
	if file != saved {
		t.Errorf("the window has %q open, want %q", file, saved)
	}

	l, err := a.r.Files(ctx, dir)
	if err != nil || len(l.Entries) != 2 || l.Entries[0].Name != "plate.stl" || l.Entries[1].Name != "plate.tlspr" {
		t.Errorf("the directory is listed as %+v, %v", l, err)
	}
}

// The export and open tools keep to the folders a program's scripts are
// kept to, with nothing asked of the user; unguarded, they use any file.
func TestAgentToolsGuarded(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	ctx := context.Background()
	inside, outside := t.TempDir(), t.TempDir()
	a.on(func() { a.ss.SetAgentFiles(true, []string{inside}) })
	if res, err := a.r.Run(ctx, "doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))\ndoc.Features.Extrude(5, \"plate\")\n"+
		"doc.File.Save("+strconv.Quote(filepath.Join(inside, "plate.tlspr"))+")"); err != nil || res.Error != "" {
		t.Fatalf("the plate gave %+v, %v", res, err)
	}
	other := filepath.Join(outside, "other.tlspr")
	a.on(func() {
		if err := a.ss.SaveToFile(other); err != nil {
			t.Error(err)
		}
	})

	for _, name := range []string{"plate.stl", "plate.go"} {
		path := filepath.Join(outside, name)
		if text, err := a.r.Export(ctx, path); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("exporting %s outside: %q, %v", name, text, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("the export outside wrote %s", path)
		}
	}
	if text, err := a.r.Open(ctx, other); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Errorf("opening outside: %q, %v", text, err)
	}
	if text, err := a.r.Export(ctx, filepath.Join(inside, "plate.stl")); err != nil {
		t.Errorf("exporting inside: %q, %v", text, err)
	}
	// The folder of the scripts' own goes with the session, and a file
	// the user was told of with it: a script may use it, the tool not.
	res, err := a.r.Run(ctx, "f, _ := os.CreateTemp(\"\", \"x\")\nfmt.Print(filepath.Dir(f.Name()))")
	if err != nil || res.Output == "" {
		t.Fatalf("the scripts' folder: %+v, %v", res, err)
	}
	scratch := filepath.Join(res.Output, "plate.stl")
	if text, err := a.r.Export(ctx, scratch); err == nil || !strings.Contains(err.Error(), "temporary") {
		t.Errorf("exporting to the scripts' own folder: %q, %v", text, err)
	}
	if res, err := a.r.Run(ctx, "fmt.Print(doc.File.Export("+strconv.Quote(scratch)+"))"); err != nil || res.Output != "<nil>" {
		t.Errorf("a script's export to its own folder: %+v, %v", res, err)
	}

	a.on(func() { a.ss.SetAgentFiles(false, nil) })
	if text, err := a.r.Export(ctx, filepath.Join(outside, "plate.stl")); err != nil {
		t.Errorf("exporting outside unguarded: %q, %v", text, err)
	}
	if text, err := a.r.Open(ctx, other); err != nil {
		t.Errorf("opening outside unguarded: %q, %v", text, err)
	}
}

// A script that runs outside the console, as a page's telesaprRun does,
// may load over unsaved changes, with the console there and idle.
func TestScriptOutsideConsoleLoads(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	empty := filepath.Join(t.TempDir(), "empty.tlspr")
	var host *ScriptHost
	a.on(func() {
		host = a.ss.ScriptHost()
		if err := a.ss.SaveToFile(empty); err != nil {
			t.Error(err)
		}
	})
	a.on(func() { a.w.Submit("doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0))") })
	waitConsole(a)
	var out bytes.Buffer
	e, err := script.New(script.Options{Host: host, Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), "page", "fmt.Println(doc.File.Load("+strconv.Quote(empty)+"))"); err != nil || out.String() != "<nil>\n" {
		t.Errorf("the load said %q, %v", out.String(), err)
	}
	a.on(func() {
		if a.ss.SK.Unsaved || a.ss.SaveFile != empty {
			t.Errorf("after the load: unsaved %v, file %q", a.ss.SK.Unsaved, a.ss.SaveFile)
		}
	})
}

// A program's script doesn't replace a drawing with changes that aren't
// saved, as the open tool doesn't, guarded or not; the user's own in the
// console does, as File.Load is for.
func TestAgentScriptLoadKeepsUnsaved(t *testing.T) {
	t.Parallel()
	for _, guarded := range []bool{true, false} {
		t.Run("guarded "+strconv.FormatBool(guarded), func(t *testing.T) {
			t.Parallel()
			a := newAgentApp(t)
			ctx := context.Background()
			dir := t.TempDir()
			a.on(func() { a.ss.SetAgentFiles(guarded, []string{dir}) })
			empty := filepath.Join(dir, "empty.tlspr")
			a.on(func() {
				if err := a.ss.SaveToFile(empty); err != nil {
					t.Error(err)
				}
			})
			load := "doc.File.Load(" + strconv.Quote(empty) + ")"
			state := func() (requests int, unsaved bool, file string) {
				a.on(func() { requests, unsaved, file = len(a.ss.SK.Requests), a.ss.SK.Unsaved, a.ss.SaveFile })
				return requests, unsaved, file
			}
			a.on(func() { a.w.Submit("doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0))") })
			waitConsole(a)
			drawn, _, _ := state()

			// The script doesn't look at the error. What follows was meant
			// for the file: none of it is done, and nothing of the user's
			// is saved over that file.
			exported := filepath.Join(dir, "empty.dxf")
			was, err := os.ReadFile(empty)
			if err != nil {
				t.Fatal(err)
			}
			rest := "\nfmt.Println(\"went on\")\ndoc.Sketch.Line(V(0, 0, 0), V(0, 7, 0))\ndoc.File.Save(" + strconv.Quote(empty) + ")"
			// A program runs in an interpreter of its own.
			program := func(body string) string {
				return "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"time\"\n\n\t\"github.com/telesapr/telesapr/pkg/script/api\"\n)\n\n" +
					"func main() {\n\tdoc, V := api.Current(), api.V\n\t_, _, _, _, _ = doc, V, fmt.Sprint, os.WriteFile, time.Sleep\n" + body + "\n}\n"
			}
			for what, code := range map[string]string{
				"statements": load + rest,
				"a batch":    "doc.Batch(func() {\n" + load + rest + "\n})",
				// An export is as bad as a save.
				"a batch that exports": "doc.Batch(func() {\n" + load + "\ndoc.File.Export(" + strconv.Quote(exported) + ")\n})",
				"a program":            program(load + rest),
				"a goroutine":          program("ch := make(chan bool)\ngo func() {\n" + load + rest + "\nch <- true\n}()\n<-ch"),
			} {
				res, err := a.r.Run(ctx, code)
				if err != nil || !strings.Contains(res.Error, agent.ErrUnsaved.Error()) || strings.Contains(res.Output, "went on") {
					t.Errorf("%s: loading over the user's line gave %+v, %v", what, res, err)
				}
				if n, unsaved, file := state(); n != drawn || !unsaved || file != "" {
					t.Errorf("%s: after the refused load: %d requests of %d, unsaved %v, file %q", what, n, drawn, unsaved, file)
				}
				if _, err := os.Stat(exported); err == nil {
					_ = os.Remove(exported)
					t.Errorf("%s: the user's drawing was exported as the file's", what)
				}
				if now, err := os.ReadFile(empty); err != nil || !bytes.Equal(now, was) {
					t.Errorf("%s: the file that was to be loaded was written over (%v)", what, err)
				}
			}
			// The next script runs as ever.
			if res, err := a.r.Run(ctx, "fmt.Println(len(doc.Active().Requests()))"); err != nil || res.Error != "" {
				t.Errorf("the script after a refused load gave %+v, %v", res, err)
			}
			// Nor does what a script leaves running after it, which
			// must not panic: that would end the program.
			done := filepath.Join(dir, "done")
			if res, err := a.r.Run(ctx, program("go func() {\n\ttime.Sleep(200 * time.Millisecond)\n\t"+
				"os.WriteFile("+strconv.Quote(done)+", []byte(fmt.Sprint("+load+")), 0o644)\n}()")); err != nil || res.Error != "" {
				t.Fatalf("the script that leaves a load behind gave %+v, %v", res, err)
			}
			var said []byte
			for range 500 {
				if said, _ = os.ReadFile(done); len(said) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !strings.Contains(string(said), agent.ErrUnsaved.Error()) {
				t.Errorf("the load left behind said %q", said)
			}
			if n, unsaved, file := state(); n != drawn || !unsaved || file != "" {
				t.Errorf("after the refused load: %d requests of %d, unsaved %v, file %q", n, drawn, unsaved, file)
			}

			a.on(func() { a.w.Submit(load) })
			waitConsole(a)
			if n, unsaved, file := state(); n != drawn-1 || unsaved || file != empty {
				t.Errorf("after the user's load: %d requests, unsaved %v, file %q", n, unsaved, file)
			}
			// Saved, the drawing is the program's to replace.
			if res, err := a.r.Run(ctx, "fmt.Println("+load+")"); err != nil || res.Output != "<nil>\n" {
				t.Errorf("loading over a saved drawing gave %+v, %v", res, err)
			}
		})
	}
}

// A picture cut by a workplane puts the user's section view back, also one
// parallel to a face that the group drawn doesn't have yet.
func TestAgentPicturePutsSectionBack(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	ctx := context.Background()
	res, err := a.r.Run(ctx, `doc.Sketch.Rect(V(0, 0, 0), V(40, 30, 0))
block := doc.Features.Extrude(10, "block")
c := doc.Features.ChamferSolid([]SolidEdge{block.Solid().EdgeAt(V(20, 0, 10))}, 3, "")
doc.View.SetSectionOnFace(c.Solid().FaceAt(V(20, 1.5, 8.5)), "-2", true)`)
	if err != nil || res.Error != "" {
		t.Fatalf("the block gave %+v, %v", res, err)
	}
	section := func() (s sketch.Section) {
		a.on(func() {
			if a.ss.SK.Section != nil {
				s = *a.ss.SK.Section
			}
			if _, _, ok, err := a.ss.SK.SectionCut(); !ok {
				t.Errorf("the section view doesn't cut: %v", err)
			}
		})
		return s
	}
	was := section()
	if was.Face == 0 {
		t.Fatalf("the section view is %+v", was)
	}
	if _, err := a.r.Render(ctx, agent.Picture{Width: 80, Height: 60, Group: "g003", Section: "YZ", SectionOffset: "5"}); err != nil {
		t.Fatal(err)
	}
	if got := section(); got != was {
		t.Errorf("after the picture the section view is %+v, was %+v", got, was)
	}
}
