package script

import (
	"errors"
	"fmt"

	"github.com/traefik/yaegi/v2/vm"
)

// A panic in a goroutine of a script, which would end a program in Go, is
// told to the engine by the interpreter (goroutineFailed), and so is one in
// a function that time.AfterFunc or sync.WaitGroup.Go calls.
//
// A script whose goroutine panicked fails with that, as a program in Go
// does, and is stopped: what waits for the goroutine would wait for
// ever. A goroutine may outlive its script; its panic is then only told
// of, and no script that runs by then is stopped for it. So the engine
// keeps which step each goroutine is of, by the instance of the
// interpreter's that the step ran in and that those it starts are of too.

// goroutineFailed is told of a panic in a goroutine: the script it is of
// is stopped, if that still runs, and the panic else told of.
func (e *Engine) goroutineFailed(f *vm.Fault) {
	err := e.faultError(f)
	exits := errors.As(err, new(Exit))
	if serr, ok := errors.AsType[*Error](err); ok && f.Go != nil {
		if src, ok := e.inSources(f.Go.File); ok && (serr.Line != f.Go.Line || serr.File != src.file) {
			serr.Err = fmt.Errorf("a goroutine started at line %d failed: %w", f.Go.Line, serr.Err)
		} else {
			serr.Err = fmt.Errorf("a goroutine failed: %w", serr.Err)
		}
	}

	e.mu.Lock()
	if e.current != nil && (f.Instance == e.current || f.Instance == nil) {
		if e.goroutineErr == nil {
			e.goroutineErr = err
		}
		e.cancel()
		e.mu.Unlock()
		return
	}
	late := e.late
	e.mu.Unlock()
	if exits {
		return // There is nothing left to end.
	}
	if late != nil {
		late(err)
	}
	_, _ = fmt.Fprintln(e.opts.Stderr, "error:", err)
}

// OnLateFailure has fn told of each goroutine that fails when its script
// is over, before the scripts' error output is. It is called on that
// goroutine.
func (e *Engine) OnLateFailure(fn func(error)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.late = fn
}

// endStep ends the step that runs, for its goroutines, and returns the
// error of the first that panicked.
func (e *Engine) endStep() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.current = nil
	return e.goroutineErr
}

// ofGoroutine reports whether err is that of a goroutine of the last
// step, whose place is told already.
func (e *Engine) ofGoroutine(err error) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return err != nil && err == e.goroutineErr //nolint:errorlint // the very error, not one like it
}
