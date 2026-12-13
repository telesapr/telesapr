package api

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Mates (roadmap 16.9, G1) are shortcuts that put two parts together
// with the constraints there are: what each makes is ordinary
// constraints, listed, edited and deleted as any. They are made in the
// active group, which places one of the parts, as a link group does.

// addUnlessRedundant adds the constraint make makes to out, unless the
// active group no longer solves with it, as when what it asks holds
// already: then it is deleted again. A group that didn't solve before
// tells nothing of the constraint, and keeps it: a mate that held
// already between parts a later part's group holds where they are, as
// links stacked on each other, is redundant there, and leaves that
// group unsolved until the parts are flagged to move, when what the
// mate asks is what keeps them together.
func (d *Doc) addUnlessRedundant(out []Constraint, build func() Constraint) []Constraint {
	d.Edit.Regen()
	before := d.Active().Solved()
	c := build()
	d.Edit.Regen()
	if !before || d.Active().Solved() {
		return append(out, c)
	}
	c.Delete()
	d.Edit.Regen()
	return out
}

// checkMate fails, before anything of the mate is added, where the
// active group can move neither part and they are not where the mate
// puts them (Sketch.CheckMate). build gives the constraints the mate is
// made of, in the active workplane where they name none.
func (d *Doc) checkMate(build func(sk *sketch.Sketch) []core.Constraint) {
	d.read(func(sk *sketch.Sketch) {
		cs := build(sk)
		for i := range cs {
			if cs[i].Workplane.V == 0 {
				cs[i].Workplane = sk.ActiveWorkplane()
			}
		}
		if err := sk.CheckMate(cs); err != nil {
			fail("%v", err)
		}
	})
}

// onConstraint is what Constrain.On makes of point and a line, a
// workplane or a face, for checkMate.
func onConstraint(sk *sketch.Sketch, point, on Entity) core.Constraint {
	c := core.Constraint{Type: core.ConstraintPtOnFace, PtA: point.H, EntityA: on.H}
	switch e := on.get(sk); {
	case isLine(e):
		c.Type = core.ConstraintPtOnLine
	case e.IsWorkplane():
		c.Type = core.ConstraintPtInPlane
	}
	return c
}

// coincidence is what Constrain.Coincident makes, for checkMate.
func coincidence(a, b Entity) core.Constraint {
	return core.Constraint{Type: core.ConstraintPointsCoincident, PtA: a.H, PtB: b.H}
}
