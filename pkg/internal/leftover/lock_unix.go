//go:build unix

package leftover

import (
	"io"
	"os"
	"syscall"
)

// hold locks f for this program until what it gives is closed, which is
// f; errHeld when another has it.
func hold(f *os.File) (io.Closer, error) {
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return nil, errHeld
	}
	return f, nil
}

// claim opens and holds a lock no running program holds, or gives nil.
func claim(name string) io.Closer {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	if _, err := hold(f); err != nil {
		_ = f.Close()
		return nil
	}
	return f
}
