package script

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/traefik/yaegi/interp"

	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// The interpreter (yaegi 0.16.1) reads a package of the library once:
// it keeps it under its import path, and has no way to forget it. So
// that a console sees a package's files as they are now, its engine
// gives the interpreter a package whose files have changed as a new
// one, under a path with a version, gears@2 (versionedPath), and puts
// that path in place of the package's in the statements and the
// library files that import it. The interpreter also refuses a second
// package under a name a console has imported one by; it keeps those
// names by the name of the source they were imported in, so the
// console's source is given a new name, _2.go, and what the console
// had imported is imported again in it (reimport).
//
// The other way is to start a new interpreter, as after a cancelled
// step. It is simpler and forgets the old package, but loses every
// variable the console had. Here they are kept, and the price is:
//
//   - what was made with the old package stays what it was: a function
//     defined in the console that calls it calls the old one, and a
//     value of a type whose fields have changed can't be given to the
//     new one. The console says so when it reads a package again;
//   - the package's own variables start afresh;
//   - the old package stays in memory until the console is closed or a
//     script is stopped.
//
// A package is looked at when a statement imports it or names it, with
// the packages it imports, by the text of their files: a time of
// change is too coarse to tell two saves of an editor apart.

// library is what an interpreter has of the script library.
type library struct {
	fs *libraryFS
	// packages are the packages read, by import path, as they were read
	// last; versions is the last version each was given, which a
	// package that didn't compile used up too, since the interpreter
	// takes a second import of one that failed for an import cycle.
	packages map[string]*libraryPackage
	versions map[string]int
	// imports are what the console has imported.
	imports []consoleImport
	// sources counts the names the console's source has had, and syncs
	// the empty packages imported after a failure (importPackage).
	sources, syncs int
	// again is whether a package was ever read again.
	again atomic.Bool
}

// libraryPackage is a package of the library as it was read.
type libraryPackage struct {
	path    string
	version int
	// name is the one in its package clause.
	name string
	// files are the package's files as the library has them, by name.
	files map[string]string
	// deps are the versions of the library's packages it imports.
	deps map[string]int
}

// consoleImport is an import a console has made: the name the package
// goes by there, as written, "" if none was, and the version of a
// package of the library.
type consoleImport struct {
	name, path string
	version    int
}

// newLibrary is the library of an interpreter that has imported
// nothing but a console's prelude. Its dot import needs no importing
// again: what it brought is the console's own.
func newLibrary(e *Engine) *library {
	return &library{
		fs:       &libraryFS{e: e},
		packages: make(map[string]*libraryPackage),
		versions: make(map[string]int),
		imports:  []consoleImport{{name: "telesaprConsole", path: showPath}},
	}
}

// versionedPath is the import path the interpreter knows a version of
// a package by: the package's own for the first. It is one element,
// shop~size@2 for shop/size, as the interpreter looks for a package
// near the one that imports it by the elements their paths share.
func versionedPath(path string, version int) string {
	if version <= 1 {
		return path
	}
	return strings.ReplaceAll(path, "/", "~") + "@" + strconv.Itoa(version)
}

var versioned = regexp.MustCompile(`([^\s"/:]+)@\d+\b`)

// plainPath is the path in the library of a path the interpreter makes
// from versionedPaths.
func plainPath(text string) string {
	return versioned.ReplaceAllStringFunc(text, func(s string) string {
		return strings.ReplaceAll(s[:strings.LastIndexByte(s, '@')], "~", "/")
	})
}

// consoleName matches the names a console's source is given after the
// interpreter's own, "_.go"; a place in it starts with one.
var (
	consoleName   = regexp.MustCompile(`^_\d+\.go$`)
	consolePrefix = regexp.MustCompile(`^_\d+\.go:`)
)

// programPackage reports whether an import path is of a package the
// program gives scripts, which the interpreter takes before one of the
// library.
func programPackage(importPath string) bool {
	if importPath == showPath {
		return true
	}
	_, ok := symbols.Symbols[importPath+"/"+path.Base(importPath)]
	return ok
}

// importSpecs are the imports src starts with, as a whole file or as a
// console takes it, and the offset in src of a position of theirs.
func importSpecs(src string) (specs []*ast.ImportSpec, at func(token.Pos) int) {
	if !strings.Contains(src, "import") {
		return nil, nil
	}
	prefix := ""
	if !isProgram(src) {
		prefix = "package p;"
	}
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, "", prefix+src, parser.ImportsOnly|parser.SkipObjectResolution)
	if f == nil {
		return nil, nil
	}
	return f.Imports, func(p token.Pos) int { return fset.PositionFor(p, false).Offset - len(prefix) }
}

// specPath is the path an import names, "" if it isn't one.
func specPath(spec *ast.ImportSpec) string {
	p, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return ""
	}
	return p
}

// specName is the name an import gives its package, "" if none.
func specName(spec *ast.ImportSpec) string {
	if spec.Name == nil {
		return ""
	}
	return spec.Name.Name
}

// rewriteImports is src with the version each package of the library
// that it imports has in version, if that gives one, and what was put
// in: the rest of a path keeps its length.
func rewriteImports(src string, version func(path string) (int, bool)) (string, []insert) {
	specs, at := importSpecs(src)
	var inserts []insert
	var out strings.Builder
	from := 0
	for _, spec := range specs {
		p := specPath(spec)
		v, ok := version(p)
		if !ok || v <= 1 || programPackage(p) {
			continue
		}
		start, end := at(spec.Path.Pos()), at(spec.Path.End())
		text := strconv.Quote(versionedPath(p, v))
		out.WriteString(src[from:start])
		out.WriteString(text)
		from = end
		if grown := len(text) - (end - start); grown > 0 {
			inserts = append(inserts, insert{at: end - 1, text: text[len(text)-1-grown : len(text)-1]})
		}
	}
	out.WriteString(src[from:])
	return out.String(), inserts
}

// currentVersion is the version of a package as it was read last.
func (l *library) currentVersion(path string) (int, bool) {
	p, ok := l.packages[path]
	if !ok {
		return 0, false
	}
	return p.version, true
}

// imported keeps what a statement that ran imported.
func (l *library) imported(src string) {
	specs, _ := importSpecs(src)
	for _, spec := range specs {
		im := consoleImport{name: specName(spec), path: specPath(spec)}
		if im.name == "_" {
			continue
		}
		im.version, _ = l.currentVersion(im.path)
		if !slices.ContainsFunc(l.imports, func(o consoleImport) bool { return o.name == im.name && o.path == im.path }) {
			l.imports = append(l.imports, im)
		}
	}
}

// wanted are the packages of the library that src imports, and those
// the console has imported that it names. A dot import has no name to
// look for, so its package is always wanted.
func (l *library) wanted(src string) (imports, named []string) {
	specs, _ := importSpecs(src)
	for _, spec := range specs {
		if p := specPath(spec); p != "" && !programPackage(p) {
			imports = append(imports, p)
		}
	}
	names := make(map[string]string)
	for _, im := range l.imports {
		p := l.packages[im.path]
		switch {
		case p == nil:
		case im.name == ".":
			named = append(named, im.path)
		case im.name == "":
			names[p.name] = im.path
		default:
			names[im.name] = im.path
		}
	}
	if len(names) == 0 {
		return imports, named
	}
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return imports, named
		}
		if p, ok := names[lit]; ok && tok == token.IDENT && !slices.Contains(named, p) {
			named = append(named, p)
		}
	}
}

// libraryRead is one look at the library: the packages it found that
// are new or have changed, after those they import.
type libraryRead struct {
	l     *library
	dir   fs.FS
	seen  map[string]*libraryPackage
	stack []string
	fresh []*libraryPackage
}

// files are the Go files of the package at path, without its tests;
// nil if the library has no such package.
func (r *libraryRead) files(importPath string) map[string]string {
	if r.dir == nil || !fs.ValidPath(importPath) {
		return nil
	}
	entries, err := fs.ReadDir(r.dir, importPath)
	if err != nil {
		return nil
	}
	var files map[string]string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		text, err := fs.ReadFile(r.dir, path.Join(importPath, name))
		if err != nil {
			// As an editor saving it may leave it for a moment.
			continue
		}
		if files == nil {
			files = make(map[string]string)
		}
		files[name] = string(text)
	}
	return files
}

// look returns the package at path as the library has it now: the one
// read last if nothing in it or in what it imports has changed, or if
// the library no longer has it; nil if there is none.
func (r *libraryRead) look(importPath string) (*libraryPackage, error) {
	if p, ok := r.seen[importPath]; ok {
		return p, nil
	}
	if i := slices.Index(r.stack, importPath); i >= 0 {
		return nil, fmt.Errorf("import cycle not allowed: %s", strings.Join(append(r.stack[i:], importPath), " imports "))
	}
	old := r.l.packages[importPath]
	files := r.files(importPath)
	if files == nil {
		r.seen[importPath] = old
		return old, nil
	}
	r.stack = append(r.stack, importPath)
	p := &libraryPackage{path: importPath, name: packageName(files), files: files, deps: make(map[string]int)}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		specs, _ := importSpecs(files[name])
		for _, spec := range specs {
			dep := specPath(spec)
			if dep == "" || programPackage(dep) {
				continue
			}
			d, err := r.look(dep)
			if err != nil {
				return nil, err
			}
			if d != nil {
				p.deps[dep] = d.version
			}
		}
	}
	r.stack = r.stack[:len(r.stack)-1]
	if old != nil && maps.Equal(old.files, p.files) && maps.Equal(old.deps, p.deps) {
		p = old
	} else {
		r.l.versions[importPath]++
		p.version = r.l.versions[importPath]
		r.fresh = append(r.fresh, p)
	}
	r.seen[importPath] = p
	return p, nil
}

// packageName is the name in the package clause of the first of files
// that has one.
func packageName(files map[string]string) string {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, _ := parser.ParseFile(token.NewFileSet(), "", files[name], parser.PackageClauseOnly)
		if f != nil && f.Name != nil && f.Name.Name != "_" {
			return f.Name.Name
		}
	}
	return ""
}

// refreshLibrary has the interpreter see the packages of the library
// that src imports or names as their files are now. If one of them
// doesn't compile that is the error, the console is left as it was, and
// the next statement that names the package tries again.
func (e *Engine) refreshLibrary(ctx context.Context, src string) error {
	l := e.library
	imports, named := l.wanted(src)
	if len(imports)+len(named) == 0 {
		return nil
	}
	r := &libraryRead{l: l, seen: make(map[string]*libraryPackage)}
	if dir := e.Library(); dir != "" {
		r.dir = os.DirFS(dir)
	}
	for _, p := range slices.Concat(imports, named) {
		if _, err := r.look(p); err != nil {
			return atImport(src, p, fmt.Errorf("library package %q: %w", p, err))
		}
		if slices.Contains(imports, p) && l.packages[p] != nil && r.files(p) == nil {
			return atImport(src, p, e.noPackage(p))
		}
	}

	if len(r.fresh) > 0 {
		for _, p := range r.fresh {
			files := make(map[string]string, len(p.files))
			put := make(map[string]passes)
			for name, text := range p.files {
				text, done := workRound(text)
				guarded, inserts := e.goStatements.guardFile(origin{file: path.Join(p.path, name), src: p.files[name]}, text, done)
				done.add(text, inserts)
				text, put[name] = guarded, done
				files[name], _ = rewriteImports(text, func(dep string) (int, bool) { v, ok := p.deps[dep]; return v, ok })
			}
			as := versionedPath(p.path, p.version)
			l.fs.put(as, put)
			l.fs.serve(as, files)
		}
		for _, p := range slices.Concat(imports, named) {
			if pkg := r.seen[p]; pkg != nil && slices.Contains(r.fresh, pkg) {
				switch err := e.importPackage(ctx, pkg); {
				case ctx.Err() != nil:
					return ctx.Err()
				case err != nil:
					return atImport(src, p, fmt.Errorf("library package %q: %w", p, err))
				}
			}
		}
	}
	var changed []string
	for _, p := range r.fresh {
		if l.packages[p.path] != nil {
			changed = append(changed, p.path)
		}
		l.packages[p.path] = p
	}
	return e.reimport(ctx, changed)
}

// importPackage has the interpreter read and compile a version of a
// package, which gives the console no name yet.
func (e *Engine) importPackage(ctx context.Context, p *libraryPackage) error {
	_, err := e.evalText(ctx, "import _ "+strconv.Quote(versionedPath(p.path, p.version)))
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A failed import leaves the interpreter with two counts of its
	// global variables, and the console's next would lie over others'.
	// An import that works makes them one again.
	l := e.library
	l.syncs++
	sync := "telesapr~sync@" + strconv.Itoa(l.syncs)
	l.fs.serve(sync, map[string]string{"sync.go": "package sync\n"})
	if _, serr := e.evalText(ctx, "import _ "+strconv.Quote(sync)); serr != nil {
		return serr
	}
	return e.libraryError(err)
}

// atImport is an error of a package of the library, at the place src
// imports it or, if src names one imported before, at no place.
func atImport(src, importPath string, err error) error {
	out := &Error{Err: err}
	specs, at := importSpecs(src)
	for _, spec := range specs {
		if specPath(spec) == importPath {
			before := src[:at(spec.Pos())]
			out.Line = 1 + strings.Count(before, "\n")
			out.Col = len(before) - strings.LastIndex(before, "\n")
			break
		}
	}
	return out
}

// importChain is what the interpreter puts before an error of a
// package that a package imports: the place of each import.
var importChain = regexp.MustCompile(`^(?s:.*)import "[^"]*" error: `)

// libraryError is an error of an import with the place in the library
// it is at, gears/gears.go:3:4, and not that of the imports it was
// come to by.
func (e *Engine) libraryError(err error) error {
	if serr, ok := errors.AsType[*Error](err); ok {
		err = serr.Err
	}
	if errors.Is(err, errNoPackage) {
		return err
	}
	msg := importChain.ReplaceAllString(err.Error(), "")
	return errors.New(e.library.fs.plain(strings.TrimPrefix(strings.ReplaceAll(msg, `\`, "/"), "src/")))
}

// reimport gives the console the versions of its packages that were
// read last, if it has older ones, and says that changed were read
// again.
func (e *Engine) reimport(ctx context.Context, changed []string) error {
	l := e.library
	older := func(im consoleImport) bool {
		v, ok := l.currentVersion(im.path)
		return ok && v != im.version
	}
	if !slices.ContainsFunc(l.imports, older) {
		return nil
	}
	var src strings.Builder
	src.WriteString("import (\n")
	for _, im := range l.imports {
		if im.name == "." && !older(im) {
			// What it brought is the console's own, under any name.
			continue
		}
		v, _ := l.currentVersion(im.path)
		fmt.Fprintf(&src, "%s %q\n", im.name, versionedPath(im.path, v))
	}
	src.WriteString(")")

	l.sources++
	// The interpreter takes a name for its source only from a file,
	// which is an empty program here.
	if _, err := e.i.EvalPath(fmt.Sprintf("_%d.go", l.sources+1)); err != nil {
		return fmt.Errorf("script library: %w", err)
	}
	forgetGenerics(e.i)
	if _, err := e.evalText(ctx, src.String()); err != nil {
		return err
	}
	for i := range l.imports {
		l.imports[i].version, _ = l.currentVersion(l.imports[i].path)
	}
	l.again.Store(true)
	if len(changed) > 0 {
		slices.Sort(changed)
		_, _ = fmt.Fprintf(e.notices(), "Read again from the script library, as its files changed: %s. "+
			"Your variables are kept, but what was made with it before is as it was: "+
			"define a function that calls it again, and make a value of a type it has changed again.\n", strings.Join(changed, ", "))
	}
	return nil
}

// forgetGenerics has the interpreter forget the generic functions and
// types it has made for types: it keeps them by name without their
// package, so that a generic function of a package read again would be
// the old one. The map is the interpreter's own, with no call to clear
// it; an interpreter without it has nothing to forget.
func forgetGenerics(i *interp.Interpreter) {
	f := reflect.ValueOf(i).Elem().FieldByName("generic")
	if f.IsValid() && f.Kind() == reflect.Map {
		reflect.NewAt(f.Type(), f.Addr().UnsafePointer()).Elem().Clear()
	}
}

// notAssignable is what the interpreter's reflect says of a value of a
// type that isn't the variable's.
const notAssignable = "reflect.Set: value of type "

// oldValue adds to an error of a value given where another type is
// wanted that it may be of a package as it was before it was read
// again: the types' names are the same, so the interpreter's words
// don't tell.
func (e *Engine) oldValue(err error) error {
	e.mu.Lock()
	l := e.library
	e.mu.Unlock()
	if !l.again.Load() || !strings.Contains(err.Error(), notAssignable) {
		return err
	}
	return fmt.Errorf("%w; a value made before its library package was read again is of the package as it was: make it again", err)
}
