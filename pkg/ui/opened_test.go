package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// openedModel is a model with a sketch on a face of its solid, whose file
// holds the solid.
const openedModel = "solid/sketch-on-chamfer-face.tlspr"

// openedApp is a window that has just opened openedModel, its solids
// being made behind the file's own, which is shown.
func openedApp(t *testing.T) (*Application, *headless.Platform) {
	t.Helper()
	ss, p := newTestApp(t)
	ss.BackgroundShells = true
	w := ss.GW.window.(*headless.Window)
	w.Width, w.Height = 800, 600
	if err := ss.Load(fixtures.Path(openedModel)); err != nil {
		t.Fatal(err)
	}
	if !ss.SK.ShowsSaved() || ss.shellJobs.job == nil {
		t.Fatalf("the file's solid is shown %v, a job runs %v", ss.SK.ShowsSaved(), ss.shellJobs.job != nil)
	}
	return ss, p
}

// shownVolume is the volume of what the window shows of the solid.
func shownVolume(ss *Application) float64 {
	return ss.SK.Group(ss.GW.activeGroupH()).DisplayMesh.CalculateVolume()
}

// openedVolume is the volume of openedModel opened in full.
func openedVolume(t *testing.T) float64 {
	t.Helper()
	ss, _ := newTestApp(t)
	if err := ss.Load(fixtures.Path(openedModel)); err != nil {
		t.Fatal(err)
	}
	g := ss.SK.Group(ss.GW.activeGroupH())
	g.GenerateDisplayItems(ss.SK)
	return g.DisplayMesh.CalculateVolume()
}

// A file opened where solids are made off the thread shows the solid it
// holds at once, says that the model's own is being made, and puts it in
// when it is, with nothing changed for a save.
func TestOpenShowsSavedSolid(t *testing.T) {
	t.Parallel()
	want := openedVolume(t)
	ss, p := openedApp(t)
	w := ss.GW.window.(*headless.Window)
	w.Render()
	if v := shownVolume(ss); want <= 0 || math.Abs(v-want) > 0.01*want {
		t.Errorf("a solid of volume %g is shown, want %g", v, want)
	}
	if !strings.Contains(w.Title, "making the solid") || strings.Contains(w.Title, "Esc") {
		t.Errorf("title %q", w.Title)
	}

	// Looking at it waits for nothing, and Esc doesn't stop the only
	// solids it will have.
	for _, cmd := range []Command{cmdZoomIn, cmdNearestIso, cmdUnselectAll} {
		ss.GW.ActivateCommand(cmd)
	}
	ss.TW.Show()
	if !ss.SK.ShowsSaved() || ss.shellJobs.job == nil {
		t.Fatal("looking at the model waited for its solids, or stopped them")
	}

	waitShells(t, ss, p)
	if ss.SK.ShowsSaved() || ss.SK.AnyShellsStale() {
		t.Fatal("the model's own solids aren't in after the job")
	}
	w.Render()
	if v := shownVolume(ss); math.Abs(v-want) > 1e-9*want {
		t.Errorf("volume %g after the job, want %g", v, want)
	}
	if ss.SK.Unsaved || strings.Contains(w.Title, "making") {
		t.Errorf("unsaved %v, title %q after the job", ss.SK.Unsaved, w.Title)
	}
	if n := len(p.DialogsShown); n != 0 {
		t.Errorf("%d dialogs", n)
	}
}

// What reads a solid or changes the model waits for the solids of a file
// just opened, so that it never finds a group without its solid.
func TestOpenedWaitsForSolids(t *testing.T) {
	t.Parallel()
	for name, do := range map[string]func(ss *Application){
		"a command":        func(ss *Application) { ss.GW.ActivateCommand(cmdVolume) },
		"a command's name": func(ss *Application) { _ = ss.RunCommand("Analyze > Check Solid") },
		"the arrow keys": func(ss *Application) {
			ss.GW.selection = []Selection{{Entity: sketchPoint(ss)}}
			ss.GW.KeyboardEvent(platform.KeyboardEvent{Key: platform.KeyArrow, Num: platform.ArrowLeft})
		},
		"the context menu": func(ss *Application) { ss.GW.showContextMenu(0, 0) },
		"a value typed": func(ss *Application) {
			ss.TW.edit.meaning, ss.TW.edit.group = editGroupName, ss.SK.GroupOrder[1]
			ss.TW.EditControlDone("base")
		},
		"a script": func(ss *Application) {
			api.NewDoc(ss.ScriptHost()).Active().Analyze().Check()
		},
		// A change reads no solid by itself, but may be made from one, as a
		// thread is.
		"a script's change": func(ss *Application) { ss.ScriptHost().Run(func() {}) },
		"a save":            func(ss *Application) { _ = ss.SaveToFile(t.TempDir() + "/a.tlspr") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ss, p := openedApp(t)
			p.DialogResponses = []platform.Response{platform.ResponseOK, platform.ResponseOK}
			do(ss)
			if ss.SK.ShowsSaved() || ss.SK.AnyShellsStale() {
				t.Error("the model has a group whose solid isn't made")
			}
		})
	}
}

// sketchPoint is a point of a sketch's own, one that can be moved.
func sketchPoint(ss *Application) core.HEntity {
	for i := range ss.SK.Requests {
		if r := &ss.SK.Requests[i]; r.Group.V > core.HGroupReferences {
			for k := range 4 {
				if e := ss.SK.Entity(r.H.Entity(k)); e != nil && e.IsPoint() {
					return e.H
				}
			}
		}
	}
	return core.HEntity{}
}

// A link of the browser that goes to a screen waits for nothing; one
// that changes the model does.
func TestOpenedLinks(t *testing.T) {
	t.Parallel()
	ss, _ := openedApp(t)
	click := func(f linkFunction, data uint32) {
		t.Helper()
		ss.TW.Show()
		for r := range ss.TW.rows {
			for c := range ss.TW.lines[r].meta {
				if m := ss.TW.lines[r].meta[c]; m.f != nil && m.fID == funcID(f) && m.data == data {
					ss.TW.clickLink(r, c)
					return
				}
			}
		}
		t.Fatal("no such link is shown")
	}
	ss.TW.GoToScreen(screenListOfGroups)
	click(ss.TW.ScreenSelectGroup, ss.SK.GroupOrder[1].V)
	click(ss.TW.ScreenHome, 0)
	if !ss.SK.ShowsSaved() {
		t.Fatal("going to a group's screen waited for the solids")
	}
	click(ss.TW.ScreenToggleGroupShown, ss.SK.GroupOrder[1].V)
	if ss.SK.ShowsSaved() {
		t.Error("a group was hidden before the solids were made")
	}
}

// A drag of the geometry right after opening doesn't wait: the entities
// follow, the file's solid stays, and the solids of where the drag ended
// come from a job.
func TestOpenedDrag(t *testing.T) {
	t.Parallel()
	ss, p := openedApp(t)
	pt := sketchPoint(ss)
	at := ss.GW.ProjectPoint(ss.SK.Entity(pt).PointGetNum(ss.SK))
	ss.GW.MouseLeftDown(at.U, at.V, false, false)
	ss.GW.hover.Clear()
	ss.stopShellJob() // as the start of a drag does
	ss.GW.pending.operation = pendingDraggingPoints
	ss.GW.pending.points = []core.HEntity{pt}
	ss.GW.orig.mouse = at
	ss.GW.dragPoints(at.U+5, at.V, false, false)
	ss.Refresh()
	if !ss.SK.ShowsSaved() || ss.shellJobs.job == nil {
		t.Fatalf("in the drag the file's solid is shown %v, a job runs %v", ss.SK.ShowsSaved(), ss.shellJobs.job != nil)
	}
	ss.GW.window.(*headless.Window).Render()
	if shownVolume(ss) <= 0 {
		t.Error("no solid is shown in the drag")
	}
	ss.GW.MouseLeftUp(at.U+5, at.V, false, false)
	ss.Refresh()
	waitShells(t, ss, p)
	if ss.SK.ShowsSaved() || ss.SK.AnyShellsStale() {
		t.Error("the solids aren't in after the drag")
	}
}

// Another file, or a new one, may be opened while the first's solids are
// being made: they don't go into it.
func TestOpenedThenAnother(t *testing.T) {
	t.Parallel()
	ss, p := openedApp(t)
	first := ss.shellJobs.job
	if err := ss.Load(fixtures.Path(openedModel)); err != nil {
		t.Fatal(err)
	}
	if ss.shellJobs.job == nil || ss.shellJobs.job == first {
		t.Fatal("the second file has no job of its own")
	}
	waitShells(t, ss, p)
	if ss.SK.AnyShellsStale() {
		t.Error("the second file's solids aren't in")
	}
	if err := ss.Load(fixtures.Path(openedModel)); err != nil {
		t.Fatal(err)
	}
	ss.GW.ActivateCommand(cmdNew)
	if ss.SK.ShowsSaved() || ss.shellJobs.job != nil || shownVolume(ss) != 0 {
		t.Error("a new drawing has something of the file before it")
	}
}
