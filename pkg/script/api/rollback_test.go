package api

import (
	"path/filepath"
	"testing"
)

// Taking back a step leaves a sketch that was saved before it so, unless
// the step saved it in between, and one that wasn't as it was.
func TestRollbackKeepsSaved(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.tlspr")
	d := New()
	h, ok := d.Host().(*SketchHost)
	if !ok {
		t.Fatalf("New's host is a %T", d.Host())
	}
	line := func() { d.Sketch.Line(V(0, 0, 0), V(5, 0, 0)) }
	save := func() {
		if err := d.File.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name    string
		before  func()
		step    func()
		unsaved bool
	}{
		{"saved", save, line, false},
		{"not saved", line, line, true},
		{"forgot changes", line, func() { d.File.ForgetChanges(); line() }, true},
		{"forgot none", save, func() { d.File.ForgetChanges(); line() }, false},
		{"undone in the step", func() { line(); save() }, func() { d.Edit.Undo(); line() }, true},
		{"saved in the step", save, func() { line(); save(); line() }, true},
	} {
		c.before()
		h.BeginEval()
		c.step()
		h.EndEval()
		if !h.Rollback() || d.File.Unsaved() != c.unsaved {
			t.Errorf("%s: unsaved %v after the step was taken back", c.name, d.File.Unsaved())
		}
	}
}
