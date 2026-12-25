package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// untitledApp is an application that autosaves drawings without a file
// in dir, with a line drawn, length long, unless that is 0.
func untitledApp(t *testing.T, dir string, length float64) (*Application, *headless.Platform) {
	t.Helper()
	ss, p := newTestApp(t)
	ss.AutosaveDir = dir
	if length > 0 {
		doc := api.NewDoc(ss.ScriptHost())
		doc.Sketch.Line(api.V(0, 0, 0), api.V(length, 0, 0))
		ss.SK.Unsaved = true
	}
	return ss, p
}

func filesIn(t *testing.T, dir string) int {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(es)
}

// TestAutosaveUntitled: a drawing that was never saved is autosaved, and
// the backup goes when it is saved, given up or forgotten.
func TestAutosaveUntitled(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(ss *Application, p *headless.Platform){
		"saved": func(ss *Application, p *headless.Platform) {
			p.FilePaths = []string{filepath.Join(t.TempDir(), "a.tlspr")}
			ss.MenuFile(cmdSave)
		},
		"not saved": func(ss *Application, p *headless.Platform) {
			p.DialogResponses = []platform.Response{platform.ResponseNo}
			ss.MenuFile(cmdNew)
		},
		"forgotten": func(ss *Application, _ *headless.Platform) { ss.ScriptHost().ForgetChanges() },
	} {
		dir := filepath.Join(t.TempDir(), "autosave")
		ss, p := untitledApp(t, dir, 0)
		ss.Autosave()
		if n := filesIn(t, dir); n != 0 {
			t.Errorf("%s: %d files for a drawing without a change", name, n)
		}
		ss.SK.Unsaved = true
		ss.Autosave()
		ss.Autosave()
		if n := filesIn(t, dir); n != 2 {
			t.Errorf("%s: %d files after two autosaves, want the drawing and its lock", name, n)
		}
		end(ss, p)
		if n := filesIn(t, dir); n != 0 {
			t.Errorf("%s: %d files left", name, n)
		}
	}
}

// TestOfferLeftoverDrawing: what a program that crashed autosaved is
// offered at the next start, and none of a program that runs; one put
// off is offered again, one deleted isn't, and one opened is a new
// drawing with its links, not saved yet, whose backup it goes on being.
func TestOfferLeftoverDrawing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, _ := untitledApp(t, dir, 70)
	stl := filepath.Join(t.TempDir(), "part.stl")
	copyFile(t, filepath.Join("..", "..", "testdata", "group", "link_stl", "box.stl"), stl)
	if _, err := api.NewDoc(first.ScriptHost()).Assembly.Link(stl, "part"); err != nil {
		t.Fatal(err)
	}
	first.Autosave()

	start := func(answers ...platform.Response) (*Application, *headless.Platform, bool) {
		ss, p := untitledApp(t, dir, 0)
		p.DialogResponses = answers
		return ss, p, ss.OfferLeftoverDrawing()
	}
	if _, p, _ := start(); len(p.DialogsShown) != 0 {
		t.Fatal("the drawing of a program that runs was offered")
	}
	first.untitled.LetGo() // as when the program ends, however it does

	if ss, p, opened := start(platform.ResponseCancel); opened || len(p.DialogsShown) != 1 || ss.SK.Unsaved {
		t.Fatalf("Later: opened %v, %d dialogs", opened, len(p.DialogsShown))
	}
	ss, p, opened := start(platform.ResponseYes)
	if !opened || !ss.SK.Unsaved || ss.SaveFile != "" || len(ss.SK.Requests) != len(first.SK.Requests) {
		t.Fatalf("Open: opened %v, unsaved %v, file %q, %d requests", opened, ss.SK.Unsaved, ss.SaveFile, len(ss.SK.Requests))
	}
	path := filepath.Join(t.TempDir(), "sub", "a.tlspr")
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	p.FilePaths = []string{path}
	ss.MenuFile(cmdSave)
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "part.stl") {
		t.Errorf("saved without its link: %v", err)
	}
	if err := ss.Load(path); err != nil || len(p.DialogsShown) != 1 {
		t.Errorf("opened again: %v, %d dialogs, want none about a missing link", err, len(p.DialogsShown)-1)
	}
	if n := filesIn(t, dir); n != 0 {
		t.Errorf("%d files left once it is saved", n)
	}

	second, _ := untitledApp(t, dir, 10)
	second.Autosave()
	second.untitled.LetGo()
	if _, _, opened := start(platform.ResponseNo); opened || filesIn(t, dir) != 0 {
		t.Errorf("Delete: opened %v, %d files left", opened, filesIn(t, dir))
	}

	// One that can't be read says so, and is kept.
	third, _ := untitledApp(t, dir, 10)
	third.Autosave()
	if err := os.WriteFile(third.untitled.Model, []byte("no drawing"), 0o600); err != nil {
		t.Fatal(err)
	}
	third.untitled.LetGo()
	if ss, p, opened := start(platform.ResponseYes, platform.ResponseOK); opened || len(p.DialogsShown) != 2 || filesIn(t, dir) != 2 || ss.SK.Unsaved {
		t.Errorf("a file that is none: opened %v, %d dialogs, %d files", opened, len(p.DialogsShown), filesIn(t, dir))
	}
}

// TestAutosaveUntitledFails: a folder that can't be made is told of
// once.
func TestAutosaveUntitledFails(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ss, p := untitledApp(t, filepath.Join(file, "autosave"), 10)
	p.DialogResponses = []platform.Response{platform.ResponseOK}
	ss.Autosave()
	ss.Autosave()
	if len(p.DialogsShown) != 1 {
		t.Errorf("%d messages, want 1", len(p.DialogsShown))
	}
}

// TestStoreRefused: what a browser would not store is named, the autosave
// by what it is and not by the program's name for it.
func TestStoreRefused(t *testing.T) {
	t.Parallel()
	ss, p := untitledApp(t, "/home/user/.config/telesapr/autosave", 0)
	for path, want := range map[string]string{
		"/home/user/.config/telesapr/autosave/untitled-1-0.tlspr~": "did not store the autosave of this drawing (full).",
		"/home/user/a.tlspr": "did not store '/home/user/a.tlspr' (full).",
	} {
		p.DialogsShown = nil
		p.DialogResponses = []platform.Response{platform.ResponseOK}
		ss.StoreRefused(path, "full")
		if len(p.DialogsShown) != 1 || !strings.Contains(p.DialogsShown[0].Message, want) {
			t.Errorf("%s: %d messages, want one with %q", path, len(p.DialogsShown), want)
		}
	}
}
