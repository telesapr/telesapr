package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// shownConsole opens the console from the menu and returns its
// window.
func shownConsole(t *testing.T, ss *Application, p *headless.Platform) *headless.Console {
	t.Helper()
	item := p.MainMenuBar.Find("Script", "Show Console")
	if item == nil {
		t.Fatal("no Script > Show Console in the menu")
	}
	item.OnTrigger()
	if len(p.Consoles) != 1 || !p.Consoles[0].Visible {
		t.Fatalf("the menu made %d consoles", len(p.Consoles))
	}
	return p.Consoles[0]
}

// after is what the console showed after the first n texts.
func after(w *headless.Console, n int) string {
	var b strings.Builder
	for _, text := range w.Texts[n:] {
		b.WriteString(text.Text)
	}
	return b.String()
}

// The console opens from the menu; what is typed draws on the sketch
// and shows its values, a statement over several lines waits for its
// end, and an error is shown without a dialog.
func TestScriptConsole(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	w := shownConsole(t, ss, p)
	if w.Prompt != ">>> " || !strings.HasPrefix(w.Text(), ">>> help()\ndoc is the sketch.") {
		t.Fatalf("the console starts with the prompt %q and %q", w.Prompt, w.Text())
	}
	if item := p.MainMenuBar.Find("Script", "Show Console"); !item.Active {
		t.Error("the menu item isn't checked while the console shows")
	}
	n := len(w.Texts)

	w.Submit(`c := doc.Sketch.Circle(V(5, 5, 0), 2)`)
	w.Submit(`c.Radius()`)
	w.Submit(`for i := 0; i < 2; i++ {`)
	if w.Prompt != "... " {
		t.Errorf("the prompt in the middle of a statement is %q", w.Prompt)
	}
	w.Submit(`	fmt.Println("i =", i)`)
	w.Submit(`}`)
	if w.Prompt != ">>> " {
		t.Errorf("the prompt after the statement is %q", w.Prompt)
	}
	w.Submit(`c.Pos()`)
	w.Submit(`doc.File.Export("/nowhere/x.stl")`)
	want := ">>> c := doc.Sketch.Circle(V(5, 5, 0), 2)\n" +
		">>> c.Radius()\n2\n" +
		">>> for i := 0; i < 2; i++ {\n" +
		"... \tfmt.Println(\"i =\", i)\n" +
		"... }\ni = 0\ni = 1\n" +
		">>> c.Pos()\nerror: circle r004-circle, radius 2.000 isn't a point; see Start, End, Center and Points\n" +
		">>> doc.File.Export(\"/nowhere/x.stl\")\nactive group mesh is empty; nothing to export\n"
	if got := after(w, n); got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
	kinds := map[platform.ConsoleKind]bool{}
	for _, text := range w.Texts[n:] {
		kinds[text.Kind] = true
	}
	for _, kind := range []platform.ConsoleKind{platform.ConsoleInput, platform.ConsoleValue,
		platform.ConsoleOutput, platform.ConsoleError} {
		if !kinds[kind] {
			t.Errorf("nothing was shown as kind %d", kind)
		}
	}
	if w.Busy || ss.Console().Busy() {
		t.Error("the console is still busy")
	}
	if got := len(ss.SK.Requests); got != 4 {
		t.Errorf("the sketch has %d requests, want the references and the circle", got)
	}

	// An interrupt drops the statement that is half typed.
	n = len(w.Texts)
	w.Submit(`if true {`)
	w.Interrupt()
	w.Submit(`1 + 1`)
	if got, want := after(w, n), ">>> if true {\nDropped.\n>>> 1 + 1\n2\n"; got != want {
		t.Errorf("after an interrupt the console showed %q, want %q", got, want)
	}

	// Several lines entered at once run one after another, a function
	// and its use among them, until one fails.
	n = len(w.Texts)
	w.Submit("func twice(v float64) float64 {\n\treturn 2 * v\n}\ntwice(c.Radius())\nnope()\nfmt.Println(\"not reached\")")
	if got := after(w, n+1); got != "4\nerror: undefined: nope\n" {
		t.Errorf("several lines showed %q", got)
	}

	// Closing the window hides it and unchecks the menu item.
	w.Events().OnClose()
	if w.Visible || p.MainMenuBar.Find("Script", "Show Console").Active {
		t.Error("the console is still shown, or checked, after closing")
	}
}

// Script > Run File runs a program on the sketch and shows its output
// in the console, which it opens.
func TestScriptConsoleRunFile(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "disc.go")
	src := `package main

import (
	"fmt"

	"github.com/telesapr/telesapr/pkg/script/api"
)

func main() {
	doc := api.Current()
	c := doc.Sketch.Circle(api.V(0, 0, 0), 10)
	doc.Constrain.Diameter(c, 30)
	fmt.Println("radius", c.Radius())
	disc := doc.Features.Extrude(2, "disc")
	fmt.Println(disc, "made")
}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p.FilePaths = append(p.FilePaths, file)
	p.MainMenuBar.Find("Script", "Run File...").OnTrigger()
	if len(p.Consoles) != 1 || !p.Consoles[0].Visible {
		t.Fatal("running a file didn't open the console")
	}
	w := p.Consoles[0]
	want := "run " + file + "\nradius 15\ng003-disc made\ndisc.go done.\n"
	if got := after(w, 0); got != want {
		t.Errorf("the console showed %q, want %q", got, want)
	}
	if got := ss.SK.Undo.Cnt; got != 1 {
		t.Errorf("the script is %d steps of undo, want 1", got)
	}

	// A file that fails says where, and quotes the line.
	bad := filepath.Join(dir, "bad.go")
	if err := os.WriteFile(bad, []byte("a := 1\nb := a + c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := len(w.Texts)
	ss.Console().RunFile(bad)
	if got, want := after(w, n), "run "+bad+"\nerror: "+bad+":2:10: undefined: c\n    b := a + c\n"; got != want {
		t.Errorf("the console showed %q, want %q", got, want)
	}
}

// With an event loop, what is entered runs on a goroutine of its own
// while the loop goes on; its calls, and what it shows, come to the
// loop, and a script that doesn't end can be stopped.
func TestScriptConsoleOnLoop(t *testing.T) {
	t.Parallel()
	p := &loopPlatform{Platform: headless.New(), posted: make(chan func(), 64), done: make(chan struct{})}
	go func() {
		for fn := range p.posted {
			fn()
		}
	}()
	// on runs fn on the loop and waits for it.
	on := func(fn func()) {
		ran := make(chan struct{})
		p.PostToLoop(func() {
			fn()
			close(ran)
		})
		<-ran
	}
	var ss *Application
	var w *headless.Console
	on(func() {
		ss = New(p)
		ss.Init()
		ss.Console().SetVisible(true)
		w = p.Consoles[0]
	})
	// idle waits for the script that runs to end.
	idle := func() {
		t.Helper()
		for range 5000 {
			busy := false
			on(func() { busy = ss.Console().Busy() })
			if !busy {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("the script didn't end")
	}

	// The console runs help() when shown.
	idle()
	n := 0
	on(func() { n = len(w.Texts) })
	on(func() { w.Submit(`sides := doc.Sketch.Rect(V(0, 0, 0), V(8, 6, 0))`) })
	idle()
	// A function of the script, run on the loop by Batch.
	on(func() {
		w.Submit("doc.Batch(func() {\n\tfor i := 0; i < 3; i++ {\n\t\tdoc.Sketch.Point(V(float64(i), 1, 0))\n\t}\n\tfmt.Println(\"batched\")\n})")
	})
	idle()
	on(func() { w.Submit(`len(doc.Active().Requests())`) })
	idle()

	// One that goes on forever is busy until it is stopped; meanwhile
	// the console takes nothing else.
	on(func() { w.Submit("for {\n\ttime.Sleep(time.Millisecond)\n}") })
	busy, taken := false, true
	on(func() {
		busy = ss.Console().Busy() && w.Busy
		taken = w.Submit("1")
	})
	if !busy || taken {
		t.Errorf("while a script runs: busy %v, another line taken %v", busy, taken)
	}
	on(func() { w.Interrupt() })
	idle()
	// So is one that never waits.
	on(func() { w.Submit("for {\n}") })
	on(func() { w.Interrupt() })
	idle()

	// One that has the loop, where no press of the console's comes, gets a
	// window with a Stop button, once it has had it for a while.
	batches := []string{
		"doc.Batch(func() {\n\tfor {\n\t}\n})",
		"doc.Batch(func() {\n\tfor {\n\t\tdoc.Active()\n\t\ttime.Sleep(10 * time.Millisecond)\n\t}\n})",
	}
	for _, src := range batches {
		shown := 0
		on(func() {
			shown = len(p.ProgressShown)
			p.OnStoppableProgress = func(*headless.Progress) bool { return true }
			w.Submit(src)
		})
		idle()
		on(func() {
			if n := len(p.ProgressShown) - shown; n != 1 {
				t.Fatalf("%s showed %d windows, want 1", src, n)
			}
			pr := p.ProgressShown[shown]
			if !pr.Stoppable || !pr.Closed || ss.progress != nil {
				t.Errorf("%s showed %+v, still held: %v", src, pr, ss.progress != nil)
			}
		})
	}

	var got string
	on(func() { got = after(w, n) })
	want := ">>> sides := doc.Sketch.Rect(V(0, 0, 0), V(8, 6, 0))\n" +
		">>> doc.Batch(func() {\n\tfor i := 0; i < 3; i++ {\n\t\tdoc.Sketch.Point(V(float64(i), 1, 0))\n\t}\n\tfmt.Println(\"batched\")\n})\n" +
		"batched\n" +
		">>> len(doc.Active().Requests())\n7\n" +
		">>> for {\n\ttime.Sleep(time.Millisecond)\n}\nStopped.\n" +
		">>> for {\n}\nStopped.\n"
	for _, src := range batches {
		want += ">>> " + src + "\nStopped.\n"
	}
	if got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
	on(func() {
		if w.Busy || w.Prompt != ">>> " {
			t.Errorf("after the script was stopped the console is busy %v, with the prompt %q", w.Busy, w.Prompt)
		}
	})
	p.stop()
}

// The console keeps what was entered in its history file, which the
// next console reads; Tab completes from the interpreter's names, and
// Return on an unfinished statement goes on to another line. Shown to
// run a file, it doesn't run help(), which it runs when next shown.
func TestScriptConsoleReadline(t *testing.T) {
	t.Parallel()
	history := filepath.Join(t.TempDir(), "history")
	ss, p := newTestApp(t)
	ss.ScriptHistory = history
	w := shownConsole(t, ss, p)
	if len(w.History) != 0 {
		t.Errorf("a new history has %q", w.History)
	}
	w.Submit("x := doc.Groups()")
	w.Submit("for i := 0; i < 1; i++ {\n}")
	ev := w.Events()
	if start, got := ev.OnComplete("doc.Ske", 7); start != 4 || !slices.Contains(got, "Sketch") {
		t.Errorf("doc.Ske completes from %d to %q", start, got)
	}
	if _, got := ev.OnComplete("le", 2); !slices.Contains(got, "len(") {
		t.Errorf("le completes to %q", got)
	}
	if !ev.IsUnfinished("if x != nil {") || ev.IsUnfinished("x") {
		t.Error("unfinished statements aren't told from finished ones")
	}

	again, p2 := newTestApp(t)
	again.ScriptHistory = history
	again.Console().RunFile(filepath.Join(t.TempDir(), "missing.go"))
	w2 := p2.Consoles[0]
	if !w2.Visible || strings.Contains(w2.Text(), "help()") {
		t.Errorf("running a file showed %v: %q", w2.Visible, w2.Text())
	}
	want := []string{"x := doc.Groups()", "for i := 0; i < 1; i++ {\n}"}
	if !slices.Equal(w2.History, want) {
		t.Errorf("the next console's history is %q, want %q", w2.History, want)
	}
	again.Console().SetVisible(false)
	again.Console().SetVisible(true)
	if !strings.Contains(w2.Text(), ">>> help()\ndoc is the sketch.") {
		t.Errorf("shown again, the console has %q", w2.Text())
	}
	n := len(w2.Texts)
	again.Console().SetVisible(false)
	again.Console().SetVisible(true)
	if len(w2.Texts) != n {
		t.Errorf("help() ran again: %q", after(w2, n))
	}

	// A history that can't be written is said in the console.
	bad, p3 := newTestApp(t)
	bad.ScriptHistory = filepath.Join(history, "below a file")
	w3 := shownConsole(t, bad, p3)
	w3.Submit("1")
	if !strings.Contains(w3.Text(), "writing history") {
		t.Errorf("a history that can't be written: %q", w3.Text())
	}
}

// A library package changed while the console is open is read again at
// the next line that uses it: the console says so, as a notice and not
// an error, and keeps its variables.
func TestScriptConsoleLibraryReload(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	lib := t.TempDir()
	file := filepath.Join(lib, "gears", "gears.go")
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte("package gears\n\n"+text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("func Teeth() int { return 12 }")
	ss.SetScriptLibrary(lib)
	w := shownConsole(t, ss, p)
	w.Submit("import \"gears\"\nn := gears.Teeth()\ngears.Teeth()")

	n := len(w.Texts)
	write("func Teeth() int { return no }")
	w.Submit("gears.Teeth()")
	if got, want := after(w, n), ">>> gears.Teeth()\nerror: library package \"gears\": gears/gears.go:3:27: undefined: no\n"; got != want {
		t.Errorf("a broken library showed %q, want %q", got, want)
	}

	n = len(w.Texts)
	write("func Teeth() int { return 30 }")
	w.Submit("gears.Teeth() + n")
	if got := after(w, n); !strings.Contains(got, "Read again from the script library, as its files changed: gears.") || !strings.HasSuffix(got, "\n42\n") {
		t.Errorf("the library read again showed %q", got)
	}
	for _, text := range w.Texts[n:] {
		if text.Kind == platform.ConsoleError {
			t.Errorf("%q shows as an error", text.Text)
		}
	}
}
