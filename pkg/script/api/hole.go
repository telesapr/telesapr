package api

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/thread"
)

// HoleGroup is the view of a group of drilled holes: their sizes and
// their mouths.
type HoleGroup struct{ g Group }

// Hole drills the solid so far at every point of the active sketch, a
// sketch in a workplane, square to it: draw a datum point where each hole
// goes (Sketch.Point) and nothing else is needed. Points made
// construction are passed over. diameter and depth are mm; the depth is
// that of the full diameter, a drill's point of 118° going beyond it, and
// 0 drills through the whole solid. The holes go to the side of the
// sketch the solid is on. AsHole changes the sizes and gives the holes a
// counterbore or a countersink. The new group becomes active.
func (m FeaturesMenu) Hole(diameter, depth float64, name string) Group {
	return m.d.add(func(sk *sketch.Sketch) sketch.Group {
		g, err := sk.NewHole(diameter, depth, name)
		if err != nil {
			fail("%v", err)
		}
		return g
	}, nil)
}

// HoleFor drills as Hole does for a screw of a size, as "M6" or "M8x1":
// fit is "fine", "medium" or "coarse", its clearance hole of ISO 273
// (M1.6 to M36), or "tap", the drill for its tap, which any thread of
// Features.Thread has; "" is medium.
func (m FeaturesMenu) HoleFor(size, fit string, depth float64, name string) Group {
	f, err := thread.ParseHoleFit(fit)
	if err != nil {
		fail("%v", err)
	}
	return m.d.add(func(sk *sketch.Sketch) sketch.Group {
		g, err := sk.NewHoleFor(size, f, depth, name)
		if err != nil {
			fail("%v", err)
		}
		return g
	}, nil)
}

// AsHole is the view of a group of holes.
func (g Group) AsHole() HoleGroup {
	g.is("AsHole", "a hole", sketch.GroupHole)
	return HoleGroup{g}
}

// read runs f on the hole's group, for the method what.
func (v HoleGroup) read(what string, f func(sk *sketch.Sketch, g *sketch.Group)) {
	v.g.d.read(func(sk *sketch.Sketch) {
		group := v.g.get(sk)
		v.g.mustBe(group, sketch.GroupHole, what)
		f(sk, group)
	})
}

// change runs f, which changes the hole's group, for the method what.
func (v HoleGroup) change(what string, f func(sk *sketch.Sketch, hg core.HGroup) error) {
	v.g.d.change(func(sk *sketch.Sketch) {
		group := v.g.get(sk)
		v.g.mustBe(group, sketch.GroupHole, what)
		if err := f(sk, group.H); err != nil {
			fail("%v", err)
		}
	})
}

// Diameter is the holes' diameter in mm.
func (v HoleGroup) Diameter() (mm float64) {
	v.read("Diameter", func(_ *sketch.Sketch, g *sketch.Group) { mm = g.ValA })
	return mm
}

// SetDiameter sets the holes' diameter in mm; SetExpr with
// sketch.GroupCopies gives it an expression in the document's unit.
func (v HoleGroup) SetDiameter(mm float64) {
	v.change("SetDiameter", func(sk *sketch.Sketch, hg core.HGroup) error {
		return sk.SetHoleLength(hg, sketch.GroupCopies, mm)
	})
}

// Depth is how deep the holes are at their full diameter, in mm; 0 is
// through the solid.
func (v HoleGroup) Depth() (mm float64) {
	v.read("Depth", func(_ *sketch.Sketch, g *sketch.Group) { mm = g.ValB })
	return mm
}

// SetDepth sets how deep the holes are at their full diameter, in mm, 0
// drilling through the solid; SetExpr with sketch.GroupPitch gives it an
// expression.
func (v HoleGroup) SetDepth(mm float64) {
	v.change("SetDepth", func(sk *sketch.Sketch, hg core.HGroup) error {
		return sk.SetHoleLength(hg, sketch.GroupPitch, mm)
	})
}

// Size is the screw the holes are sized for and the fit, as HoleFor takes
// them, or "" twice where the diameter is none of a screw's.
func (v HoleGroup) Size() (size, fit string) {
	v.read("Size", func(_ *sketch.Sketch, g *sketch.Group) {
		if s, f, ok := g.HoleSize(); ok {
			size, fit = s, f.String()
		}
	})
	return size, fit
}

// SetSize gives the holes the diameter for a screw, as HoleFor takes it,
// and a counterbore or a countersink the sizes for its head.
func (v HoleGroup) SetSize(size, fit string) {
	f, err := thread.ParseHoleFit(fit)
	if err != nil {
		fail("%v", err)
	}
	v.change("SetSize", func(sk *sketch.Sketch, hg core.HGroup) error { return sk.SetHoleSize(hg, size, f) })
}

// SetPlain takes the holes' counterbore or countersink away.
func (v HoleGroup) SetPlain() {
	v.change("SetPlain", func(sk *sketch.Sketch, hg core.HGroup) error {
		return sk.SetHoleKind(hg, sketch.HolePlain)
	})
}

// SetCounterbore gives the holes a flat-bottomed bore at the mouth,
// diameter wide and depth deep in mm. With both 0 it takes the head of
// the socket head cap screw (ISO 4762) the holes are sized for, flush,
// or of holes sized for none, twice their diameter and once it deep.
func (v HoleGroup) SetCounterbore(diameter, depth float64) {
	v.change("SetCounterbore", func(sk *sketch.Sketch, hg core.HGroup) error {
		return sk.SetHoleCounterbore(hg, diameter, depth)
	})
}

// SetCountersink gives the holes a cone at the mouth, diameter wide there
// in mm and of angle degrees. With both 0 it takes the head of the
// countersunk socket screw (ISO 10642) the holes are sized for, at 90°,
// or of holes sized for none, twice their diameter.
func (v HoleGroup) SetCountersink(diameter, angle float64) {
	v.change("SetCountersink", func(sk *sketch.Sketch, hg core.HGroup) error {
		return sk.SetHoleCountersink(hg, diameter, angle)
	})
}

// Head is the holes' mouth: kind is "plain", "counterbore" or
// "countersink", with the head's diameter in mm, and its size, the depth
// of a counterbore in mm or the angle of a countersink in degrees.
func (v HoleGroup) Head() (kind string, diameter, size float64) {
	v.read("Head", func(_ *sketch.Sketch, g *sketch.Group) {
		kind, diameter = g.Hole.Kind.String(), g.ValC
		switch g.Hole.Kind {
		case sketch.HoleCounterbore:
			size = g.Extent
		case sketch.HoleCountersink:
			size = g.Hole.Sink
		case sketch.HolePlain:
		}
	})
	return kind, diameter, size
}

// Tip is the angle of the drill's point at the bottom of a blind hole, in
// degrees; 0 is a flat bottom.
func (v HoleGroup) Tip() (degrees float64) {
	v.read("Tip", func(_ *sketch.Sketch, g *sketch.Group) { degrees = g.Hole.Tip })
	return degrees
}

// SetTip sets the angle of the drill's point at the bottom of blind
// holes, in degrees, 118 when made; 0 makes the bottom flat.
func (v HoleGroup) SetTip(degrees float64) {
	v.change("SetTip", func(sk *sketch.Sketch, hg core.HGroup) error { return sk.SetHoleTip(hg, degrees) })
}

// Flipped reports whether the holes go along the normal of the sketch's
// workplane rather than against it.
func (v HoleGroup) Flipped() (yes bool) {
	v.read("Flipped", func(_ *sketch.Sketch, g *sketch.Group) { yes = g.Hole.Flip })
	return yes
}

// SetFlipped drills to the other side of the sketch: along its
// workplane's normal with yes, against it without.
func (v HoleGroup) SetFlipped(yes bool) {
	v.change("SetFlipped", func(sk *sketch.Sketch, hg core.HGroup) error { return sk.SetHoleFlip(hg, yes) })
}
