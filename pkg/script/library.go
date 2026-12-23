package script

import (
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A script library is a folder of Go packages that scripts import by
// their path in it: "gears" is <library>/gears, "shop/brackets" is
// <library>/shop/brackets. The interpreter reads them from source.
//
// It looks at a package again when a statement imports it or names it,
// with the packages that imports, by the text of their files, so that a
// console sees them as they are now. What was made with the old package
// stays what it was: a function defined in the console that calls it calls
// the old one, and a value of one of its types is of the old type. The
// package's own variables start afresh. The console says so when it reads
// a package again (libraryReread).

// DefaultLibrary is the script library used when none is set:
// telesapr/library under the user's configuration directory, beside
// the settings. It is "" where no such directory is known.
func DefaultLibrary() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "telesapr", "library")
}

// scriptTag is a build tag the interpreter has and the go tool
// doesn't: a script that imports from the library, which the go tool
// can't find, carries "//go:build telesapr" to be left out of go build
// and go vet, and still runs here.
const scriptTag = "telesapr"

// libraryFiles are the files of the package at an import path in the
// library, by name; none if the library has no such package. Its tests are
// left out, and what is built for another system.
func (e *Engine) libraryFiles(importPath string) (map[string][]byte, error) {
	dir := e.Library()
	if dir == "" || !fs.ValidPath(importPath) {
		return nil, nil
	}
	folder := filepath.Join(dir, filepath.FromSlash(importPath))
	entries, err := os.ReadDir(folder)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	tags := build.Default
	tags.BuildTags = []string{scriptTag}
	files := make(map[string][]byte)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if ok, err := tags.MatchFile(folder, name); err != nil || !ok {
			continue
		}
		text, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		files[name] = text
	}
	return files, nil
}

// libraryReread says which packages were read again.
func (e *Engine) libraryReread(paths []string) {
	e.reread.Store(true)
	_, _ = fmt.Fprintf(e.notices(), "Read again from the script library, as its files changed: %s. "+
		"Your variables are kept, but what was made with it before is as it was: "+
		"define a function that calls it again, and make a value of its types again.\n", strings.Join(paths, ", "))
}

// SetLibrary sets the folder packages are imported from, "" for none.
// A package a console has imported is read from there at its next use,
// if the folder has it, and stays as it was if not.
func (e *Engine) SetLibrary(dir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.opts.Library = dir
}

// Library is the folder packages are imported from, "" for none.
func (e *Engine) Library() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.opts.Library
}

// errNoPackage is what an import of a package that is neither one of
// the program's nor in the library says.
var errNoPackage = errors.New("no such package")

// noPackage is the error of an import of a package there is none of.
func (e *Engine) noPackage(importPath string) error {
	if dir := e.Library(); dir != "" {
		return fmt.Errorf("%w %q: it is not one scripts have, nor in the script library %s", errNoPackage, importPath, dir)
	}
	return fmt.Errorf("%w %q: it is not one scripts have, and no script library is set", errNoPackage, importPath)
}

// otherType is what is said of a value where another type is wanted.
var otherType = regexp.MustCompile(`^cannot use .* type (\S+)\) as (\S+) value `)

// oldValue adds to a message about a value of a type given where another is
// wanted that it is of a package as it was before it was read again, if
// that is so: the types' names are the same.
func (e *Engine) oldValue(msg string) string {
	if m := otherType.FindStringSubmatch(msg); m == nil || m[1] != m[2] || !e.reread.Load() {
		return msg
	}
	return msg + "; one of them was made before its library package was read again: make it again"
}
