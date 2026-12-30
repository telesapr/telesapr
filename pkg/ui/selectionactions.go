package ui

import (
	"fmt"
	"strings"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// What can be made of the edges and faces selected is offered in two
// places from one list: the context menu, and the selection's screen in
// the property browser.

// selectionAction is an entry of that list. cmd is the menu command whose
// key is shown beside it, or cmdNone.
type selectionAction struct {
	label string
	cmd   Command
	run   func()
}

// modelSelected reports whether what is selected is of the solid: its
// edges, picked on the model or as the lines an extrusion made, and its
// faces.
func (gw *graphicsWindow) modelSelected(gs *groupedSelection) (edges, faces bool) {
	return len(gs.solidEdge) > 0 || gw.selectionIsSolidEdges(gs), gs.faces > 0 || len(gs.solidFace) > 0
}

// selectionActions are the features that take the edges and faces
// selected; one that would refuse them, as a fillet a line that runs on
// past the end of the solid's edge, is left out.
func (gw *graphicsWindow) selectionActions(gs *groupedSelection) []selectionAction {
	ss, sk := gw.ss, gw.sk()
	edges, faces := gw.modelSelected(gs)
	var out []selectionAction
	add := func(label string, cmd Command, run func()) {
		if run == nil {
			run = func() { ss.MenuFeatures(cmd, "") }
		}
		out = append(out, selectionAction{label, cmd, run})
	}
	if edges {
		if sk.CheckFilletEdges(gs.entity, gs.solidEdge) == nil {
			add("Fillet Edges", cmdGroupFillet, nil)
		}
		if sk.CheckChamferEdges(gs.entity, gs.solidEdge) == nil {
			add("Chamfer Edges", cmdGroupChamfer, nil)
		}
		add("Sweep Along Edges", cmdGroupSweep, nil)
	}
	if faces {
		add("Shell Solid Open Here", cmdGroupShell, nil)
		if g := sk.Group(gw.activeGroupH()); g != nil && g.Type == sketch.GroupExtrude && (g.ValC != 0 || g.ExprC != "") {
			add("Draft Selected Sides", cmdDraftSelectedSides, func() { ss.draftSelectedSides() })
		}
		if gs.n == 1 && gs.faces == 1 && len(gs.solidFace) == 0 {
			add("Mirror in This Plane", cmdGroupMirror, nil)
		}
		add("Select Face Edges", cmdNone, func() { ss.SelectFaceEdges() })
		// One face of the solid, whether it was picked by its identity
		// or is the entity that drew it, may be sketched on.
		if _, ok := gs.onlyFace(); ok {
			add("Sketch On Face", cmdGroupSketchOnFace, nil)
			if gw.LockedInWorkplane() {
				add("Wrap Sketch Onto This Face", cmdGroupWrap, nil)
			}
		}
	}
	return out
}

// describeModelSelection heads the screen of a selection of the solid's
// edges and faces: what it is, by the name a script knows it by, and the
// features that take it. It reports whether it wrote a title, which the
// description below then leaves out.
func (d *describer) describeModelSelection() bool {
	tw, gw, gs := d.tw, d.ss.GW, d.gs
	edges, faces := gw.modelSelected(gs)
	if !edges && !faces || gs.constraints > 0 {
		return false
	}
	nEdges, nFaces := len(gs.solidEdge), gs.faces+len(gs.solidFace)
	if edges {
		nEdges += gs.entities - gs.faces
	}
	face, oneFace := gs.onlyFace()
	switch {
	case oneFace:
		tw.Printf(false, "%FtFACE%E  %s", d.sk.FaceName(face))
	case nFaces == 1 && nEdges == 0:
		// With a point, as for a constraint, which is described below.
		tw.Printf(false, "%FtFACE%E  %s", d.sk.FaceName(gs.allFaces()[0]))
	case nFaces == 0 && nEdges == 1 && len(gs.solidEdge) == 1:
		tw.Printf(false, "%FtEDGE%E  %s", strings.TrimPrefix(d.sk.SolidEdgeName(gs.solidEdge[0]), "the edge "))
	case nFaces == 0 && nEdges == 1:
		tw.Printf(false, "%FtEDGE%E  %s", d.ss.entityDescription(d.ent(gs.entity[0])))
	case nFaces == 0:
		tw.Printf(false, "%Ft%d EDGES%E of the solid", nEdges)
	case nEdges == 0:
		tw.Printf(false, "%Ft%d FACES%E of the solid", nFaces)
	default:
		tw.Printf(false, "%FtSELECTED:%E %s and %s", counted(nFaces, "face"), counted(nEdges, "edge"))
	}
	actions := gw.selectionActions(gs)
	for i, a := range actions {
		keys := ""
		if a.cmd != cmdNone {
			keys = platform.AcceleratorDescription(gw.AcceleratorForCommand(a.cmd))
		}
		tw.Printf(i == 0, "%Bp   %Fl%La%D%f%s%E  %Fg%s%E", parity(i), i, lf(tw.ScreenSelectionAction), a.label, keys)
	}
	if len(actions) > 0 {
		tw.Printf(false, "")
	}
	return true
}

// counted is n things, "1 face" or "3 faces".
func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// ScreenSelectionAction runs action v of what is selected.
func (tw *textWindow) ScreenSelectionAction(link int, v uint32) {
	gw := tw.ss.GW
	gw.GroupSelection()
	if actions := gw.selectionActions(&gw.gs); int(v) < len(actions) {
		actions[v].run()
	}
}
