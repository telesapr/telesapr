package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// Class is the relationship between a curve/edge and a face of the shell.
// Used during boolean CSG to determine whether a curve lies inside,
// outside, or coincident with the shell's volume.
type Class int

const (
	// SurfInside: edge lies inside the shell (ray goes into material).
	SurfInside Class = iota
	// SurfOutside: edge lies outside the shell (ray leaves material).
	SurfOutside
	// SurfCoincSame: edge is coincident with shell surface, same normal.
	SurfCoincSame
	// SurfCoincOpp: edge is coincident with shell surface, opposite normal.
	SurfCoincOpp
)

// DotProductTol is the direction-cosine tolerance used to decide
// whether two normals are perpendicular (in shell classification).
const DotProductTol = 1e-5

// randomTable holds 8 deterministic "random" direction vectors for
// raycasting fallback. Used to pick a new direction when a ray
// happens to lie exactly on an edge of the shell.
var randomTable = [8]float64{1.278, 5.0103, 9.427, -2.331, 7.13, 2.954, 5.034, -4.777}

// ClassifyRegion decides whether an edge lies inside or outside the
// shell at a point of contact, based on the relationship between
// three normals: the edge's normal, the intersecting surface's
// normal, and the shell's face normal at that point.
func (s *SShell) ClassifyRegion(edgeN, interSurfN, edgeSurfN geom.Vector) Class {
	dot := interSurfN.DirectionCosineWith(edgeN)
	if math.Abs(dot) < DotProductTol {
		if interSurfN.Dot(edgeSurfN) > 0 {
			return SurfCoincSame
		}
		return SurfCoincOpp
	}
	if dot > 0 {
		return SurfOutside
	}
	return SurfInside
}

// ProbeTangentFace probes a face that meets the surface being
// classified tangentially at a point. Returns the signed deviation
// of the face from the surface's tangent plane, measured along nu.
// f points into the face perpendicular to the edge. flat reports
// whether the deviation is below numerical noise.
func ProbeTangentFace(srf *SSurface, p, interEdgeN, nu geom.Vector, f *geom.Vector, flat *bool) float64 {
	c00 := srf.Ctrl[0][0]
	cm0 := srf.Ctrl[srf.DegM][0]
	c0n := srf.Ctrl[0][srf.DegN]
	cmn := srf.Ctrl[srf.DegM][srf.DegN]
	size := geom.Max(geom.Max((cm0.Minus(c00)).Magnitude(), (c0n.Minus(c00)).Magnitude()),
		(cmn.Minus(c00)).Magnitude())
	*f = interEdgeN.ScaledBy(-1).WithMagnitude(geom.Max(size/20, lengthEps*100))
	var fuv geom.Point2d
	srf.ClosestPointTo(p.Plus(*f), &fuv, false)
	dev := srf.PointAt(fuv.U, fuv.V).Minus(p).Dot(nu)
	*flat = math.Abs(dev) < geom.Max(lengthEps, 1e-3*f.Magnitude())
	return dev
}

// tangentDeviation is ProbeTangentFace for a face of the other shell
// tangent at p to own, the surface being classified: how far the face
// strays from own along nu a step f into the face, and whether that is
// nothing. own itself may curve away from the plane both are tangent to
// there, as a cutter's round side does from the flat top it is tangent
// to along the top's edge: against that plane the top is flat, and was
// taken for lying on the cutter's side, though it leaves it at once.
func tangentDeviation(own, srf *SSurface, p, interEdgeN, nu geom.Vector) (f geom.Vector, dev float64, flat bool) {
	dev = ProbeTangentFace(srf, p, interEdgeN, nu, &f, &flat)
	if own == nil {
		return f, dev, flat
	}
	if !flat && coincidesWith(own, srf, p, f) {
		return f, dev, true
	}
	if own.isPlane() {
		return f, dev, flat
	}
	// The step is shortened until own's patch reaches as far; one that
	// has no such step to show is taken for its tangent plane.
	for step, n := f, 0; n < 6; step, n = step.ScaledBy(0.5), n+1 {
		var ouv, suv geom.Point2d
		own.ClosestPointTo(p.Plus(step), &ouv, false)
		q := own.PointAtUv(ouv)
		if q.Minus(p).Dot(step) < 0.75*step.MagSquared() {
			continue
		}
		srf.ClosestPointTo(q, &suv, false)
		off := srf.PointAtUv(suv).Minus(q)
		d := off.Dot(nu)
		if off.Magnitude() > 1.1*math.Abs(d)+lengthEps {
			// The face's nearest point is on its edge, beside q.
			continue
		}
		return f, d, math.Abs(d) < geom.Max(lengthEps, 1e-3*step.Magnitude())
	}
	return f, dev, flat
}

// isPlane tells whether s is a flat patch: a bilinear one whose fourth
// corner is in the plane of the others, as a loft's twisted side's isn't.
func (s *SSurface) isPlane() bool {
	pl := planeOf(s)
	return pl.ok && math.Abs(s.PointAt(1, 0).Minus(pl.p).Dot(pl.n)) < lengthEps &&
		math.Abs(s.PointAt(0, 1).Minus(pl.p).Dot(pl.n)) < lengthEps
}

// ClassifyEdge decides whether an edge (ea, eb) of a shell lies
// inside, outside, or coincident with the shell, in two directions
// (indir / outdir). The point p is on the edge, and edge_n_in /
// edge_n_out are the edge's outward normals in the two directions.
//
// Returns true on success (which is essentially always; failures
// fall back to SURF_OUTSIDE).
func (s *SShell) ClassifyEdge(indir, outdir *Class, ea, eb, p, edgeNIn, edgeNOut, surfN geom.Vector) bool {
	return s.classifyEdgeOn(nil, trimCurves{}, indir, outdir, ea, eb, p, edgeNIn, edgeNOut, surfN)
}

// coincidesWith reports whether the point of srf a step f from p, where
// ProbeTangentFace looks, lies on own, the surface being classified: a
// face of the other shell tangent to it at p that is the same surface
// there, as a pin's side in a bore of its radius, not one that only
// touches it (roadmap K3). Its deviation from own's tangent plane is
// the curvature both share, which ProbeTangentFace takes for a side.
func coincidesWith(own, srf *SSurface, p, f geom.Vector) bool {
	var fuv, ouv geom.Point2d
	srf.ClosestPointTo(p.Plus(f), &fuv, false)
	q := srf.PointAt(fuv.U, fuv.V)
	own.ClosestPointTo(q, &ouv, false)
	tol := own.Tol.ChordTolMm()/snapPlaneDiv + lengthEps
	return own.PointAt(ouv.U, ouv.V).Minus(q).Magnitude() < tol
}

// trimCurves is where the curves the operands' trims name are found while
// a Boolean is made: into is the shell it is made into, which holds them
// split, and sha and shb the operands, which hold their surfaces.
type trimCurves struct {
	into, sha, shb *SShell
	// grazes is set where the sides of an edge were told by the tangent
	// planes of the faces it lies on (tangentSides), if not nil.
	grazes *bool
}

// classifyEdgeOn is ClassifyEdge for an edge of own, the surface being
// classified, if known: a curved face of the other shell lying on own
// is then coincident with it, not inside or outside.
func (s *SShell) classifyEdgeOn(own *SSurface, tc trimCurves, indir, outdir *Class, ea, eb, p, edgeNIn, edgeNOut, surfN geom.Vector) bool {
	// 1. Edge-on-edge check.
	edgeInters := 0
	var interSurfN [2]geom.Vector
	var interEdgeN [2]geom.Vector
	var interSrf [2]*SSurface
	var buf [16]int
	tol := lyingTol(own)
	near := s.surfacesNearWithin(ea, eb, tol, buf[:])
	onEdge := func(se *SEdge) bool {
		return (ea.EqualsTol(se.A, tol) && eb.EqualsTol(se.B, tol)) ||
			(eb.EqualsTol(se.A, tol) && ea.EqualsTol(se.B, tol)) ||
			p.OnLineSegment(se.A, se.B, tol)
	}
	for _, i := range near {
		srf := &s.Surface[i]
		for j := range srf.Edges.Edges {
			se := &srf.Edges.Edges[j]
			if onEdge(se) {
				if edgeInters < 2 {
					var pm geom.Point2d
					srf.ClosestPointTo(p, &pm, false)
					interSurfN[edgeInters] = srf.NormalAt(pm.U, pm.V)
					interEdgeN[edgeInters] = interSurfN[edgeInters].Cross(se.B.Minus(se.A))
					interSrf[edgeInters] = srf
				}
				edgeInters++
			}
		}
	}

	if edgeInters == 2 && own != nil && !own.isPlane() {
		// The faces either side of the edge lie on the surface being
		// classified (a pin's side across its seam, in a bore of its
		// radius): the regions either side are coincident with them. A
		// flat one has no curved face on it, only tangent to it along the
		// edge, which a step of a quarter of a short edge doesn't show.
		// The edge's normals, taken along chords in the surface's
		// parameters, dip off a curved surface by its curvature, and the
		// tests below would take that dip for a side (roadmap K3).
		step := func(i int) geom.Vector {
			return interEdgeN[i].ScaledBy(-1).WithMagnitude(max(ea.Minus(eb).Magnitude()/4, lengthEps*100))
		}
		// The faces are one smooth surface across the edge (their normals
		// agree), and the one that runs on into the classified patch lies
		// on it; the other runs past the patch's edge, where no region of
		// the patch is kept.
		smooth := interSurfN[0].DirectionCosineWith(interSurfN[1]) > 1-DotProductTol
		if smooth && (coincidesWith(own, interSrf[0], p, step(0)) || coincidesWith(own, interSrf[1], p, step(1))) {
			c := SurfCoincOpp
			if surfN.Dot(interSurfN[0]) > 0 {
				c = SurfCoincSame
			}
			*indir, *outdir = c, c
			// One of them on own's very cylinder or cone, the other a face
			// tangent to it along the edge, leaving it.
			if exact0, exact1 := sameExactSurface(own, interSrf[0]), sameExactSurface(own, interSrf[1]); exact0 != exact1 {
				i := 0
				if exact1 {
					i = 1
				}
				s.classifyPastTangent(own, interEdgeN[i], indir, outdir, ea, eb, p, edgeNIn, edgeNOut)
			}
			return true
		}
		// One curved face at the edge lies on the surface being classified
		// and the other doesn't, as a seat's sphere and the block's top at
		// its rim where a ball of its radius stands in it: the side that
		// runs onto that face is coincident with it, and the other is
		// classified against the other face. Taken as the tangent case
		// below, the edge's normal dips off a sphere by its curvature, past
		// the tangency test, and both sides read as outside. A face on
		// own's very cylinder, cone or surface turned about its axis
		// (sameExactSurface) lies on it however far it runs, and is not
		// probed a step along: the end cap of a loop revolved past half a
		// turn meets the other's patch across its middle, and a step of a
		// quarter of the edge ran off the patch, its closest point held at
		// the patch's side, and the face was taken for one that only
		// touches (roadmap K3, 2026-11-29).
		if !smooth {
			for i := range 2 {
				same := sameExactSurface(own, interSrf[i])
				if !isSpherePatch(interSrf[i]) && !same {
					continue
				}
				if !same && !coincidesWith(own, interSrf[i], p, step(i)) {
					continue
				}
				en := [2]geom.Vector{edgeNIn, edgeNOut}
				dirs := [2]*Class{indir, outdir}
				for d := range 2 {
					if en[d].Dot(interEdgeN[i]) < 0 {
						*dirs[d] = SurfCoincOpp
						if surfN.Dot(interSurfN[i]) > 0 {
							*dirs[d] = SurfCoincSame
						}
						continue
					}
					*dirs[d] = s.ClassifyRegion(en[d], interSurfN[1-i], surfN)
				}
				return true
			}
		}
	}
	if edgeInters == 2 {
		// Two faces meet at the shell's edge. Classify each side, in own's
		// tangent plane: edgeNOut, taken along a chord in own's parameters,
		// dips off a curved patch by more than the tangency test allows.
		var dotp [2]float64
		tOut := eb.Minus(ea).Cross(surfN)
		if tOut.Dot(edgeNOut) < 0 {
			tOut = tOut.ScaledBy(-1)
		}
		for i := range 2 {
			dotp[i] = tOut.DirectionCosineWith(interSurfN[i])
		}
		// Put the more-aligned face first.
		if math.Abs(dotp[1]) < DotProductTol {
			dotp[0], dotp[1] = dotp[1], dotp[0]
			interSurfN[0], interSurfN[1] = interSurfN[1], interSurfN[0]
			interEdgeN[0], interEdgeN[1] = interEdgeN[1], interEdgeN[0]
			interSrf[0], interSrf[1] = interSrf[1], interSrf[0]
		}
		towards0 := SurfCoincOpp
		if surfN.Dot(interSurfN[0]) > 0 {
			towards0 = SurfCoincSame
		}
		// Face 0 tangent, face 1 not tangent: probe face 0.
		if math.Abs(dotp[0]) < DotProductTol && math.Abs(dotp[1]) >= DotProductTol {
			if _, dev, flat := tangentDeviation(own, interSrf[0], p, interEdgeN[0], surfN.WithMagnitude(1)); !flat {
				if dev*surfN.Dot(interSurfN[0]) > 0 {
					towards0 = SurfInside
				} else {
					towards0 = SurfOutside
				}
			}
		}
		// Both faces tangent: probe each.
		if math.Abs(dotp[0]) < DotProductTol && math.Abs(dotp[1]) < DotProductTol {
			var f [2]geom.Vector
			var dev [2]float64
			var flat [2]bool
			nu := surfN.WithMagnitude(1)
			for i := range 2 {
				f[i], dev[i], flat[i] = tangentDeviation(own, interSrf[i], p, interEdgeN[i], nu)
			}
			dirs := [2]*Class{indir, outdir}
			en := [2]geom.Vector{edgeNIn, edgeNOut}
			for s := range 2 {
				best := -1
				for i := range 2 {
					if f[i].Dot(en[s]) <= 0 {
						continue
					}
					if best < 0 || math.Abs(dev[i]) < math.Abs(dev[best]) {
						best = i
					}
				}
				switch {
				case best >= 0 && flat[best]:
					if surfN.Dot(interSurfN[best]) > 0 {
						*dirs[s] = SurfCoincSame
					} else {
						*dirs[s] = SurfCoincOpp
					}

				case best >= 0:
					if dev[best]*surfN.Dot(interSurfN[best]) > 0 {
						*dirs[s] = SurfInside
					} else {
						*dirs[s] = SurfOutside
					}

				default:
					nr := 0
					if math.Abs(dev[1]) < math.Abs(dev[0]) {
						nr = 1
					}
					material := (dev[1-nr]-dev[nr])*surfN.Dot(interSurfN[nr]) < 0
					if material {
						*dirs[s] = SurfOutside
					} else {
						*dirs[s] = SurfInside
					}
				}
			}
			return true
		}
		// Five cases of two intersections, which need towards0: for a
		// tangent cutter (boolean_tangent_crossing) it is the only
		// thing that tells the material side of the tangent face from
		// the void side; without it every chain on the cutter
		// classifies as SurfOutside and is discarded.
		dirs := [2]*Class{indir, outdir}
		switch {
		case math.Abs(dotp[0]) < DotProductTol && dotp[1] > DotProductTol:
			if edgeNOut.Dot(interEdgeN[0]) > 0 {
				*dirs[0] = towards0
				*dirs[1] = SurfOutside
			} else {
				*dirs[0] = SurfInside
				*dirs[1] = towards0
			}

		case math.Abs(dotp[0]) < DotProductTol && dotp[1] < -DotProductTol:
			if edgeNOut.Dot(interEdgeN[0]) > 0 {
				*dirs[0] = towards0
				*dirs[1] = SurfInside
			} else {
				*dirs[0] = SurfOutside
				*dirs[1] = towards0
			}

		case dotp[0] > DotProductTol && dotp[1] > DotProductTol:
			*indir = SurfInside
			*outdir = SurfOutside

		case dotp[0] < -DotProductTol && dotp[1] < -DotProductTol:
			*indir = SurfOutside
			*outdir = SurfInside

		default:
			// Our edge is tangent to the shell at the shell's
			// edge: the two faces meeting at the shell's edge
			// lie on the same side of our surface, so the regions
			// on both sides of our edge get the same class.
			// That's outside the shell if the shell's edge is
			// convex, and inside if it's concave (reflex).
			// inter_edge_n[i] points away from face i's material,
			// so the shell's edge is convex iff face 1's material
			// direction lies behind face 0's plane.
			var c Class
			if interEdgeN[1].Dot(interSurfN[0]) > 0 {
				c = SurfOutside
			} else {
				c = SurfInside
			}
			*indir = c
			*outdir = c
		}
		return true
	}

	// 2. Knife-edge: more than two faces of the shell meet edge-on-edge
	// along the given edge. The faces along the knife divide the
	// directions perpendicular to the edge at p into sectors that are
	// alternately inside and outside the shell, so classify each side
	// of our edge against the face that lies angularly closest to it:
	// that face bounds the sector containing it, and its normal points
	// out of that sector iff the sector is outside the shell.
	if edgeInters >= 4 && edgeInters%2 == 0 {
		edgeD := eb.Minus(ea).WithMagnitude(1)
		en := [2]geom.Vector{edgeNIn, edgeNOut}
		var ep [2]geom.Vector
		var bestDot [2]float64
		var bestN [2]geom.Vector
		for i := range 2 {
			bestDot[i] = veryNegative
			ep[i] = en[i].Minus(edgeD.ScaledBy(en[i].Dot(edgeD))).WithMagnitude(1)
		}
		for _, i := range near {
			srf := &s.Surface[i]
			for j := range srf.Edges.Edges {
				se := &srf.Edges.Edges[j]
				if onEdge(se) {
					var pm geom.Point2d
					srf.ClosestPointTo(p, &pm, false)
					n := srf.NormalAt(pm.U, pm.V)
					f := se.B.Minus(se.A).Cross(n)
					f = f.Minus(edgeD.ScaledBy(f.Dot(edgeD)))
					if f.Magnitude() < lengthEps {
						continue
					}
					f = f.WithMagnitude(1)
					for k := range 2 {
						dot := ep[k].Dot(f)
						if dot > bestDot[k] {
							bestDot[k] = dot
							bestN[k] = n
						}
					}
				}
			}
		}
		dirs := [2]*Class{indir, outdir}
		for i := range 2 {
			dotn := en[i].DirectionCosineWith(bestN[i])
			if bestDot[i] > 0 && math.Abs(dotn) < DotProductTol {
				if surfN.Dot(bestN[i]) > 0 {
					*dirs[i] = SurfCoincSame
				} else {
					*dirs[i] = SurfCoincOpp
				}
			} else {
				if dotn > 0 {
					*dirs[i] = SurfOutside
				} else {
					*dirs[i] = SurfInside
				}
			}
		}
		return true
	}

	// 3. Edge-on-surface check.
	if own != nil && s.classifyOnCoincident(own, near, indir, outdir, p, edgeNIn, edgeNOut, surfN) {
		return true
	}
	for _, i := range near {
		srf := &s.Surface[i]
		var puv geom.Point2d
		srf.ClosestPointTo(p, &puv, false)
		pp := srf.PointAt(puv.U, puv.V)
		// A helix's patch strays from the true helicoid by its fitted
		// rise (lyingTol): the end cap of one loop either side of a
		// helix's axis stands on the other's helicoid, its edge a few
		// millionths off the patch in the middle of the patch's turn,
		// and was classified by rays, which read inside both ways
		// (a turn and a half at a pitch of 12).
		if pp.Minus(p).Magnitude() > max(lengthEps, lyingTol(srf)) {
			continue
		}
		c := BspUvOutside
		if srf.Bsp != nil {
			c = srf.Bsp.ClassifyPoint(puv, geom.Point2d{}, srf)
			// The BSP is of chords. Where p lies between srf's round
			// outline and its chord, as a cutter's edge lying on a slot's
			// side does where it crosses the side's rim at a shallow
			// angle, the curve tells which side p is on.
			if side := srf.sideByTrimCurve(srf.Bsp, &srf.curvedEdges, tc.into, tc.sha, tc.shb, p); side != 0 {
				c = side
			}
		}
		if c == BspUvOutside {
			continue
		}
		var pin, pout geom.Point2d
		srf.ClosestPointTo(p.Plus(edgeNIn), &pin, false)
		srf.ClosestPointTo(p.Plus(edgeNOut), &pout, false)
		surfNIn := srf.NormalAt(pin.U, pin.V)
		surfNOut := srf.NormalAt(pout.U, pout.V)
		*indir = s.ClassifyRegion(edgeNIn, surfNIn, surfN)
		*outdir = s.ClassifyRegion(edgeNOut, surfNOut, surfN)
		// Two faces that cross at p have one side of the edge inside and
		// the other outside. Where the chords don't say so, the tangent
		// planes do.
		told := *indir != *outdir && *indir <= SurfOutside && *outdir <= SurfOutside
		if !told && own != nil && own.crossesNear(srf, p) {
			s.tangentSides(srf, indir, outdir, p, edgeNIn, edgeNOut, surfN)
			if tc.grazes != nil {
				*tc.grazes = true
			}
			return true
		}
		// A curved face the edge's curved surface lies on, as a ball's in
		// the seat of its radius at the seat's rim: the edge's normals,
		// taken along chords, dip off a sphere by its curvature, past the
		// coincidence test of ClassifyRegion. A side that runs onto the
		// face, within its trim, is coincident with it.
		if own != nil && (isSpherePatch(own) && isSpherePatch(srf) || sameExactSurface(own, srf)) {
			en := [2]geom.Vector{edgeNIn, edgeNOut}
			ns := [2]geom.Vector{surfNIn, surfNOut}
			uvs := [2]geom.Point2d{pin, pout}
			dirs := [2]*Class{indir, outdir}
			for d := range 2 {
				if *dirs[d] == SurfCoincSame || *dirs[d] == SurfCoincOpp {
					continue
				}
				if srf.Bsp != nil && srf.Bsp.ClassifyPoint(uvs[d], geom.Point2d{}, srf) == BspUvOutside {
					continue
				}
				// A side running off the patch past its edge, where p
				// lies (one helix's cylinder above the other's, their
				// turns touching), finds the patch's nearest point held
				// at the edge: it runs onto no face of srf there.
				if s.helixMates && srf.PointAtUv(uvs[d]).Minus(p.Plus(en[d])).Magnitude() > en[d].Magnitude()/4 {
					continue
				}
				if coincidesWith(own, srf, p, en[d]) {
					*dirs[d] = SurfCoincOpp
					if ns[d].Dot(surfN) > 0 {
						*dirs[d] = SurfCoincSame
					}
				}
			}
		}
		return true
	}

	// 4. Raycast fallback: the nearest surface along a ray tells which
	// side p is on. A hit is not trusted when it lies on a trim edge, or
	// within the chord tolerance of a curved trim's pwl, where the trim
	// BSP can put it on the wrong side of the true curve; then another
	// direction is tried. If none is clear, the ray whose nearest hit is
	// farthest from its surface's trim edges decides.
	c := s.raycastClass(p)
	*indir, *outdir = c, c
	return true
}

// crossesNear is crossesAt for two that stand past each other by twice
// LengthEps, so that of the two lines they cross in, both are told or
// neither. Their caches are left as they were, since what is projected on them
// next is found from there; a surface that several goroutines read has none to
// put back, and is not written to.
func (s *SSurface) crossesNear(b *SSurface, p geom.Vector) bool {
	sc, bc := s.Cached, b.Cached
	crosses := s.crossesBy(b, p, 2*lengthEps)
	if s.Cached != sc {
		s.Cached = sc
	}
	if b.Cached != bc {
		b.Cached = bc
	}
	return crosses
}

// tangentSides classifies the sides of an edge at p, where a face of the
// shell being classified crosses srf, a face of s, by the two's tangent
// planes there. The sides' own directions, edgeNIn and edgeNOut, are chords
// a tolerance long: they turn off a curved face by the tolerance over its
// diameter, and where the faces cross at less than that, or cross again
// nearer than that, both ends lie on one side of srf.
func (s *SShell) tangentSides(srf *SSurface, indir, outdir *Class, p, edgeNIn, edgeNOut, surfN geom.Vector) {
	var uv geom.Point2d
	srf.ClosestPointTo(p, &uv, false)
	n, own := srf.NormalAtUv(uv), surfN.WithMagnitude(1)
	level := func(en geom.Vector) geom.Vector { return en.Minus(own.ScaledBy(en.Dot(own))) }
	*indir = s.ClassifyRegion(level(edgeNIn), n, surfN)
	*outdir = s.ClassifyRegion(level(edgeNOut), n, surfN)
}

// raycastTries is how many directions raycastClass tries.
const raycastTries = 16

// rayDirection is the i-th direction raycastClass tries: six
// axis-aligned ones first, then points spread evenly over the sphere.
func rayDirection(i int) geom.Vector {
	if i < 6 {
		return geom.Vector{X: randomTable[i], Y: randomTable[i+1], Z: randomTable[i+2]}
	}
	// A Fibonacci lattice, at about the length of the first ones.
	k, n := float64(i-6)+0.5, float64(raycastTries-6)
	z := 1 - 2*k/n
	r := math.Sqrt(1 - z*z)
	phi := k * math.Pi * (3 - math.Sqrt(5))
	return geom.Vector{X: r * math.Cos(phi), Y: r * math.Sin(phi), Z: z}.ScaledBy(10)
}

// raycastClass classifies p by the nearest surface along rays.
func (s *SShell) raycastClass(p geom.Vector) Class {
	tol := s.Tol.ChordTolMm() + lengthEps
	best, bestClear := SurfOutside, -1.0
	var buf [16]int
	near := buf[:]
	for try := range raycastTries {
		ray := rayDirection(try)
		var l []SInter
		near = s.surfacesNear(p.Minus(ray), p.Plus(ray), false, near)
		for _, i := range near {
			s.Surface[i].allPointsIntersecting(p.Minus(ray), p.Plus(ray), &l, false, true, false, tol)
		}
		c := SurfOutside
		dmin := veryPositive
		var nearest *SInter
		for k := range l {
			si := &l[k]
			t := si.P.Minus(p).Dot(ray) / ray.MagSquared()
			if t*ray.Magnitude() < -lengthEps {
				continue
			}
			// A hit at p itself, on a face's surface outside its trim but
			// within the sag of a curved edge, says nothing of the side p
			// is on: its normal against the ray is any way round (an edge
			// lying on the plane of a face of this shell just past the
			// face's curved outline, as turned copies of a triquetra have
			// where they meet, roadmap K3).
			if si.outsideTrim && si.P.Minus(p).Magnitude() < lengthEps {
				continue
			}
			if d := si.P.Minus(p).Magnitude(); d < dmin {
				dmin = d
				nearest = si
				if si.SurfNormal.Dot(ray) > 0 {
					c = SurfInside
				} else {
					c = SurfOutside
				}
			}
		}
		// How far the hit is from where its surface's trim could be
		// wrong; a ray that meets nothing is clearance.
		clearance := veryPositive
		switch {
		case nearest == nil || !nearest.OnEdge:
		case nearest.nearTrim:
			// Within the band of a chord sagging past the tolerance the hit
			// is as near as within the tolerance of one that doesn't.
			clearance = math.Min(distanceToEdges(nearest.P, &nearest.Srf.Edges),
				tol+curvedClearance(nearest.P, &nearest.Srf.curvedEdges, tol))
		default:
			clearance = 0
		}
		if clearance >= tol {
			return c
		}
		if clearance > bestClear {
			best, bestClear = c, clearance
		}
	}
	return best
}

// classifyOnCoincident is the edge-on-surface check where p lies on an
// edge of s that the edge-on-edge check missed, on two of s's faces,
// one of them curved and lying on own, the surface being classified (a
// cone in a countersink of its angle, where the countersink meets the
// face round it). The edge is s's chorded outline and p is on the true
// curve, off the chord by its sag, so step 1 found no edge, and the
// first face holding p would decide both sides: the flat one, taking the
// side that runs on into the coincident face for inside. Each side is
// coincident if it runs onto the face lying on own, and is classified
// against the other face if not (roadmap K3).
func (s *SShell) classifyOnCoincident(own *SSurface, near []int, indir, outdir *Class, p, edgeNIn, edgeNOut, surfN geom.Vector) bool {
	var on []*SSurface
	for _, i := range near {
		srf := &s.Surface[i]
		var puv geom.Point2d
		srf.ClosestPointTo(p, &puv, false)
		if srf.PointAt(puv.U, puv.V).Minus(p).Magnitude() > lengthEps {
			continue
		}
		// p is on the true curve, which bulges past a curved face's
		// chorded outline by up to its sag: a seat's rim, cut by an exact
		// circle, lies outside its sphere's trim by that much.
		if srf.Bsp != nil && srf.Bsp.ClassifyPoint(puv, geom.Point2d{}, srf) == BspUvOutside &&
			(!isSpherePatch(srf) || srf.Bsp.MinimumDistanceToEdge(puv, srf) > s.Tol.ChordTolMm()) {
			continue
		}
		on = append(on, srf)
	}
	if len(on) < 2 {
		return false
	}
	k := -1
	for i, srf := range on {
		if srf.DegM < 2 && srf.DegN < 2 {
			continue
		}
		if coincidesWith(own, srf, p, edgeNIn) && coincidesWith(own, srf, p, edgeNOut) &&
			(!s.helixMates || facesAlong(own, srf, p)) {
			k = i
			break
		}
	}
	if k < 0 {
		return false
	}
	co := on[k]
	en := [2]geom.Vector{edgeNIn, edgeNOut}
	dirs := [2]*Class{indir, outdir}
	for d := range 2 {
		var quv geom.Point2d
		co.ClosestPointTo(p.Plus(en[d]), &quv, false)
		if co.Bsp == nil || co.Bsp.ClassifyPoint(quv, geom.Point2d{}, co) != BspUvOutside {
			if surfN.Dot(co.NormalAt(quv.U, quv.V)) > 0 {
				*dirs[d] = SurfCoincSame
			} else {
				*dirs[d] = SurfCoincOpp
			}
			continue
		}
		// The side runs off the coincident face, past the edge: the
		// other face there tells it.
		other := on[(k+1)%len(on)]
		var ouv geom.Point2d
		other.ClosestPointTo(p.Plus(en[d]), &ouv, false)
		*dirs[d] = s.ClassifyRegion(en[d], other.NormalAt(ouv.U, ouv.V), surfN)
	}
	return true
}

// classifyPastTangent classifies again the side of an edge of own that
// runs away from the face of s lying on own, where the face across the
// edge, tangent to it there, leaves own (a fillet tangent to a rod
// along its edge, own a cutter's face on the rod's cylinder): own goes
// on there, within its trim, under or over that face, which lies too
// near own beside the edge for the region's normals to tell. A point of
// own a chord's length past the edge on that side is classified by
// raycast. onN is the face's normal in its surface at the edge, pointing
// away from it. Where own has no region on that side (the face across
// runs past own's edge), the side stays coincident.
func (s *SShell) classifyPastTangent(own *SSurface, onN geom.Vector, indir, outdir *Class, ea, eb, p, edgeNIn, edgeNOut geom.Vector) {
	en := [2]geom.Vector{edgeNIn, edgeNOut}
	dirs := [2]*Class{indir, outdir}
	for d := range 2 {
		if en[d].Dot(onN) < 0 {
			continue
		}
		var uv geom.Point2d
		own.ClosestPointTo(p.Plus(en[d].WithMagnitude(max(ea.Minus(eb).Magnitude(), lengthEps*100))), &uv, false)
		// own's trim is not at hand: a copy being trimmed is reversed
		// in u, its classifying BSP not.
		if uv.U <= 0 || uv.U >= 1 || uv.V <= 0 || uv.V >= 1 {
			continue
		}
		*dirs[d] = s.raycastClass(own.PointAtUv(uv))
	}
}
