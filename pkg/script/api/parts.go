package api

import "github.com/telesapr/telesapr/pkg/sketch"

// Part is a linked part of the model, as Assembly.Parts lists it and
// Assembly > Parts shows it.
type Part struct {
	// Group is the part's link group.
	Group Group
	// Label names the part as a datum's name does: the group's name, or
	// its handle and name where another group has the same name.
	Label string
	// File is the linked file, relative to the model's file, or
	// absolute while the model is unsaved.
	File string
	// State is how the part is held: "fixed" where it is (LinkGroup.Fix),
	// "moves" in a mechanism (LinkGroup.SetMoves), "mated" by
	// constraints of its own group, or "free".
	State string
	// DOF is the degrees of freedom its group was left with when last
	// solved, a mechanism's for a part that moves in one; -1 when it did
	// not solve. LinkGroup.Freedom says how a moving part moves.
	DOF int
	// Shown is that the part is in the view (LinkGroup.Shown), Suppressed that
	// it is left out of the model, Changed that its file changed on
	// disk since the link read it (LinkGroup.ChangedOnDisk).
	Shown, Suppressed, Changed bool
	// OutOfDate is that the part is a model whose saved solid is older
	// than parts it links (LinkGroup.OutOfDate).
	OutOfDate bool
}

// Parts lists the model's linked parts, one for each link group in
// the group order, with how each is held and whether it is shown. A
// hidden part is left out of what the window draws, never out of the
// solid, its exports or its mass.
func (m AssemblyMenu) Parts() (parts []Part) {
	d := m.d
	saveFile := ""
	if fn, ok := d.h.(FileNamer); ok {
		saveFile = fn.FileName()
	}
	d.read(func(sk *sketch.Sketch) {
		for _, p := range sk.Parts(saveFile) {
			parts = append(parts, Part{Group: Group{d: d, H: p.Group}, Label: p.Label, File: p.File,
				State: p.State.String(), DOF: p.DOF, Shown: p.Shown, Suppressed: p.Suppressed, Changed: p.Changed,
				OutOfDate: p.OutOfDate})
		}
	})
	return parts
}

// ShowAllParts shows every linked part the view hides (LinkGroup.SetShown,
// Isolate). It changes the view only, as View.SetSection does: no step
// of undo, nothing saved.
func (m AssemblyMenu) ShowAllParts() {
	d := m.d
	d.h.Run(func() { d.h.Sketch().ShowAllParts() })
}

// Shown reports whether the part is in the view, not hidden by SetShown
// or Isolate.
func (v LinkGroup) Shown() (shown bool) {
	g := v.g
	g.d.read(func(sk *sketch.Sketch) {
		g.mustBe(g.get(sk), sketch.GroupLinked, "Shown")
		shown = !sk.PartHidden(g.H)
	})
	return shown
}

// SetShown hides the part from the view, its solid and its entities, or
// shows it again. The solid keeps it: exports, the mass, the bill of
// materials and the interference check count it. It changes the view
// only, as View.SetSection does: no step of undo, nothing saved. A
// group's own Visible (Group.SetVisible) shows or hides its points and
// lines, not its solid.
func (v LinkGroup) SetShown(on bool) {
	g := v.g
	g.d.h.Run(func() {
		sk := g.d.h.Sketch()
		g.mustBe(g.get(sk), sketch.GroupLinked, "SetShown")
		if err := sk.HidePart(g.H, !on); err != nil {
			fail("%v", err)
		}
	})
}

// Isolate shows this part and hides every other linked part from the
// view, as SetShown does; ShowAllParts shows them again. It fails in a
// model that links no other part.
func (v LinkGroup) Isolate() {
	g := v.g
	g.d.h.Run(func() {
		sk := g.d.h.Sketch()
		g.mustBe(g.get(sk), sketch.GroupLinked, "Isolate")
		if err := sk.IsolatePart(g.H); err != nil {
			fail("can't isolate %s: %v", sk.GroupName(g.H), err)
		}
	})
}
