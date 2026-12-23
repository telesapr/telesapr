package script

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
)

// This file runs a script given whole: a file, or what a model sent.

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
	program := isProgram(src)
	e, err := newEngine(opts, program)
	if err != nil {
		return err
	}
	e.OnLateFailure(late)
	return e.step(ctx, func(ctx context.Context) error {
		_, err := e.eval(ctx, name, withoutShebang(src))
		if err == nil && (program || mainUncalled(src)) {
			_, err = e.eval(ctx, name, "main()")
		}
		return ended(err, name, src)
	})
}

// withoutShebang is src with a first line that has a shell run it made a
// comment.
func withoutShebang(src string) string {
	if strings.HasPrefix(src, "#!") {
		return "//" + src[2:]
	}
	return src
}

// ended says of a script that stops in the middle of a statement where
// that starts.
func ended(err error, name, src string) error {
	if !Incomplete(err, "") {
		return err
	}
	lines := strings.Split(src, "\n")
	start := 0
	for n := range lines {
		text := strings.Join(lines[start:n+1], "\n")
		if strings.TrimSpace(text) == "" || !unfinished(text) {
			start = n + 1
		}
	}
	return quote(&Error{File: name, Line: min(start, len(lines)-1) + 1, Col: 1, Err: errors.New("the script ends in the middle of a statement")}, src)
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
	err = e.step(ctx, func(ctx context.Context) error {
		shown, err = e.show(ctx, name, withoutShebang(src))
		if err == nil && mainUncalled(src) {
			_, err = e.eval(ctx, name, "main()")
		}
		return ended(err, name, src)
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

// mainOf is the head of a function main, or a call of one.
var mainOf = regexp.MustCompile(`\bmain\(\)`)

// mainUncalled reports whether src, of statements, has a function main that
// it doesn't call: it is a program without its first line, and main is run.
func mainUncalled(src string) bool {
	return strings.Contains("\n"+src, "\nfunc main() {") && len(mainOf.FindAllString(src, 2)) == 1
}
