package link

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// What a link read was made from (sketch.Group.LinkSources), and
// whether a linked model's saved solid is older than the parts it links
// (LinkOutOfDate). A file's hash is kept by its stamp, so that the
// reloads of undo and regeneration hash only a file written since.

// Source is a file what a link read was made from, by its absolute
// path, with the hash of its contents then.
type Source struct {
	Path string
	Hash string
}

var (
	hashMu   sync.Mutex
	hashMemo = map[stamp]string{}
)

// hashLimit is how many files' hashes are kept.
const hashLimit = 1024

// hashOf is the hash of the file's contents, as sketch.LinkSource holds
// it; false when the file can't be read.
func hashOf(path string) (string, bool) {
	st, ok := stampOf(path)
	if !ok {
		return "", false
	}
	hashMu.Lock()
	h, ok := hashMemo[st]
	hashMu.Unlock()
	if ok {
		return h, true
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", false
	}
	// Half the hash is plenty to tell two revisions of a part apart,
	// and keeps the line short.
	h = hex.EncodeToString(sum.Sum(nil)[:16])
	hashMu.Lock()
	defer hashMu.Unlock()
	if len(hashMemo) >= hashLimit {
		clear(hashMemo)
	}
	hashMemo[st] = h
	return h, true
}

// SourcesOf are the files the saved solid of sk, a model at path, was
// made from, as its link groups record them: each linked file and what
// it was made from in turn, by absolute path, a file once.
func SourcesOf(sk *sketch.Sketch, path string) []Source {
	var out []Source
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || g.Type != sketch.GroupLinked || g.LinkFile == "" {
			continue
		}
		linkFile := absPath(Path(path, g.LinkFile))
		for _, s := range g.LinkSources {
			p := linkFile
			if s.File != "" {
				p = absPath(Path(linkFile, s.File))
			}
			if !slices.ContainsFunc(out, func(o Source) bool { return o.Path == p }) {
				out = append(out, Source{Path: p, Hash: s.Hash})
			}
		}
	}
	return out
}

// absPath is path made absolute, or as it is when it can't be.
func absPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// noteSources sets g's LinkSources from what was read of linkFile, its
// sources those the file records, and LinkOutOfDate to the sources
// that changed since; it adds the sources to g's LinkStamps, so that a
// source saved again is seen as a change on disk. A file that can't be
// read now is not counted out of date: there is nothing to compare.
func noteSources(g *sketch.Group, linkFile string, sources []Source) {
	g.LinkSources, g.LinkOutOfDate = nil, nil
	own, ok := hashOf(linkFile)
	if !ok {
		return
	}
	g.LinkSources = append(g.LinkSources, sketch.LinkSource{Hash: own})
	abs := absPath(linkFile)
	dir := filepath.Dir(abs)
	for _, s := range sources {
		if s.Path == abs {
			continue
		}
		file := s.Path
		if rel, err := filepath.Rel(dir, s.Path); err == nil {
			file = filepath.ToSlash(rel)
		}
		if slices.ContainsFunc(g.LinkSources, func(l sketch.LinkSource) bool { return l.File == file }) {
			continue
		}
		g.LinkSources = append(g.LinkSources, sketch.LinkSource{File: file, Hash: s.Hash})
		if now, ok := hashOf(s.Path); ok && now != s.Hash {
			g.LinkOutOfDate = append(g.LinkOutOfDate, s.Path)
		}
		if !slices.ContainsFunc(g.LinkStamps, func(l sketch.LinkStamp) bool { return l.Path == s.Path }) {
			if st, ok := stampOf(s.Path); ok {
				g.LinkStamps = append(g.LinkStamps, sketch.LinkStamp{Path: st.path, Size: st.size, ModTime: st.mtime})
			} else {
				g.LinkStamps = append(g.LinkStamps, sketch.LinkStamp{Path: s.Path, Size: sketch.MissingSize})
			}
		}
	}
}
