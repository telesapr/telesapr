package sketch

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A feature's source, the group it is made from (OpA), can be changed
// after it is made, as its other inputs can (feature_inputs.go): an
// extrusion takes another sketch, a step and repeat another group's
// solid. The feature keeps all else: its depth, its axis, its path, the
// steps of its copies. What it makes of the new source are other
// entities, with handles of their own: a later constraint or workplane
// on one it made of the old source is deleted and listed at the next
// regeneration, and an edge or a face a later group picked there is no
// longer in the solid, which that group says.
//
// A face no entity stands for, as a cylinder's, is named by its place
// among the faces of the group that made it, and the same place in the
// new solid is another face. So what later groups picked by such names
// is taken from them and listed (breakPlaces), rather than left to mean
// something else.

// HasSource reports whether the group is made from one other group,
// which SetGroupSource can change: a solid made from one sketch, or
// copies of a group.
func (g *Group) HasSource() bool {
	switch g.Type {
	case GroupExtrude, GroupLathe, GroupRevolve, GroupHelix, GroupSweep, GroupWrap, GroupHole,
		GroupTranslate, GroupRotate, GroupPathPattern, GroupMirror:
		return true
	}
	return false
}

// noSource is why group g has no source to change.
func (sk *Sketch) noSource(g *Group) error {
	switch g.Type {
	case GroupFillet, GroupChamfer, GroupShell:
		return fmt.Errorf("%s works on the whole solid before it, not on one group: move it in the history to work on another", g.DescriptionString())
	case GroupLoft:
		return fmt.Errorf("%s is made from several sketches: change its profiles", g.DescriptionString())
	case GroupLinked:
		return fmt.Errorf("%s is made from a file, not from a group", g.DescriptionString())
	}
	return fmt.Errorf("%s is not made from another group", g.DescriptionString())
}

// SetGroupSource makes the feature hg from group src, instead of the
// group it is made from now: a solid of a sketch from another sketch, a
// step and repeat, a pattern or a mirror from another group. The source
// must come before the feature and be what the feature's constructor
// takes: closed loops for a solid, in a workplane; for a pattern, a
// solid. The axis, the path, the plane and the sizes stay; an extrusion
// goes along the normal of the new sketch's workplane. A sweep's path
// and a wrap are tried on the new source as their constructors try
// them, so one that can't be made is an error here and nothing changes.
// The caller remembers the undo state.
func (sk *Sketch) SetGroupSource(hg, src core.HGroup) error {
	g := sk.Group(hg)
	if g == nil {
		return fmt.Errorf("no group %08x", hg.V)
	}
	if !g.HasSource() {
		return sk.noSource(g)
	}
	s := sk.Group(src)
	if s == nil {
		return fmt.Errorf("there is no group %s", sk.anyGroupName(src))
	}
	if src == g.OpA {
		return nil
	}
	if err := sk.sourceBefore(g, s); err != nil {
		return err
	}
	if helix, ok := sk.ThreadOfGroup(hg); ok {
		return fmt.Errorf("%s is one of the groups of the thread %s, which are made from each other: edit the thread", g.DescriptionString(), sk.anyGroupName(helix))
	}
	trial := *g
	trial.OpA = src
	trial.Problem = GroupProblem{}
	var err error
	if g.MakesSolidFromSketch() {
		err = sk.trySketchSource(g, &trial, s)
	} else {
		err = sk.tryCopiedSource(&trial, s)
	}
	if err != nil {
		return err
	}
	if g.Type == GroupExtrude && trial.Predef.EntityB != g.Predef.EntityB {
		sk.turnExtrusion(g, trial.Predef.EntityB)
	}
	sk.breakPlaces(g)
	g.forgetCopies(sk, src)
	g.OpA, g.Predef.EntityB, g.MeshCombine = src, trial.Predef.EntityB, trial.MeshCombine
	sk.MarkGroupDirty(hg, false)
	return nil
}

// sourceBefore says why src can't be what g is made from, by where it
// is in the history.
func (sk *Sketch) sourceBefore(g, src *Group) error {
	if src.H.V == HGroupReferences {
		return errors.New("the references are not a group to make a feature from")
	}
	if slices.ContainsFunc(sk.GroupDependencies(src.H), func(d Dependency) bool { return d.Group == g.H }) {
		return fmt.Errorf("%s is itself made from %s: a feature can't be built from what it makes", src.DescriptionString(), g.DescriptionString())
	}
	if err := sk.inputBefore(g.H, src.H, src.DescriptionString()); err != nil {
		return err
	}
	if src.SuppressedBy.V != 0 || src.SuppressAll {
		return fmt.Errorf("%s is left out of the model: what is made from it would be too", src.DescriptionString())
	}
	return nil
}

// withArticle is what with a or an before it.
func withArticle(what string) string {
	if strings.ContainsRune("aeiou", rune(what[0])) {
		return "an " + what
	}
	return "a " + what
}

// trySketchSource checks the sketch src as what trial, g made from it,
// makes its solid of.
func (sk *Sketch) trySketchSource(g, trial, src *Group) error {
	what := withArticle(groupTypeName(g.Type))
	if src.Type != GroupDrawingWorkplane && src.Type != GroupDrawing3D {
		return fmt.Errorf("%s is not a sketch: %s is made from one", src.DescriptionString(), what)
	}
	wp := src.ActiveWorkplane
	if core.IsFreeIn3D(wp) && src.Type == GroupDrawingWorkplane {
		wp = src.H.Entity(0)
	}
	if e := sk.Entity(wp); core.IsFreeIn3D(wp) || e == nil || !e.IsWorkplane() ||
		(src.Type == GroupDrawing3D && (g.Type == GroupSweep || g.Type == GroupWrap || g.Type == GroupHole)) {
		return fmt.Errorf("%s is not a sketch in a workplane: %s is made from one", src.DescriptionString(), what)
	}
	if g.Type == GroupHole {
		_, err := trial.holeShell(sk, sk.solidBefore(g))
		return err
	}
	if msg, _, bad := src.PolyProblem(); bad {
		return fmt.Errorf("the sketch %s %s", src.DescriptionString(), msg)
	}
	if len(src.BezierLoops.Sets) == 0 {
		return fmt.Errorf("the sketch %s has no closed loops", src.DescriptionString())
	}
	switch g.Type {
	case GroupExtrude:
		if len(g.DraftFaces) > 0 && g.HasDraft() {
			return fmt.Errorf("%s leans only some sides of %s: draft every side first", g.DescriptionString(), sk.anyGroupName(g.OpA))
		}
		trial.Predef.EntityB = wp
	case GroupLathe, GroupRevolve, GroupHelix:
		return trial.tryTurn(sk, src)
	case GroupSweep:
		if _, err := trial.sweepPath(sk); err != nil && !errors.Is(err, errCornerBesideArc) {
			return err
		}
	case GroupWrap:
		return trial.tryWrap(sk)
	}
	return nil
}

// tryTurn says why the turn g, a lathe, a revolve or a helix, can't turn
// the sketch src about its axis, as its regeneration would.
func (g *Group) tryTurn(sk *Sketch, src *Group) error {
	pt, axis := g.revolveAxis(sk)
	var turn, along float64
	if g.Type == GroupHelix {
		angles, anglef, dists, distf := g.helixRange(sk)
		turn, along = anglef-angles, distf-dists
	} else {
		angles, anglef, _ := g.revolveAngles(sk)
		turn = anglef - angles
	}
	if g.refuseTurned(src.BezierLoops.Sets, pt, axis, turn, along) {
		return errors.New(g.Problem.Msg)
	}
	return nil
}

// tryCopiedSource checks the group src as what trial makes copies of.
func (sk *Sketch) tryCopiedSource(trial, src *Group) error {
	// The copies are joined to the solid before what they copy, so the
	// solid of a group between would be lost from the model.
	if b, of := sk.lostByCopies(trial); b != nil {
		return fmt.Errorf("%s changes the solid between %s and %s: copies are joined to the solid before what they copy, which would leave it out",
			b.DescriptionString(), of.DescriptionString(), trial.DescriptionString())
	}
	if trial.Type != GroupPathPattern {
		return nil
	}
	if len(src.ThisShell.Surface) == 0 {
		return fmt.Errorf("%s makes no solid to repeat", src.DescriptionString())
	}
	trial.MeshCombine = src.MeshCombine
	_, err := trial.patternMotions(sk)
	return err
}

// lostByCopies is a group whose solid the copies g makes would leave out
// of the model, and the group they are copies of; nil when there is
// none. Copies are joined to the solid before their source, so what a
// group between the two makes is lost; and for copies of copies to the
// solid before the first source, so a group between any two of them is.
// A copied solid is in the copies themselves, and is not lost.
func (sk *Sketch) lostByCopies(g *Group) (lost, src *Group) {
	// Each step moves to a group earlier in the order; the bound only
	// keeps a malformed file's cycle of copies from looping.
	for range sk.Groups {
		if !g.IsCopyGroup() && g.Type != GroupPathPattern {
			return nil, nil
		}
		src = sk.Group(g.OpA)
		if src == nil {
			return nil, nil
		}
		if b := sk.solidBetween(src, g); b != nil {
			return b, src
		}
		if g.Type == GroupMirror && g.mirrorsSolid(sk) {
			// It has all that came before its source.
			return nil, nil
		}
		g = src
	}
	return nil, nil
}

// solidBetween is the first group after src and before g that adds to
// the solid or changes it, or nil.
func (sk *Sketch) solidBetween(src, g *Group) *Group {
	for _, hg := range sk.orderedGroups() {
		b := sk.Group(hg)
		if b.Order <= src.Order || b.Order >= g.Order || b.Suppress || b.SuppressedBy.V != 0 {
			continue
		}
		if b.editsSolid() || len(b.ThisShell.Surface) > 0 || len(b.ThisMesh.Triangles) > 0 {
			return b
		}
	}
	return nil
}

// editsSolid reports whether the group changes the solid so far rather
// than making one of its own to join to it.
func (g *Group) editsSolid() bool {
	switch g.Type {
	case GroupFillet, GroupChamfer, GroupShell, GroupWrap:
		return true
	}
	return false
}

// turnExtrusion turns the extrusion g, whose vector is its parameters,
// from the workplane it is drawn out of to workplane to: as deep along
// the new normal, the same side of it, and skewed as much across it.
func (sk *Sketch) turnExtrusion(g *Group, to core.HEntity) {
	p := sk.Param(g.H.Param(0))
	from := sk.Entity(g.Predef.EntityB)
	if p == nil || from == nil || !from.IsWorkplane() {
		return
	}
	a, b := from.NormalEntity(sk), sk.MustEntity(to).NormalEntity(sk)
	v := g.ExtrusionGetVector(sk)
	along := v.Dot(a.NormalN(sk))
	out := b.NormalN(sk).ScaledBy(along)
	if g.Subtype == GroupOneSkewed || g.Subtype == GroupTwoSkewed {
		out = out.Plus(b.NormalU(sk).ScaledBy(v.Dot(a.NormalU(sk)))).
			Plus(b.NormalV(sk).ScaledBy(v.Dot(a.NormalV(sk))))
	}
	g.ExtrusionForceVectorTo(sk, out)
}

// formerCopy is added to the copy number of an entry of a group's remap
// table (Group.Remap) that is of a source the group had before. The
// entry keeps its number, which no other entity of the group may take,
// and its name in messages; it is no dependency on the old source, and
// is the same entity again if the group goes back to that source.
const formerCopy = 1 << 24

// isFormerCopy reports whether a remap copy number is of a former
// source's copy.
func isFormerCopy(n int) bool { return n >= formerCopy }

// forgetCopies marks the copies g made of its source as a former
// source's, and makes those it made of src before, if it ever was its
// source, its own again. The table is a new one: the names of what was
// there at the last regeneration are kept in the old (knownGroup).
func (g *Group) forgetCopies(sk *Sketch, src core.HGroup) {
	remap := make(core.EntityMap, len(g.Remap))
	var was []core.EntityKey
	for k, id := range g.Remap {
		switch {
		case k.Input == core.NoEntity, g.Type == GroupHelix && k.Input == g.Predef.Origin:
			// An end's face stays the end's face, and a helix makes
			// copies of the point its axis goes through whatever it turns.
		case !isFormerCopy(k.CopyNumber):
			was = append(was, k)
			continue
		case k.CopyNumber < 2*formerCopy && sk.entityGroup(k.Input) == src:
			k.CopyNumber -= formerCopy
		}
		remap[k] = id
	}
	for _, k := range was {
		id := g.Remap[k]
		k.CopyNumber += formerCopy
		for _, taken := remap[k]; taken; _, taken = remap[k] {
			k.CopyNumber += formerCopy
		}
		remap[k] = id
	}
	g.Remap = remap
}

// breakPlaces takes from the groups after g, and from the drawing, the
// edges and faces they picked that are named by a face's place among
// those a group made, where the change of g's source makes that place
// another face: g's own faces, those of a shell after it, whose walls
// are counted round the solid, and those of a group that lost a pick
// here. Each is listed as a broken reference. A workplane on the solid
// that loses one loses all it follows, and stays where it was.
func (sk *Sketch) breakPlaces(g *Group) {
	moved := map[core.HGroup]bool{g.H: true}
	byPlace := func(id srf.FaceID) bool {
		return id&(1<<30) != 0 && id&(1<<31) == 0 && moved[faceGroup(id)]
	}
	edge := func(n topo.Name) bool { return byPlace(n.A) || byPlace(n.B) }
	dropAppearances := func(of *Group) {
		of.FaceAppearances = slices.DeleteFunc(slices.Clone(of.FaceAppearances), func(a FaceAppearance) bool { return byPlace(a.Face) })
	}
	dropAppearances(g)
	for _, hg := range sk.orderedGroups() {
		x := sk.Group(hg)
		if x.Order <= g.Order {
			continue
		}
		lost := 0
		for _, n := range x.SolidEdges {
			if edge(n) {
				sk.broke(hg, "edge", sk.SolidEdgeName(n))
				lost++
			}
		}
		for _, id := range x.SolidFaces {
			if byPlace(id) {
				sk.broke(hg, "face", sk.FaceName(id))
				lost++
			}
		}
		if lost > 0 {
			x.dropPicks(edge, byPlace)
		}
		if lost > 0 || x.Type == GroupShell {
			moved[hg] = true
			dropAppearances(x)
		}
	}
	sk.breakDrawing(g, edge, byPlace)
}

// dropPicks takes the solid's edges and faces the functions are true of
// from g, an edge's own sizes with it.
func (g *Group) dropPicks(edge func(topo.Name) bool, face func(srf.FaceID) bool) {
	if g.followsSolid() {
		g.SolidEdges, g.SolidFaces = nil, nil
		return
	}
	names := slices.DeleteFunc(slices.Clone(g.SolidEdges), edge)
	for _, l := range g.edgeValueLists() {
		*l.list = carryEdgeValues(g, *l.list, g.Edges, names)
	}
	g.SolidEdges = names
	g.SolidFaces = slices.DeleteFunc(slices.Clone(g.SolidFaces), face)
}

// breakDrawing, part of the change of g's source, takes away the
// drawing's dimensions of the edges and faces the functions are true of.
func (sk *Sketch) breakDrawing(g *Group, edge func(topo.Name) bool, face func(srf.FaceID) bool) {
	if sk.Drawing == nil {
		return
	}
	d := sk.Drawing.Clone()
	d.Dimensions = slices.DeleteFunc(d.Dimensions, func(dm DrawingDimension) bool {
		if i := slices.IndexFunc(dm.Edges, edge); i >= 0 {
			sk.broke(g.H, "a "+dm.Kind+" on the drawing", sk.SolidEdgeName(dm.Edges[i]))
			return true
		}
		if i := slices.IndexFunc(dm.Faces, face); i >= 0 {
			sk.broke(g.H, "a "+dm.Kind+" on the drawing", sk.FaceName(dm.Faces[i]))
			return true
		}
		return false
	})
	sk.Drawing = d
}
