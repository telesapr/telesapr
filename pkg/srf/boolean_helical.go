package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// snapTrimEndsToCurves puts each end of s's trims on the point of its
// curve it stands for. The ends are taken from the trim's polygon in s's
// parameters, back onto s, and a point of the curve can lie off s by more
// than LengthEps: the trim, not finding its end among the curve's points,
// ran on to the curve's end. On a helix's patch that is a point the other
// operand's patch of the same helicoid gave (its corner), off s by the
// fitted rise's stray; every later Boolean on the solid rebuilds the
// trims so, whether or not its operands are helices (an empty one's
// union, a group's with the solid so far): so the patch's screw is fitted
// here, not taken from markHelixMates, and only where an end is missing.
// On any other surface it is a vertex made one with another near it
// (fuseVertices): a thread's corner on a chamfer's cone, 0.0001 mm off
// the cone, whose trim ran past the flank's.
func (s *SSurface) snapTrimEndsToCurves(sh *SShell) {
	tol := -1.0
	if s.DegN != helixRiseDegree {
		tol = s.Tol.ChordTolMm() * fuseVertexTol
	}
	for i := range s.Trim {
		tr := &s.Trim[i]
		c := sh.FindCurve(tr.Curve)
		if c == nil {
			continue
		}
		for _, end := range []*geom.Vector{&tr.StartP, &tr.FinishP} {
			if slices.ContainsFunc(c.Points, func(q SCurvePt) bool { return q.P.Equals(*end) }) {
				continue
			}
			if tol < 0 {
				tol = geom.LengthEps
				if h, ok := fitHelical(s); ok {
					tol = h.foldTol()
				}
			}
			best, bd := geom.Vector{}, tol
			for _, q := range c.Points {
				if d := q.P.Minus(*end).Magnitude(); d <= bd {
					best, bd = q.P, d
				}
			}
			if bd < tol {
				*end = best
			}
		}
	}
}

// snapToHelixVertices moves the points of pts, c's, that lie within
// alongTol of one of verts, the other operand's vertices on c, onto that
// vertex, as a vertex; and gives back the vertices left to split c at.
// A helix's chord points stray from the same helix cut at other angles
// by the fitted rise's stray: the other operand's corner on it (the end
// cap of a loop on the other side of a helix's axis, its turn touching
// this one's) lay a few millionths of a millimetre from a chord point,
// too near to split at and too far to be it, and the trims meeting there
// did not close. Curves other than a helix are left as they were.
//
// The curve's own ends are never moved: the trims of the other surfaces
// sharing c end on them, and a moved end, no longer their StartP or
// FinishP, left those trims running on to the curve's end and their
// outlines open. alongTol, a few ten-thousandths of a millimetre on a
// curve 30 long, is wider than the parameter findVertsOnCurve keeps a
// vertex from an end by, so a vertex within it of an end is taken for
// that end and dropped: splitting there would leave a sliver of a piece.
func snapToHelixVertices(c *SCurve, pts []SCurvePt, verts []geom.Vector, mated bool) ([]SCurvePt, []geom.Vector) {
	tol := alongTol(&c.Exact, &c.Exact, mated)
	if tol <= geom.LengthEps || len(verts) == 0 || len(pts) < 2 {
		return pts, verts
	}
	var left []geom.Vector
	cloned := false
	last := len(pts) - 1
	for _, v := range verts {
		if v.EqualsTol(pts[0].P, tol) || v.EqualsTol(pts[last].P, tol) {
			continue
		}
		k := slices.IndexFunc(pts, func(q SCurvePt) bool { return q.P.EqualsTol(v, tol) })
		if k < 0 {
			left = append(left, v)
			continue
		}
		if !cloned {
			pts = slices.Clone(pts)
			cloned = true
		}
		pts[k].P, pts[k].Vertex = v, true
	}
	return pts, left
}

// markHelixMates sets, for the Boolean of a and b about to be made, the
// screw of each helix's patch of either whose screw a patch of the other
// shares, and helixMates on a, b and into where there is one; the
// function it gives back clears them. Two loops either side of a helix's
// axis whose turns meet have such patches, on one helicoid or on one
// cylinder, each operand's cut at its own angles: what lies on the other
// is told with their fitted rise's stray allowed (lyingTol, alongTol),
// where one's helicoid meets the other's cylinder, along a row of the
// helicoid (intersectHelicalAndCylinder), and where it meets the
// other's end cap, along a profile (intersectHelicalAndAxialPlane).
// Patches with no mate, a
// thread's ridges on a plain rod, are left to the Boolean's other rules.
//
// helixFaces is set with helixMates where one's helicoid lies on the
// other's in an intersection, as a nut's flanks on its screw's at no
// clearance: what an interference check makes. In a union or a
// difference the rules it sets do not make a nut and its screw sound
// (the gap left between bore and root is closed off turn by turn along
// edges both share), and they cost two loops touching turn on turn
// theirs, so there it is not.
func markHelixMates(a, b, into *SShell, op SurfaceCombineAs) (unmark func()) {
	fit := func(sh *SShell) []helicalPatch {
		hs := make([]helicalPatch, len(sh.Surface))
		for i := range sh.Surface {
			into.checkStop()
			if h, ok := fitHelical(&sh.Surface[i]); ok {
				hs[i] = h
			}
		}
		return hs
	}
	ha, hb := fit(a), fit(b)
	mated := func(h helicalPatch, others []helicalPatch) bool {
		return h.k != 0 && slices.ContainsFunc(others, func(o helicalPatch) bool { return o.k != 0 && h.sameScrew(o) })
	}
	found := false
	for _, side := range []struct {
		sh          *SShell
		own, others []helicalPatch
	}{{a, ha, hb}, {b, hb, ha}} {
		for i := range side.own {
			if mated(side.own[i], side.others) {
				side.sh.Surface[i].helix = &side.own[i]
				found = true
			}
		}
	}
	if !found {
		return func() {}
	}
	a.helixMates, b.helixMates, into.helixMates = true, true, true
	faces := op == SurfaceInter && helicoidsMeet(a, b)
	a.helixFaces, b.helixFaces, into.helixFaces = faces, faces, faces
	return func() {
		for _, sh := range []*SShell{a, b, into} {
			sh.helixMates, sh.helixFaces = false, false
			for i := range sh.Surface {
				sh.Surface[i].helix = nil
			}
		}
	}
}

// facesAlong reports whether own and srf, both through p, have one
// tangent plane there. A helicoid meets the cylinder its edge lies on
// square: a step of the classification's off the edge along the
// cylinder, projected on the helicoid, comes back to the edge, on the
// cylinder, and coincidesWith took the helicoid for lying on it (two
// loops either side of a helix's axis touching turn on turn, the
// cylinder's patch then dropped whole at a fine chord tolerance).
func facesAlong(own, srf *SSurface, p geom.Vector) bool {
	var ouv, suv geom.Point2d
	own.ClosestPointTo(p, &ouv, false)
	srf.ClosestPointTo(p, &suv, false)
	return math.Abs(own.NormalAt(ouv.U, ouv.V).WithMagnitude(1).Dot(srf.NormalAt(suv.U, suv.V).WithMagnitude(1))) > 0.99
}

// helixMated reports whether sh is an operand of a Boolean being made
// whose operands have patches of one helix (markHelixMates).
func helixMated(sh *SShell) bool { return sh != nil && sh.helixMates }

// followThinned gives each curve that took another's points (SCurve.follows)
// the points the other kept through the thinning, between its own ends,
// and forgets what it followed. The two run along one another bounding
// faces on either side of one edge, as one loop's helicoid edge on the
// other's cylinder, either side of a helix's axis, and the cylinder's
// curve where the helicoid meets it; thinned each against its own pair
// of patches, which are cut at other angles, they dropped other points,
// and the meshes either side of the edge did not meet: which points went
// turned on the chord tolerance (three turns at a pitch of 10 sound at
// 0.01 mm and not at 0.003, a turn and a half the other way about).
// Curves in order, as a curve follows one already in the shell: one that
// follows a follower takes what that one was given. A marched curve along a
// marched edge (marchedAlongEdges) follows it in any Boolean.
func (s *SShell) followThinned() {
	for i := range s.Curve {
		c := &s.Curve[i]
		if c.follows.V == 0 {
			continue
		}
		if e := s.FindCurve(c.follows); e != nil && len(c.Points) >= 2 {
			p, q := c.Points[0].P, c.Points[len(c.Points)-1].P
			if e.IsExact {
				c.Points = e.pointsBetween(p, q, e.endTol(s))
			} else if run := e.vertexRun(p, q); run != nil {
				c.Points = run
			}
		}
		c.follows = core.HSCurve{}
	}
}

// engagedOperand is sh made ready for a Boolean with a thread its own
// lies on: its marched helices exact (exactHelixRows), and its curves
// followed within its chord tolerance. A linked part keeps the points
// it was saved with, whose chords can sag by twice a finer drawing's
// tolerance, and an edge crossing a flank was then looked for further
// from its chord than the tolerance and not found.
func engagedOperand(sh *SShell) *SShell {
	sh = exactHelixRows(sh)
	if out, ok := sh.followedAt(sh.Tol); ok {
		return out
	}
	return sh
}

// exactHelixRows is sh with each marched curve where a helix's patch
// meets a cylinder about its axis, as a thread's flank meets the blank
// it is joined to, given the patch's own row there as its exact curve,
// its points kept; or sh itself where it has none.
func exactHelixRows(sh *SShell) *SShell {
	var out *SShell
	for i := range sh.Curve {
		c := &sh.Curve[i]
		if c.IsExact || len(c.Points) < 2 {
			continue
		}
		hs, cyl := sh.FindSurface(c.SurfA), sh.FindSurface(c.SurfB)
		h, ok := helicalOf(hs)
		if _, round := RoundFaceOf(hs); !ok || round {
			hs, cyl = cyl, hs
			h, ok = helicalOf(hs)
		}
		if !ok || cyl == nil {
			continue
		}
		f, ok := RoundFaceOf(cyl)
		if !ok || !f.coaxialCylinder(h) {
			continue
		}
		row, ok := rowThrough(hs, h, f.Radius, c.Points)
		if !ok {
			continue
		}
		if out == nil {
			cl := sh.Clone()
			out = &cl
		}
		out.Curve[i].IsExact, out.Curve[i].Exact = true, row
	}
	if out == nil {
		return sh
	}
	return out
}

// coaxialCylinder reports whether f is a cylinder about h's axis.
func (f RoundFace) coaxialCylinder(h helicalPatch) bool {
	return !f.IsCone() && math.Abs(f.Axis.Dot(h.axis)) >= 1-1e-9 && f.Point.DistanceToLine(h.pt, h.axis) <= geom.LengthEps
}

// rowThrough is the stretch of s's row r from h's axis that pts, a
// curve's points, run along from end to end, and false where they run
// along none.
func rowThrough(s *SSurface, h helicalPatch, r float64, pts []SCurvePt) (SBezier, bool) {
	tol := h.foldTol()
	for _, u := range profileCrossings(s, h, r) {
		row := rowAt(s, u)
		at := func(p geom.Vector) (float64, bool) {
			t, _ := row.ClosestPointTo(p, true)
			return t, t >= -1e-9 && t <= 1+1e-9 && row.PointAt(t).EqualsTol(p, tol)
		}
		if slices.ContainsFunc(pts, func(q SCurvePt) bool { _, on := at(q.P); return !on }) {
			continue
		}
		p0, p1 := pts[0].P, pts[len(pts)-1].P
		t0, _ := at(p0)
		t1, _ := at(p1)
		if p0.Equals(p1) {
			return SBezier{}, false
		}
		if t0 > t1 {
			row.Reverse()
			t0, t1 = 1-t0, 1-t1
		}
		row = row.Sub(max(0, t0), min(1, t1))
		row.Ctrl[0], row.Ctrl[row.Degree] = p0, p1
		return row, true
	}
	return SBezier{}, false
}

// toOutline moves uv, a point of s's parameters within its foldTol of
// one of the patch's sides, onto it. The edges of two patches of one
// helicoid cut at other angles stray from each other by the fitted
// rise's stray, so that points of one helix come to either side of the
// patch's own side by more than LengthEps, and edges along it were
// classified as crossing it.
func (s *SSurface) toOutline(uv *geom.Vector) {
	tol := 2 * lyingTol(s)
	if tol <= 2*geom.LengthEps {
		return
	}
	p := s.PointAt(uv.X, uv.Y)
	for _, c := range []*float64{&uv.X, &uv.Y} {
		side := math.Round(*c)
		if *c == side || math.Abs(*c-side) > 0.01 {
			continue
		}
		was := *c
		*c = side
		if !s.PointAt(uv.X, uv.Y).EqualsTol(p, tol) {
			*c = was
		}
	}
}

// holds tells whether p, whose closest point of s is at uv, lies on s:
// a curve where a thread's crest meets a plane across the axis runs on
// round the cylinder past the crest's sides, and the closest points
// there are along the side, which the curve does not follow.
func (s *SSurface) holds(p, uv geom.Vector) bool {
	return s.PointAt(uv.X, uv.Y).EqualsTol(p, max(s.Tol.ChordTolMm(), geom.LengthEps))
}
