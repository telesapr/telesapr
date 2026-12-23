package script

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/traefik/yaegi/v2/vm"

	"github.com/telesapr/telesapr/pkg/geom"
)

// This file is a console: lines fed one at a time, and values shown.

// Incomplete reports whether err says that src ended in the middle of
// something: there is more to come.
func Incomplete(err error, src string) bool {
	if errors.Is(err, vm.ErrIncomplete) {
		return true
	}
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
	err = e.step(ctx, func(ctx context.Context) error {
		shown, err = e.show(ctx, "", src)
		return err
	})
	if Incomplete(err, src) {
		return "", true, nil
	}
	e.pending = nil
	if err != nil && ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	if e.ofGoroutine(err) {
		return shown, false, err // Its go statement may be of an earlier line.
	}
	var serr *Error
	if errors.As(err, &serr) && !strings.Contains(src, "\n") {
		// Where on the one line it is says little, and the line is
		// the one just typed.
		err = serr.Err
	}
	return shown, false, err
}

// show runs source, and if its last statement is an expression returns
// its values as a console shows them.
func (e *Engine) show(ctx context.Context, file, src string) (string, error) {
	values, err := e.eval(ctx, file, src)
	if err != nil || len(values) == 0 {
		return "", err
	}
	parts := make([]string, len(values))
	for i, v := range values {
		if ofScript(v.Type()) {
			// Only the interpreter knows its methods.
			s, err := e.s.Sprint(ctx)
			return strings.TrimSuffix(s, "\n"), err
		}
		x, err := v.Interface()
		if err != nil {
			return "", err
		}
		parts[i] = Format(x)
	}
	return strings.Join(parts, ", "), nil
}

// ofScript reports whether a type is one a script declares, or made of one.
func ofScript(t types.Type) bool {
	switch t := t.(type) {
	case *types.Named:
		return t.Obj().Pkg() != nil && t.Obj().Pkg().Path() == "main"
	case *types.Pointer:
		return ofScript(t.Elem())
	case *types.Slice:
		return ofScript(t.Elem())
	case *types.Array:
		return ofScript(t.Elem())
	case *types.Map:
		return ofScript(t.Key()) || ofScript(t.Elem())
	}
	return false
}

// Pending reports whether lines were fed that aren't complete yet.
func (e *Engine) Pending() bool { return len(e.pending) > 0 }

// Failed is how many statements REPL has reported an error for: it
// goes on after one, as a console does, and a caller that runs code
// not typed at a prompt says by its exit status that one failed.
func (e *Engine) Failed() int { return e.failed }

// Reset forgets the lines that aren't complete yet.
func (e *Engine) Reset() { e.pending = nil }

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
