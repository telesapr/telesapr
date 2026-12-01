package sketch

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/telesapr/telesapr/pkg/core"
)

// A link reads its file once, when the sketch is loaded, regenerated
// whole, undone or the link is edited; a part saved again meanwhile
// would go on showing as it was. Each link group keeps the files it read
// as they were (LinkStamps), so that whoever shows the sketch can ask,
// by a stat of each and no read, which links changed on disk, and read
// just those again. Reading again is not an undo step: the sketch's own
// records do not change, and an undo reads every link from the disk
// anyway, so there is no earlier content to go back to.

// LinkStamp is a file a link read, as it was then: its absolute path,
// size and modification time; Size is -1 for a file that could not be
// read, so that it counts as changed once it can.
type LinkStamp struct {
	Path    string
	Size    int64
	ModTime time.Time
}

// MissingSize is LinkStamp.Size for a file that could not be read.
const MissingSize = -1

// Changed reports whether the file is no longer as the link read it:
// written since, removed, or there now when it was not.
func (s LinkStamp) Changed() bool {
	info, err := os.Stat(s.Path)
	if err != nil || info.IsDir() {
		return s.Size != MissingSize
	}
	return s.Size == MissingSize || info.Size() != s.Size || !info.ModTime().Equal(s.ModTime)
}

// ChangedLink is a link group whose files changed on disk since it read
// them, with those files.
type ChangedLink struct {
	Group core.HGroup
	Files []string
}

// LinksChangedOnDisk lists, in the group order, the link groups whose
// files changed on disk since the links were last read; nil when none
// did. It only stats the files, so it is cheap enough to ask whenever
// the sketch is shown.
func (sk *Sketch) LinksChangedOnDisk() []ChangedLink {
	var out []ChangedLink
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || g.Type != GroupLinked {
			continue
		}
		var files []string
		for _, st := range g.LinkStamps {
			if !slices.Contains(files, st.Path) && st.Changed() {
				files = append(files, st.Path)
			}
		}
		if len(files) > 0 {
			out = append(out, ChangedLink{Group: hg, Files: files})
		}
	}
	return out
}

// ErrNoLinkReader is ReloadLinks's error for a sketch that was not
// loaded from a file, which has nothing to read its links with.
var ErrNoLinkReader = errors.New("the sketch has no reader for its links")

// ReloadLinks reads the files of the link groups hgs again and marks the
// groups from the first of them to be regenerated. It is not an undo
// step; the caller regenerates.
func (sk *Sketch) ReloadLinks(hgs []core.HGroup) error {
	if len(hgs) == 0 {
		return nil
	}
	first := hgs[0]
	for _, hg := range hgs {
		if _, err := sk.linkGroup(hg); err != nil {
			return err
		}
		if sk.GroupsInOrder(hg, first) {
			first = hg
		}
	}
	switch {
	case sk.ReloadLinked != nil:
		sk.ReloadLinked(sk, hgs)
	case sk.ReloadAllLinked != nil:
		sk.ReloadAllLinked(sk)
	default:
		return ErrNoLinkReader
	}
	sk.MarkGroupDirty(first, false)
	return nil
}

// ReloadLinksChangedOnDisk reads again the links whose files changed on
// disk (LinksChangedOnDisk) and returns their groups, nil when none had.
func (sk *Sketch) ReloadLinksChangedOnDisk() ([]core.HGroup, error) {
	changed := sk.LinksChangedOnDisk()
	hgs := make([]core.HGroup, 0, len(changed))
	for _, c := range changed {
		hgs = append(hgs, c.Group)
	}
	if len(hgs) == 0 {
		return nil, nil
	}
	if err := sk.ReloadLinks(hgs); err != nil {
		return nil, fmt.Errorf("reloading changed links: %w", err)
	}
	return hgs, nil
}
