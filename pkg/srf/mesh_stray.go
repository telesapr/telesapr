package srf

import "github.com/telesapr/telesapr/pkg/geom"

// MeshStray is how far a mesh lies off the surfaces it stands for, at the
// worst, where that is further than a mesh of them should: twice the chord
// tolerance. Two curved faces that touch, or all but touch, have no meshes
// within it that don't cross, and are drawn by ones that lie further off
// (mendDelaunayCrossings). The zero MeshStray is of a mesh that keeps to
// its surfaces.
type MeshStray struct {
	// Far is how far off, and Tol the chord tolerance of the mesh, in mm.
	Far, Tol float64
	// At is a point of the mesh as far off.
	At geom.Vector
}

// worse is the one of s and o that is further off.
func (s MeshStray) worse(o MeshStray) MeshStray {
	if o.Far > s.Far {
		return o
	}
	return s
}

// StraysAs has the mesh lie as far off its surfaces as those of ms do, for
// one made of theirs by a Boolean. What of theirs lies off may be cut away
// in it.
func (m *SMesh) StraysAs(ms ...*SMesh) {
	for _, o := range ms {
		m.Stray = m.Stray.worse(o.Stray)
	}
}
