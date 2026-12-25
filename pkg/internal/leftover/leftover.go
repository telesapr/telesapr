// Package leftover keeps the autosaves of drawings that have no file of
// their own yet, one for each running program, and finds the ones that
// a program that ended without saving or giving up its drawing left.
//
// An autosave is two files in one folder: the drawing, and a lock that
// the program holds open while it runs, so that whether it still does
// is told by the system and not by a process number that another program
// may have since. The lock's text is the folder the program worked in,
// which the drawing's links may be relative to.
package leftover

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const lockExt = ".lock"

// errHeld is what hold gives for a lock another program has.
var errHeld = errors.New("the lock is held")

// Slot is a place for the autosave of one drawing, held by this program.
type Slot struct {
	// Model is the drawing's file, which may not be there yet.
	Model string
	// Dir is the folder the program that made it worked in, "" where
	// that isn't known.
	Dir string
	// When is when the drawing was last written; zero before.
	When time.Time

	name string    // of the lock's file
	lock io.Closer // what holds it
}

// New makes a slot in dir, which it makes too, for a drawing whose file
// has the extension ext.
func New(dir, ext string) (*Slot, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	wd, _ := os.Getwd() // "" where it isn't known
	stamp := time.Now().Format("20060102-150405")
	for i := 0; ; i++ {
		base := filepath.Join(dir, fmt.Sprintf("untitled-%s-%d-%d", stamp, os.Getpid(), i))
		f, err := os.OpenFile(base+lockExt, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) && i < 1000 {
			continue
		}
		if err != nil {
			return nil, err
		}
		lock, err := hold(f)
		if errors.Is(err, errHeld) {
			_ = f.Close()
			continue
		}
		if err == nil {
			_, err = f.WriteString(wd)
		} else {
			lock = f
		}
		if err != nil {
			_ = lock.Close()
			_ = os.Remove(base + lockExt)
			return nil, err
		}
		return &Slot{Model: base + "." + ext, Dir: wd, name: base + lockExt, lock: lock}, nil
	}
}

// Find gives the drawings of extension ext left in dir by programs that
// run no more, the last written first, each held so that no other
// program finds it too until it is let go or removed.
func Find(dir, ext string) []*Slot {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var left []*Slot
	for _, e := range entries {
		base, isLock := strings.CutSuffix(filepath.Join(dir, e.Name()), lockExt)
		if !isLock {
			continue
		}
		lock := claim(base + lockExt)
		if lock == nil {
			continue
		}
		s := &Slot{Model: base + "." + ext, name: base + lockExt, lock: lock}
		if fi, err := os.Stat(s.Model); err == nil {
			s.When = fi.ModTime()
		} else {
			// Its program ended before it wrote the drawing.
			s.Remove()
			continue
		}
		if wd, err := os.ReadFile(base + lockExt); err == nil {
			s.Dir = string(wd)
		}
		left = append(left, s)
	}
	slices.SortFunc(left, func(a, b *Slot) int { return b.When.Compare(a.When) })
	return left
}

// LetGo leaves the drawing for the next program that looks.
func (s *Slot) LetGo() {
	_ = s.lock.Close()
}

// Remove deletes the drawing and gives up its place.
func (s *Slot) Remove() {
	_ = os.Remove(s.Model)
	_ = s.lock.Close()
	_ = os.Remove(s.name)
}
