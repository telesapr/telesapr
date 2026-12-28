package srf

import (
	"cmp"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
)

// MaxDegree is the highest degree of a patch or a curve in either
// direction.
const MaxDegree = 5

// SSurface is a rational Bezier surface patch in (u, v). The
// surface is degree degm in u, degree degn in v, with up to 4x4
// weighted control points. The trim list specifies which (u, v)
// sub-region of the rectangle [0,1]x[0,1] is "inside" the surface.
type SSurface struct {
	Tag  int
	H    core.HSSurface
	NewH core.HSSurface

	Color core.RGBA
	Face  FaceID
	// Origin identifies a surface that no sketch entity names (Face is
	// 0), such as a thread's or a Boolean tool's: the group that made
	// it and its place among that group's surfaces (see
	// OriginFor). Copies keep it, so the faces it bounds can be named.
	Origin uint32
	// Sheet groups the patches swept from the pieces of one sketch
	// curve, such as the four quarters of an extruded circle: patches
	// of one Sheet that meet smoothly are one face of the solid, the
	// edge between them a seam (pkg/topo, Sheet). 0 for none.
	Sheet uint32
	// SnapToTrims puts the mesh's vertices on the trims at the trims'
	// own points, as a surface read from a file needs, whose edges lie
	// on it only within the file's tolerance (trimPointsOff).
	SnapToTrims bool
	// AvoidFlatEars meshes the surface with no ear that lies flat in the
	// plane of a planar trim (flatEar): a cone trimmed by the conic where
	// a drafted plane meets it (topo.DraftedPrismAngles).
	AvoidFlatEars bool

	// Tol is the tolerance the surface's trims and mesh are followed
	// at: its shell's.
	Tol Tolerance

	DegM, DegN int
	Ctrl       [MaxDegree + 1][MaxDegree + 1]geom.Vector
	Weight     [MaxDegree + 1][MaxDegree + 1]float64

	Trim  []STrimBy
	Bsp   *SBspUv
	Edges SEdgeList
	// curvedEdges are the xyz pwl edges of the trims whose curve is not
	// straight, built with Edges. Within the chord tolerance of them the
	// trim BSP can put a point on the wrong side of the true curve, so
	// the raycast in ClassifyEdge does not trust a hit there.
	curvedEdges SEdgeList

	Cached geom.Point2d
	// noCache keeps ClosestPointTo off Cached while a loop run at once
	// projects points on this surface from several goroutines (see
	// parallel.go).
	noCache bool
	// guess holds the grid ClosestPointTo searches for a first guess
	// while the cache is off (closest_guess.go).
	guess *guessCell
	// helix is the screw of a helix's patch, set while a Boolean is made
	// whose other operand has a patch of a helix about the same axis at
	// the same rise (markHelixMates); nil otherwise.
	helix *helicalPatch
	// rays holds the subdivision rays cast at the surface walk while
	// the cache is off (raycast_tree.go).
	rays *rayCell

	// near, where not nil, is the chord tolerance to mesh the surface at
	// beside a point of it, where that is finer than Tol
	// (nearMesh.grade).
	near func(geom.Vector) float64

	// TrimBuilt is true when the surface's Trim list is authoritative,
	// so an empty one means "nothing to render". Every SShell
	// constructor sets it; it is false only for a bare surface built
	// outside one (FromPlane etc.), which TriangulateInto renders over
	// its full parameter range instead.
	TrimBuilt bool
}

// STrimBy records which sub-range of an SCurve trims this surface.
// Used during boolean operations when a single trim curve becomes
// the boundary between two adjacent surfaces.
type STrimBy struct {
	Curve     core.HSCurve
	Start     float64 // parameter space: 0..1
	Finish    float64 // parameter space: 0..1
	Backwards bool
	// 3D endpoints, populated by STrimByEntireCurveFromShell.
	StartP  geom.Vector
	FinishP geom.Vector
}

func STrimByEntireCurve(c core.HSCurve) STrimBy {
	return STrimBy{Curve: c, Start: 0, Finish: 1}
}

// Clear drops the trims.
func (s *SSurface) Clear() {
	s.Trim = nil
}

// Reverse flips the first parameter direction, which flips the normal,
// and reverses the trims to match.
func (s *SSurface) Reverse() {
	for i := range (s.DegM + 1) / 2 {
		for j := 0; j <= s.DegN; j++ {
			ii := s.DegM - i
			s.Ctrl[i][j], s.Ctrl[ii][j] = s.Ctrl[ii][j], s.Ctrl[i][j]
			s.Weight[i][j], s.Weight[ii][j] = s.Weight[ii][j], s.Weight[i][j]
		}
	}

	for k := range s.Trim {
		stb := &s.Trim[k]
		stb.Backwards = !stb.Backwards
		stb.StartP, stb.FinishP = stb.FinishP, stb.StartP
	}
}

// ScaleSelfBy multiplies every control point by s.
func (s *SSurface) ScaleSelfBy(scale float64) {
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			s.Ctrl[i][j] = s.Ctrl[i][j].ScaledBy(scale)
		}
	}
}

// PointAt evaluates the surface at parameter (u, v). Rational
// Bernstein product basis.
func (s *SSurface) PointAt(u, v float64) geom.Vector {
	num := geom.Vector{}
	den := 0.0

	// Each basis function once; the products are as they were.
	var bu, bv [MaxDegree + 1]float64
	for i := 0; i <= s.DegM; i++ {
		bu[i] = bernstein(i, s.DegM, u)
	}
	for j := 0; j <= s.DegN; j++ {
		bv[j] = bernstein(j, s.DegN, v)
	}
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			Bi := bu[i]
			Bj := bv[j]

			num = num.Plus(s.Ctrl[i][j].ScaledBy(Bi * Bj * s.Weight[i][j]))
			den += s.Weight[i][j] * Bi * Bj
		}
	}
	num = num.ScaledBy(1.0 / den)
	return num
}

// PointAtUv is the Point2d variant.
func (s *SSurface) PointAtUv(puv geom.Point2d) geom.Vector {
	return s.PointAt(puv.U, puv.V)
}

// NormalAt returns the (unnormalized) surface normal at (u, v), the
// cross product of the tangents.
func (s *SSurface) NormalAt(u, v float64) geom.Vector {
	var tu, tv geom.Vector
	s.TangentsAt(u, v, &tu, &tv, true)
	return tu.Cross(tv)
}

// NormalAtUv is the Point2d variant.
func (s *SSurface) NormalAtUv(puv geom.Point2d) geom.Vector {
	return s.NormalAt(puv.U, puv.V)
}

// TangentsAt computes the partial derivatives dP/du and dP/dv at (u,
// v). A tangent is zero at singularities like the north pole; with
// retry, (u, v) is then moved a little toward the middle and the
// tangents recomputed.
func (s *SSurface) TangentsAt(u, v float64, tu, tv *geom.Vector, retry bool) {
	var p geom.Vector
	s.PointAndTangentsAt(u, v, &p, tu, tv, retry)
}

// PointAndTangentsAt is PointAt and TangentsAt at (u, v) in one pass:
// the tangents are quotients of the sums the point is made of, so a
// Newton step that evaluated both twice over now has the point for
// nothing, the same to the bit.
func (s *SSurface) PointAndTangentsAt(u, v float64, p, tu, tv *geom.Vector, retry bool) {
	var num, numU, numV geom.Vector
	var den, denU, denV float64

	var bu, bv, bup, bvp [MaxDegree + 1]float64
	for i := 0; i <= s.DegM; i++ {
		bu[i], bup[i] = bernstein(i, s.DegM, u), bernsteinDerivative(i, s.DegM, u)
	}
	for j := 0; j <= s.DegN; j++ {
		bv[j], bvp[j] = bernstein(j, s.DegN, v), bernsteinDerivative(j, s.DegN, v)
	}
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			bi := bu[i]
			bj := bv[j]
			bip := bup[i]
			bjp := bvp[j]

			num = num.Plus(s.Ctrl[i][j].ScaledBy(bi * bj * s.Weight[i][j]))
			den += s.Weight[i][j] * bi * bj

			numU = numU.Plus(s.Ctrl[i][j].ScaledBy(bip * bj * s.Weight[i][j]))
			denU += s.Weight[i][j] * bip * bj

			numV = numV.Plus(s.Ctrl[i][j].ScaledBy(bi * bjp * s.Weight[i][j]))
			denV += s.Weight[i][j] * bi * bjp
		}
	}
	*p = num.ScaledBy(1.0 / den)
	// quotient rule; f(t) = n(t)/d(t), so f' = (n'*d - n*d')/(d^2)
	*tu = numU.ScaledBy(den).Minus(num.ScaledBy(denU))
	*tu = tu.ScaledBy(1.0 / (den * den))

	*tv = numV.ScaledBy(den).Minus(num.ScaledBy(denV))
	*tv = tv.ScaledBy(1.0 / (den * den))

	// Tangent is zero at sungularities like the north pole. Move away a bit and retry.
	if tv.Equals(geom.Vector{}) && retry {
		s.TangentsAt(u+(0.5-u)*0.00001, v, tu, tv, false)
	}
	if tu.Equals(geom.Vector{}) && retry {
		s.TangentsAt(u, v+(0.5-v)*0.00001, tu, tv, false)
	}
}

// AxisAlignedBounding extends (ptMin, ptMax) to include every
// control point of the surface.
func (s *SSurface) AxisAlignedBounding(ptMax, ptMin *geom.Vector) {
	*ptMax = geom.Vector{X: veryNegative, Y: veryNegative, Z: veryNegative}
	*ptMin = geom.Vector{X: veryPositive, Y: veryPositive, Z: veryPositive}

	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			s.Ctrl[i][j].MakeMaxMin(ptMax, ptMin)
		}
	}
}

// farFrom tells whether p is more than tol outside the box of s's
// control points, which holds the patch, so that no point of the patch
// is within tol of p: what asks whether p lies on the patch has its
// answer without looking for the nearest point, most of whose cost is
// in failing to find one. False says nothing. A patch of degree 1 by 1
// is always given a false: the nearest point on a plane doesn't stop at
// the patch's edge, so a point outside the box can lie on it. A patch
// with a weight not above zero may leave its box.
func (s *SSurface) farFrom(p geom.Vector, tol float64) bool {
	if s.DegM == 1 && s.DegN == 1 {
		return false
	}
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			if !(s.Weight[i][j] > 0) {
				return false
			}
		}
	}
	var hi, lo geom.Vector
	s.AxisAlignedBounding(&hi, &lo)
	// The last bits of a point evaluated on the patch may be outside.
	tol += ratPolyEps
	return p.X < lo.X-tol || p.X > hi.X+tol ||
		p.Y < lo.Y-tol || p.Y > hi.Y+tol ||
		p.Z < lo.Z-tol || p.Z > hi.Z+tol
}

// FromExtrusionOf builds a surface by extruding a Bezier profile
// from t0 to t1. The degree is (deg, 1).
func FromExtrusionOf(spc *SBezier, t0, t1 geom.Vector) SSurface {
	s := SSurface{
		DegM:  spc.Degree,
		DegN:  1,
		Sheet: spc.Sheet,
	}
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			s.Weight[i][j] = 1
		}
	}
	for i := 0; i <= s.DegM; i++ {
		w := spc.Weight[i]
		s.Ctrl[i][0] = spc.Ctrl[i].Plus(t0)
		s.Ctrl[i][1] = spc.Ctrl[i].Plus(t1)
		s.Weight[i][0] = w
		s.Weight[i][1] = w
	}
	return s
}

// FromPlane builds a planar surface of degree (1, 1) with normal
// u×v at point pt.
func FromPlane(pt, u, v geom.Vector) SSurface {
	s := SSurface{
		DegM: 1,
		DegN: 1,
	}
	s.Weight[0][0] = 1
	s.Weight[0][1] = 1
	s.Weight[1][0] = 1
	s.Weight[1][1] = 1
	// The m (first) index runs along v and the n index along u.
	s.Ctrl[0][0] = pt
	s.Ctrl[0][1] = pt.Plus(u)
	s.Ctrl[1][0] = pt.Plus(v)
	s.Ctrl[1][1] = pt.Plus(v).Plus(u)
	return s
}

// FromRevolutionOf builds a surface by revolving a Bezier profile
// around an axis (pt, axis) over the angular range [thetas, thetaf],
// moved along the axis by dists at the start and distf at the finish.
// Where the two differ the surface is a helix's, of degree
// helixRiseDegree along the turn, rising with the angle.
func FromRevolutionOf(sb *SBezier, pt, axis geom.Vector, thetas, thetaf, dists, distf float64) SSurface {
	if dists != distf {
		s := FromRevolutionOf(sb, pt, axis, thetas, thetaf, dists, dists)
		dtheta := math.Abs(WrapSymmetric(thetaf-thetas, 2*math.Pi))
		return s.withHelicalRise(axis, dtheta, distf-dists)
	}
	s := SSurface{
		DegM:  sb.Degree,
		DegN:  2,
		Sheet: sb.Sheet,
	}
	dtheta := math.Abs(WrapSymmetric(thetaf-thetas, 2*math.Pi))
	w := libm.Cos(dtheta / 2)
	if w == 0 {
		w = 1e-12
	}
	for i := 0; i <= s.DegM; i++ {
		p := sb.Ctrl[i]
		ps := p.RotatedAbout(pt, axis, thetas)
		pf := p.RotatedAbout(pt, axis, thetaf)
		mid := ps.Plus(pf).ScaledBy(0.5)
		c0 := ps.ClosestPointOnLine(pt, axis)
		ct := mid.Minus(c0).ScaledBy(1 / (w * w)).Plus(c0)
		if ps.Equals(pf) {
			ps = c0
			ct = c0
			pf = c0
		}
		s.Ctrl[i][0] = ps.Plus(axis.ScaledBy(dists))
		s.Ctrl[i][1] = ct.Plus(axis.ScaledBy((dists + distf) / 2))
		s.Ctrl[i][2] = pf.Plus(axis.ScaledBy(distf))
		s.Weight[i][0] = sb.Weight[i]
		s.Weight[i][1] = sb.Weight[i] * w
		s.Weight[i][2] = sb.Weight[i]
	}
	return s
}

// WrapSymmetric brings v into (-n/2, n/2] by whole periods of n; what is
// infinite has no place there, and comes back as NaN.
func WrapSymmetric(v, n float64) float64 {
	if math.Abs(v) > 16*n {
		// Taken away one at a time, the periods would never end for a
		// number that one is lost in. Nearer ones keep the last bits that
		// the subtractions give, which goldens record.
		v = math.Remainder(v, n)
	}
	for v > n/2 {
		v -= n
	}
	for v <= -n/2 {
		v += n
	}
	return v
}

// OriginFor is the Origin of surface i of the surfaces group g made:
// bit 30 set, which no entity handle a sketch makes has, then the
// group's handle and i.
func OriginFor(g uint32, i int) uint32 {
	return 1<<30 | (g&0x3fff)<<16 | uint32(i)&0xffff
}

// FromTransformationOf produces a transformed copy of the surface.
func FromTransformationOf(a *SSurface, t geom.Vector, q geom.Quaternion, scale float64, includingTrims bool) SSurface {
	needRotate := !(q.X == 0 && q.Y == 0 && q.Z == 0 && q.W == 1)
	needTranslate := !(t.X == 0 && t.Y == 0 && t.Z == 0)
	needScale := scale != 1

	transform := func(v geom.Vector) geom.Vector {
		if needScale {
			v = v.ScaledBy(scale)
		}
		if needRotate {
			v = q.Rotate(v)
		}
		if needTranslate {
			v = v.Plus(t)
		}
		return v
	}

	s := SSurface{
		H:             a.H,
		Color:         a.Color,
		Face:          a.Face,
		Origin:        a.Origin,
		Sheet:         a.Sheet,
		SnapToTrims:   a.SnapToTrims,
		AvoidFlatEars: a.AvoidFlatEars,
		DegM:          a.DegM,
		DegN:          a.DegN,
	}
	for i := 0; i <= MaxDegree; i++ {
		for j := 0; j <= MaxDegree; j++ {
			s.Ctrl[i][j] = transform(a.Ctrl[i][j])
			s.Weight[i][j] = a.Weight[i][j]
		}
	}

	if includingTrims {
		for _, stb := range a.Trim {
			stb.StartP = transform(stb.StartP)
			stb.FinishP = transform(stb.FinishP)
			s.Trim = append(s.Trim, stb)
		}
		s.TrimBuilt = a.TrimBuilt
	}

	if scale < 0 {
		// If we mirror every surface of a shell, then it will end up inside
		// out. So fix that here.
		s.Reverse()
	}
	return s
}

// forgetGuess drops the closest-point guess (Cached) a projection left.
// Newton started from it can settle on another point within the
// tolerance, so a mesh or a Boolean of a surface projected before would
// differ from one of the same surface made afresh: a solid kept by the
// solid cache and meshed again, or used as an operand again, would not
// be the solid regenerated.
func (s *SSurface) forgetGuess() { s.Cached = geom.Point2d{} }

// forgetGuesses drops every surface's closest-point guess (see
// SSurface.forgetGuess).
func (s *SShell) forgetGuesses() {
	for i := range s.Surface {
		s.Surface[i].forgetGuess()
	}
}

// ClosestPointTo finds the (u, v) of the point on the surface closest
// to p. With mustConverge the Newton refinement starts from the last
// result, is given more iterations, and stops once it reaches p.
func (s *SSurface) ClosestPointTo(p geom.Vector, puv *geom.Point2d, mustConverge bool) {
	s.ClosestPointToUV(p, &puv.U, &puv.V, mustConverge)
}

// ClosestPointToUV is ClosestPointTo returning u and v separately.
func (s *SSurface) ClosestPointToUV(p geom.Vector, u, v *float64, mustConverge bool) {
	// A few special cases first; when control points are coincident the
	// derivative goes to zero at the control points, and would result in
	// nonconvergence. We avoid that here, and also guarantee a consistent
	// (u, v) (of the infinitely many possible in one parameter).
	if p.Equals(s.Ctrl[0][0]) {
		*u, *v = 0, 0
		return
	}
	if p.Equals(s.Ctrl[s.DegM][0]) {
		*u, *v = 1, 0
		return
	}
	if p.Equals(s.Ctrl[s.DegM][s.DegN]) {
		*u, *v = 1, 1
		return
	}
	if p.Equals(s.Ctrl[0][s.DegN]) {
		*u, *v = 0, 1
		return
	}

	// And planes are trivial, so don't waste time iterating over those.
	if orig, bu, bv, ok := s.planeBasis(); ok {
		n := bu.Cross(bv)
		dp := p.Minus(orig)
		if math.Abs(bu.Dot(bv)) > 1e-12*bu.Magnitude()*bv.Magnitude() {
			// Axes not square to each other, as on the side of a
			// leaning prism: solve dp = u bu + v bv, through the
			// vectors in the plane square to each axis.
			tx, ty := bv.Cross(n), n.Cross(bu)
			*u = dp.Dot(tx) / bu.Dot(tx)
			*v = dp.Dot(ty) / bv.Dot(ty)
			return
		}
		ty := n.Cross(bu).ScaledBy(1.0 / bu.MagSquared())
		tx := bv.Cross(n).ScaledBy(1.0 / bv.MagSquared())

		*u = dp.Dot(bu) / tx.MagSquared()
		*v = dp.Dot(bv) / ty.MagSquared()
		return
	}

	// Try whatever the previous guess was. This is likely to do something
	// good if we're working our way along a curve or something else where
	// we project successive points that are close to each other; something
	// like a 20% speedup empirically.
	if mustConverge && !s.noCache {
		ut, vt := s.Cached.U, s.Cached.V
		if s.closestPointNewton(p, &ut, &vt, mustConverge) {
			*u, *v = ut, vt
			s.Cached = geom.Point2d{U: ut, V: vt}
			return
		}
	}

	// Search for a reasonable initial guess
	minDist := veryPositive
	res := s.guessResolution()
	pts := s.guessPoints()
	for i := range res {
		for j := range res {
			tryu, tryv := guessU(i, res), guessU(j, res)

			var tryp geom.Vector
			if pts != nil {
				tryp = pts[i*res+j]
			} else {
				tryp = s.PointAt(tryu, tryv)
			}
			d := tryp.Minus(p).Magnitude()
			if d < minDist {
				*u = tryu
				*v = tryv
				minDist = d
			}
		}
	}

	if s.closestPointNewton(p, u, v, mustConverge) || mustConverge && s.closestPointRestarts(p, u, v) {
		if !s.noCache {
			s.Cached = geom.Point2d{U: *u, V: *v}
		}
		return
	}

	// If we failed to converge, then at least don't return NaN.
	if isReasonable(*u) || isReasonable(*v) {
		*u, *v = 0, 0
	}
}

// closestPointRestarts looks again for the closest point to p, which
// Newton's method from the nearest point of the guess grid missed: on a
// patch that folds back on itself, as a sweep's round a bend tighter
// than its profile, the surface passes near a point of its own edge
// inside the square, and the iteration stalls there. It starts again
// from the next nearest grid points and from the square's corners and
// the middles of its sides, and reports whether one reached p. When
// none does, (u, v) is the nearest point any reached, the same whatever
// the search started from, so that the trims and the mesh, which look
// for one point twice, find one place for it.
func (s *SSurface) closestPointRestarts(p geom.Vector, u, v *float64) bool {
	type start struct{ u, v, d float64 }
	res := s.guessResolution()
	pts := s.guessPoints()
	// The nearest grid points in order, earlier ones first among equals,
	// as a stable sort of them all would give: a sort of the whole grid
	// for the dozen used was a third of a Boolean's time where many
	// points lie off their patch (two mating threads' flanks). The
	// nearest of all was tried already.
	const tries = 12
	var nearest [tries + 1]start
	n := 0
	for i := range res {
		for j := range res {
			su, sv := guessU(i, res), guessU(j, res)
			var q geom.Vector
			if pts != nil {
				q = pts[i*res+j]
			} else {
				q = s.PointAt(su, sv)
			}
			d := q.Minus(p).Magnitude()
			if n == len(nearest) && cmp.Compare(d, nearest[n-1].d) >= 0 {
				continue
			}
			if n < len(nearest) {
				n++
			}
			k := n - 1
			for ; k > 0 && cmp.Compare(d, nearest[k-1].d) < 0; k-- {
				nearest[k] = nearest[k-1]
			}
			nearest[k] = start{su, sv, d}
		}
	}
	var buf [tries + 8]start
	starts := append(buf[:0], nearest[1:n]...)
	for _, c := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {0.5, 0}, {0.5, 1}, {0, 0.5}, {1, 0.5}} {
		starts = append(starts, start{u: c[0], v: c[1]})
	}
	bu, bv := *u, *v
	best := s.PointAt(bu, bv).Minus(p).Magnitude()
	for _, st := range starts {
		tu, tv := st.u, st.v
		if s.closestPointNewton(p, &tu, &tv, true) {
			*u, *v = tu, tv
			return true
		}
		if d := s.PointAt(tu, tv).Minus(p).Magnitude(); d < best {
			bu, bv, best = tu, tv, d
		}
	}
	*u, *v = bu, bv
	return false
}

// closestPointNewton refines the guess (u, v) by Newton iteration,
// clamped to the unit square.
//
// A step depends on (u, v) alone, so once a step comes back to where it
// started, or to where the step before started, every step left repeats
// that cycle and its points have failed the test for p already: the
// iteration stops there with the (u, v) the remaining steps would have
// ended on. For a point off the surface, as a trim's chord points are by
// more than ratPolyEps, that is most of the steps a search makes.
func (s *SSurface) closestPointNewton(p geom.Vector, u, v *float64, mustConverge bool) bool {
	iters := 5
	if mustConverge {
		iters = 25
	}
	prevU, prevV := math.NaN(), math.NaN()
	for it := range iters {
		curU, curV := *u, *v
		var p0, tu, tv geom.Vector
		s.PointAndTangentsAt(*u, *v, &p0, &tu, &tv, true)
		if mustConverge {
			if p0.EqualsTol(p, ratPolyEps) {
				return true
			}
		}

		n := tu.Cross(tv)
		// since tu and tv may not be orthogonal, use y in place of v.
		// |y| = |v|sin(theta) where theta is the angle between tu and tv.
		ty := n.Cross(tu).ScaledBy(1.0 / tu.MagSquared())
		tx := tv.Cross(n).ScaledBy(1.0 / tv.MagSquared())

		// Project the point into a plane through p0, with basis tu, tv; a
		// second-order thing would converge faster but needs second
		// derivatives.
		dp := p.Minus(p0)
		du := dp.Dot(tx)
		dv := dp.Dot(ty)
		*u += du / tx.MagSquared()
		*v += dv / ty.MagSquared()

		if *u < 0.0 {
			*u = 0.0
		} else if *u > 1.0 {
			*u = 1.0
		}
		if *v < 0.0 {
			*v = 0.0
		} else if *v > 1.0 {
			*v = 1.0
		}

		if sameBits(*u, curU) && sameBits(*v, curV) {
			return false
		}
		if sameBits(*u, prevU) && sameBits(*v, prevV) {
			// An odd number of steps left ends on the other point.
			if (iters-1-it)%2 == 1 {
				*u, *v = curU, curV
			}
			return false
		}
		prevU, prevV = curU, curV
	}

	return false
}

// sameBits tells whether a and b are one float64 to the bit, so that a
// zero's sign tells two points apart as it would their next steps.
func sameBits(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b)
}

// PointOnCurve refines (*up, *vp), an initial guess, to where curve
// pierces the surface, by alternating Newton iterations: each finds
// where the curve's tangent line pierces the surface's tangent plane,
// then updates both the surface (u, v) and the curve parameter. If it
// doesn't converge, *up and *vp are left alone.
func (s *SSurface) PointOnCurve(curve *SBezier, up, vp *float64) {
	u, v := *up, *vp
	ps := s.PointAt(u, v)
	// Get initial guesses for t on the curve
	tCurve, _ := curve.ClosestPointTo(ps, false)
	if tCurve < 0.0 {
		tCurve = 0.0
	}
	if tCurve > 1.0 {
		tCurve = 1.0
	}

	for range 30 {
		// Approximate the surface by a plane
		var ps, tu, tv geom.Vector
		s.PointAndTangentsAt(u, v, &ps, &tu, &tv, true)
		n := tu.Cross(tv).WithMagnitude(1)

		// point on curve and tangent line direction
		pc := curve.PointAt(tCurve)
		tc := curve.TangentAt(tCurve)

		if ps.EqualsTol(pc, ratPolyEps) {
			*up = u
			*vp = v
			return
		}

		// pi is where the curve tangent line intersects the surface tangent plane
		var pi geom.Vector
		d := tc.Dot(n)
		if math.Abs(d) < 1e-10 { // parallel line and plane, guess the average rather than fail
			pi = pc.Plus(ps).ScaledBy(0.5)
		} else {
			pi = pc.Minus(tc.ScaledBy(pc.Minus(ps).Dot(n) / d))
		}

		// project the point onto the tangent plane and line
		{
			n := tu.Cross(tv)
			ty := n.Cross(tu).ScaledBy(1.0 / tu.MagSquared())
			tx := tv.Cross(n).ScaledBy(1.0 / tv.MagSquared())

			dp := pi.Minus(ps)
			du, dv := dp.Dot(tx), dp.Dot(ty)

			u += du / tx.MagSquared()
			v += dv / ty.MagSquared()
		}
		tCurve += pi.Minus(pc).Dot(tc) / tc.MagSquared()
		if tCurve < 0.0 {
			tCurve = 0.0
		}
		if tCurve > 1.0 {
			tCurve = 1.0
		}
	}
	// didn't converge (surface and curve intersecting)
}

// ContainsPlaneCurve returns true if the supplied exact curve lies
// entirely within the plane of this surface. Mirrors
// SSurface::ContainsPlaneCurve in srf/surfinter.cpp. Used by
// IntersectAgainst to detect trim curves that lie in a plane and
// can be added as exact intersection curves.
func (s *SSurface) ContainsPlaneCurve(sc *SCurve) bool {
	if s.DegM != 1 || s.DegN != 1 {
		return false
	}
	if !sc.IsExact {
		return false // we don't handle those (yet?)
	}

	p := s.Ctrl[0][0]
	n := s.NormalAt(0, 0).WithMagnitude(1)
	d := n.Dot(p)

	// check all control points on the curve
	for i := 0; i <= sc.Exact.Degree; i++ {
		if math.Abs(n.Dot(sc.Exact.Ctrl[i])-d) > lengthEps {
			return false
		}
	}
	return true
}

// CoincidentWithPlane reports whether the surface is a plane lying in
// the plane n. p = d.
func (s *SSurface) CoincidentWithPlane(n geom.Vector, d float64) bool {
	if s.DegM != 1 || s.DegN != 1 {
		return false
	}
	if math.Abs(n.Dot(s.Ctrl[0][0])-d) > lengthEps {
		return false
	}
	if math.Abs(n.Dot(s.Ctrl[0][1])-d) > lengthEps {
		return false
	}
	if math.Abs(n.Dot(s.Ctrl[1][0])-d) > lengthEps {
		return false
	}
	if math.Abs(n.Dot(s.Ctrl[1][1])-d) > lengthEps {
		return false
	}

	return true
}

// LineEntirelyOutsideBbox returns true if the line (a, b) does not
// cross the surface's bounding box.
func (s *SSurface) LineEntirelyOutsideBbox(a, b geom.Vector, asSegment bool) bool {
	var amax, amin geom.Vector
	s.AxisAlignedBounding(&amax, &amin)
	return lineOutsideBox(amax, amin, a, b, asSegment)
}

// WeightControlPoints multiplies each control point by its weight.
func (s *SSurface) WeightControlPoints() {
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			s.Ctrl[i][j] = s.Ctrl[i][j].ScaledBy(s.Weight[i][j])
		}
	}
}

// UnWeightControlPoints divides each control point by its weight.
func (s *SSurface) UnWeightControlPoints() {
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			s.Ctrl[i][j] = s.Ctrl[i][j].ScaledBy(1.0 / s.Weight[i][j])
		}
	}
}

// CopyRowOrCol copies row (or column) srcIJ of src into row thisIJ.
func (s *SSurface) CopyRowOrCol(row bool, thisIJ int, src *SSurface, srcIJ int) {
	if row {
		for j := 0; j <= s.DegN; j++ {
			s.Ctrl[thisIJ][j] = src.Ctrl[srcIJ][j]
			s.Weight[thisIJ][j] = src.Weight[srcIJ][j]
		}
	} else {
		for i := 0; i <= s.DegM; i++ {
			s.Ctrl[i][thisIJ] = src.Ctrl[i][srcIJ]
			s.Weight[i][thisIJ] = src.Weight[i][srcIJ]
		}
	}
}

// BlendRowOrCol sets row (or column) thisIJ to the average of row aIJ
// of a and row bIJ of b.
func (s *SSurface) BlendRowOrCol(row bool, thisIJ int, a *SSurface, aIJ int, b *SSurface, bIJ int) {
	if row {
		for j := 0; j <= s.DegN; j++ {
			c := a.Ctrl[aIJ][j].Plus(b.Ctrl[bIJ][j])
			w := a.Weight[aIJ][j] + b.Weight[bIJ][j]
			s.Ctrl[thisIJ][j] = c.ScaledBy(0.5)
			s.Weight[thisIJ][j] = w / 2
		}
	} else {
		for i := 0; i <= s.DegM; i++ {
			c := a.Ctrl[i][aIJ].Plus(b.Ctrl[i][bIJ])
			w := a.Weight[i][aIJ] + b.Weight[i][bIJ]
			s.Ctrl[i][thisIJ] = c.ScaledBy(0.5)
			s.Weight[i][thisIJ] = w / 2
		}
	}
}

// SplitInHalf splits the surface at u = 0.5 (byU) or v = 0.5 into sa
// and sb, by de Casteljau's algorithm in projective space. Only the
// control net of sa and sb is written.
func (s *SSurface) SplitInHalf(byU bool, sa, sb *SSurface) {
	sa.DegM, sb.DegM = s.DegM, s.DegM
	sa.DegN, sb.DegN = s.DegN, s.DegN
	sa.Tol, sb.Tol = s.Tol, s.Tol

	deg, lines := s.DegN, s.DegM
	if byU {
		deg, lines = s.DegM, s.DegN
	}
	// Each line across the split is a curve of degree deg, worked on as
	// points (w*x, w*y, w*z) and weights w.
	var p [MaxDegree + 1]geom.Vector
	var w [MaxDegree + 1]float64
	for l := 0; l <= lines; l++ {
		for k := 0; k <= deg; k++ {
			i, j := l, k
			if byU {
				i, j = k, l
			}
			p[k] = s.Ctrl[i][j].ScaledBy(s.Weight[i][j])
			w[k] = s.Weight[i][j]
		}
		set := func(dst *SSurface, k int, q geom.Vector, wq float64) {
			i, j := l, k
			if byU {
				i, j = k, l
			}
			dst.Ctrl[i][j] = q.ScaledBy(1.0 / wq)
			dst.Weight[i][j] = wq
		}
		set(sa, 0, p[0], w[0])
		set(sb, deg, p[deg], w[deg])
		for r := 1; r <= deg; r++ {
			for k := 0; k+r <= deg; k++ {
				p[k] = p[k].Plus(p[k+1]).ScaledBy(0.5)
				w[k] = (w[k] + w[k+1]) / 2
			}
			set(sa, r, p[0], w[0])
			set(sb, deg-r, p[deg-r], w[deg-r])
		}
	}
}

// DepartureFromCoplanar is how far the control points stray from the
// plane through three of them, chosen far apart.
func (s *SSurface) DepartureFromCoplanar() float64 {
	ib, jb, ic, jc := 0, 0, 0, 0

	// Grab three points to define a plane; first choose (0, 0) arbitrarily.
	ia, ja := 0, 0
	// Then the point farthest from pt a.
	best := veryNegative
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			if i == ia && j == ja {
				continue
			}

			dist := s.Ctrl[i][j].Minus(s.Ctrl[ia][ja]).Magnitude()
			if dist > best {
				best = dist
				ib, jb = i, j
			}
		}
	}
	// Then biggest magnitude of ab cross ac.
	best = veryNegative
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			if i == ia && j == ja {
				continue
			}
			if i == ib && j == jb {
				continue
			}

			mag := s.Ctrl[ia][ja].Minus(s.Ctrl[ib][jb]).Cross(
				s.Ctrl[ia][ja].Minus(s.Ctrl[i][j])).Magnitude()
			if mag > best {
				best = mag
				ic, jc = i, j
			}
		}
	}

	n := s.Ctrl[ia][ja].Minus(s.Ctrl[ib][jb]).Cross(
		s.Ctrl[ia][ja].Minus(s.Ctrl[ic][jc]))
	n = n.WithMagnitude(1)
	d := s.Ctrl[ia][ja].Dot(n)

	// Finally, calculate the deviation from each point to the plane.
	farthest := veryNegative
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			dist := math.Abs(n.Dot(s.Ctrl[i][j]) - d)
			if dist > farthest {
				farthest = dist
			}
		}
	}
	return farthest
}

// PointIntersectingLine refines (u, v) by Newton's method to where the
// line through p0 and p1 meets the surface, trying the surface's edge
// if that fails.
func (s *SSurface) PointIntersectingLine(p0, p1 geom.Vector, u, v *float64) bool {
	for range 20 {
		var p, tu, tv geom.Vector
		s.PointAndTangentsAt(*u, *v, &p, &tu, &tv, true)

		n := tu.Cross(tv).WithMagnitude(1)
		d := p.Dot(n)

		pi, parallel := geom.AtIntersectionOfPlaneAndLineParallel(n, d, p0, p1)
		if parallel {
			break
		}

		// Check for convergence - success exits
		if pi.EqualsTol(p, ratPolyEps) {
			return true
		}

		n = tu.Cross(tv)
		ty := n.Cross(tu).ScaledBy(1.0 / tu.MagSquared())
		tx := tv.Cross(n).ScaledBy(1.0 / tv.MagSquared())

		// Adjust our guess and iterate
		dp := pi.Minus(p)
		du, dv := dp.Dot(tx), dp.Dot(ty)
		*u += du / tx.MagSquared()
		*v += dv / ty.MagSquared()
	}
	// Lets try the edge of the surface against the line before giving up
	curve := SBezier{Degree: 1}
	curve.Ctrl[0], curve.Weight[0] = p0, 1.0
	curve.Ctrl[1], curve.Weight[1] = p1, 1.0
	return s.EdgeCurveIntersection(u, v, &curve)
}

// EdgeCurveIntersection is a fallback for PointIntersectingLine: tries
// to intersect the line with the boundary curve of the surface.
func (s *SSurface) EdgeCurveIntersection(u, v *float64, curve *SBezier) bool {
	p := s.PointAt(*u, *v)
	var edge SBezier
	degm := s.DegM
	degn := s.DegN
	if math.Abs(*u-0.5) > math.Abs(*v-0.5) {
		if *u < 0.5 {
			for n := 0; n <= degn; n++ {
				edge.Ctrl[n] = s.Ctrl[0][n]
				edge.Weight[n] = s.Weight[0][n]
			}
			edge.Degree = degn
			if edge.PointOnNonparallelCurve(curve, &p) {
				if tv, _ := edge.ClosestPointTo(p, true); true {
					*v = tv
					*u = 0.0
					return true
				}
			}
		} else {
			for n := 0; n <= degn; n++ {
				edge.Ctrl[n] = s.Ctrl[degm][n]
				edge.Weight[n] = s.Weight[degm][n]
			}
			edge.Degree = degn
			if edge.PointOnNonparallelCurve(curve, &p) {
				if tv, _ := edge.ClosestPointTo(p, true); true {
					*v = tv
					*u = 1.0
					return true
				}
			}
		}
	} else {
		if *v < 0.5 {
			for n := 0; n <= degm; n++ {
				edge.Ctrl[n] = s.Ctrl[n][0]
				edge.Weight[n] = s.Weight[n][0]
			}
			edge.Degree = degm
			if edge.PointOnNonparallelCurve(curve, &p) {
				if tv, _ := edge.ClosestPointTo(p, true); true {
					*u = tv
					*v = 0.0
					return true
				}
			}
		} else {
			for n := 0; n <= degm; n++ {
				edge.Ctrl[n] = s.Ctrl[n][degn]
				edge.Weight[n] = s.Weight[n][degn]
			}
			edge.Degree = degm
			if edge.PointOnNonparallelCurve(curve, &p) {
				if tv, _ := edge.ClosestPointTo(p, true); true {
					*u = tv
					*v = 1.0
					return true
				}
			}
		}
	}
	return false
}

func STrimByEntireCurveFromShell(shell *SShell, hsc core.HSCurve, backwards bool) STrimBy {
	stb := STrimBy{Curve: hsc, Backwards: backwards, Start: 0, Finish: 1}
	if shell == nil {
		return stb
	}
	sc := shell.FindCurve(hsc)
	if sc == nil || len(sc.Points) == 0 {
		return stb
	}
	if backwards {
		// Start = last point, Finish = first point.
		stb.StartP = sc.Points[len(sc.Points)-1].P
		stb.FinishP = sc.Points[0].P
	} else {
		stb.StartP = sc.Points[0].P
		stb.FinishP = sc.Points[len(sc.Points)-1].P
	}
	return stb
}

// uvStepToward returns the (du, dv) that moves srf's point at (u, v) by
// dp, to first order.
func uvStepToward(tu, tv, dp geom.Vector) (du, dv float64) {
	n := tu.Cross(tv)
	ty := n.Cross(tu).ScaledBy(1.0 / tu.MagSquared())
	tx := tv.Cross(n).ScaledBy(1.0 / tv.MagSquared())
	return dp.Dot(tx) / tx.MagSquared(), dp.Dot(ty) / ty.MagSquared()
}

// PointOnSurfaces refines (*up, *vp) on s so that the point also lies
// on s1 and s2.
func (s *SSurface) PointOnSurfaces(s1, s2 *SSurface, up, vp *float64) {
	u := [3]float64{*up, 0, 0}
	v := [3]float64{*vp, 0, 0}
	srf := [3]*SSurface{s, s1, s2}

	// Get initial guesses for (u, v) in the other surfaces
	p := s.PointAt(u[0], v[0])
	srf[1].ClosestPointToUV(p, &u[1], &v[1], false)
	srf[2].ClosestPointToUV(p, &u[2], &v[2], false)

	for range 20 {
		// Approximate each surface by a plane
		var pj, tu, tv, n [3]geom.Vector
		var d [3]float64
		for j := range 3 {
			srf[j].PointAndTangentsAt(u[j], v[j], &pj[j], &tu[j], &tv[j], true)
			n[j] = tu[j].Cross(tv[j]).WithMagnitude(1)
			d[j] = n[j].Dot(pj[j])
		}

		// If a = b and b = c, then does a = c? No, it doesn't.
		if pj[0].EqualsTol(pj[1], ratPolyEps) &&
			pj[1].EqualsTol(pj[2], ratPolyEps) &&
			pj[2].EqualsTol(pj[0], ratPolyEps) {
			*up = u[0]
			*vp = v[0]
			return
		}

		pi, parallel := geom.AtIntersectionOfThreePlanes(n[0], d[0], n[1], d[1], n[2], d[2])
		if parallel { // lets try something else for parallel planes
			pi = pj[0].Plus(pj[1]).Plus(pj[2]).ScaledBy(1.0 / 3.0)
		}

		for j := range 3 {
			du, dv := uvStepToward(tu[j], tv[j], pi.Minus(pj[j]))
			u[j] += du
			v[j] += dv
		}
	}
	// It didn't converge (three surfaces intersecting): *up and *vp are
	// left unchanged.
}

// ClosestPointOnThisAndSurface returns the point on the intersection of
// s and srf2 closest to p.
func (s *SSurface) ClosestPointOnThisAndSurface(srf2 *SSurface, p geom.Vector) geom.Vector {
	var puv [2]geom.Point2d
	srf := [2]*SSurface{s, srf2}

	for j := range 2 {
		srf[j].ClosestPointTo(p, &puv[j], false)
	}

	for range 10 {
		var tu, tv, cp, n [2]geom.Vector
		var d [2]float64

		for j := range 2 {
			srf[j].PointAndTangentsAt(puv[j].U, puv[j].V, &cp[j], &tu[j], &tv[j], true)

			n[j] = tu[j].Cross(tv[j]).WithMagnitude(1)
			d[j] = n[j].Dot(cp[j])
		}

		if cp[0].EqualsTol(cp[1], ratPolyEps) {
			break
		}

		p0 := geom.AtIntersectionOfTwoPlanes(n[0], d[0], n[1], d[1])
		dp := n[0].Cross(n[1])

		pc := p.ClosestPointOnLine(p0, dp)

		// Adjust our guess and iterate
		for j := range 2 {
			du, dv := uvStepToward(tu[j], tv[j], pc.Minus(cp[j]))
			puv[j].U += du
			puv[j].V += dv
		}
	}

	// If this converged, then the two points are actually equal.
	return srf[0].PointAtUv(puv[0]).Plus(srf[1].PointAtUv(puv[1])).ScaledBy(0.5)
}
