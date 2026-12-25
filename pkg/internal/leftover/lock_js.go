//go:build js

package leftover

import (
	"errors"
	"io"
	"os"
	"syscall/js"
)

// In a browser each tab is a program with a memory of its own that the
// files are in (cmd/telesapr-web/web/memfs.js), so a file held open tells
// another tab nothing. The browser's locks do: a tab has one until it
// gives it back or ends, a crash included.

// pageLock is a lock of the browser's, and the open file it is for, if
// this tab made it.
type pageLock struct {
	f       *os.File
	release js.Value
}

// Close gives the lock back once the browser has stored what was written.
func (l *pageLock) Close() error {
	l.release.Invoke()
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}

// hold takes the browser's lock for f, a file only this tab knows of. It
// doesn't wait for the browser's answer, since the page may be closing.
func hold(f *os.File) (io.Closer, error) {
	fs := js.Global().Get("memfs")
	if fs.IsUndefined() {
		return nil, errors.New("there is no page to keep the drawing")
	}
	release := fs.Call("hold", f.Name())
	if release.IsNull() {
		return nil, errors.New("the browser has no locks to tell this tab's drawing from another's, " +
			"as on a page that is not served over https")
	}
	return &pageLock{f: f, release: release}, nil
}

// claim takes the lock of a file that no tab has, or gives nil.
func claim(name string) io.Closer {
	fs := js.Global().Get("memfs")
	if fs.IsUndefined() {
		return nil
	}
	got := make(chan js.Value, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any {
		got <- args[0]
		return nil
	})
	defer then.Release()
	fs.Call("claim", name).Call("then", then)
	release := <-got
	if release.IsNull() {
		return nil
	}
	return &pageLock{release: release}
}
