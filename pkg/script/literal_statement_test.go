package script

import (
	"context"
	"io"
	"strings"
	"testing"
)

// A script's call of a function literal runs once, and not again with each
// script after it: a line it draws would be drawn again each time.
func TestLiteralStatementRunsOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, src := range []string{
		"func() { n++ }()",
		"\n// a comment\nfunc() { n++ }()\n",
		"func() { n++ }(); m := 1; _ = m",
		"func() { n++ }()\nfmt.Sprint()",
		"func() { go func() { n++; done <- true }(); <-done }()",
		"func(k int) { n += k }(1)",
		"func() int { n++; return n }()",
		"for i := 0; i < 1; i++ { n++ }",
		"const k = 1\nfunc() { n += k }()",
	} {
		for how, run := range map[string]func(e *Engine, src string) error{
			"Run":  func(e *Engine, src string) error { _, err := e.Run(ctx, "script", src); return err },
			"Eval": func(e *Engine, src string) error { _, err := e.Eval(ctx, src); return err },
			"Feed": func(e *Engine, src string) error {
				for line := range strings.Lines(src) {
					if _, _, err := e.Feed(ctx, strings.TrimSuffix(line, "\n")); err != nil {
						return err
					}
				}
				return nil
			},
		} {
			e, err := New(Options{Host: newHost(), Stdout: io.Discard, Stderr: io.Discard})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Run(ctx, "before", "n := 0\ndone := make(chan bool)"); err != nil {
				t.Fatal(err)
			}
			if how == "Eval" && strings.HasPrefix(src, "const") {
				// Eval takes declarations or statements, not both.
				continue
			}
			if err := run(e, src); err != nil {
				t.Errorf("%s of %q: %v", how, src, err)
			}
			for range 2 {
				if n, err := e.Run(ctx, "after", "n"); err != nil || n != "1" {
					t.Errorf("%s of %q ran %s times (%v)", how, src, n, err)
				}
			}
		}
	}
}
