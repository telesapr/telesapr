package script

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/internal/goid"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// lockedBuffer is an output that a script's goroutines may write to
// while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// printed is what b has once it is as it should be, or after a time that
// is long enough for it: a script's goroutines may print when it is over.
func (b *lockedBuffer) printed(is func(string) bool) string {
	for until := time.Now().Add(10 * time.Second); !is(b.String()) && time.Now().Before(until); {
		time.Sleep(time.Millisecond)
	}
	return b.String()
}

// consoleRaces skips a test under the race detector: a goroutine that
// runs on from one statement of a console to the next reads what the
// interpreter keeps of the console while that is compiled, whatever the
// goroutine was started with.
func consoleRaces(t *testing.T) {
	t.Helper()
	if fixtures.RaceDetector {
		t.Skip("the interpreter's goroutines race with the next statement of a console")
	}
}

// goDecls is what the goroutines of these tests run.
const goDecls = `
type goT struct{ n int }

func (t *goT) show(s string) { fmt.Print(s, t.n) }
func (t goT) take(o goT) { fmt.Print("took", o.n) }
func (t goT) val() { fmt.Print("val", t.n) }
func (t *goT) pair() (int, string) { return t.n, "p" }
func (t *goT) two(n int, s string) { fmt.Print("T", n, s) }
func (t *goT) fail() { panic(fmt.Sprint("fail", t.n)) }
func (t *goT) half(f float64) { fmt.Print(f / 2) }
func (t *goT) count(s string, xs ...int) { fmt.Print(s, len(xs)) }

type goFn struct{ f func() }

type goShower interface{ show(s string) }

type goCloser interface{ io.Closer }

type goInt struct{ n int }

func (i goInt) Close() error { fmt.Print("c", i.n); return nil }

type goW struct{}

func (goW) Write(b []byte) (int, error) { fmt.Print("W", len(b)); return len(b), nil }

type goErr struct{ s string }

func (e goErr) Error() string { return e.s }

type goLock struct{}

func (goLock) Lock() { fmt.Print("locked") }
func (goLock) Unlock() {}

type ownGo struct{}

func (ownGo) Go(f func()) { f() }

func goMany(xs ...int) { panic(fmt.Sprint("many ", len(xs))) }
func goBoom() { panic("boom") }
func goBad(s string) { panic("bad " + s) }
func goShow(e error) { fmt.Print(e.Error()) }
func goNum(n int) { fmt.Print(n) }
func goHalf(f float64) { fmt.Print(f / 2) }
func goNil(e error, p *goT, s []int) { fmt.Print(e == nil, p == nil, s == nil) }
func goCount(xs ...int) { fmt.Print(len(xs)) }
func goPair() (int, string) { return 1, "a" }
func goTwo(a int, b string) { fmt.Print(a, b) }
func goGen[T any](x T) { fmt.Print(x) }
func goRun(f func()) { f() }
`

// goForms run src, statements, as statements, as a whole program and in
// a package of the library. Each returns where it prints and its error.
func goForms(t *testing.T, src string) map[string]func() (*lockedBuffer, error) {
	t.Helper()
	lib := t.TempDir()
	if err := os.Mkdir(filepath.Join(lib, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	const imports = "\n\nimport (\n\t\"bytes\"\n\t\"context\"\n\t\"fmt\"\n\t\"io\"\n\t\"math\"\n\t\"strconv\"\n\t\"strings\"\n\t\"sync\"\n\t\"time\"\n)\n\nvar _ sync.Mutex\nvar _ io.Writer\nvar _ bytes.Buffer\nvar _, _, _, _, _ = time.Second, math.Pi, strings.Repeat, context.Background, strconv.Itoa\n"
	pkg := "package work" + imports + goDecls + "\nfunc Run() {\n" + src + "\n}\n"
	if err := os.WriteFile(filepath.Join(lib, "work", "work.go"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	forms := map[string]func() (*lockedBuffer, error){}
	if fixtures.RaceDetector && strings.Contains(src, "for ") && strings.Contains(src, "go func(") {
		// The interpreter writes to the variable a literal is in once the
		// literal has run, while the loop's next turn reads it.
		return forms
	}
	for name, text := range map[string]string{
		"statements":  goDecls + src,
		"a statement": goDecls + "_ = 0; func() {\n" + src + "\n}()",
		"a program":   "package main" + imports + goDecls + "\nfunc main() {\n" + src + "\n}\n",
		"a package":   "import \"work\"\nwork.Run()",
	} {
		if name == "statements" && fixtures.RaceDetector {
			continue // consoleRaces
		}
		forms[name] = func() (*lockedBuffer, error) {
			out := &lockedBuffer{}
			err := RunSource(t.Context(), Options{Host: newHost(), Stdout: out, Stderr: out, Library: lib}, "go.go", text)
			return out, err
		}
	}
	return forms
}

// A panic in a goroutine of a script, however it was started, stops the
// script and is its error; it used to end the program. What waits for
// the goroutine doesn't wait for ever.
func TestGoroutinePanic(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ src, want string }{
		{`go func() { panic("boom") }()`, "boom"},
		{`go func() { var p *goT; p.n = 1 }()`, "nil pointer"},
		{`go func() { xs := []int{1}; i := 3; xs[i] = 1 }()`, "index out of range"},
		{`go func() { goBoom() }()`, "boom"},
		{`go func() { goBad("x") }()`, "bad x"},
		{`s := "y"; go func(s string) { goBad(s) }(s)`, "bad y"},
		{`t := &goT{n: 1}; go func() { t.fail() }()`, "fail1"},
		{`b := struct{ t *goT }{&goT{n: 2}}; go func() { b.t.fail() }()`, "fail2"},
		{`n := -1; go func(n int) string { return strings.Repeat("x", n) }(n)`, "negative Repeat count"},
		{`go func() { goMany() }()`, "many 0"},
		{`f := func() { panic("var") }; go func() { f() }()`, "var"},
		{`g := func(n int) func() { return func() { panic(n) } }; go func() { g(37)() }()`, "37"},
		{`go func() { go func() { panic("inner") }() }()`, "inner"},
		{`start := func(i int) { go func(i int) { if i == 1 { panic("one") } }(i) }; for i := 0; i < 3; i++ { start(i) }`, "one"},
		{`time.AfterFunc(time.Millisecond, func() { panic("timer") })`, "timer"},
		{`time.AfterFunc(time.Millisecond, goBoom)`, "boom"},
		{`x := 1; go (func() { /* c */ if x == 1 { panic("paren") } })()`, "paren"},
		{`t := &goT{n: 3}; go goTwo(t.pair()); go func() { goBoom() }()`, "boom"},
		{`var wg sync.WaitGroup; go func() { wg.Done() }()`, "negative"},
		{`go (func(n int) { panic(n) })(7)`, "7"},
		{`go func(n int) struct{ n int } { panic("field") }(1)`, "field"},
		{`go func(n int) func(n int) int { panic("param") }(1)`, "param"},
		{`go func(Context int) context.Context { panic("sel") }(1)`, "sel"},
		{`go ((func() { panic("two") }))()`, "two"},
		{"go func() (struct {\n\ta int // one\n}, error) { panic(\"lines\") }()", "lines"},
		{"go func() (r struct {\n\ta int `x\ny`\n\tb string\n}) { r.a = 1; panic(\"struct\") }()", "struct"},
		{"go func() struct {\n\ta int\n} { panic(\"bare\") }()", "bare"},
		{`go func() (n int, err error) { defer func() { panic(n) }(); n = 3; return 4, nil }()`, "4"},
		{`var wg sync.WaitGroup; go func() { defer wg.Done(); wg.Add(0) }()`, "negative"},
		{`c := make(chan int); go func() { defer close(c); close(c) }()`, "close of closed channel"},
		{`go func() { defer func() { panic("again") }(); panic("first") }()`, "again"},
		{`go func(s string) { defer func() { panic("with " + s) }() }("it")`, "with it"},
		{`f := func() error { return goErr{"v"} }; e := f(); go func(e error) { panic("got " + e.Error()) }(e)`, "got v"},
		{`ctx, cancel := context.WithCancel(context.Background()); context.AfterFunc(ctx, goBoom); cancel()`, "boom"},
	} {
		for name, run := range goForms(t, c.src+"\nnever := make(chan int)\n<-never") {
			out, err := run()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %q: the error is %v, want one with %q; printed %q", name, c.src, err, c.want, out.String())
			}
		}
	}
}

// A panic of a function sync.WaitGroup.Go runs comes out of Wait, where
// the script can recover it.
func TestGoroutinePanicWaitGroup(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ src, want string }{
		{`var wg sync.WaitGroup; wg.Go(goBoom); wg.Wait()`, "boom"},
		{`var wg sync.WaitGroup; wg.Go(func() { panic("lit") }); wg.Wait()`, "lit"},
		{`wg := &sync.WaitGroup{}; wg.Go(goBoom); wg.Wait()`, "boom"},
		{`c := make(chan int); var wg sync.WaitGroup; wg.Go(goBoom); wg.Go(func() { <-c }); wg.Wait()`, "boom"},
		{`var wg sync.WaitGroup; wg.Go(func() { defer wg.Done(); _ = 1 }); for { wg.Wait(); time.Sleep(time.Millisecond) }`, "negative"},
	} {
		for name, run := range goForms(t, c.src) {
			if out, err := run(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %q: the error is %v, want one with %q; printed %q", name, c.src, err, c.want, out.String())
			}
		}
	}
	const recovered = `var wg sync.WaitGroup
wg.Go(goBoom)
_ = 0; func() { defer func() { fmt.Print("got ", recover() != nil) }(); wg.Wait() }()
wg.Wait()
fmt.Print(" again")`
	for name, run := range goForms(t, recovered) {
		if out, err := run(); err != nil || !strings.Contains(out.String(), "got true again") {
			t.Errorf("%s: printed %q, %v", name, out.String(), err)
		}
	}
}

// Goroutines that don't panic run as they did: what is put into a go
// statement changes neither the values its call gets nor when they are
// worked out.
func TestGoroutineForms(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ src, want string }{
		{`t := &goT{n: 4}; go t.show("m")`, "m4"},
		{`t := goT{n: 4}; go t.val()`, "val4"},
		{`go fmt.Print("hello ", 1, nil)`, "hello 1 <nil>"},
		{`i := 1; go func(n int) { fmt.Print(n) }(i); i = 2; _ = i`, "1"},
		{`i := 1; go goNum(i); i = 2; _ = i`, "1"},
		{`go goNum(1 + 2)`, "3"},
		{`go goHalf(3)`, "1.5"},
		{`go goHalf(2*3)`, "3"},
		{`const k = 3; go goHalf(k)`, "1.5"},
		{`const k = 3; go goHalf(-k*2)`, "-3"},
		{`go goHalf(math.MaxInt8)`, "63.5"},
		{`go goNil(nil, nil, nil)`, "true true true"},
		{`x := []int{}; go goNil(nil, nil, x)`, "true true false"},
		{`go goShow(goErr{"mine"})`, "mine"},
		{`go goCount(4, 5, 6)`, "3"},
		{`go goCount()`, "0"},
		{`xs := []int{1, 2}; go goCount(xs...)`, "2"},
		{`go goTwo(goPair())`, "1a"},
		{`g := goPair; go goTwo(g())`, "1a"},
		{`go goGen(5)`, "5"},
		{`go goGen[int](5)`, "5"},
		{`go goRun(func() { fmt.Print("ran") })`, "ran"},
		{"go goShow(\n\tgoErr{\"mine\"}, // whose\n)", "mine"},
		{"n := 1\ngo goTwo(\n\tn, /* a, b) */\n\t\"b\", /* the end */\n)", "1b"},
		{"go /* now */ goNum /* this */ ( /* one */ 1 /* , */ )", "1"},
		{`i := 0; L: go goNum(7); i++; if i < 2 { goto L }`, "77"},
		{`switch { case true: go goNum(7) }`, "7"},
		{`if n := 8; n > 1 { go goNum(n) }`, "8"},
		{`c := make(chan int); go close(c); <-c; fmt.Print("closed")`, "closed"},
		{`wg := &sync.WaitGroup{}; wg.Add(1); go wg.Done(); wg.Wait(); fmt.Print("ptr")`, "ptr"},
		{`mk := func() *sync.WaitGroup { return new(sync.WaitGroup) }; go mk().Wait(); fmt.Print("call")`, "call"},
		{`f := func(m *sync.Mutex) { go m.Unlock() }; var mu sync.Mutex; mu.Lock(); f(&mu); mu.Lock(); fmt.Print("param")`, "param"},
		{`ts := []*goT{{1}, {2}, {3}}; i := 1; go ts[i].show("i"); i = 9; _ = i`, "i2"},
		{`ts := map[string][]goT{"a": {{1}, {2}}}; k := "a"; go ts[k][1].show("m"); k = "b"; _ = k`, "m2"},
		{`n := 0; next := func() *goT { n++; return &goT{n} }; go next().show("n"); if n != 1 { fmt.Print("late") }`, "n1"},
		{`fs := []func(int){goNum}; i := 0; go fs[i](4); i = 9; _ = i`, "4"},
		{`t := &goT{n: 4}; go (*t).val()`, "val4"},
		{`var l sync.Locker = goLock{}; go l.Lock()`, "locked"},
		{`m := map[int]int{1: 1}; go delete(m, 1); fmt.Print("deleted")`, "deleted"},
		{`go func() { defer func() { fmt.Print("own:", recover()) }(); panic("p") }()`, "own:p"},
		{`_ = 0; func() { defer func() { fmt.Print("outer:", recover()) }(); ownGo{}.Go(func() { panic("p") }) }()`, "outer:p"},
		{`var wg sync.WaitGroup; start := func() { go func() { defer wg.Done() }() }; for i := 0; i < 4; i++ { wg.Add(1); start() }; wg.Wait(); fmt.Print("all")`, "all"},
		{`wg := new(sync.WaitGroup); wg.Add(1); go func(w *sync.WaitGroup) { w.Done() }(wg); wg.Wait(); fmt.Print("done")`, "done"},
		{`type S struct { sync.WaitGroup; n int }; s := &S{}; s.Add(1); go s.Done(); s.Wait(); fmt.Print("in")`, "in"},
		{`time.AfterFunc(time.Millisecond, func() { fmt.Print("late") })`, "late"},
		{`f := func() *sync.WaitGroup { return new(sync.WaitGroup) }; wg := f(); wg.Add(1); go wg.Done(); wg.Wait(); fmt.Print("made")`, "made"},
		{`t := time.AfterFunc(time.Hour, goBoom); fmt.Print(t.Stop())`, "true"},
		// What the review of the first version of this found.
		{`go fmt.Print(strings.Cut("a=b", "="))`, "abtrue"},
		{`f := func() (int, string) { return 1, "a" }; go fmt.Print(f())`, "1a"},
		{`t := &goT{n: 4}; go goTwo(t.pair())`, "4p"},
		{`t := &goT{n: 4}; go t.two(t.pair())`, "T4p"},
		{`_ = 0; func() { defer func() { go fmt.Print("rec ", recover()) }(); panic("p") }()`, "rec p"},
		{`p := &goFn{func() { fmt.Print("one") }}; go p.f(); p = &goFn{func() { fmt.Print("two") }}; _ = p`, "one"},
		{`x := 1; go (func() { /* c */ if x == 1 { fmt.Print("paren") } })()`, "paren"},
		{`fs := []func(int){goNum}; i := 0; go fs[i /* it */](4)`, "4"},
		{`ts := []*goT{{1}, {2}}; i := 1; go ts[ /* at */ i /* it */ ].show( /* a */ "i" /* b */ )`, "i2"},
		{`var c fmt.Stringer = time.Second; go c.String(); go fmt.Print(c)`, "1s"},
		{`var w io.Writer = goW{}; go w.Write([]byte("ab"))`, "W2"},
		{`r, w := io.Pipe(); go w.Write([]byte(strconv.Itoa(5))); b := make([]byte, 4); n, _ := r.Read(b); fmt.Print(string(b[:n]))`, "5"},
		{`const k = 3; t := &goT{n: 1}; go t.half(k)`, "1.5"},
		{`xs := []int{1, 2}; t := &goT{n: 1}; go t.count("c", xs...)`, "c2"},
		// What the review of the second version of this found.
		{`type job struct{ Done bool }; wg := &sync.WaitGroup{}; wg.Add(1); go wg.Done(); wg.Wait(); fmt.Print("field")`, "field"},
		{`n := func() int { return 1 }; wg := &sync.WaitGroup{}; go wg.Add(n()); fmt.Print("add")`, "add"},
		{`f := func() []byte { return []byte("hi") }; r, w := io.Pipe(); go w.Write(f()); b := make([]byte, 4); n, _ := r.Read(b); fmt.Print(n)`, "2"},
		{`t := goT{n: 4}; go goT.val(t)`, "val4"},
		{`t := &goT{n: 4}; go (*goT).show(t, "e")`, "e4"},
		{`t := &goT{n: 4}; go t.show("lib/*/")`, "lib/*/4"},
		{`m := map[string]*goT{"x*/": {5}}; go m["x*/"].show("k")`, "k5"},
		{`go goGen("a*/b")`, "a*/b"},
		{`f := func(h func()) int { h(); return 1 }; go goGen(f(func() { c := make(chan int); go func() { fmt.Print("in"); close(c) }(); <-c }))`, "in1"},
		{`n := 2; t := &goT{n: 1}; go t.two(1<<n, "s")`, "T4s"},
		{`f := func() { for i := 1; i < 3; i++ { i := i; c := make(chan int); go func() { time.Sleep(time.Millisecond); fmt.Print(i); close(c) }(); if i == 2 { <-c } else { <-c }; time.Sleep(5 * time.Millisecond) } }; f()`, "12"},
		{`f := func() (s int) { go func() (n int, e error) { defer func() { fmt.Print(n) }(); return 7, nil }(); return 1 }; f()`, "7"},
		{`_ = 0; func() { defer func() { go func(v any) { fmt.Print("lit ", v) }(recover()) }(); panic("p") }()`, "lit p"},
		// What the review of the third version of this found.
		{`var e error = goErr{"b"}; go fmt.Print("failed: ", e)`, "failed: {b}"},
		{`var e error; e = goErr{"c"}; go fmt.Printf("%v", e)`, "{c}"},
		{`var e, g error = goErr{"d"}, nil; go fmt.Print(g, e)`, "<nil> {d}"},
		{`f := func(n int, x ...any) { fmt.Print(n, len(x)) }; var e error = goErr{"e"}; go f(1, e, e)`, "1 2"},
		{`var e error = goErr{"f"}; go func(x any) { fmt.Print(x) }(e)`, "{f}"},
		{`t := goT{n: 1}; t = goT{n: 2}; go t.take(t)`, "took2"},
		// And of the fourth: what the interpreter gives a function, and can't
		// put in a variable.
		{`t := goErr{"a"}; t = goErr{"b"}; go goShow(t)`, "b"},
		{`t := goErr{"a"}; t = goErr{"b"}; go func(e error) { fmt.Print(e.Error()) }(t)`, "b"},
		{"t := goT{n: 1}; go t.take(goT{n: - -1 *\n\t3})", "took3"},
		{`go func() { x := 1; go func() { x++; fmt.Print(x) }() }()`, "2"},
		// And of the fifth.
		{`f := func(n int) { go func(int) { x := n; fmt.Print("a", x) }(n) }; f(4)`, "a4"},
		{`go func(int, ...string) { s := "hi"; fmt.Print(s) }(1, "a", "b")`, "hi"},
		{`var i goShower = &goT{n: 8}; go i.show("i"); time.Sleep(20 * time.Millisecond); i = &goT{n: 9}`, "i8"},
		{`var i goCloser = goInt{1}; go i.Close(); time.Sleep(20 * time.Millisecond); i = goInt{2}`, "c1"},
		{`go func() {go func() {fmt.Print("in")}()}()`, "in"},
		{`type vec struct{ x int }; go func(vec *vec) *vec { fmt.Print(vec.x); return vec }(&vec{3})`, "3"},
		{`go func(time *time.Time) *time.Time { fmt.Print(time == nil); return time }(nil)`, "true"},
		// And of the sixth.
		{`type h struct{ wg *sync.WaitGroup }; a := []*h{{&sync.WaitGroup{}}, {&sync.WaitGroup{}}}; for _, x := range a { x.wg.Add(1); go x.wg.Done() }; for _, x := range a { x.wg.Wait() }; fmt.Print("each")`, "each"},
		{`type h struct{ t *goT }; x := &h{&goT{n: 1}}; go x.t.val(); time.Sleep(20 * time.Millisecond); x = &h{&goT{n: 2}}`, "val1"},
		{`go func() (n int, s string) { n = 2; fmt.Print(n, s, "r"); return 3, "x" }()`, "2r"},
		{`t := &goT{n: 5}; go func() {go t.val()}()`, "val5"},
		{`go func() {go goCount()}()`, "0"},
		{`go func() { for { break }; if true { return }; fmt.Print("never") }(); fmt.Print("left")`, "left"},
		{`type flag bool; n := 2; f := func(b flag) { fmt.Print(b) }; go f(n == 2)`, "true"},
		{`f := func() error { return goErr{"v"} }; e := f(); go goShow(e)`, "v"},
		{`_, err := strconv.Atoi("q"); go func(e error) { fmt.Print(e != nil) }(err)`, "true"},
		{`go func() int { fmt.Print("res"); return 1 }()`, "res"},
		{`for i := 0; i < 3; i++ { c := make(chan int); go func(n int) { fmt.Print(n); close(c) }(i); <-c; time.Sleep(5 * time.Millisecond) }`, "012"},
		{`var wg sync.WaitGroup; var mu sync.Mutex; sum := 0; add := func(n int) { mu.Lock(); sum += n; mu.Unlock(); wg.Done() }; for i := 0; i < 8; i++ { wg.Add(1); go add(i) }; wg.Wait(); fmt.Print(sum)`, "28"},
		{`var wg sync.WaitGroup; var mu sync.Mutex; sum := 0; add := func(i int) { wg.Go(func() { mu.Lock(); defer mu.Unlock(); sum += i }) }; for i := 0; i < 8; i++ { add(i) }; wg.Wait(); fmt.Print(sum)`, "28"},
	} {
		for name, run := range goForms(t, c.src) {
			buf, err := run()
			out := buf.printed(func(got string) bool {
				// The interpreter says each place of the library a panic
				// passes, recovered or not.
				return got == c.want || name == "a package" && strings.HasSuffix(got, "\n"+c.want)
			})
			if name == "a package" {
				out = out[strings.LastIndex(out, "\n")+1:]
			}
			if err != nil || out != c.want {
				t.Errorf("%s: %q printed %q, %v; want %q", name, c.src, out, err, c.want)
			}
		}
	}
}

// The goroutines of a loop each get their own values, however soon those
// before them end: the interpreter writes to what it shares between them.
func TestGoroutineLoop(t *testing.T) {
	t.Parallel()
	n := 20000
	if testing.Short() || fixtures.RaceDetector {
		n = 2000
	}
	sum := n * (n - 1) / 2
	for _, c := range []struct {
		stmt string
		want int
		// races is whether the interpreter reads or writes, on its own, what
		// the next turn changes: the variable a method is called on.
		races bool
	}{
		{"go add(i)", sum, false},
		{"f := add; go f(i)", sum, false},
		{"go one()", n, false},
		{"f := fs[i%2]; go f()", n, false},
		{"go fs[i%2]()", n, false},
		{"t := ts[i%2]; go t.one()", n, true},
		{"var o summer = num{i}; go o.sum()", sum, true},
		{"var o outer = num{i}; go o.sum()", sum, true},
		{"t := ts[i%2]; go t.add(i)", sum, true},
		{"start(i)", sum, false},
		{"startResult(i)", sum, false},
	} {
		stmt := c.stmt
		if c.races && fixtures.RaceDetector {
			continue
		}
		src := fmt.Sprintf("package main\n\nimport (\n\"fmt\"\n\"sync\"\n\"time\"\n)\n\nvar mu sync.Mutex\nvar sum, count int\n\ntype T struct{ n int }\n\nfunc (t *T) add(n int) { add(n) }\n\nfunc (t *T) one() { add(1) }\n\nfunc one() { add(1) }\n\ntype summer interface{ sum() }\n\ntype outer interface{ summer }\n\ntype num struct{ n int }\n\nfunc (n num) sum() { add(n.n) }\n\nvar fs = []func(){one, one}\n\nfunc start(n int) { go func(n int) { add(n) }(n) }\n\nfunc startResult(n int) { go func(n int) int { add(n); return n }(n) }\n\nvar ts = []*T{{1}, {2}}\n\nfunc add(n int) { mu.Lock(); sum += n; count++; mu.Unlock() }\n\nfunc done() int { mu.Lock(); defer mu.Unlock(); return count }\n\n"+
			"func main() {\nfor i := 0; i < %d; i++ {\n%s\n}\nfor done() < %d { time.Sleep(time.Millisecond) }\nfmt.Print(sum)\n}\n", n, stmt, n)
		var out lockedBuffer
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		err := RunSource(ctx, Options{Host: newHost(), Stdout: &out, Stderr: &out}, "f.go", src)
		cancel()
		if want := fmt.Sprint(c.want); err != nil || out.String() != want {
			t.Errorf("%s: the sum is %q, %v; want %s", stmt, out.String(), err, want)
		}
	}
}

// The error of a goroutine says where the go statement is that started
// it, in the source as it was written.
func TestGoroutinePanicPlace(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	const never = "\nnever := make(chan int)\n<-never"
	for name, c := range map[string]struct{ src, want string }{
		"a program": {
			"package main\n\nfunc work() {\n\tpanic(1)\n}\n\nfunc main() {\n\tx := 1; _ = x; go func() { work() }()" + never + "\n}\n",
			"f.go:8:17: ",
		},
		"statements":      {"x := 1\n\nfunc work() { panic(x) }\n\nx = 2; go func() { work() }()" + never, "f.go:5:8: "},
		"in a loop":       {"x := 1\nfor i := 0; i < 1; i++ {\n\tgo func() { panic(x) }()\n}" + never, "f.go:3:2: "},
		"a split line":    {"\nconst n = 3; go func() { panic(n) }()" + never, "f.go:2:14: "},
		"keys before it":  {"gs := doc.Groups()\nns := []string{gs[0].Name()}; go func() { panic(ns) }()" + never, "f.go:2:31: "},
		"a block":         {"const n = 3; for i := 0; i < 1; i++ { go func() { panic(n) }() }" + never, "f.go:1:39: "},
		"a typed value":   {"var n string =\n doc.Groups()[func() int {\n go func() { panic(5) }(); <-make(chan int); return 0 }()].Name()", "f.go:3:2: "},
		"on its line":     {"var n string = doc.Groups()[func() int { go func() { panic(5) }(); <-make(chan int); return 0 }()].Name()", "f.go:1:42: "},
		"two on one line": {"go func() {}(); go func() { panic(1) }()" + never, "f.go:1:17: "},
	} {
		err := RunSource(t.Context(), Options{Host: newHost()}, "f.go", c.src)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) || !strings.Contains(err.Error(), "\n    ") {
			t.Errorf("%s: the error is %q, want it at %s with its line", name, err, c.want)
		}
	}

	lib := t.TempDir()
	if err := os.Mkdir(filepath.Join(lib, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(lib, "work", "work.go")
	run := func(pkg string) error {
		if err := os.WriteFile(file, []byte(pkg), 0o644); err != nil {
			t.Fatal(err)
		}
		return RunSource(t.Context(), Options{Host: newHost(), Library: lib}, "f.go", "import \"work\"\nwork.Run()"+never)
	}
	if err := run("package work\n\nfunc Run() {\n\tgo func() { panic(1) }()\n}\n"); err == nil || !strings.HasPrefix(err.Error(), "work/work.go:4:2: ") {
		t.Errorf("a package: the error is %v, want it at work/work.go:4:2", err)
	}
	// An error the interpreter finds after a go statement on its line.
	if err := run("package work\n\nfunc Run() {\n\tgo func() {}(); undefinedName()\n}\n"); err == nil || !strings.Contains(err.Error(), "work/work.go:4:18") {
		t.Errorf("a package: the error is %v, want it at work/work.go:4:18", err)
	}
}

// An error after a go statement on its line keeps its place.
func TestGoroutineErrorPlace(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"go func() {}(); undefinedName()",
		"x := 1; go fmt.Sprint(x, 2); undefinedName()",
		"x := 1; m := map[int]*strings.Builder{1: {}}; go m[x].WriteString(\"a\"); undefinedName()",
		"go fmt.Print(1 +\n\t2); undefinedName()",
		"x := 1; go fmt.Print((\n\nx))\nundefinedName()",
		"b := &strings.Builder{}; go b.WriteString(\"a\" +\n\t\"b\")\nundefinedName()",
		"m := map[string]*strings.Builder{\"ab\": {}}; go m[\"a\" +\n\t\"b\"].Reset()\nundefinedName()",
	} {
		want := strings.Index(src[strings.LastIndex(src, "\n")+1:], "undefinedName") + 1
		for name, text := range map[string]string{
			"statements": src,
			"a program":  "package main\nimport (\n\"fmt\"\n\"strings\"\n)\nvar _, _ = fmt.Sprint, strings.Repeat\nfunc main() {\n" + src + "\n}\n",
		} {
			err := RunSource(t.Context(), Options{Host: newHost()}, "f.go", text)
			serr, ok := errors.AsType[*Error](err)
			if !ok || serr.Col != want || !strings.Contains(serr.Source, "undefinedName") {
				t.Errorf("%s: %q: the error is %v, want it at column %d", name, src, err, want)
			}
		}
	}
}

// A Go of a package of the library's, and a panic there, are what they
// are, whatever else has the package's name.
func TestGoroutineLibraryGo(t *testing.T) {
	t.Parallel()
	lib := t.TempDir()
	if err := os.Mkdir(filepath.Join(lib, "pool"), 0o755); err != nil {
		t.Fatal(err)
	}
	const pkg = "package pool\n\nfunc Go(f func(int)) { f(7) }\n\nfunc Boom() { go func() { boom() }() }\n\nfunc boom() { panic(\"boom\") }\n"
	if err := os.WriteFile(filepath.Join(lib, "pool", "pool.go"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	const program = "package main\n\nimport (\n\t\"fmt\"\n\t\"pool\"\n)\n\nfunc size() int { pool := 3; return pool }\n\nfunc main() {\n\tpool.Go(func(i int) { fmt.Print(i, size()) })\n"
	var out lockedBuffer
	opts := Options{Host: newHost(), Stdout: &out, Stderr: &out, Library: lib}
	if err := RunSource(t.Context(), opts, "f.go", program+"}\n"); err != nil || out.String() != "7 3" {
		t.Errorf("the program printed %q, %v; want 7 3", out.String(), err)
	}
	err := RunSource(t.Context(), opts, "f.go", program+"\tpool.Boom()\n\t<-make(chan int)\n}\n")
	if err == nil || !strings.HasPrefix(err.Error(), "pool/pool.go:5:15: ") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("the error is %v, want the panic at pool/pool.go:5:15", err)
	}
}

// A panic as a go statement works out what it calls and gives is the
// script's, where the statement is.
func TestGoroutineArgumentPanics(t *testing.T) {
	t.Parallel()
	for _, stmt := range []string{"go bad(xs[4])", "go func(n int) {}(xs[4])", "go fs[4]()", "go ts[4].m()"} {
		src := "package main\n\ntype T struct{}\n\nfunc (t *T) m() {}\n\nfunc bad(n int) {}\n\nfunc main() {\n\txs, fs, ts := []int{1}, []func(){}, []*T{}\n\t_, _, _ = xs, fs, ts\n\t" + stmt + "\n}\n"
		err := RunSource(t.Context(), Options{Host: newHost(), Stderr: &lockedBuffer{}}, "f.go", src)
		if err == nil || !strings.HasPrefix(err.Error(), "f.go:12:2: ") || !strings.Contains(err.Error(), "index out of range") {
			t.Errorf("%s: the error is %v, want the index at f.go:12:2", stmt, err)
		}
		src = "type T struct{}\nfunc (t *T) m() {}\nfunc bad(n int) {}\nxs, fs, ts := []int{1}, []func(){}, []*T{}\n_, _, _ = xs, fs, ts\n" + stmt + "\n"
		err = RunSource(t.Context(), Options{Host: newHost(), Stderr: &lockedBuffer{}}, "f.go", src)
		if err == nil || !strings.HasPrefix(err.Error(), "f.go:6:") || !strings.Contains(err.Error(), "index out of range") {
			t.Errorf("%s as a statement: the error is %v, want the index on line 6", stmt, err)
		}
	}
}

// The place of a program's error isn't that of a goroutine's panic that
// the program recovered.
func TestGoroutinePanicOther(t *testing.T) {
	t.Parallel()
	const program = "package main\n\nimport \"sync\"\n\nfunc main() {\n\tvar wg sync.WaitGroup\n\twg.Go(func() { panic(\"job\") })\n"
	for _, c := range []struct{ src, want, text string }{
		{program + "\tfunc() {\n\t\tdefer func() { _ = recover() }()\n\t\twg.Wait()\n\t}()\n\txs := []int{}\n\t_ = xs[3]\n}\n", "f.go:13:2: ", "index out of range"},
		{program + "\twg.Wait()\n}\n", "f.go:8:2: ", "job"},
	} {
		err := RunSource(t.Context(), Options{Host: newHost(), Stderr: &lockedBuffer{}}, "f.go", c.src)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) || !strings.Contains(err.Error(), c.text) {
			t.Errorf("the error is %v, want %s%s", err, c.want, c.text)
		}
	}
}

// A goroutine that panics after its script is over is only told of: it
// neither fails nor stops what runs then.
func TestGoroutinePanicAfterScript(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	for name, start := range map[string]string{
		"go":                       "go func() { time.Sleep(50 * time.Millisecond); panic(\"late\") }()",
		"a go of it":               "go func() { time.Sleep(50 * time.Millisecond); go func() { panic(\"late\") }() }()",
		"one called":               "func later() { go func() { panic(\"late\") }() }\ngo func() { time.Sleep(50 * time.Millisecond); later() }()",
		"its timer":                "go func() { time.Sleep(50 * time.Millisecond); time.AfterFunc(time.Millisecond, func() { panic(\"late\") }) }()",
		"a Go's":                   "var wg sync.WaitGroup\nwg.Go(func() { time.Sleep(50 * time.Millisecond); go func() { panic(\"late\") }() })",
		"a go's, with an argument": "func work(n int) { time.Sleep(50 * time.Millisecond); go func() { panic(\"late\") }() }\ngo work(1)",
		"a WaitGroup's method":     "var group sync.WaitGroup\nstart := group.Go\nstart(func() { time.Sleep(50 * time.Millisecond); go func() { panic(\"late\") }(); time.Sleep(50 * time.Millisecond) })",
		"AfterFunc":                "time.AfterFunc(50*time.Millisecond, func() { panic(\"late\") })",
	} {
		var out lockedBuffer
		e, err := New(Options{Host: newHost(), Stdout: &out, Stderr: &out})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Run(t.Context(), "first", start); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := e.Run(t.Context(), "second", "for i := 0; i < 200; i++ { time.Sleep(time.Millisecond) }\nkept := 5"); err != nil {
			t.Errorf("%s: the script that ran when an earlier one's goroutine panicked failed: %v", name, err)
		}
		if got := out.String(); strings.Count(got, "panic: late") != 1 {
			t.Errorf("%s: the panic was told as %q, want it once", name, got)
		}
		if shown, err := e.Run(t.Context(), "third", "kept + 1"); err != nil || shown != "6" {
			t.Errorf("%s: after it the console shows %q, %v; want 6", name, shown, err)
		}
	}
}

// A package of the library is initialized once, whatever go statements
// it and the program that imports it have.
func TestGoroutineLibraryOnce(t *testing.T) {
	t.Parallel()
	lib := t.TempDir()
	if err := os.Mkdir(filepath.Join(lib, "ini"), 0o755); err != nil {
		t.Fatal(err)
	}
	const pkg = "package ini\n\nimport \"fmt\"\n\nconst K = 3\n\nvar X = load()\n\nfunc load() int { fmt.Print(\"loaded \"); go half(K); return 1 }\n\nfunc half(f float64) {}\n"
	if err := os.WriteFile(filepath.Join(lib, "ini", "ini.go"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		"package main\n\nimport \"ini\"\n\nfunc half(f float64) {}\n\nfunc main() { go half(ini.K) }\n",
		"package main\n\nimport \"ini\"\n\n// go\nfunc main() { _ = ini.X; undefinedName() }\n",
	} {
		var out lockedBuffer
		_ = RunSource(t.Context(), Options{Host: newHost(), Stdout: &out, Stderr: &out, Library: lib}, "f.go", src)
		if got := out.String(); strings.Count(got, "loaded") != 1 {
			t.Errorf("%q printed %q, want loaded once", src, got)
		}
	}
}

// Help knows what scripts have in place of Go's own for what it is.
func TestGoroutineHelp(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"help(time.AfterFunc)":                    "waits for the duration to elapse",
		"help(context.AfterFunc)":                 "arranges to call f",
		"var wg sync.WaitGroup\nhelp(&wg)":        "type sync.WaitGroup struct",
		"import \"context\"\nhelp(time.NewTimer)": "NewTimer creates",
	} {
		if out := console(t, newHost(), strings.Split(src, "\n")...); !strings.Contains(out, want) {
			t.Errorf("%q printed %q, want %q in it", src, out, want)
		}
	}
}

// A console goes on after a goroutine of its script failed.
func TestGoroutinePanicConsole(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	out := console(t, newHost(), `func() { go func() { panic("boom") }(); <-make(chan int) }()`, "1 + 1")
	if !strings.Contains(out, "boom") || !strings.Contains(out, "2") {
		t.Errorf("the console shows %q, want the panic and then 2", out)
	}
	out = console(t, newHost(), `func start() { go func() {}(); go func() { panic("boom") }(); <-make(chan int) }`, "func() { start() }()")
	if !strings.Contains(out, "1:32: ") || !strings.Contains(out, "func start()") {
		t.Errorf("the console shows %q, want the go statement's place and line", out)
	}
}

// os.Exit in a goroutine ends the script, as it ends a program.
func TestGoroutineExit(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	for _, src := range []string{
		"go func() { os.Exit(3) }()\n<-make(chan int)",
		"var wg sync.WaitGroup\nwg.Go(func() { os.Exit(3) })\nwg.Wait()",
	} {
		err := RunSource(t.Context(), Options{Host: newHost()}, "exit.go", src)
		if code, ok := errors.AsType[Exit](err); !ok || code != 3 {
			t.Errorf("%q: the error is %v, want exit status 3", src, err)
		}
	}
}

// A script that is stopped is stopped, whatever its goroutines do.
func TestGoroutineStopped(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := RunSource(ctx, Options{Host: newHost()}, "stop.go", "go func() { for { time.Sleep(time.Millisecond) } }()\n<-make(chan int)")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the error is %v, want the deadline's", err)
	}
}

// lateHost is a host whose Run, once armed, waits for late to be closed
// and panics.
type lateHost struct {
	api.Host
	armed         atomic.Bool
	entered, late chan struct{}
}

func (h *lateHost) Run(fn func()) {
	if h.armed.CompareAndSwap(true, false) {
		close(h.entered)
		<-h.late
		panic("too late")
	}
	h.Host.Run(fn)
}

// loopHost is a host whose Run runs functions on a goroutine of its own,
// as the window does.
type loopHost struct {
	api.Host
	loop chan func()
	id   atomic.Int64
}

func newLoopHost(t *testing.T) *loopHost {
	h := &loopHost{Host: newHost(), loop: make(chan func())}
	var over sync.WaitGroup
	over.Go(func() {
		h.id.Store(goid.Current())
		for fn := range h.loop {
			fn()
		}
	})
	t.Cleanup(func() { close(h.loop); over.Wait() })
	return h
}

func (h *loopHost) Run(fn func()) {
	if goid.Current() == h.id.Load() {
		h.Host.Run(fn)
		return
	}
	done := make(chan struct{})
	h.loop <- func() { defer close(done); h.Host.Run(fn) }
	<-done
}

// A script has the document's host itself, with all it can do.
func TestGoroutineHost(t *testing.T) {
	t.Parallel()
	h := newLoopHost(t)
	e, err := New(Options{Host: h})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Doc().Host(); got != api.Host(h) {
		t.Errorf("the document's host is a %T", got)
	}
}

// What a goroutine of an earlier script starts in a function that the
// window's loop runs is of that script, not of the one that runs.
func TestGoroutinePanicFromLoop(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	var out lockedBuffer
	e, err := New(Options{Host: newLoopHost(t), Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	const late = `go func() { time.Sleep(50 * time.Millisecond); doc.Batch(func() { go func() { panic("late") }() }) }()`
	if _, err := e.Run(t.Context(), "first", late); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), "second", "for i := 0; i < 150; i++ { time.Sleep(time.Millisecond) }"); err != nil {
		t.Errorf("the script that ran when an earlier one's goroutine panicked failed: %v", err)
	}
	if got := out.printed(func(got string) bool { return strings.Contains(got, "late") }); !strings.Contains(got, "late") {
		t.Errorf("the panic was told as %q", got)
	}
	// It may be the running script's, too, which isn't known: only a first
	// script is stopped for it.
	if _, err := e.Run(t.Context(), "third", `doc.Batch(func() { go func() { panic("now") }() }); time.Sleep(50 * time.Millisecond)`); err != nil {
		t.Errorf("the script whose goroutine panicked ended with %v", err)
	}
	if got := out.printed(func(got string) bool { return strings.Contains(got, "now") }); !strings.Contains(got, "now") {
		t.Errorf("the panic was told as %q", got)
	}
	err = RunSource(t.Context(), Options{Host: newLoopHost(t), Stderr: &out}, "f.go", `doc.Batch(func() { go func() { panic("now") }() }); <-make(chan int)`)
	if err == nil || !strings.Contains(err.Error(), "now") {
		t.Errorf("the first script ended with %v", err)
	}
}

// A goroutine that is in a call when its script is stopped may panic
// after that, when the interpreter runs none of its deferred calls.
func TestGoroutinePanicAfterStop(t *testing.T) {
	t.Parallel()
	consoleRaces(t)
	for _, start := range []string{
		"go func() { doc.Groups() }()",
		"go func(n int) { doc.Groups() }(1)",
		"show := func() { doc.Groups() }\ngo func() { show() }()",
	} {
		host := &lateHost{Host: newHost(), entered: make(chan struct{}), late: make(chan struct{})}
		var out lockedBuffer
		e, err := New(Options{Host: host, Stdout: &out, Stderr: &out})
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		go func() {
			<-host.entered
			stop()
		}()
		host.armed.Store(true)
		if _, err := e.Run(ctx, "first", start+"\n<-make(chan int)"); err == nil {
			t.Errorf("%q: the script wasn't stopped", start)
		}
		close(host.late)
		if got := out.printed(func(got string) bool { return strings.Contains(got, "too late") }); !strings.Contains(got, "too late") {
			t.Errorf("%q: the panic was told as %q", start, got)
		}
	}
}

// Each Wait of a WaitGroup that waits ends with the panic of a function
// of it, and none returns before the count is zero; the group can be used
// again after.
func TestWaitGroup(t *testing.T) {
	t.Parallel()
	waited := func(g *WaitGroup) chan any {
		out := make(chan any, 1)
		go func() {
			defer func() { out <- recover() }()
			g.Wait()
		}()
		return out
	}
	waits := func(g *WaitGroup) {
		for {
			g.mu.Lock()
			is := g.waiting != nil
			g.mu.Unlock()
			if is {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}

	var g WaitGroup
	hold := make(chan struct{})
	g.Go(func() { <-hold })
	first := waited(&g)
	waits(&g)
	// A Go called when a Wait waits already.
	g.Go(func() { panic("x") })
	if got := <-first; got == nil || !strings.Contains(fmt.Sprint(got), "panic: x") {
		t.Errorf("the Wait ended with %v, want the panic", got)
	}
	second := waited(&g)
	waits(&g)
	select {
	case got := <-second:
		t.Errorf("a Wait ended with %v before the count was zero", got)
	default:
	}
	close(hold)
	if got := <-second; got != nil {
		t.Errorf("the next Wait ended with %v, want nothing", got)
	}

	for range 200 {
		g.Go(func() { panic("y") })
		if got := <-waited(&g); got == nil {
			t.Fatal("a group used again loses a panic")
		}
		for range 5 {
			g.Add(1)
			g.Done()
		}
		g.Wait()
	}
	// The count is zero, and a Wait may end, before Go finds that the
	// function has called Done too.
	g.Go(g.Done)
	for failed := false; !failed; time.Sleep(time.Millisecond) {
		g.mu.Lock()
		failed = g.panicked != nil
		g.mu.Unlock()
	}
	if got := <-waited(&g); got == nil || !strings.Contains(fmt.Sprint(got), "negative") {
		t.Errorf("a Done too many gave %v", got)
	}
	if got := func() (got any) { defer func() { got = recover() }(); g.Done(); return nil }(); got != negativeCount {
		t.Errorf("Done on no count gave %v", got)
	}
}
