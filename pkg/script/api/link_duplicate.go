package api

import (
	"errors"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// Duplicate is Assembly > Duplicate Part: it adds a link group of the
// same file as this one, with the same settings, the configuration and
// parameter values it passes the model, the scale, whether a STEP file
// is read as a solid, whether the part moves in a mechanism, the colour,
// the density and the appearances, turned as this part is and moved by
// offset, in mm, from where this part is. The mates and constraints
// that name this part are not copied; the new part has none.
//
// The new group stands right after this one in the list of groups, so
// that a mechanism the part moves in (LinkGroup.Mechanism) takes the
// copy in, and is made the active group. The window moves the copy along
// the screen's right by one part width; a script gives the offset, and
// LinkGroup.Extent measures the width. Both give the same file.
func (v LinkGroup) Duplicate(offset Vec) (g Group) {
	checkFinite("an offset", offset)
	d := v.g.d
	d.change(func(sk *sketch.Sketch) {
		v.placed(sk, "Duplicate")
		// What the copy is made from must be up to date, as for a new group.
		if sk.RegenerationPending() {
			d.h.Regenerate()
			sk = d.h.Sketch()
		}
		hg, err := sk.DuplicateLink(v.g.H, offset)
		if err != nil {
			fail("%v", err)
		}
		// Made, then activated as the window does: a host that keeps its
		// own idea of the active group (the window's) learns of it.
		d.h.Regenerate()
		d.h.Activate(hg)
		g = Group{d, hg}
	})
	return g
}

// Extent is how far the part reaches along dir, a direction, in mm: its
// width seen square to it, as it stands now. Duplicate by the extent
// along a direction puts the copy beside the part along it.
func (v LinkGroup) Extent(dir Vec) (width float64) {
	checkFinite("a direction", dir)
	if dir.Magnitude() == 0 {
		fail("a direction is not the zero vector")
	}
	g := v.g
	g.d.readSolidOf(g.H, func(sk *sketch.Sketch) {
		v.placed(sk, "Extent")
		w, err := sk.LinkExtent(g.H, dir)
		if errors.Is(err, sketch.ErrNoLinkExtent) {
			fail("%s has no solid or mesh to measure", groupDescription(g.get(sk)))
		} else if err != nil {
			fail("%v", err)
		}
		width = w
	})
	return width
}
