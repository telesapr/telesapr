package script

import (
	"context"
	"errors"
	"fmt"
	"go/scanner"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/traefik/yaegi/v2/vm"

	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// This file makes what the interpreter says of a script that failed an
// Error, with its place in the script.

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

// placed is a message of the interpreter's that starts with a place: the
// name of a source or a file of the library, the line and the column.
var placed = regexp.MustCompile(`^(.*?):(\d+):(\d+): (.*)`)

// inSources says whether name is that of something evaluated, and what.
func (e *Engine) inSources(name string) (source, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	src, ok := e.sources[name]
	return src, ok
}

// at is an error at a place of a source.
func at(src source, line, col int, err error) error {
	return quote(&Error{File: src.file, Line: line, Col: col, Err: err}, src.text)
}

// locate makes err, what the interpreter returned for the source called
// name, an Error with its place in what was evaluated.
func (e *Engine) locate(err error, name string) error {
	var fault *vm.Fault
	var list scanner.ErrorList
	var load *vm.LoadError
	var refused *vm.PreflightError
	switch {
	case err == nil, errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, vm.ErrIncomplete):
		return err
	case errors.As(err, &fault):
		return e.faultError(fault)
	case errors.As(err, &list) && len(list) > 0:
		return e.errorAt(list[0].Pos.Filename, list[0].Pos.Line, list[0].Pos.Column, errors.New(list[0].Msg), name)
	case errors.As(err, &refused) && len(refused.Problems) > 0:
		// What compiles, and the interpreter can't run.
		load = &vm.LoadError{Msg: refused.Problems[0]}
		return e.loadError(load, name)
	case errors.As(err, &load):
		return e.loadError(load, name)
	}
	src, _ := e.inSources(name)
	return &Error{File: src.file, Err: errors.New(e.plain(err.Error()))}
}

// loadError is the error of the source called name when it doesn't
// compile, of which the first is told.
func (e *Engine) loadError(load *vm.LoadError, name string) error {
	src, _ := e.inSources(name)
	msg, _, _ := strings.Cut(load.Msg, "\n")
	m := placed.FindStringSubmatch(msg)
	if m == nil {
		return &Error{File: src.file, Err: errors.New(e.plain(msg))}
	}
	line, _ := strconv.Atoi(m[2])
	col, _ := strconv.Atoi(m[3])
	what := errors.New(e.plain(m[4]))
	if none, ok := errors.AsType[*vm.NoPackageError](load); ok {
		what = e.noPackage(none.Path)
	}
	return e.errorAt(m[1], line, col, what, name)
}

// errorAt is err at a place of file, which is something evaluated or a file
// of the library: that is told in the words of the error, whose place is
// then where the source called name imports the package, if it does.
func (e *Engine) errorAt(file string, line, col int, err error, name string) error {
	if from, ok := e.inSources(file); ok {
		return at(from, line, col, err)
	}
	src, _ := e.inSources(name)
	if !strings.HasSuffix(file, ".go") {
		return &Error{File: src.file, Err: err} // in what the interpreter made of it
	}
	err = fmt.Errorf("library package %q: %s:%d:%d: %w", path.Dir(file), file, line, col, err)
	if line, col := importPlace(src.text, file); line > 0 {
		return at(src, line, col, err)
	}
	return &Error{File: src.file, Err: err}
}

// plain is a message of the interpreter's in the words of a script, with
// what to do about it where that isn't plain.
func (e *Engine) plain(msg string) string {
	msg = strings.TrimPrefix(strings.TrimPrefix(msg, "main: "), "vm: ")
	msg = strings.ReplaceAll(msg, "is not allowed in a plugin", "is not allowed in a script")
	if strings.HasPrefix(msg, "assignment mismatch: 1 variable ") || strings.HasSuffix(msg, " in single-value context") {
		msg += "; name each value first, as in lo, hi := g.Analyze().Bounds()"
	}
	return e.oldValue(msg)
}

// faultError is the error of a script that panicked: at the innermost
// statement of the script's own that ran, and where in the library that
// was, if it was there.
func (e *Engine) faultError(f *vm.Fault) error {
	if code, exits := f.Value.(symbols.Exit); exits {
		return Exit(code)
	}
	err := panicError(f.Value)
	if errors.Is(f, vm.ErrStackOverflow) {
		err = errors.New("stack overflow: a function that calls itself without end")
	}
	if errors.Is(f, vm.ErrMemory) {
		err = fmt.Errorf("out of memory: the script holds more than %d GB", maxMemory>>30)
	}
	in := ""
	for _, frame := range f.Frames {
		if src, ok := e.inSources(frame.File); ok {
			if in != "" {
				err = fmt.Errorf("library %s: %w", in, err)
			}
			return at(src, frame.Line, frame.Column, err)
		}
		if in == "" && strings.HasSuffix(frame.File, ".go") {
			in = fmt.Sprintf("%s:%d:%d", frame.File, frame.Line, frame.Column)
		}
	}
	if in != "" {
		err = fmt.Errorf("library %s: %w", in, err)
	}
	return &Error{Err: err}
}

// Exit is the error of a script that called os.Exit.
type Exit int

func (e Exit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
