package sketch

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Explode is the exploded view of an assembly (an extension): each part
// of the active group's solid (AssemblyParts) is drawn moved away from
// the first part, the ground, by Factor times the distance between
// their centres, so that parts hidden inside others come out. It is a
// way of looking at the model, as the section view is, so it is
// neither saved nor undone, and nothing the model is made of, measured
// or exported by changes: only what is drawn (ExplodedDisplay).
type Explode struct {
	// Factor is how far the parts move, as typed: a number or an
	// expression of the parameters, 1 doubling each part's distance
	// from the ground.
	Factor string
}

// MaxExplodeFactor is the largest factor the exploded view takes:
// further than that the parts leave any view of the assembly.
const MaxExplodeFactor = 20

// SetExplode turns the exploded view on, or changes its factor (typed;
// "" is 1).
func (sk *Sketch) SetExplode(factor string) error {
	e := Explode{Factor: cleanText(factor)}
	if _, err := sk.explodeFactor(e.Factor); err != nil {
		return err
	}
	sk.Explode = &e
	return nil
}

// ClearExplode turns the exploded view off.
func (sk *Sketch) ClearExplode() { sk.Explode = nil }

// ExplodeFactor is the exploded view's factor now, 0 when it is off.
func (sk *Sketch) ExplodeFactor() float64 {
	if sk.Explode == nil {
		return 0
	}
	f, err := sk.explodeFactor(sk.Explode.Factor)
	if err != nil {
		// A parameter the factor names was changed since: the
		// parts stay where they are.
		return 0
	}
	return f
}

// explodeFactor is typed factor text as a number.
func (sk *Sketch) explodeFactor(text string) (float64, error) {
	if text == "" {
		return 1, nil
	}
	e, _, err := sk.parseNamed(text)
	if err != nil {
		return 0, err
	}
	vars := make(map[string]float64, len(sk.Parameters))
	for _, p := range sk.Parameters {
		vars[p.Name] = p.Value
	}
	v := e.Eval(nil, vars)
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return 0, fmt.Errorf("the factor '%s' is not a number", text)
	case v < 0:
		return 0, errors.New("the factor is negative")
	case v > MaxExplodeFactor:
		return 0, fmt.Errorf("the factor is more than %d", MaxExplodeFactor)
	}
	return v, nil
}

// ExplodedPart is a part of the exploded view: the assembly part and
// how far it is drawn moved.
type ExplodedPart struct {
	Group core.HGroup
	Name  string
	// Move is what the part is drawn moved by, in mm.
	Move geom.Vector
}

// explodedDisplay is group g's display with its parts moved apart, and
// what it was made from.
type explodedDisplay struct {
	key      explodedKey
	parts    []ExplodedPart
	mesh     srf.SMesh
	outlines srf.SOutlineList
	// groupPart is the part each group's lines and points go with: a
	// part's own groups and the sketches its solid is made from.
	groupPart map[core.HGroup]int
	// boxes are the parts' boxes where the model has them.
	boxes []partBox
	// meshCorners finds the moved triangles of linked meshes, which
	// have no face, by their corners in mesh (part_triangles.go).
	meshCorners map[triangleCorners]core.HGroup
}

// explodedKey is what an exploded display depends on: the display mesh
// (by its triangles, as a regeneration or a drag remakes it), the
// sketch's generation, the factor and whether outlines are drawn.
type explodedKey struct {
	generation  uint64
	triangles   int
	first, last geom.Vector
	factor      float64
	outlines    bool
	// src is the mesh taken apart: the display with the hidden parts
	// left out (display_shown.go), a new mesh when they change.
	src *srf.SMesh
}

// ExplodedDisplay is group g's display mesh and outlines with the parts
// of its assembly moved apart as the exploded view has them, and the
// parts and their moves. ok is false when the view is off, or g's solid
// is no assembly of two parts or more: g's own display is drawn then.
// The display is made again only when g's display or the factor
// changed.
func (sk *Sketch) ExplodedDisplay(g *Group) (m *srf.SMesh, o *srf.SOutlineList, parts []ExplodedPart, ok bool) {
	f := sk.ExplodeFactor()
	if sk.Explode == nil || g == nil {
		return nil, nil, nil, false
	}
	src, _ := sk.ShownDisplay(g)
	if len(src.Triangles) == 0 {
		return nil, nil, nil, false
	}
	show := sk.visibility()
	tris := src.Triangles
	key := explodedKey{generation: sk.Generation, triangles: len(tris), first: tris[0].A,
		last: tris[len(tris)-1].C, factor: f, outlines: show.Edges || show.Outlines, src: src}
	if ed := g.exploded; ed != nil && ed.key == key {
		return &ed.mesh, &ed.outlines, ed.parts, len(ed.parts) > 0
	}
	ed := &explodedDisplay{key: key}
	g.exploded = ed
	sk.explode(g, src, ed)
	ed.mesh.Finish()
	ed.outlines.Finish()
	return &ed.mesh, &ed.outlines, ed.parts, len(ed.parts) > 0
}

// explode fills ed with g's display taken apart by parts and moved.
func (sk *Sketch) explode(g *Group, src *srf.SMesh, ed *explodedDisplay) {
	aps := sk.ExplodedParts(g.H)
	if len(aps) < 2 {
		return
	}
	partOf := sk.partOfFaceGroups(g.H, aps)
	inParts := func(h core.HGroup) bool { _, ok := partOf[h]; return ok }
	corners := sk.meshCorners(inParts)
	var surfaces *meshSurfaces
	surfacesMade := false
	// meshGroup is the part group of each triangle with no face that
	// was found, by its corners, for PartMesh in the moved display.
	var meshGroup map[triangleCorners]core.HGroup

	// Each triangle to its part by the group that made it
	// (triangleGroup), or a linked mesh's triangle cut by a Boolean by
	// the mesh it lies on (meshSurfaces); one a later group made, as a
	// hole cut through the assembly, to the part it touches or else the
	// smallest part whose box holds it (assignRest).
	byPart := make([][]srf.STriangle, len(aps))
	boxes := make([]partBox, len(aps))
	var rest []srf.STriangle
	for _, tr := range src.Triangles {
		hg, found := triangleGroup(&tr, corners)
		if !found && tr.Meta.Face == 0 {
			if !surfacesMade {
				surfaces, surfacesMade = sk.newMeshSurfaces(inParts), true
			}
			hg, found = surfaces.find(&tr)
		}
		i, ok := partOf[hg]
		if !found || !ok {
			rest = append(rest, tr)
			continue
		}
		if tr.Meta.Face == 0 {
			if meshGroup == nil {
				meshGroup = make(map[triangleCorners]core.HGroup)
			}
			meshGroup[cornersOf(&tr)] = hg
		}
		byPart[i] = append(byPart[i], tr)
		boxes[i].add(tr.A, tr.B, tr.C)
	}
	stay := assignRest(byPart, boxes, rest)

	moves := explodeMoves(boxes, ed.key.factor)
	ed.boxes = boxes
	ed.groupPart = sk.groupsOfParts(partOf)
	for i, ap := range aps {
		ed.parts = append(ed.parts, ExplodedPart{Group: ap.Group, Name: ap.Name, Move: moves[i]})
		var pm srf.SMesh
		for _, tr := range byPart[i] {
			hg, mesh := meshGroup[cornersOf(&tr)]
			tr.A, tr.B, tr.C = tr.A.Plus(moves[i]), tr.B.Plus(moves[i]), tr.C.Plus(moves[i])
			pm.Triangles = append(pm.Triangles, tr)
			if mesh {
				if ed.meshCorners == nil {
					ed.meshCorners = make(map[triangleCorners]core.HGroup)
				}
				ed.meshCorners[cornersOf(&tr)] = hg
			}
		}
		ed.mesh.Triangles = append(ed.mesh.Triangles, pm.Triangles...)
		if ed.key.outlines {
			sk.addOutlines(&pm, &ed.outlines)
		}
	}
	if len(stay) > 0 {
		pm := srf.SMesh{Triangles: stay}
		ed.mesh.Triangles = append(ed.mesh.Triangles, stay...)
		if ed.key.outlines {
			sk.addOutlines(&pm, &ed.outlines)
		}
	}
	ed.mesh.PrecomputeTransparency()
}

// addOutlines adds the edges of one part's mesh to o, found in that
// mesh alone, so that where two parts touched each shows its own.
func (sk *Sketch) addOutlines(m *srf.SMesh, o *srf.SOutlineList) {
	var raw, built srf.SOutlineList
	m.MakeOutlinesPacedInto(&raw, srf.EdgeSharpOrFace, sk.kernelPace())
	var builder srf.PolylineBuilder
	builder.MakeFromOutlines(&raw)
	builder.GenerateOutlines(&built)
	o.Outlines = append(o.Outlines, built.Outlines...)
}

// assignRest puts the triangles of rest, which no part made, into the
// parts of byPart and gives those left over. A triangle goes with the
// part it touches: a hole's wall, or a face a link cut from the parts
// leaves, shares its corners with the faces of the part it was cut
// from, and the triangles of a face reach them through one another. A
// triangle touching two parts goes with the one more of its corners are
// on; one touching none, with the smallest part whose box holds its
// centre (smallestHolding), else it is left.
func assignRest(byPart [][]srf.STriangle, boxes []partBox, rest []srf.STriangle) []srf.STriangle {
	if len(rest) == 0 {
		return nil
	}
	// The part each corner is on, many for one on two parts' faces.
	const many = -1
	at := make(map[[3]int64]int)
	mark := func(tr *srf.STriangle, i int) {
		for _, p := range [3]geom.Vector{tr.A, tr.B, tr.C} {
			k := cornerKey(p)
			if j, ok := at[k]; ok && j != i {
				at[k] = many
			} else {
				at[k] = i
			}
		}
	}
	for i := range byPart {
		for j := range byPart[i] {
			mark(&byPart[i][j], i)
		}
	}
	part := make([]int, len(rest))
	for j := range part {
		part[j] = many
	}
	for changed := true; changed; {
		changed = false
		for j := range rest {
			if part[j] != many {
				continue
			}
			if i := cornerVote(at, &rest[j]); i != many {
				part[j], changed = i, true
				mark(&rest[j], i)
			}
		}
	}
	var stay []srf.STriangle
	for j, tr := range rest {
		i := part[j]
		if i == many {
			i = smallestHolding(boxes, tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0/3))
		}
		if i < 0 {
			stay = append(stay, tr)
			continue
		}
		byPart[i] = append(byPart[i], tr)
	}
	return stay
}

// cornerVote is the part more of tr's corners are on than any other,
// by at (assignRest), -1 for none or a tie.
func cornerVote(at map[[3]int64]int, tr *srf.STriangle) int {
	var parts, votes [3]int
	n := 0
	for _, p := range [3]geom.Vector{tr.A, tr.B, tr.C} {
		i, ok := at[cornerKey(p)]
		if !ok || i < 0 {
			continue
		}
		k := 0
		for k < n && parts[k] != i {
			k++
		}
		if k == n {
			parts[n] = i
			n++
		}
		votes[k]++
	}
	best, tie := -1, false
	for k := range n {
		switch {
		case best < 0 || votes[k] > votes[best]:
			best, tie = k, false
		case votes[k] == votes[best]:
			tie = true
		}
	}
	if best < 0 || tie {
		return -1
	}
	return parts[best]
}

// cornerKey is a corner rounded to a grid finer than the model's
// tolerance, so that the corners two faces share, computed each from
// the curve between them, are one key.
func cornerKey(p geom.Vector) [3]int64 {
	const grid = 1e-5
	return [3]int64{int64(math.Round(p.X / grid)), int64(math.Round(p.Y / grid)), int64(math.Round(p.Z / grid))}
}

// smallestHolding is the place in boxes of the smallest box that holds
// p, -1 for none.
func smallestHolding(boxes []partBox, p geom.Vector) int {
	best, bestSize := -1, math.Inf(1)
	for i := range boxes {
		if boxes[i].holds(p) && boxes[i].size() < bestSize {
			best, bestSize = i, boxes[i].size()
		}
	}
	return best
}

// ExplodedParts are the parts of the solid up to group upTo that the
// exploded view moves, in the group order, their moves not yet known:
// those of the assembly (AssemblyParts), and the parts of triangles, a
// linked mesh or a link forced to a mesh, which AssemblyParts leaves
// out as having no shell to measure, and a link unioned with the
// assembly after its first part is assembled, solid or mesh, which
// AssemblyParts counts as no part of its own.
func (sk *Sketch) ExplodedParts(upTo core.HGroup) []ExplodedPart {
	var parts []ExplodedPart
	var before *Group
	assembled := false
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g != nil && !g.Suppress && sk.SuppressedReason(hg) == "" {
			solid := g.IsMeshGroup() || g.Type == GroupLinked || g.Type == GroupMirror
			switch {
			case solid && g.MeshCombine == CombineAssemble:
				if !assembled && before != nil &&
					(len(before.RunningShell.Surface) > 0 || len(before.RunningMesh.Triangles) > 0) {
					parts = append(parts, ExplodedPart{Group: before.H, Name: before.Name})
				}
				assembled = true
				if len(g.ThisShell.Surface) > 0 || len(g.ThisMesh.Triangles) > 0 {
					parts = append(parts, ExplodedPart{Group: hg, Name: g.partName()})
				}
			case assembled && g.Type == GroupLinked && g.MeshCombine == CombineUnion:
				// A part joined to the assembly is still one to
				// take out of it. One cut from it leaves no solid of
				// its own: its faces go with the part it cut
				// (assignRest).
				if len(g.ThisShell.Surface) > 0 || len(g.ThisMesh.Triangles) > 0 {
					parts = append(parts, ExplodedPart{Group: hg, Name: g.partName()})
				}
			case solid && !assembled:
				before = g
			}
		}
		if hg == upTo {
			break
		}
	}
	return parts
}

// partName is the name of the part group g makes: a linked file's
// name, else the group's.
func (g *Group) partName() string {
	if g.Type == GroupLinked && g.LinkFile != "" {
		base := filepath.Base(g.LinkFile)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return g.Name
}

// groupsOfParts is the part the lines and points of each group go with
// in the exploded view: the groups whose faces are the part's
// (partOf), and the sketches a part's group is made from.
func (sk *Sketch) groupsOfParts(partOf map[core.HGroup]int) map[core.HGroup]int {
	gp := maps.Clone(partOf)
	// In the group order, so that a sketch two parts are made from
	// goes with the first.
	for _, hg := range sk.GroupOrder {
		i, ok := partOf[hg]
		g := sk.Group(hg)
		if !ok || g == nil {
			continue
		}
		src := sk.Group(g.OpA)
		if src == nil || src.Type != GroupDrawingWorkplane && src.Type != GroupDrawing3D {
			continue
		}
		if _, ok := gp[src.H]; !ok {
			gp[src.H] = i
		}
	}
	return gp
}

// ExplodedMoveOf is how far the exploded view of group g's assembly
// draws the lines and points of group hg: by the move of the part hg
// goes with, a part's own groups and the sketches its solid is made
// from. ok is false, with no move, for a group that goes with no part,
// and when the view is off or g's solid is one part.
func (sk *Sketch) ExplodedMoveOf(g *Group, hg core.HGroup) (move geom.Vector, ok bool) {
	_, _, parts, on := sk.ExplodedDisplay(g)
	if !on {
		return geom.Vector{}, false
	}
	i, ok := g.exploded.groupPart[hg]
	if !ok {
		return geom.Vector{}, false
	}
	return parts[i].Move, true
}

// ExplodedThreadMove is how far the exploded view draws the cosmetic
// thread b of group g's solid: by the part of the group its circle is
// in, or else by the smallest part whose box holds the thread's start.
// Zero when the view is off.
func (sk *Sketch) ExplodedThreadMove(g *Group, b ThreadBand) geom.Vector {
	_, _, parts, ok := sk.ExplodedDisplay(g)
	if !ok {
		return geom.Vector{}
	}
	ed := g.exploded
	if h := sk.Group(b.Helix); h != nil {
		if c := sk.Entity(h.Thread.Circle); c != nil {
			if i, ok := ed.groupPart[c.Group]; ok {
				return parts[i].Move
			}
		}
	}
	if i := smallestHolding(ed.boxes, b.Origin); i >= 0 {
		return parts[i].Move
	}
	return geom.Vector{}
}

// partOfFaceGroups maps each group whose faces belong to a part to that
// part's place in aps: an assembled group to its own, and the groups
// that made the solid before the first assembled one to that solid's.
func (sk *Sketch) partOfFaceGroups(upTo core.HGroup, aps []ExplodedPart) map[core.HGroup]int {
	partOf := make(map[core.HGroup]int, len(aps))
	for i, ap := range aps {
		partOf[ap.Group] = i
	}
	if first := sk.Group(aps[0].Group); first != nil && first.MeshCombine != CombineAssemble {
		for _, hg := range sk.GroupOrder {
			partOf[hg] = 0
			if hg == first.H || hg == upTo {
				break
			}
		}
	}
	return partOf
}

// explodeMoves are the parts' moves for factor f, from their boxes:
// the first part, the ground, stays; another moves away from the
// ground's centre by f times its own centre's distance from it. A part
// centred on the ground, as a shaft through a hub, has no direction to
// go: it moves up the Z axis by f times its size, those after it
// further, one above the other.
func explodeMoves(boxes []partBox, f float64) []geom.Vector {
	moves := make([]geom.Vector, len(boxes))
	if len(boxes) == 0 || boxes[0].empty() {
		return moves
	}
	var all partBox
	for _, b := range boxes {
		all.merge(b)
	}
	ground := boxes[0].centre()
	tiny := 1e-6 * math.Max(all.size(), 1)
	up := 0.0
	for i := 1; i < len(boxes); i++ {
		if boxes[i].empty() {
			continue
		}
		d := boxes[i].centre().Minus(ground)
		if d.Magnitude() > tiny {
			moves[i] = d.ScaledBy(f)
			continue
		}
		up += boxes[i].size()
		moves[i] = geom.Vector{Z: up * f}
	}
	return moves
}

// partBox is an axis-aligned bounding box; the zero box is empty.
type partBox struct {
	lo, hi geom.Vector
	n      int
}

func (b *partBox) add(ps ...geom.Vector) {
	for _, p := range ps {
		if b.n == 0 {
			b.lo, b.hi = p, p
		} else {
			b.lo = geom.Vector{X: min(b.lo.X, p.X), Y: min(b.lo.Y, p.Y), Z: min(b.lo.Z, p.Z)}
			b.hi = geom.Vector{X: max(b.hi.X, p.X), Y: max(b.hi.Y, p.Y), Z: max(b.hi.Z, p.Z)}
		}
		b.n++
	}
}

func (b *partBox) merge(o partBox) {
	if o.n > 0 {
		b.add(o.lo, o.hi)
	}
}

func (b *partBox) empty() bool { return b.n == 0 }

func (b *partBox) centre() geom.Vector { return b.lo.Plus(b.hi).ScaledBy(0.5) }

// size is the partBox's diagonal.
func (b *partBox) size() float64 {
	if b.n == 0 {
		return 0
	}
	return b.hi.Minus(b.lo).Magnitude()
}

func (b *partBox) holds(p geom.Vector) bool {
	return b.n > 0 && p.X >= b.lo.X && p.X <= b.hi.X && p.Y >= b.lo.Y && p.Y <= b.hi.Y && p.Z >= b.lo.Z && p.Z <= b.hi.Z
}
