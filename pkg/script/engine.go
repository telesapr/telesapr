// Package script runs Go scripts on a sketch with the yaegi
// interpreter: a line at a time for a console, or a file. What a
// script sees of the sketch is package api; this package is the
// interpreter around it.
package script

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"log"
	"maps"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/traefik/yaegi/interp"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// apiPath is the import path of the package scripts use.
const apiPath = "github.com/telesapr/telesapr/pkg/script/api"

// showPath is the import path of a package that only the consoles of
// this package use.
const showPath = "github.com/telesapr/telesapr/pkg/script/console"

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
	i   *interp.Interpreter
	// library is what i has of the script library.
	library *library

	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
	// stale is set when a step was cancelled: the interpreter's
	// goroutine runs on until the statement it is in ends, and there is
	// no waiting for it, so the next step starts a new interpreter.
	stale bool
	// current is the step that runs, from 1, 0 when none does: what a
	// goroutine of a script is told apart by from those of others. steps
	// is the last one's, and goroutineErr the error of the goroutine the
	// step was stopped for (goroutines.go). own is the id of the goroutine
	// the step runs on, 0 while it isn't known.
	current, steps int
	goroutineErr   error
	own            int64
	// goroutines are the steps of the scripts' goroutines that run, by
	// their ids, and late is OnLateFailure's.
	goroutines map[int64]int
	late       func(error)
	// generation counts the interpreters the engine has replaced.
	generation atomic.Int64

	// pending is the lines of a statement that isn't complete yet.
	pending []string
	// failed counts the statements REPL reported an error for, which
	// telesapr-cli eval exits on.
	failed int

	// told guards what the interpreter's goroutine tells the engine:
	// where a panic was, and the values of a console's expression. A
	// cancelled evaluation may still be telling after its interpreter
	// was replaced, so values carry the interpreter they come from.
	told sync.Mutex
	// panicAt is where the interpreter said the last panic was.
	panicAt struct{ line, col int }
	// frames are where each function of a placed program running now
	// is (placeStatements), innermost last; left is where the one left
	// last was, and failedAt where that was when the interpreter first
	// wrote of a panic, if it has (statement_place.go).
	frames     []place
	left       place
	failedAt   place
	failedSeen bool
	// values are what the last expression of a console gave, from the
	// interpreter of generation gen.
	values []any
	gen    uint64
	// ran is whether the last source evaluated got to run, rather than
	// failing before.
	ran bool
	// origin is where the source being evaluated comes from.
	origin origin
	// goStatements counts the go statements guarded.
	goStatements goCount
}

// prelude is evaluated before a console's first line, and before a
// script that isn't a whole program: doc is the document, and the
// names of package api need no prefix.
const prelude = `import . "` + apiPath + `"
import telesaprConsole "` + showPath + `"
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
// statements. It imports the packages a script is likely to use, so
// that fmt.Println and math.Pi work without an import.
func New(opts Options) (*Engine, error) {
	e, err := newEngine(opts)
	if err != nil {
		return nil, err
	}
	e.i.ImportUsed()
	if _, err := e.i.Eval(prelude); err != nil {
		return nil, fmt.Errorf("script: prelude: %w", err)
	}
	return e, nil
}

func newEngine(opts Options) (*Engine, error) {
	if opts.Host == nil {
		return nil, errors.New("script: no host")
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Stdin == nil {
		opts.Stdin = strings.NewReader("")
	}
	if opts.Args == nil {
		opts.Args = []string{"script"}
	}
	e := &Engine{opts: opts}
	e.doc = e.newDoc()
	if err := e.newInterpreter(); err != nil {
		return nil, err
	}
	return e, nil
}

// newInterpreter makes the engine's interpreter, with what it can
// import.
func (e *Engine) newInterpreter() error {
	e.told.Lock()
	e.gen++
	gen := e.gen
	e.told.Unlock()
	// The interpreter has an environment of its own, which a script
	// changes without changing the program's. One whose files are
	// guarded gets none: it may hold secrets.
	env := os.Environ()
	if e.opts.Files != nil {
		env = nil
	}
	library := newLibrary(e)
	// A goroutine of an earlier script may ask for it (oldValue).
	e.mu.Lock()
	e.library = library
	e.mu.Unlock()
	e.i = interp.New(interp.Options{
		Stdin:  e.opts.Stdin,
		Stdout: e.opts.Stdout,
		Stderr: &panicFilter{e: e, library: e.library.fs, w: e.opts.Stderr},
		Args:   e.opts.Args,
		Env:    env,
		// Packages that aren't the program's come from the library.
		GoPath:               libraryRoot,
		SourcecodeFilesystem: e.library.fs,
		BuildTags:            []string{scriptTag},
	})
	if err := e.i.Use(e.exports(gen)); err != nil {
		return fmt.Errorf("script: %w", err)
	}
	return nil
}

// Generation counts how many times the engine has started a new
// interpreter after a cancelled step, which loses every name defined
// before it: a caller that sees it change knows its variables are gone.
func (e *Engine) Generation() int { return int(e.generation.Load()) }

// restart replaces the interpreter after a cancelled step, as New
// made it: what the console had defined is gone with the old one.
func (e *Engine) restart() error {
	e.generation.Add(1)
	if err := e.newInterpreter(); err != nil {
		return err
	}
	e.i.ImportUsed()
	if _, err := e.i.Eval(prelude); err != nil {
		return fmt.Errorf("script: prelude: %w", err)
	}
	e.pending = nil
	return nil
}

// exports is what the interpreter can import: the generated tables,
// with package api's Current, Open and New bound to this engine, and
// the console's Show to the interpreter of generation gen.
func (e *Engine) exports(gen uint64) interp.Exports {
	exports := make(interp.Exports, len(symbols.Symbols))
	for path, pkg := range symbols.Symbols {
		exports[path] = typedFloats(pkg)
	}
	key := apiPath + "/api"
	pkg := make(map[string]reflect.Value, len(symbols.Symbols[key]))
	maps.Copy(pkg, exports[key])
	// What an interpreter that was replaced left running keeps its own.
	doc := e.Doc()
	pkg["Current"] = reflect.ValueOf(func() *api.Doc { return doc })
	pkg["Commands"] = reflect.ValueOf(func() []string {
		if e.opts.Host == nil {
			return nil
		}
		return e.opts.Host.Commands()
	})
	if e.opts.Open != nil {
		pkg["Open"] = reflect.ValueOf(func(path string) (*api.Doc, error) {
			h, err := e.opts.Open(path)
			if err != nil {
				return nil, err
			}
			return api.NewDoc(h), nil
		})
	}
	if e.opts.New != nil {
		pkg["New"] = reflect.ValueOf(func() *api.Doc { return api.NewDoc(e.opts.New()) })
	}
	exports[key] = pkg

	// The interpreter gives a script its own fmt.Print, but os.Stdout
	// and the others only if they are files; here they are whatever
	// the script's output is, a console's window for one.
	std := make(map[string]reflect.Value, len(symbols.Symbols["os/os"]))
	maps.Copy(std, symbols.Symbols["os/os"])
	stdin, stdout, stderr := e.opts.Stdin, e.opts.Stdout, e.opts.Stderr
	if _, ok := stdin.(*os.File); !ok {
		std["Stdin"] = reflect.ValueOf(&stdin).Elem()
	}
	if _, ok := stdout.(*os.File); !ok {
		std["Stdout"] = reflect.ValueOf(&stdout).Elem()
	}
	if _, ok := stderr.(*os.File); !ok {
		std["Stderr"] = reflect.ValueOf(&stderr).Elem()
	}
	exports["os/os"] = std
	e.guardExports(exports)
	e.goroutineExports(exports)

	// What a console wraps an expression in to get all of its values.
	exports[showPath+"/console"] = map[string]reflect.Value{
		"Show": reflect.ValueOf(func(values ...any) { e.setValues(gen, values) }),
		"Take": reflect.ValueOf(func(i int) any { return e.shownValues()[i] }),
		"Help": reflect.ValueOf(e.help),
		// What a program's functions say of where they are, for the
		// place of a panic (statement_place.go).
		"Enter": reflect.ValueOf(e.enterFrame),
		"At":    reflect.ValueOf(e.atStatement),
		"Leave": reflect.ValueOf(e.leaveFrame),
		// What a script's goroutines are started with (goroutines.go).
		"Step": reflect.ValueOf(e.currentStep),
		"Run":  reflect.ValueOf(e.runGoroutine),
	}
	return exports
}

// typedFloats returns a package's symbols with its untyped float
// constants, such as math.Pi, made float64 values. The interpreter
// gives such a constant the type "untyped float64", which it won't mix
// with a literal: 2.0 * math.Pi fails to compile. As float64 it mixes
// with literals; the interpreter still takes it in a const declaration
// and in float32(math.Pi), but no longer in var r float32 = math.Pi.
func typedFloats(pkg map[string]reflect.Value) map[string]reflect.Value {
	var out map[string]reflect.Value
	for name, v := range pkg {
		c, ok := reflect.TypeAssert[constant.Value](v)
		if !ok || c.Kind() != constant.Float {
			continue
		}
		if out == nil {
			out = make(map[string]reflect.Value, len(pkg))
			maps.Copy(out, pkg)
		}
		f, _ := constant.Float64Val(c)
		out[name] = reflect.ValueOf(f)
	}
	if out == nil {
		return pkg
	}
	return out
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

// setValues keeps the values a console's expression gave, when they
// come from the current interpreter, gen.
func (e *Engine) setValues(gen uint64, values []any) {
	e.told.Lock()
	defer e.told.Unlock()
	if gen == e.gen {
		e.values = values
	}
}

// shownValues is what the last expression gave.
func (e *Engine) shownValues() []any {
	e.told.Lock()
	defer e.told.Unlock()
	return e.values
}

// clearTold forgets what the interpreter told, before an evaluation
// whose values are shown.
func (e *Engine) clearTold() {
	e.told.Lock()
	defer e.told.Unlock()
	e.values = nil
	e.panicAt.line = 0
}

// clearPanic forgets where the last panic was, before an evaluation.
func (e *Engine) clearPanic() {
	e.told.Lock()
	defer e.told.Unlock()
	e.panicAt.line = 0
	e.frames, e.left, e.failedAt, e.failedSeen = nil, place{}, place{}, false
}

// failedStatement is where the statement a placed program panicked in
// starts, or line 0 if that isn't known.
func (e *Engine) failedStatement() place {
	e.told.Lock()
	defer e.told.Unlock()
	return e.failedAt
}

// panicPlace is where the interpreter said the last panic was, or
// line 0 for none.
func (e *Engine) panicPlace() (line, col int) {
	e.told.Lock()
	defer e.told.Unlock()
	return e.panicAt.line, e.panicAt.col
}

// step runs fn as one step: one undo step, shown when it is done.
func (e *Engine) step(ctx context.Context, fn func(ctx context.Context) (reflect.Value, error)) (reflect.Value, error) {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return reflect.Value{}, ErrBusy
	}
	stale := e.stale
	e.stale = false
	ctx, cancel := context.WithCancel(ctx)
	e.running, e.cancel = true, cancel
	e.steps++
	e.current, e.own, e.goroutineErr = e.steps, 0, nil
	e.mu.Unlock()
	stopped := false
	defer func() {
		e.mu.Lock()
		e.running, e.cancel, e.current = false, nil, 0
		// The interpreter's goroutine may run on after a cancellation.
		if stopped {
			e.stale = true
			e.doc = e.newDoc()
		}
		e.mu.Unlock()
		cancel()
	}()
	if stale {
		if err := e.restart(); err != nil {
			return reflect.Value{}, err
		}
	}

	host := e.opts.Host
	if eh, ok := host.(evalHost); ok {
		host.Run(eh.BeginEval)
		defer host.Run(eh.EndEval)
	}
	v, err := fn(ctx)
	if eh, ok := host.(endedHost); ok {
		eh.ScriptEnded()
	}
	// A cancellation from here on is of a script that is over, and takes
	// nothing from it.
	if stopped = ctx.Err() != nil; stopped && err == nil {
		// It was stopped as its last statement ended: whoever stopped it
		// was told so.
		err = ctx.Err()
	}
	if gerr := e.endStep(); gerr != nil {
		// What the script came to when it was stopped for it says less.
		err = gerr
	}
	return v, err
}

// Eval runs source: statements, declarations or an expression, whose
// value it returns.
func (e *Engine) Eval(ctx context.Context, src string) (reflect.Value, error) {
	v, err := e.step(ctx, func(ctx context.Context) (reflect.Value, error) {
		e.origin = origin{src: src}
		if err := e.refreshLibrary(ctx, src); err != nil {
			return reflect.Value{}, err
		}
		return e.eval(ctx, src)
	})
	return v, quote(atStatement(err), src)
}

// atStatement gives a compile fault of the interpreter's whose place
// isn't known the start of the statement, as named does for a script's.
func atStatement(err error) error {
	if serr, ok := errors.AsType[*Error](err); ok && serr.Line == 0 && errors.Is(serr.Err, errCompileFault) {
		serr.Line, serr.Col = 1, 1
	}
	return err
}

// eval runs source in the interpreter, with the packages it imports
// from the library as they were read last, and says where an error is.
func (e *Engine) eval(ctx context.Context, src string) (reflect.Value, error) {
	text, inserts := rewriteImports(src, e.library.currentVersion)
	v, err := e.evalText(ctx, text)
	if err == nil {
		e.library.imported(src)
	}
	return v, unkey(err, src, inserts)
}

// evalText is eval of source that is run as it is.
func (e *Engine) evalText(ctx context.Context, src string) (reflect.Value, error) {
	e.clearPanic()
	keys := keyElements(src)
	zeroed, zeros := zeroNamedResults(keys.src)
	text, gos := e.goStatements.guardGoroutines(zeroed, func(line, col int) *Error {
		line, col = unplace(keys.src, zeros, line, col)
		return e.origin.place(unplace(src, keys.inserts, line, col))
	})
	// The interpreter logs some of what it can't compile, besides
	// returning the error.
	logged := log.Writer()
	log.SetOutput(io.Discard)
	if literalFirst(text) {
		text = notDeclared + text
	}
	v, err := e.i.EvalWithContext(ctx, text)
	log.SetOutput(logged)
	// The interpreter says where a panic of the script was; one without
	// a place is its own, from before the script ran.
	var p interp.Panic
	line, _ := e.panicPlace()
	e.ran = err == nil || ctx.Err() != nil || (errors.As(err, &p) && line != 0)
	// What was put in last is taken out first.
	return v, unkey(unkey(unkey(e.locate(err, src), zeroed, gos), keys.src, zeros), src, keys.inserts)
}

// unkey counts the place the interpreter gave an error in source that
// keyElements put keys into, or zeroNamedResults or guardGoroutines put
// statements into, from the source as it was.
func unkey(err error, src string, inserts []insert) error {
	serr, ok := errors.AsType[*Error](err)
	if !ok || serr.Line < 1 || len(inserts) == 0 || errors.Is(serr.Err, errCompileFault) {
		return err
	}
	serr.Line, serr.Col = unplace(src, inserts, serr.Line, serr.Col)
	return err
}

// definition is a statement that defines variables from one
// expression: "a, b := f()" or "var a = f()", with a type or not.
type definition struct {
	names []string
	typ   string
	value string
	// call is whether the value is one call, which may have several
	// values.
	call bool
	// line and col are where the expression starts in the statement,
	// from 1.
	line, col int
}

// parseDefinition reads src as a definition, if it is one.
func parseDefinition(src string) (d definition, ok bool) {
	const prefix = "package p\nfunc _() {\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", prefix+src+"\n}", 0)
	if err != nil {
		return d, false
	}
	body := f.Decls[0].(*ast.FuncDecl).Body.List
	if len(body) != 1 {
		return d, false
	}
	text := func(n ast.Node) string {
		return src[fset.Position(n.Pos()).Offset-len(prefix) : fset.Position(n.End()).Offset-len(prefix)]
	}
	// values is the text of the expressions, one or one to a name, as
	// "a, b := s[0], s[1]" has.
	values := func(xs []ast.Expr) string {
		return src[fset.Position(xs[0].Pos()).Offset-len(prefix) : fset.Position(xs[len(xs)-1].End()).Offset-len(prefix)]
	}
	var lhs []ast.Expr
	switch stmt := body[0].(type) {
	case *ast.AssignStmt:
		if stmt.Tok != token.DEFINE || (len(stmt.Rhs) != 1 && len(stmt.Rhs) != len(stmt.Lhs)) {
			return d, false
		}
		lhs = stmt.Lhs
		d.value = values(stmt.Rhs)
		_, d.call = stmt.Rhs[0].(*ast.CallExpr)
		d.call = d.call && len(stmt.Rhs) == 1
	case *ast.DeclStmt:
		decl, isGen := stmt.Decl.(*ast.GenDecl)
		if !isGen || decl.Tok != token.VAR || len(decl.Specs) != 1 {
			return d, false
		}
		spec := decl.Specs[0].(*ast.ValueSpec)
		if len(spec.Values) != 1 && (len(spec.Values) != len(spec.Names) || spec.Type != nil) {
			return d, false
		}
		for _, name := range spec.Names {
			lhs = append(lhs, name)
		}
		if spec.Type != nil {
			d.typ = text(spec.Type)
		}
		d.value = values(spec.Values)
		_, d.call = spec.Values[0].(*ast.CallExpr)
		d.call = d.call && len(spec.Values) == 1
	default:
		return d, false
	}
	at := strings.LastIndex(src, d.value)
	d.line = 1 + strings.Count(src[:at], "\n")
	d.col = at - strings.LastIndex(src[:at], "\n")
	for _, x := range lhs {
		name, isIdent := x.(*ast.Ident)
		if !isIdent {
			return d, false
		}
		d.names = append(d.names, name.Name)
	}
	return d, true
}

// typeName spells a type as a script does, if a script can: its named
// types must be ones a script can import.
func typeName(t reflect.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	if t == reflect.TypeFor[WaitGroup]() {
		return "sync.WaitGroup", true
	}
	if t.Name() != "" {
		if t.PkgPath() == "" {
			return t.Name(), true
		}
		pkg := path.Base(t.PkgPath())
		if _, known := symbols.Symbols[t.PkgPath()+"/"+pkg][t.Name()]; !known {
			return "", false
		}
		return pkg + "." + t.Name(), true
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Pointer, reflect.Array:
		elem, ok := typeName(t.Elem())
		switch t.Kind() {
		case reflect.Slice:
			return "[]" + elem, ok
		case reflect.Pointer:
			return "*" + elem, ok
		}
		return fmt.Sprintf("[%d]%s", t.Len(), elem), ok
	case reflect.Map:
		key, ok1 := typeName(t.Key())
		elem, ok2 := typeName(t.Elem())
		return "map[" + key + "]" + elem, ok1 && ok2
	}
	return "", false
}

// run runs a statement or a declaration. The interpreter works out
// the type of a variable defined outside a function before it runs
// anything, and can't for some values of this program's types, such as
// "g := doc.Groups()[0]"; such a definition is then made from the
// value itself: the expression is evaluated, the variable declared
// with the type the value has, and the value assigned.
func (e *Engine) run(ctx context.Context, src string) error {
	if inBlocks(src) {
		return e.inFunc(ctx, src)
	}
	if d, ok := parseDefinition(src); ok && d.call {
		if err := e.tooMany(d); err != nil {
			return err
		}
	}
	_, err := e.eval(ctx, src)
	if err == nil || e.ran || Incomplete(err, src) {
		return err
	}
	if ctx.Err() != nil {
		// Stopped before it ran: the error is the stop's, not a sign
		// that src is several statements to run one at a time, which
		// would run a lone "}" of it.
		return ctx.Err()
	}
	if parts, ok := split(src, err); ok {
		for _, p := range parts {
			back := e.within(p.line-1, p.col-1)
			err := e.run(ctx, p.src)
			back()
			if err != nil {
				return p.place(err)
			}
		}
		return nil
	}
	d, ok := parseDefinition(src)
	if !ok {
		return err
	}
	if d.typ != "" {
		// "var a T = x" is "var a T" and "a = x".
		if len(d.names) != 1 {
			return err
		}
		if _, derr := e.eval(ctx, "var "+d.names[0]+" "+d.typ); derr != nil {
			return err
		}
		set := d.names[0] + " = "
		back := e.within(d.line-1, d.col-1-len(set))
		_, derr := e.eval(ctx, set+d.value)
		back()
		return derr
	}

	e.clearTold()
	const wrapper = "telesaprConsole.Show("
	back := e.within(d.line-1, d.col-1-len(wrapper))
	_, derr := e.eval(ctx, wrapper+d.value+")")
	back()
	if derr != nil {
		// What is wrong with the expression says more than that the
		// definition couldn't be made; its place is counted from the
		// statement's start.
		var serr *Error
		if errors.As(derr, &serr) && serr.Line > 0 {
			if serr.Line == 1 {
				// A place in the wrapper is the expression's start.
				serr.Col = max(serr.Col-len(wrapper), 1) + d.col - 1
			}
			serr.Line += d.line - 1
		}
		internal := strings.Contains(derr.Error(), "definition loop") || strings.Contains(derr.Error(), "CFG post-order panic")
		if e.ran || !internal {
			return derr
		}
		return err
	}
	values := e.shownValues()
	if len(values) != len(d.names) {
		return fmt.Errorf("assignment mismatch: %d variables but %d values", len(d.names), len(values))
	}
	for i, name := range d.names {
		if name == "_" {
			continue
		}
		typ, ok := typeName(reflect.TypeOf(values[i]))
		if !ok {
			return fmt.Errorf("can't tell the type of %s from its value; declare it first: var %s T", name, name)
		}
		e.setValues(e.gen, values)
		if _, derr := e.eval(ctx, "var "+name+" "+typ); derr != nil {
			return derr
		}
		if _, derr := e.eval(ctx, fmt.Sprintf("%s = telesaprConsole.Take(%d).(%s)", name, i, typ)); derr != nil {
			return derr
		}
	}
	return nil
}

// tooMany says when a definition from one call has fewer names than
// the call has values. The interpreter would quietly take the first
// values, as in "x := g.Analyze().Bounds()", which Go refuses. A function that
// is never called is compiled, to see whether the call gives one value
// more than there are names; nothing is run.
func (e *Engine) tooMany(d definition) error {
	blanks := strings.Repeat("_, ", len(d.names)) + "_"
	logged := log.Writer()
	log.SetOutput(io.Discard)
	_, err := e.i.Eval(keyElements("_ = func() { " + blanks + " = " + d.value + " }").src)
	log.SetOutput(logged)
	if err != nil {
		return nil //nolint:nilerr // the probe failing means the count fits, which is no error
	}
	return &Error{Line: d.line, Col: d.col, Err: fmt.Errorf(
		"assignment mismatch: %d variable(s) but %s has more values; name each, as in \"lo, hi := g.Analyze().Bounds()\"",
		len(d.names), d.value)}
}

// parseBody parses src as the statements of a function's body. at
// gives the offset in src of a position of the result.
func parseBody(src string) (body []ast.Stmt, at func(token.Pos) int, ok bool) {
	const prefix = "package p\nfunc _() {\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", prefix+src+"\n}", 0)
	if err != nil {
		return nil, nil, false
	}
	at = func(p token.Pos) int { return fset.Position(p).Offset - len(prefix) }
	return f.Decls[0].(*ast.FuncDecl).Body.List, at, true
}

// inBlocks reports whether src is statements that only have blocks of
// their own, such as loops and ifs, and define nothing outside them.
func inBlocks(src string) bool {
	body, _, ok := parseBody(src)
	if !ok || len(body) == 0 {
		return false
	}
	for _, s := range body {
		if l, ok := s.(*ast.LabeledStmt); ok {
			s = l.Stmt
		}
		switch s.(type) {
		case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
			*ast.TypeSwitchStmt, *ast.SelectStmt:
		default:
			return false
		}
	}
	return true
}

// inFunc runs statements that only have blocks of their own in a
// function. Run where the interpreter runs a console's statements, a
// name defined in such a block is the variable of that name defined
// before, and it panics when the types differ: "p := 1.5" and then
// "for ... { p := "x" }" sets the first p. In a function the block's p
// is a variable of its own, as in Go.
func (e *Engine) inFunc(ctx context.Context, src string) error {
	// The function's line is put before the source's first.
	was := e.origin
	e.origin.line--
	_, err := e.eval(ctx, "func() {\n"+src+"\n}()")
	e.origin = was
	var serr *Error
	if errors.As(err, &serr) && serr.Line > 0 {
		// The first line is the function's.
		if serr.Line--; serr.Line < 1 {
			serr.Line, serr.Col = 1, 1
		}
	}
	return err
}

// part is a statement of source of several.
type part struct {
	src string
	// line and col are where it starts in the source, from 1.
	line, col int
}

// place counts the place of an error of the part from the start of
// the source.
func (p part) place(err error) error {
	var serr *Error
	if errors.As(err, &serr) && serr.Line > 0 {
		if serr.Line == 1 {
			serr.Col += p.col - 1
		}
		serr.Line += p.line - 1
	}
	return err
}

// split divides source that failed with err into its statements, when
// the interpreter took it for declarations because it starts with one,
// as "const n = 3; fmt.Println(n)" does: the interpreter wants only
// declarations after a first one.
func split(src string, err error) ([]part, bool) {
	if err == nil || !strings.Contains(err.Error(), "expected declaration") {
		return nil, false
	}
	body, at, ok := parseBody(src)
	if !ok || len(body) < 2 {
		return nil, false
	}
	parts := make([]part, len(body))
	for i, s := range body {
		start := at(s.Pos())
		parts[i] = part{
			src:  src[start:at(s.End())],
			line: 1 + strings.Count(src[:start], "\n"),
			col:  start - strings.LastIndex(src[:start], "\n"),
		}
	}
	return parts, true
}

// panicFilter takes the line the interpreter writes about a panic out
// of a script's errors, and keeps where it says the panic was.
type panicFilter struct {
	e *Engine
	// library names the packages of the library a panic was in; nil
	// leaves them as the interpreter wrote them.
	library *libraryFS
	w       io.Writer
}

// libraryPanic is the line the interpreter writes about each place in
// the library a panic passes.
var libraryPanic = regexp.MustCompile(`^src/\S+\.go:\d+:\d+: panic: [^\n]*\n?$`)

var panicLine = regexp.MustCompile(`^(?:_\d+\.go:)?(\d+):(\d+): panic: [^\n]*\n?$`)

func (f *panicFilter) Write(p []byte) (int, error) {
	if m := panicLine.FindSubmatch(p); m != nil {
		if f.e.besideStep() {
			return len(p), nil // Its error has a place of its own.
		}
		f.e.told.Lock()
		f.e.panicAt.line, _ = strconv.Atoi(string(m[1]))
		f.e.panicAt.col, _ = strconv.Atoi(string(m[2]))
		if !f.e.failedSeen {
			f.e.failedAt, f.e.failedSeen = f.e.left, true
		}
		f.e.told.Unlock()
		return len(p), nil
	}
	if f.library != nil && libraryPanic.Match(p) {
		if _, err := io.WriteString(f.w, f.library.plain(f.library.counted(string(p)))); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return f.w.Write(p)
}

// declPrefix and stmtsPrefix are what the interpreter puts before source
// that starts with a declaration and before any other.
const (
	declPrefix  = "package main;"
	stmtsPrefix = "package main; func main() {"
)

// notDeclared is put before source that starts with a function literal,
// so that the interpreter takes it for the statements it is.
const notDeclared = ";"

// literalFirst reports whether src is statements the first of which
// starts with a function literal, as "func() { ... }()". The interpreter
// takes a first "func" for a declaration, and when that doesn't parse
// keeps the source as the function main, which it runs again with each
// source after it.
func literalFirst(src string) bool {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	if _, tok, _ := s.Scan(); tok != token.FUNC {
		return false
	}
	// If neither parses, the error is to be that of the declaration.
	parses := func(prefix, suffix string) bool {
		_, err := parser.ParseFile(token.NewFileSet(), "", prefix+src+suffix, parser.DeclarationErrors)
		return err == nil
	}
	return !parses(declPrefix, "") && parses(stmtsPrefix, "\n}")
}

// wrapped is how many characters the interpreter puts before source
// that isn't a whole file, which its columns on the first line count.
func wrapped(src string) int {
	const decl, stmts = len(declPrefix), len(stmtsPrefix)
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	switch _, tok, _ := s.Scan(); tok {
	case token.PACKAGE:
		return 0
	case token.FUNC:
		if literalFirst(src) {
			return stmts + len(notDeclared)
		}
		return decl
	case token.CONST, token.IMPORT, token.TYPE, token.VAR:
		return decl
	}
	return stmts
}

// stripWrapper takes the n characters of a wrapper put before an
// expression off the column of err's place, if that is on the
// expression's first line. A place in the wrapper itself becomes the
// expression's start.
func stripWrapper(err error, n int) error {
	if serr, ok := errors.AsType[*Error](err); ok && serr.Line == 1 {
		serr.Col = max(serr.Col-n, 1)
	}
	return err
}

// Error is an error of a script, with where it is if that is known.
type Error struct {
	// File is the script's file, "" for a console.
	File string
	// Line and Col count from 1; Line is 0 if the place isn't known.
	Line, Col int
	// Source is the script's line at Line, trimmed and cut short if
	// long, or "" if it isn't known: the place alone leaves whoever
	// reads the error, a model over MCP as much as a person, to count
	// lines to find what failed.
	Source string
	Err    error
}

// Unwrap returns the error the script met.
func (e *Error) Unwrap() error { return e.Err }

// Error is the place, the message and, on a line of its own and
// indented, the source quoted.
func (e *Error) Error() string {
	var s string
	switch {
	case e.Line == 0 && e.File == "":
		s = e.Err.Error()
	case e.Line == 0:
		s = fmt.Sprintf("%s: %v", e.File, e.Err)
	case e.File == "":
		s = fmt.Sprintf("%d:%d: %v", e.Line, e.Col, e.Err)
	default:
		s = fmt.Sprintf("%s:%d:%d: %v", e.File, e.Line, e.Col, e.Err)
	}
	if e.Source != "" && e.Line > 0 {
		s += "\n    " + e.Source
	}
	return s
}

// maxSource is how many runes of a line an Error quotes.
const maxSource = 120

// quote gives an Error in err the line of src it points at, if it
// has none yet; Line must count from the start of src.
func quote(err error, src string) error {
	serr, ok := errors.AsType[*Error](err)
	if !ok || serr.Source != "" || serr.Line < 1 {
		return err
	}
	lines := strings.Split(src, "\n")
	if serr.Line > len(lines) {
		return err
	}
	line := strings.TrimSpace(lines[serr.Line-1])
	if r := []rune(line); len(r) > maxSource {
		line = string(r[:maxSource-1]) + "…"
	}
	serr.Source = line
	return err
}

var positioned = regexp.MustCompile(`^(\d+):(\d+): (.*)$`)

// severalValues is the interpreter's error for a call of several
// results passed beside other arguments; it names the call's type.
var severalValues = regexp.MustCompile(`^cannot use func\(.*?\) \((.+, .+)\) as type interface \{\}$`)

// locate makes what the interpreter returns for src an Error: a
// panic becomes what it carried, without the interpreter's own stack,
// and a place counts from the start of src.
func (e *Engine) locate(err error, src string) error {
	if err == nil || Incomplete(err, src) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	out := &Error{}
	var p interp.Panic
	var list scanner.ErrorList
	switch {
	case errors.As(err, &p):
		switch v := p.Value.(type) {
		case symbols.Exit:
			return Exit(v)
		default:
			out.Err = e.oldValue(panicError(v))
		}
		if compiling(p) {
			return compileFault(src, out.Err)
		}
		out.Line, out.Col = e.panicPlace()
	case errors.As(err, &list) && len(list) > 0:
		out.Line, out.Col, out.Err = list[0].Pos.Line, list[0].Pos.Column, errors.New(list[0].Msg)
	default:
		out.Err = err
		msg := e.library.fs.plain(e.library.fs.counted(consolePrefix.ReplaceAllString(err.Error(), "")))
		if m := positioned.FindStringSubmatch(msg); m != nil {
			out.Line, _ = strconv.Atoi(m[1])
			out.Col, _ = strconv.Atoi(m[2])
			out.Err = errors.New(m[3])
		}
		out.Err = e.importError(out.Err)
	}
	if out.Line == 1 {
		if out.Col -= wrapped(src); out.Col < 1 {
			out.Col = 1
		}
	}
	if out.Err.Error() == "constant definition loop" {
		// What the interpreter says of a name it doesn't know in a
		// definition.
		out.Err = errors.New("constant definition loop, or a name that isn't defined")
	}
	if m := severalValues.FindStringSubmatch(out.Err.Error()); m != nil {
		// As fmt.Println("box", g.Analyze().Bounds()).
		out.Err = fmt.Errorf("a call that gives several values (%s) can't stand beside other arguments; name them first, as lo, hi := g.Analyze().Bounds()", m[1])
	}
	return out
}

// Incomplete reports whether err says that src ended in the middle of
// something: there is more to come.
func Incomplete(err error, src string) bool {
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return false
	}
	msg := list[0].Msg
	return strings.HasSuffix(msg, "found 'EOF'") || msg == "raw string literal not terminated" ||
		msg == "comment not terminated" ||
		(strings.HasPrefix(msg, "expected operand, found '}'") && !strings.HasSuffix(strings.TrimSpace(src), "}")) ||
		endsEarly(src)
}

// endsEarly reports whether all that is wrong with src, read as
// statements or as declarations, is that it stops: every error is where
// the text ends. The interpreter's parser keeps the first error of a
// line, which for source that stops in a call or after "defer func() {"
// is not that the end came, but "missing ','" or that defer wants a call.
func endsEarly(src string) bool {
	for _, wrap := range [][2]string{{"package p\nfunc _() {\n", "\n}"}, {"package p\n", ""}} {
		text := wrap[0] + src + wrap[1]
		_, err := parser.ParseFile(token.NewFileSet(), "", text, parser.AllErrors|parser.SkipObjectResolution)
		var list scanner.ErrorList
		if !errors.As(err, &list) || len(list) == 0 {
			continue
		}
		if !slices.ContainsFunc(list, func(e *scanner.Error) bool { return e.Pos.Offset < len(text) }) {
			return true
		}
	}
	return false
}

// unfinished reports whether src stops in the middle of something, as
// far as can be told without running it.
func unfinished(src string) bool {
	_, err := parser.ParseExpr(src)
	return Incomplete(err, src)
}

// Unfinished reports whether text, fed after the lines the engine
// already has (Pending), would stop in the middle of a statement, as
// far as can be told without running it: a console then starts another
// line where Return was pressed, rather than entering what was typed.
func (e *Engine) Unfinished(text string) bool {
	src := strings.Join(append(slices.Clone(e.pending), text), "\n")
	return strings.TrimSpace(src) != "" && unfinished(src)
}

// Feed gives the engine the next line of a console. It runs what the
// lines so far make once that is complete; until then more is true
// and nothing ran. For an expression, shown is its value as a console
// shows it.
func (e *Engine) Feed(ctx context.Context, line string) (shown string, more bool, err error) {
	e.pending = append(e.pending, line)
	src := strings.Join(e.pending, "\n")
	if strings.TrimSpace(src) == "" {
		e.pending = nil
		return "", false, nil
	}
	if unfinished(src) {
		return "", true, nil
	}
	_, err = e.step(ctx, func(ctx context.Context) (reflect.Value, error) {
		e.origin = origin{src: src}
		if err = e.refreshLibrary(ctx, src); err == nil {
			shown, err = e.show(ctx, src)
		}
		return reflect.Value{}, err
	})
	if err != nil && ctx.Err() != nil {
		// Stopped: what the interpreter made of a statement cut short,
		// a syntax error as often as not, is not the script's error,
		// and the statement is gone.
		e.pending = nil
		return "", false, ctx.Err()
	}
	if Incomplete(err, src) {
		return "", true, nil
	}
	e.pending = nil
	if e.ofGoroutine(err) {
		return shown, false, err // Its go statement may be of an earlier line.
	}
	var serr *Error
	if errors.As(err, &serr) && !strings.Contains(src, "\n") {
		// Where on the one line it is says little, and the line is
		// the one just typed.
		err = serr.Err
	}
	return shown, false, quote(atStatement(err), src)
}

// show runs src, and if it is an expression returns its values as a
// console shows them.
func (e *Engine) show(ctx context.Context, src string) (string, error) {
	if !isShown(src) {
		return "", e.run(ctx, src)
	}
	// A call can have several values, of which the interpreter returns
	// one; passed on to a function, they are all there. That doesn't
	// compile for a call without a value, which is then just run.
	e.clearTold()
	const wrapper = "telesaprConsole.Show("
	keys := keyElements(wrapper + src + ")")
	// What zeroNamedResults and guardGoroutines put in, as eval puts it in.
	zeroed, zeros := zeroNamedResults(keys.src)
	text, gos := e.goStatements.guardGoroutines(zeroed, func(line, col int) *Error {
		line, col = unplace(wrapper+src, keys.inserts, line, col)
		if line == 1 {
			col = max(col-len(wrapper), 1)
		}
		return e.origin.place(line, col)
	})
	_, err := e.i.EvalWithContext(ctx, text)
	var p interp.Panic
	switch {
	case errors.As(err, &p) && compiling(p):
		// The interpreter failed on the wrapper: it is run as it is,
		// below, so that what it says counts from src.
	case err == nil:
		values := e.shownValues()
		parts := make([]string, len(values))
		for i, v := range values {
			parts[i] = Format(v)
		}
		return strings.Join(parts, ", "), nil
	case errors.As(err, &p), ctx.Err() != nil:
		// It ran.
		// The interpreter counted from the wrapper's start, and took a
		// statement's prefix whatever src starts with.
		err = stripWrapper(unkey(unkey(e.locate(err, wrapper+src), zeroed, gos), keys.src, zeros), len(wrapper))
		for i := range keys.inserts {
			keys.inserts[i].at -= len(wrapper)
		}
		return "", unkey(err, src, keys.inserts)
	}
	_, err = e.eval(ctx, src)
	return "", err
}

// Pending reports whether lines were fed that aren't complete yet.
func (e *Engine) Pending() bool { return len(e.pending) > 0 }

// Failed is how many statements REPL has reported an error for: it
// goes on after one, as a console does, and a caller that runs code
// not typed at a prompt says by its exit status that one failed.
func (e *Engine) Failed() int { return e.failed }

// Reset forgets the lines that aren't complete yet.
func (e *Engine) Reset() { e.pending = nil }

// isShown reports whether a console shows the value of src: it is an
// expression, and not a call that prints.
func isShown(src string) bool {
	x, err := parser.ParseExpr(src)
	if err != nil {
		return false
	}
	if call, ok := x.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && strings.Contains(sel.Sel.Name, "Print") {
				return false
			}
		}
	}
	return true
}

// Exit is the error of a script that called os.Exit.
type Exit int

func (e Exit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// Format is a value as a console shows it.
func Format(value any) string {
	switch x := value.(type) {
	case nil:
		return "nil"
	case string:
		return strconv.Quote(x)
	case geom.Vector:
		return fmt.Sprintf("(%g, %g, %g)", x.X, x.Y, x.Z)
	case error:
		return x.Error()
	case fmt.Stringer:
		return x.String()
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Func:
		return v.Type().String()
	case reflect.Slice:
		if v.Len() == 0 {
			return "[]"
		}
		// A list of things that describe themselves, one to a line.
		switch v.Index(0).Interface().(type) {
		case fmt.Stringer, geom.Vector:
			lines := make([]string, v.Len())
			for i := range lines {
				lines[i] = fmt.Sprintf("%d: %s", i, Format(v.Index(i).Interface()))
			}
			return strings.Join(lines, "\n")
		}
	}
	return fmt.Sprintf("%+v", value)
}

// RunSource runs a script: a whole program, with a package clause and
// a main function, or statements as a console takes them. name is the
// file's name, for the errors.
func RunSource(ctx context.Context, opts Options, name, src string) error {
	return runSource(ctx, opts, nil, name, src)
}

// runSource is RunSource with what is to be told of a goroutine that
// fails when the script is over (OnLateFailure).
func runSource(ctx context.Context, opts Options, late func(error), name, src string) error {
	src, err := ApplyForm(src, opts.Form)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if isProgram(src) {
		e, err := newEngine(opts)
		if err != nil {
			return err
		}
		e.OnLateFailure(late)
		placed, inserts := placeStatements(src)
		_, err = e.step(ctx, func(ctx context.Context) (reflect.Value, error) {
			e.origin = origin{file: name, src: src, inserts: inserts}
			if err := e.refreshLibrary(ctx, src); err != nil {
				return reflect.Value{}, err
			}
			return e.eval(ctx, placed)
		})
		if e.ofGoroutine(err) {
			return err
		}
		var serr *Error
		if errors.As(err, &serr) && serr.Line == 0 && errors.Is(serr.Err, errCompileFault) {
			// Where in the program the interpreter failed isn't known,
			// and 1:1 would say it was at the package clause.
			serr.File = name
			return err
		}
		if errors.As(err, &serr) && serr.Line > 0 {
			// A place is known only if the program panicked.
			if at := e.failedStatement(); at.line > 0 {
				serr.Line, serr.Col = at.line, at.col
			} else {
				serr.Line, serr.Col = unplace(src, inserts, serr.Line, serr.Col)
			}
		}
		return quote(named(name, 0, err), src)
	}

	e, err := New(opts)
	if err != nil {
		return err
	}
	e.OnLateFailure(late)
	// The whole script is one step, so each statement isn't one.
	_, err = e.step(ctx, func(ctx context.Context) (reflect.Value, error) {
		_, err := e.statements(ctx, name, src, false)
		return reflect.Value{}, err
	})
	return err
}

// statements runs source that is statements, one after the other, and
// stops at the first that fails. With show, an expression's values are
// taken as a console takes them, and those of the last statement
// returned as it shows them.
func (e *Engine) statements(ctx context.Context, name, src string, show bool) (shown string, err error) {
	var chunk []string
	start := 0
	lines := strings.Split(src, "\n")
	for n, line := range lines {
		if len(chunk) == 0 {
			if strings.TrimSpace(line) == "" || (n == 0 && strings.HasPrefix(line, "#!")) {
				continue
			}
			start = n
		}
		chunk = append(chunk, line)
		text := strings.Join(chunk, "\n")
		last := n == len(lines)-1
		if !last && unfinished(text) {
			continue
		}
		e.origin = origin{file: name, src: src, line: start}
		err := e.refreshLibrary(ctx, text)
		switch {
		case err != nil:
		case show:
			shown, err = e.show(ctx, text)
		default:
			err = e.run(ctx, text)
		}
		if !last && Incomplete(err, text) {
			continue
		}
		if err != nil {
			return "", quote(named(name, start, err), src)
		}
		chunk = nil
	}
	return shown, nil
}

// Run runs source of several statements as one step, and so one step
// of undo, on what the engine ran before: what was defined is there,
// and what the source defines stays, as in a console. shown is the
// value of its last statement, if that is an expression, as a console
// shows it. Source that is a whole program, with a package clause and
// a main function, runs as a file does: on the same sketch, but seeing
// and leaving nothing. name is the source's name, for the errors.
func (e *Engine) Run(ctx context.Context, name, src string) (shown string, err error) {
	if isProgram(src) {
		e.mu.Lock()
		late := e.late
		e.mu.Unlock()
		return "", runSource(ctx, e.opts, late, name, src)
	}
	_, err = e.step(ctx, func(ctx context.Context) (reflect.Value, error) {
		shown, err = e.statements(ctx, name, src, true)
		return reflect.Value{}, err
	})
	return shown, err
}

// RunFile runs the script in a file.
func RunFile(ctx context.Context, opts Options, path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return RunSource(ctx, opts, path, string(src))
}

// isProgram reports whether source is a Go file, with a package
// clause, rather than statements.
func isProgram(src string) bool {
	_, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly)
	return err == nil
}

// named puts a file's name on an error, and counts its line from the
// start of the file rather than of the statement it is in, which
// started offset lines down.
func named(name string, offset int, err error) error {
	var serr *Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &serr):
		if serr.Line == 0 {
			// At least the statement is known.
			serr.Line, serr.Col = 1, 1
		}
		serr.File = name
		serr.Line += offset
		return serr
	case Incomplete(err, ""):
		return &Error{File: name, Line: offset + 1, Col: 1, Err: errors.New("the script ends in the middle of a statement")}
	}
	return err
}

// REPL reads lines from in and runs them until it ends, showing
// values and errors on out, with a prompt if prompt is set.
func (e *Engine) REPL(ctx context.Context, in io.Reader, out io.Writer, prompt bool) error {
	show := func() {
		if !prompt {
			return
		}
		if e.Pending() {
			_, _ = fmt.Fprint(out, "... ")
		} else {
			_, _ = fmt.Fprint(out, ">>> ")
		}
	}
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	show()
	for scan.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		shown, _, err := e.Feed(ctx, scan.Text())
		var exit Exit
		switch {
		case errors.As(err, &exit):
			return exit
		case err != nil:
			e.failed++
			_, _ = fmt.Fprintln(out, "error:", err)
		case shown != "":
			_, _ = fmt.Fprintln(out, shown)
		}
		show()
	}
	if prompt {
		_, _ = fmt.Fprintln(out)
	}
	return scan.Err()
}
