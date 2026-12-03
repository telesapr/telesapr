package sketch

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// Hooks is what a sketch tells whoever owns it, and asks of them: a
// user interface implements all of them, NoHooks none, and Messages a
// function that takes the messages.
type Hooks interface {
	// Message shows the user a message.
	Message(msg string)
	// ScheduleGenerateAll is told that a regeneration was scheduled,
	// so that an event loop can call Refresh.
	ScheduleGenerateAll()
	// Generated is called near the end of each GenerateAll pass,
	// before the message about what was deleted along with something,
	// with how many requests, constraints and groups were.
	Generated(requests, constraints, groups int)
	// RegenerateAfterDelete regenerates after requests were deleted,
	// when the owner wants to clear what could refer to them first; it
	// reports false to leave the regeneration to the sketch.
	RegenerateAfterDelete() bool
	// ClearAfterDelete clears what could refer to constraints just
	// deleted (the selection, an editor open on one), when only
	// constraints were: the sketch schedules the regeneration itself.
	ClearAfterDelete()
	// DraggedParams lists the params the user is dragging, which the
	// solver keeps as close to their values as it can.
	DraggedParams() []core.HParam
	// Cancel reports whether a regeneration should stop between groups.
	Cancel() bool
}

// KernelPacer is Hooks whose owner has the thread that regenerates and
// nothing else, as a browser page has: KernelPace is what the long loops
// of a group's Boolean call now and then, on the goroutine regenerating,
// to let the owner draw (srf.SShell.PaceBy), or nil for nothing, as on a
// platform with threads of its own, where the loops run at once.
type KernelPacer interface {
	KernelPace() func()
}

// NoHooks is the Hooks of a sketch that nobody watches.
type NoHooks struct{}

func (NoHooks) Message(string)               {}
func (NoHooks) ScheduleGenerateAll()         {}
func (NoHooks) Generated(_, _, _ int)        {}
func (NoHooks) RegenerateAfterDelete() bool  { return false }
func (NoHooks) ClearAfterDelete()            {}
func (NoHooks) DraggedParams() []core.HParam { return nil }
func (NoHooks) Cancel() bool                 { return false }

// Messages is the Hooks of a sketch whose messages go to a function
// and that asks nothing else.
type Messages func(msg string)

func (m Messages) Message(msg string)         { m(msg) }
func (Messages) ScheduleGenerateAll()         {}
func (Messages) Generated(_, _, _ int)        {}
func (Messages) RegenerateAfterDelete() bool  { return false }
func (Messages) ClearAfterDelete()            {}
func (Messages) DraggedParams() []core.HParam { return nil }
func (Messages) Cancel() bool                 { return false }

// hooks is the sketch's Hooks, NoHooks when none are set.
func (sk *Sketch) hooks() Hooks {
	if sk.Hooks == nil {
		return NoHooks{}
	}
	return sk.Hooks
}

// kernelPace is what the sketch's Hooks give the Booleans to call
// between their steps, nil for nothing.
func (sk *Sketch) kernelPace() func() {
	if p, ok := sk.hooks().(KernelPacer); ok {
		return p.KernelPace()
	}
	return nil
}

// lendPace gives sh the sketch's kernel pace (srf.SShell.PaceBy) while
// a feature works on it, so the shells the feature makes from it pace
// too, and returns what takes it back. With no pace, as everywhere but
// a browser page, it writes nothing: sh may be a solid other goroutines
// read.
func (sk *Sketch) lendPace(sh *srf.SShell) (giveBack func()) {
	p := sk.kernelPace()
	if p == nil || sh.Pace() != nil {
		return func() {}
	}
	sh.PaceBy(p)
	return func() { sh.PaceBy(nil) }
}

// lendPathPace gives sp the sketch's kernel pace while a sweep is made
// along it (topo.SweepPath.PaceBy), as lendPace gives a shell its, and
// returns what takes it back. With no pace it writes nothing: sp may be
// a cached solid's, read by other goroutines.
func (sk *Sketch) lendPathPace(sp *topo.SweepPath) (giveBack func()) {
	p := sk.kernelPace()
	if p == nil || sp == nil || sp.Pace() != nil {
		return func() {}
	}
	sp.PaceBy(p)
	return func() { sp.PaceBy(nil) }
}

// Tell shows the user a message, through the sketch's Hooks.
func (sk *Sketch) Tell(msg string) { sk.hooks().Message(msg) }
