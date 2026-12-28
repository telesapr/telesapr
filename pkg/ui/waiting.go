package ui

import (
	"errors"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A feature chosen before anything it can take is selected waits for the
// selection, where a message box would have to be dismissed first and
// the feature chosen again. The canvas says what to click, the property
// browser what is picked so far and why it doesn't do; Enter makes the
// feature, or the click itself where one thing is all it takes. With
// something suitable selected already the feature is made at once.

// waitingFeature is a feature that waits.
type waitingFeature struct {
	// title and pick say what the feature is and what to click for it.
	title, pick string
	// atOnce makes the feature as soon as the selection does.
	atOnce bool
	// can reports whether any selection would do: with no solid there is
	// nothing to click, which the feature's own message says.
	can func(ss *Application) bool
	// check says why the selection doesn't do.
	check func(ss *Application, gs *groupedSelection) error
}

// waitingFeatures are the features that wait for their selection.
var waitingFeatures = map[Command]waitingFeature{
	cmdGroupFillet: {title: "fillet", pick: "click the edges to round", can: solidWithSurfaces,
		check: func(ss *Application, gs *groupedSelection) error {
			return ss.SK.CheckFilletEdges(gs.entity, gs.solidEdge)
		}},
	cmdGroupChamfer: {title: "chamfer", pick: "click the edges to cut", can: hasSolid,
		check: func(ss *Application, gs *groupedSelection) error {
			return ss.SK.CheckChamferEdges(gs.entity, gs.solidEdge)
		}},
	cmdGroupShell: {title: "shell", pick: "click the faces to open", can: solidWithSurfaces,
		check: func(ss *Application, gs *groupedSelection) error {
			_, err := ss.SK.NewShell(gs.allFaces(), 1, "")
			return err
		}},
	cmdGroupSketchOnFace: {title: "sketch on face", pick: "click a flat face of the solid", atOnce: true, can: hasSolid,
		check: func(ss *Application, gs *groupedSelection) error {
			face, ok := gs.onlyFace()
			if !ok {
				return errors.New("it takes one face")
			}
			_, err := ss.SK.NewSketchOnFace(face, "")
			return err
		}},
	cmdGroupLathe:   {title: "lathe", pick: turnPick, atOnce: true, can: inWorkplane, check: checkTurnAxis},
	cmdGroupRevolve: {title: "revolve", pick: turnPick, atOnce: true, can: inWorkplane, check: checkTurnAxis},
	cmdGroupHelix:   {title: "helix", pick: turnPick, atOnce: true, can: inWorkplane, check: checkTurnAxis},
}

const turnPick = "click the line to turn about, or a point and then a normal"

func hasSolid(ss *Application) bool { return ss.SK.SolidAt(ss.SK.Active) != nil }

func solidWithSurfaces(ss *Application) bool {
	g := ss.SK.SolidAt(ss.SK.Active)
	return g != nil && len(g.RunningShell.Surface) > 0 && !g.IsForcedToMesh(ss.SK)
}

func inWorkplane(ss *Application) bool { return ss.GW.LockedInWorkplane() }

func checkTurnAxis(ss *Application, gs *groupedSelection) error {
	point, vector, ok := gs.turnAxis()
	if !ok {
		return errors.New("it takes a line, or a point and a line or a normal")
	}
	_, _, err := ss.SK.TurnAxis(point, vector)
	return err
}

// turnAxis is the axis selected for a lathe, a revolve or a helix: a
// line, whose first end is the point it goes through, or a point and a
// direction.
func (gs *groupedSelection) turnAxis() (point, vector core.HEntity, ok bool) {
	switch {
	case gs.points == 1 && gs.vectors == 1 && gs.n == 2:
		return gs.point[0], gs.vector[0], true
	case gs.lineSegments == 1 && gs.n == 1:
		return core.HEntity{}, gs.entity[0], true
	}
	return core.HEntity{}, core.HEntity{}, false
}

// allFaces are the faces selected, those an entity names and those picked
// on the model.
func (gs *groupedSelection) allFaces() []srf.FaceID {
	faces := make([]srf.FaceID, 0, len(gs.face)+len(gs.solidFace))
	for _, he := range gs.face {
		faces = append(faces, srf.FaceID(he.V))
	}
	return append(faces, gs.solidFace...)
}

// waitingState is the command waiting and what it was chosen for: it
// waits no more once another group is active or another drawing open.
type waitingState struct {
	cmd    Command
	sk     *sketch.Sketch
	active core.HGroup
}

// waitingCommand is the command that waits for its selection, or cmdNone.
// A drawing tool takes its place.
func (gw *graphicsWindow) waitingCommand() Command {
	w := gw.waiting
	if w.cmd == cmdNone || w.sk != gw.sk() || w.active != gw.sk().Active || gw.pending.operation == pendingCommand {
		return cmdNone
	}
	return w.cmd
}

// waitForSelection has feature id wait when the selection doesn't do for
// it, and reports whether it does.
func (ss *Application) waitForSelection(id Command) bool {
	gw := ss.GW
	gw.waiting = waitingState{}
	f, ok := waitingFeatures[id]
	if !ok || !f.can(ss) || f.check(ss, &gw.gs) == nil {
		return false
	}
	gw.waiting = waitingState{cmd: id, sk: ss.SK, active: ss.SK.Active}
	ss.ScheduleShowTW()
	gw.Invalidate(false)
	return true
}

// stopWaiting drops the command that waits, and reports whether one did.
func (gw *graphicsWindow) stopWaiting() bool {
	was := gw.waitingCommand() != cmdNone
	gw.waiting = waitingState{}
	return was
}

// waitingPicked is called when a click has changed the selection: the
// features that take one thing are made as soon as it is there.
func (gw *graphicsWindow) waitingPicked() {
	cmd := gw.waitingCommand()
	if cmd == cmdNone || !waitingFeatures[cmd].atOnce {
		return
	}
	gw.GroupSelection()
	if waitingFeatures[cmd].check(gw.ss, &gw.gs) == nil {
		gw.ss.MenuFeatures(cmd, "")
	}
}

// waitingPrompt is what the canvas says of the command that waits; ""
// with none.
func (gw *graphicsWindow) waitingPrompt() string {
	cmd := gw.waitingCommand()
	if cmd == cmdNone {
		return ""
	}
	f := waitingFeatures[cmd]
	if f.atOnce {
		return f.title + ": " + f.pick
	}
	return f.title + ": " + f.pick + ", then press Enter"
}

// ShowWaiting is the screen of the command that waits.
func (tw *textWindow) ShowWaiting() {
	ss := tw.ss
	gs := &ss.GW.gs
	f := waitingFeatures[ss.GW.waitingCommand()]
	tw.Printf(true, "%Ft%s%E  %s", strings.ToUpper(f.title), f.pick)
	n := 0
	row := func(name string) {
		tw.Printf(n == 0, "%Bp   %s", parity(n), name)
		n++
	}
	for _, he := range gs.entity {
		if !ss.SK.MustEntity(he).IsFace() {
			row(ss.SK.EntityName(he))
		}
	}
	for _, he := range gs.point {
		row(ss.SK.EntityName(he))
	}
	for _, e := range gs.solidEdge {
		row(ss.SK.SolidEdgeName(e))
	}
	for _, id := range gs.allFaces() {
		row(ss.SK.FaceName(id))
	}
	if n > 0 {
		if err := f.check(ss, gs); err != nil {
			tw.Printf(true, "%Fx%s.%E", capitalize(err.Error()))
		} else {
			tw.Printf(true, " %Fl%f%Ll[make the %s]%E  or press Enter", lf(tw.ScreenMakeWaiting), f.title)
		}
		tw.Printf(false, " %Fl%f%Ll[pick again]%E", lf(tw.ScreenPickAgain))
	}
	tw.Printf(true, "%Fl%f%Ll(cancel operation)%E", lf(tw.ScreenUnselectAll))
}

// ScreenMakeWaiting makes the feature that waits from what is selected.
func (tw *textWindow) ScreenMakeWaiting(link int, v uint32) {
	if cmd := tw.ss.GW.waitingCommand(); cmd != cmdNone {
		tw.ss.MenuFeatures(cmd, "")
	}
}

// ScreenPickAgain clears what is picked, and goes on waiting.
func (tw *textWindow) ScreenPickAgain(link int, v uint32) {
	tw.ss.GW.ClearSelection()
}
