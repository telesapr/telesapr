package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// This file ports solvespace/src/srf/surfinter.cpp: how to intersect
// two surfaces, to get some type of curve. This is either an exact
// special case (e.g., two planes to make a line), or a numerical thing.

// AddExactIntersectionCurve adds the exact curve sb, where s meets
// srfB, to into: its pwl follows an identical curve already in into, or
// else is split against the operand shells.
func (s *SSurface) AddExactIntersectionCurve(sb *SBezier, srfB *SSurface, agnstA, agnstB *SShell, into *SShell) {
	s.addExactIntersectionCurve(sb, srfB, agnstA, agnstB, &curveSink{shell: into})
}

func (s *SSurface) addExactIntersectionCurve(sb *SBezier, srfB *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	for _, piece := range s.piecesAlongEdges(sb, srfB, agnstA, agnstB, into) {
		s.addExactIntersectionPiece(&piece, srfB, agnstA, agnstB, into)
	}
}

// addExactIntersectionPiece is addExactIntersectionCurve for a piece of
// the curve that runs along no operand's edge, or along part of one,
// whose points it follows (piecesAlongEdges).
func (s *SSurface) addExactIntersectionPiece(piece *alongCut, srfB *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	sb, along := &piece.curve, piece.points
	// Important to keep the order of (surfA, surfB) consistent; when we later
	// rewrite the identifiers, we rewrite surfA from A and surfB from B.
	sc := SCurve{
		SurfA:   s.H,
		SurfB:   srfB.H,
		Exact:   *sb,
		IsExact: true,
	}

	// Now we have to piecewise linearize the curve. If there's already an
	// identical curve in the shell, then follow that pwl exactly, otherwise
	// calculate from scratch.
	var split SCurve
	existing := into.findExact(sb)
	ex := exactCurve{s: s, srfB: srfB, sb: *sb, agnstA: agnstA, agnstB: agnstB, match: existing}
	switch {
	case existing.curve != nil:
		sc.Points = append([]SCurvePt(nil), existing.curve.Points...)
		if existing.backwards {
			for i, j := 0, len(sc.Points)-1; i < j; i, j = i+1, j-1 {
				sc.Points[i], sc.Points[j] = sc.Points[j], sc.Points[i]
			}
		}
		// Between helix mates it keeps following them through the
		// thinning (SShell.followThinned); a curve the sink has yet to
		// add has no handle, and is thinned as before.
		if existing.own < 0 && helixMated(agnstA) {
			sc.follows = existing.curve.H
		}
		split = sc
	case along != nil:
		// The edge was split against the other operand already, and
		// bounds a face of its own: its points are the split ones.
		sc.Points = along
		if helixMated(agnstA) {
			sc.follows = piece.edge
		}
		split = sc
	default:
		sc.Points = makePwlSCurvePoints(sb, s.Tol, 0)
		// and split the line where it intersects our existing surfaces
		split = sc.copySplitAgainst(agnstA, agnstB, s, srfB, into.shell.touchFound, nil)
		// A line along a cylinder is as long as the cylinder, and of all
		// its points only these may lie on the other face.
		split.splitAtEdges(into.shell.edgeVerts, s, srfB)
	}

	// Test if the curve lies entirely outside one of the
	withinA, withinB := false, false
	// A point counts as within a patch only if it lies on it too: the
	// closest point of a patch to one on its surface's extension past
	// the patch can come back inside the patch's parameters, and a plane
	// across a cylinder's extension, a block 4 mm below a turned
	// cylinder, gave a circle off both solids (the K3 spike's probe).
	onTol := 2*s.Tol.ChordTolMm() + lengthEps
	for _, scpt := range split.Points {
		const tol = 0.01
		var puv geom.Point2d
		s.ClosestPointTo(scpt.P, &puv, true)
		if puv.U > -tol && puv.U < 1+tol && puv.V > -tol && puv.V < 1+tol &&
			s.PointAt(puv.U, puv.V).Minus(scpt.P).Magnitude() < onTol {
			withinA = true
		}
		srfB.ClosestPointTo(scpt.P, &puv, true)
		if puv.U > -tol && puv.U < 1+tol && puv.V > -tol && puv.V < 1+tol &&
			srfB.PointAt(puv.U, puv.V).Minus(scpt.P).Magnitude() < onTol {
			withinB = true
		}
		// Break out early, no sense wasting time if we already have the answer.
		if withinA && withinB {
			break
		}
	}
	if !withinA || !withinB {
		// Intersection curve lies entirely outside one of the surfaces, so
		// it's fake.
		into.putExact(nil, ex)
		return
	}

	if sb.Start().Equals(sb.Finish()) {
		// Only degenerate operands meet in a curve of no length, as a
		// sketch extruded along a direction in its own plane: the
		// Boolean fails, and the group says so, where a user's input
		// must not stop the program.
		into.fail()
		into.putExact(nil, ex)
		return
	}

	split.Source = CurveSourceIntersection
	into.putExact(&split, ex)
}

// IntersectAgainst adds the curves where s meets b to into.
func (s *SSurface) IntersectAgainst(b *SSurface, agnstA, agnstB *SShell, into *SShell) {
	s.intersectAgainst(b, agnstA, agnstB, &curveSink{shell: into})
}

func (s *SSurface) intersectAgainst(b *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	var amax, amin, bmax, bmin geom.Vector
	s.AxisAlignedBounding(&amax, &amin)
	b.AxisAlignedBounding(&bmax, &bmin)

	if amax.BoundingBoxesDisjoint(amax, amin, bmax, bmin) {
		// They cannot possibly intersect, no curves to generate
		return
	}

	var alongt, alongb geom.Vector
	var oft, ofb SBezier
	isExtdt := s.IsExtrusion(&oft, &alongt)
	isExtdb := b.IsExtrusion(&ofb, &alongb)

	switch {
	case s.DegM == 1 && s.DegN == 1 && b.DegM == 1 && b.DegN == 1:
		s.intersectPlanes(b, agnstA, agnstB, into)

	case (s.DegM == 1 && s.DegN == 1 && isExtdb) ||
		(b.DegM == 1 && b.DegN == 1 && isExtdt):

		s.intersectPlaneAndExtrusion(b, agnstA, agnstB, into)

	case isExtdt && isExtdb &&
		math.Sqrt(math.Abs(alongt.Dot(alongb))) >
			math.Sqrt(alongt.Magnitude()*alongb.Magnitude())-lengthEps:

		s.intersectCoaxialExtrusions(b, &oft, alongt, agnstA, agnstB, into)

	default:
		if (s.DegM == 1 && s.DegN == 1) || (b.DegM == 1 && b.DegN == 1) {
			// we should only be here if just one surface is a plane because the
			// plane-plane case was already handled above. Need to check the other
			// nonplanar surface for trim curves that lie in the plane and are not
			// already trimming both surfaces. This happens when we cut a Lathe shell
			// on one of the seams for example.
			// This also seems necessary to merge some coincident surfaces.
			splane, sext, shext := b, s, agnstA
			if s.DegM == 1 && s.DegN == 1 { // this and other checks assume coplanar ctrl pts.
				splane, sext, shext = s, b, agnstB
			}
			foundExact := false
			for i := range shext.Curve {
				sc := &shext.Curve[i]
				if sc.Source == CurveSourceIntersection {
					continue
				}
				if !sc.IsExact {
					continue
				}
				if sc.SurfA != sext.H && sc.SurfB != sext.H {
					continue
				}
				// we have a curve belonging to the curved surface and not the plane.
				// does it lie completely in the plane?
				if splane.ContainsPlaneCurve(sc) {
					bezier := sc.Exact
					s.addExactIntersectionCurve(&bezier, b, agnstA, agnstB, into)
					foundExact = true
				}
			}
			// The plane's own outline may lie on the curved surface, as a
			// countersink's rim on a cone of its angle standing in it, or a
			// seat's rim on its ball (roadmap K3): marched, the curve
			// there would follow other points than the outline's, and the
			// two faces' meshes would not meet.
			shplane := agnstA
			if splane == b {
				shplane = agnstB
			}
			if !foundExact && shplane != nil {
				for i := range shplane.Curve {
					sc := &shplane.Curve[i]
					if sc.Source == CurveSourceIntersection || !sc.IsExact {
						continue
					}
					if sc.SurfA != splane.H && sc.SurfB != splane.H {
						continue
					}
					if !splane.ContainsPlaneCurve(sc) {
						continue
					}
					// On a cylinder or cone the outline may run on past the
					// patch, where the patch's closest point is not found.
					f, round := RoundFaceOf(sext)
					if !(round && f.holdsCurve(&sc.Exact)) && !sext.containsCurve(&sc.Exact) {
						continue
					}
					foundExact = true
					if round {
						for _, piece := range piecesOnRoundPatch(sc.Exact, sext, f) {
							s.addExactIntersectionCurve(&piece, b, agnstA, agnstB, into)
						}
						continue
					}
					bezier := sc.Exact
					s.addExactIntersectionCurve(&bezier, b, agnstA, agnstB, into)
				}
			}
			// if we found at lest one of these we don't want to do the numerical
			// intersection as well. Sometimes it will also find the same curve but
			// with different PWLs and the polygon will fail to assemble.
			if foundExact {
				return
			}
			if s.intersectPlaneAndSphere(b, agnstA, agnstB, into) {
				return
			}
			if s.intersectPlaneThroughConeAxis(b, agnstA, agnstB, into) {
				return
			}
			if s.intersectHelicalAndAxialPlane(b, agnstA, agnstB, into) {
				return
			}
		}
		if isExtdt && isExtdb && s.intersectEqualCylinders(b, agnstA, agnstB, into) {
			return
		}
		// Two patches on one cone lie on each other where they overlap
		// and cross nowhere: the classification takes the overlap for
		// coincident (sameRoundSurface). Marched, turned off the axes,
		// they gave a curve along a seam both share, a hair off it, which
		// neither patch's trim could close on (roadmap K3, 2026-11-18).
		if sameRoundSurface(s, b) || sameHelicalSurface(s, b) {
			return
		}
		// Where they meet along an edge of either whose face across lies
		// on the other's cylinder or cone, the edge is the curve, which
		// the march can't follow where they touch tangent there.
		if s.intersectHelicalAndCylinder(b, agnstA, agnstB, into) {
			return
		}
		if s.alongRoundEdges(b, agnstA, agnstB, into) {
			return
		}

		s.intersectByMarching(b, agnstA, agnstB, into)
	}
}

// intersectPlanes is IntersectAgainst's line-line case: two planes meet
// in a line, or not at all.
func (s *SSurface) intersectPlanes(b *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	na := s.NormalAt(0, 0).WithMagnitude(1)
	nb := b.NormalAt(0, 0).WithMagnitude(1)
	da := na.Dot(s.PointAt(0, 0))
	db := nb.Dot(b.PointAt(0, 0))

	dl := na.Cross(nb)
	if dl.Magnitude() < lengthEps {
		return // parallel planes
	}
	dl = dl.WithMagnitude(1)
	p := geom.AtIntersectionOfTwoPlanes(na, da, nb, db)

	// Trim it to the region 0 <= {u,v} <= 1 for each plane; not strictly
	// necessary, since line will be split and excess edges culled, but
	// this improves speed and robustness.
	tmax, tmin := veryPositive, veryNegative
	for i := range 2 {
		sr := s
		if i == 1 {
			sr = b
		}
		var tu, tv geom.Vector
		sr.TangentsAt(0, 0, &tu, &tv, true)

		var up, vp float64
		sr.ClosestPointToUV(p, &up, &vp, true)
		ud, vd := alongTangents(dl, tu, tv)

		// so u = up + t*ud
		//    v = vp + t*vd
		switch {
		case ud > lengthEps:
			tmin = geom.Max(tmin, -up/ud)
			tmax = geom.Min(tmax, (1-up)/ud)

		case ud < -lengthEps:
			tmax = geom.Min(tmax, -up/ud)
			tmin = geom.Max(tmin, (1-up)/ud)

		case up < -lengthEps || up > 1+lengthEps:
			// u is constant, and outside [0, 1]
			tmax = veryNegative
		}
		switch {
		case vd > lengthEps:
			tmin = geom.Max(tmin, -vp/vd)
			tmax = geom.Min(tmax, (1-vp)/vd)

		case vd < -lengthEps:
			tmax = geom.Min(tmax, -vp/vd)
			tmin = geom.Max(tmin, (1-vp)/vd)

		case vp < -lengthEps || vp > 1+lengthEps:
			// v is constant, and outside [0, 1]
			tmax = veryNegative
		}
	}

	if tmax > tmin+lengthEps {
		bezier := SBezierFrom2(p.Plus(dl.ScaledBy(tmin)), p.Plus(dl.ScaledBy(tmax)))
		s.addExactIntersectionCurve(&bezier, b, agnstA, agnstB, into)
	}
}

// alongTangents is how far u and v move per unit along d, a direction in
// the plane of the tangents tu and tv. The tangents of a sheared patch,
// as the sloping top of a wedge whose width leans, are not at right
// angles, so d's projection on each is not its component: a line along
// one edge of such a patch would seem to cross the other parameter and
// be clipped short. Tangents at right angles, to within what moves no
// clip, keep the plain projections, whose last bits the goldens record.
func alongTangents(d, tu, tv geom.Vector) (ud, vd float64) {
	uu, uv, vv := tu.MagSquared(), tu.Dot(tv), tv.MagSquared()
	du, dv := d.Dot(tu), d.Dot(tv)
	det := uu*vv - uv*uv
	if det <= 0 || math.Abs(uv) <= 1e-9*math.Sqrt(uu*vv) {
		return du / uu, dv / vv
	}
	return (du*vv - dv*uv) / det, (dv*uu - du*uv) / det
}

// intersectPlaneAndExtrusion is IntersectAgainst's case of a plane and
// a surface of extrusion.
func (s *SSurface) intersectPlaneAndExtrusion(b *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	splane, sext, shext := b, s, agnstA
	if s.DegM == 1 && s.DegN == 1 {
		splane, sext, shext = s, b, agnstB
	}

	n := splane.NormalAt(0, 0).WithMagnitude(1)
	d := n.Dot(splane.PointAt(0, 0))
	var bezier SBezier
	var along geom.Vector
	sext.IsExtrusion(&bezier, &along)

	if math.Abs(n.Dot(along)) < lengthEps {
		// Direction of extrusion is parallel to plane; so intersection
		// is zero or more lines. Build a line within the plane, and
		// normal to the direction of extrusion, and intersect that line
		// against the surface; each intersection point corresponds to
		// a line.

		// a point halfway along the extrusion
		pm := sext.Ctrl[0][0].Plus(sext.Ctrl[0][1]).ScaledBy(0.5)
		alu := along.WithMagnitude(1)
		dp := n.Cross(along).WithMagnitude(1)
		// n, alu, and dp form an orthogonal csys; set n component to
		// place it on the plane, alu component to lie halfway along
		// extrusion, and dp component doesn't matter so zero
		p0 := n.ScaledBy(d).Plus(alu.ScaledBy(pm.Dot(alu)))

		// The extruded curve might be tangent to the plane, e.g. where
		// a fillet-like surface blends into the flat face it's tangent
		// to (issue #1291). The numerical line-surface intersection
		// below can't converge on such a grazing intersection; but the
		// tangency occurs where the extruded curve ends on the plane,
		// so the line of intersection is the trim curve that the
		// surface shares with its neighbour there, and that curve lies
		// entirely in the plane. Add any such exact curves directly,
		// like the exact-curve case in the general branch below.
		var exacts []SBezier
		for i := range shext.Curve {
			sc := &shext.Curve[i]
			if sc.Source == CurveSourceIntersection {
				continue
			}
			if !sc.IsExact {
				continue
			}
			if sc.SurfA != sext.H && sc.SurfB != sext.H {
				continue
			}
			if splane.ContainsPlaneCurve(sc) {
				bz := sc.Exact
				s.addExactIntersectionCurve(&bz, b, agnstA, agnstB, into)
				exacts = append(exacts, bz)
			}
		}

		var inters []SInter
		sext.AllPointsIntersecting(p0, p0.Plus(dp), &inters, false, false, true)

		for _, si := range inters {
			// If this line was already added exactly above, don't add a
			// numerical (last-digits different) duplicate of it; the
			// duplicates would break the trim polygon assembly.
			duplicate := false
			for k := range exacts {
				t, _ := exacts[k].ClosestPointTo(si.P, false)
				if exacts[k].PointAt(t).Minus(si.P).Magnitude() < lengthEps {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}

			al := along.ScaledBy(0.5)
			bz := SBezierFrom2(si.P.Minus(al), si.P.Plus(al))
			s.addExactIntersectionCurve(&bz, b, agnstA, agnstB, into)
		}
	} else {
		// Direction of extrusion is not parallel to plane; so
		// intersection is projection of extruded curve into our plane.
		spans := spansWithinExtrusion(&bezier, along, n, d)
		for i := 0; i <= bezier.Degree; i++ {
			p0 := bezier.Ctrl[i]
			p1 := p0.Plus(along)

			bezier.Ctrl[i] = geom.AtIntersectionOfPlaneAndLine(n, d, p0, p1)
		}

		for _, sp := range spans {
			piece := bezier
			if sp != [2]float64{0, 1} {
				piece = bezier.Sub(sp[0], sp[1])
			}
			s.addExactIntersectionCurve(&piece, b, agnstA, agnstB, into)
		}
	}
}

// spansWithinExtrusion are the pieces of the extruded curve of, as
// parameter ranges, whose projection along the extrusion onto the plane
// n·x = d lands within the patch's length, from of to of+along. A plane
// slanted to a lathe's cylinder meets each of its patches in an ellipse
// arc that runs on past the patch's ends wherever the plane crosses an
// end within the arc's sweep; that piece lies on the cylinder's
// extension, which can pass through the solid's material (a bore's
// extension into the wall past a step), where the Boolean kept it as a
// trim of the plane with nothing on the other side to meet it. A curve
// within the patch, the usual case, is one span [0, 1], left whole.
func spansWithinExtrusion(of *SBezier, along, n geom.Vector, d float64) [][2]float64 {
	na := n.Dot(along)
	// How far past the patch's ends, along the extrusion from 0 at of
	// to 1 at of+along, the curve's point at t projects to: positive
	// outside.
	past := func(t float64) float64 {
		h := (d - n.Dot(of.PointAt(t))) / na
		return max(-h, h-1)
	}
	const samples = 64
	var at [samples + 1]float64
	for k := range at {
		at[k] = past(float64(k) / samples)
	}
	// A curve past an end by no more than the length tolerance is the
	// patch's curve, as one that ends on the patch's corner.
	if slices.Max(at[:]) <= lengthEps/along.Magnitude() {
		return [][2]float64{{0, 1}}
	}
	// The parameter where the curve crosses an end, between t0 and t1
	// on either side of it.
	edge := func(t0, t1 float64) float64 {
		was := past(t0) <= 0
		for range 60 {
			if m := (t0 + t1) / 2; past(m) <= 0 == was {
				t0 = m
			} else {
				t1 = m
			}
		}
		return (t0 + t1) / 2
	}
	// short tells whether the curve from t0 to t1 is shorter than the
	// length tolerance.
	short := func(t0, t1 float64) bool {
		p := of.PointAt(t0)
		return p.Minus(of.PointAt(t1)).Magnitude() < lengthEps &&
			p.Minus(of.PointAt((t0+t1)/2)).Magnitude() < lengthEps
	}
	var spans [][2]float64
	start, inside := 0.0, at[0] <= 0
	for k := 1; k <= samples; k++ {
		if now := at[k] <= 0; now != inside {
			e := edge(float64(k-1)/samples, float64(k)/samples)
			switch {
			case inside:
				spans = append(spans, [2]float64{start, e})
			case len(spans) > 0 && short(spans[len(spans)-1][1], e):
				// Out and back in again within the tolerance: one span.
				start = spans[len(spans)-1][0]
				spans = spans[:len(spans)-1]
			default:
				start = e
			}
			inside = now
		}
	}
	if inside {
		spans = append(spans, [2]float64{start, 1})
	}
	for i := range spans {
		if short(0, spans[i][0]) {
			spans[i][0] = 0
		}
		if short(spans[i][1], 1) {
			spans[i][1] = 1
		}
	}
	// A sliver where the curve grazes an end is no curve.
	return slices.DeleteFunc(spans, func(sp [2]float64) bool { return short(sp[0], sp[1]) })
}

// intersectCoaxialExtrusions is IntersectAgainst's case of two
// surfaces of extrusion along the same axis: they might intersect along
// some number of lines parallel to the axis.
func (s *SSurface) intersectCoaxialExtrusions(b *SSurface, oft *SBezier, alongt geom.Vector, agnstA, agnstB *SShell, into *curveSink) {
	axis := alongt.WithMagnitude(1)

	var inters []SInter
	var lv []geom.Vector

	aAxis0 := s.Ctrl[0][0].Dot(axis)
	aAxis1 := s.Ctrl[0][1].Dot(axis)
	bAxis0 := b.Ctrl[0][0].Dot(axis)
	bAxis1 := b.Ctrl[0][1].Dot(axis)

	if aAxis0 > aAxis1 {
		aAxis0, aAxis1 = aAxis1, aAxis0
	}
	if bAxis0 > bAxis1 {
		bAxis0, bAxis1 = bAxis1, bAxis0
	}

	abAxis0 := geom.Max(aAxis0, bAxis0)
	abAxis1 := geom.Min(aAxis1, bAxis1)

	if math.Abs(abAxis0-abAxis1) < lengthEps {
		// The line would be zero-length
		return
	}

	axis0 := axis.ScaledBy(abAxis0)
	axis1 := axis.ScaledBy(abAxis1)
	axisc := axis0.Plus(axis1).ScaledBy(0.5)

	oft.MakePwlIntoPoints(&lv, s.Tol, 0)

	// The chord of oft each hit is of, by its first end's index in lv.
	var chordOf []int
	for i := range len(lv) - 1 {
		pa, pb := lv[i], lv[i+1]
		pa = pa.Minus(axis.ScaledBy(pa.Dot(axis)))
		pb = pb.Minus(axis.ScaledBy(pb.Dot(axis)))
		pa = pa.Plus(axisc)
		pb = pb.Plus(axisc)

		b.AllPointsIntersecting(pa, pb, &inters, true, false, false)
		for len(chordOf) < len(inters) {
			chordOf = append(chordOf, i)
		}
	}
	// flat is a point in the plane across the axis through the origin,
	// where the hits are refined.
	flat := func(p geom.Vector) geom.Vector { return p.Minus(axis.ScaledBy(p.Dot(axis))) }

	for k, si := range inters {
		p := flat(si.P)
		var ub, vb float64
		b.ClosestPointToUV(p, &ub, &vb, true)
		plane := FromPlane(p, axis.NormalDir(0), axis.NormalDir(1))

		b.PointOnSurfaces(s, &plane, &ub, &vb)

		p = b.PointAt(ub, vb)
		// p is on s where, carried along the axis into the stretch both
		// extrusions share, it lies on s's patch.
		if pa, pb := flat(lv[chordOf[k]]), flat(lv[chordOf[k]+1]); !p.OnLineSegment(pa, pb, s.Tol.ChordTolMm()) || !onSurface(s, p.Plus(axisc)) {
			// The profiles cross at a grazing angle, and the refinement
			// went to another crossing past the chord's end, or nowhere
			// (surfinter_graze_seed.go): the crossing is bisected along
			// oft between the chord's ends, and refined from there.
			ta, _ := oft.ClosestPointTo(lv[chordOf[k]], true)
			tb, _ := oft.ClosestPointTo(lv[chordOf[k]+1], true)
			if q, ok := b.bisectCrossing(func(t float64) geom.Vector {
				return flat(oft.PointAt(ta + (tb-ta)*t))
			}, pb.Minus(pa).Magnitude()); ok {
				p = q
				b.ClosestPointToUV(q, &ub, &vb, false)
				plane := FromPlane(q, axis.NormalDir(0), axis.NormalDir(1))
				b.PointOnSurfaces(s, &plane, &ub, &vb)
				if r := b.PointAt(ub, vb); r.Minus(q).Magnitude() <= geom.LengthEps {
					p = r
				}
			}
		}

		bezier := SBezierFrom2(p.Plus(axis0), p.Plus(axis1))
		s.addExactIntersectionCurve(&bezier, b, agnstA, agnstB, into)
	}
}

// intersectByMarching is IntersectAgainst's general case: find where
// each surface's trim edges cross the other surface, then march along
// the intersection from each of those points.
func (s *SSurface) intersectByMarching(b *SSurface, agnstA, agnstB *SShell, into *curveSink) {
	// The curves marched from the boundaries, to tell the closed loops
	// inside the surfaces apart from them.
	var marched [][]SCurvePt

	// Try intersecting the surfaces numerically, by a marching algorithm.
	// First, we find all the intersections between a surface and the
	// boundary of the other surface.
	var spl SPointList
	// Seeds where an edge of one meets the other's trim (trimMeetSeed),
	// taken where the other's own edges gave none there.
	var meets []SPoint
	// The seeds lying on a trim of the other surface, where a curve
	// ending there splits that trim (SShell.meets).
	var atTrims []geom.Vector
	// The vertices of either's trims that lie on the other surface: a
	// chord's hits are taken between its ends (vertexSeeds).
	var ends, onward []SPoint
	// The chord of the edge each seed came from, by the seed's point.
	chords := map[geom.Vector][2]geom.Vector{}
	for a := range 2 {
		shA, srfA, srfB, shB := agnstA, s, b, agnstB
		if a == 1 {
			shA, srfA, srfB, shB = agnstB, b, s, agnstA
		}
		near := srfB.neighbours(shB)
		// The neighbours on a cylinder or cone, across a trim an edge of
		// srfA may meet srfB on (trimMeetSeed).
		roundNear := slices.DeleteFunc(slices.Clone(near), func(nb *SSurface) bool {
			_, ok := RoundFaceOf(nb)
			return !ok
		})
		// Whether a face lies on the cylinder or cone of one of
		// roundNear, each face asked once.
		onRoundNear := map[*SSurface]bool{}
		liesOnRoundNear := func(o *SSurface) bool {
			if o == nil {
				return false
			}
			on, ok := onRoundNear[o]
			if !ok {
				on = slices.ContainsFunc(roundNear, func(nb *SSurface) bool { return sameRoundSurface(nb, o) })
				onRoundNear[o] = on
			}
			return on
		}

		var el SEdgeList
		srfA.MakeEdgesInto(shA, &el, false, nil)

		crossing, along := vertexSeeds(shA, srfA, srfB, el.Edges)
		ends, onward = append(ends, crossing...), append(onward, along...)
		for k := range el.Edges {
			into.shell.checkStop()
			se := &el.Edges[k]
			var lsi []SInter

			srfB.AllPointsIntersecting(se.A, se.B, &lsi, true, true, false)
			// An edge that crosses srfB at a grazing angle, as a turned
			// part's circle crosses a thread's flank, has its chord
			// cross a neighbour of srfB where the edge itself crosses
			// srfB, or the other way about: where the chord misses
			// srfB, its hits on the neighbours are refined onto srfB,
			// and each hit is kept only where its refined point lies on
			// srfB.
			own := len(lsi)
			if own == 0 && !srfB.LineEntirelyOutsideBbox(se.A, se.B, true) {
				for _, nb := range near {
					nb.AllPointsIntersecting(se.A, se.B, &lsi, true, true, false)
				}
			}
			if len(lsi) == 0 && len(roundNear) == 0 {
				continue
			}
			// Find the other surface that this curve trims.
			sc := shA.FindCurve(core.HSCurve{V: uint32(se.AuxA)})
			hother := sc.SurfA
			if sc.SurfA == srfA.H {
				hother = sc.SurfB
			}
			other := shA.FindSurface(hother)
			if len(lsi) == 0 {
				if !liesOnRoundNear(other) {
					continue
				}
				if p, ok := trimMeetSeed(srfA, srfB, other, sc, se, roundNear); ok {
					sp := SPoint{P: p}
					var u, v float64
					srfA.ClosestPointToUV(p, &u, &v, true)
					sp.AuxV = srfA.NormalAt(u, v).Cross(se.B.Minus(se.A)).WithMagnitude(1)
					meets = append(meets, sp)
					atTrims = append(atTrims, p)
				}
				continue
			}

			for i, si := range lsi {
				p := si.P
				var u, v float64
				srfB.ClosestPointToUV(p, &u, &v, true)
				if sc.IsExact {
					srfB.PointOnCurve(&sc.Exact, &u, &v)
				} else {
					srfB.PointOnSurfaces(srfA, other, &u, &v)
				}
				p = srfB.PointAt(u, v)
				if i < own && !sc.IsExact && other != nil && !seedOnPatch(srfB, srfA, other, p, true) {
					// The chord crosses srfB at a grazing angle, and the
					// refinement went to another crossing (surfinter_graze_seed.go).
					if cu, cv, ok := srfB.crossingAlongTrim(srfA, other, se.A, se.B); ok {
						u, v = cu, cv
						p = srfB.PointAt(u, v)
					}
				}
				if i < own {
					q, ok := sc.crossingOnChord(srfB, srfA, other, se.A, se.B, p)
					if !ok {
						continue
					}
					p = q
				}
				if missesCurve(sc, p, s.Tol.ChordTolMm()) || !seedOnPatch(srfB, srfA, other, p, i < own) ||
					i >= own && !(u > 0 && u < 1 && v > 0 && v < 1 && p.OnLineSegment(se.A, se.B, s.Tol.ChordTolMm())) {
					continue
				}
				if !spl.ContainsPoint(p) {
					sp := SPoint{P: p}
					// We also need the edge normal, so that we know in
					// which direction to march.
					srfA.ClosestPointToUV(p, &u, &v, true)
					n := srfA.NormalAt(u, v)
					sp.AuxV = n.Cross(se.B.Minus(se.A))
					sp.AuxV = sp.AuxV.WithMagnitude(1)

					spl.Points = append(spl.Points, sp)
					// A line's chord is the edge itself, and its crossing
					// where it was found: dropGrazingSeeds looks for one that
					// a chord's sag moved.
					if !sc.IsExact || sc.Exact.Degree > 1 {
						chords[p] = [2]geom.Vector{se.A, se.B}
					}
					if liesOnRoundNear(other) && onNeighbour(p, roundNear, other) {
						atTrims = append(atTrims, p)
					}
				}
			}
		}
	}

	for _, sp := range meets {
		if !spl.ContainsPoint(sp.P) {
			spl.Points = append(spl.Points, sp)
		}
	}

	// A curve that begins or ends at a vertex has no crossing there to be
	// marched from: one between two vertices has none at all, and one whose
	// other end is where the faces are tangent can't be marched from that.
	// Any other crossing gives its curve a seed, and a vertex is one of them
	// again, a little off, or lies along a curve, which another seed would
	// cut in two.
	if len(spl.Points) == 0 || len(spl.Points) == 1 && s.tangentAt(b, spl.Points[0].P) {
		for _, sp := range ends {
			if !spl.ContainsPoint(sp.P) {
				spl.Points = append(spl.Points, sp)
			}
		}
	} else if len(spl.Points) == 1 {
		// The curve from the one crossing ends somewhere.
		for _, sp := range slices.Concat(onward, ends) {
			if !spl.ContainsPoint(sp.P) {
				spl.Points = append(spl.Points, sp)
			}
		}
	}

	// Where the operands are known to touch tangent, every branch ends,
	// and a seed there is none. A seed left alone is marched there too.
	sinks := s.touchSinks(b, agnstA, agnstB)
	spl.Points = dropSeedsAt(spl.Points, sinks, s.Tol.ChordTolMm()/100)
	// Where the Boolean found a curve touching a surface (exactTouch),
	// the seeds of that curve's crossings a hair either side of the
	// point are dropped too (dropGrazingSeeds).
	if found := s.foundSinks(b, into.shell.touchFound, sinks); len(found) > 0 {
		spl.Points = dropGrazingSeeds(spl.Points, found, chords, s.Tol.ChordTolMm())
		sinks = append(sinks, found...)
	}

	add := func(pts []SCurvePt) {
		// A curve that ends at a seed where srfA's edge meets srfB's
		// trim splits that trim there.
		for _, end := range []geom.Vector{pts[0].P, pts[len(pts)-1].P} {
			if slices.ContainsFunc(atTrims, func(m geom.Vector) bool { return m.Equals(end) }) {
				into.meet(end)
			}
		}
		if s.marchStrays(b, pts) {
			into.fail()
		}
		// And now we split and insert the curve
		marched = append(marched, pts)
		sc := SCurve{SurfA: s.H, SurfB: b.H, Source: CurveSourceIntersection, Points: pts}
		split := sc.copySplitAgainst(agnstA, agnstB, s, b, into.shell.touchFound, nil)
		for _, piece := range s.marchedAlongEdges(b, split, into) {
			into.add(piece)
		}
	}
	if pts, ok := s.loneMarch(b, spl.Points, sinks, agnstA, agnstB); ok {
		add(pts)
		spl.Points = nil
	}

	// The seeds a march went on from, each once.
	var passed []geom.Vector
	for len(spl.Points) >= 2 || len(spl.Points) == 1 && len(sinks) > 0 {
		into.shell.checkStop()
		sc := SCurve{
			SurfA:   s.H,
			SurfB:   b.H,
			IsExact: false,
			Source:  CurveSourceIntersection,
		}

		// Where the two are tangent, at a vertex two rounds flush with one
		// plane share, the normals tell nothing of the way the curve goes:
		// it is marched to that point from its other end.
		if k := slices.IndexFunc(spl.Points, func(sp SPoint) bool { return !s.tangentAt(b, sp.P) }); k > 0 {
			spl.Points[0], spl.Points[k] = spl.Points[k], spl.Points[0]
		}
		start := spl.Points[0].P
		startv := spl.Points[0].AuxV
		spl.Points = spl.Points[1:]
		maxtol := s.Tol.ChordTolMm()

		var reached bool
		sc.Points, reached = s.marchFrom(b, start, startv, spl.Points, sinks, false)
		if !reached && slices.Contains(passed, start) {
			// The rest of a curve past a seed it went on from is kept only
			// where it reaches another seed: a curve that ended there after
			// all (a bore's circle across a sphere's patches, a chamfer's
			// cone over a rounded crest) leaves the march nowhere to go.
			continue
		}
		if !reached && !marchOnBothPatches(s, b, sc.Points, maxtol) {
			// The curve leaves the seed's edge at a grazing angle, as the
			// cone of a thread's chamfer meets a ridge's flank just past
			// the crest: the side the edge's normal picks is a guess, and
			// the march went off along the surfaces' extensions past the
			// edge and found no seed. It is marched again the other way,
			// and kept only if that reaches a seed on both patches.
			if back, ok := s.marchFrom(b, start, startv, spl.Points, sinks, true); ok && marchOnBothPatches(s, b, back, maxtol) {
				sc.Points = back
			}
		}

		if !marchOnBothPatches(s, b, sc.Points, maxtol) {
			// Two patches that touch only where an edge of each
			// crosses the other's, as a lathe's seam crosses a ring's
			// in the plane both lie in, give a seed there and no
			// curve: the march leaves one of them at once and follows
			// the surface it extends to, a copy of the curve its
			// neighbour makes (roadmap K3). The seed it ran into may
			// start a curve of its own.
			continue
		}
		if !s.marchCrosses(b, sc.Points) {
			// The march followed a line the two touch along.
			continue
		}
		// The seeds are the curves' ends, two to a curve; one left over
		// is an end whose curve the march took only part of.
		left := 0
		for _, sp := range spl.Points {
			if sp.Tag == 0 {
				left++
			}
		}
		kept := spl.Points[:0]
		for _, sp := range spl.Points {
			if left%2 == 1 && sp.Tag != 0 && !slices.Contains(passed, sp.P) && s.passesThrough(b, sp.P) {
				// The curve goes on past the seed it stopped at, where a
				// trim inside both patches crosses it (a band's top
				// dipping into a cone just past its end face, the face's
				// arc across the curve the end face cuts from the cone,
				// roadmap K3): the seed is where the rest starts, marched
				// on the way this march arrived. Dropped, the rest had
				// one seed left and no curve, and both faces' trims
				// stayed open there.
				n := len(sc.Points)
				sp.AuxV = sc.Points[n-2].P.Minus(sc.Points[n-1].P).WithMagnitude(1)
				sp.Tag = 0
				left++
				passed = append(passed, sp.P)
			}
			if sp.Tag == 0 {
				kept = append(kept, sp)
			}
		}
		spl.Points = kept
		if left%2 == 1 && !slices.Contains(passed, start) && s.passesThrough(b, start) {
			// The march started from a seed in the middle of its curve,
			// where a trim inside both patches crosses it (a cutter's side
			// across the edge an earlier cut left, the cutter's top just
			// under the edge), and went one way: the curve goes on past
			// the start the other way, to the seed left over, which alone
			// starts no march. Lost, both faces' trims stayed open there.
			// The start is where that rest starts, marched away from the
			// way this march went (TestCutterBesideEdgeSweep).
			spl.Points = append(spl.Points, SPoint{P: start, AuxV: sc.Points[1].P.Minus(sc.Points[0].P).WithMagnitude(1)})
			passed = append(passed, start)
		}

		add(sc.Points)
	}

	s.intersectClosedLoops(b, agnstA, agnstB, into, marched)
}

// vertexSeeds are the ends of the edges el, the trims of srfA, a face of
// shA, that lie on srfB within its trim, where the edge crosses srfB.
// Where an edge that ends there runs along srfB, that edge is the curve
// the two faces meet in, and the vertex begins no other.
//
// onward are those a curve may end at that has another crossing: where the
// outline goes straight on through the vertex, which is a crossing like any
// other but for being at the ends of two chords; and where an edge that runs
// along srfB ends and the curve goes on past it into srfA, as the floor of a
// cut as deep as an earlier one does past the earlier one's wall.
func vertexSeeds(shA *SShell, srfA, srfB *SSurface, el []SEdge) (crossing, onward []SPoint) {
	if srfB.Bsp == nil {
		return nil, nil
	}
	onB := func(p geom.Vector) (geom.Point2d, bool) {
		var uv geom.Point2d
		if srfB.farFrom(p, geom.LengthEps) {
			return uv, false
		}
		srfB.ClosestPointTo(p, &uv, false)
		return uv, srfB.PointAtUv(uv).Equals(p)
	}
	// The chords that run along srfB, each way.
	var along []SEdge
	// The edges that cross it at a vertex, by their directions there.
	type vertexEdge struct {
		seed SPoint
		dir  geom.Vector
	}
	var arriving, leaving []vertexEdge
	for i := range el {
		se := &el[i]
		uvA, onStart := onB(se.A)
		uvB, onEnd := onB(se.B)
		if !onStart && !onEnd {
			continue
		}
		sc := shA.FindCurve(core.HSCurve{V: uint32(se.AuxA)})
		if onStart && onEnd {
			// The points of a curve with no exact form are on its
			// surfaces, and the middle of a chord between them isn't.
			runs := !sc.IsExact
			if !runs {
				t, _ := sc.Exact.ClosestPointTo(se.A.Plus(se.B).ScaledBy(0.5), false)
				_, runs = onB(sc.Exact.PointAt(t))
			}
			if runs {
				along = append(along, SEdge{A: se.A, B: se.B}, SEdge{A: se.B, B: se.A})
				continue
			}
		}
		for _, end := range []struct {
			p  geom.Vector
			uv geom.Point2d
			on bool
		}{{se.A, uvA, onStart}, {se.B, uvB, onEnd}} {
			if !end.on || srfB.Bsp.ClassifyPoint(end.uv, geom.Point2d{}, srfB) == BspUvOutside {
				continue
			}
			dir := se.B.Minus(se.A)
			if sc.IsExact {
				t, _ := sc.Exact.ClosestPointTo(end.p, false)
				dir = sc.Exact.TangentAt(t)
			}
			if math.Abs(srfB.NormalAtUv(end.uv).DirectionCosineWith(dir)) < 1e-3 {
				continue
			}
			var u, v float64
			srfA.ClosestPointToUV(end.p, &u, &v, true)
			sp := SPoint{P: end.p, AuxV: srfA.NormalAt(u, v).Cross(se.B.Minus(se.A)).WithMagnitude(1)}
			crossing = append(crossing, sp)
			if dir.Dot(se.B.Minus(se.A)) < 0 {
				dir = dir.ScaledBy(-1)
			}
			if end.p == se.A {
				leaving = append(leaving, vertexEdge{sp, dir})
			} else {
				arriving = append(arriving, vertexEdge{sp, dir})
			}
		}
	}
	for _, e := range arriving {
		if slices.ContainsFunc(leaving, func(o vertexEdge) bool {
			return o.seed.P.Equals(e.seed.P) && o.dir.DirectionCosineWith(e.dir) > 1-1e-9
		}) {
			onward = append(onward, e.seed)
		}
	}
	for i, e := range along {
		if slices.IndexFunc(along, func(o SEdge) bool { return o.B.Equals(e.B) }) != i ||
			slices.ContainsFunc(along[i+1:], func(o SEdge) bool { return o.B.Equals(e.B) }) {
			continue // the next chord goes on from this one
		}
		if srfA.runsOnInto(srfB, e.A, e.B) {
			onward = append(onward, SPoint{P: e.B, AuxV: e.A.Minus(e.B).WithMagnitude(1)})
		}
	}
	return slices.DeleteFunc(crossing, func(sp SPoint) bool {
		return slices.ContainsFunc(along, func(e SEdge) bool { return e.B.Equals(sp.P) })
	}), onward
}

// runsOnInto tells whether the curve where s meets b, along which an edge
// of s comes from p to its end at q, goes on past q inside the trims of
// both.
func (s *SSurface) runsOnInto(b *SSurface, p, q geom.Vector) bool {
	d := q.Minus(p)
	step := min(d.Magnitude()/4, s.Tol.ChordTolMm())
	next := s.ClosestPointOnThisAndSurface(b, q.Plus(d.WithMagnitude(step)))
	return next.Minus(q).Dot(d) > 0 && inTrim(s, next) && inTrim(b, next)
}

// tangentAt reports whether s and b are tangent at p, a point of both.
func (s *SSurface) tangentAt(b *SSurface, p geom.Vector) bool {
	var ua, va, ub, vb float64
	s.ClosestPointToUV(p, &ua, &va, true)
	b.ClosestPointToUV(p, &ub, &vb, true)
	na, nb := s.NormalAt(ua, va).WithMagnitude(1), b.NormalAt(ub, vb).WithMagnitude(1)
	return na.Cross(nb).Magnitude() < 1e-3
}

// marchFrom marches along the curve where s meets b from start, a seed
// whose edge has the normal startv within its surface, into the side
// that normal points away from (or, back, towards), until it reaches
// one of seeds or a sink, has left both patches far behind (marchReach),
// or has taken as many steps as the tolerance allows. It tags the seeds it reached, and tells whether it reached
// any or a sink.
func (s *SSurface) marchFrom(b *SSurface, start, startv geom.Vector, seeds []SPoint, sinks []geom.Vector, back bool) ([]SCurvePt, bool) {
	for k := range seeds {
		seeds[k].Tag = 0
	}
	// Our chord tolerance is whatever the user specified
	maxtol := s.Tol.ChordTolMm()
	maxsteps := max(300, s.Tol.MaxSegments()*3)

	// The curve starts at our starting point.
	padd := SCurvePt{Vertex: true, P: start}
	pts := []SCurvePt{padd}

	fwd, reached := false, false
	// Better to start with a too-small step, so that we don't miss
	// features of the curve entirely.
	step := maxtol
	origin, reach := start, marchReach(s, b)
	for a := 0; a < maxsteps; a++ {
		var pa, pb geom.Point2d
		s.ClosestPointTo(start, &pa, true)
		b.ClosestPointTo(start, &pb, true)

		na := s.NormalAtUv(pa).WithMagnitude(1)
		nb := b.NormalAtUv(pb).WithMagnitude(1)

		if a == 0 {
			dp := nb.Cross(na)
			// We want to march in the more inward direction.
			fwd = dp.Dot(startv) < 0 != back
		}

		dp := nb.Cross(na).WithMagnitude(1.0)
		if !fwd {
			dp = dp.ScaledBy(-1.0)
		}
		npc := s.marchStep(b, start, dp, &step, maxtol)

		// The step ends at the first seed it reaches, with any seed
		// at the same place; one beyond is where a later curve
		// starts. Where the curve runs nearly straight along a
		// patch's edge, crossing it and back (a cone along the top
		// of a ring), one long step can pass several. A seed further
		// along the step than the end, by more than a crossing found
		// from both patches' edges is apart from itself, is another
		// crossing, however near: a slot narrower than the chord
		// tolerance has its two sides' seeds that near, and taken
		// with the first, the curve between them was never marched
		// (beyondSeed).
		near := -1
		behind := func(p geom.Vector) bool { return len(pts) == 1 && s.seedBehind(b, start, dp, p) }
		for k := range seeds {
			sp := &seeds[k]
			if sp.P.OnLineSegment(start, npc, 2*maxtol) && !behind(sp.P) &&
				(near < 0 || sp.P.Minus(start).Magnitude() < seeds[near].P.Minus(start).Magnitude()) {
				near = k
			}
		}
		if q, ok := atSink(sinks, start, npc, 2*maxtol); ok && near < 0 {
			a = maxsteps
			npc = q
			reached = true
		}
		if near >= 0 {
			end := seeds[near].P
			for k := range seeds {
				sp := &seeds[k]
				if sp.P.OnLineSegment(start, npc, 2*maxtol) &&
					sp.P.Minus(end).Magnitude() < 2*maxtol && !behind(sp.P) &&
					!beyondSeed(start, npc, end, sp.P, maxtol) {
					sp.Tag = 1
				}
			}
			a = maxsteps
			npc = end
			reached = true
		}
		// Written so that a step to no number at all ends it too.
		if !reached && !(npc.Minus(origin).Magnitude() <= reach) {
			break
		}

		padd.P = npc
		padd.Vertex = a == maxsteps
		pts = append(pts, padd)

		start = npc
	}
	return pts, reached
}

// seedBehind tells whether the seed p lies behind start, for a march that sets
// out along dp, on another stretch of the curve where s meets b: the curve
// between the two is off one of the patches. A cone that stands 0.00005 mm out
// of a flat crosses the flat's top edge twice, 0.045 mm apart, nearer than the
// chord tolerance, and the march down the flat from one of the two ended at
// once at the other. Where the curve between them is on both patches the seed
// is its other end, whichever way the march set out: a curve shorter than the
// tolerance.
func (s *SSurface) seedBehind(b *SSurface, start, dp, p geom.Vector) bool {
	if p.Minus(start).Dot(dp) >= -splitEndTol {
		return false
	}
	mid := s.ClosestPointOnThisAndSurface(b, start.Plus(p).ScaledBy(0.5))
	// A plane's nearest point is not stopped at its patch's edge.
	off := func(sf *SSurface) bool {
		var uv geom.Point2d
		sf.ClosestPointTo(mid, &uv, true)
		uv = geom.Point2d{U: min(max(uv.U, 0), 1), V: min(max(uv.V, 0), 1)}
		return sf.PointAtUv(uv).Minus(mid).Magnitude() > geom.LengthEps
	}
	return off(s) || off(b)
}

// marchTries is how many lengths a march tries for a step, each a tenth
// off the last, while it looks for one as long as the chord tolerance
// allows; marchTriesOut how many while every one so far leaves the curve
// by more than the tolerance.
const (
	marchTries    = 20
	marchTriesOut = 40
)

// marchStep is the point the next step of a march along the curve where
// s meets b ends at: step along dp from at, taken to the nearest point of
// the curve, step made longer or shorter until the chord strays by half
// the tolerance to all of it. step is left for the next one to start
// from.
//
// A step grows along a stretch that is nearly straight, and where the
// curve then bends sharply, as a cone's does passing near its axis, a
// tenth at a time brings it down only eightfold in marchTries: the step
// it was left with cut the bend off, by as much as several tolerances,
// and the curve crossed its neighbours. Too short a step costs only
// points, and is taken as it is.
func (s *SSurface) marchStep(b *SSurface, at, dp geom.Vector, step *float64, maxtol float64) geom.Vector {
	for try := 1; ; try++ {
		np := at.Plus(dp.ScaledBy(*step))
		npc := s.ClosestPointOnThisAndSurface(b, np)
		tol := npc.Minus(np).Magnitude()
		if !(tol <= maxtol*0.8) {
			*step *= 0.90
		} else {
			*step /= 0.90
		}
		if tol < maxtol && tol > maxtol/2 || try >= marchTriesOut || try >= marchTries && tol <= maxtol {
			return npc
		}
	}
}

// marchReach is how far from its seed a march along the curve where a
// meets b is followed. The seed lies on both patches, and every other
// seed on one at least, so a curve of theirs stays within the larger
// patch's size; ten times the two leaves the marches that go a little
// way off the patches as they were. Past it the surfaces' extensions can
// meet in nearly a straight line, where the chord's error puts no bound
// on the step: it grew eightfold each time, and a march off the flank of
// one thread along another's had points 1e13 mm away.
func marchReach(a, b *SSurface) float64 {
	size := 0.0
	for _, s := range []*SSurface{a, b} {
		var hi, lo geom.Vector
		s.AxisAlignedBounding(&hi, &lo)
		size += hi.Minus(lo).Magnitude()
	}
	return 10 * size
}

// beyondSeed tells whether the seed p lies further along the step from
// start to npc than end, the seed the step ends at, by more than one
// crossing found twice lies from itself: then p is another crossing,
// where a later curve starts. A seed found from an edge of each patch
// is refined onto both, and the two lie within a micron or so of each
// other; a tenth of the chord tolerance keeps them together. A step
// that went nowhere has no direction to tell by.
func beyondSeed(start, npc, end, p geom.Vector, maxtol float64) bool {
	d := npc.Minus(start)
	if d.Magnitude() < geom.LengthEps {
		return false
	}
	return p.Minus(end).Dot(d.WithMagnitude(1)) > maxtol/10
}

// passesThrough tells whether the curve where s meets b goes on past p,
// a seed: p lies inside both patches' squares of parameters, off every
// side of either, where a seed is a crossing of a trim and no end.
func (s *SSurface) passesThrough(b *SSurface, p geom.Vector) bool {
	inside := func(sf *SSurface) bool {
		var uv geom.Point2d
		sf.ClosestPointTo(p, &uv, true)
		const eps = 1e-6
		return uv.U > eps && uv.U < 1-eps && uv.V > eps && uv.V < 1-eps && sf.PointAtUv(uv).Equals(p)
	}
	return inside(s) && inside(b)
}

// seedOnPatch tells whether p, a hit of an edge of srfA (trimming it
// with other) refined onto srfB, is a seed of srfB's: on srfB, and for
// a hit on one of srfB's neighbours, on the edge (and, as the caller
// checks, on the segment of it that hit, and inside srfB's square of
// parameters, not on a side it shares). A refinement that
// runs off srfB is where the edge crosses srfB's extension past its
// side, near a crossing of a neighbour's, which the neighbour's seeds
// have; kept, it would be a second end a hair from that one.
func seedOnPatch(srfB, srfA, other *SSurface, p geom.Vector, own bool) bool {
	if offPatch(srfB, p, geom.LengthEps) {
		return false
	}
	return own || (!offPatch(srfA, p, geom.LengthEps) && (other == nil || !offPatch(other, p, geom.LengthEps)))
}

// neighbours are the surfaces of sh that share a trim curve with s.
func (s *SSurface) neighbours(sh *SShell) []*SSurface {
	var out []*SSurface
	for _, t := range s.Trim {
		c := sh.FindCurve(t.Curve)
		if c == nil {
			continue
		}
		for _, h := range [2]core.HSSurface{c.SurfA, c.SurfB} {
			if h == s.H {
				continue
			}
			if nb := sh.FindSurface(h); nb != nil && !slices.Contains(out, nb) {
				out = append(out, nb)
			}
		}
	}
	return out
}

// offPatch tells whether p lies off the patch srf by more than tol: its
// nearest point on the patch, which stops at the patch's edge, is that
// far away. A plane's nearest point doesn't stop there by itself, and a
// march that left a cutter's side at its foot and ran down the plane below
// it was taken for a curve of the side.
func offPatch(srf *SSurface, p geom.Vector, tol float64) bool {
	if srf.farFrom(p, tol) {
		return true
	}
	var uv geom.Point2d
	srf.ClosestPointTo(p, &uv, true)
	uv = geom.Point2d{U: min(max(uv.U, 0), 1), V: min(max(uv.V, 0), 1)}
	return srf.PointAtUv(uv).Minus(p).Magnitude() > tol
}

// onBothPatches tells whether any of pts lies on both patches a and b. A
// march may leave a patch and come back, or run past its edge to where
// the classification trims it; one that never lies on both is no curve
// of theirs.
func onBothPatches(a, b *SSurface, pts []SCurvePt, tol float64) bool {
	return slices.ContainsFunc(pts, func(p SCurvePt) bool { return !offPatch(a, p.P, tol) && !offPatch(b, p.P, tol) })
}

// marchOnBothPatches tells whether a march from a seed is a curve of
// patches a and b. Its ends are seeds, on the patches' edges, and where
// it has points between, one of those must lie on both: the march's
// points are on both surfaces to far below LengthEps where they are on
// the patches at all. Where the curve runs along the seam between two
// patches of one face, within the chord tolerance of it, from a seed at
// the seam's end to one further along it (a ring's patch corner on a
// pot, roadmap K3), the march from the patch beside the curve's own
// follows it too, off its patch by less than the chord tolerance; that
// copy is its neighbour's curve, and kept, both would trim the face.
func marchOnBothPatches(a, b *SSurface, pts []SCurvePt, tol float64) bool {
	if len(pts) > 2 {
		return onBothPatches(a, b, pts[1:len(pts)-1], geom.LengthEps)
	}
	return onBothPatches(a, b, pts[1:], tol)
}

// marchStrayTols is how many chord tolerances a chord of a march may stray
// from its curve: a step's end is taken with the chord up to one off, or two
// where a seed is that near.
const marchStrayTols = 3

// marchStrays tells whether a chord of pts, a march along where s meets b,
// leaves the curve by more than any step does (marchStrayTols). Such a chord
// is no piece of the curve. Kept, both faces have it for an edge, their
// trims and their meshes close along it, and the solid is short of what
// lies between the chord and the curve with nothing to tell.
func (s *SSurface) marchStrays(b *SSurface, pts []SCurvePt) bool {
	// The next curve's points are found from the caches as they were.
	sc, bc := s.Cached, b.Cached
	defer func() {
		if s.Cached != sc {
			s.Cached = sc
		}
		if b.Cached != bc {
			b.Cached = bc
		}
	}()
	most := marchStrayTols * s.Tol.ChordTolMm()
	for k := 1; k < len(pts); k++ {
		p, q := pts[k-1].P, pts[k].P
		if q.Minus(p).Magnitude() <= most {
			continue
		}
		mid := p.Plus(q).ScaledBy(0.5)
		if !(s.ClosestPointOnThisAndSurface(b, mid).Minus(mid).Magnitude() <= most) {
			return true
		}
	}
	return false
}

// loopDepth is how many times intersectClosedLoops halves each surface
// in turn, so a piece is an eighth of its surface each way.
const loopDepth = 6

// intersectClosedLoops finds the curves where s meets b that cross no
// trim edge of either, such as the circle where a sphere bulges through
// the middle of a face, which the boundary-seeded marching cannot
// reach. It halves both surfaces in turn, keeping the pairs of pieces
// whose control hulls overlap, takes a seed from each pair left that is
// off the curves already found, projects it onto the intersection, and
// marches from it until it comes back to where it started.
func (s *SSurface) intersectClosedLoops(b *SSurface, agnstA, agnstB *SShell, into *curveSink,
	marched [][]SCurvePt) {
	maxtol := s.Tol.ChordTolMm()
	near := func(p geom.Vector, d float64) bool {
		for _, pts := range marched {
			for k := 1; k < len(pts); k++ {
				if distanceToSegment(p, pts[k-1].P, pts[k].P) < d {
					return true
				}
			}
		}
		return false
	}
	var tried []geom.Vector
	var visit func(pa, pb *SSurface, depth int)
	visit = func(pa, pb *SSurface, depth int) {
		var amax, amin, bmax, bmin geom.Vector
		pa.AxisAlignedBounding(&amax, &amin)
		pb.AxisAlignedBounding(&bmax, &bmin)
		if amax.BoundingBoxesDisjoint(amax, amin, bmax, bmin) {
			return
		}
		if depth < loopDepth {
			var a0, a1, b0, b1 SSurface
			pa.SplitInHalf(depth%2 == 0, &a0, &a1)
			pb.SplitInHalf(depth%2 == 0, &b0, &b1)
			for _, x := range []*SSurface{&a0, &a1} {
				for _, y := range []*SSurface{&b0, &b1} {
					visit(x, y, depth+1)
				}
			}
			return
		}
		// Where the boxes overlap; a curve already found within a box's
		// size of it is the one that brought them together.
		lo := geom.Vector{X: math.Max(amin.X, bmin.X), Y: math.Max(amin.Y, bmin.Y), Z: math.Max(amin.Z, bmin.Z)}
		hi := geom.Vector{X: math.Min(amax.X, bmax.X), Y: math.Min(amax.Y, bmax.Y), Z: math.Min(amax.Z, bmax.Z)}
		guess := lo.Plus(hi).ScaledBy(0.5)
		size := amax.Minus(amin).Magnitude() + bmax.Minus(bmin).Magnitude()
		if near(guess, size+2*maxtol) {
			return
		}
		// Neighbouring pairs project to the same point.
		for _, q := range tried {
			if q.Minus(guess).Magnitude() < size {
				return
			}
		}
		into.shell.checkStop()
		seed, ok := s.seedOnIntersection(b, guess)
		tried = append(tried, seed)
		if !ok || near(seed, 2*maxtol+lengthEps) {
			return
		}
		pts, ok := s.marchLoop(b, seed)
		if !ok {
			return
		}
		marched = append(marched, pts)
		// A trim runs from its start point to its finish, so a curve
		// that ends where it starts can't be one: the loop goes in as
		// pieces, as a circle goes in as arcs.
		for _, piece := range splitLoop(pts, loopPieces) {
			sc := SCurve{
				SurfA:   s.H,
				SurfB:   b.H,
				IsExact: false,
				Source:  CurveSourceIntersection,
				Points:  piece,
			}
			split := sc.copySplitAgainst(agnstA, agnstB, s, b, into.shell.touchFound, nil)
			into.add(split)
		}
	}
	visit(s, b, 0)
}

// loopHalvings is how many times marchLoop halves a step whose end is not
// on both surfaces before it gives the loop up.
const loopHalvings = 8

// loopPieces is how many curves a closed loop is cut into.
const loopPieces = 4

// splitLoop cuts the closed polyline pts, whose last point is its
// first, into n pieces of about equal point count, each ending where
// the next starts.
func splitLoop(pts []SCurvePt, n int) [][]SCurvePt {
	segs := len(pts) - 1
	n = min(n, segs)
	var out [][]SCurvePt
	for k := range n {
		from, to := k*segs/n, (k+1)*segs/n
		piece := append([]SCurvePt(nil), pts[from:to+1]...)
		piece[0].Vertex = true
		piece[len(piece)-1].Vertex = true
		out = append(out, piece)
	}
	return out
}

// onBothSurfaces tells whether p is a point of a and of b, whatever their
// trims, as nearly as inTrim asks.
func onBothSurfaces(a, b *SSurface, p geom.Vector) bool {
	for _, s := range [2]*SSurface{a, b} {
		if s.farFrom(p, lengthEps) {
			return false
		}
		var uv geom.Point2d
		s.ClosestPointTo(p, &uv, false)
		if !(s.PointAtUv(uv).Minus(p).Magnitude() < lengthEps) {
			return false
		}
	}
	return true
}

// inTrim tells whether p lies on srf, inside its trim. A loop that
// crosses no trim edge lies inside the trims of both surfaces; a curve
// that leaves either is one the boundary-seeded marching follows.
func inTrim(srf *SSurface, p geom.Vector) bool {
	if srf.farFrom(p, lengthEps) {
		return false
	}
	var uv geom.Point2d
	srf.ClosestPointTo(p, &uv, false)
	if srf.PointAtUv(uv).Minus(p).Magnitude() >= lengthEps {
		return false
	}
	return inTrimUv(srf, uv)
}

// inTrimUv tells whether uv lies within srf's parameter range and not
// outside its trim.
func inTrimUv(srf *SSurface, uv geom.Point2d) bool {
	const margin = 1e-6
	if uv.U < -margin || uv.U > 1+margin || uv.V < -margin || uv.V > 1+margin {
		return false
	}
	return srf.Bsp == nil || srf.Bsp.ClassifyPoint(uv, geom.Point2d{}, srf) != BspUvOutside
}

// seedOnIntersection projects p onto the curve where s meets b, and
// tells whether that converged to a point inside both trims.
func (s *SSurface) seedOnIntersection(b *SSurface, p geom.Vector) (geom.Vector, bool) {
	q := s.ClosestPointOnThisAndSurface(b, p)
	if math.IsNaN(q.X) || math.IsNaN(q.Y) || math.IsNaN(q.Z) {
		return q, false
	}
	return q, inTrim(s, q) && inTrim(b, q)
}

// marchLoop marches along the curve where s meets b from start, as
// intersectByMarching does, and returns its points if it comes back to
// start without leaving either trim. A line the two only touch along can
// bring it back too (marchCrosses).
func (s *SSurface) marchLoop(b *SSurface, start geom.Vector) ([]SCurvePt, bool) {
	maxtol := s.Tol.ChordTolMm()
	maxsteps := max(300, s.Tol.MaxSegments()*3)
	pts := []SCurvePt{{Vertex: true, P: start}}
	at := start
	step := maxtol
	travelled := 0.0
	for range maxsteps {
		var pa, pb geom.Point2d
		s.ClosestPointTo(at, &pa, true)
		b.ClosestPointTo(at, &pb, true)
		na := s.NormalAtUv(pa).WithMagnitude(1)
		nb := b.NormalAtUv(pb).WithMagnitude(1)
		dp := nb.Cross(na)
		if dp.Magnitude() < lengthEps {
			// The surfaces are tangent here: no curve to follow.
			return nil, false
		}
		dp = dp.WithMagnitude(1)
		npc := s.marchStep(b, at, dp, &step, maxtol)
		// The end of a long step where the loop bends sharply may still be
		// on its way onto the two surfaces, a hair off both, or project
		// onto no point of both where they lie near each other beside the
		// curve. Neither is an end of the loop: found again from where it
		// got to, or a shorter step on, the point is on the curve.
		for try := 0; try <= loopHalvings && !onBothSurfaces(s, b, npc); try++ {
			q := npc
			if try > 0 {
				step /= 2
				q = at.Plus(dp.ScaledBy(step))
			}
			npc = s.ClosestPointOnThisAndSurface(b, q)
		}
		// A step that lands behind where it set out follows no loop: the
		// curve ended at a patch's edge, or the faces lie along each
		// other there, and the march would close on its own way out. Nor
		// does one to no number at all, which every test below lets by.
		if !(npc.Minus(at).Dot(dp) > 0) {
			return nil, false
		}
		if !inTrim(s, npc) || !inTrim(b, npc) {
			return nil, false
		}
		// Back at the start, once well away from it.
		if travelled > 4*maxtol && start.OnLineSegment(at, npc, 2*maxtol) {
			pts = append(pts, SCurvePt{Vertex: true, P: start})
			return pts, len(pts) > 3 && s.marchCrosses(b, pts)
		}
		travelled += npc.Minus(at).Magnitude()
		pts = append(pts, SCurvePt{P: npc})
		at = npc
	}
	return nil, false
}

// MakeCoincidentEdgesInto copies into el the trim polygons of every
// surface in the shell that is coincident with proto (with the same or
// opposite normal, as asked), in proto's uv coordinates.
func (s *SShell) MakeCoincidentEdgesInto(proto *SSurface, sameNormal bool, el *SEdgeList, useCurvesFrom *SShell) {
	for i := range s.Surface {
		ss := &s.Surface[i]
		if proto.CoincidentWith(ss, sameNormal) {
			ss.MakeEdgesInto(s, el, false, useCurvesFrom)
		}
	}

	for i := range el.Edges {
		se := &el.Edges[i]
		var ua, va, ub, vb float64
		proto.ClosestPointToUV(se.A, &ua, &va, true)
		proto.ClosestPointToUV(se.B, &ub, &vb, true)

		if sameNormal {
			se.A = geom.Vector{X: ua, Y: va}
			se.B = geom.Vector{X: ub, Y: vb}
		} else {
			// Flip normal, so flip all edge directions
			se.B = geom.Vector{X: ua, Y: va}
			se.A = geom.Vector{X: ub, Y: vb}
		}
	}
}

// containsCurve reports whether the curve lies on s: its points at
// eight places along it, each within LengthEps of s (lyingTol: more on a
// helix's patch), unclamped.
func (s *SSurface) containsCurve(sb *SBezier) bool {
	tol := lyingTol(s)
	for i := range 9 {
		p := sb.PointAt(float64(i) / 8)
		var puv geom.Point2d
		s.ClosestPointTo(p, &puv, false)
		if s.PointAt(puv.U, puv.V).Minus(p).Magnitude() > tol {
			return false
		}
	}
	return true
}

// trimMeetSeed is the seed where the edge se of srfA (trimming it with
// other, along curve sc) crosses srfB exactly on one of srfB's curved
// trims, and whether there is one: the point lies on srfA, other, srfB
// and a neighbour of srfB's across that trim (one of near). There the
// trimmed hit is lost, the trim's chords putting the point outside the
// patch, and srfB's trim crossing srfA gives no seed either where it
// runs tangent to srfA there: a cutter less a rod, its trim round the
// rod, met by a fillet tangent to the rod along the edge (the fillet
// past a curved side carried on above its face). Without it the curve
// where srfA meets srfB had one seed and was not marched.
func trimMeetSeed(srfA, srfB, other *SSurface, sc *SCurve, se *SEdge, near []*SSurface) (geom.Vector, bool) {
	if other == nil || len(near) == 0 {
		return geom.Vector{}, false
	}
	var hits []SInter
	srfB.allPointsIntersecting(se.A, se.B, &hits, true, true, false, srfB.Tol.ChordTolMm())
	for _, h := range hits {
		if !h.outsideTrim {
			continue
		}
		var u, v float64
		srfB.ClosestPointToUV(h.P, &u, &v, true)
		if sc.IsExact {
			srfB.PointOnCurve(&sc.Exact, &u, &v)
		} else {
			srfB.PointOnSurfaces(srfA, other, &u, &v)
		}
		p := srfB.PointAt(u, v)
		if offPatch(srfB, p, geom.LengthEps) || offPatch(srfA, p, geom.LengthEps) || offPatch(other, p, geom.LengthEps) {
			continue
		}
		if onNeighbour(p, near, other) {
			return p, true
		}
	}
	return geom.Vector{}, false
}

// splitAtMeets puts each of s's meets into the curves of a and b, the
// Boolean's operands, whose segments pass it within the chord
// tolerance, on both their surfaces, as a vertex: the marched curve that
// ends there (trimMeetSeed) then meets the trim at a point of its own.
// Nothing else splits it there: the trim's chords dip inside its round
// face, and the face they cross there lies tangent to it.
func (s *SShell) splitAtMeets(a, b *SShell) {
	if len(s.meets) == 0 {
		return
	}
	tol := s.Tol.ChordTolMm()
	for _, p := range s.meets {
		for i := range s.Curve {
			sc := &s.Curve[i]
			if sc.Source == CurveSourceIntersection || len(sc.Points) < 2 {
				continue
			}
			sA, sB := sc.SurfaceA(a, b), sc.SurfaceB(a, b)
			if sA == nil || sB == nil {
				continue
			}
			for k := 1; k < len(sc.Points); k++ {
				p0, p1 := sc.Points[k-1].P, sc.Points[k].P
				if p.EqualsTol(p0, splitEndTol) || p.EqualsTol(p1, splitEndTol) {
					break
				}
				// The chord sags off the curve by up to the chord
				// tolerance, or a quarter of its length where the curve
				// was chorded coarser than that, as a curve the march
				// follows on a round face is.
				d := p1.Minus(p0)
				if f := p.Minus(p0).Dot(d); f <= 0 || f >= d.Dot(d) ||
					p.DistanceToLine(p0, d) > max(tol, d.Magnitude()/4) || !onSurface(sA, p) || !onSurface(sB, p) {
					continue
				}
				sc.Points = slices.Insert(sc.Points, k, SCurvePt{Vertex: true, P: p})
				break
			}
		}
	}
	s.meets = nil
}

// onNeighbour reports whether p lies on one of near, a surface's
// neighbours, that lies on the cylinder or cone of other: on that
// surface's trim with a face lying on other, the face across the edge
// whose seed p is.
func onNeighbour(p geom.Vector, near []*SSurface, other *SSurface) bool {
	return slices.ContainsFunc(near, func(nb *SSurface) bool {
		return sameRoundSurface(nb, other) && !offPatch(nb, p, geom.LengthEps)
	})
}
