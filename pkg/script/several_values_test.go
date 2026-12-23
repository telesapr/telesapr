package script

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// severalFuncs is what the cases of TestAssignSeveral call.
const severalFuncs = `
type P struct{ X, Y int }

type N struct{ next *N }

var ga, gb = []int{1}, true
var gc, gd = 7, map[string]int{"a": 1}

func f() int { return 7 }

func id(x int) int { return x }

func named() (r P, b bool) {
	r, b = P{1, 2}, true
	return
}

func ok(name string, is bool) {
	if !is {
		fmt.Println("wrong:", name)
	}
}
`

// severalCases are statements that give several variables a value each,
// a line each with a check of what they hold after, as Go has it.
const severalCases = `
{ a, b := []int{1, 2}, true; ok("slice,true", len(a) == 2 && b) }
{ a, b := P{1, 2}, 7; ok("struct,7", a.X == 1 && b == 7) }
{ a, b := &P{1, 2}, 7; ok("&struct,7", a.X == 1 && b == 7) }
{ a, b := 7, P{1, 2}; ok("7,struct", b.X == 1 && a == 7) }
{ a, b := []int{1}, []int{2}; ok("slice,slice", a[0] == 1 && b[0] == 2) }
{ a, b, c := 1, []int{2}, 3; ok("1,slice,3", a == 1 && b[0] == 2 && c == 3) }
{ a, b := ([]int{1, 2}), true; ok("(slice),true", len(a) == 2 && b) }
{ a, b := []int{1, 2}, f(); ok("slice,call", len(a) == 2 && b == 7) }
{ x := 5; a, b := []int{1, 2}, x; ok("slice,var", len(a) == 2 && b == 5) }
{ x := 5; a, b := []int{1, 2}, x+1; ok("slice,x+1", len(a) == 2 && b == 6) }
{ a, b := []int{f(), 2}, true; ok("slice of call,true", a[0] == 7 && b) }
{ a, b := map[string]int{"a": 1}, 7; ok("map,7", a["a"] == 1 && b == 7) }
{ a, b := [2]int{1, 2}, 7; ok("array,7", a[1] == 2 && b == 7) }
{ a, b := func() int { return 1 }, 7; ok("func,7", a() == 1 && b == 7) }
{ a, b := []int{}, true; ok("empty,true", len(a) == 0 && b) }
{ var a, b = []int{1}, true; ok("var slice,true", len(a) == 1 && b) }
{ var a []int; var b bool; a, b = []int{1}, true; ok("= slice,true", len(a) == 1 && b) }
{ var a []int; var b int; a, b = []int{1}, 7; ok("= slice,7", len(a) == 1 && b == 7) }
{ var p P; var b int; p, b = P{1, 2}, 7; ok("= struct,7", p.X == 1 && b == 7) }
{ var p P; var q P; p, q = P{1, 2}, P{3, 4}; ok("= struct,struct", p.X == 1 && q.X == 3) }
{ p, q := P{1, 2}, P{3, 4}; ok("struct,struct", p.X == 1 && q.X == 3) }
{ m := map[int]int{}; var a []int; a, m[1] = []int{1}, 7; ok("= slice,idx", len(a) == 1 && m[1] == 7) }
{ p := P{1, 2}; p, q := P{p.Y, p.X}, 7; ok("struct of self", p.X == 2 && p.Y == 1 && q == 7) }
for i := 0; i < 2; i++ { a, b := []int{i}, true; ok("loop", a[0] == i && b) }
if a, b := []int{1}, 7; b != 7 || a[0] != 1 { ok("if", false) }
for a, i := []int{1}, 7; i < 8; i++ { if a[0] != 1 { ok("for", false) }; _ = a }
{ var a, b int; a, b = f(), 7; ok("= call,7", a == 7 && b == 7) }
{ var a, b int; a, b = 7, f(); ok("= 7,call", a == 7 && b == 7) }
{ a, b := 1, 2; a, b = id(b), id(a); ok("= call swap", a == 2 && b == 1) }
{ a, b := 1, 2; a, b = id(b), a; ok("= call,var swap", a == 2 && b == 1) }
{ p, q := P{1, 2}, P{3, 4}; p, q = P{q.X, 0}, P{p.X, 0}; ok("= struct swap", p.X == 3 && q.X == 1) }
{ c := make(chan int, 2); c <- 5; a, b := <-c, 7; ok("recv,7", a == 5 && b == 7) }
{ c := make(chan int, 2); c <- 5; a, b := 7, <-c; ok("7,recv", a == 7 && b == 5) }
{ c := make(chan int, 2); c <- 5; c <- 6; a, b := <-c, <-c; ok("recv,recv", a == 5 && b == 6) }
{ s := []int{0, 0}; var b int; s[0], b = f(), 7; ok("= idx call,7", s[0] == 7 && b == 7) }
{ s := []P{{}, {}}; var b int; s[0], b = P{1, 2}, 7; ok("= idx struct,7", s[0].X == 1 && b == 7) }
{ var e error; var a int; a, e = f(), nil; ok("= call,nil", a == 7 && e == nil) }
{ e := fmt.Errorf("x"); var s []int; s, e = []int{1}, nil; ok("= slice,nil", len(s) == 1 && e == nil) }
{ var x any; var a int; x, a = P{1, 2}, 7; ok("= any struct,7", x != nil && a == 7) }
{ var x any; var a int; x, a = f(), 7; ok("= any call,7", x == any(7) && a == 7) }
{ a, b := strings.ToUpper("a"), 7; ok("bin call,7", a == "A" && b == 7) }
{ var a string; var b int; a, b = strings.ToUpper("a"), 7; ok("= bin call,7", a == "A" && b == 7) }
{ _, b := []int{1}, 7; ok("_,7", b == 7) }
{ var a, b = f(), []int{1}; ok("var call,slice", a == 7 && len(b) == 1) }
{ a, b, c := []int{1}, P{1, 2}, map[string]P{"a": {1, 2}}; ok("three literals", len(a) == 1 && b.X == 1 && c["a"].Y == 2) }
{ a, b := []P{{1, 2}, {3, 4}}, func() int { return 3 }; ok("nested,func", a[1].Y == 4 && b() == 3) }
{ var a, b bool; a, b = !b, true; ok("= not", a && b) }
{ a, b := 1, 2; a, b = a+b, a-b; ok("= arith", a == 3 && b == -1) }
{ e := fmt.Errorf("x"); var a int; a, e = f(), nil; ok("= call,nil err", a == 7 && e == nil) }
{ e := fmt.Errorf("x"); var a int; a, e = 7, nil; ok("= 7,nil err", a == 7 && e == nil) }
{ e := fmt.Errorf("x"); p := &P{}; e, p = nil, nil; ok("= nil,nil", e == nil && p == nil) }
{ p := &N{next: &N{}}; a := 0; p.next, a = nil, 7; ok("= field nil", p.next == nil && a == 7) }
{ s := []*P{{}, {}}; i := 1; s[0], i = nil, f(); ok("= idx nil", s[0] == nil && s[1] != nil && i == 7) }
{ s := []int{1}; n := 0; func() { n, s = 7, nil }(); ok("closure nil", n == 7 && s == nil) }
{ s := []int{1}; n := 0; switch { case true: n, s = 7, nil }; ok("case nil", n == 7 && s == nil) }
{ var s, t []int = []int{1}, nil; ok("var typed nil", len(s) == 1 && t == nil) }
{ r, b := named(); ok("named", r.X == 1 && b) }
ok("package level", len(ga) == 1 && gb && gc == 7 && gd["a"] == 1)
`

// A statement that gives several variables a value each sets them all,
// whatever the values are, in a program, in statements, line by line in
// a console and in a package of the library.
func TestAssignSeveral(t *testing.T) {
	t.Parallel()
	const imports = "import (\n\t\"fmt\"\n\t\"strings\"\n)\n"
	check := func(t *testing.T, name, src, lib string) {
		t.Helper()
		var out bytes.Buffer
		err := RunSource(context.Background(), Options{Host: newHost(), Stdout: &out, Stderr: &out, Library: lib}, name, src)
		if err != nil || out.String() != "done\n" {
			t.Errorf("%s: %v, and it printed\n%s", name, err, out.String())
		}
	}
	check(t, "program", "package main\n\n"+imports+severalFuncs+"\nfunc main() {"+severalCases+"fmt.Println(\"done\")\n}\n", "")
	check(t, "statements", severalFuncs+severalCases+"fmt.Println(\"done\")\n", "")

	lib := t.TempDir()
	if err := os.Mkdir(filepath.Join(lib, "several"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := "package several\n\n" + imports + severalFuncs + "\nfunc Run() {" + severalCases + "}\n"
	if err := os.WriteFile(filepath.Join(lib, "several", "several.go"), []byte(pkg), 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, "library", "package main\n\nimport (\n\t\"fmt\"\n\t\"several\"\n)\n\nfunc main() {\n\tseveral.Run()\n\tfmt.Println(\"done\")\n}\n", lib)
}

// In a console the variables stay, each with its value.
func TestFeedAssignSeveral(t *testing.T) {
	t.Parallel()
	got := console(t, newHost(),
		`radii, write := []float64{8, 3}, true`,
		`write`,
		`radii[1]`,
		`err := fmt.Errorf("x")`,
		`n := 0`,
		`n, err = len(radii), nil`,
		`err == nil`,
		`n`,
		`var m, s = map[string]int{"a": 1}, "it"`,
		`s`,
	)
	if want := "true\n3\ntrue\n2\n\"it\"\n"; got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
}

// What is put in moves no line, and a place after it on the line is
// counted from the source as it was.
func TestAssignSeveralSource(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		`a, b := []int{1}, f()`:                    `a, b := ([]int{1}), f()`,
		`a, b = []int{1}, f()`:                     `a, b = ([]int{1}), (f())`,
		`var a, b = <-c, 1`:                        `var a, b = (<-c), 1`,
		`a, err = 1, nil`:                          `a, err = 1, err /*nil*/; err = nil`,
		`p.next, err = nil, nil`:                   `p.next, err = p.next /*nil*/, err /*nil*/; p.next = nil; err = nil`,
		`s[i], i = nil, 1`:                         ``,
		`s[f()], i = nil, 1`:                       ``,
		`if a, err = 1, nil; a > 0 { }`:            ``,
		`a, b := f()`:                              ``,
		`a, b := 1, 2`:                             ``,
		`a := []int{1, 2}`:                         ``,
		`a, b = []int{1}, `:                        ``,
		"a, b = P{\n\t1,\n}, 2":                    "a, b = (P{\n\t1,\n}), 2",
		`switch { case x: a, b = nil, 1 }`:         `switch { case x: a, b = a /*nil*/, 1; a = nil }`,
		`func f() (r P) { r, b = P{}, 1; return }`: `func f() (r P) { r, b = (P{}), 1; return }`,
	} {
		if want == "" {
			want = src
		}
		if got, _ := assignSeveral(src); got != want {
			t.Errorf("%q became\n%q, want\n%q", src, got, want)
		}
	}
	for src, want := range map[string]string{
		"func() { a, b := []int{1}, nope }()":                          "1:28",
		"x := 1\nvar e error\nx, e = 2, nil; nope()":                   "3:16",
		"package main\n\nfunc main() {\n\ta, b := []int{1}, nope\n}\n": "4:20",
	} {
		err := RunSource(context.Background(), Options{Host: newHost(), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, "s.go", src)
		serr, ok := errors.AsType[*Error](err)
		if !ok || !strings.HasPrefix(err.Error(), "s.go:"+want+":") {
			t.Errorf("%q gave %v (%v), want an error at %s", src, err, serr, want)
		}
	}
}
