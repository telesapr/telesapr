package script

import (
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// This file is files and folders of text held in memory, as an fs.FS
// opens them: what libraryFS gives the interpreter.

// textInfo is the name and size of a textFile or textDir.
type textInfo struct {
	name string
	size int64
	dir  bool
}

func (i textInfo) Name() string               { return i.name }
func (i textInfo) Size() int64                { return i.size }
func (i textInfo) ModTime() time.Time         { return time.Time{} }
func (i textInfo) IsDir() bool                { return i.dir }
func (i textInfo) Sys() any                   { return nil }
func (i textInfo) Type() fs.FileMode          { return i.Mode().Type() }
func (i textInfo) Info() (fs.FileInfo, error) { return i, nil }
func (i textInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

// textFile is a file open for reading.
type textFile struct {
	textInfo
	strings.Reader
}

func newTextFile(name, text string) *textFile {
	f := &textFile{textInfo: textInfo{name: name, size: int64(len(text))}}
	f.Reset(text)
	return f
}

// Size is the file's, which the Reader has too.
func (f *textFile) Size() int64                { return f.size }
func (f *textFile) Stat() (fs.FileInfo, error) { return f.textInfo, nil }
func (f *textFile) Close() error               { return nil }

// textDir is a folder open for reading.
type textDir struct {
	textInfo
	entries []fs.DirEntry
}

// newTextDir is the folder name of the files given, by name.
func newTextDir(name string, files map[string]string) *textDir {
	d := &textDir{textInfo: textInfo{name: name, dir: true}}
	for file, text := range files {
		d.entries = append(d.entries, textInfo{name: file, size: int64(len(text))})
	}
	slices.SortFunc(d.entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return d
}

func (d *textDir) Stat() (fs.FileInfo, error) { return d.textInfo, nil }
func (d *textDir) Close() error               { return nil }

func (d *textDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: fs.ErrInvalid}
}

// ReadDir is the next n entries, or all that are left for n <= 0.
func (d *textDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries
		d.entries = nil
		return out, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	out := d.entries[:n]
	d.entries = d.entries[n:]
	return out, nil
}
