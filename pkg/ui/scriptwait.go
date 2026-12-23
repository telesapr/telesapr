package ui

import (
	"time"

	"github.com/telesapr/telesapr/pkg/internal/goid"
	"github.com/telesapr/telesapr/pkg/platform"
)

// A script runs beside the event loop, and Stop comes to the loop. Two
// things keep it from there: a function that the script gave to the loop
// (doc.Batch, doc.With), which has the loop until it ends, and a platform
// with one thread, a page, where the script has it. ScriptRuns, which the
// interpreter calls now and then while a script runs, and each call of the
// script into the application see to both.

const (
	// batchBoxAfter is how long a script's function has the loop before
	// the window with the Stop button comes up.
	batchBoxAfter = time.Second
	// restEvery is how often a script leaves a page's thread to it.
	restEvery = 100 * time.Millisecond
)

// ScriptRuns is called on the goroutine a script runs on, every 100 ms or
// so.
func (h *ScriptHost) ScriptRuns() {
	switch {
	case h.poster == nil:
	case goid.Current() != h.loop.Load():
		h.rest()
	case h.depth > 0:
		h.batchRuns()
	}
}

// rest leaves the thread to the page, where it is the only one: its events
// come once every goroutine waits.
func (h *ScriptHost) rest() {
	if _, ok := h.ss.Platform.(platform.Yielder); !ok {
		return
	}
	now := time.Now().UnixNano()
	if now-h.rested.Load() < int64(restEvery) {
		return
	}
	time.Sleep(time.Millisecond)
	h.rested.Store(time.Now().UnixNano())
}

// batchRuns shows, on the loop, that a script's function has it, in a
// window whose Stop button stops the script.
func (h *ScriptHost) batchRuns() {
	ss := h.ss
	if h.batchBox != nil {
		h.batchBox.Update(h.batchText, -1)
		return
	}
	c := ss.console
	if time.Since(h.batchBegan) < batchBoxAfter || c == nil || !c.Busy() || ss.progress != nil || ss.GW.window == nil {
		return
	}
	ps, ok := ss.Platform.(platform.StoppableProgressShower)
	if !ok {
		return
	}
	h.batchText = "The script is changing the drawing"
	h.batchBox = ps.ShowStoppableProgress(ss.GW.window, "Script", func() {
		h.batchText = "Stopping"
		c.Stop()
	})
	ss.progress = h.batchBox
}

// batchEnded takes batchRuns' window away.
func (h *ScriptHost) batchEnded() {
	if h.batchBox == nil {
		return
	}
	h.ss.progress = nil
	h.batchBox.Close()
	h.batchBox = nil
}
