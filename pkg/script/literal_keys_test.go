package script

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// TestLiteralOfIndexedMethod runs a literal of methods called on the
// elements of a slice the scripting interface returned, in each way a
// script is run: the console's lines, statements run at once (as
// run_script and telesapr-cli eval do), and a program (telesapr-cli run).
func TestLiteralOfIndexedMethod(t *testing.T) {
	t.Parallel()
	const statements = `tl := doc.Sketch.Polyline(true, V(0, 0, 0), V(10, 0, 0), V(10, 5, 0))
ents := []api.Entity{tl[0].Start(), tl[1].Start(), tl[2].Start()}
names := []string{doc.Groups()[0].Name()}
lengths := [][]float64{{tl[0].Length(), tl[1].Length()}}
fmt.Println(len(ents), ents[1].Pos(), ents[1] == tl[1].Start(), names[0] != "", lengths)`
	const want = "3 {10 0 0} true true [[10 5]]\n"
	ctx := context.Background()

	t.Run("console", func(t *testing.T) {
		t.Parallel()
		got := console(t, newHost(), strings.Split(statements, "\n")...)
		if got != want {
			t.Errorf("the console showed %q, want %q", got, want)
		}
	})
	t.Run("run", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		e, err := New(Options{Host: newHost(), Stdout: &out, Stderr: &out})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Run(ctx, "script", statements); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("Run printed %q, want %q", out.String(), want)
		}
	})
	t.Run("program", func(t *testing.T) {
		t.Parallel()
		program := "package main\n\nimport (\n\t\"fmt\"\n\n\t. \"github.com/telesapr/telesapr/pkg/script/api\"\n\t\"github.com/telesapr/telesapr/pkg/script/api\"\n)\n\nfunc main() {\n\tdoc := Current()\n" +
			statements + "\n}\n"
		var out bytes.Buffer
		if err := RunSource(ctx, Options{Host: newHost(), Stdout: &out, Stderr: &out}, "a.go", program); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("the program printed %q, want %q", out.String(), want)
		}
	})
}

// TestLiteralKeyPlaces checks that an error on a line a key was put
// into is placed in the line as it was written, and that what can't be
// keyed is said where it is, with what gets round it.
func TestLiteralKeyPlaces(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	newEngine := func(t *testing.T) *Engine {
		e, err := New(Options{Host: newHost(), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	t.Run("after a key", func(t *testing.T) {
		t.Parallel()
		e := newEngine(t)
		const line = "xs := []api.Entity{tl[0].Start(), tl[1].Start()}; fmt.Println(xs, undefinedName)"
		src := "tl := doc.Sketch.Polyline(false, V(0, 0, 0), V(10, 0, 0), V(10, 5, 0))\n" + line
		_, err := e.Run(ctx, "script", src)
		var serr *Error
		if !errors.As(err, &serr) || !strings.Contains(serr.Err.Error(), "undefined") {
			t.Fatalf("got %v, want undefinedName undefined", err)
		}
		if col := strings.Index(line, "undefinedName") + 1; serr.Line != 2 || serr.Col != col {
			t.Errorf("the error is placed at %d:%d, want 2:%d", serr.Line, serr.Col, col)
		}
	})

	t.Run("struct literal", func(t *testing.T) {
		t.Parallel()
		e := newEngine(t)
		src := "type P struct{ N string }\ngs := doc.Groups()\np := P{gs[0].Name()}\nfmt.Println(p)"
		if _, err := e.Run(ctx, "script", src); err != nil {
			t.Error(err)
		}
	})

	t.Run("program", func(t *testing.T) {
		t.Parallel()
		program := "package main\n\nimport . \"github.com/telesapr/telesapr/pkg/script/api\"\n\ntype P struct{ N string }\n\nfunc main() {\n\tgs := Current().Groups()\n\tp := P{gs[0].Name()}\n\t_ = p\n}\n"
		if err := RunSource(ctx, Options{Host: newHost(), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, "a.go", program); err != nil {
			t.Error(err)
		}
	})
}
