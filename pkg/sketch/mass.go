package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Mass properties (item 13 of doc/dev-notes/modelling_upgrades.md). A
// part is what the interference check takes for one: each group
// assembled into the model is a part, and the solid the groups before
// the first of them made is a part, as is a model that assembles
// nothing. A part joined of solids of several densities weighs each at
// its own, as mass_bodies.go tells them apart: a solid joined by a union
// keeps the whole of its volume, and a group with no density set is of
// the one last set before it, or where none is, of the first set after.
// A link with no density of its own weighs what its file says
// (Group.LinkMaterial). Where no density is set for any of a part, it
// is taken at DefaultDensity, and says so.

// DefaultDensity is the density, in g/cm³, of a part none is set for:
// water's, so that its mass in g is its volume in cm³.
const DefaultDensity = 1.0

// ErrBadDensity is a density that is not a positive number.
var ErrBadDensity = errors.New("a density is a positive number of g/cm³, or 0 for none")

// HasDensity reports whether the group's solid can be given a density:
// a group whose solid joins the model, or is assembled into it, as a
// part of its own. A fillet or a shell edits a solid that has one
// already, and a step and repeat copies it.
func (g *Group) HasDensity() bool { return g.HasCombine() }

// SetGroupDensity sets the density of the group's solid, in g/cm³, or
// clears it with 0. The caller remembers the undo state. It changes no
// geometry, so nothing regenerates.
func (sk *Sketch) SetGroupDensity(hg core.HGroup, gPerCm3 float64) error {
	g := sk.Group(hg)
	if g == nil {
		return fmt.Errorf("no group %08x", hg.V)
	}
	if !g.HasDensity() {
		return errors.New("this kind of group makes no part of its own to give a density")
	}
	if math.IsNaN(gPerCm3) || math.IsInf(gPerCm3, 0) || gPerCm3 < 0 {
		return ErrBadDensity
	}
	g.Density = gPerCm3
	return nil
}

// PartMass is the mass properties of one part. Lengths are mm, masses
// g.
type PartMass struct {
	// Group is the group that made the part: an assembled group, or
	// the last group of the solid before the first of them.
	Group core.HGroup
	// Density is what the part is taken at, in g/cm³, the mean for a
	// part of several; DensitySet is false when some of it is at
	// DefaultDensity because none is set.
	Density    float64
	DensitySet bool
	// Volume in mm³ and Mass in g.
	Volume, Mass float64
	CenterOfMass geom.Vector
	// Inertia is the inertia tensor about the part's centre of mass, in
	// g·mm²: on the diagonal the moments about the axes through it
	// along x, y and z, off it the products of inertia, negated.
	Inertia [3][3]float64
	// Materials are the solids of one density the part is joined of,
	// where it is of more than one; their volumes add up to the part's.
	Materials []MaterialMass
	// Uncertain is the volume in mm³ whose material is not known, and
	// was taken as Notes say; 0 for masses exact but for the mesh.
	Uncertain float64
	Notes     []string
}

// Approximate reports whether something of the part's mass is not
// known, as Notes say.
func (p PartMass) Approximate() bool { return len(p.Notes) > 0 }

// MaterialMass is what a part has of one density.
type MaterialMass struct {
	// Group is the group whose density it is, or that made it where
	// none is set.
	Group core.HGroup
	// Density in g/cm³, the mean for a linked model of several;
	// DensitySet is false where it, or something of the linked model, is
	// at DefaultDensity.
	Density      float64
	DensitySet   bool
	Volume, Mass float64
}

// MassReport is the mass properties of the model up to a group: its
// parts', and the whole's, the inertia about the whole's centre of
// mass.
type MassReport struct {
	Parts        []PartMass
	Volume, Mass float64
	CenterOfMass geom.Vector
	Inertia      [3][3]float64
}

// DensityUnset reports whether some part is taken at DefaultDensity
// because none is set for it.
func (r MassReport) DensityUnset() bool {
	return slices.ContainsFunc(r.Parts, func(p PartMass) bool { return !p.DensitySet })
}

// Approximate reports whether something of a part's mass is not known,
// as the part's Notes say.
func (r MassReport) Approximate() bool { return slices.ContainsFunc(r.Parts, PartMass.Approximate) }

// errNoSolid is MassProperties' error where there is nothing to weigh.
var errNoSolid = errors.New("there is no solid at the group")

// MassProperties are the mass properties of the model up to group upTo,
// from the triangles of its parts' solids, so a curved part is short
// of its volume as its mesh is, by the chord tolerance. The model must
// have been generated; the group's mesh to display is made if it is
// not.
func (sk *Sketch) MassProperties(upTo core.HGroup) (MassReport, error) {
	g := sk.Group(upTo)
	if g == nil {
		return MassReport{}, fmt.Errorf("g%03x doesn't exist", upTo.V)
	}
	g.GenerateDisplayItems(sk)
	return sk.massReport(g, &g.DisplayMesh)
}

// massReport is MassProperties with all the triangles of the model at g.
func (sk *Sketch) massReport(g *Group, all *srf.SMesh) (MassReport, error) {
	if all.IsEmpty() {
		return MassReport{}, errNoSolid
	}
	whole := &massSolid{tris: all, all: all}
	model := sk.massModel(g.H)
	var r MassReport
	switch len(model.bodies) {
	case 0:
		r.Parts = append(r.Parts, newMassBody(g.H, whole, massMaterial{by: g.H}).part(sk))
	case 1:
		// The one body is the model.
		b := model.bodies[0].clone()
		b.whole = whole
		if !model.assembled {
			b.by = g.H
		}
		r.Parts = append(r.Parts, b.part(sk))
	default:
		for _, b := range model.bodies {
			r.Parts = append(r.Parts, b.part(sk))
		}
	}
	if model.edited {
		r.settle(whole.measure(), g.H, sk)
	}
	r.combine()
	return r, nil
}

// settle makes the parts add up to the model's solid, which encloses
// mm, where a group after them joined, cut or edited it: what they come
// short of by more than the mesh of curved faces accounts for is of no
// known part, and weighs as they do in the mean.
func (r *MassReport) settle(mm srf.MeshMass, by core.HGroup, sk *Sketch) {
	rest, volume, mass := momentsOf(mm, 1), 0.0, 0.0
	for _, p := range r.Parts {
		volume += p.Volume
		mass += p.Mass
		if p.Volume != 0 {
			d := p.Density / DefaultDensity
			rest = rest.plus(momentsAbout(p.Mass, p.CenterOfMass, p.Inertia), -1/d)
		}
	}
	off := mm.Volume - volume
	if math.Abs(off) <= 1e-3*mm.Volume+1e-6 || volume <= 0 {
		return
	}
	if off < 0 {
		p := &r.Parts[len(r.Parts)-1]
		p.Uncertain += -off
		p.Notes = append(p.Notes, fmt.Sprintf("the parts have %.4g mm³ more than the model: a group after them took it away", -off))
		return
	}
	p := PartMass{Group: by, Density: 1000 * mass / volume, DensitySet: !r.DensityUnset(), Volume: off, Uncertain: off,
		Notes: []string{fmt.Sprintf("%.4g mm³ of the model is of none of its parts: it is taken at their mean density, as of %s",
			off, sk.GroupName(by))}}
	p.Mass = p.Density / 1000 * off
	p.CenterOfMass, p.Inertia = moments{}.plus(rest, p.Density).about()
	r.Parts = append(r.Parts, p)
}

// massShare is what a body has of one material.
type massShare struct {
	mat    massMaterial
	volume float64
	of     moments
}

// shares are the body's materials, with what of their volume is of no
// known material and why.
func (b *massBody) shares(sk *Sketch) (shares []massShare, loose float64, notes []string) {
	notes, loose = slices.Clone(b.notes), b.loose
	all := b.whole.measure()
	// What is of the material the body was started in is the rest, at a
	// density of one first.
	rest, left := momentsOf(all, 1), all.Volume
	add := func(mat massMaterial, volume float64, of moments) {
		if !mat.mixed && mat.density == 0 {
			if b.last.density == 0 && b.cut.density > 0 {
				mat = b.cut
			} else {
				mat.density, mat.unset = DefaultDensity, true
			}
		}
		of = moments{}.plus(of, mat.density)
		if mat.mixed {
			of = of.plus(mat.off, 1)
			if off := math.Abs(volume - mat.volume); off > 1e-3*mat.volume {
				loose += off
				notes = append(notes, fmt.Sprintf("%.4g mm³ of %s, a linked model of several densities, was cut away or overlaps: it is taken at the model's mean, %.4g g/cm³",
					off, sk.GroupName(mat.by), mat.density))
			}
		}
		for i := range shares {
			if s := &shares[i]; s.mat.same(mat) && s.mat.unset == mat.unset {
				s.volume += volume
				s.of = s.of.plus(of, 1)
				return
			}
		}
		shares = append(shares, massShare{mat, volume, of})
	}
	for _, p := range b.pieces {
		mm := p.solid.measure()
		rest = rest.plus(momentsOf(mm, 1), -1)
		left -= mm.Volume
	}
	if left > massNotice(all.Volume) || len(b.pieces) == 0 {
		add(b.start, left, rest)
	} else if left < -massSlack(all.Volume) {
		loose += -left
		notes = append(notes, fmt.Sprintf("the solids it is joined of have %.4g mm³ more than it: a Boolean of them went wrong", -left))
	}
	for _, p := range b.pieces {
		mm := p.solid.measure()
		if mm.Volume > massNotice(all.Volume) {
			add(p.mat, mm.Volume, momentsOf(mm, 1))
		}
	}
	if b.start.approx || slices.ContainsFunc(b.pieces, func(p massPiece) bool { return p.mat.approx }) {
		if len(notes) == 0 {
			notes = append(notes, "a model it links has approximate masses")
		}
	}
	return shares, loose, notes
}

// part is the body's mass properties.
func (b *massBody) part(sk *Sketch) PartMass {
	shares, loose, notes := b.shares(sk)
	if len(shares) == 1 && !shares[0].mat.mixed {
		s := shares[0]
		p := partMass(b.by, b.whole.measure(), s.mat.density, !s.mat.unset)
		p.Uncertain, p.Notes = loose, notes
		return p
	}
	p := PartMass{Group: b.by, DensitySet: true, Volume: b.whole.measure().Volume, Uncertain: loose, Notes: notes}
	var sum moments
	for _, s := range shares {
		sum = sum.plus(s.of, 1)
		p.DensitySet = p.DensitySet && !s.mat.unset
		p.Materials = append(p.Materials, MaterialMass{Group: s.mat.by, Density: s.mat.density, DensitySet: !s.mat.unset,
			Volume: s.volume, Mass: s.of.mass})
	}
	if len(p.Materials) == 1 {
		p.Materials = nil
	}
	p.Mass = sum.mass
	if p.Volume > 0 {
		p.Density = 1000 * p.Mass / p.Volume
	}
	p.CenterOfMass, p.Inertia = sum.about()
	return p
}

// asOne is the body as one material, for a copy of the whole of it: of
// its density where it has one, else of their mean.
func (b *massBody) asOne(by core.HGroup, sk *Sketch) massMaterial {
	return (&massModel{bodies: []*massBody{b}}).asOne(by, sk)
}

// asOne is the model as one material, as massBody.asOne.
func (m *massModel) asOne(by core.HGroup, sk *Sketch) massMaterial {
	var sum, flat moments
	one := massMaterial{by: by, density: -1}
	for _, b := range m.bodies {
		shares, _, notes := b.shares(sk)
		for _, s := range shares {
			sum = sum.plus(s.of, 1)
			one.volume += s.volume
			one.unset = one.unset || s.mat.unset
			switch {
			case one.density < 0:
				one.density, one.mixed = s.mat.density, s.mat.mixed
			case one.density != s.mat.density || s.mat.mixed:
				one.mixed = true
			}
		}
		one.approx = one.approx || len(notes) > 0
		flat = flat.plus(momentsOf(b.whole.measure(), 1), 1)
	}
	if one.volume <= 0 {
		return massMaterial{by: by}
	}
	if !one.mixed {
		if one.unset {
			one.density = 0
		}
		one.volume, one.unset = 0, false
		return one
	}
	one.density = 1000 * sum.mass / one.volume
	one.off = sum.plus(flat, -one.density)
	return one
}

// partMass is the part of group hg that encloses mm, at density d in
// g/cm³, which is set or DefaultDensity.
func partMass(hg core.HGroup, mm srf.MeshMass, d float64, set bool) PartMass {
	p := PartMass{Group: hg, Density: d, DensitySet: set}
	// g/cm³ is 1e-3 g/mm³.
	k := p.Density / 1000
	p.Volume, p.Mass, p.CenterOfMass = mm.Volume, mm.Volume*k, mm.CenterOfMass
	for a := range 3 {
		for b := range 3 {
			p.Inertia[a][b] = mm.Inertia[a][b] * k
		}
	}
	return p
}

// combine sums the parts: the whole's mass, its centre of mass, and its
// inertia about that centre, each part's moved there by the parallel
// axis theorem.
func (r *MassReport) combine() {
	var moment geom.Vector
	for _, p := range r.Parts {
		r.Volume += p.Volume
		r.Mass += p.Mass
		moment = moment.Plus(p.CenterOfMass.ScaledBy(p.Mass))
	}
	if r.Mass == 0 {
		return
	}
	r.CenterOfMass = moment.ScaledBy(1 / r.Mass)
	for _, p := range r.Parts {
		d := p.CenterOfMass.Minus(r.CenterOfMass)
		dd := d.Dot(d)
		for a := range 3 {
			for b := range 3 {
				x := -d.Element(a) * d.Element(b)
				if a == b {
					x += dd
				}
				r.Inertia[a][b] += p.Inertia[a][b] + p.Mass*x
			}
		}
	}
}
