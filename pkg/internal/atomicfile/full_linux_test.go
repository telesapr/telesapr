package atomicfile

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestFailedWriteKeepsFile limits how large a file the process may
// write, as a full disk does. The limit is the process's, so it is not
// parallel.
func TestFailedWriteKeepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	write(t, path, "old", 0o644)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Skip(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 8192, Max: old.Max}); err != nil {
		t.Skip(err)
	}
	err := Write(path, []byte(strings.Repeat("new ", 5000)), 0o644)
	if rerr := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); rerr != nil {
		t.Fatal(rerr)
	}
	if err == nil {
		t.Error("a write past the limit succeeded")
	}
	holds(t, path, "old", 1)
}
