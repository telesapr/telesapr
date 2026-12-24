package ui

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/telesapr/telesapr/pkg/internal/atomicfile"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Each window is a program of its own, with the drawing's clipboard in it.
// What one copies it also writes to a file (Application.ClipboardFile),
// and the others take it from there when they are asked to paste.

// fileStamp tells one state of a file from another.
type fileStamp struct {
	written time.Time
	size    int64
}

// stampOf is the state path is in, the zero one if it can't be read.
func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{st.ModTime(), st.Size()}
}

// shareClipboard writes the clipboard for the other windows. This one
// pastes from its own, so a failure is only noted.
func (ss *Application) shareClipboard() {
	if ss.ClipboardFile == "" || ss.SK.Clipboard.IsEmpty() {
		return
	}
	data, err := ss.SK.Clipboard.Encode()
	if err == nil {
		err = os.MkdirAll(filepath.Dir(ss.ClipboardFile), 0o700)
	}
	if err == nil {
		err = atomicfile.Write(ss.ClipboardFile, data, 0o600)
	}
	if err != nil {
		log.Printf("cannot share the clipboard: %v", err)
	}
	ss.clipboardSeen = stampOf(ss.ClipboardFile)
}

// takeClipboard takes what another window has copied since this one last
// copied or looked, if anything.
func (ss *Application) takeClipboard() {
	if ss.ClipboardFile == "" {
		return
	}
	now := stampOf(ss.ClipboardFile)
	if now == ss.clipboardSeen {
		return
	}
	ss.clipboardSeen = now
	data, err := os.ReadFile(ss.ClipboardFile)
	if err != nil {
		return
	}
	cb, err := sketch.DecodeClipboard(data)
	if err != nil {
		log.Printf("cannot take what another window copied: %v", err)
		return
	}
	ss.SK.Clipboard = cb
}
