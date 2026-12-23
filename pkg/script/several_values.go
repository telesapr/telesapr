package script

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// assignSeveral works round two faults of the interpreter (yaegi
// 0.16.1) with a statement that gives several variables a value each,
// "a, b := []int{1}, true". Of a composite literal, a received value
// and, in an assignment, a call, it has the value built in the
// variable's own place, and then leaves out the whole statement's
// assignment: b is not set, and "a, b = f(b), f(a)" reads an a that has
// changed. In parentheses, which mean nothing to Go, such a value is
// assigned as any other is. And it can't assign nil together with other
// values: "a, err = 1, nil" panics, and "a, err = f(), nil" left err as
// it was. The variable is given what it holds, and nil in a statement of
// its own after: "a, err = 1, err /*nil*/; err = nil". Nothing moves a
// line. Source that doesn't parse is returned as it is; the inserts are
// what was put in, at offsets of the source as it was, in order.
func assignSeveral(src string) (string, []insert) {
	if !strings.Contains(src, ",") || !strings.Contains(src, "=") {
		return src, nil
	}
	f, offset, ok := parseAny(src)
	if !ok {
		return src, nil
	}
	var inserts []insert
	wrap := func(x ast.Expr) {
		inserts = append(inserts, insert{at: offset(x.Pos()), text: "("}, insert{at: offset(x.End()), text: ")"})
	}
	// alone is the assignments that are statements of a list, which
	// another can follow: not those a for, an if or a switch starts with.
	alone := map[ast.Stmt]bool{}
	list := func(stmts []ast.Stmt) {
		for _, s := range stmts {
			for {
				l, ok := s.(*ast.LabeledStmt)
				if !ok {
					break
				}
				s = l.Stmt
			}
			alone[s] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			list(n.List)
		case *ast.CaseClause:
			list(n.Body)
		case *ast.CommClause:
			list(n.Body)
		case *ast.ValueSpec:
			if len(n.Names) > 1 && len(n.Names) == len(n.Values) {
				for _, x := range n.Values {
					if builtInPlace(x, false) {
						wrap(x)
					}
				}
			}
		case *ast.AssignStmt:
			if len(n.Lhs) < 2 || len(n.Lhs) != len(n.Rhs) {
				return true
			}
			var after strings.Builder
			for i, x := range n.Rhs {
				switch {
				case builtInPlace(x, n.Tok == token.ASSIGN):
					wrap(x)
				case isNil(x) && alone[n] && staysPut(n.Lhs, i):
					to := src[offset(n.Lhs[i].Pos()):offset(n.Lhs[i].End())]
					if strings.Contains(to, "\n") {
						continue // twice more would move the lines after
					}
					inserts = append(inserts,
						insert{at: offset(x.Pos()), text: to + " /*"},
						insert{at: offset(x.End()), text: "*/"})
					after.WriteString("; " + to + " = nil")
				}
			}
			if after.Len() > 0 {
				inserts = append(inserts, insert{at: offset(n.End()), text: after.String()})
			}
		}
		return true
	})
	if len(inserts) == 0 {
		return src, nil
	}
	slices.SortStableFunc(inserts, func(a, b insert) int { return a.at - b.at })
	// From the end, so that each offset still holds.
	for _, in := range slices.Backward(inserts) {
		src = src[:in.at] + in.text + src[in.at:]
	}
	return src, inserts
}

// builtInPlace reports whether the interpreter builds the value of x in
// the variable it is for. It does so with a call's only where the
// variable is there already (assign).
func builtInPlace(x ast.Expr, assign bool) bool {
	switch x := x.(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		return assign
	case *ast.UnaryExpr:
		return x.Op == token.ARROW
	}
	return false
}

// isNil reports whether x is nil.
func isNil(x ast.Expr) bool {
	id, ok := unparen(x).(*ast.Ident)
	return ok && id.Name == "nil"
}

// staysPut reports whether the i-th of what a statement assigns to can
// be written twice more, and is the same once the statement has run: a
// variable, or a field or an element reached through names that the
// statement doesn't assign, "p.next" but not "s[i]" beside i.
func staysPut(lhs []ast.Expr, i int) bool {
	if id, ok := lhs[i].(*ast.Ident); ok {
		return id.Name != "_"
	}
	stays := true
	ast.Inspect(lhs[i], func(n ast.Node) bool {
		switch n := n.(type) {
		case nil, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr, *ast.ParenExpr, *ast.BasicLit:
		case *ast.Ident:
			stays = stays && !slices.ContainsFunc(lhs, func(x ast.Expr) bool {
				id, ok := x.(*ast.Ident)
				return ok && id.Name == n.Name
			})
		default:
			stays = false
		}
		return stays
	})
	return stays
}
