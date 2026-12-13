package sketch

import (
	"context"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
)

// An interference check that can be stopped. Two threads take seconds,
// and a check of many parts minutes, most of it inside one Boolean of
// the kernel, so it is not enough to look between two pairs of parts:
// the shells compared carry a stop (srf.SShell.StopBy), which the loops
// of their Booleans and meshes call at each step.

// interferenceCheck is a check as it goes: what is found so far, of
// pairs of parts whose boxes meet, and how many of those are done.
type interferenceCheck struct {
	found       []Interference
	meshOnly    []core.HGroup
	pairs, done int
}

// InterferencesStopped is the error of a check that was stopped: done of
// the pairs of parts whose boxes meet were compared. Pairs is 0 where it
// was stopped before it had the parts.
type InterferencesStopped struct {
	Done, Pairs int
	// Cause is why the check's context was done.
	Cause error
}

func (e *InterferencesStopped) Error() string {
	if e.Pairs == 0 {
		return fmt.Sprintf("the interference check was stopped before it compared any parts: %v", e.Cause)
	}
	return fmt.Sprintf("the interference check was stopped with %d of %d pairs of parts checked: %v", e.Done, e.Pairs, e.Cause)
}

func (e *InterferencesStopped) Unwrap() error { return e.Cause }

// InterferencesContext is Interferences that ends soon after ctx is
// done, inside a Boolean too, and gives the processors back. It then
// returns the pairs found so far and an InterferencesStopped: no pair found with an error says
// nothing of those that were not. The sketch is as it was.
func (sk *Sketch) InterferencesContext(ctx context.Context, upTo core.HGroup) (found []Interference, meshOnly []core.HGroup, err error) {
	ck := &interferenceCheck{}
	if untilDone(ctx, func(stop func()) { ck.run(sk, upTo, stop) }) {
		return ck.found, ck.meshOnly, nil
	}
	// The Boolean ended left its working in the surfaces it compared,
	// which are the groups' own.
	for _, hg := range sk.GroupOrder {
		if g := sk.Group(hg); g != nil {
			g.ThisShell.CleanupAfterBoolean()
			g.RunningShell.CleanupAfterBoolean()
		}
	}
	return ck.found, ck.meshOnly, &InterferencesStopped{Done: ck.done, Pairs: ck.pairs, Cause: context.Cause(ctx)}
}

// stopped is what the stop untilDone gives panics with, for untilDone
// alone to recover.
type stopped struct{}

// untilDone runs fn with a stop for the shells it works on, nil for a
// ctx that is never done, and reports whether fn came to its end rather
// than being stopped. The stop panics: the kernel's loops are many calls
// deep, some on several goroutines, and have no result to say it in.
func untilDone(ctx context.Context, fn func(stop func())) (ended bool) {
	if ctx.Done() == nil {
		fn(nil)
		return true
	}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stopped); !ok {
				panic(r)
			}
			ended = false
		}
	}()
	stop := func() {
		if ctx.Err() != nil {
			panic(stopped{})
		}
	}
	stop()
	fn(stop)
	return true
}

// stoppable is sh to work on with stop, or sh itself where stop is nil:
// a copy that shares its surfaces and curves, so that the sketch's own
// shell is not left with a stop.
func stoppable(sh *srf.SShell, stop func()) *srf.SShell {
	if stop == nil {
		return sh
	}
	cp := *sh
	cp.StopBy(stop)
	return &cp
}
