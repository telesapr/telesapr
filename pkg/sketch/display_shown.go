package sketch

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A part hidden (HidePart) is left out of what the
// window draws of the solid, not out of the solid: its faces in the
// group's display carry its link group's handle (the link remaps them,
// generateLinkedShell), and a linked mesh's, which have no face, are
// found by their corners (part_triangles.go); so the triangles of the
// parts hidden are left
// out of a copy of the display, and its outlines are found again on
// what is left. The model's DisplayMesh, which exports, measures and
// checks read, is left whole. Only a part that stands apart counts: one
// assembled (CombineAssemble), or the first solid of the model; a link
// unioned with what is before it is one solid with it, and hiding it
// would open holes in that solid.

// shownDisplay is a group's display with the hidden parts left out, and
// what it was made for.
type shownDisplay struct {
	stamp    uint64
	hidden   []core.HGroup
	outlines bool
	// whole is that none of the hidden parts is in the group's solid:
	// its own display is drawn.
	whole bool
	mesh  srf.SMesh
	lines srf.SOutlineList
}

// HiddenParts are the link groups whose parts stand apart (see above)
// and are hidden, in the group order.
func (sk *Sketch) HiddenParts() []core.HGroup {
	if len(sk.partsHidden) == 0 {
		return nil
	}
	var hs []core.HGroup
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || g.Type != GroupLinked || !sk.partsHidden[hg] {
			continue
		}
		if g.MeshCombine == CombineAssemble {
			hs = append(hs, hg)
			continue
		}
		if rg := g.RunningMeshGroup(sk); rg == nil ||
			len(rg.RunningShell.Surface) == 0 && len(rg.RunningMesh.Triangles) == 0 {
			hs = append(hs, hg)
		}
	}
	return hs
}

// ShownDisplay is group g's display mesh and outlines as the window
// draws them: g's own (DisplayMesh, DisplayOutlines) when no part of it
// is hidden, else a copy with the hidden parts' triangles left out and
// its outlines found on what is left. The copy is kept until g's
// display is made again or other parts are hidden.
func (sk *Sketch) ShownDisplay(g *Group) (*srf.SMesh, *srf.SOutlineList) {
	hidden := sk.HiddenParts()
	if len(hidden) == 0 {
		return &g.DisplayMesh, &g.DisplayOutlines
	}
	show := sk.visibility()
	outlines := show.Edges || show.Outlines
	if d := g.shown; d != nil && d.stamp == g.displayStamp && d.outlines == outlines && slices.Equal(d.hidden, hidden) {
		if d.whole {
			return &g.DisplayMesh, &g.DisplayOutlines
		}
		return &d.mesh, &d.lines
	}
	d := &shownDisplay{stamp: g.displayStamp, hidden: hidden, outlines: outlines}
	left := 0
	// A hidden linked mesh's triangles have no face: found by their
	// corners (part_triangles.go).
	corners := sk.meshCorners(func(h core.HGroup) bool { return slices.Contains(hidden, h) })
	for _, tr := range g.DisplayMesh.Triangles {
		if hg, ok := triangleGroup(&tr, corners); ok && slices.Contains(hidden, hg) {
			left++
			continue
		}
		d.mesh.Triangles = append(d.mesh.Triangles, tr)
	}
	if left == 0 {
		g.shown = &shownDisplay{stamp: d.stamp, hidden: hidden, outlines: outlines, whole: true}
		return &g.DisplayMesh, &g.DisplayOutlines
	}
	d.mesh.PrecomputeTransparency()
	d.mesh.Finish()
	if outlines {
		var raw srf.SOutlineList
		if len(g.RunningMesh.Triangles) > 0 {
			d.mesh.MakeOutlinesInto(&raw, srf.EdgeEmphasized)
		} else {
			d.mesh.MakeOutlinesPacedInto(&raw, srf.EdgeSharpOrFace, sk.kernelPace())
		}
		var builder srf.PolylineBuilder
		builder.MakeFromOutlines(&raw)
		builder.GenerateOutlines(&d.lines)
		d.lines.Finish()
	}
	g.shown = d
	return &d.mesh, &d.lines
}
