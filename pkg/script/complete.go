package script

import (
	"context"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file is what a console's Tab offers: the names that the word
// being typed can become.

// builtins are the names of Go a console offers that no package has.
var builtins = []string{
	"append(", "cap(", "clear(", "close(", "complex(", "copy(", "delete(", "imag(",
	"len(", "make(", "max(", "min(", "new(", "panic(", "print(", "println(", "real(", "recover(",
	"bool", "byte", "complex128", "error", "false", "float32", "float64", "int", "int32",
	"int64", "iota", "nil", "rune", "string", "true", "uint", "uint32", "uint64", "any",
	"help(",
}

// Complete says what the word that ends at cursor in src can become:
// the names it can be completed to, sorted, and where in src the word
// starts; candidates replace src[start:cursor]. After a dot they are
// what the value or package before it has, worked out from types alone:
// nothing is run, so "doc.Active()." offers a group's methods without
// calling Active. A function's or method's name ends in "(". Nothing
// is offered while the engine runs.
func (e *Engine) Complete(src string, cursor int) (start int, candidates []string) {
	cursor = min(max(cursor, 0), len(src))
	before := src[:cursor]
	start = identStart(before)
	word := before[start:]
	e.mu.Lock()
	idle := !e.running && !e.stale // A stopped script may keep its interpreter.
	e.mu.Unlock()
	if !idle {
		return start, nil
	}
	var names []string
	if start > 0 && before[start-1] == '.' {
		names = e.members(before[:start-1])
	} else {
		names = e.topNames()
	}
	for _, n := range names {
		if strings.HasPrefix(n, word) && !strings.HasPrefix(n, "telesapr") {
			candidates = append(candidates, n)
		}
	}
	slices.Sort(candidates)
	return start, slices.Compact(candidates)
}

// isIdentRune reports whether r can be in a Go identifier.
func isIdentRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// identStart is where the identifier that s ends in starts, len(s) if
// it ends in none.
func identStart(s string) int {
	i := len(s)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !isIdentRune(r) {
			break
		}
		i -= n
	}
	return i
}

// topNames are what a word with no dot before it can be: the console's
// variables, the names of package api, the packages and Go's own.
func (e *Engine) topNames() []string {
	names := slices.Clone(builtins)
	for name, obj := range e.s.Names() {
		names = append(names, offered(name, obj))
	}
	for name, path := range packagePaths() {
		if path != apiPath { // Its names need none.
			names = append(names, name)
		}
	}
	for tok := token.BREAK; tok <= token.VAR; tok++ {
		names = append(names, tok.String())
	}
	return names
}

// offered is how the name of obj is offered: with "(" if it can be
// called.
func offered(name string, obj types.Object) string {
	if _, isType := obj.(*types.TypeName); isType || obj.Type() == nil {
		return name
	}
	if _, ok := obj.Type().Underlying().(*types.Signature); ok {
		return name + "("
	}
	return name
}

// splitKey splits a key of the symbol tables, "math/rand/rand", into
// the package's path and its name.
func splitKey(key string) (path, name string) {
	i := strings.LastIndexByte(key, '/')
	return key[:i], key[i+1:]
}

// chain is the expression that s ends in, as "doc.Groups()[0]", from its
// first name; ok is false if s doesn't end in one.
func chain(s string) (x string, ok bool) {
	i := len(s)
	for i > 0 {
		if c := s[i-1]; c == ')' || c == ']' {
			open := matching(s[:i])
			if open < 0 {
				return "", false
			}
			i = open
			continue
		}
		start := identStart(s[:i])
		if start == i {
			return "", false
		}
		i = start
		if i == 0 || s[i-1] != '.' {
			break
		}
		i--
	}
	return s[i:], i < len(s) && !strings.HasPrefix(s[i:], "(") && !strings.HasPrefix(s[i:], "[")
}

// matching is where the bracket that closes s is opened, -1 if it
// isn't.
func matching(s string) int {
	closer := s[len(s)-1]
	opener := byte('(')
	if closer == ']' {
		opener = '['
	}
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case closer:
			depth++
		case opener:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// members are the names that can follow the expression that s ends in
// and a dot.
func (e *Engine) members(s string) []string {
	x, ok := chain(s)
	if !ok {
		return nil
	}
	known := e.s.Names()
	if pkg, ok := known[x].(*types.PkgName); ok {
		return packageMembers(pkg.Imported())
	}
	first := x[:len(x)-len(strings.TrimLeftFunc(x, isIdentRune))]
	if path := packagePaths()[first]; path != "" && known[first] == nil {
		if e.refuse(path, "") != nil {
			return nil
		}
		pkg, err := e.s.Import(path)
		if err != nil {
			return nil
		}
		if x == first {
			return packageMembers(pkg)
		}
	}
	if err := e.importUsed(context.Background(), x); err != nil {
		return nil
	}
	t, err := e.s.TypeOf(x)
	if err != nil {
		return nil
	}
	if types.IsInterface(t) && known[x] != nil {
		t = e.held(x, t)
	}
	if several, ok := t.(*types.Tuple); ok {
		if several.Len() != 1 {
			return nil
		}
		t = several.At(0).Type()
	}
	return typeMembers(t)
}

// held is the type of what the variable x of the interface type t holds, or
// t if that is nothing or of no package's type.
func (e *Engine) held(x string, t types.Type) types.Type {
	values, err := e.s.Eval(context.Background(), x)
	if err != nil || len(values) != 1 {
		return t
	}
	v, err := values[0].Interface()
	if err != nil || v == nil {
		return t
	}
	has, pointer := reflect.TypeOf(v), false
	if has.Kind() == reflect.Pointer {
		has, pointer = has.Elem(), true
	}
	pkg, err := e.s.Import(has.PkgPath())
	if err != nil {
		return t
	}
	obj, ok := pkg.Scope().Lookup(has.Name()).(*types.TypeName)
	if !ok {
		return t
	}
	if pointer {
		return types.NewPointer(obj.Type())
	}
	return obj.Type()
}

// packageMembers are the names a package exports.
func packageMembers(pkg *types.Package) []string {
	var names []string
	for _, name := range pkg.Scope().Names() {
		if token.IsExported(name) {
			names = append(names, offered(name, pkg.Scope().Lookup(name)))
		}
	}
	return names
}

// typeMembers are the methods, with "(", and the fields of a value of
// type t, with those of the structs embedded in it.
func typeMembers(t types.Type) []string {
	var names []string
	methods := t
	if _, ok := t.Underlying().(*types.Interface); !ok {
		if _, ok := t.Underlying().(*types.Pointer); !ok {
			// A variable can be addressed.
			methods = types.NewPointer(t)
		}
	}
	for m := range types.NewMethodSet(methods).Methods() {
		if m.Obj().Exported() {
			names = append(names, m.Obj().Name()+"(")
		}
	}
	fields(t, make(map[types.Type]bool), func(name string) { names = append(names, name) })
	return names
}

// fields gives each the names of the exported fields of t, or of the
// struct it points to, and of those embedded in it. seen are the structs
// it was in.
func fields(t types.Type, seen map[types.Type]bool, each func(string)) {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok || seen[t] {
		return
	}
	seen[t] = true
	for f := range s.Fields() {
		if f.Exported() {
			each(f.Name())
		}
		if f.Embedded() {
			fields(f.Type(), seen, each)
		}
	}
}
