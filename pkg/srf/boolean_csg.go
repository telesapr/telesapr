package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// CopyCurvesSplitAgainst copies every curve of s into `into`, split so
// that a pwl segment never crosses a surface of agnst, and records each
// original curve's handle in `into` as its NewH (for rewriting the
// trims).
func (s *SShell) CopyCurvesSplitAgainst(opA bool, agnst, into *SShell) {
	atOnce, noCache := booleanLoops(s, agnst)
	if atOnce && noCache {
		setNoCache(true, s, agnst)
		defer setNoCache(false, s, agnst)
	}
	// The curves are split at once, or in order (see parallel.go), and
	// then added in order.
	scn := make([]SCurve, len(s.Curve))
	finds := make([][]geom.Vector, len(s.Curve))
	loop(atOnce, into, len(s.Curve), func(i int) {
		sc := &s.Curve[i]
		scn[i] = sc.copySplitAgainst(agnst, nil,
			s.FindSurface(sc.SurfA), s.FindSurface(sc.SurfB), into.touchFound, &finds[i])
		if opA {
			scn[i].Source = CurveSourceOrigA
		} else {
			scn[i].Source = CurveSourceOrigB
		}
	})
	for _, f := range finds {
		for _, p := range f {
			into.touchFound = addTouch(into.touchFound, p)
		}
	}
	into.Curve = slices.Grow(into.Curve, len(scn))
	next := into.nextCurveID()
	for i := range scn {
		hsc := into.addCurveAs(scn[i], next)
		next.V++
		// And note the new ID so that we can rewrite the trims appropriately
		s.Curve[i].NewH = hsc
	}
}

// MakeIntersectionCurvesAgainst computes the surface-surface
// intersection curves between every pair of surfaces (one from
// `s`, one from `agnst`) and appends them to into.Curve.
//
// Dispatches to IntersectAgainst for each pair, which selects between
// plane-plane (exact line), plane-extrusion (exact projection or
// sampled lines), extrusion-extrusion-same-axis (exact lines), and the
// marching-squares fallback for general surfaces. Each emitted curve is
// tagged Source = CurveSourceIntersection so the per-surface trim pass
// can include it in the `inter` edge list.
func (s *SShell) MakeIntersectionCurvesAgainst(agnst, into *SShell) {
	if agnst == nil || into == nil {
		return
	}
	atOnce, noCache := booleanLoops(s, agnst)
	if !atOnce {
		for i := range s.Surface {
			sa := &s.Surface[i]
			for j := range agnst.Surface {
				sb := &agnst.Surface[j]
				sa.IntersectAgainst(sb, s, agnst, into)
			}
		}
		return
	}
	if noCache {
		setNoCache(true, s, agnst)
		defer setNoCache(false, s, agnst)
	}
	// Each surface of s is intersected on its own, its curves going on
	// a list; then the lists are added in the surfaces' order, with
	// the curves that would have followed another surface's curve had
	// the loop run in order made over (curveSink.commitTo).
	// Paced, the pairs are taken in order, pace called before each.
	sinks := make([]curveSink, len(s.Surface))
	each := func(i int) {
		sa := &s.Surface[i]
		sinks[i] = curveSink{shell: into, deferred: true}
		for j := range agnst.Surface {
			into.paced()
			sb := &agnst.Surface[j]
			sa.intersectAgainst(sb, s, agnst, &sinks[i])
		}
	}
	if into.pace != nil {
		for i := range s.Surface {
			each(i)
		}
	} else {
		par.For(len(s.Surface), each)
	}
	first := len(into.Curve)
	next := into.nextCurveID()
	for i := range sinks {
		next = sinks[i].commitTo(into, first, next)
	}
}

// CopySurfacesTrimAgainst copies every surface of s into `into`,
// trimmed against the other operand per the boolean op, and records
// each surface's handle in `into` as its NewH.
func (s *SShell) CopySurfacesTrimAgainst(sha, shb, into *SShell, op SurfaceCombineAs) {
	atOnce, noCache := booleanLoops(sha, shb)
	if atOnce && noCache {
		setNoCache(true, sha, shb)
		defer setNoCache(false, sha, shb)
	}
	// The copies are made in place at the end of into's surfaces, a
	// surface being too large to copy twice; their handles follow the
	// largest there, in order, as addSurfaceAssignId would give them.
	var maxV uint32
	for i := range into.Surface {
		maxV = max(maxV, into.Surface[i].H.V)
	}
	first := len(into.Surface)
	into.Surface = append(into.Surface, make([]SSurface, len(s.Surface))...)
	ssn := into.Surface[first:]
	failed, grazes := make([]bool, len(s.Surface)), make([]bool, len(s.Surface))
	loop(atOnce, into, len(s.Surface), func(i int) {
		failed[i], grazes[i] = s.Surface[i].makeCopyTrimAgainst(s, sha, shb, into, op, &ssn[i])
	})
	for i := range s.Surface {
		ssn[i].H = core.HSSurface{V: maxV + 1 + uint32(i)}
		ssn[i].Tol = into.Tol.Or(ssn[i].Tol)
		s.Surface[i].NewH = ssn[i].H
		if failed[i] {
			into.BooleanFailed = true
		}
		into.grazes = into.grazes || grazes[i]
	}
}

// RewriteSurfaceHandlesForCurves points every curve's SurfA/SurfB at
// the new handles of its surfaces in s, and at none where its operand
// no longer has the surface (dropUntrimmed took it, as a cap that
// cancelled against a face of the other operand): s numbers its
// surfaces afresh, so the old handle would name another surface of s.
// Named so, a seam whose cap was dropped (a two-sided draft's crease)
// was thinned against an unrelated patch, each side's curve along it
// differently, and the meshes either side parted (crease_seam_test.go).
func (s *SShell) RewriteSurfaceHandlesForCurves(a, b *SShell) {
	for i := range s.Curve {
		sc := &s.Curve[i]
		sA := sc.SurfaceA(a, b)
		sB := sc.SurfaceB(a, b)
		sc.SurfA, sc.SurfB = core.HSSurface{}, core.HSSurface{}
		if sA != nil {
			sc.SurfA = sA.NewH
		}
		if sB != nil {
			sc.SurfB = sB.NewH
		}
	}
}

// SurfaceA returns the surface named by SurfA, looked up in the operand
// the curve came from.
func (c *SCurve) SurfaceA(a, b *SShell) *SSurface {
	switch c.Source {
	case CurveSourceOrigB:
		return b.FindSurface(c.SurfA)
	default: // A, INTERSECTION
		return a.FindSurface(c.SurfA)
	}
}

// SurfaceB returns the surface named by SurfB, looked up in the operand
// the curve came from.
func (c *SCurve) SurfaceB(a, b *SShell) *SSurface {
	switch c.Source {
	case CurveSourceOrigA:
		return a.FindSurface(c.SurfB)
	default: // B, INTERSECTION
		return b.FindSurface(c.SurfB)
	}
}

// RemoveShortSegments drops the polyline points that aren't vertices,
// aren't spaced deliberately along an exact curve, and aren't needed to
// meet the chord tolerance in either surface. When both surfaces are
// nil it does nothing.
func (c *SCurve) RemoveShortSegments(sA, sB *SSurface) {
	c.RemoveShortSegmentsWithChordTol(sA, sB, tolOf(sA).ChordTolMm())
}

// RemoveShortSegmentsWithChordTol is RemoveShortSegments with an
// explicit chord tolerance in place of ChordTolMm().
func (c *SCurve) RemoveShortSegmentsWithChordTol(sA, sB *SSurface, chordTolMm float64) {
	if len(c.Points) <= 2 {
		return
	}
	if sA == nil && sB == nil {
		return
	}
	keep := make([]SCurvePt, 0, len(c.Points))
	keep = append(keep, c.Points[0])
	prev := c.Points[0].P
	for i := 1; i < len(c.Points)-1; i++ {
		sct := &c.Points[i]
		scn := &c.Points[i+1]

		// A vertex within LengthEps of the point before or of the end
		// is that point: kept, it is a segment of no length whose ends
		// a trim takes as one point, with two ways on from it, and the
		// trim doesn't assemble (a word wrapped deep onto a cone, its
		// marched curves split a hair from where they end).
		if sct.Vertex && (sct.P.Equals(prev) || sct.P.Equals(c.Points[len(c.Points)-1].P)) {
			continue
		}
		if sct.Vertex {
			keep = append(keep, *sct)
			prev = sct.P
			continue
		}

		// if the curve is exact and points are >0.05 apart wrt t, point is there
		// deliberately regardless of chord tolerance (ex: small circles)
		var tprev, t, tnext float64
		if c.IsExact {
			tprev, _ = c.Exact.ClosestPointTo(prev, true)
			t, _ = c.Exact.ClosestPointTo(sct.P, true)
			tnext, _ = c.Exact.ClosestPointTo(scn.P, true)
		}
		if t-tprev > 0.05 && tnext-t > 0.05 {
			keep = append(keep, *sct)
			prev = sct.P
			continue
		}

		// We must check against both surfaces; the piecewise linear edge
		// may have a different chord tolerance in the two surfaces. (For
		// example, a circle in the surface of a cylinder is just a straight
		// line, so it always has perfect chord tol, but that circle in
		// a plane is a circle so it doesn't).
		mustKeep := false
		for _, s := range []*SSurface{sA, sB} {
			if s == nil {
				continue
			}
			var puv, nuv geom.Point2d
			s.ClosestPointTo(prev, &puv, true)
			s.ClosestPointTo(scn.P, &nuv, true)
			if s.ChordToleranceForEdge(geom.Vector{X: nuv.U, Y: nuv.V}, geom.Vector{X: puv.U, Y: puv.V}) > chordTolMm {
				mustKeep = true
			}
		}

		if mustKeep {
			keep = append(keep, *sct)
			prev = sct.P
		}
		// else prev is unchanged, since there's no longer any point
		// in between
	}
	keep = append(keep, c.Points[len(c.Points)-1])
	c.Points = keep
}

// splitEndTol is how near a segment's end a split point is taken as
// that end, and how near a surface a split point must be.
const splitEndTol = 10 * geom.LengthEps

// onSurface reports whether p lies on s, within splitEndTol; true for
// no surface.
func onSurface(s *SSurface, p geom.Vector) bool {
	if s == nil {
		return true
	}
	if s.farFrom(p, splitEndTol) {
		return false
	}
	var u, v float64
	s.ClosestPointToUV(p, &u, &v, true)
	return s.PointAt(u, v).EqualsTol(p, splitEndTol)
}

// lyingOn tells whether the stretch of c's exact curve from a to b, two
// of its points, lies on sf, a cylinder or a cone, within LengthEps (at
// both ends and in the middle), and so short that its chord does too,
// its sag under LengthEps. Such a chord grazes sf along its length, and
// a ray cast along it finds a hit anywhere: an arc of one operand on the
// other's cylinder of the same axis and radius, chorded at other points,
// was split a hair from its end (a revolve of loops either side of the
// axis past half a turn, roadmap K3), and its faces' trims no longer met
// the other operand's. Lines are split as before: a line along a
// thread's blank, its hits skipped, ended its trims a few bits off,
// which moved nine thread goldens. The surface is taken as RoundFaceOf
// finds it, not projected on: a projection reads and writes the patch's
// guess, which the splits of other curves, made at once, share.
func lyingOn(c *SCurve, sf *SSurface, a, b geom.Vector) bool {
	if c.Exact.Degree < 2 || sf.DegM < 2 && sf.DegN < 2 {
		return false
	}
	f, ok := RoundFaceOf(sf)
	if !ok {
		return false
	}
	on := func(p geom.Vector) bool { return math.Abs(f.offset(p)) <= geom.LengthEps }
	if !on(a) || !on(b) {
		return false
	}
	ta, _ := c.Exact.ClosestPointTo(a, true)
	tb, _ := c.Exact.ClosestPointTo(b, true)
	mid := c.Exact.PointAt((ta + tb) / 2)
	return on(mid) && mid.Minus(a.Plus(b).ScaledBy(0.5)).Magnitude() < geom.LengthEps
}

// MakeCopySplitAgainst returns a copy of c whose pwl is split wherever
// it crosses a (trimmed, or nearly trimmed) surface of agnstA or
// agnstB, and at any trim vertex of those shells lying on the curve.
// srfA and srfB are the surfaces c trims, whose crossings don't count.
func (c *SCurve) MakeCopySplitAgainst(agnstA, agnstB *SShell, srfA, srfB *SSurface) SCurve {
	return c.copySplitAgainst(agnstA, agnstB, srfA, srfB, nil, nil)
}

// copySplitAgainst is MakeCopySplitAgainst, split also at found, the
// touching points the Boolean found itself (SShell.touchFound), as at
// the known ones. Where c touches a surface tangent (exactTouch), the
// split is made at the touching point, which is added to *finds if
// finds is not nil.
func (c *SCurve) copySplitAgainst(agnstA, agnstB *SShell, srfA, srfB *SSurface, found []geom.Vector, finds *[]geom.Vector) SCurve {
	ret := *c
	ret.Points, ret.pastChord = nil, false

	// First find any vertex that lies on our curve.
	var vertpts []geom.Vector
	if c.IsExact {
		if agnstA != nil {
			findVertsOnCurve(&vertpts, c, agnstA)
		}
		if agnstB != nil {
			findVertsOnCurve(&vertpts, c, agnstB)
		}
	}
	var touches []geom.Vector
	touchesOn(&touches, c, srfA, srfB, agnstA)
	known := unionTouch(knownTouches(agnstA, agnstB), found)
	// An operand's own curve, split against the other alone, lying on a
	// cylinder or cone the other has a face on too.
	var seams []roundSeam
	if agnstB == nil {
		seams = roundSeamsUnder(c, agnstA, srfA, srfB)
	}

	if len(c.Points) == 0 {
		return ret
	}
	// The points are c's, and where a chord crosses a surface c misses,
	// the curve's own points put in between (halveMissed); depth is how
	// many times the segment ending at each was halved.
	pts := c.Points
	pts, vertpts = snapToHelixVertices(c, pts, vertpts, helixMated(agnstA))
	var depth []int
	// bulges is how many points bulgeOut put in; crossed is the surface
	// the curve was split at last, at ret.Points[crossedAt].
	bulges := 0
	var crossed *SSurface
	crossedAt := 0
	prev := pts[0]
	ret.Points = append(ret.Points, prev)

	for k := 1; k < len(pts); k++ {
		p := pts[k]
		// Where the curve bulges out through a surface its chord doesn't
		// reach, the chord is made two that do (bulgeOut).
		if bulges < maxBulges*len(c.Points) {
			q, past, ok := c.bulgeOut(agnstA, srfA, srfB, prev.P, p.P, finds)
			if !ok {
				q, past, ok = c.bulgeOut(agnstB, srfA, srfB, prev.P, p.P, finds)
			}
			if ok {
				// The curve's faces lie nearer the surface there than
				// their chords sag: the meshes are looked at (retryOpen).
				ret.pastChord = ret.pastChord || past
				bulges++
				if depth == nil {
					pts, depth = slices.Clone(pts), make([]int, len(pts))
				}
				pts, depth = slices.Insert(pts, k, SCurvePt{P: q, Vertex: true}), slices.Insert(depth, k, depth[k])
				p = pts[k]
			}
		}
		var il []SInter
		missed := false

		// Find all the intersections with the two passed shells
		if agnstA != nil {
			agnstA.AllPointsIntersecting(prev.P, p.P, &il, true, false, true)
		}
		if agnstB != nil {
			agnstB.AllPointsIntersecting(prev.P, p.P, &il, true, false, true)
		}

		if len(il) > 0 {
			// The intersections were generated by intersecting the pwl
			// edge against a surface; so they must be refined to lie
			// exactly on the original curve.
			raw := slices.Clone(il)
			kept := il[:0]
			for j := range il {
				pi := il[j]
				if pi.Srf == srfA || pi.Srf == srfB {
					// The edge certainly intersects the surfaces that it
					// trims (at its endpoints), but those ones don't count.
					// They are culled later, but no sense calculating them
					// and they will cause numerical problems (since two
					// of the three surfaces they're refined to lie on will
					// be identical, so the matrix will be singular).
					continue
				}
				if c.IsExact && (lyingOn(c, pi.Srf, prev.P, p.P) || lyingOnHelical(c, pi.Srf, prev.P, p.P)) {
					continue
				}

				var puv geom.Point2d
				pi.Srf.ClosestPointTo(pi.P, &puv, false)

				// A split is refined to lie on the curve, the point of puv on
				// sf moved onto it. The general 3-surface intersection fails
				// to refine for trims where surfaces are tangent at the curve,
				// but those trims are usually exact, so…
				refine := func(sf *SSurface, uv *geom.Point2d) {
					if c.IsExact {
						sf.PointOnCurve(&c.Exact, &uv.U, &uv.V)
					} else if srfA != nil && srfB != nil {
						// A failed Boolean's solid can hold a marched
						// curve one of whose faces is gone.
						sf.PointOnSurfaces(srfA, srfB, &uv.U, &uv.V)
					}
				}

				// Split the edge if the intersection lies within the surface's
				// trim curves, or within the chord tol of the trim curve; want
				// some slop if points are close to edge and pwl is too coarse,
				// and it doesn't hurt to split unnecessarily. Beside a curved
				// trim, the trim's curve decides (splitByTrimCurve).
				cl := BspUvOutside
				if pi.Srf.Bsp != nil {
					cl = pi.Srf.Bsp.ClassifyPoint(puv, geom.Point2d{}, pi.Srf)
				}
				if cl == BspUvOutside {
					d := geom.VeryPositive
					if pi.Srf.Bsp != nil {
						d = pi.Srf.Bsp.MinimumDistanceToEdge(puv, pi.Srf)
					}
					if d > tolOf(srfA).ChordTolMm() && !splitByTrimCurve(c, prev.P, p.P, pi.Srf, pi.P, puv, refine, agnstA, agnstB) {
						continue
					}
				}

				// We're keeping the intersection, so actually refine it. Finding the intersection
				// to within EPS is important to match the ends of different chopped trim curves.
				refine(pi.Srf, &puv)
				pi.P = pi.Srf.PointAt(puv.U, puv.V)
				if !c.IsExact && (offPatch(pi.Srf, pi.P, geom.LengthEps) || !onSurface(srfA, pi.P) || !onSurface(srfB, pi.P)) {
					// The curve crosses pi.Srf at a grazing angle, and the
					// refinement went to another crossing past the
					// segment's end (surfinter_graze_seed.go).
					if u, v, ok := pi.Srf.crossingAlongTrim(srfA, srfB, prev.P, p.P); ok {
						if q := pi.Srf.PointAt(u, v); !offPatch(pi.Srf, q, geom.LengthEps) && onSurface(srfA, q) && onSurface(srfB, q) {
							puv, pi.P = geom.Point2d{U: u, V: v}, q
						}
					}
				}
				pi.P = splitWhereGrazing(c, pi.Srf, puv, pi.P, tolOf(srfA), agnstA, agnstB)
				// Where the curve crosses pi.Srf at a grazing angle, as a
				// turned part's circle crosses a thread's flank, the
				// segment can hit pi.Srf where the curve crosses its
				// neighbour, and the refinement runs off pi.Srf: the
				// split is refined again on the neighbour it lies on, as
				// the marched curves' seeds are.
				if offPatch(pi.Srf, pi.P, geom.LengthEps) {
					moved, covered := false, false
					if sh := shellOf(pi.Srf, agnstA, agnstB); sh != nil {
						for _, nb := range pi.Srf.neighbours(sh) {
							if slices.ContainsFunc(raw, func(o SInter) bool { return o.Srf == nb }) {
								// The neighbour's own hit splits there, if
								// the point run off pi.Srf lies over it.
								covered = covered || !offPatch(nb, pi.P, tolOf(srfA).ChordTolMm())
								continue
							}
							var nuv geom.Point2d
							nb.ClosestPointTo(pi.P, &nuv, false)
							refine(nb, &nuv)
							q := nb.PointAt(nuv.U, nuv.V)
							if !offPatch(nb, q, geom.LengthEps) && onSurface(srfA, q) && onSurface(srfB, q) &&
								q.OnLineSegment(prev.P, p.P, tolOf(srfA).ChordTolMm()) {
								pi.Srf, pi.P, moved = nb, q, true
								break
							}
						}
					}
					if !moved && covered {
						continue
					}
				}
				if q, ok := exactTouch(c, pi.Srf, pi.P, prev.P, p.P); ok {
					pi.P = q
					if finds != nil {
						*finds = addTouch(*finds, q)
					}
				}
				q, ok := c.crossingOnChord(pi.Srf, srfA, srfB, prev.P, p.P, pi.P)
				if !ok {
					// A crossing a hair past the chord's end is the next
					// chord's, and halving this one would only bring it
					// nearer the face it ends beside.
					missed = missed || missesCurve(c, pi.P, 0) || !pi.P.OnLineSegment(prev.P, p.P, tolOf(srfA).ChordTolMm())
					continue
				}
				pi.P = q
				// A split at the segment's end is none: the curve has a
				// vertex there. Where pi.Srf meets srfA or srfB smoothly,
				// as the next patch of a face does across the seam the
				// curve starts on, the refinement above can't converge
				// (two of its three surfaces are tangent) and leaves the
				// point a little off the end, which would make a sliver
				// of an edge there.
				if pi.P.EqualsTol(prev.P, splitEndTol) || pi.P.EqualsTol(p.P, splitEndTol) {
					continue
				}
				// And a split must lie on the curve: on both its surfaces.
				// A segment that starts on the edge of a patch can seem to
				// meet that patch further on, where the raycast's closest
				// point stops at the patch's edge, and the refinement then
				// fails to move it.
				if !c.IsExact && (!onSurface(srfA, pi.P) || !onSurface(srfB, pi.P)) {
					continue
				}
				kept = append(kept, pi)
			}
			il = kept
		}
		if missed {
			if more, d, ok := halveMissed(c, srfA, srfB, pts, depth, k); ok {
				pts, depth = more, d
				k--
				continue
			}
		}
		n := len(il)
		il = c.crossingsPastChord(il, agnstA, srfA, srfB, prev.P, p.P)
		il = c.crossingsPastChord(il, agnstB, srfA, srfB, prev.P, p.P)
		ret.pastChord = ret.pastChord || len(il) > n
		// The surfaces the segment lies in, as the next patch of a flat
		// face does across a seam, are crossed nowhere AllPointsIntersecting
		// can see; the segment is split where it crosses their trims.
		// An operand's own edge, split against the other operand alone,
		// is split by the seams lying under either of its faces: a band's
		// bottom edge on a lathe's flat end crosses the seam between its
		// quarters there, and the quarters' trims split at that point.
		il = coplanarTrimCrossings(il, c, agnstA, srfA, prev.P, p.P)
		if agnstB != nil {
			il = coplanarTrimCrossings(il, c, agnstB, srfB, prev.P, p.P)
		} else {
			il = coplanarTrimCrossings(il, c, agnstA, srfB, prev.P, p.P)
		}
		// Now add any vertex that is on this segment
		lineStart := prev.P
		lineDirection := p.P.Minus(prev.P)
		for _, vtx := range vertpts {
			t := vtx.Minus(lineStart).DivProjected(lineDirection)
			if 0.0 < t && t < 1.0 {
				il = append(il, SInter{P: vtx})
			}
		}
		il = snapToKnownTouches(il, known, prev.P, p.P, tolOf(srfA).ChordTolMm())
		// And where the curve passes a point where an equal cylinder
		// touches its own tangent, unless a split or an end lies there.
		for _, vtx := range touches {
			if !vtx.OnLineSegment(prev.P, p.P, tolOf(srfA).ChordTolMm()) || !passesBeside(prev.P, p.P, vtx) ||
				vtx.EqualsTol(prev.P, splitEndTol) || vtx.EqualsTol(p.P, splitEndTol) ||
				slices.ContainsFunc(il, func(o SInter) bool { return o.P.EqualsTol(vtx, splitEndTol) }) {
				continue
			}
			il = append(il, SInter{P: vtx})
		}
		// And where it crosses a seam of the other operand's face on its
		// cylinder or cone, unless a split already lies there: the
		// splits above keep their own points.
		if seams != nil {
			il = roundSeamCrossings(il, c, seams, prev.P, p.P, tolOf(srfA).ChordTolMm()+geom.LengthEps)
		}
		if len(il) > 0 {
			// And now sort them in order along the line. Note that we must
			// do that after refining, in case the refining would make two
			// points switch places.
			CxxSort(il, func(a, b *SInter) bool {
				ta := a.P.Minus(lineStart).DivProjected(lineDirection)
				tb := b.P.Minus(lineStart).DivProjected(lineDirection)
				return ta < tb
			})

			// And now uses the intersections to generate our split pwl edge(s)
			last := geom.Vector{X: geom.VeryPositive}
			for _, pi := range il {
				// On-edge intersection will generate same split point for
				// both surfaces, so don't create zero-length edge.
				if !last.Equals(pi.P) {
					ret.Points = append(ret.Points, SCurvePt{P: pi.P, Vertex: true})
					if pi.Srf != nil && c.IsExact {
						if pi.Srf == crossed {
							ret.Points = c.keepLens(ret.Points, crossedAt)
						}
						crossed, crossedAt = pi.Srf, len(ret.Points)-1
					}
				}
				last = pi.P
			}
		}

		if seams != nil && helixMated(agnstA) && !p.Vertex && k+1 < len(pts) && onRoundSeam(seams, p.P) {
			p.Vertex = true
		}
		ret.Points = append(ret.Points, p)
		prev = p
	}
	return ret
}

// coplanarTrimCrossings appends to il the points where the segment
// a-b of the intersection curve c, which trims own, a flat surface of
// sh, crosses a trim of another flat surface of sh in the same plane,
// facing the same way: another patch of the same face, as a lathe's
// flat end is four. That patch is parallel to the segment, so a ray
// cast finds no crossing; but where its trim, the seam, runs across
// the segment, the curve must be split there for each patch to keep
// its own part, or neither closes its trim. On an exact curve the
// point is moved onto the curve, where it crosses the trim's line.
func coplanarTrimCrossings(il []SInter, c *SCurve, sh *SShell, own *SSurface, a, b geom.Vector) []SInter {
	if sh == nil || own == nil || own.DegM != 1 || own.DegN != 1 {
		return il
	}
	// At the middle: a patch may be degenerate at a corner, as a
	// quarter of a disc is at the centre.
	n := own.NormalAt(0.5, 0.5)
	if n.Magnitude() < geom.LengthEps {
		return il
	}
	n = n.WithMagnitude(1)
	d := n.Dot(own.PointAt(0, 0))
	if math.Abs(n.Dot(a)-d) > splitEndTol || math.Abs(n.Dot(b)-d) > splitEndTol {
		return il
	}
	// The patches of own's shell, facing as own does; or, own being a
	// face of the other operand lying on this one's, facing either way,
	// the seams between this one's patches there (fuseCoplanarSeam).
	mine := false
	for i := range sh.Surface {
		if &sh.Surface[i] == own {
			mine = true
			break
		}
	}
	inPlaneOf := func(pl surfacePlane, either bool) bool {
		if !pl.ok {
			return false
		}
		dot := pl.n.Dot(n)
		if either {
			dot = math.Abs(dot)
		}
		return dot >= 1-geom.LengthEps && math.Abs(n.Dot(pl.p)-d) <= splitEndTol
	}
	// The planes of the shell's surfaces, from its index while it has
	// one that fits it, else each worked out here.
	planes := sh.index.planesOf(sh)
	inPlane := func(h core.HSSurface, either bool) bool {
		return inPlaneOf(sh.index.planeOfHandle(sh, h), either)
	}
	// The trims that can cross: of the surfaces in own's plane, in
	// their order, and of those only the seams where own isn't the
	// shell's. They depend on own alone, so the index keeps them for
	// the next segment of a curve split against own.
	trims := func() []coplanarTrim {
		var in []int
		for i := range sh.Surface {
			ss := &sh.Surface[i]
			if ss == own {
				continue
			}
			if planes != nil {
				if !inPlaneOf(planes[i], !mine) {
					continue
				}
			} else if !inPlaneOf(planeOf(ss), !mine) {
				continue
			}
			in = append(in, i)
		}
		var ts []coplanarTrim
		for _, i := range in {
			ss := &sh.Surface[i]
			for j := range ss.Trim {
				tc := sh.FindCurve(ss.Trim[j].Curve)
				if tc == nil {
					continue
				}
				if !mine && !fuseCoplanarSeam(tc, inPlane) {
					continue
				}
				ts = append(ts, coplanarTrim{ss, tc})
			}
		}
		return ts
	}
	var ts []coplanarTrim
	if planes != nil {
		ts = sh.index.coplanarTrims(own, trims)
	} else {
		ts = trims()
	}
	ab := b.Minus(a)
	for _, t := range ts {
		ss, tc := t.ss, t.tc
		for k := 1; k < len(tc.Points); k++ {
			q0, q1 := tc.Points[k-1].P, tc.Points[k].P
			dq := q1.Minus(q0)
			den := ab.Cross(dq).Dot(n)
			if math.Abs(den) < geom.LengthEps*ab.Magnitude()*dq.Magnitude() {
				continue
			}
			sa := q0.Minus(a).Cross(dq).Dot(n) / den
			uq := q0.Minus(a).Cross(ab).Dot(n) / den
			if uq < -geom.LengthEps || uq > 1+geom.LengthEps {
				continue
			}
			p := a.Plus(ab.ScaledBy(sa))
			if c.IsExact {
				p = exactCrossing(&c.Exact, a, b, q0, dq, n)
			}
			// A curved seam, as the arc where a post's top meets the
			// block's top it stands flush with, is split against the
			// surface c lies on at its exact curve; c, a line, must be
			// split there too, not where it crosses the seam's chord, or
			// the two ends of the split miss each other by the chord's
			// sag and neither patch's trim closes.
			if tc.IsExact && tc.Exact.Degree > 1 && c.IsExact && c.Exact.Degree == 1 {
				if q := exactCrossing(&tc.Exact, q0, q1, a, ab, n); !q.EqualsTol(p, geom.LengthEps) {
					p = q
				}
			}
			if sa <= 0 || sa >= 1 || p.EqualsTol(a, splitEndTol) || p.EqualsTol(b, splitEndTol) {
				continue
			}
			// A seam is reached from the patches on both its sides,
			// and where it ends on a face across the plane, that face
			// split the segment there already.
			if !mine && slices.ContainsFunc(il, func(si SInter) bool { return si.P.EqualsTol(p, splitEndTol) }) {
				continue
			}
			il = append(il, SInter{P: p, Srf: ss})
		}
	}
	return il
}

// fuseCoplanarSeam tells whether tc, a trim of a flat patch of sh in the
// plane inPlane tests, is a seam between two patches both in that plane,
// as the quarters of a lathe's flat end meet. A face of the other operand
// lying on that plane (a bore's cap in a spout's tip) has an edge crossing
// the seam where no surface of sh crosses it, so nothing splits the edge
// there; the seam is split there, by the wall the edge bounds, and the two
// must share the vertex for each patch's trim to close (roadmap K3: fuse
// the operands' vertices and edges before classifying). Other trims are
// edges of the face, which a surface across the plane meets, and the
// ray cast splits at those.
func fuseCoplanarSeam(tc *SCurve, inPlane func(h core.HSSurface, either bool) bool) bool {
	return inPlane(tc.SurfA, true) && inPlane(tc.SurfB, true)
}

// exactCrossing is where the exact curve sb, between its points nearest
// a and b, crosses the line through q0 along dq in the plane of normal
// n, found by bisection; the chord's crossing when the curve doesn't
// change side there.
func exactCrossing(sb *SBezier, a, b, q0, dq, n geom.Vector) geom.Vector {
	side := func(t float64) float64 { return sb.PointAt(t).Minus(q0).Cross(dq).Dot(n) }
	ta, _ := sb.ClosestPointTo(a, true)
	tb, _ := sb.ClosestPointTo(b, true)
	fa, fb := side(ta), side(tb)
	if fa == 0 {
		return sb.PointAt(ta)
	}
	if fa*fb > 0 {
		// No change of side: the chord's crossing, by the same test.
		ab := b.Minus(a)
		s := q0.Minus(a).Cross(dq).Dot(n) / ab.Cross(dq).Dot(n)
		return a.Plus(ab.ScaledBy(s))
	}
	for range 60 {
		tm := (ta + tb) / 2
		fm := side(tm)
		if fm == 0 {
			return sb.PointAt(tm)
		}
		if fm*fa < 0 {
			tb = tm
		} else {
			ta, fa = tm, fm
		}
	}
	return sb.PointAt((ta + tb) / 2)
}

// findVertsOnCurve appends to `out` every trim endpoint in `sh`
// that lies on the exact Bezier of `curve` (within LENGTH_EPS) and
// has parameter t strictly between 0 and 1 (so the curve gets split
// at that interior point). Mirrors the static FindVertsOnCurve in
// solvespace/src/srf/boolean.cpp.
//
// Issue #1452: an exact intersection curve may extend past the real
// geometry (e.g. out to the padded bounds of a surface enlarged by
// SShell::MergeCoincidentSurfaces). Splitting some other curve at
// such a phantom point — which is not a vertex of the trims adjacent
// across that other curve — produces T-junctions and naked edges in
// the triangulated shell.
func findVertsOnCurve(out *[]geom.Vector, curve *SCurve, sh *SShell) {
	if sh == nil || curve == nil {
		return
	}
	var amax, amin geom.Vector
	curve.AxisAlignedBounding(&amax, &amin)
	// A vertex of the other operand on a helix lies on it exactly, and
	// the helix's own patches stray from it by their fitted rise.
	tol := alongTol(&curve.Exact, &curve.Exact, helixMated(sh))
	at := func(pt geom.Vector) {
		if pt.OutsideAndNotOn(amax, amin) {
			return
		}
		t, _ := curve.Exact.ClosestPointTo(pt, false)
		d := pt.Minus(curve.Exact.PointAt(t)).Magnitude()
		if t > geom.LengthEps && t < 1-geom.LengthEps && d < tol {
			*out = append(*out, pt)
		}
	}
	// While a Boolean has the shell indexed, only the ends near the
	// curve are looked at, in the loop's order.
	var buf [16]trimEnd
	if near, ok := sh.index.trimEndsNear(sh, amax, amin, buf[:]); ok {
		for _, e := range near {
			at(e.p)
		}
		return
	}
	for i := range sh.Surface {
		ss := &sh.Surface[i]
		for j := range ss.Trim {
			stb := &ss.Trim[j]
			at(stb.StartP)
			at(stb.FinishP)
		}
	}
}

// shellOf is whichever of shells holds the surface sf.
func shellOf(sf *SSurface, shells ...*SShell) *SShell {
	for _, sh := range shells {
		if sh == nil {
			continue
		}
		for i := range sh.Surface {
			if &sh.Surface[i] == sf {
				return sh
			}
		}
	}
	return nil
}
