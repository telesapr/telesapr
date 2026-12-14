package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// screwAndNut is an application with the M8 screw and its nut linked in
// phase, so that their ridges collide.
func screwAndNut(t *testing.T) (*Application, *headless.Platform) {
	t.Helper()
	ss, p := newTestApp(t)
	d := api.NewDoc(ss.ScriptHost())
	for _, name := range []string{"screw_m8", "nut_m8"} {
		if _, err := d.Assembly.Link("../../testdata/thread/"+name+".tlspr", name); err != nil {
			t.Fatal(err)
		}
	}
	d.Groups()
	return ss, p
}

// TestInterferenceStop presses Stop in the progress window of Show
// Interfering Parts: the window goes, and the message says that the
// check was stopped, not that the parts don't interfere.
func TestInterferenceStop(t *testing.T) {
	t.Parallel()
	ss, p := screwAndNut(t)
	p.OnMessageDialog = func(*headless.MessageDialog) { p.DialogResponses = append(p.DialogResponses, platform.ResponseOK) }
	p.OnStoppableProgress = func(*headless.Progress) bool { return true }
	ss.MenuAnalyze(cmdInterference)
	pr := onlyProgress(t, p)
	if !pr.Stoppable || pr.DialogsBefore != 0 {
		t.Errorf("progress window %+v, want one with a Stop button before any message", pr)
	}
	if ss.progress != nil {
		t.Error("the application still holds the progress window")
	}
	if len(p.DialogsShown) != 1 {
		t.Fatalf("%d messages, want 1", len(p.DialogsShown))
	}
	said := p.DialogsShown[0].Message + p.DialogsShown[0].Description
	if !strings.Contains(said, "was stopped") || !strings.Contains(said, "is not known") || strings.Contains(said, "good") {
		t.Errorf("message %q", said)
	}

	// Left alone, the same check comes to its end.
	p.OnStoppableProgress = nil
	ss.MenuAnalyze(cmdInterference)
	if n := len(p.DialogsShown); n != 2 || !strings.Contains(p.DialogsShown[1].Message, "Two parts interfere") {
		t.Errorf("after that %d messages, the last %+v", n, p.DialogsShown[n-1])
	}
}

// TestClearanceStop presses Stop in the progress window of the gap check
// and of the wall check of the Clearance and Walls screen: each says it
// was stopped and what is not known, never that no two parts are near or
// that no wall is thin; left alone, each comes to its end.
func TestClearanceStop(t *testing.T) {
	t.Parallel()
	ss, p := screwAndNut(t)
	p.OnStoppableProgress = func(*headless.Progress) bool { return true }
	ss.MenuClearance()
	c := &ss.TW.clearance
	ss.checkClearances()
	if pr := onlyProgress(t, p); !pr.Stoppable {
		t.Errorf("progress window %+v, want one with a Stop button", pr)
	}
	if !strings.Contains(c.err, "Stopped") || !strings.Contains(c.err, "gap not listed may be nearer") && !strings.Contains(c.err, "not known") || c.checked {
		t.Errorf("after a stopped gap check: error %q, checked %v", c.err, c.checked)
	}
	ss.checkWalls()
	if !strings.Contains(c.err, "Stopped") || !strings.Contains(c.err, "not known") || c.walls != nil {
		t.Errorf("after a stopped wall check: error %q, walls %v", c.err, c.walls)
	}
	if ss.progress != nil {
		t.Error("the application still holds the progress window")
	}

	p.OnStoppableProgress = nil
	ss.checkClearances()
	if c.err != "" || !c.checked || len(c.clearances) == 0 {
		t.Errorf("left alone, the gap check gave error %q, checked %v, %d gaps", c.err, c.checked, len(c.clearances))
	}
}
