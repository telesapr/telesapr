package script

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// A script library is a folder of Go packages that scripts import by
// their path in it: "gears" is <library>/gears, "shop/brackets" is
// <library>/shop/brackets. The interpreter reads them from source, as
// it would from a GOPATH, but without the src level a GOPATH has, so
// that the folder holds nothing but the packages.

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

// libraryRoot is what the interpreter is told GOPATH is: it looks for
// a package under libraryRoot/src/<import path>, a path libraryFS
// takes into the library.
const libraryRoot = "."

// libraryFS is the source an interpreter imports packages from: the
// packages the engine has read for it (library_reload.go), and what it
// hasn't from the engine's library, as it is at each read.
type libraryFS struct {
	e *Engine
	// mu guards read, which an interpreter whose script was cancelled
	// may still be importing from while the engine goes on.
	mu sync.Mutex
	// read is the text of the files of each package read, by the path
	// the interpreter knows it by and the file's name.
	read map[string]map[string]string
	// written and inserts are, likewise, the text of the files as the
	// library has them and what the engine put into it, for the places
	// the interpreter says (guardFile).
	written map[string]map[string]string
	inserts map[string]map[string][]insert
}

// serve has the interpreter read the package it knows by path from
// files.
func (l *libraryFS) serve(path string, files map[string]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.read == nil {
		l.read = make(map[string]map[string]string)
	}
	l.read[path] = files
}

// put says that the files of the package the interpreter knows by path
// are those written with inserts put into them.
func (l *libraryFS) put(path string, written map[string]string, inserts map[string][]insert) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.written == nil {
		l.written = make(map[string]map[string]string)
		l.inserts = make(map[string]map[string][]insert)
	}
	l.written[path], l.inserts[path] = written, inserts
}

// filePlace is a place in a file of a package, as the interpreter says
// it: the package's path, the file's name, the line and the column.
var filePlace = regexp.MustCompile(`([^\s":]+)/([^/\s":]+\.go):(\d+):(\d+)`)

// counted is text with each place in a file the engine put something
// into counted from the file as the library has it. It is for what the
// interpreter says, once: a place it gives isn't one to count again.
func (l *libraryFS) counted(text string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filePlace.ReplaceAllStringFunc(text, func(s string) string {
		m := filePlace.FindStringSubmatch(s)
		pkg := strings.TrimPrefix(m[1], "src/")
		inserts := l.inserts[pkg][m[2]]
		if len(inserts) == 0 {
			return s
		}
		line, _ := strconv.Atoi(m[3])
		col, _ := strconv.Atoi(m[4])
		line, col = unplace(l.written[pkg][m[2]], inserts, line, col)
		return fmt.Sprintf("%s/%s:%d:%d", m[1], m[2], line, col)
	})
}

// plain is an error of the interpreter's with the packages' own paths
// in place of those with a version it knows them by.
func (l *libraryFS) plain(text string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return versioned.ReplaceAllStringFunc(text, func(s string) string {
		if _, ok := l.read[s]; ok {
			return plainPath(s)
		}
		return s
	})
}

// Open opens a file or a folder of a package, or the empty program a
// console's statements are renamed with (consoleName).
func (l *libraryFS) Open(name string) (fs.File, error) {
	// The interpreter joins libraryRoot/src/<import path> with the
	// host's separator, so on Windows the name arrives with backslashes,
	// which an fs.FS takes for part of a file name.
	name = strings.ReplaceAll(name, `\`, "/")
	if consoleName.MatchString(name) {
		return newTextFile(name, "package main\n"), nil
	}
	rest, ok := strings.CutPrefix(name, "src/")
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	l.mu.Lock()
	files, isPackage := l.read[rest]
	text, isFile := l.read[path.Dir(rest)][path.Base(rest)]
	l.mu.Unlock()
	switch {
	case isPackage:
		return newTextDir(path.Base(rest), files), nil
	case isFile:
		return newTextFile(path.Base(rest), text), nil
	}
	dir := l.e.Library()
	if dir == "" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return os.DirFS(dir).Open(plainPath(rest))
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

// notFound is the interpreter's error for an import it has no package
// for. Once a console's statements go by another name (consoleName) it
// looks for the package beside them, and says they aren't in a GOPATH.
var notFound = regexp.MustCompile(`unable to find source related to: "([^"]*)"|import "([^"]*)" error: package location .* not in GOPATH`)

// errNoPackage is what an import of a package that is neither one of
// the program's nor in the library says.
var errNoPackage = errors.New("no such package")

// importError says what an import the interpreter couldn't find is
// missing from, or returns err as it was.
func (e *Engine) importError(err error) error {
	m := notFound.FindStringSubmatch(err.Error())
	if m == nil {
		return err
	}
	if m[1] == "" {
		m[1] = m[2]
	}
	return e.noPackage(m[1])
}

// noPackage is the error of an import of a package there is none of.
func (e *Engine) noPackage(importPath string) error {
	if dir := e.Library(); dir != "" {
		return fmt.Errorf("%w %q: it is not one scripts have, nor in the script library %s", errNoPackage, importPath, dir)
	}
	return fmt.Errorf("%w %q: it is not one scripts have, and no script library is set", errNoPackage, importPath)
}
