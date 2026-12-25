//go:build !unix && !js

package leftover

import (
	"io"
	"os"
)

// hold has nothing to do: on Windows a file that is open can't be
// renamed, which claim tries.
func hold(f *os.File) (io.Closer, error) { return f, nil }

// claim opens a lock no running program has open, or gives nil.
func claim(name string) io.Closer {
	if os.Rename(name, name) != nil {
		return nil
	}
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	return f
}
