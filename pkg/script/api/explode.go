package api

import "github.com/telesapr/telesapr/pkg/sketch"

// Explode is the state of the exploded view, as its screen shows it,
// and where it draws the parts of the active group's assembly.
type Explode struct {
	// On is whether the exploded view is on; the rest is zero when it
	// is off.
	On bool
	// Factor is how far the parts move, as typed: 1 doubles each
	// part's distance from the first part.
	Factor string
	// Parts are the active group's assembly parts and how far each is
	// drawn moved; none when its solid is no assembly of two parts or
	// more.
	Parts []ExplodedPart
}

// ExplodedPart is a part of the exploded view.
type ExplodedPart struct {
	// Group is the group that made the part: a link, an assembled
	// group, or the last group of the solid before the first of them.
	Group Group
	// Name is the part's: the linked file's or the group's.
	Name string
	// Move is what the part is drawn moved by, in mm.
	Move Vec
}

// SetExplode turns the exploded view on, or changes how far it moves
// the parts: each part of the active group's assembly is drawn moved
// away from the first part by factor (a number or an expression of the
// parameters, 0 to 20, "" for 1) times the distance between their
// centres; a part centred on the first goes up the Z axis. It is a way
// of looking, as View > Explode Parts is: not saved and not undone,
// and nothing measured or exported moves. Render draws it too.
func (m ViewMenu) SetExplode(factor string) {
	d := m.d
	d.h.Run(func() {
		if err := d.h.Sketch().SetExplode(factor); err != nil {
			fail("%v", err)
		}
	})
}

// ClearExplode turns the exploded view off.
func (m ViewMenu) ClearExplode() {
	d := m.d
	d.h.Run(func() { d.h.Sketch().ClearExplode() })
}

// Explode is the exploded view's state and where it draws the parts.
func (m ViewMenu) Explode() (e Explode) {
	d := m.d
	d.readMesh(func(sk *sketch.Sketch) {
		if sk.Explode == nil {
			return
		}
		e.On, e.Factor = true, sk.Explode.Factor
		g := sk.Group(sk.ActiveGroup())
		if g == nil {
			return
		}
		g.GenerateDisplayItems(sk)
		_, _, parts, _ := sk.ExplodedDisplay(g)
		for _, p := range parts {
			e.Parts = append(e.Parts, ExplodedPart{Group: Group{d: d, H: p.Group}, Name: p.Name, Move: p.Move})
		}
	})
	return e
}
