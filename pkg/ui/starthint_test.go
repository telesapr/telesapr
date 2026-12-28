package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// TestStartHint checks that an empty drawing says how to begin with the
// keys the menus have, that a tool and something drawn take the lines
// away, and that a click on the last hides them, which the settings keep.
func TestStartHint(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	gw := r.ss.GW
	do := func(line string) {
		t.Helper()
		r.step(line)
		r.settle()
	}
	hint := strings.Join(gw.startHint(), "\n")
	if !strings.Contains(hint, "R a rectangle") || !strings.Contains(hint, "Shift+X then") {
		t.Fatalf("an empty drawing says %q", hint)
	}
	do("key r")
	if gw.startHint() != nil {
		t.Error("the hint stands beside a tool's prompt")
	}
	for _, line := range []string{"move 200 200", "down L 200 200", "up L 200 200", "move 380 330",
		"down L 380 330", "up L 380 330", "key esc"} {
		do(line)
	}
	if gw.startHint() != nil {
		t.Error("the hint stays after something is drawn")
	}
	do("key z ctrl")
	if gw.startHint() == nil {
		t.Fatal("no hint once the drawing is empty again")
	}

	camera := gw.Camera()
	lines := gw.startHintLines(&camera)
	at := lines[len(lines)-1].At
	if gw.closeStartHint(at.U, at.V-60) {
		t.Error("a click below the lines hid them")
	}
	gw.MouseLeftDown(at.U+5, at.V+3, false, false)
	if !r.ss.HideStartHint || gw.startHint() != nil {
		t.Error("a click on the last line didn't hide them")
	}

	s := headless.New().Settings()
	r.ss.Freeze(s)
	var c config
	c.Thaw(s)
	if !c.HideStartHint {
		t.Error("the settings forgot that the lines are hidden")
	}
}
