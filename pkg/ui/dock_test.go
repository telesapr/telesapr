package ui

import (
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// startedWith is an application started on a store with these settings.
func startedWith(t *testing.T, ints map[string]uint32) (*Application, *headless.Platform) {
	t.Helper()
	p := headless.New()
	for key, v := range ints {
		p.Settings().FreezeInt(key, v)
	}
	ss := New(p)
	ss.Init()
	return ss, p
}

// The property browser is docked at the first start; the menu entry floats
// it, with a renderer of its new place, and the next start finds it there.
func TestDockPropertyBrowser(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	main, tw := ss.GW.window.(*headless.Window), ss.TW.window.(*headless.Window)
	if tw.DockedIn != main {
		t.Fatal("not docked at the first start")
	}
	canvas := ss.TW.canvas
	if err := ss.RunCommand("View > Dock Property Browser"); err != nil {
		t.Fatal(err)
	}
	if tw.DockedIn != nil || !tw.Visible || ss.TW.canvas == canvas {
		t.Errorf("docked %v, visible %v, same renderer %v; want it floating with a new one",
			tw.DockedIn != nil, tw.Visible, ss.TW.canvas == canvas)
	}
	ss.SaveSettings()

	again := headless.New()
	again.Store = p.Settings()
	next := New(again)
	next.Init()
	if next.TW.window.(*headless.Window).DockedIn != nil {
		t.Error("docked at the next start")
	}
}

// A main window saved before the property browser was docked is widened
// for both, once; what is wide enough or was saved docked is left.
func TestMainWindowWideEnoughForBoth(t *testing.T) {
	t.Parallel()
	both := uint32(graphicsWindowWidth + textWindowWidth)
	for _, tc := range []struct {
		name  string
		saved map[string]uint32
		want  uint32
	}{
		{"narrow", map[string]uint32{"GraphicsWindow_Width": 720}, both},
		{"wide", map[string]uint32{"GraphicsWindow_Width": 1800}, 1800},
		{"narrow by choice", map[string]uint32{"GraphicsWindow_Width": 720, dockTextWindowKey: 1}, 720},
		{"floating", map[string]uint32{"GraphicsWindow_Width": 720, dockTextWindowKey: 0}, 720},
	} {
		_, p := startedWith(t, tc.saved)
		if got := p.Settings().ThawInt("GraphicsWindow_Width", 0); got != tc.want {
			t.Errorf("%s: %d wide, want %d", tc.name, got, tc.want)
		}
	}
}

// onePlacePlatform's windows are not Dockers, as the browser page's.
type onePlacePlatform struct{ *headless.Platform }

type onePlaceWindow struct{ platform.Window }

func (p onePlacePlatform) CreateWindow(kind platform.WindowKind, parent platform.Window) platform.Window {
	return onePlaceWindow{p.Platform.CreateWindow(kind, parent)}
}

// Where the platform has one place for the property browser, no entry
// offers another.
func TestNoDockingWhereThereIsOnePlace(t *testing.T) {
	t.Parallel()
	ss := New(onePlacePlatform{headless.New()})
	ss.Init()
	if slices.Contains(ss.CommandLabels(), "View > Dock Property Browser") {
		t.Error("the menu offers to dock the property browser")
	}
	if !slices.Contains(ss.CommandLabels(), "View > Show Property Browser") {
		t.Error("the entry before it is gone too")
	}
	ss.dockTextWindow(false)
	if ss.textWindowDocked() {
		t.Error("the property browser counts as docked")
	}
}
