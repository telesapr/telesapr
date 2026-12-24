package ui

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/export"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// errNoCurvesSelected is what exporting the selection says when it has no
// line in it: points, faces and constraints have none of their own.
var errNoCurvesSelected = errors.New("nothing to export is selected: select lines, curves or edges of the solid")

// ExportSelectionTo exports the selected lines, curves and edges of the
// solid as the view shows them, and nothing else: nothing hides them.
func (ss *Application) ExportSelectionTo(filename string) error {
	gw := ss.GW
	// Before the file is made, so that none is left empty.
	if !slices.ContainsFunc(gw.selection, func(s Selection) bool {
		var curves srf.SBezierList
		if s.Entity.V != 0 {
			sketch.GenerateEntityBeziers(ss.SK.MustEntity(s.Entity), &curves, &sketch.Runtime{Sketch: ss.SK})
		}
		return s.Edge.A != 0 || curves.Len() > 0
	}) {
		return errNoCurvesSelected
	}
	out, err := export.NewWriter(filename, ss.SK, ss.exportOptions())
	if err != nil {
		return err
	}

	ss.EnterExportMode()
	ss.GenerateAll(sketch.GenerateAll)
	ss.progressPhase("Writing " + filepath.Base(filename))

	sk := ss.SK
	var edges srf.SEdgeList
	var beziers srf.SBezierList
	// Cutter radius compensation works on straight pieces.
	pieces := ss.ExportPwlCurves || math.Abs(ss.ExportOffset) > core.LengthEps
	for _, s := range gw.selection {
		switch {
		case s.Edge.A != 0:
			if err := ss.selectedEdgeCurves(s, pieces, &edges, &beziers); err != nil {
				return err
			}
		case s.Entity.V == 0:
		case pieces:
			gw.generateEdges(sk.MustEntity(s.Entity), &edges)
		default:
			sketch.GenerateEntityBeziers(sk.MustEntity(s.Entity), &beziers, &sketch.Runtime{Sketch: sk})
		}
	}
	return ss.exportAsViewed(out, &edges, &beziers, nil)
}

// selectedEdgeCurves adds a selected edge of the solid: its exact curve,
// or its pieces where it has none or pieces are asked for.
func (ss *Application) selectedEdgeCurves(s Selection, pieces bool, edges *srf.SEdgeList, beziers *srf.SBezierList) error {
	hg := s.Solid
	if hg.V == 0 {
		hg = ss.GW.activeGroupH()
	}
	name := ss.SK.SolidEdgeName(s.Edge)
	solid := ss.SK.SolidAt(hg)
	if solid == nil {
		return fmt.Errorf("%s: there is no solid", name)
	}
	tp, err := solid.Topology()
	if err != nil {
		return fmt.Errorf("the solid's topology is broken: %w", err)
	}
	e, err := tp.Resolve(s.Edge)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if sb, ok := edgeBezier(tp, e); ok && !pieces {
		sb.AuxA = core.StyleSolidEdge
		beziers.Curves = append(beziers.Curves, sb)
		return nil
	}
	pts := tp.Edges[e].Points
	for i := range len(pts) - 1 {
		edges.AddEdge(pts[i], pts[i+1], core.StyleSolidEdge, 0, 0)
	}
	return nil
}

// edgeBezier is the exact curve of a solid's edge, if it has one.
func edgeBezier(tp *topo.Topology, e int) (srf.SBezier, bool) {
	if tp.Straight(e) {
		v := tp.Edges[e].V
		return srf.SBezierFrom2(tp.Vertices[v[0]].P, tp.Vertices[v[1]].P), true
	}
	return tp.EdgeCurve(e)
}

// exportAsViewed writes edges, curves and the solid's mesh, nil for none,
// projected as the view shows them.
func (ss *Application) exportAsViewed(out export.Writer, edges *srf.SEdgeList, beziers *srf.SBezierList, sm *srf.SMesh) error {
	gw := ss.GW
	u, v := gw.view.ProjRight, gw.view.ProjUp
	n := u.Cross(v)
	origin := gw.view.Offset.ScaledBy(-1)
	tan := ss.CameraTangent() * gw.view.Scale

	out.SetModelviewProjection(u, v, n, origin, tan, ss.ExportScale)
	err := ss.ExportLinesAndMesh(edges, beziers, sm, u, v, n, origin, tan, out)

	// A format without a canvas size is written in the raw coordinate
	// system, and the window shows where that is.
	gw.justExported.ShowOrigin = !out.HasCanvasSize()
	if gw.justExported.ShowOrigin {
		gw.justExported.Pt, gw.justExported.U, gw.justExported.V = origin, u, v
	}
	gw.justExported.Draw = true
	gw.Invalidate(false)
	return err
}
