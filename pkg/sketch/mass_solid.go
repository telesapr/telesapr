package sketch

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// massSolid is a solid as the masses take it (mass_bodies.go): a shell,
// the triangles of one that has none, or both, as a group holds its
// own. It is never changed once made, so bodies share them.
type massSolid struct {
	shell *srf.SShell
	tris  *srf.SMesh

	// made on first use
	all    *srf.SMesh
	meas   *srf.MeshMass
	lo, hi geom.Vector
	boxed  bool
}

func (s *massSolid) empty() bool {
	return (s.shell == nil || len(s.shell.Surface) == 0) && (s.tris == nil || s.tris.IsEmpty())
}

// onlyShell reports whether the solid has no triangles beside its shell.
func (s *massSolid) onlyShell() bool { return s.tris == nil || s.tris.IsEmpty() }

// mesh is the whole solid's triangles.
func (s *massSolid) mesh() *srf.SMesh {
	if s.all == nil {
		s.all = &srf.SMesh{}
		if s.shell != nil {
			s.shell.TriangulateInto(s.all)
		}
		if s.tris != nil {
			s.all.MakeFromCopyOf(s.tris)
		}
	}
	return s.all
}

// measure is what the solid encloses.
func (s *massSolid) measure() srf.MeshMass {
	if s.meas == nil {
		mm := s.mesh().Mass()
		s.meas = &mm
	}
	return *s.meas
}

func (s *massSolid) volume() float64 { return s.measure().Volume }

func (s *massSolid) box() (lo, hi geom.Vector) {
	if !s.boxed {
		if s.onlyShell() && s.shell != nil {
			s.lo, s.hi = shellBox(s.shell)
		} else {
			s.hi, s.lo = s.mesh().Bounding()
		}
		s.boxed = true
	}
	return s.lo, s.hi
}

// meets reports whether the boxes of two solids share more than a
// touch: solids side by side share no volume.
func (s *massSolid) meets(o *massSolid) bool {
	if s.empty() || o.empty() {
		return false
	}
	alo, ahi := s.box()
	blo, bhi := o.box()
	for a := range 3 {
		if math.Min(ahi.Element(a), bhi.Element(a))-math.Max(alo.Element(a), blo.Element(a)) <= geom.LengthEps {
			return false
		}
	}
	return true
}

// massSlack is how far off a volume may be for the tessellation of
// curved faces, which a Boolean makes anew: more is a Boolean gone
// wrong.
func massSlack(v float64) float64 { return 1e-6 + 1e-2*math.Abs(v) }

// less is s without t.
func (s *massSolid) less(t *massSolid) (*massSolid, bool) {
	if !s.meets(t) {
		return s, true
	}
	return s.boolean(t, false, s.volume()-t.volume())
}

// within is what of s is in t.
func (s *massSolid) within(t *massSolid) (*massSolid, bool) {
	if !s.meets(t) {
		return &massSolid{}, true
	}
	return s.boolean(t, true, 0)
}

// boolean is s less t, or what of s is in t with intersect: of the
// shells, or where they fail or there are none, of the triangles. It is
// false where both fail: a result of less than least, or of more than s,
// is a failure too, though the Boolean doesn't say so.
func (s *massSolid) boolean(t *massSolid, intersect bool, least float64) (*massSolid, bool) {
	most := s.volume()
	if intersect {
		most = min(most, t.volume())
	}
	slack := massSlack(s.volume())
	sound := func(r *massSolid) bool {
		v := r.volume()
		return !math.IsNaN(v) && v >= max(least, 0)-slack && v <= most+slack
	}
	if s.onlyShell() && t.onlyShell() {
		sh := &srf.SShell{Tol: s.shell.Tol}
		if intersect {
			sh.MakeFromIntersectionOf(s.shell, t.shell)
		} else {
			sh.MakeFromDifferenceOf(s.shell, t.shell)
		}
		if sh.BooleanFailed {
			by := &srf.SShell{Tol: s.shell.Tol}
			if by.MakeFromPiecewiseOf(s.shell, t.shell, intersect) {
				sh = by
			}
		}
		if r := (&massSolid{shell: sh}); !sh.BooleanFailed && sound(r) {
			return r, true
		}
	}
	return s.meshBoolean(t, intersect, sound)
}

// inResult is what of s is in t, the model's solid after a feature
// edited the one s is a part of. The two lie on each other all over, by
// the same faces, so the triangles are taken, which a Boolean of can't
// fail on that.
func (s *massSolid) inResult(t *massSolid) (*massSolid, bool) {
	if !s.meets(t) {
		return &massSolid{}, true
	}
	slack := massSlack(s.volume())
	return s.meshBoolean(t, true, func(r *massSolid) bool {
		v := r.volume()
		return !math.IsNaN(v) && v >= -slack && v <= min(s.volume(), t.volume())+slack
	})
}

// filled is the volume the solid has beyond the one it was edited from,
// 0 for an edit that only took away. The two share their curved faces,
// whose triangles don't agree, so the triangles' difference has a skin
// over them that looks like a fill: the shells' is taken, unless it
// failed, or found nothing where the triangles' is thicker than a skin.
func (s *massSolid) filled(from *massSolid) float64 {
	tris := &srf.SMesh{}
	tris.MakeFromDifferenceOf(s.mesh(), from.mesh())
	v := tris.CalculateVolume()
	if !s.onlyShell() || !from.onlyShell() {
		return v
	}
	sh := &srf.SShell{Tol: s.shell.Tol}
	sh.MakeFromDifferenceOf(s.shell, from.shell)
	exact := (&massSolid{shell: sh}).volume()
	// It is at least what the solid grew by.
	grew := max(0, s.volume()-from.volume())
	if sh.BooleanFailed || math.IsNaN(exact) || exact < grew-massNotice(s.volume()) || exact > v+grew+massSlack(s.volume()) {
		return v
	}
	area := 0.0
	for i := range tris.Triangles {
		area += tris.Triangles[i].Area()
	}
	if exact <= massNotice(s.volume()) && v > s.shell.Tol.ChordTolMm()*area/8 {
		return v
	}
	return exact
}

func (s *massSolid) meshBoolean(t *massSolid, intersect bool, sound func(*massSolid) bool) (*massSolid, bool) {
	m := &srf.SMesh{}
	if intersect {
		m.MakeFromIntersectionOf(s.mesh(), t.mesh())
	} else {
		m.MakeFromDifferenceOf(s.mesh(), t.mesh())
	}
	r := &massSolid{tris: m}
	return r, sound(r)
}

// moved is the solid moved as a group places a copy of one.
func (s *massSolid) moved(t geom.Vector, q geom.Quaternion, scale float64) *massSolid {
	r := &massSolid{}
	if s.shell != nil && len(s.shell.Surface) > 0 {
		r.shell = &srf.SShell{}
		r.shell.MakeFromTransformationOf(s.shell, t, q, scale)
	}
	if !s.onlyShell() {
		r.tris = &srf.SMesh{}
		r.tris.MakeFromTransformationOf(s.tris, t, q, scale)
	}
	return r
}
