package script

import (
	"bytes"
	"context"
	"testing"
)

// A function's named results start at their zero values on each call,
// and a composite literal assigned to one is what it returns, whether
// the script is a program, declarations or statements.
func TestNamedResults(t *testing.T) {
	t.Parallel()
	const funcs = `
type pair struct{ a, b int }

func some(x int) (n int, s []int) {
	if x > 0 {
		n = x
		s = append(s, x)
	}
	return n, s
}

func lit(x int) (p pair) {
	p = pair{x, x + 1}
	return
}

func inClosure(x int) (p pair, err error) {
	set := func() { p = pair{b: x} }
	set()
	return
}
`
	const calls = `
for _, x := range []int{3, 0, 5, 0} {
	n, s := some(x)
	fmt.Println(n, len(s))
}
for _, x := range []int{1, 2} {
	p := lit(x)
	q, _ := inClosure(x)
	fmt.Println(p.a, p.b, q.b)
}
`
	const want = "3 1\n0 0\n5 1\n0 0\n1 2 1\n2 3 2\n"
	for name, src := range map[string]string{
		"program":    "package main\n\nimport \"fmt\"\n" + funcs + "\nfunc main() {" + calls + "}\n",
		"statements": funcs + calls,
	} {
		var out bytes.Buffer
		if err := RunSource(context.Background(), Options{Host: newHost(), Stdout: &out, Stderr: &out}, name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if out.String() != want {
			t.Errorf("%s printed\n%s\nwant\n%s", name, out.String(), want)
		}
	}
}

// A console shows an expression through the same rewrites that run
// makes, so a literal assigned to a result a closure sets, which the
// interpreter alone returns as the zero value, shows what it holds.
func TestShowNamedResults(t *testing.T) {
	t.Parallel()
	e, err := New(Options{Host: newHost(), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	const src = "func() (p struct{ A int }) { set := func() { p = struct{ A int }{A: 1} }; set(); return }()"
	shown, err := e.show(context.Background(), "", src)
	if err != nil || shown != "{A:1}" {
		t.Errorf("show gave %q, %v, want {A:1}", shown, err)
	}
}
