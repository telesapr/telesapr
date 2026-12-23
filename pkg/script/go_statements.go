package script

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// guardGoroutines has the engine run the function literals that go
// statements of src call, so that it recovers their panics
// (goroutines.go). A literal stays where it is, with its arguments, and
// the engine runs its body: "go func(n int) { ... }(a)" is
//
//	{ telesaprS1 := telesaprConsole.Step(); go func(n int) { telesaprW1 := func() { ... }; telesaprConsole.Run(telesaprW1, telesaprS1, ...) }(a) }
//
// Names end in a number of the statement's own. Any other go statement is
// left as it is, without a guard: what it calls can't be told from the
// source for certain, and the interpreter has functions and arguments
// that can't be put in a variable, or not without being others by the time
// the goroutine runs. A script that works must go on doing so.
//
// Only text is put in, none with a line break: no line moves.
//
// at gives the place of a place in src. Source that doesn't parse is
// returned as it is.
func (c *goCount) guardGoroutines(src string, at func(line, col int) *Error) (string, []insert) {
	if !strings.Contains(src, "go") || !strings.Contains(src, "func") {
		return src, nil
	}
	f, offset, ok := parseAny(src)
	if !ok {
		return src, nil
	}
	g := goGuard{src: src, offset: offset}
	ast.Inspect(f, func(n ast.Node) bool {
		s, ok := n.(*ast.GoStmt)
		if !ok {
			return true
		}
		lit, ok := ast.Unparen(s.Call.Fun).(*ast.FuncLit)
		if !ok || hidesResults(lit.Type) {
			return true
		}
		start := offset(s.Go)
		line := 1 + strings.Count(src[:start], "\n")
		c.n++
		g.run(s, lit, strconv.Itoa(c.n), at(line, start-strings.LastIndex(src[:start], "\n")))
		return true
	})
	if len(g.inserts) == 0 {
		return src, nil
	}
	// What ends at one place ends from the inside out.
	slices.Reverse(g.ends)
	g.inserts = append(g.inserts, g.ends...)
	slices.SortStableFunc(g.inserts, func(a, b insert) int { return a.at - b.at })
	// From the end, so that each offset still holds.
	for _, in := range slices.Backward(g.inserts) {
		src = src[:in.at] + in.text + src[in.at:]
	}
	return src, g.inserts
}

// goCount counts the go statements guarded.
type goCount struct{ n int }

// guardFile is guardGoroutines for a file of a package of the library,
// which imports what the engine runs its goroutines with: src is the
// text of o as the rewrites done left it.
func (c *goCount) guardFile(o origin, src string, done passes) (string, []insert) {
	text, inserts := c.guardGoroutines(src, func(line, col int) *Error { return o.place(done.unplace(line, col)) })
	if len(inserts) == 0 {
		return text, inserts
	}
	f, offset, ok := parseAny(src)
	if !ok {
		return src, nil
	}
	// On the package clause's line, which no go statement is before.
	in := insert{at: offset(f.Name.End()), text: "; import telesaprConsole \"" + showPath + "\""}
	return text[:in.at] + in.text + text[in.at:], append([]insert{in}, inserts...)
}

// goGuard is guardGoroutines at work on src.
type goGuard struct {
	src     string
	offset  func(token.Pos) int
	inserts []insert
	// ends are the inserts that end what others begin.
	ends []insert
}

func (g *goGuard) put(at int, text string) {
	g.inserts = append(g.inserts, insert{at: at, text: text})
}

func (g *goGuard) end(at int, text string) {
	g.ends = append(g.ends, insert{at: at, text: text})
}

// run has the engine run the body of lit, the literal that s, the go
// statement numbered number, at a place, calls.
func (g *goGuard) run(s *ast.GoStmt, lit *ast.FuncLit, number string, at *Error) {
	place := fmt.Sprintf("%q, %d, %d, %q", at.File, at.Line, at.Col, at.Source)
	step, work := "telesaprS"+number, "telesaprW"+number
	results, call, ret := "", work, ""
	if list := lit.Type.Results; list != nil {
		// The body returns the results, to nobody. The literal has them
		// still, and names, with which it returns none.
		results = oneLine(g.src[g.offset(list.Pos()):g.offset(list.End())]) + " "
		call, ret = "func() { "+work+"() }", "; return "
		if !list.Opening.IsValid() {
			g.put(g.offset(list.Pos()), "(")
			g.end(g.offset(list.End()), ")")
		}
		g.nameless(list)
	}
	g.put(g.offset(s.Go), "{ "+step+" := telesaprConsole.Step(); ")
	// The interpreter keeps an argument without a name where the body's
	// first variable is, which is now another one.
	g.nameless(lit.Type.Params)
	g.put(g.offset(lit.Body.Lbrace)+1, " "+work+" := func() "+results+"{")
	g.end(g.offset(s.Call.End()), " }")
	g.end(g.offset(lit.Body.Rbrace), "}; telesaprConsole.Run("+call+", "+step+", "+place+")"+ret+" ")
}

// hidesResults reports whether a parameter or result of t has a name that
// the types of its results have in them, as in "func(v v) v": the types
// can't be written again in the body.
func hidesResults(t *ast.FuncType) bool {
	if t.Results == nil {
		return false
	}
	hidden := map[string]bool{}
	for _, list := range []*ast.FieldList{t.Params, t.Results} {
		for _, field := range list.List {
			for _, id := range field.Names {
				hidden[id.Name] = true
			}
		}
	}
	found := false
	var look func(n ast.Node) bool
	look = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			found = found || hidden[n.Name]
		case *ast.Field: // Its own names hide nothing.
			ast.Inspect(n.Type, look)
			return false
		case *ast.SelectorExpr:
			ast.Inspect(n.X, look)
			return false
		}
		return !found
	}
	for _, field := range t.Results.List {
		ast.Inspect(field, look)
	}
	return found
}

// nameless gives the name _ to each of a list of parameters or results
// that has none.
func (g *goGuard) nameless(list *ast.FieldList) {
	for _, field := range list.List {
		if len(field.Names) == 0 {
			g.put(g.offset(field.Type.Pos()), "_ ")
		}
	}
}

// oneLine is src, a list of results, without its line breaks and
// comments.
func oneLine(src string) string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	var out []string
	for {
		_, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			// The scanner ends the last line, too.
			return strings.TrimSuffix(strings.Join(out, " "), " ;")
		case tok == token.SEMICOLON || !tok.IsLiteral() && !tok.IsKeyword():
			lit = tok.String()
		case tok == token.STRING:
			if text, err := strconv.Unquote(lit); err == nil {
				lit = strconv.Quote(text)
			}
		}
		out = append(out, lit)
	}
}
