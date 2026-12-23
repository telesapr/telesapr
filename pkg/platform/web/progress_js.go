//go:build js && wasm

package web

import (
	"syscall/js"
	"time"

	"github.com/telesapr/telesapr/pkg/platform"
)

// A file is opened, saved and exported on the loop's goroutine, and the page
// has no other thread: the progress is the busy box over the page, its
// text and a bar, and each update that shows lets the page draw a
// frame. The dialogs that asked for the file are gone from the page by
// then, since each ends before it returns.

var _ platform.StoppableProgressShower = (*Platform)(nil)

// progress is a Progress in the busy box.
type progress struct {
	p      *Platform
	last   time.Time
	closed bool
	// stop is what the Stop button does, nil once it has or with none, and
	// press what the page calls when it is pressed: pressed is set then,
	// while Update waits for a frame.
	stop    func()
	press   js.Func
	pressed bool
}

// ShowProgress shows title in the busy box and lets the page draw it.
func (p *Platform) ShowProgress(_ platform.Window, title string) platform.Progress {
	if p.progress != nil {
		return nestedProgress{p.progress}
	}
	pr := &progress{p: p, last: time.Now()}
	p.progress = pr
	p.w.Call("busy", title, -1)
	p.waitFrame()
	return pr
}

// ShowStoppableProgress is ShowProgress with a Stop button in the box.
func (p *Platform) ShowStoppableProgress(parent platform.Window, title string, stop func()) platform.Progress {
	pr, ok := p.ShowProgress(parent, title).(*progress)
	if !ok {
		return nestedProgress{p.progress}
	}
	pr.stop = stop
	pr.press = js.FuncOf(func(js.Value, []js.Value) any {
		pr.pressed = true
		return nil
	})
	p.w.Call("busyStop", pr.press)
	return pr
}

// Update shows text and fraction every yieldEvery, letting the page
// draw.
func (pr *progress) Update(text string, fraction float64) {
	if pr.closed || time.Since(pr.last) < yieldEvery {
		return
	}
	pr.last = time.Now()
	pr.p.w.Call("busy", text, fraction)
	pr.p.waitFrame()
	if stop := pr.stop; pr.pressed && stop != nil {
		pr.stop = nil
		stop()
	}
}

// Close takes the busy box away.
func (pr *progress) Close() {
	if pr.closed {
		return
	}
	pr.closed = true
	pr.p.progress = nil
	pr.p.busy.end()
	pr.p.w.Call("idle")
	pr.press.Release()
}

// nestedProgress is the Progress of an operation inside one shown
// already: it shows there, and the outer one closes it.
type nestedProgress struct{ outer *progress }

func (n nestedProgress) Update(text string, fraction float64) { n.outer.Update(text, fraction) }
func (nestedProgress) Close()                                 {}
