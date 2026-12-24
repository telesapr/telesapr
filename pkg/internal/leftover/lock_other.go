//go:build !unix

package leftover

import "os"

// hold has nothing to do: on Windows a file that is open can't be
// renamed, which claim tries. A browser has no such thing, and the page
// keeps no drawings here.
func hold(*os.File) bool { return true }

// claim opens a lock no running program has open, or gives nil.
func claim(name string) *os.File {
	if os.Rename(name, name) != nil {
		return nil
	}
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	return f
}
