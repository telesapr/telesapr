package sketch

import (
	"errors"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
)

// The parts of an assembly, one for each link group, as the window's
// Assembly > Parts lists them and a script's Assembly.Parts gives them:
// how each is held, whether it is shown and whether its file changed on
// disk. Hiding a part, or isolating one, is a state of the view, as the
// section view is: the model, its file and its undo do not change, and
// the part's solid and entities are only left out of what the window
// draws and picks (ShownDisplay, groupIsVisible), never out of the
// model's solid, its exports or its mass. A group's Visible, the box of
// the list of groups, is another thing: models are saved with every
// group's box cleared, to see the solids without the points and lines,
// so that it hides no solid.

// PartState is how a linked part is held in its assembly.
type PartState int

const (
	// PartFree is a part nothing holds: not fixed where it is, moving in
	// no mechanism, with no mates of its own group.
	PartFree PartState = iota
	// PartFixed is a part held where it is, its origin locked and its
	// orientation held (Sketch.LinkFixed).
	PartFixed
	// PartMated is a part held, in part or whole, by constraints of its
	// own group, its mates to the parts before it.
	PartMated
	// PartMoves is a part that moves in a mechanism (Group.LinkMoves),
	// solved together with the parts it is mated to.
	PartMoves
)

func (s PartState) String() string {
	switch s {
	case PartFixed:
		return "fixed"
	case PartMated:
		return "mated"
	case PartMoves:
		return "moves"
	}
	return "free"
}

// Part is a linked part of the model, as Sketch.Parts lists it.
type Part struct {
	Group core.HGroup
	// Label names the part as a datum's name does (Sketch.LinkLabel).
	Label string
	// File is the linked file, relative to the model's file
	// (RelativePath).
	File  string
	State PartState
	// DOF is the degrees of freedom the part's group was left with when
	// it was last solved, or -1 when it did not solve; for a part that
	// moves in a mechanism, the mechanism's.
	DOF int
	// Shown is the group's Visible, and Suppressed that it is left out
	// of the model.
	Shown, Suppressed bool
	// Changed is that a file the link read changed on disk since
	// (LinksChangedOnDisk).
	Changed bool
	// OutOfDate is that the part is a model whose saved solid is older
	// than parts it links (LinksOutOfDate).
	OutOfDate bool
}

// Parts lists the link groups of the model in the group order, each with
// how it is held and whether it is shown and changed on disk; saveFile
// is the model's file, which Part.File is named relative to. It reads
// no file but by a stat of each the links read, and counts no freedom,
// so that it is cheap enough to ask at each draw of a list of fifty
// parts.
func (sk *Sketch) Parts(saveFile string) []Part {
	// The constraints each link group holds, counted once rather than
	// for each part.
	own := map[core.HGroup]int{}
	for i := range sk.Constraints {
		own[sk.Constraints[i].Group]++
	}
	changed := map[core.HGroup]bool{}
	for _, c := range sk.LinksChangedOnDisk() {
		changed[c.Group] = true
	}
	var parts []Part
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || g.Type != GroupLinked {
			continue
		}
		dof := g.Solved.Dof
		if !g.IsSolvedOkay() {
			dof = -1
		}
		parts = append(parts, Part{
			Group: hg, Label: sk.LinkLabel(g), File: RelativePath(saveFile, g.LinkFile),
			State: sk.partState(g, own[hg]), DOF: dof,
			Shown: !sk.partsHidden[hg], Suppressed: g.Suppress || g.SuppressedBy.V != 0,
			Changed: changed[hg], OutOfDate: len(g.LinkOutOfDate) > 0,
		})
	}
	return parts
}

// CountLinkGroups is the number of link groups, the parts Parts lists,
// without the stat of their files.
func (sk *Sketch) CountLinkGroups() int {
	n := 0
	for i := range sk.Groups {
		if sk.Groups[i].Type == GroupLinked {
			n++
		}
	}
	return n
}

// PartStateOf is how link group hg's part is held; ErrNotPart for a
// group that is no link.
func (sk *Sketch) PartStateOf(hg core.HGroup) (PartState, error) {
	g := sk.Group(hg)
	if g == nil || g.Type != GroupLinked {
		return PartFree, ErrNotPart
	}
	n := 0
	for i := range sk.Constraints {
		if sk.Constraints[i].Group == hg {
			n++
		}
	}
	return sk.partState(g, n), nil
}

// partState is how link group g's part is held, given the number of
// constraints its group holds. A part held where it is counts as fixed
// before anything else, a mechanism's ground as well; then a part that
// moves in a mechanism; then one with constraints of its own other than
// those that hold it where it is.
func (sk *Sketch) partState(g *Group, constraints int) PartState {
	switch {
	case sk.LinkFixed(g.H):
		return PartFixed
	case g.LinkMoves:
		return PartMoves
	}
	for _, hc := range sk.LinkFixConstraints(g.H) {
		if c := sk.Constraint(hc); c != nil && c.Group == g.H {
			constraints--
		}
	}
	if constraints > 0 {
		return PartMated
	}
	return PartFree
}

// ErrPartAlone is IsolatePart's error for a model with no other part
// to hide.
var ErrPartAlone = errors.New("the model links no other part")

// mustBePart is ErrNotPart for a group hg that is no link group.
func (sk *Sketch) mustBePart(hg core.HGroup) error {
	if g := sk.Group(hg); g == nil || g.Type != GroupLinked {
		return fmt.Errorf("%s: %w", sk.GroupName(hg), ErrNotPart)
	}
	return nil
}

// HidePart leaves link group hg's part out of the view, its solid and
// its entities, or with hide false shows it again. It is a state of the
// view: the model, its file and its undo are as they were.
func (sk *Sketch) HidePart(hg core.HGroup, hide bool) error {
	if err := sk.mustBePart(hg); err != nil {
		return err
	}
	if !hide {
		delete(sk.partsHidden, hg)
		return nil
	}
	if sk.partsHidden == nil {
		sk.partsHidden = map[core.HGroup]bool{}
	}
	sk.partsHidden[hg] = true
	return nil
}

// PartHidden reports whether link group hg's part is left out of the
// view (HidePart).
func (sk *Sketch) PartHidden(hg core.HGroup) bool {
	return sk.partsHidden[hg]
}

// IsolatePart shows link group hg's part and hides every other linked
// part, as HidePart does.
func (sk *Sketch) IsolatePart(hg core.HGroup) error {
	if err := sk.mustBePart(hg); err != nil {
		return err
	}
	if sk.CountLinkGroups() < 2 {
		return ErrPartAlone
	}
	sk.partsHidden = map[core.HGroup]bool{}
	for i := range sk.Groups {
		if o := &sk.Groups[i]; o.Type == GroupLinked && o.H != hg {
			sk.partsHidden[o.H] = true
		}
	}
	return nil
}

// IsolatedPart is the one linked part shown when every other is hidden
// and there are others; false when no part is isolated so.
func (sk *Sketch) IsolatedPart() (core.HGroup, bool) {
	var shown core.HGroup
	n, parts := 0, 0
	for i := range sk.Groups {
		if g := &sk.Groups[i]; g.Type == GroupLinked {
			parts++
			if !sk.partsHidden[g.H] {
				shown = g.H
				n++
			}
		}
	}
	return shown, n == 1 && parts > 1
}

// ShowAllParts shows every linked part again, and reports whether one
// was hidden.
func (sk *Sketch) ShowAllParts() bool {
	was := len(sk.partsHidden) > 0
	sk.partsHidden = nil
	return was
}
