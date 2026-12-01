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

// ErrNoLinkExtent is what LinkExtent returns for a link that has made
// no solid and no mesh yet, such as one whose file is missing.
var ErrNoLinkExtent = errors.New("the part has no solid or mesh to measure")

// DuplicateLink adds a second link group of the file link group hg
// links: the same link settings (the configuration and values it
// passes into the model, the scale, whether a STEP file is read as a
// solid, whether the part moves in a mechanism, the colour, the
// density and the appearances), placed where hg's part is, turned as it
// is, moved by offset, in mm. The mates and constraints that name the
// part are not copied: the copy is a new part to mate.
//
// The group goes in right after hg, so that the run of flagged links
// that a mechanism is (Mechanism) is lengthened by a copy of a part in
// it and never broken by one, which a group put at the end of the list
// could do with another between. Nothing refers to it yet, so the
// groups after it need no change. It becomes the active group and is
// made at the next regeneration. The caller remembers the undo state.
func (sk *Sketch) DuplicateLink(hg core.HGroup, offset geom.Vector) (core.HGroup, error) {
	src, err := sk.linkGroup(hg)
	if err != nil {
		return core.HGroup{}, err
	}
	if s := offset.X + offset.Y + offset.Z; math.IsNaN(s) || math.IsInf(s, 0) {
		return core.HGroup{}, fmt.Errorf("an offset of %v is not a place", offset)
	}
	var pose [7]float64
	for i := range pose {
		p := sk.Param(src.H.Param(i))
		if p == nil {
			return core.HGroup{}, fmt.Errorf("group %s has not been placed yet", src.Name)
		}
		pose[i] = p.Val
	}

	g := Group{
		Visible:           src.Visible,
		Color:             src.Color,
		Type:              GroupLinked,
		Name:              src.Name,
		MeshCombine:       src.MeshCombine,
		ForceToMesh:       src.ForceToMesh,
		Scale:             src.Scale,
		ExprScale:         src.ExprScale,
		LinkFile:          src.LinkFile,
		LinkAsSolid:       src.LinkAsSolid,
		LinkMoves:         src.LinkMoves,
		LinkConfiguration: src.LinkConfiguration,
		LinkParams:        slices.Clone(src.LinkParams),
		Appearance:        src.Appearance,
		FaceAppearances:   slices.Clone(src.FaceAppearances),
		Density:           src.Density,
		Order:             src.Order + 1,
	}
	for i := range sk.Groups {
		if sk.Groups[i].Order > src.Order {
			sk.Groups[i].Order++
		}
	}
	h := sk.AddGroup(g)

	// The placement is seeded as a regeneration's guesses are: a param
	// the last regeneration had keeps its value, so the group is made
	// where it is to be, and a solve with no mates leaves it there.
	pose[0] += offset.X
	pose[1] += offset.Y
	pose[2] += offset.Z
	for i, v := range pose {
		sk.SeedParam(h.Param(i), v)
	}

	sk.Active = h
	if sk.ReloadAllLinked != nil {
		sk.ReloadAllLinked(sk)
	}
	sk.ScheduleAdded(h)
	return h, nil
}

// LinkExtent is how far the link group hg's part reaches along dir, a
// direction, not necessarily a unit vector: the width of the part seen
// square to it, in mm, from its mesh or, for a part read as a solid,
// its faces' triangles, where it stands now. The window puts a
// duplicate beside its part by it.
func (sk *Sketch) LinkExtent(hg core.HGroup, dir geom.Vector) (float64, error) {
	g, err := sk.linkGroup(hg)
	if err != nil {
		return 0, err
	}
	if dir.Magnitude() == 0 {
		return 0, errors.New("a direction is needed to measure along")
	}
	dir = dir.WithMagnitude(1)
	lo, hi := math.Inf(1), math.Inf(-1)
	add := func(m *srf.SMesh) {
		for _, t := range m.Triangles {
			for _, p := range [3]geom.Vector{t.A, t.B, t.C} {
				v := dir.Dot(p)
				lo, hi = min(lo, v), max(hi, v)
			}
		}
	}
	add(&g.ThisMesh)
	if len(g.ThisMesh.Triangles) == 0 && len(g.ThisShell.Surface) > 0 {
		var m srf.SMesh
		g.ThisShell.TriangulateInto(&m)
		add(&m)
	}
	if hi < lo {
		return 0, ErrNoLinkExtent
	}
	return hi - lo, nil
}
