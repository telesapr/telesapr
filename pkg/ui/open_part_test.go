package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestOpenPartContextItem checks the link group's context menu entry:
// offered for a model that is there, greyed and saying why for a
// missing one and for a STEP part, and absent where no window can be
// started.
func TestOpenPartContextItem(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	dir := t.TempDir()
	model := filepath.Join(dir, "part.tlspr")
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r.ss.SaveFile = filepath.Join(dir, "host.tlspr")
	for _, c := range []struct {
		file, label string
		enabled     bool
	}{
		{"part.tlspr", "Open Part", true},
		{"gone.tlspr", "Open Part (file missing)", false},
		{"part.step", "Open Part (not a TeleSAPR model)", false},
	} {
		m := r.ss.Platform.CreateMenu().(*headless.Menu)
		r.ss.GW.addOpenPartItem(m, &sketch.Group{Type: sketch.GroupLinked, LinkFile: c.file})
		if len(m.Items) != 1 || m.Items[0].Label != c.label || m.Items[0].Enabled != c.enabled {
			t.Errorf("%s: got %+v, want %q enabled %v", c.file, m.Items, c.label, c.enabled)
		}
	}
	r.ss.StartWindow = nil
	m := r.ss.Platform.CreateMenu().(*headless.Menu)
	r.ss.GW.addOpenPartItem(m, &sketch.Group{Type: sketch.GroupLinked, LinkFile: "part.tlspr"})
	if len(m.Items) != 0 {
		t.Errorf("no window can be started, yet the menu has %+v", m.Items)
	}
	if why := r.ss.GW.commandUnavailable(cmdOpenPart); why != whyNoWindows {
		t.Errorf("Open Part unavailable because %q, want %q", why, whyNoWindows)
	}
}

// partWindowTestFile is the part TestPartWindowsStart opens, which
// TestMain knows.
const partWindowTestFile = "telesapr-part-window-test.tlspr"

// TestPartWindowsStart starts a process as Open Part does, this test's
// own binary, which TestMain ends at once, and waits for it to be reaped.
func TestPartWindowsStart(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	pw := &PartWindows{Exe: exe, Args: []string{"-test.run=^$"}}
	if err := pw.Start(filepath.Join(t.TempDir(), partWindowTestFile)); err != nil {
		t.Fatal(err)
	}
	pw.Wait()
	bad := &PartWindows{Exe: filepath.Join(t.TempDir(), "no-such-program")}
	if err := bad.Start("part.tlspr"); err == nil {
		t.Error("a program that isn't there started")
	}
}
