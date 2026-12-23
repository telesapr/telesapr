package script

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Run takes several statements at once, keeps what they define for
// the next run, shows the last expression, and is one step of undo.
func TestEngineRun(t *testing.T) {
	t.Parallel()
	host := newHost()
	var out bytes.Buffer
	e, err := New(Options{Host: host, Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	shown, err := e.Run(ctx, "", `
r := doc.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))
for _, side := range r {
	fmt.Println(side.Length())
}
plate := doc.Features.Extrude(5, "plate")
plate.Kind()
`)
	if err != nil {
		t.Fatal(err)
	}
	if shown != `"extrude"` {
		t.Errorf("the last expression is shown as %s, want \"extrude\"", shown)
	}
	if got := strings.Fields(out.String()); len(got) != 4 {
		t.Errorf("the loop printed %q, want four lengths", out.String())
	}

	// What it defined is there for the next run.
	shown, err = e.Run(ctx, "", "len(r)\nplate.Analyze().Bounds()")
	if err != nil || shown != "(0, 0, 0), (40, 20, 5)" {
		t.Errorf("the next run shows %s (%v), want the plate's bounds", shown, err)
	}

	// The whole run was one step of undo.
	if got := len(e.Doc().Groups()); got != 2 {
		t.Fatalf("%d groups after the run, want 2", got)
	}
	if !e.Doc().Edit.Undo() {
		t.Fatalf("nothing to undo after the run")
	}
	if got, requests := len(e.Doc().Groups()), len(e.Doc().Active().Requests()); got != 1 || requests != 0 {
		t.Errorf("after one undo: %d groups and %d requests, want 1 and none", got, requests)
	}

	// A statement that ends nothing shown.
	if shown, err = e.Run(ctx, "", "x := 3\n"); err != nil || shown != "" {
		t.Errorf("a definition shows %q (%v), want nothing", shown, err)
	}

	// An error names the line it is on, and what ran before it stays.
	_, err = e.Run(ctx, "", "y := x + 1\n\ndoc.Sketch.Line(V(0, 0, 0), V(1, 0, 0)).Radius()\nz := 5")
	var serr *Error
	if !errors.As(err, &serr) || serr.Line != 3 || !strings.Contains(serr.Error(), "isn't a circle") {
		t.Errorf("the error is %v, want one on line 3 about a circle", err)
	}
	if shown, err = e.Run(ctx, "", "y"); err != nil || shown != "4" {
		t.Errorf("y is %s (%v) after the failed run, want 4", shown, err)
	}
	if _, err = e.Run(ctx, "", "z"); err == nil {
		t.Errorf("z is defined, though the run stopped before it")
	}
	if _, err = e.Run(ctx, "", "for i := 0; i < 3; i++ {"); err == nil {
		t.Errorf("a statement that doesn't end ran without an error")
	}
}

// A whole program given to Run runs as a file does: on the sketch,
// without what the engine defined.
func TestEngineRunProgram(t *testing.T) {
	t.Parallel()
	host := newHost()
	var out bytes.Buffer
	e, err := New(Options{Host: host, Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := e.Run(ctx, "", "secret := 7"); err != nil {
		t.Fatal(err)
	}
	const program = `package main

import (
	"fmt"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	doc := api.Current()
	doc.Sketch.Circle(api.V(0, 0, 0), 5)
	fmt.Println("requests:", len(doc.Active().Requests()))
}
`
	shown, err := e.Run(ctx, "part.go", program)
	if err != nil || shown != "" {
		t.Fatalf("the program gave %q, %v", shown, err)
	}
	if got := out.String(); got != "requests: 1\n" {
		t.Errorf("the program printed %q", got)
	}
	if got := len(e.Doc().Active().Requests()); got != 1 {
		t.Errorf("the engine's sketch has %d requests after the program, want 1", got)
	}
	_, err = e.Run(ctx, "part.go", strings.Replace(program, "doc.Sketch.Circle(", "fmt.Println(secret); doc.Sketch.Circle(", 1))
	var serr *Error
	if !errors.As(err, &serr) || serr.File != "part.go" {
		t.Errorf("a program that names what the engine defined: %v, want an error in part.go", err)
	}
}

func TestHelpByName(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if Help(&out, "") != nil || out.String() != helpText {
		t.Errorf("Help of no name wrote %q, want the summary", out.String())
	}
	out.Reset()
	if Help(&out, "Doc.Describe") != nil || !strings.Contains(out.String(), "func (d *Doc) Describe() (s string)") {
		t.Errorf("Help of Doc.Describe wrote %q", out.String())
	}
	out.Reset()
	if Help(&out, " Features > Extrude ") != nil || !strings.Contains(out.String(), "Features > Extrude is, in a script:\n\nfunc (m FeaturesMenu) Extrude(") {
		t.Errorf("Help of a menu entry wrote %q", out.String())
	}
	out.Reset()
	if Help(&out, "View/Zoom In") != nil || out.String() != "View > Zoom In has no call of its own: the window's view.\n" {
		t.Errorf("Help of a menu entry with no call wrote %q", out.String())
	}
	out.Reset()
	if !errors.Is(Help(&out, "Features > Nothing"), ErrNoHelp) || out.Len() != 0 {
		t.Errorf("Help of a menu entry there isn't wrote %q", out.String())
	}
	out.Reset()
	if !errors.Is(Help(&out, "Doc.NoSuchThing"), ErrNoHelp) || out.Len() != 0 {
		t.Errorf("Help of a name nothing has wrote %q", out.String())
	}
}

// Statements whose lines stop in a call or after "defer func() {",
// where the parser's first error is not that the source ended, are
// read on to their end before they run: a closure that calls
// doc.Batch, and one that recovers into a named result.
func TestRunStopsInCall(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"batch in a closure": "f := func() {\n\tdoc.Batch(func() {\n\t\tdoc.Sketch.Point(V(1, 2, 3))\n\t})\n}\nf()\nfmt.Println(\"boom\")",
		"defer in a closure": "guard := func(fn func()) (msg string) {\n\tdefer func() {\n\t\tif r := recover(); r != nil {\n\t\t\tmsg = fmt.Sprint(r)\n\t\t}\n\t}()\n\tfn()\n\treturn \"\"\n}\nfmt.Println(guard(func() { panic(\"boom\") }))",
	} {
		var out bytes.Buffer
		e, err := New(Options{Host: newHost(), Stdout: &out, Stderr: &out})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Run(context.Background(), name, src); err != nil || out.String() != "boom\n" {
			t.Errorf("%s: %v, printed %q", name, err, out.String())
		}
	}
}

// Statements with a function main that they don't call are a program without
// its package line: main runs, once.
func TestRunMainWithoutPackage(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	opts := Options{Host: newHost(), Stdout: &out, Stderr: &out}
	const src = "import \"fmt\"\n\nfunc main() {\n\tfmt.Print(\"ran \")\n}\n"
	e, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{src, src + "main()\n", "1 + 1"} {
		if _, err := e.Run(t.Context(), "", s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	if err := RunSource(t.Context(), opts, "a.go", src); err != nil {
		t.Error(err)
	}
	if got := out.String(); got != "ran ran ran " {
		t.Errorf("main printed %q, want it to run once in each", got)
	}
}

// What would end a program in Go ends only the script.
func TestRunFatal(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"func f(n int) int { return f(n+1) + 1 }\nf(0)":                                        "a.go:1:29: stack overflow: a function that calls itself without end",
		"n := 1 << 29\nxs := make([]float64, n)\nxs":                                           "a.go:2:11: out of memory: the script holds more than 2 GB",
		"xs := make([]float64, 1<<45)\nxs":                                                     "too large",
		"var mu sync.Mutex\nmu.Unlock()":                                                       "a.go:2:10: fatal error: sync: unlock of unlocked mutex",
		"u := map[string]any{}\nu[\"u\"] = u\nfmt.Println(u)":                                  "a.go:3:12: fatal error: stack overflow: fmt printed a value that holds itself",
		"m := map[int]int{}\nfor range 8 { go func() { for { m[1]++ } }() }\n<-make(chan int)": "a goroutine failed: fatal error: concurrent map",
		"import \"unsafe\"\nunsafe.Sizeof(1)":                                                  "import \"unsafe\" is not allowed in a script",
	} {
		if runtime.GOARCH == "wasm" && strings.Contains(want, "concurrent map") {
			continue // one thread: the goroutines take turns
		}
		err := RunSource(t.Context(), Options{Host: newHost(), Stdout: io.Discard, Stderr: io.Discard}, "a.go", src)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "vm:") {
			t.Errorf("%q gave %v, want %q", src, err, want)
		}
	}
}

// A script that loops without a wait stops at its time limit, in the
// browser's one thread too.
func TestRunTimeLimit(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	err := RunSource(ctx, Options{Host: newHost(), Stdout: io.Discard, Stderr: io.Discard}, "a.go", "n := 0\nfor { n++ }")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the loop ended with %v", err)
	}
}
