package ui

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestPageKeysGoThroughGroups: Page Up and Page Down make the group
// before and after the active one active, over those left out of the
// model, and stay at the first and the last.
func TestPageKeysGoThroughGroups(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	first := doc.Active()
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(20, 10, 0))
	solid := doc.Features.Extrude(5, "solid")
	out := doc.Features.SketchIn(doc.Workplane("XY"), "left out")
	last := doc.Features.SketchIn(doc.Workplane("XY"), "last")
	out.SetSuppress(api.SuppressWhole)

	press := func(n int) core.HGroup {
		ss.GW.KeyboardEvent(platform.KeyboardEvent{Key: platform.KeyPage, Num: n})
		return ss.SK.ActiveGroup()
	}
	doc.Activate(last)
	for i, want := range []api.Group{solid, first, first} {
		if got := press(platform.PageUp); got != want.H {
			t.Errorf("Page Up %d: group %x active, want %x", i+1, got.V, want.H.V)
		}
	}
	for i, want := range []api.Group{solid, last, last} {
		if got := press(platform.PageDown); got != want.H {
			t.Errorf("Page Down %d: group %x active, want %x", i+1, got.V, want.H.V)
		}
	}
}
