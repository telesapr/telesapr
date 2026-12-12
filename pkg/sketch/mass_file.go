package sketch

import (
	"cmp"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// What a model weighs by when another links it. A link reads the solid a
// model was saved with and not the groups that made it, so a model of
// several densities, or one whose densities come from the files it links
// in turn, is saved with its mass, its centre and its inertia
// (ModelMaterial, pkg/persist/tlspr). One of a single density set on its
// own groups needs none of it: the density is read off the groups
// (OwnDensity).

// FileMaterial is what a linked model weighs by, as its file says: one
// density, or the mass of a model of several.
type FileMaterial struct {
	// Density is the model's density in g/cm³, where it has one
	// throughout; 0 when none is set, or with Mixed.
	Density float64
	// Mixed is set for a model of several densities, or with something
	// in it that none is set for. The rest is of the model as its last
	// group leaves it, in its own frame: its volume in mm³, mass in g,
	// centre of mass and inertia about it in g·mm².
	Mixed        bool
	Volume, Mass float64
	CenterOfMass geom.Vector
	Inertia      [3][3]float64
	// Unset is set when something in it is taken at DefaultDensity, and
	// Approximate when not all of its masses are known.
	Unset, Approximate bool
}

// IsSet reports whether the model has a density at all.
func (m FileMaterial) IsSet() bool { return m.Density > 0 || m.Mixed }

// Mean is the model's density, the mean one for several, or 0 for none.
func (m FileMaterial) Mean() float64 {
	if !m.Mixed || m.Volume <= 0 {
		return m.Density
	}
	return 1000 * m.Mass / m.Volume
}

// declared is the one density of the model by what is set on its groups,
// and with links by what its links' files say, without its solids:
// several is true where it has more than one, or a part none is set for
// beside one it is.
func (sk *Sketch) declared(links bool) (d float64, several bool) {
	var cut float64
	var unset bool // a part with none
	var open bool  // the solid before the first assembled group has none yet
	solids, assembled := 0, false
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || !g.HasDensity() || g.Suppress || g.SuppressedBy.V != 0 {
			continue
		}
		cuts := g.MeshCombine == CombineDifference || g.MeshCombine == CombineIntersection
		own := g.Density
		if own == 0 && links && g.Type == GroupLinked {
			if g.LinkMaterial.Mixed && !cuts {
				return 0, true
			}
			own = g.LinkMaterial.Density
		}
		if cuts {
			if !assembled && own > 0 {
				cut = own
			}
			continue
		}
		// On its own from here: a group with none takes another's only
		// within the solid it joins.
		if g.MeshCombine == CombineAssemble && solids > 0 {
			assembled = true
		}
		solids++
		switch {
		case own == 0 && assembled:
			unset = true
		case own == 0:
			open = open || d == 0
		case d > 0 && own != d:
			return 0, true
		default:
			d = own
			if !assembled {
				open = false
			}
		}
	}
	if d == 0 {
		return cut, cut > 0 && assembled
	}
	return d, d > 0 && (unset || open)
}

// OwnDensity is the one density set on the groups of a sketch read from a
// file and not regenerated, 0 for none. It is false for a model of
// several, whose mass its file then holds, unless it was saved before
// files did.
func (sk *Sketch) OwnDensity() (gPerCm3 float64, one bool) {
	sk.markSuppressed()
	d, several := sk.declared(false)
	return d, !several
}

// ModelMaterial is what the model, as its last group leaves it, weighs by
// in a model that links it. The model must have been generated.
func (sk *Sketch) ModelMaterial() FileMaterial {
	d, several := sk.declared(true)
	if !several {
		return FileMaterial{Density: d}
	}
	if len(sk.GroupOrder) == 0 {
		return FileMaterial{}
	}
	g := sk.Group(sk.GroupOrder[len(sk.GroupOrder)-1])
	if g == nil {
		return FileMaterial{}
	}
	all := &massSolid{shell: &g.RunningShell, tris: &g.RunningMesh}
	r, err := sk.massReport(g, all.mesh())
	if err != nil || r.Volume <= 0 {
		return FileMaterial{}
	}
	return FileMaterial{Mixed: true, Volume: r.Volume, Mass: r.Mass, CenterOfMass: r.CenterOfMass, Inertia: r.Inertia,
		Unset: r.DensityUnset(), Approximate: r.Approximate()}
}

// NeedsMassSaved reports whether m, the model's ModelMaterial, has to be
// in its file for a link to know it: the groups alone don't say it.
func (sk *Sketch) NeedsMassSaved(m FileMaterial) bool {
	d, several := sk.declared(false)
	return m.Mixed || several || d != m.Density
}

// LinkDensity is the density in g/cm³ the part of link group hg weighs
// at, the mean for a linked model of several, 0 when neither the link
// nor its file has one; own is true where it is the link's, which its
// file's gives way to.
func (sk *Sketch) LinkDensity(hg core.HGroup) (gPerCm3 float64, own bool, err error) {
	g, err := sk.linkGroup(hg)
	if err != nil {
		return 0, false, err
	}
	if g.Density > 0 {
		return g.Density, true, nil
	}
	return g.LinkMaterial.Mean(), false, nil
}

// LinkedMass is the mass in g of the part link group g places, of volume
// in mm³ as placed: at the link's density or its file's, or 0 when
// neither has one for the whole of the part.
func (g *Group) LinkedMass(volume float64) float64 {
	f := g.LinkMaterial
	switch {
	case g.Density > 0:
		return math.Abs(volume) * g.Density / 1000
	case f.Mixed && f.Unset:
		return 0
	case f.Mixed:
		scale := cmp.Or(g.Scale, 1)
		return f.Mass * math.Abs(scale*scale*scale)
	}
	return math.Abs(volume) * f.Density / 1000
}
