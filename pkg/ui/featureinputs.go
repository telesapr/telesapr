package ui

import (
	"errors"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// What a feature is built from, the edges a fillet rounds, the faces a
// shell takes away, a sweep's path, a loft's profiles, a mirror's
// plane, a wrap's face, is changed from its group's screen (ROADMAP F7):
// [change] takes the selection as the new inputs, [change source] takes
// the group of what is selected as the one the feature is made from, and
// [remove] on a row takes that one away, each one step of undo through
// the setter in pkg/sketch the scripts reach too. The inputs are picked
// on the solid before the feature, whose edges and faces are hovered
// only when the group before the feature is active: [change] with nothing
// suitable selected makes it active and says what to select.

// ScreenChangeInputs makes group v's inputs the selection.
func (tw *textWindow) ScreenChangeInputs(link int, v uint32) {
	tw.ss.changeFeatureInputs(core.HGroup{V: v})
}

// awaitingInputs reports whether the group screen shown is waiting
// for its inputs to be picked, when it stays while they are.
func (tw *textWindow) awaitingInputs() bool {
	return tw.shown.screen == screenGroupInfo && tw.shown.group.V != 0 &&
		(tw.shown.inputsFor == tw.shown.group || tw.shown.sourceFor == tw.shown.group)
}

// ScreenChangeSource makes group v from the group of what is selected.
func (tw *textWindow) ScreenChangeSource(link int, v uint32) {
	tw.ss.changeFeatureSource(core.HGroup{V: v})
}

// showSourceTitle is the line of g's screen that says what g does, and
// what it is made from, with the link that changes it. They share the
// line, as a row of its own would move every row below it on the screen.
// The groups of a thread are made from each other: no link there.
func (tw *textWindow) showSourceTitle(g *sketch.Group, what string) {
	if _, inThread := tw.ss.SK.ThreadOfGroup(g.H); inThread {
		tw.Printf(true, " %Ft%s%E", what)
		return
	}
	label := "[change source]"
	if tw.shown.sourceFor == g.H {
		label = "[take the selection]"
	}
	tw.Printf(true, " %Ft%s%E  %s %Fl%Ll%f%D%s%E", what, tw.ss.SK.GroupName(g.OpA), lf(tw.ScreenChangeSource), g.H.V, label)
}

// changeInputsLabel is the [change] link's text on g's screen: while
// the screen waits for the inputs to be picked, it says so.
func (tw *textWindow) changeInputsLabel(g *sketch.Group) string {
	if tw.shown.inputsFor == g.H {
		return "[take the selection]"
	}
	return "[change]"
}

// ScreenRemoveInput takes row v, an edge, a piece of the path or a
// face, from the shown group's inputs.
func (tw *textWindow) ScreenRemoveInput(link int, v uint32) {
	ss := tw.ss
	hg := tw.shown.group
	err := ss.SK.UndoRememberFor(func() error {
		g := ss.SK.Group(hg)
		if g == nil {
			return errors.New("the group is gone")
		}
		return ss.SK.RemoveFeatureInput(g.H, int(v))
	})
	if err != nil {
		ss.Report(err)
		return
	}
	ss.SK.Unsaved = true
	ss.UndoEnableMenus()
	ss.GW.ClearSuper()
}

// changeFeatureInputs makes group hg's inputs the selection, as one
// step of undo; with nothing suitable selected, it waits for them.
func (ss *Application) changeFeatureInputs(hg core.HGroup) {
	ss.changeFeature(hg, &ss.TW.shown.inputsFor, featureInputsFromSelection)
}

// changeFeatureSource makes group hg from the group whose entities or
// faces are selected, as changeFeatureInputs does its inputs.
func (ss *Application) changeFeatureSource(hg core.HGroup) {
	ss.changeFeature(hg, &ss.TW.shown.sourceFor, featureSourceFromSelection)
}

// changeFeature changes what group hg is built from to what take makes
// of the selection, as one step of undo. With nothing suitable selected,
// for which take gives nil and what to select, it activates the group
// before hg, on whose solid the inputs are picked, says what to select,
// and keeps hg in waits so that its screen stays while they are.
func (ss *Application) changeFeature(hg core.HGroup, waits *core.HGroup, take func(*sketch.Sketch, *sketch.Group, *groupedSelection) (func() error, string)) {
	sk := ss.SK
	gw := ss.GW
	g := sk.Group(hg)
	if g == nil {
		return
	}
	gw.GroupSelection()
	set, what := take(sk, g, &gw.gs)
	if set == nil {
		ss.TW.shown.inputsFor, ss.TW.shown.sourceFor = core.HGroup{}, core.HGroup{}
		*waits = hg
		ss.activateBefore(g)
		ss.Error("Select %s, then click [take the selection].", what)
		return
	}
	if err := sk.UndoRememberFor(set); err != nil {
		// A screen that waited goes on waiting, for another selection.
		ss.Error("Can't change what %s is built from: %s.", g.DescriptionString(), err)
		return
	}
	ss.TW.shown.inputsFor, ss.TW.shown.sourceFor = core.HGroup{}, core.HGroup{}
	sk.Unsaved = true
	ss.UndoEnableMenus()
	gw.ClearSelection()
	gw.ClearSuper()
}

// activateBefore makes the group before g active, when it isn't and
// can be, so that the solid g works on is the one shown and picked.
func (ss *Application) activateBefore(g *sketch.Group) {
	sk := ss.SK
	prev := g.PreviousGroup(sk)
	if prev == nil || sk.Active == prev.H || sk.SuppressedReason(prev.H) != "" {
		return
	}
	sk.Active = prev.H
	ss.groupActivate(prev)
	ss.GW.ClearSuper()
}

// featureInputsFromSelection is the change that makes g's inputs the
// selection gs, or nil and what the selection lacks.
func featureInputsFromSelection(sk *sketch.Sketch, g *sketch.Group, gs *groupedSelection) (func() error, string) {
	switch g.Type {
	case sketch.GroupFillet, sketch.GroupChamfer, sketch.GroupSweep, sketch.GroupPathPattern:
		edges, names := gs.entity, gs.solidEdge
		if g.Type == sketch.GroupPathPattern {
			names = nil
		}
		if len(edges) == 0 && len(names) == 0 {
			return nil, featureInputsWanted(g.Type)
		}
		return func() error { return sk.SetFeatureEdges(g.H, edges, names) }, ""
	case sketch.GroupShell:
		faces := make([]srf.FaceID, 0, len(gs.face)+len(gs.solidFace))
		for _, he := range gs.face {
			faces = append(faces, srf.FaceID(he.V))
		}
		faces = append(faces, gs.solidFace...)
		if len(faces) == 0 {
			return nil, featureInputsWanted(g.Type)
		}
		return func() error { return sk.SetShellFaces(g.H, faces) }, ""
	case sketch.GroupLoft:
		profiles := selectedSketchGroups(sk, gs, g.H)
		if len(profiles) < 2 {
			return nil, featureInputsWanted(g.Type)
		}
		return func() error { return sk.SetLoftProfiles(g.H, profiles) }, ""
	case sketch.GroupMirror:
		if gs.n != 1 || gs.workplanes+gs.faces != 1 {
			return nil, featureInputsWanted(g.Type)
		}
		plane := gs.entity[0]
		return func() error { return sk.SetMirrorPlane(g.H, plane) }, ""
	case sketch.GroupWrap:
		face, ok := gs.onlyFace()
		if !ok {
			return nil, featureInputsWanted(g.Type)
		}
		return func() error { return sk.SetWrapFace(g.H, face) }, ""
	}
	return nil, "a feature whose inputs can be changed"
}

// featureSourceFromSelection is the change that makes g from the one
// group the selection gs is of, or nil and what the selection lacks.
func featureSourceFromSelection(sk *sketch.Sketch, g *sketch.Group, gs *groupedSelection) (func() error, string) {
	groups := selectedSketchGroups(sk, gs, core.HGroup{})
	for _, id := range gs.solidFace {
		if hg := sketch.FaceGroup(id); !slices.Contains(groups, hg) {
			groups = append(groups, hg)
		}
	}
	if len(groups) != 1 {
		if g.MakesSolidFromSketch() {
			return nil, "a line, curve or point of the sketch to make it from"
		}
		return nil, "a line, point or face of the group to copy"
	}
	return func() error { return sk.SetGroupSource(g.H, groups[0]) }, ""
}

// featureInputsWanted says what a feature of type t is built from, for
// the message asking for a selection.
func featureInputsWanted(t sketch.GroupType) string {
	switch t {
	case sketch.GroupFillet:
		return "the edges to round, line segments and circles of the sketch or edges of the solid before the fillet"
	case sketch.GroupChamfer:
		return "the edges to cut, line segments and circles of the sketch or edges of the solid before the chamfer"
	case sketch.GroupSweep:
		return "the path to sweep along, line segments, arcs and cubics or edges of the solid before the sweep"
	case sketch.GroupPathPattern:
		return "the path to repeat along, line segments and arcs"
	case sketch.GroupShell:
		return "the faces to take away, of the solid before the shell"
	case sketch.GroupLoft:
		return "entities of two or more sketches, the profiles in the order of the history"
	case sketch.GroupMirror:
		return "a workplane or a planar face to reflect in"
	case sketch.GroupWrap:
		return "one cylinder or cone of the solid before the wrap " +
			"(View -> Show -> Selectable Faces, to pick faces while sketching)"
	}
	return "its inputs"
}

// selectedSketchGroups are the groups of the selected entities and
// points, other than except, each once, in the order of the history.
func selectedSketchGroups(sk *sketch.Sketch, gs *groupedSelection, except core.HGroup) []core.HGroup {
	chosen := map[core.HGroup]bool{}
	for _, he := range slices.Concat(gs.entity, gs.point) {
		if e := sk.Entity(he); e != nil && e.Group != except {
			chosen[e.Group] = true
		}
	}
	var out []core.HGroup
	for _, hg := range sk.GroupOrder {
		if chosen[hg] {
			out = append(out, hg)
		}
	}
	return out
}
