package srf

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A cutter's side that stands 0.001 mm inside the line where a bar's flat
// side runs into its rounded corner, and the cutter's end in the flat side's
// plane, leave a strip of the round between the two lines: 0.001 mm wide,
// and all of it within 0.0000001 mm of the cutter's end. The strip lies on the
// end, as far as two points can be told apart. An edge's sides are told by the
// angle the faces meet at there, though, which at the cutter's side says the
// round comes out through the end, and at the round's own side, where the two
// are tangent, that it falls away behind it. Each is right of faces that go
// on, and the strip was kept by one edge and dropped by the other: the faces
// stayed open along it (roadmap K3).

// retryStrips makes the failed Boolean of a and b into s again with such
// strips taken as lying on the other shell's face (stripClass), and tells
// whether that made it.
func (s *SShell) retryStrips(a, b *SShell, op SurfaceCombineAs) bool {
	w := SShell{Tol: s.Tol, finer: s.finer, Touch: s.Touch, pace: s.pace, stop: s.stop, thinStrips: true}
	a.thinStrips, b.thinStrips = true, true
	w.makeBoolean(a, b, op)
	w.thinStrips, a.thinStrips, b.thinStrips = false, false, false
	if w.BooleanFailed || w.meshUnsound() {
		return false
	}
	*s = w
	return true
}

// stripAngle is the sine of the angle between two faces past which a strip
// thin enough to lie on the other face is too narrow to be looked for.
const stripAngle = 1e-2

// stripClass is how the region of s beside its edge own at p, on the side en
// points to, lies to the shell agnst, where it is a strip that lies on a face
// of agnst: it ends at another of s's edges, outline in s's parameters, no
// further off than where the two faces are still within LengthEps of each
// other. False for any other region.
func (s *SSurface) stripClass(agnst *SShell, outline []SEdge, own *SEdge, p, en, surfN geom.Vector) (SShellClass, bool) {
	cached := s.Cached
	defer func() { s.Cached = cached }()
	var from, to geom.Point2d
	s.ClosestPointTo(p, &from, true)
	s.ClosestPointTo(p.Plus(en), &to, false)
	across, ok := nextEdge(outline, own, from, to.Minus(from))
	if !ok {
		return 0, false
	}
	far := s.PointAtUv(across)
	middle := s.PointAtUv(from.Plus(across).ScaledBy(0.5))
	var buf [16]int
	for _, i := range agnst.surfacesNear(p, far, true, buf[:]) {
		f := &agnst.Surface[i]
		if !f.reaches(p) || !f.reaches(middle) || !f.reaches(far) {
			continue
		}
		var uv geom.Point2d
		f.ClosestPointTo(middle, &uv, true)
		n := f.NormalAtUv(uv)
		if n.Cross(surfN).Magnitude() > stripAngle*n.Magnitude()*surfN.Magnitude() ||
			f.Bsp != nil && f.Bsp.ClassifyPoint(uv, geom.Point2d{}, f) == BspUvOutside {
			continue
		}
		if n.Dot(surfN) > 0 {
			return ShellCoincSame, true
		}
		return ShellCoincOpp, true
	}
	return 0, false
}

// reaches tells whether p lies on the patch s.
func (s *SSurface) reaches(p geom.Vector) bool { return !offPatch(s, p, geom.LengthEps) }

// nextEdge is where the line from p along d, in a surface's parameters,
// first meets one of edges past p, other than own, the chord whose curve p
// is on, run either way.
func nextEdge(edges []SEdge, own *SEdge, p, d geom.Point2d) (geom.Point2d, bool) {
	l := math.Hypot(d.U, d.V)
	if !(l > 0) {
		return geom.Point2d{}, false
	}
	const same = 1e-9 // in parameters, of an edge p is on
	best := math.Inf(1)
	for i := range edges {
		if e := &edges[i]; e.A == own.A && e.B == own.B || e.A == own.B && e.B == own.A {
			continue
		}
		a := geom.Point2d{U: edges[i].A.X, V: edges[i].A.Y}.Minus(p)
		ab := geom.Point2d{U: edges[i].B.X, V: edges[i].B.Y}.Minus(p).Minus(a)
		den := d.U*ab.V - d.V*ab.U
		if den == 0 {
			continue
		}
		t := (a.U*ab.V - a.V*ab.U) / den
		at := (a.U*d.V - a.V*d.U) / den
		if at >= 0 && at <= 1 && t*l > same && t < best {
			best = t
		}
	}
	if math.IsInf(best, 1) {
		return geom.Point2d{}, false
	}
	return p.Plus(d.ScaledBy(best)), true
}
