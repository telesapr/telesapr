package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/telesapr/telesapr/pkg/platform"
)

// Opening a file, saving one and exporting one run on the loop's
// goroutine, and a large model takes them long: a progress window says how far they
// have got (platform.Progress). It goes up once the dialogs that asked
// for the file and its options have closed, and down when the work
// ends, before what it has to say (an error, a warning) is shown.

// withProgress runs work with a progress window titled title over the
// graphics window, on a platform that shows one. Work started inside
// one already up shows in it.
func (ss *Application) withProgress(title string, work func()) {
	ps, ok := ss.Platform.(platform.ProgressShower)
	if !ok || ss.progress != nil || ss.GW.window == nil {
		work()
		return
	}
	pr := ps.ShowProgress(ss.GW.window, title)
	ss.progress = pr
	defer func() {
		ss.progress = nil
		pr.Close()
	}()
	pr.Update(title, -1)
	work()
}

// stopEvery is how often withStop looks whether the work has ended and
// lets the progress window take a press of Stop.
const stopEvery = 20 * time.Millisecond

// errStopPressed is why the context of withStop's work ended.
var errStopPressed = errors.New("the Stop button was pressed")

// withStop runs work, which reads the model and changes nothing the
// windows draw, with a progress window titled title whose Stop button
// ends its ctx, and returns when work has. The work is done on a
// goroutine of its own, so that the window takes the press; the loop's
// waits for it here, and the progress window keeps all else from the
// model. On a platform that has no such window work runs to its end.
func (ss *Application) withStop(title string, work func(ctx context.Context)) {
	ps, ok := ss.Platform.(platform.StoppableProgressShower)
	if _, one := ss.Platform.(platform.Yielder); one {
		ok = false // work has the one thread, and doesn't leave it
	}
	if !ok || ss.progress != nil || ss.GW.window == nil {
		work(context.Background())
		return
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	text := title
	pr := ps.ShowStoppableProgress(ss.GW.window, title, func() {
		text = "Stopping"
		cancel(errStopPressed)
	})
	ss.progress = pr
	defer func() {
		ss.progress = nil
		pr.Close()
	}()
	pr.Update(text, -1)

	// A panic in work is raised here, as if it had run here.
	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		work(ctx)
	}()
	tick := time.NewTicker(stopEvery)
	defer tick.Stop()
	for {
		select {
		case r := <-panicked:
			if r != nil {
				panic(r)
			}
			return
		case <-tick.C:
			pr.Update(text, -1)
		}
	}
}

// progressPhase says, in the progress window if one is up, what the
// work does now, not knowing how far it has got.
func (ss *Application) progressPhase(text string) {
	if ss.progress != nil {
		ss.progress.Update(text, -1)
	}
}

// progressRegenerating shows in the progress window, if one is up, the
// group a regeneration begins: before groups of total are done.
func (ss *Application) progressRegenerating(group string, before, total int) {
	if ss.progress == nil || total <= 0 {
		return
	}
	ss.progress.Update(fmt.Sprintf("Regenerating %s (group %d of %d)", group, before+1, total),
		float64(before)/float64(total))
}

// fileTitle is the title of a progress window for doing what to the
// file path: "Opening part.tlspr".
func fileTitle(what, path string) string { return what + " " + filepath.Base(path) }
