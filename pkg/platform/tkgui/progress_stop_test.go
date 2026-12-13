package tkgui

import (
	"testing"
	"time"

	"github.com/takigo/takigo/event"

	"github.com/telesapr/telesapr/pkg/platform"
)

// TestStoppableProgress presses the Stop button of a progress window
// with the mouse, while another goroutine would do the work and the
// loop's updates the window: the press is taken within an update, once,
// the button goes grey and the window stays up until it is closed. A
// window without one has no button.
func TestStoppableProgress(t *testing.T) {
	p := requireGUI(t)
	w := p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	w.SetMinContentSize(640, 480)
	w.SetVisible(true)
	stops := 0
	runWaiting(t, p,
		step{func() {}, func() bool { return w.mapped }},
		step{func() {
			pw := p.ShowStoppableProgress(w, "Checking for interfering parts", func() { stops++ }).(*progressWindow)
			bw := pw.stop.Window()
			if bottom := bw.Y + bw.Height; bw.Height < bw.ReqHeight || bottom > pw.top.Window().Height {
				t.Errorf("the button, %d of %d high, ends at %d in a window %d high", bw.Height, bw.ReqHeight, bottom, pw.top.Window().Height)
			}
			update := func() {
				time.Sleep(progressEvery)
				pw.Update("Checking for interfering parts", -1)
			}
			update()
			if stops != 0 {
				t.Error("stopped before the button was pressed")
			}
			for range 2 {
				for _, typ := range []event.Type{event.ButtonPressType, event.ButtonReleaseType} {
					ev := synthButton(1, bw.Width/2, bw.Height/2)
					ev.Type = typ
					ev.Window = bw.PlatformID
					p.app.After(0, func() { p.app.Dispatcher().Dispatch(ev) })
				}
				update()
			}
			if stops != 1 {
				t.Errorf("stopped %d times, want once", stops)
			}
			if p.progress == nil {
				t.Error("the window went before the work ended")
			}
			pw.Close()
			plain := p.ShowProgress(w, "Opening part.tlspr").(*progressWindow)
			if plain.stop != nil {
				t.Error("a progress window of work that can't be stopped has a Stop button")
			}
			plain.Close()
		}, func() bool { return p.progress == nil }},
	)
}
