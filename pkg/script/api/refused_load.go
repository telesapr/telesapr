package api

import (
	"errors"
	"fmt"
	"sync"
)

// This file is what keeps a script whose load was refused from writing
// the drawing that is still open over the file it meant to open, and from
// changing it. The script may not look at Load's error, and what it
// deferred runs when it has been stopped, and may run after what it did
// was taken back.

// refusedLoad is an error of Host.Load for a drawing that wasn't
// replaced, as it has changes that aren't saved.
type refusedLoad interface {
	error
	// ScriptStopped reports whether the host stopped the script whose
	// load it was, and not only refused what a script left running.
	ScriptStopped() bool
}

// refusal is the load that a document's script was stopped for. It holds
// for all that is left of the script's interpreter: the engine gives the
// next one a document of its own.
type refusal struct {
	mu  sync.Mutex
	err error
}

// loaded notes what came of a load. It is called in the host's Run, so
// that no call of another goroutine comes between the load and it.
func (r *refusal) loaded(err error) {
	if refused, ok := errors.AsType[refusedLoad](err); !ok || !refused.ScriptStopped() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

// mayWrite is the error of a call that writes or replaces the drawing by
// what is left of a script that was stopped for its load, nil for any
// other script's. It is asked in the host's Run.
func (d *Doc) mayWrite() error {
	d.refused.mu.Lock()
	defer d.refused.mu.Unlock()
	if d.refused.err == nil {
		return nil
	}
	return fmt.Errorf("nothing is written after a load that was refused, as the drawing open is another: %w", d.refused.err)
}

// mustChange fails a call that changes the drawing, or undoes or redoes a
// change of it, by what is left of a script that was stopped for its load:
// such a call has no error to return. It is asked in the host's Run. What
// is no part of the drawing isn't asked about, as a setting, the view, the
// selection or the active group: a script defers putting those back as
// they were.
func (d *Doc) mustChange() {
	d.refused.mu.Lock()
	err := d.refused.err
	d.refused.mu.Unlock()
	if err != nil {
		fail("nothing is changed after a load that was refused, as the drawing open is another: %w", err)
	}
}
