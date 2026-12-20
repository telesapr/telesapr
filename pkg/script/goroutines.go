package script

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/traefik/yaegi/interp"

	"github.com/telesapr/telesapr/pkg/internal/goid"
	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// A panic ends the process unless the goroutine it is in recovers it,
// and the interpreter (yaegi 0.16.1) starts a script's goroutines
// without doing so: one that panics would end TeleSAPR and what isn't
// saved with it. So the engine runs the function literals that a script's
// go statements call (go_statements.go), and what else a script can start a goroutine with, sync.WaitGroup.Go and the
// AfterFuncs, is given to scripts in a form that recovers
// (goroutineExports). That is done in Go, not in the script: the
// interpreter runs no more deferred calls of a function once one of them
// panics or the script is stopped.
//
// A script whose goroutine panicked fails with that, as a program in Go
// does, and is stopped: what waits for the goroutine would wait for
// ever. A goroutine may outlive its script; its panic is then only told
// of, and no script that runs by then is stopped for it. So the engine
// keeps which step each goroutine is of, which those it starts are of
// too. What Go itself can't recover from, as a stack that is full or two
// goroutines in one map, still ends the program.

// origin is where the source being evaluated comes from: the text a
// place in it is told in.
type origin struct {
	file string
	// src is the whole source, as it was written, and inserts what
	// placeStatements put into it.
	src     string
	inserts []insert
	// line is how many lines of src are before the source evaluated, and
	// col how many characters are before it on line colLine of src.
	line, colLine, col int
}

// within counts the places of source that starts after so many lines,
// and so many characters of its first line, of the source evaluated, and
// returns what sets it back.
func (e *Engine) within(lines, chars int) func() {
	was := e.origin
	first := was.line + lines + 1
	if first != was.colLine {
		e.origin.col = 0
	}
	e.origin.line += lines
	e.origin.colLine = first
	e.origin.col += chars
	return func() { e.origin = was }
}

// place is a place of the source evaluated, as an Error without one,
// with the line of the source it is on.
func (o origin) place(line, col int) *Error {
	line, col = unplace(o.src, o.inserts, line+o.line, col)
	if line == o.colLine {
		col += o.col
	}
	at := &Error{File: o.file, Line: max(line, 1), Col: max(col, 1)}
	_ = quote(at, o.src)
	return at
}

// currentStep is which step the calling goroutine is of, 0 for none. It
// is known of the goroutine a step runs on and of those the engine runs.
// Another, which a go statement without a guard started or which is the
// event loop's, may be of any step but the first: that of an earlier one
// must not stop the step that runs.
func (e *Engine) currentStep() int {
	e.mu.Lock()
	first, current := e.steps == 1, e.current
	e.mu.Unlock()
	if first {
		return current // Which goroutine it is takes long to find.
	}
	id := goid.Current()
	e.mu.Lock()
	step, ok := e.goroutines[id]
	own := e.own == id
	e.mu.Unlock()
	switch {
	case ok:
		return step
	case own:
		return current
	case !strings.HasPrefix(beganWith(), stepFunc):
		return 0
	}
	// What it began with takes the longer to find the deeper in calls it is.
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.current == current {
		e.own = id
	}
	return current
}

// besideStep reports whether the calling goroutine is one that a script
// started, not the one its step runs on or the event loop's.
func (e *Engine) besideStep() bool {
	id := goid.Current()
	e.mu.Lock()
	_, ok := e.goroutines[id]
	e.mu.Unlock()
	if ok {
		return true
	}
	began := beganWith()
	return strings.HasPrefix(began, waitGroupFunc) ||
		strings.HasPrefix(began, interpreterPackage) && !strings.HasPrefix(began, stepFunc)
}

// What goroutines begin with: the interpreter's go statement with another
// function of its package than that a step runs on.
const (
	interpreterPackage = "github.com/traefik/yaegi/interp."
	stepFunc           = interpreterPackage + "(*Interpreter).EvalWithContext"
	waitGroupFunc      = "github.com/telesapr/telesapr/pkg/script.(*WaitGroup).Go"
)

// beganWith is the function that the calling goroutine began with.
func beganWith() string {
	pcs := make([]uintptr, 64)
	n := runtime.Callers(2, pcs)
	for n == len(pcs) {
		pcs = make([]uintptr, 2*len(pcs))
		n = runtime.Callers(2, pcs)
	}
	began := ""
	frames := runtime.CallersFrames(pcs[max(0, n-4):n])
	for {
		f, more := frames.Next()
		if f.Function != "" && f.Function != "runtime.goexit" {
			began = f.Function
		}
		if !more {
			return began
		}
	}
}

// goroutineBegan says that the calling goroutine is of a step, and
// returns its id.
func (e *Engine) goroutineBegan(step int) int64 {
	id := goid.Current()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.goroutines == nil {
		e.goroutines = make(map[int64]int)
	}
	e.goroutines[id] = step
	return id
}

// goroutine runs f, the function of a goroutine of a step, and recovers
// its panic; says makes the error of it.
func (e *Engine) goroutine(step int, says func(error) error, f func()) {
	id := e.goroutineBegan(step)
	defer func() { e.ended(id, step, recover(), says) }()
	f()
}

// startedAt makes the error of a goroutine started by the go statement at
// a place.
func startedAt(file string, line, col int, source string) func(error) error {
	return func(err error) error {
		return &Error{File: file, Line: line, Col: col, Source: source, Err: fmt.Errorf("the goroutine started here failed: %w", err)}
	}
}

// runGoroutine is the console's Run: what the calling goroutine, started
// in a step by the go statement at a place, does.
func (e *Engine) runGoroutine(f func(), step int, file string, line, col int, source string) {
	e.goroutine(step, startedAt(file, line, col, source), f)
}

// ended forgets a goroutine of a step, the calling one. If it panicked
// with value, the script it is of is stopped, if that still runs, and the
// panic else told of. says makes the error.
func (e *Engine) ended(id int64, step int, value any, says func(error) error) {
	e.mu.Lock()
	delete(e.goroutines, id)
	e.mu.Unlock()
	if value == nil {
		return
	}
	if p, ok := value.(interp.Panic); ok {
		value = p.Value
	}
	code, exits := value.(symbols.Exit)
	err := error(Exit(code))
	if !exits {
		err = says(e.oldValue(panicError(value)))
	}

	e.mu.Lock()
	if step != 0 && step == e.current {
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
	e.current = 0
	return e.goroutineErr
}

// ofGoroutine reports whether err is that of a goroutine of the last
// step, whose place is told already.
func (e *Engine) ofGoroutine(err error) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return err != nil && err == e.goroutineErr //nolint:errorlint // the very error, not one like it
}

// goroutineExports puts what starts a goroutine in the packages a script
// imports in forms that recover its panic. Help knows them for what they
// stand for (funcNames, typeDoc).
func (e *Engine) goroutineExports(exports map[string]map[string]reflect.Value) {
	own(exports, "sync/sync")["WaitGroup"] = reflect.ValueOf((*WaitGroup)(nil))
	own(exports, "time/time")["AfterFunc"] = reflect.ValueOf(e.timeAfterFunc)
	own(exports, "context/context")["AfterFunc"] = reflect.ValueOf(e.contextAfterFunc)
}

// timeAfterFunc is the time.AfterFunc of scripts.
func (e *Engine) timeAfterFunc(d time.Duration, f func()) *time.Timer {
	return time.AfterFunc(d, e.calledBy("time.AfterFunc", f))
}

// contextAfterFunc is the context.AfterFunc of scripts.
func (e *Engine) contextAfterFunc(ctx context.Context, f func()) func() bool {
	return context.AfterFunc(ctx, e.calledBy("context.AfterFunc", f))
}

// calledBy is f, for a function called name to call on a goroutine of its
// own, with its panic recovered.
func (e *Engine) calledBy(name string, f func()) func() {
	step := e.currentStep()
	says := func(err error) error { return fmt.Errorf("a function called by %s failed: %w", name, err) }
	return func() { e.goroutine(step, says, f) }
}

// WaitGroup is the sync.WaitGroup of scripts. When a function Go runs
// panics, that doesn't end the program: the Waits that wait then panic
// with it, or the next that is called, and don't wait for the other
// goroutines first, which may wait for the one that is gone. A Wait
// returns only when the count is zero. It has no engine to tell of the
// panic, as a script makes one by declaring it.
type WaitGroup struct {
	mu    sync.Mutex
	count int
	// waiting is what the Waits that wait do so on, nil for none.
	waiting *waiting
	// panicked is the first panic that no Wait panicked with yet.
	panicked any
}

// waiting is what Waits wait on: done is closed when they are over, for
// the panic if that isn't nil.
type waiting struct {
	done     chan struct{}
	panicked any
}

const negativeCount = "sync: negative WaitGroup counter"

// Add is sync.WaitGroup.Add.
func (g *WaitGroup) Add(delta int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.add(delta) {
		panic(negativeCount)
	}
}

// add changes the count, with the group locked, unless that would make it
// negative.
func (g *WaitGroup) add(delta int) bool {
	if g.count+delta < 0 {
		return false
	}
	g.count += delta
	if g.count == 0 {
		g.release(nil)
	}
	return true
}

// release ends the Waits that wait, with the group locked, and reports
// whether there were any.
func (g *WaitGroup) release(panicked any) bool {
	w := g.waiting
	if w == nil {
		return false
	}
	g.waiting, w.panicked = nil, panicked
	close(w.done)
	return true
}

// Done is sync.WaitGroup.Done.
func (g *WaitGroup) Done() { g.Add(-1) }

// Go is sync.WaitGroup.Go.
func (g *WaitGroup) Go(f func()) {
	g.Add(1)
	go func() {
		defer func() { g.over(recover()) }()
		f()
	}()
}

// over is that a function Go ran is, with its panic value or nil.
func (g *WaitGroup) over(panicked any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	fail := func(value any) {
		if !g.release(value) && g.panicked == nil {
			g.panicked = value
		}
	}
	if panicked != nil {
		fail(panicked)
	}
	if !g.add(-1) {
		// The function called Done too.
		fail(negativeCount)
	}
}

// Wait is sync.WaitGroup.Wait.
func (g *WaitGroup) Wait() {
	if value := g.wait(); value != nil {
		if p, ok := value.(interp.Panic); ok {
			value = p.Value
		}
		if _, exits := value.(symbols.Exit); exits {
			panic(value)
		}
		panic(fmt.Errorf("a function started by WaitGroup.Go failed: %w", panicError(value)))
	}
}

// wait is Wait that returns what it is to panic with.
func (g *WaitGroup) wait() any {
	g.mu.Lock()
	if value := g.panicked; value != nil || g.count == 0 {
		g.panicked = nil
		g.mu.Unlock()
		return value
	}
	if g.waiting == nil {
		g.waiting = &waiting{done: make(chan struct{})}
	}
	w := g.waiting
	g.mu.Unlock()
	<-w.done
	return w.panicked
}
