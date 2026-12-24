package leftover

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func files(t *testing.T, dir string) int {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(es)
}

// TestLeftBehind: a drawing is found once its program holds it no more,
// by one that looks at a time, newest first, and never while it runs.
func TestLeftBehind(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "a", "autosave")
	if got := Find(dir, "x"); len(got) != 0 {
		t.Fatalf("%d found in a folder that isn't there", len(got))
	}
	var slots []*Slot
	for i := range 3 {
		s, err := New(dir, "x")
		if err != nil {
			t.Fatal(err)
		}
		slots = append(slots, s)
		if i == 2 {
			break // ends before it writes its drawing
		}
		if err := os.WriteFile(s.Model, []byte{byte(i)}, 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := os.Chtimes(s.Model, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if got := Find(dir, "x"); len(got) != 0 {
		t.Fatalf("%d found of programs that run", len(got))
	}
	// A program that ends lets its files go, whatever ends it.
	for _, s := range slots {
		s.LetGo()
	}
	left := Find(dir, "x")
	if len(left) != 2 || left[0].Model != slots[1].Model || left[1].Model != slots[0].Model {
		t.Fatalf("found %v, want the second and the first", left)
	}
	if wd, _ := os.Getwd(); left[0].Dir != wd || left[0].When.IsZero() {
		t.Errorf("made in %q at %v, want in %q", left[0].Dir, left[0].When, wd)
	}
	if n := files(t, dir); n != 4 {
		t.Errorf("%d files, want the two drawings and their locks", n)
	}
	if again := Find(dir, "x"); len(again) != 0 {
		t.Errorf("%d found by a second program while the first asks", len(again))
	}
	left[0].Remove()
	left[1].LetGo()
	left = Find(dir, "x")
	if len(left) != 1 || left[0].Model != slots[0].Model {
		t.Fatalf("found %v, want the first", left)
	}
	left[0].Remove()
	if n := files(t, dir); n != 0 {
		t.Errorf("%d files left", n)
	}
}

func TestNewFails(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(filepath.Join(file, "autosave"), "x"); err == nil {
		t.Error("a slot below a file")
	}
}
