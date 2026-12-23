// Package script runs Go scripts on a sketch with the yaegi
// interpreter: a line at a time for a console, or a file. What a
// script sees of the sketch is package api; this package is the
// interpreter around it.
package script

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/traefik/yaegi/v2/aot/all" // fmt and encoding/json that see the names and methods of a script's types
	"github.com/traefik/yaegi/v2/vm"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// apiPath is the import path of the package scripts use.
const apiPath = "github.com/telesapr/telesapr/pkg/script/api"

// consolePath is the import path of the package that has what a console
// adds to Go.
const consolePath = "github.com/telesapr/telesapr/pkg/script/console"

// Options say what an Engine runs scripts on.
type Options struct {
	// Host owns the sketch that is the scripts' document.
	Host api.Host
	// Stdout and Stderr are where a script's output goes, by default
	// the program's; Stdin is what it reads, by default nothing.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Notices, if set, is where a console is told what it did besides
	// what it was asked, as reading a package of the library again;
	// Stderr without it.
	Notices io.Writer
	// Args is the script's os.Args.
	Args []string
	// Open, if set, opens another sketch for a script that asks for
	// one; without it such a sketch has no application around it, and
	// can be exported as a mesh only.
	Open func(path string) (api.Host, error)
	// New, if set, likewise makes a new sketch.
	New func() api.Host
	// Library is the folder a script imports packages of its own from
	// (see DefaultLibrary), "" for none.
	Library string
	// Form is the values, by field name, given to the form that a
	// script run by RunSource or RunFile declares (see ApplyForm).
	Form map[string]string
	// Files, if set, are the folders a script may read and write
	// files in; without it, any its user may.
	Files *Files
}

// evalHost is a host that is told where each step of a script starts
// and ends, to make it one step of undo and to show what it did.
type evalHost interface {
	BeginEval()
	EndEval()
}

// runningHost is a host that keeps its windows alive while a script runs:
// it is told every 100 ms or so, on the goroutine the script runs on, which
// is the host's own in a function that the script gave it to run.
type runningHost interface {
	ScriptRuns()
}

// endedHost is a host that stops scripts and waits for them: it is told
// of each step, once the interpreter runs no statement of it more, before
// EndEval and from another goroutine than its own. A host that stops a
// script after that stops nothing.
type endedHost interface {
	ScriptEnded()
}

// Engine is an interpreter with a document. It runs one thing at a
// time; only Cancel and Running may be called while it does.
type Engine struct {
	opts Options
	// doc is the document of the interpreter's scripts; after a cancelled
	// step it is the next one's, as the old keeps what its loads were
	// refused (api.Doc). mu guards it.
	doc *api.Doc
	s   *vm.Session
	// sources are what was evaluated, by the name it was given, which
	// the interpreter's places start with.
	sources map[string]source
	// program is whether the interpreter runs a whole program, which
	// imports what it uses itself.
	program bool

	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
	// stale is set when a step was cancelled: a call it is in, as of a
	// long regeneration, runs on until it ends, and there is no waiting
	// for it, so the next step starts a new interpreter.
	stale bool
	// current is what the step that runs, and what it starts, runs in, nil
	// when none does, and goroutineErr the error of the goroutine the step
	// was stopped for (goroutines.go). late is OnLateFailure's.
	current      *vm.Instance
	goroutineErr error
	late         func(error)
	// reread is whether a package of the library was ever read again.
	reread atomic.Bool
	// generation counts the interpreters the engine has replaced.
	generation atomic.Int64

	// pending is the lines of a statement that isn't complete yet.
	pending []string
	// failed counts the statements REPL reported an error for, which
	// telesapr-cli eval exits on.
	failed int
}

// source is something evaluated: the script's file, "" for a console, and
// its text.
type source struct{ file, text string }

// prelude is evaluated before a console's first line, and before a
// script that isn't a whole program: doc is the document, and the
// names of package api need no prefix.
const prelude = `import . "` + apiPath + `"
import telesaprConsole "` + consolePath + `"
var doc = Current()
func help(x ...any) { telesaprConsole.Help(x...) }
`

// helpText is what help() prints.
const helpText = `doc is the sketch. Lengths are in mm, angles in degrees. What changes
it is grouped as the window's menus are: doc.File, doc.Edit, doc.Params,
doc.View, doc.Drawing, doc.Sketch, doc.Constrain, doc.Features,
doc.Assembly and doc.Analyze.

Look around
    doc.Groups()  doc.Active()  doc.Group("extrude")  doc.Edit.Selection()
    g.Requests()  g.Entities()  g.Constraints()  g.Solved()  g.Dof()
    e.Kind()  e.Pos()  e.Start()  e.End()  e.Center()  e.Length()  e.Radius()
Draw, in the active group and workplane: s := doc.Sketch
    s.Point(p)  s.Line(a, b)  s.Circle(c, r)  s.Arc(c, start, end)
    s.Rect(a, b)  s.Polyline(closed, p...)  s.Cubic(p0, p1, p2, p3)
    s.Text(text, "", at, height)  s.Image(path, at, height)
    s.TangentArc(corner, radius, trim)  s.Split(a, b, near)
    V(x, y, z) is a point; s.UV(u, v) one in the active workplane
Constrain: c := doc.Constrain
    c.Coincident(p, q)  c.Distance(a, b, mm)  c.Length(line, mm)
    c.Diameter(circle, mm)  c.Radius(circle, mm)  c.Angle(a, b, degrees)
    c.Horizontal(l)  c.Vertical(l)  c.Parallel(a, b)  c.Perpendicular(a, b)
    c.Equal(a, b)  c.Tangent(a, b)  c.On(p, e)  c.Midpoint(p, l)
    c.Symmetric(p, q, about)  c.Lock(p); a constraint k: k.Set(v)  k.Delete()
Make solids, each a new group: f := doc.Features
    f.Extrude(depth, name)  f.Lathe(axis, name)  f.Revolve(axis, degrees, name)
    f.Helix(axis, degrees, length, name)
    f.Translate(n, V(dx, dy, dz), name)  f.Rotate(n, center, axis, degrees, name)
    f.SketchIn(doc.Workplane("XY"), name)  f.Sketch3D(name)  g.SetCombine(Difference)
    g.Analyze().Volume()  g.Analyze().Bounds()  g.Analyze().Check() says whether
    the solid is sound; g.AsFillet(), g.AsExtrude() and the like are what only
    one kind of group has
Files
    doc.File.Save("part.tlspr")  doc.File.Export("part.stl")  .step .svg .dxf .pdf .png
    doc.Edit.Undo()  doc.Edit.Redo()

A package of your own is imported by its path in the script library
folder (the configuration screen's; telesapr-cli --lib): import "gears"
reads <library>/gears.

help(x) says what a value is and what it can do: help(doc), help(doc.Sketch).
help("name") says what a package, a type, a function or a method is:
help("api"), help("Group"), help("Features.Extrude"), help("strings.ToUpper").
help("Features > Fillet Edges") says what a script calls for an entry of a menu.
help("examples") lists the example scripts; help("example bolt") shows one.

The packages fmt, math, strings, os and others of Go are there without an
import. The whole of it is package github.com/telesapr/telesapr/pkg/script/api.
`

// New makes an interpreter for a console or for a script given as
// statements. The packages of Go a script is likely to use, as fmt and
// math, need no import (importUsed).
func New(opts Options) (*Engine, error) {
	return newEngine(opts, false)
}

func newEngine(opts Options, program bool) (*Engine, error) {
	if opts.Host == nil {
		return nil, errors.New("script: no host")
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Args == nil {
		opts.Args = []string{"script"}
	}
	e := &Engine{opts: opts, program: program}
	e.doc = e.newDoc()
	if err := e.newInterpreter(); err != nil {
		return nil, err
	}
	return e, nil
}

// maxMemory is about how much a script may hold, in large pieces or small.
// What the kernel makes for it isn't counted: the interpreter tells the two
// apart by the calls that allocated them (yaegi's vm/memsmall.go).
const maxMemory = 2 << 30

// newInterpreter makes the engine's interpreter, with what it can
// import and, but for a program, the prelude.
func (e *Engine) newInterpreter() error {
	if err := symbols.Register(); err != nil {
		return fmt.Errorf("script: %w", err)
	}
	// Only once a script reads its input: a console's is what is typed,
	// which the console reads itself.
	stdin := func() any {
		in, err := inputFile(e.opts.Stdin)
		if err != nil {
			panic(fmt.Errorf("os.Stdin: %w", err))
		}
		return &in
	}
	var err error
	// The interpreter has an environment of its own, which a script
	// changes without changing the program's. One whose files are
	// guarded gets none: it may hold secrets.
	env := os.Environ()
	if e.opts.Files != nil {
		env = []string{}
	}
	args := append([]string{}, e.opts.Args...)
	var tick func()
	if rh, ok := e.opts.Host.(runningHost); ok {
		tick = rh.ScriptRuns
	}
	e.s, err = vm.NewSession(vm.Options{
		Stdout: e.opts.Stdout,
		Stderr: e.opts.Stderr,
		Env:    env,
		Vars:   map[string]any{"os.Args": &args, "os.Stdin": stdin},
		// Cancel, and a panic for what else would end the program, as a
		// lock unlocked twice.
		Cancel:       true,
		PanicOnFatal: true,
		Tick:         tick,
		MaxMemory:    maxMemory,
		// A console has variables that nothing uses yet, and a script
		// is no worse for one.
		IgnoreSoftErrors:  true,
		IgnoreUnusedExprs: true,
		Overrides:         e.overrides(),
		Refuse:            e.refuse,
		OnFault:           e.goroutineFailed,
		Library:           e.libraryFiles,
		LibraryReread:     e.libraryReread,
	})
	if err != nil {
		return fmt.Errorf("script: %w", err)
	}
	e.sources = make(map[string]source)
	if e.program {
		return nil
	}
	if _, err := e.s.EvalNamed(context.Background(), "prelude", prelude); err != nil {
		return fmt.Errorf("script: prelude: %w", err)
	}
	return nil
}

// inputFile is what a script reads as os.Stdin, which is a file in Go: r
// if it is one, or else a pipe that r is written to, and nothing for no r
// or where there are no pipes, as in a browser.
func inputFile(r io.Reader) (*os.File, error) {
	if f, ok := r.(*os.File); ok {
		return f, nil
	}
	if r == nil {
		return os.Open(os.DevNull)
	}
	in, out, err := os.Pipe()
	if err != nil {
		return os.Open(os.DevNull)
	}
	// It ends with what it reads, or once the script's end is collected.
	go func() {
		_, _ = io.Copy(out, r)
		_ = out.Close()
	}()
	return in, nil
}

// Generation counts how many times the engine has started a new
// interpreter after a cancelled step, which loses every name defined
// before it: a caller that sees it change knows its variables are gone.
func (e *Engine) Generation() int { return int(e.generation.Load()) }

// restart replaces the interpreter after a cancelled step, as New
// made it: what the console had defined is gone with the old one, and
// what goroutines its scripts left are stopped.
func (e *Engine) restart() error {
	e.generation.Add(1)
	e.s.Close()
	e.pending = nil
	return e.newInterpreter()
}

// overrides is what the interpreter has in place of what the packages a
// script imports have, by the import path and the name: package api's
// Current, Open and New bound to this engine, and what the guard on the
// script's files checks.
func (e *Engine) overrides() map[string]any {
	// What an interpreter that was replaced left running keeps its own.
	doc := e.Doc()
	over := map[string]any{
		"os.Exit":             func(code int) { panic(symbols.Exit(code)) },
		consolePath + ".Help": e.help,
		apiPath + ".Current":  func() *api.Doc { return doc },
		apiPath + ".Commands": func() []string { return e.opts.Host.Commands() },
	}
	if e.opts.Open != nil {
		over[apiPath+".Open"] = func(path string) (*api.Doc, error) {
			h, err := e.opts.Open(path)
			if err != nil {
				return nil, err
			}
			return api.NewDoc(h), nil
		}
	}
	if e.opts.New != nil {
		over[apiPath+".New"] = func() *api.Doc { return api.NewDoc(e.opts.New()) }
	}
	maps.Copy(over, e.guards())
	return over
}

// newDoc is a document for an interpreter's scripts.
func (e *Engine) newDoc() *api.Doc {
	return api.NewDoc(e.guard(e.opts.Host))
}

// Doc is the document scripts run on.
func (e *Engine) Doc() *api.Doc {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.doc
}

// Host is the program around the document scripts run on, as the
// engine was given it: a guarded script's document doesn't hand it out
// (api.Doc.Host), the program that runs the engine may.
func (e *Engine) Host() api.Host { return e.opts.Host }

// notices is where a console is told what it did by itself.
func (e *Engine) notices() io.Writer {
	if e.opts.Notices != nil {
		return e.opts.Notices
	}
	return e.opts.Stderr
}

// Files is the guard on the files scripts may use, or nil when they may
// use any: what the program does for them outside a script, as listing a
// folder, keeps to it too.
func (e *Engine) Files() *Files { return e.opts.Files }

// Running reports whether a script is running.
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Cancel stops the script that is running, at its next statement. The
// next step starts a new interpreter, since the stopped one has no way
// of saying when it is done: what a console had defined is gone.
func (e *Engine) Cancel() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancel != nil {
		e.cancel()
	}
}

// ErrBusy is the error of running a script while another runs.
var ErrBusy = errors.New("a script is running")

// step runs fn as one step: one undo step, shown when it is done.
func (e *Engine) step(ctx context.Context, fn func(ctx context.Context) error) error {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return ErrBusy
	}
	stale := e.stale
	e.stale = false
	ctx, cancel := context.WithCancel(ctx)
	e.running, e.cancel = true, cancel
	e.goroutineErr = nil
	e.mu.Unlock()
	stopped := false
	defer func() {
		e.mu.Lock()
		e.running, e.cancel, e.current = false, nil, nil
		// A call the script is in may run on after a cancellation.
		if stopped {
			e.stale = true
			e.doc = e.newDoc()
		}
		e.mu.Unlock()
		cancel()
	}()
	if stale {
		if err := e.restart(); err != nil {
			return err
		}
	}

	host := e.opts.Host
	if eh, ok := host.(evalHost); ok {
		host.Run(eh.BeginEval)
		defer host.Run(eh.EndEval)
	}
	inst := e.s.NewInstance()
	e.mu.Lock()
	e.current = inst
	e.mu.Unlock()
	err := fn(inst.Context(ctx))
	if eh, ok := host.(endedHost); ok {
		eh.ScriptEnded()
	}
	// A cancellation from here on is of a script that is over, and takes
	// nothing from it.
	if stopped = ctx.Err() != nil; stopped {
		inst.Close()
	}
	if stopped && err == nil {
		// It was stopped as its last statement ended: whoever stopped it
		// was told so.
		err = ctx.Err()
	}
	if gerr := e.endStep(); gerr != nil {
		// What the script came to when it was stopped for it says less.
		err = gerr
	}
	return err
}

// stopGrace is how long a script that is stopped is waited for: what
// takes longer is a call that can't be stopped, as a long regeneration.
const stopGrace = 50 * time.Millisecond

// eval runs source, from the file given or a console, and returns the
// values of its last statement if that is an expression. It returns
// soon after ctx is done, though a call that source is in runs on.
func (e *Engine) eval(ctx context.Context, file, src string) ([]*vm.Object, error) {
	name := "#" + strconv.Itoa(len(e.sources)+1)
	e.mu.Lock()
	e.sources[name] = source{file: file, text: src}
	e.mu.Unlock()
	s := e.s
	if !e.program {
		if err := e.importUsed(ctx, src); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
	}
	type result struct {
		values []*vm.Object
		err    error
	}
	done := make(chan result, 1)
	go func() {
		values, err := s.EvalNamed(ctx, name, src)
		done <- result{values, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-ctx.Done():
		select {
		case r = <-done:
		case <-time.After(stopGrace):
			return nil, ctx.Err()
		}
	}
	if r.err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return r.values, e.locate(r.err, name)
}

// Eval runs source: statements, declarations or an expression, whose
// value it returns.
func (e *Engine) Eval(ctx context.Context, src string) (v reflect.Value, err error) {
	err = e.step(ctx, func(ctx context.Context) error {
		values, err := e.eval(ctx, "", src)
		if err == nil && len(values) > 0 {
			var x any
			x, err = values[0].Interface()
			v = reflect.ValueOf(x)
		}
		return err
	})
	return v, err
}
