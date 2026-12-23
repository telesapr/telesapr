package script

import (
	"context"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// This file gives a console and a script of statements the packages they
// use without importing them.

// packagePaths are the import paths of the packages a script has, by the
// name each is known by: the shortest if several are called that.
var packagePaths = sync.OnceValue(func() map[string]string {
	paths := make(map[string]string)
	for key := range symbols.Symbols {
		p, name := splitKey(key)
		if p == consolePath {
			continue
		}
		if was, ok := paths[name]; !ok || len(p) < len(was) {
			paths[name] = p
		}
	}
	return paths
})

// importUsed imports the packages that src names as strings.ToUpper does,
// if nothing of the script's is called that. What isn't used isn't
// imported, as reading what a package has takes time.
func (e *Engine) importUsed(ctx context.Context, src string) error {
	used := selected(src)
	if len(used) == 0 {
		return nil
	}
	names := e.s.Names()
	var paths []string
	for _, name := range used {
		p, ok := packagePaths()[name]
		if _, known := names[name]; !ok || known || slices.Contains(paths, p) || importsName(src, name) {
			continue
		}
		if e.refuse(p, "") == nil {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	var b strings.Builder
	for _, p := range paths {
		b.WriteString("import " + strconv.Quote(p) + "\n")
	}
	_, err := e.s.EvalNamed(ctx, "imports", b.String())
	return err
}

// selected are the names in src with a dot after them and none before.
func selected(src string) []string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	var names []string
	before, last, name := token.ILLEGAL, token.ILLEGAL, ""
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return names
		}
		if tok == token.PERIOD && last == token.IDENT && before != token.PERIOD && !slices.Contains(names, name) {
			names = append(names, name)
		}
		before, last, name = last, tok, lit
	}
}

// importsName reports whether src itself imports a package that it calls
// name.
func importsName(src, name string) bool {
	return slices.ContainsFunc(importSpecs(src), func(spec *ast.ImportSpec) bool {
		if spec.Name != nil {
			return spec.Name.Name == name
		}
		return path.Base(specPath(spec)) == name
	})
}

// importsPrefix is put before source that isn't a whole file to parse its
// imports.
const importsPrefix = "package p;"

// importSpecs are the imports src starts with, as a whole file or as a
// console takes it.
func importSpecs(src string) []*ast.ImportSpec {
	if !isProgram(src) {
		src = importsPrefix + src
	}
	// What is wrong with the rest of it is told when it is run.
	f, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if f == nil {
		return nil
	}
	return f.Imports
}

// specPath is the path an import names, "" if it isn't one.
func specPath(spec *ast.ImportSpec) string {
	p, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return ""
	}
	return p
}

// importPlace is where src imports the package that a file of the library
// is in, or the first of the library it does if it imports that through
// another; line 0 if it imports none.
func importPlace(src, file string) (line, col int) {
	text, shift := src, 0
	if !isProgram(src) {
		text, shift = importsPrefix+src, len(importsPrefix)
	}
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, "", text, parser.ImportsOnly)
	if f == nil {
		return 0, 0
	}
	for _, spec := range f.Imports {
		p := specPath(spec)
		if programPackage(p) || (line > 0 && p != path.Dir(file)) {
			continue
		}
		at := fset.Position(spec.Path.Pos())
		line, col = at.Line, at.Column
		if line == 1 {
			col -= shift
		}
	}
	return line, col
}

// programPackage reports whether an import path is of a package that
// every script has, which comes before one of the library.
func programPackage(importPath string) bool {
	_, ok := symbols.Symbols[importPath+"/"+path.Base(importPath)]
	return ok
}
