package script

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A program that fails is reported at the call that failed, in the
// function it is in; and a program that doesn't compile is reported where
// it is wrong.
func TestProgramPanicPlace(t *testing.T) {
	t.Parallel()
	const head = `package main

import (
	"fmt"

	. "github.com/telesapr/telesapr/pkg/script/api"
)

`
	for _, c := range []struct {
		name, body string
		line, col  int
		message    string
	}{
		{"in main", `func main() {
	doc := Current()
	fmt.Println(1)
	c := doc.Sketch.Circle(V(0, 0, 0), 2)

	c.Start()
	fmt.Println("after")
}
`, 14, 9, "has no start"},
		{"in a function", `func start(doc *Doc) {
	c := doc.Sketch.Circle(V(0, 0, 0), 2)
	if c.Radius() > 1 {
		c.Start()
	}
}

func main() {
	doc := Current()
	start(doc)
}
`, 12, 10, "has no start"},
		{"after a function returned", `func circle(doc *Doc) Entity {
	c := doc.Sketch.Circle(V(0, 0, 0), 2)
	return c
}

func main() {
	doc := Current()
	fmt.Println(1); circle(doc).Start()
}
`, 16, 35, "has no start"},
		{"in a closure", `func main() {
	doc := Current()
	each := func(f func()) { f() }
	each(func() {
		doc.Sketch.Circle(V(0, 0, 0), 2).Start()
	})
}
`, 13, 41, "has no start"},
		{"in a switch", `func main() {
	doc := Current()
	switch c := doc.Sketch.Circle(V(0, 0, 0), 2); {
	case c.Radius() > 1:
		c.Start()
	}
}
`, 13, 10, "has no start"},
		{"not compiled", `func main() {
	doc := Current()
	fmt.Println(doc, nowhere)
}
`, 11, 19, "undefined: nowhere"},
	} {
		err := RunSource(context.Background(), Options{Host: newHost(), Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}, "p.go", head+c.body)
		var serr *Error
		if !errors.As(err, &serr) || serr.Line != c.line || serr.Col != c.col || !strings.Contains(serr.Err.Error(), c.message) {
			t.Errorf("%s: %v, want p.go:%d:%d: ...%s", c.name, err, c.line, c.col, c.message)
		}
	}
}
