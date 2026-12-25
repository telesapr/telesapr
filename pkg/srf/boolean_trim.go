package srf

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// SShellClass records, during a Boolean,, for each side of a trim edge,
// how that side relates to the shell being unioned/subtracted.
type SShellClass uint32

const (
	ShellInside    SShellClass = 100
	ShellOutside   SShellClass = 200
	ShellCoincSame SShellClass = 300
	ShellCoincOpp  SShellClass = 400
)

// shellDotpTol is the dot-product tolerance used by SShell::ClassifyEdge
// (srf/raycast.cpp:16).
const shellDotpTol = 1e-5

// shellClassFromClass is the SShellClass of a Class (raycast.go); the
// two enums share their meaning and differ in history.
func shellClassFromClass(c Class) SShellClass {
	switch c {
	case SurfInside:
		return ShellInside
	case SurfOutside:
		return ShellOutside
	case SurfCoincSame:
		return ShellCoincSame
	case SurfCoincOpp:
		return ShellCoincOpp
	}
	return ShellOutside
}

// Boolean-CSG parity: keepRegion decides whether a half-plane region
// should be kept in the output shell for a given boolean op. The
// region is characterized by its classification against the other
// shell (shell) and against the original trim polygon (orig).
//
// Mirrors the static KeepRegion in solvespace/src/srf/boolean.cpp:274.
func keepRegion(t SurfaceCombineAs, opA bool, shell, orig SShellClass) bool {
	if orig != ShellInside {
		return false
	}
	switch t {
	case SurfaceUnion:
		if opA {
			return shell == ShellOutside
		}
		return shell == ShellOutside || shell == ShellCoincSame
	case SurfaceDiff:
		if opA {
			return shell == ShellOutside || shell == ShellCoincOpp
		}
		return shell == ShellInside
	case SurfaceInter:
		if opA {
			return shell == ShellInside
		}
		return shell == ShellInside || shell == ShellCoincSame
	}
	return false
}

// keepEdge decides whether a single trim edge should be kept, based on
// the classifications of the regions on each side. An edge is kept
// exactly when its in-direction is kept but its out-direction is not.
//
// Mirrors the static KeepEdge in solvespace/src/srf/boolean.cpp:310.
func keepEdge(t SurfaceCombineAs, opA bool, indirShell, outdirShell, indirOrig, outdirOrig SShellClass) bool {
	keepIn := keepRegion(t, opA, indirShell, indirOrig)
	keepOut := keepRegion(t, opA, outdirShell, outdirOrig)
	if keepIn && !keepOut {
		return true
	}
	return false
}

// tagByClassifiedEdge translates an SBspUv::Class on the original-trim
// BSP into the (indir, outdir) SShellClass pair to assume for that
// edge. Mirrors TagByClassifiedEdge in boolean.cpp:323.
func tagByClassifiedEdge(bspclass BspUvClass, indir, outdir *SShellClass) {
	switch bspclass {
	case BspUvInside:
		*indir = ShellInside
		*outdir = ShellInside
	case BspUvOutside:
		*indir = ShellOutside
		*outdir = ShellOutside
	case BspUvEdgeParallel:
		*indir = ShellInside
		*outdir = ShellOutside
	case BspUvEdgeAntipar:
		*indir = ShellOutside
		*outdir = ShellInside
	default:
		*indir = ShellOutside
		*outdir = ShellOutside
	}
}

// findChainAvoiding moves a chain of adjoining edges from src to dest,
// starting from src's first edge and never extending the chain past a
// point in avoid.
func findChainAvoiding(src, dest *SEdgeList, avoid *SPointList) {
	if len(src.Edges) == 0 {
		panic("Need at least one edge")
	}
	// Start with an arbitrary edge.
	dest.Edges = append(dest.Edges, src.Edges[0])
	src.lClearTags()
	src.Edges[0].Tag = 1

	for {
		added := false
		// The start and finish of the current edge chain
		s := dest.Edges[0].A
		f := dest.Edges[len(dest.Edges)-1].B

		// We can attach a new edge at the start or finish, as long as that
		// start or finish point isn't in the list of points to avoid.
		startOkay := !avoid.ContainsPoint(s)
		finishOkay := !avoid.ContainsPoint(f)

		// Now look for an unused edge that joins at the start or finish of
		// our chain (if permitted by the avoid list).
		for i := range src.Edges {
			se := &src.Edges[i]
			if se.Tag != 0 {
				continue
			}
			switch {
			case startOkay && s.Equals(se.B):
				dest.addToBeginning(*se)
				s = se.A
				se.Tag = 1
				startOkay = !avoid.ContainsPoint(s)

			case finishOkay && f.Equals(se.A):
				dest.Edges = append(dest.Edges, *se)
				f = se.B
				se.Tag = 1
				finishOkay = !avoid.ContainsPoint(f)

			default:
				continue
			}

			added = true
		}
		if !added {
			break
		}
	}

	src.removeTagged()
}

// addToBeginning doesn't insert: it moves the first element to the end
// and then overwrites the first with se. The chains FindChainAvoiding
// builds, and so the order of the trims Booleans make, depend on that,
// and the goldens record it.
func (el *SEdgeList) addToBeginning(se SEdge) {
	el.Edges = append(el.Edges, el.Edges[0])
	el.Edges[0] = se
}

// removeTagged drops the tagged edges, keeping the order of the rest.
func (el *SEdgeList) removeTagged() {
	out := el.Edges[:0]
	for _, se := range el.Edges {
		if se.Tag == 0 {
			out = append(out, se)
		}
	}
	el.Edges = out
}

// trimFromEdgeList rebuilds srf's trims from el, merging adjoining
// edges from the same curve (and direction) into one STrimBy with xyz
// start and finish points.
func (s *SSurface) trimFromEdgeList(el *SEdgeList, asUv bool) {
	for i := range el.Edges {
		el.Edges[i].Tag = 0
	}

	for {
		// Find an edge, any edge; we'll start from there.
		var se *SEdge
		for i := range el.Edges {
			if el.Edges[i].Tag == 0 {
				se = &el.Edges[i]
				break
			}
		}
		if se == nil {
			break
		}
		se.Tag = 1
		stb := STrimBy{
			StartP:    se.A,
			FinishP:   se.B,
			Curve:     core.HSCurve{V: uint32(se.AuxA)},
			Backwards: se.AuxB != 0,
		}

		// Find adjoining edges from the same curve; those should be
		// merged into a single trim.
		for {
			merged := false
			for i := range el.Edges {
				se := &el.Edges[i]
				if se.Tag != 0 {
					continue
				}
				if se.AuxA != int(stb.Curve.V) {
					continue
				}
				if (se.AuxB != 0) != stb.Backwards {
					continue
				}

				if se.A.Equals(stb.FinishP) {
					stb.FinishP = se.B
					se.Tag = 1
					merged = true
				} else if se.B.Equals(stb.StartP) {
					stb.StartP = se.A
					se.Tag = 1
					merged = true
				}
			}
			if !merged {
				break
			}
		}

		if asUv {
			stb.StartP = s.PointAt(stb.StartP.X, stb.StartP.Y)
			stb.FinishP = s.PointAt(stb.FinishP.X, stb.FinishP.Y)
		}

		// And add the merged trim, with xyz (not uv like the polygon) pts
		s.Trim = append(s.Trim, stb)
	}
}

// The STrimBy entries built here keep their parent-relative Curve ids:
// CopyCurvesSplitAgainst records each parent curve's NewH, and
// RewriteSurfaceHandlesForCurves rewrites the handles at the end of
// MakeFromBoolean. The trim from makeSurfaceEdgesIntoUv below is
// therefore built directly from the curve in into that the trim refers
// to (looked up by raw H value).

// edgeNormalsWithinSurface returns a point on the uv edge auv->buv
// (refined onto the curve auxA it approximates) and the edge's inner
// and outer normals within srf, in xyz; surfN gets srf's normal there.
func (s *SSurface) edgeNormalsWithinSurface(auv, buv geom.Point2d, shell, sha, shb *SShell,
	auxA int, surfN *geom.Vector) (pt, enin, enout geom.Vector) {
	// the midpoint of the edge
	muv := auv.Plus(buv).ScaledBy(0.5)

	pt = s.PointAtUv(muv)

	// If this edge just approximates a curve, then refine our midpoint so
	// so that it actually lies on that curve too. Otherwise stuff like
	// point-on-face tests will fail, since the point won't actually lie
	// on the other face.
	if sc := shell.FindCurve(core.HSCurve{V: uint32(auxA)}); sc != nil {
		switch {
		case sc.IsExact && sc.Exact.Degree != 1:
			t, _ := sc.Exact.ClosestPointTo(pt, false)
			pt = sc.Exact.PointAt(t)
		case sc.IsExact:
			// A line's chord is the line, but for ends fuseVertices moved
			// to a vertex near by: 2e-5 mm there took the middle of one
			// a micron off the cylinder the line lies on, past LengthEps,
			// and the edge on the face was cast as one inside it.
			if q := pt.ClosestPointOnLine(sc.Exact.Start(), sc.Exact.Finish().Minus(sc.Exact.Start())); q.Minus(pt).Magnitude() > snapPlaneFloor {
				pt = q
			}
		default:
			trimmedA := sc.SurfaceA(sha, shb)
			trimmedB := sc.SurfaceB(sha, shb)
			if trimmedA != nil && trimmedB != nil {
				pt = trimmedA.ClosestPointOnThisAndSurface(trimmedB, pt)
			}
		}
	}
	s.ClosestPointTo(pt, &muv, true)

	*surfN = s.NormalAt(muv.U, muv.V)

	// Compute the edge's inner normal in xyz space. Use the configured
	// chord tolerance as the probe distance, but never more than a
	// fraction of this edge's own length: the classification must probe
	// the surfaces close to the edge, and a coarse tolerance on a small
	// model would otherwise evaluate them far away, or even extrapolate
	// them outside their domain, and misclassify.
	ab := s.PointAtUv(auv).Minus(s.PointAtUv(buv))
	enxyz := ab.Cross(*surfN).WithMagnitude(geom.Min(s.Tol.ChordTolMm(), ab.Magnitude()/10))
	// And based on that, compute the edge's inner normal in uv space. This
	// vector is perpendicular to the edge in xyz, but not necessarily in uv.
	var tu, tv geom.Vector
	s.TangentsAt(muv.U, muv.V, &tu, &tv, true)
	n := tu.Cross(tv)
	// since tu and tv may not be orthogonal, use y in place of v, x in place of u.
	// |y| = |v|sin(theta) where theta is the angle between tu and tv.
	ty := n.Cross(tu).ScaledBy(1.0 / tu.MagSquared())
	tx := tv.Cross(n).ScaledBy(1.0 / tv.MagSquared())

	enuv := geom.Point2d{
		U: enxyz.Dot(tx) / tx.MagSquared(),
		V: enxyz.Dot(ty) / ty.MagSquared(),
	}

	// Compute the inner and outer normals of this edge (within the srf),
	// in xyz space. These are not necessarily antiparallel, if the
	// surface is curved.
	pin := s.PointAtUv(muv.Minus(enuv))
	pout := s.PointAtUv(muv.Plus(enuv))
	enin = pin.Minus(pt)
	enout = pout.Minus(pt)
	return
}

// classifyEdge returns the (indir, outdir) SShellClass pair for the
// edge ea→eb, where p is a representative midpoint on the surface
// and edge_n_in / edge_n_out are the half-plane normal probe
// directions. Mirrors SShell::ClassifyEdge in raycast.cpp:463.
//
// Result: returns true if classification succeeded and writes
// shell classification into *indir and *outdir.
func (s *SShell) classifyEdge(own *SSurface, tc trimCurves, indir, outdir *SShellClass,
	ea, eb, p, edgeNIn, edgeNOut, surfN geom.Vector) {
	var inDir, outDir Class
	if !s.classifyEdgeOn(own, tc, &inDir, &outDir, ea, eb, p, edgeNIn, edgeNOut, surfN) {
		return
	}
	*indir = shellClassFromClass(inDir)
	*outdir = shellClassFromClass(outDir)
}

// keptAsEdge tells whether the edge from a to b in own's uv, taken for
// a piece of own's outline, would be kept by the Boolean t of which
// own is of the first operand if opA: own's side of it outside s, or
// as the Boolean takes a region lying on a face of s, and the other
// side not.
func (s *SShell) keptAsEdge(own *SSurface, tc trimCurves, t SurfaceCombineAs, opA bool, a, b geom.Point2d, p, edgeNIn, edgeNOut, surfN geom.Vector) bool {
	in, out := ShellOutside, ShellOutside
	s.classifyEdge(own, tc, &in, &out, own.PointAtUv(a), own.PointAtUv(b), p, edgeNIn, edgeNOut, surfN)
	return keepEdge(t, opA, in, out, ShellInside, ShellOutside)
}

// makeCopyTrimAgainst is the per-surface counterpart of
// SShell::MakeFromBoolean. For a single surface from `parent`, it
// produces a trimmed copy whose boundary includes both the parent's
// (split) trim curves and the new intersection curves computed
// against `agnst`. The resulting surface is appended to `into`,
// along with its STrimBy list. Each region of the surface is then
// classified against `agnst`; only the regions appropriate for the
// boolean op (UNION / DIFFERENCE / INTERSECTION) are kept.
//
// It handles the planar, coplanar and cylindrical cases; edge-on-edge
// and tangent faces are not fully handled.
//
// It reports whether the trim doesn't close, and whether sides were told by
// tangentSides. The copy is written to ret, which the caller owns: a surface
// is too large to hand back by value in this loop.
func (s *SSurface) makeCopyTrimAgainst(parent, sha, shb, into *SShell,
	t SurfaceCombineAs, ret *SSurface) (failed, grazes bool) {
	*ret = *s
	// The copy is this call's own, so it can use its closest-point cache
	// whatever goes for the operands' surfaces.
	ret.noCache = false
	ret.guess = nil
	if parent == nil || sha == nil || shb == nil || into == nil {
		return false, false
	}
	opA := parent == sha
	var agnst *SShell
	if opA {
		agnst = shb
	} else {
		agnst = sha
	}
	ret.Trim = nil
	ret.TrimBuilt = true

	// Step 1: rewrite trim curves to use the new (split) curve handles.
	// CopyCurvesSplitAgainst stored the parent-relative curve's NewH
	// (the handle in `into` of the first emitted segment). Look up each
	// trim curve in the parent shell and use that NewH as the rewritten
	// handle.
	for i := range s.Trim {
		stb := s.Trim[i]
		if pc := parent.FindCurve(stb.Curve); pc != nil {
			stb.Curve = pc.NewH
		}
		ret.Trim = append(ret.Trim, stb)
	}

	// Step 2: the second operand of DIFFERENCE gets reversed.
	if t == SurfaceDiff && !opA {
		ret.Reverse()
	}

	// Step 3: build the orig trim polygon from the new (split) curves.
	orig := &SEdgeList{}
	ret.MakeEdgesInto(into, orig, true, nil)
	ret.Trim = nil
	if into.helixFaces {
		for i := range orig.Edges {
			ret.toOutline(&orig.Edges[i].A)
			ret.toOutline(&orig.Edges[i].B)
		}
	}
	origBsp := SBspUvFrom(orig, ret)

	// Step 4: build the inter edge list from the intersection curves in
	// `into`.
	inter := &SEdgeList{}
	poles := newPoleSides(ret)
	mendedPoles := false
	for i := range into.Curve {
		ic := &into.Curve[i]
		if ic.Source != CurveSourceIntersection {
			continue
		}
		var ss *SSurface
		if opA {
			if ic.SurfA != s.H {
				continue
			}
			ss = shb.FindSurface(ic.SurfB)
		} else {
			if ic.SurfB != s.H {
				continue
			}
			ss = sha.FindSurface(ic.SurfA)
		}
		if ss == nil {
			continue
		}
		// Beside a point where the Boolean found a curve touching a
		// surface, the BSP's side of the other face's curved trims is
		// checked against their exact curves (outsideExactTrim).
		touchy := ss.touchesNear(into.touchFound, ss.Tol.ChordTolMm())
		into.paced()
		for k := 1; k < len(ic.Points); k++ {
			a := ic.Points[k-1].P
			b := ic.Points[k].P

			var auv, buv geom.Point2d
			ss.ClosestPointTo(a, &auv, true)
			ss.ClosestPointTo(b, &buv, true)

			c := BspUvOutside
			if ss.Bsp != nil {
				c = ss.Bsp.ClassifyEdge(auv, buv, ss)
			}
			// Within the sag of the other face's curved trims, its BSP
			// can put the chord on either side: the trim's curve does.
			decided := false
			if c == BspUvInside || c == BspUvOutside {
				if side := ss.sideNearTrim(ss.Bsp, &ss.curvedEdges, into, sha, shb, ret, a, b); side != 0 {
					c, decided = side, true
				}
			}
			if c == BspUvOutside {
				continue
			}
			if touchy && !decided && ss.outsideExactTrim(into, ret, a, b) {
				continue
			}
			var tap, tbp geom.Point2d
			ret.ClosestPointTo(a, &tap, true)
			ret.ClosestPointTo(b, &tbp, true)
			ta := geom.Vector{X: tap.U, Y: tap.V}
			tb := geom.Vector{X: tbp.U, Y: tbp.V}
			if into.helixFaces {
				if !ret.holds(a, ta) && !ret.holds(b, tb) {
					continue
				}
				ret.toOutline(&ta)
				ret.toOutline(&tb)
			}
			// An end at a pole takes the other's parameter along it,
			// as a trim's does when the patch is meshed (openPoles):
			// a generator up to a cone's apex (a plane through its
			// axis) has no points between to hold it to its line.
			// Lines alone: the outline's other curves through a pole
			// keep the points the goldens record.
			// So does a curve along the patch's own side to its pole, as
			// the plane through a ball's axis meets it along the seams of
			// its patches: the outline has the same piece there, ending at
			// the corner.
			if ic.IsExact && (ic.Exact.Degree == 1 || poles.alongSeam(ta, tb)) && poles.mend(&ta, &tb) {
				mendedPoles = true
			}

			// The normals are taken at the chord's middle, where the
			// curve runs nearly along it: at its end the chord can be
			// turned from the curve far enough to flip the side, where
			// the surfaces meet at a shallow angle and the chord is long,
			// as a chamfer's cone across a thread's rounded crest.
			// Where the chord's middle lies off either surface, they are
			// taken at the curve's point nearest it: projected onto a
			// thread's flank that runs nearly level under the head on its
			// end, the middle goes far along the flank, to where it faces
			// the other way, and the piece of the curve ran backwards.
			// Their projections leave each surface's cache as it was,
			// which the next segment's start is found from; the other
			// shell's surface is written only if it changed, as it
			// doesn't where Booleans run side by side with the cache off.
			var tmid, smid geom.Point2d
			mid := a.Plus(b).ScaledBy(0.5)
			retCached, ssCached := ret.Cached, ss.Cached
			ret.ClosestPointTo(mid, &tmid, true)
			ss.ClosestPointTo(mid, &smid, true)
			if !ret.PointAtUv(tmid).Equals(mid) || !ss.PointAtUv(smid).Equals(mid) {
				if m, ok := ic.midpointOn(ret, ss, a, b); ok {
					ret.ClosestPointTo(m, &tmid, true)
					ss.ClosestPointTo(m, &smid, true)
				}
			}
			ret.Cached = retCached
			if ss.Cached != ssCached {
				ss.Cached = ssCached
			}
			tn := ret.NormalAt(tmid.U, tmid.V)
			sn := ss.NormalAt(smid.U, smid.V)

			// We are subtracting the portion of our surface that
			// lies in the shell, so the in-plane edge normal should
			// point opposite to the surface normal.
			tnxd := tn.Cross(b.Minus(a))
			dot := tnxd.Dot(sn)
			if mathAbs(dot) < shellDotpTol*tnxd.Magnitude()*sn.Magnitude() {
				// The surfaces are tangent along this curve, so their
				// normals give no orientation for it. Add the edge in
				// both directions; the classification against the
				// shells keeps the correctly oriented one and
				// discards the other.
				inter.AddEdge(ta, tb, int(ic.H.V), 0, 0)
				inter.AddEdge(tb, ta, int(ic.H.V), 1, 0)
				continue
			}
			bkwds := true
			if dot < 0 {
				bkwds = !bkwds
			}
			if (t == SurfaceDiff && !opA) || t == SurfaceInter {
				// Invert all newly created edges for intersection
				bkwds = !bkwds
			}
			if bkwds {
				inter.AddEdge(tb, ta, int(ic.H.V), 1, 0)
			} else {
				inter.AddEdge(ta, tb, int(ic.H.V), 0, 0)
			}
		}
	}

	// The outline along a pole is split where a curve reached it, and
	// its chains are classified by an edge with a length on the surface.
	if mendedPoles {
		poles.splitAt(orig, inter)
	}

	// Step 5: the points where other than two edges meet, which chains
	// mustn't run through.
	var choosing SPointList
	for i := range orig.Edges {
		choosing.IncrementTagFor(orig.Edges[i].A)
		choosing.IncrementTagFor(orig.Edges[i].B)
	}
	for i := range inter.Edges {
		choosing.IncrementTagFor(inter.Edges[i].A)
		choosing.IncrementTagFor(inter.Edges[i].B)
	}
	choosing.removeTagged(func(sp *SPoint) bool { return sp.Tag == 2 })

	// The regions the edges bound that are strips lying on a face of agnst.
	strips := func(se *SEdge, p, enin, enout, surfN geom.Vector, in, out *SShellClass) {}
	if into.thinStrips {
		outline := slices.Concat(orig.Edges, inter.Edges)
		strips = func(se *SEdge, p, enin, enout, surfN geom.Vector, in, out *SShellClass) {
			if c, ok := ret.stripClass(agnst, outline, se, p, enin, surfN); ok {
				*in = c
			}
			if c, ok := ret.stripClass(agnst, outline, se, p, enout, surfN); ok {
				*out = c
			}
		}
	}

	// Step 6: walk orig chains, classify, keep.
	final := &SEdgeList{}
	for len(orig.Edges) > 0 {
		into.paced()
		chain := &SEdgeList{}
		findChainAvoiding(orig, chain, &choosing)

		// Classified by an edge with a length on the surface, whether
		// or not a line was mended to a pole: a chain over a cone's apex
		// from one side's cut to the other's has the folded side as its
		// middle, the apex alone, and where the apex lies on the other
		// shell's face (a block whose side runs down the axis) the point
		// is on neither side of it, and the patch kept its outline
		// wholly inside the block (2026-12-08).
		se := ret.middleOffPoles(chain)
		auv := geom.Point2d{U: se.A.X, V: se.A.Y}
		buv := geom.Point2d{U: se.B.X, V: se.B.Y}
		var surfN, pt, enin, enout geom.Vector
		pt, enin, enout = ret.edgeNormalsWithinSurface(auv, buv, into, sha, shb, se.AuxA, &surfN)
		indirShell, outdirShell := ShellOutside, ShellOutside
		agnst.classifyEdge(ret, trimCurves{into, sha, shb, &grazes}, &indirShell, &outdirShell,
			ret.PointAtUv(auv), ret.PointAtUv(buv),
			pt, enin, enout, surfN)
		strips(se, pt, enin, enout, surfN, &indirShell, &outdirShell)
		keep := keepEdge(t, opA,
			indirShell, outdirShell,
			ShellInside, ShellOutside)
		if keep {
			for _, e := range chain.Edges {
				final.AddEdge(e.A, e.B, e.AuxA, e.AuxB, 0)
			}
		}
		chain.Edges = nil
	}

	// Step 7: walk inter chains, classify, keep.
	for len(inter.Edges) > 0 {
		into.paced()
		chain := &SEdgeList{}
		findChainAvoiding(inter, chain, &choosing)

		se := &chain.Edges[len(chain.Edges)/2]
		auv := geom.Point2d{U: se.A.X, V: se.A.Y}
		buv := geom.Point2d{U: se.B.X, V: se.B.Y}
		var surfN, pt, enin, enout geom.Vector
		pt, enin, enout = ret.edgeNormalsWithinSurface(auv, buv, into, sha, shb, se.AuxA, &surfN)
		indirShell, outdirShell := ShellOutside, ShellOutside
		indirOrig, outdirOrig := ShellInside, ShellOutside
		cThis := BspUvOutside
		if origBsp != nil {
			cThis = origBsp.ClassifyEdge(auv, buv, ret)
		}
		// So can this patch's own, the curve running beside its edge.
		if cThis == BspUvInside || cThis == BspUvOutside {
			if side := ret.sideByTrimCurve(origBsp, &ret.curvedEdges, into, sha, shb, pt); side != 0 {
				cThis = side
			}
		}
		if cThis == BspUvEdgeParallel && !final.hasSame(chain) && ret.offChord(auv, buv, pt) &&
			agnst.keptAsEdge(ret, trimCurves{into, sha, shb, &grazes}, t, opA, auv, buv, pt, enin, enout, surfN) {
			// The curve runs along the patch's edge, which was dropped as
			// inside the other shell: the other shell's patch crosses the
			// edge and dips into this patch beside it by less than the
			// chord tolerance (a ring's patch over a pot's seam, roadmap
			// K3), so its chord lies on the edge. It is the outline there
			// in the edge's place, if it would be kept as one: not where the
			// patch beside it lies on a face of the other shell, which
			// dropped the edge (two turned copies' caps meeting face to
			// face, the curve being where a third copy's side crosses the
			// edge), nor where the patch is inside the other shell either
			// side of it (where the edge lies along the other's edge, and
			// the curve is where the other's face meets this patch there;
			// roadmap K3).
			for _, e := range chain.Edges {
				final.AddEdge(e.A, e.B, e.AuxA, e.AuxB, 0)
			}
			chain.Edges = nil
			continue
		}
		if cThis == BspUvEdgeParallel {
			chain.Edges = nil
			continue
		}
		if cThis == BspUvEdgeAntipar && final.hasReversed(chain) && ret.offChord(auv, buv, pt) &&
			!ret.onEdgeCurve(final, se, pt, into, sha, shb) {
			// The curve runs back along the patch's edge, which is kept:
			// it meets the edge at both ends and lies within the chord
			// tolerance of it between, off it but its chord on it (a
			// ring's seam beside the curve where it meets a pot, roadmap
			// K3). The sliver between them is none; kept, the two cancel
			// in the cull below. A curve on the edge itself, as where
			// two faces' outlines coincide, is classified as ever: on a
			// plane offChord holds of any curved edge, whose chord the uv
			// segment's middle lies on (onEdgeCurve).
			for _, e := range chain.Edges {
				final.AddEdge(e.A, e.B, e.AuxA, e.AuxB, 0)
			}
			chain.Edges = nil
			continue
		}
		tagByClassifiedEdge(cThis, &indirOrig, &outdirOrig)
		agnst.classifyEdge(ret, trimCurves{into, sha, shb, &grazes}, &indirShell, &outdirShell,
			ret.PointAtUv(auv), ret.PointAtUv(buv),
			pt, enin, enout, surfN)
		strips(se, pt, enin, enout, surfN, &indirShell, &outdirShell)
		keep := keepEdge(t, opA,
			indirShell, outdirShell,
			indirOrig, outdirOrig)
		if keep {
			for _, e := range chain.Edges {
				final.AddEdge(e.A, e.B, e.AuxA, e.AuxB, 0)
			}
		}
		chain.Edges = nil
	}

	// Step 8: cull duplicate / anti-parallel edges, and edges of no
	// length: a curve split a hair from where it crosses a patch's seam
	// (a letter wrapped deep onto a cone across the seam of its patches)
	// leaves a piece that bounds nothing, but whose point, kept, has two
	// ways on, and the trim doesn't assemble. So does a piece shorter
	// than the assembly can tell from a point, as where a cone crosses a
	// thread's flank beside the rounded crest it meets smoothly, and the
	// curve's chord grazes the crest: the next edge is taken from either
	// of its ends, and the piece left alone.
	final.CullExtraneousEdges(true)
	final.Edges = slices.DeleteFunc(final.Edges, func(e SEdge) bool { return e.A.Equals(e.B) })

	// Step 9: assemble the trim polygon from the kept edges; if it
	// fails to close, the caller marks booleanFailed in `into`.
	if mendedPoles {
		// The outline's pieces along a pole are points on the surface,
		// no trim's: the patch's mesh joins its trims there again.
		trims := SEdgeList{Edges: slices.DeleteFunc(slices.Clone(final.Edges), func(e SEdge) bool {
			return ret.PointAt(e.A.X, e.A.Y).Equals(ret.PointAt(e.B.X, e.B.Y))
		})}
		ret.trimFromEdgeList(&trims, true)
	} else {
		ret.trimFromEdgeList(final, true)
	}
	ret.snapTrimEndsToCurves(into)
	var poly SPolygon
	final.lClearTags()
	failed = !final.AssemblePolygon(&poly, nil, true)
	return failed, grazes
}

// offChord tells whether p, a point of s, lies further than LengthEps
// from the curve on s that the uv segment from a to b stands for.
func (s *SSurface) offChord(a, b geom.Point2d, p geom.Vector) bool {
	var uv geom.Point2d
	s.ClosestPointTo(p, &uv, true)
	ab := b.Minus(a)
	t := 0.0
	if l := ab.Dot(ab); l > 0 {
		t = max(0, min(1, uv.Minus(a).Dot(ab)/l))
	}
	return s.PointAtUv(a.Plus(ab.ScaledBy(t))).Minus(p).Magnitude() > geom.LengthEps
}

// onEdgeCurve tells whether p, the point on its curve of se (a piece of
// a curve on s, edgeNormalsWithinSurface's), lies on the curve of the
// edge of el that runs back along se: the two are one curve, as where a
// disc's top is also where it meets the cylinder of a wider disc's side
// it lies on, the disc on the wider one's top. Cancelled against each
// other, the top lost its outline (2026-11-19).
func (s *SSurface) onEdgeCurve(el *SEdgeList, se *SEdge, p geom.Vector, into, sha, shb *SShell) bool {
	i := slices.IndexFunc(el.Edges, func(e SEdge) bool { return e.A.Equals(se.B) && e.B.Equals(se.A) })
	if i < 0 {
		return false
	}
	e := el.Edges[i]
	var n geom.Vector
	q, _, _ := s.edgeNormalsWithinSurface(geom.Point2d{U: e.A.X, V: e.A.Y}, geom.Point2d{U: e.B.X, V: e.B.Y},
		into, sha, shb, e.AuxA, &n)
	return q.Minus(p).Magnitude() <= geom.LengthEps
}

// hasSame tells whether el holds an edge of chain, run the same way.
func (el *SEdgeList) hasSame(chain *SEdgeList) bool {
	return slices.ContainsFunc(chain.Edges, func(c SEdge) bool {
		return slices.ContainsFunc(el.Edges, func(e SEdge) bool { return e.A.Equals(c.A) && e.B.Equals(c.B) })
	})
}

// hasReversed tells whether el holds every edge of chain, run the other
// way.
func (el *SEdgeList) hasReversed(chain *SEdgeList) bool {
	for _, c := range chain.Edges {
		if !slices.ContainsFunc(el.Edges, func(e SEdge) bool { return e.A.Equals(c.B) && e.B.Equals(c.A) }) {
			return false
		}
	}
	return len(chain.Edges) > 0
}

// lClearTags is a small helper to reset the Tag field on every edge
// in el (used after the inter/orig chain extraction above).
func (el *SEdgeList) lClearTags() {
	for i := range el.Edges {
		el.Edges[i].Tag = 0
	}
}
