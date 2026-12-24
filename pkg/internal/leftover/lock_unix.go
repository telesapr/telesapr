//go:build unix

package leftover

import (
	"os"
	"syscall"
)

// hold locks f for this program until it is closed, and reports whether
// it could.
func hold(f *os.File) bool {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// claim opens and holds a lock no running program holds, or gives nil.
func claim(name string) *os.File {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	if !hold(f) {
		_ = f.Close()
		return nil
	}
	return f
}
