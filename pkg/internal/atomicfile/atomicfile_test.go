package atomicfile

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func write(t *testing.T, path, s string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), perm); err != nil {
		t.Fatal(err)
	}
}

// holds fails unless the file at path holds want and nothing was left
// beside it.
func holds(t *testing.T, path, want string, files int) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q (%v), want %q", path, got, err, want)
	}
	es, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(es) != files {
		t.Errorf("the folder holds %v (%v), want %d files", es, err, files)
	}
}

func TestWriteReplaces(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.txt")
	for _, s := range []string{"first, the longer", "second"} {
		if err := Write(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		holds(t, path, s, 1)
	}
}

func TestWriteKeepsPermissions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has only the read-only bit")
	}
	path := filepath.Join(t.TempDir(), "a.txt")
	write(t, path, "old", 0o600)
	if err := os.Chmod(path, 0o666); err != nil { // past the umask
		t.Fatal(err)
	}
	if err := Write(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	holds(t, path, "new", 1)
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o666 {
		t.Errorf("permissions %v (%v), want 0666", fi.Mode(), err)
	}
}

func TestWriteFollowsLink(t *testing.T) {
	t.Parallel()
	dir, sub := t.TempDir(), t.TempDir()
	target, name := filepath.Join(sub, "real.txt"), filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, name); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	// The first leads to no file yet.
	for _, s := range []string{"first", "second"} {
		if err := Write(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		holds(t, target, s, 1)
		if fi, err := os.Lstat(name); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the link was replaced: %v (%v)", fi, err)
		}
	}
}

func TestWriteRefusesReadOnly(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.txt")
	write(t, path, "old", 0o444)
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		_ = f.Close()
		t.Skip("run by a user who may write to anything")
	}
	if err := Write(path, []byte("new"), 0o644); err == nil {
		t.Error("a read-only file was replaced")
	}
	holds(t, path, "old", 1)
}

func TestWriteInClosedFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	write(t, path, "old", 0o644)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if err := Write(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	holds(t, path, "new", 1)
	if err := Write(filepath.Join(dir, "none", "b.txt"), nil, 0o644); err == nil {
		t.Error("a file in a folder that isn't there was written")
	}
}
