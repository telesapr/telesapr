package sketch

import (
	"errors"

	"github.com/telesapr/telesapr/pkg/core"
)

// A link to a model reads the solid the model was saved with, which
// was made from the files the model links in turn as they were then. A
// part saved again since leaves that solid out of date, though the
// model's own file is unchanged, so a stat of the linked file
// (LinkStamps) cannot tell. Each link group therefore records what it
// read was made from, the linked file and, for a model, what that
// model's file records of its own links, each with a hash of its
// contents (LinkSources); the file holds them, so that the next model
// up can compare a linked model's record with the files as they are
// now. A hash rather than a time keeps a save the same bytes on every
// machine and through a checkout.

// LinkSource is a file what a link read was made from, as it was then.
type LinkSource struct {
	// File is the file relative to the folder of the file the link
	// names, with / separators, or absolute where it can't be named so;
	// "" is the linked file itself.
	File string
	// Hash is a hash of the file's contents, in hexadecimal.
	Hash string
}

// LinksOutOfDate lists, in the group order, the link groups that read
// a model whose saved solid is older than the files it was made from:
// a part the model links was saved again since the model was. Files
// lists those parts. It is nil when no link did; it reads no file, the
// links' reading having compared them.
func (sk *Sketch) LinksOutOfDate() []ChangedLink {
	var out []ChangedLink
	for _, hg := range sk.GroupOrder {
		if g := sk.Group(hg); g != nil && g.Type == GroupLinked && len(g.LinkOutOfDate) > 0 {
			out = append(out, ChangedLink{Group: hg, Files: g.LinkOutOfDate})
		}
	}
	return out
}

// ErrNotAModel is SetLinkRegenerate's error for a link whose file was
// not read as a model, which there is nothing to regenerate of.
var ErrNotAModel = errors.New("the linked file was not read as a model")

// SetLinkRegenerate has the link group hg regenerate the model it links,
// its own links read as they are now, rather than read the solid the
// model was saved with; off, it reads the saved solid again. A link
// passing the model values regenerates it either way. The caller
// remembers the undo state.
func (sk *Sketch) SetLinkRegenerate(hg core.HGroup, on bool) error {
	g, err := sk.linkGroup(hg)
	if err != nil {
		return err
	}
	if g.LinkRegenerate == on {
		return nil
	}
	if on && !g.LinkModelRead {
		return ErrNotAModel
	}
	g.LinkRegenerate = on
	sk.reloadLink(hg)
	return nil
}
