package srf

import (
	"context"
	"math"
	"runtime/trace"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// MakeFromBoolean sets s to the boolean combination of a and b. Where
// that can't be made, or comes out not closed though a and b were,
// BooleanFailed is set.
func (s *SShell) MakeFromBoolean(a, b *SShell, op SurfaceCombineAs) {
	defer trace.StartRegion(context.Background(), "boolean").End()
	s.BooleanFailed = false
	s.Fused = 0
	// A Boolean's result is one part, whatever its operands were.
	s.parts = nil
	s.Touch = unionTouch(a.Touch, b.Touch)
	s.Tol = s.Tol.Or(a.Tol).Or(b.Tol)
	s.takeFiner(a, b)
	s.takePace(a, b)
	drawn := b
	unmark := markHelixMates(a, b, s, op)
	if s.helixFaces {
		a, b = engagedOperand(a), engagedOperand(b)
	}
	engaged := s.helixFaces
	unmark()
	b, unmoved := snapToTouch(a, b, op)
	wide := snapBetween(a, b)
	s.makeBoolean(a, b, op)
	if s.BooleanFailed && s.retryTurned(a, drawn, op) {
		return
	}
	if unmoved != nil && s.retryClear(a, unmoved, drawn, op) {
		return
	}
	if s.BooleanFailed && s.retryStrips(a, b, op) {
		return
	}
	if wide != b || engaged {
		// An engaged thread's result is checked even where no radii were
		// fused: nothing in regeneration meshes it to tell.
		s.retryFused(a, b, drawn, wide, op)
	} else {
		s.retryOpen(a, drawn, op)
	}
}

// snapOperands is b with the faces and edges that lie within a tenth of
// the chord tolerance of a's fused to them, or b itself where none do.
func snapOperands(a, b *SShell, op SurfaceCombineAs) *SShell {
	b, _ = snapToTouch(a, b, op)
	return b
}

// makeBoolean is MakeFromBoolean once its operands are fused.
func (s *SShell) makeBoolean(a, b *SShell, op SurfaceCombineAs) {
	// stage marks a step of the Boolean in an execution trace.
	stage := func(name string) func() { return trace.StartRegion(context.Background(), name).End }
	// What the operands were projected on before must not steer this
	// Boolean's projections (SSurface.forgetGuess).
	a.forgetGuesses()
	b.forgetGuesses()
	s.touchFound = nil
	defer markHelixMates(a, b, s, op)()
	end := stage("classifying bsps")
	a.MakeClassifyingBsps(nil)
	s.paced()
	b.MakeClassifyingBsps(nil)
	s.paced()
	end()

	// Copy over all the original curves, splitting them so that a
	// piecewise linear segment never crosses a surface from the other
	// shell.
	end = stage("split curves")
	a.CopyCurvesSplitAgainst(true, b, s)
	b.CopyCurvesSplitAgainst(false, a, s)
	// a's curves were split before b's touches were found: an edge of a
	// through one, as the edge a bevel's circle touches, is split there.
	s.meets = append(s.meets, s.touchFound...)
	s.splitAtMeets(a, b)
	s.splitWhereEdgesCross(a, b)
	s.edgeVerts = edgeVerts{s.edgeVertices(a), s.edgeVertices(b)}
	end()

	// Generate the intersection curves for each surface in A against all
	// the surfaces in B (which is all of the intersection curves).
	end = stage("intersection curves")
	a.MakeIntersectionCurvesAgainst(b, s)
	s.splitAtMeets(a, b)
	s.edgeVerts = edgeVerts{}
	s.grazes = slices.ContainsFunc(s.Curve, func(c SCurve) bool { return c.pastChord })
	end()

	for i := range s.Curve {
		sc := &s.Curve[i]
		sA, sB := sc.SurfaceA(a, b), sc.SurfaceB(a, b)
		if (sA == nil) != (sB == nil) {
			// A curve one of whose surfaces an earlier Boolean dropped
			// keeps its points: a cutter flush with a face (a pocket
			// extruded up from a block's bottom) loses its cap, which
			// lay on the face, and its side keeps the edge it shared
			// with the cap, beside the face's own curve along the same
			// outline with the same points. Thinned against the side
			// alone, the chords along the mouth part from the face's,
			// and the meshes part with them (roadmap K3).
			continue
		}
		if sc.follows.V != 0 || s.helixFaces && sc.IsExact && sc.Exact.Degree == helixRiseDegree {
			// Where helicoids of the two lie on each other, three and
			// four curves run along one helix (each one's flank and
			// crest, the other's flank and root), each on its own
			// patches: none is thinned.
			continue
		}
		sc.RemoveShortSegments(sA, sB)
	}
	s.followThinned()
	s.paced()
	s.fuseVertices(a, b)
	s.paced()
	s.refineGrazingMeets(a, b)
	s.partTwins()
	s.paced()

	// And clean up the piecewise linear things we made as a calculation aid
	a.CleanupAfterBoolean()
	b.CleanupAfterBoolean()
	// Remake the classifying BSPs with the split (and short-segment-removed)
	// curves
	end = stage("classifying bsps")
	a.MakeClassifyingBsps(s)
	s.paced()
	b.MakeClassifyingBsps(s)
	s.paced()
	end()

	// Then trim and copy the surfaces
	end = stage("trim surfaces")
	a.CopySurfacesTrimAgainst(a, b, s, op)
	b.CopySurfacesTrimAgainst(a, b, s, op)
	end()

	// Now that we've copied the surfaces, we know their new hSurfaces, so
	// rewrite the curves to refer to the surfaces by their handles in the
	// result.
	s.RewriteSurfaceHandlesForCurves(a, b)

	// And clean up the piecewise linear things we made as a calculation aid
	a.CleanupAfterBoolean()
	b.CleanupAfterBoolean()

	if !s.BooleanFailed {
		s.dropUntrimmed()
	}
	s.failCrossingTouch(a, b)
}

// paced calls the stop and the pace the shell was given for the Boolean
// made into it (StopBy, PaceBy), if any.
func (s *SShell) paced() {
	s.checkStop()
	if s.pace != nil {
		s.pace()
	}
}

// dropUntrimmed removes the surfaces a Boolean left with no trim, such
// as the faces of a cutter that lie wholly outside what it cut, and the
// curves on them that no trim left uses; a kept surface may be trimmed
// by a curve whose other surface was dropped, where coincident faces
// merged. Kept, they mesh to nothing but count as faces, and an
// exporter of surfaces writes them out whole (roadmap 13.3).
func (s *SShell) dropUntrimmed() {
	dropped := map[core.HSSurface]bool{}
	for _, sf := range s.Surface {
		if sf.TrimBuilt && len(sf.Trim) == 0 {
			dropped[sf.H] = true
		}
	}
	if len(dropped) == 0 {
		return
	}
	s.moveOrphanTrims(dropped)
	s.joinOrphans(dropped)
	used := map[core.HSCurve]bool{}
	kept := s.Surface[:0]
	for _, sf := range s.Surface {
		if dropped[sf.H] {
			continue
		}
		for _, t := range sf.Trim {
			used[t.Curve] = true
		}
		kept = append(kept, sf)
	}
	clear(s.Surface[len(kept):])
	s.Surface = kept
	// A curve kept names a dropped surface as none: a later Boolean
	// numbers the surfaces afresh, and the handle would name another
	// (RewriteSurfaceHandlesForCurves).
	keptc := s.Curve[:0]
	for _, c := range s.Curve {
		if used[c.H] || (!dropped[c.SurfA] && !dropped[c.SurfB]) {
			if dropped[c.SurfA] {
				c.SurfA = core.HSSurface{}
			}
			if dropped[c.SurfB] {
				c.SurfB = core.HSSurface{}
			}
			keptc = append(keptc, c)
		}
	}
	clear(s.Curve[len(keptc):])
	s.Curve = keptc
}

// MakeFromAssemblyOf copies all the surfaces and curves from two
// different shells into a single shell, rewriting their handles; it
// doesn't look for any surface intersections, so if two objects
// interfere then the result is just self-intersecting. This is used for
// assembly, since it's much faster than merging as union.
func (s *SShell) MakeFromAssemblyOf(a, b *SShell) {
	s.BooleanFailed = false
	s.Tol = s.Tol.Or(a.Tol).Or(b.Tol)
	s.takeFiner(a, b)
	s.takePace(a, b)

	t := geom.Vector{}
	q := geom.QuaternionIdentity

	// First, copy over all the curves. Note which shell (a or b) each
	// curve came from, but assign it a new ID: the handles adding them
	// one at a time would give, counted on from the largest once, as an
	// assembly of many links has thousands of curves.
	next := s.nextCurveID()
	for i, ab := range [2]*SShell{a, b} {
		for k := range ab.Curve {
			c := &ab.Curve[k]
			cn := FromTransformationOfSCurve(c, t, q, 1.0)
			if i == 0 {
				cn.Source = CurveSourceOrigA
			} else {
				cn.Source = CurveSourceOrigB
			}
			// surfA and surfB are wrong now, and we can't fix them until
			// we've assigned IDs to the surfaces. So we'll get that later.
			c.NewH = s.addCurveAs(cn, next)
			next.V++
		}
	}

	// Likewise copy over all the surfaces, a's parts and then b's.
	s.parts = append(append(partStarts(s, 0), partStarts(a, len(s.Surface))...), partStarts(b, len(s.Surface)+len(a.Surface))...)
	nextSurface := s.nextSurfaceID()
	for _, ab := range [2]*SShell{a, b} {
		for k := range ab.Surface {
			ss := &ab.Surface[k]
			sn := FromTransformationOf(ss, t, q, 1.0, true)
			// All the trim curve IDs get rewritten; we know the new handles
			// to the curves since we recorded them in the previous step.
			for m := range sn.Trim {
				sn.Trim[m].Curve = ab.FindCurve(sn.Trim[m].Curve).NewH
			}
			ss.NewH = s.addSurfaceAs(sn, nextSurface)
			nextSurface.V++
		}
	}

	// Finally, rewrite the surfaces associated with each curve to use the
	// new handles.
	s.RewriteSurfaceHandlesForCurves(a, b)
}

// CleanupAfterBoolean clears the edges MakeClassifyingBsps made as a
// calculation aid.
func (s *SShell) CleanupAfterBoolean() {
	for i := range s.Surface {
		s.Surface[i].Edges = SEdgeList{}
		s.Surface[i].guess, s.Surface[i].rays = nil, nil
	}
	s.index = nil
}

// MakeFromUnionOf dispatches to MakeFromBoolean(UNION).
func (s *SShell) MakeFromUnionOf(a, b *SShell) {
	s.MakeFromBoolean(a, b, SurfaceUnion)
}

// MakeFromDifferenceOf dispatches to MakeFromBoolean(DIFFERENCE).
func (s *SShell) MakeFromDifferenceOf(a, b *SShell) {
	s.MakeFromBoolean(a, b, SurfaceDiff)
}

// MakeFromIntersectionOf dispatches to MakeFromBoolean(INTERSECTION).
func (s *SShell) MakeFromIntersectionOf(a, b *SShell) {
	s.MakeFromBoolean(a, b, SurfaceInter)
}

// MakeClassifyingBsps pre-computes uv-space BSPs for every surface
// in the shell. Used during boolean operations to classify a test
// point as inside/outside the shell's region. Each surface's BSP is
// built from the curves in useCurvesFrom (typically passed in the
// second pass of MakeFromBoolean, after the new intersection curves
// have been added); falls back to the shell's own curves otherwise.
//
// A real bsp classifies a point
// against this surface's own *trim* boundary (the STrimBy loop from
// the surface's originating profile) — it is never split by a
// cross-shell intersection curve, because that curve isn't a trim
// edge of this (unmodified) operand surface; it only marks where the
// *other* shell touches it, and is a trim edge of the freshly-copied
// surface built later in the per-surface trim pass
// (makeCopyTrimAgainst's own origBsp). The Go port doesn't populate
// SSurface.Trim for surfaces produced by extrusion (a separate,
// larger gap), so there is no real boundary data to
// build a bsp from here: buildSurfaceClassifyingBsp always returns
// nil for these fixtures, and ClassifyEdge's case-3 nil-bsp default
// (below) supplies the correct semantic instead of a synthesized
// one — see that default's doc comment.
//
// (An earlier version of this function tried to approximate a bsp by
// splitting the surface's uv-rectangle along the cross-shell
// intersection curves that reference it. That produces an
// *unclosed* partition — it has no representation of the surface's
// actual outer trim boundary, only the internal split line — and
// empirically made classification worse, not better: it dropped
// boolean_knife_edge's ratio from 0.76 to as low as 0.26 while only
// inconsistently helping the tangent_* fixtures, because the
// SurfA/SurfB "which side is which" convention it relied on isn't
// well-defined for every intersection branch (plane-plane vs
// extrusion-extrusion vs marching-squares). Reverted in favor of the
// case-3 default fix.)
//
// The surfaces are done at once: each one writes only its own bsp,
// edges and closest-point cache.
func (s *SShell) MakeClassifyingBsps(useCurvesFrom *SShell) {
	par.For(len(s.Surface), func(i int) {
		s.checkStop()
		srf := &s.Surface[i]
		srf.Bsp = buildSurfaceClassifyingBsp(s, srf, useCurvesFrom)
		// `SShell::ClassifyEdge`'s edge-on-edge (case 1) and knife-edge
		// (case 2) branches read `srf.Edges` to detect when the probe
		// point lies exactly on another surface's trim boundary; with
		// `Edges` always empty those branches could never fire and
		// every such probe fell through to the raycast fallback (case
		// 4), which is far less precise for the axis-aligned
		// coincident-edge geometry the boolean fixtures are full of.
		srf.Edges = buildSurfaceClassifyingEdgesXYZ(s, srf, useCurvesFrom)
		srf.curvedEdges = buildCurvedTrimEdgesXYZ(s, srf, useCurvesFrom)
	})
	if len(s.Surface) >= surfaceIndexMin {
		s.index = newSurfaceIndex(s)
	}
}

// buildCurvedTrimEdgesXYZ is buildSurfaceClassifyingEdgesXYZ for the
// trims whose curve is not straight only.
func buildCurvedTrimEdgesXYZ(sh *SShell, srf *SSurface, useCurvesFrom *SShell) SEdgeList {
	var el SEdgeList
	for i := range srf.Trim {
		stb := &srf.Trim[i]
		sc := sh.FindCurve(stb.Curve)
		if sc == nil {
			continue
		}
		if useCurvesFrom != nil {
			if sc = useCurvesFrom.FindCurve(sc.NewH); sc == nil {
				continue
			}
		}
		if !sc.isStraight() {
			srf.makeTrimEdgesInto(&el, false, sc, stb, nil)
		}
	}
	return el
}

// isStraight tells whether the curve's pwl lies on one line, so that it
// is the curve itself rather than chords of it.
func (c *SCurve) isStraight() bool {
	if c.IsExact && c.Exact.Degree == 1 {
		return true
	}
	if len(c.Points) <= 2 {
		return true
	}
	a, b := c.Points[0].P, c.Points[len(c.Points)-1].P
	if b.Minus(a).Magnitude() < lengthEps {
		return false
	}
	for _, p := range c.Points[1 : len(c.Points)-1] {
		if p.P.DistanceToLine(a, b.Minus(a)) > lengthEps {
			return false
		}
	}
	return true
}

// distanceToSegment is the distance from p to the segment ab.
func distanceToSegment(p, a, b geom.Vector) float64 {
	ab := b.Minus(a)
	m := ab.MagSquared()
	if m == 0 {
		return p.Minus(a).Magnitude()
	}
	t := math.Max(0, math.Min(1, p.Minus(a).Dot(ab)/m))
	return p.Minus(a.Plus(ab.ScaledBy(t))).Magnitude()
}

// curvedClearance is how far p lies outside the band about the curved
// trims' pwl el within which the trim BSP can put a point on the wrong
// side of the true curve, negative inside it: tol either side of each
// chord, or the chord's sag where that is more. A curve is cut into no
// more than MaxSegments chords, so a long arc at a fine tolerance sags
// past it: the cutter's far arc of 156° and radius 16.4 round a drafted
// disc, at 0.003, sags 0.015, and a ray's hit 0.012 inside the arc, 0.007
// off its chord, was taken for outside the cap (2026-11-19). The sag is
// L·θ/8 for a chord of length L turning by θ from its neighbours, as on
// a circle.
func curvedClearance(p geom.Vector, el *SEdgeList, tol float64) float64 {
	c := veryPositive
	for i := range el.Edges {
		e := &el.Edges[i]
		band := tol
		if sag := chordSag(el, i); sag > band {
			band = sag
		}
		c = math.Min(c, distanceToSegment(p, e.A, e.B)-band)
	}
	return c
}

// chordSag is the sag of the curve over el's edge i, from the angles it
// turns by from the edges before and after it that meet its ends.
func chordSag(el *SEdgeList, i int) float64 {
	e := &el.Edges[i]
	d := e.B.Minus(e.A)
	l := d.Magnitude()
	if l <= lengthEps {
		return 0
	}
	var turn float64
	n := 0
	for _, j := range []int{i - 1, i + 1} {
		if j < 0 || j >= len(el.Edges) {
			continue
		}
		o := &el.Edges[j]
		var od geom.Vector
		switch {
		case j < i && o.B.Equals(e.A):
			od = o.B.Minus(o.A)
		case j > i && o.A.Equals(e.B):
			od = o.B.Minus(o.A)
		default:
			continue
		}
		if od.Magnitude() <= lengthEps {
			continue
		}
		turn += math.Acos(math.Max(-1, math.Min(1, od.Dot(d)/(od.Magnitude()*l))))
		n++
	}
	if n == 0 {
		return 0
	}
	return l * turn / float64(n) / 8
}

// distanceToEdges is the distance from p to the nearest edge of el, or
// veryPositive for none.
func distanceToEdges(p geom.Vector, el *SEdgeList) float64 {
	d := veryPositive
	for i := range el.Edges {
		d = math.Min(d, distanceToSegment(p, el.Edges[i].A, el.Edges[i].B))
	}
	return d
}

// buildSurfaceClassifyingBsp builds srf's uv-space trim BSP.
func buildSurfaceClassifyingBsp(sh *SShell, srf *SSurface, useCurvesFrom *SShell) *SBspUv {
	var el SEdgeList
	srf.MakeEdgesInto(sh, &el, true, useCurvesFrom)
	return SBspUvFrom(&el, srf)
}

// buildSurfaceClassifyingEdgesXYZ builds srf's xyz-space trim boundary.
func buildSurfaceClassifyingEdgesXYZ(sh *SShell, srf *SSurface, useCurvesFrom *SShell) SEdgeList {
	var el SEdgeList
	srf.MakeEdgesInto(sh, &el, false, useCurvesFrom)
	return el
}

// AllPointsIntersecting collects the intersections of the line (a, b)
// with every surface of the shell.
func (s *SShell) AllPointsIntersecting(a, b geom.Vector, inters *[]SInter, asSegment, trimmed, inclTangent bool) {
	var buf [16]int
	for _, i := range s.surfacesNear(a, b, asSegment, buf[:]) {
		s.Surface[i].AllPointsIntersecting(a, b, inters, asSegment, trimmed, inclTangent)
	}
}

// SInter is a ray-shell intersection point with metadata about the
// surfaces and curves it crossed.
type SInter struct {
	P          geom.Vector
	SurfA      core.HSSurface
	SurfB      core.HSSurface
	SurfNormal geom.Vector
	PInter     geom.Point2d
	Srf        *SSurface
	OnEdge     bool
	Tag        int
	// nearTrim marks a hit that the trim BSP put inside or outside, but
	// within the sag of a curved trim, where the BSP may be wrong.
	nearTrim bool
	// outsideTrim marks such a hit the BSP put outside.
	outsideTrim bool
}
