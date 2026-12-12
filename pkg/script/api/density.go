package api

import (
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Density is the density set on the group in g/cm³, 0 when none is: the
// solid then weighs at that of the solid it is joined to, a link at its
// file's (LinkGroup.FileDensity), and where there is none at 1
// (GroupAnalysis.MassProperties).
func (g Group) Density() (gPerCm3 float64) {
	g.d.read(func(sk *sketch.Sketch) { gPerCm3 = g.get(sk).Density })
	return gPerCm3
}

// SetDensity sets the density of the group's solid in g/cm³ (steel is
// about 7.85, aluminium 2.7, PLA 1.24), or clears it with 0, as the
// group screen's density does. A part of an assembly takes its own
// group's density. Solids of several densities joined by unions weigh
// each at its own, what two share being of the one joined last; a group
// with none set is of the one last set before it. A link's density goes
// before its file's; cleared, the part weighs what its file says again.
// Only a group whose solid joins the model or is assembled into it has
// one: an extrusion, lathe, revolve, helix, sweep, loft or link. It
// fails for another, and for a value below 0.
func (g Group) SetDensity(gPerCm3 float64) {
	g.d.change(func(sk *sketch.Sketch) {
		group := g.get(sk)
		if err := sk.SetGroupDensity(g.H, gPerCm3); err != nil {
			fail("%s: %v", groupDescription(group), err)
		}
	})
}

// FileDensity is the density the linked file gives its part in g/cm³, 0
// when it gives none: the one its groups have, or with several true the
// mean of a model of several densities, each of whose parts weighs at
// its own. The link's own density (Group.SetDensity) goes before it, and
// Group.SetDensity(0) gives it back.
func (v LinkGroup) FileDensity() (gPerCm3 float64, several bool) {
	g := v.g
	g.d.read(func(sk *sketch.Sketch) {
		m := v.placed(sk, "FileDensity").LinkMaterial
		gPerCm3, several = m.Mean(), m.Mixed
	})
	return gPerCm3, several
}
