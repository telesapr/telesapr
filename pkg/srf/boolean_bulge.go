package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A curve is split against the other operand where its chords hit it. A
// chord lies inside its curve by the sag, so a curve that bulges out
// through a surface and back between two of its points crosses it twice
// where the chord crosses it nowhere: the bevel of a bolt's head, whose
// circle on the head's top is 0.017 mm wider than the head's flats are
// apart, passes out through each flat and in again within one chord. The
// circle was not split there, the cone's curve down the flat had no seed,
// and the head was left open (roadmap K3). The point where the curve lies
// furthest out is put in between the chord's ends: the two chords it
// makes cross the surface, and are split as any. A curve that only
// touches the surface, as the same circle exactly as wide as the flats
// are apart, is split at the point it touches at.

// bulgeSamples is how many pieces of a chord's stretch of its curve are
// looked at for the piece it lies furthest out in.
const bulgeSamples = 8

// maxBulges is how many points bulgeOut puts into a curve at most, for
// each of its points.
const maxBulges = 16

// sideOf is a function giving how far a point is from sf, a plane, a
// cylinder or a cone, off its whole surface and signed by the side; nil
// for any other surface.
func sideOf(sf *SSurface) func(geom.Vector) float64 {
	if pl := planeOf(sf); pl.ok {
		if !sf.isPlane() {
			return nil
		}
		return func(p geom.Vector) float64 { return p.Minus(pl.p).Dot(pl.n) }
	}
	if f, ok := RoundFaceOf(sf); ok {
		return f.offset
	}
	return nil
}

// bulgeOut is the point of the exact curve c, between a and b, the ends
// of one of its chords, that lies furthest out through a surface of sh
// which the chord doesn't cross: both ends on one side of the surface, or
// one of them on it, and the curve on the other side between. Where the
// curve only touches the surface there, it is the point it touches at,
// which is added to *finds too if finds is not nil; one at a or b is only
// added. False where there is none, or where the curve passes the surface
// off its trimmed face. past tells a point past the surface from one it
// touches at. srfA and srfB are the surfaces c lies on.
func (c *SCurve) bulgeOut(sh *SShell, srfA, srfB *SSurface, a, b geom.Vector, finds *[]geom.Vector) (q geom.Vector, past, ok bool) {
	if sh == nil || !c.IsExact || c.Exact.Degree < 2 {
		return geom.Vector{}, false, false
	}
	ar := c.arcOver(a, b)
	if ar.sag <= geom.LengthEps {
		return geom.Vector{}, false, false
	}
	var buf [16]int
	for _, i := range sh.surfacesInBox(ar.box, buf[:]) {
		sf := &sh.Surface[i]
		if sf == srfA || sf == srfB {
			continue
		}
		out := ar.past(sf)
		if out == nil {
			continue
		}
		k := ar.furthest(out)
		p := ar.at(k)
		d := out(p)
		if d < -geom.LengthEps {
			continue
		}
		if d <= geom.LengthEps {
			q, ok := exactTouch(c, sf, p, a, b)
			if !ok || !sf.nearFace(q) || srfA != nil && sf.tangentAt(srfA, q) || srfB != nil && sf.tangentAt(srfB, q) {
				// Where a face of the curve is tangent to sf too, as a
				// disc's side in a square pocket's, the solids touch
				// along a line and no curve crosses there.
				continue
			}
			if finds != nil {
				*finds = addTouch(*finds, q)
			}
			if !q.EqualsTol(a, splitEndTol) && !q.EqualsTol(b, splitEndTol) {
				return q, false, true
			}
			continue
		}
		if sf.nearFace(ar.crossing(out, k, 0)) || sf.nearFace(ar.crossing(out, k, 1)) {
			return p, true, true
		}
	}
	return geom.Vector{}, false, false
}

// chordArc is the stretch of an exact curve over one of its chords.
type chordArc struct {
	c      *SCurve
	ta, tb float64
	pts    [bulgeSamples + 1]geom.Vector // evenly along it, the ends included
	box    surfaceBox                    // around the stretch
	sag    float64                       // how far it lies off the chord
}

// arcOver is the stretch of the exact curve c over the chord from a to b.
func (c *SCurve) arcOver(a, b geom.Vector) *chordArc {
	r := &chordArc{c: c, box: surfaceBox{max: a, min: a}}
	r.ta, r.tb = c.chordSpan(c.chordEnd(a), c.chordEnd(b))
	b.MakeMaxMin(&r.box.max, &r.box.min)
	for i := range r.pts {
		r.pts[i] = r.at(float64(i) / bulgeSamples)
		r.pts[i].MakeMaxMin(&r.box.max, &r.box.min)
		r.sag = max(r.sag, distanceToSegment(r.pts[i], a, b))
	}
	// Between the points looked at the curve lies further out by a small
	// part of the sag.
	pad := geom.Vector{X: r.sag, Y: r.sag, Z: r.sag}.ScaledBy(1.0 / bulgeSamples)
	r.box.max, r.box.min = r.box.max.Plus(pad), r.box.min.Minus(pad)
	return r
}

// at is the point k of the way along the stretch, k from 0 to 1.
func (r *chordArc) at(k float64) geom.Vector { return r.c.Exact.PointAt(r.ta + (r.tb-r.ta)*k) }

// past is how far a point lies past sf, from the side the ends of the
// stretch lie on; nil where they lie either side of it or both on it, or
// further from it than the stretch bulges.
func (r *chordArc) past(sf *SSurface) func(geom.Vector) float64 {
	side := sideOf(sf)
	if side == nil {
		return nil
	}
	near, far := side(r.pts[0]), side(r.pts[bulgeSamples])
	if math.Abs(near) > math.Abs(far) {
		near, far = far, near
	}
	if math.Abs(far) <= geom.LengthEps || math.Abs(near) > r.sag ||
		math.Abs(near) > geom.LengthEps && (near < 0) != (far < 0) {
		return nil
	}
	if far > 0 {
		return func(p geom.Vector) float64 { return -side(p) }
	}
	return side
}

// furthest is how far along the stretch it lies furthest out.
func (r *chordArc) furthest(out func(geom.Vector) float64) float64 {
	best, most := 0, out(r.pts[0])
	for i := 1; i < len(r.pts); i++ {
		if d := out(r.pts[i]); d > most {
			best, most = i, d
		}
	}
	lo, hi := float64(max(best-1, 0))/bulgeSamples, float64(min(best+1, bulgeSamples))/bulgeSamples
	for range 60 {
		k1, k2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if out(r.at(k1)) < out(r.at(k2)) {
			lo = k1
		} else {
			hi = k2
		}
	}
	return (lo + hi) / 2
}

// crossing is where the stretch, out at k and not at end, comes back in
// between them.
func (r *chordArc) crossing(out func(geom.Vector) float64, k, end float64) geom.Vector {
	for range 50 {
		if m := (k + end) / 2; out(r.at(m)) > 0 {
			k = m
		} else {
			end = m
		}
	}
	return r.at((k + end) / 2)
}

// nearFace tells whether p, a point of s, lies on s's trimmed face or
// within the chord tolerance of its edge.
func (s *SSurface) nearFace(p geom.Vector) bool {
	if s.Bsp == nil {
		return false
	}
	var uv geom.Point2d
	s.ClosestPointTo(p, &uv, false)
	return s.Bsp.ClassifyPoint(uv, geom.Point2d{}, s) != BspUvOutside ||
		s.Bsp.MinimumDistanceToEdge(uv, s) <= s.Tol.ChordTolMm()
}

// keepLens marks as a vertex a point of pts, a stretch of the exact curve
// c between two crossings of one surface, well off the chord between
// them, unless one is marked already: the one furthest off, or, where the
// curve lies more than twice as far off, its own furthest point, put in.
// Thinned to that chord, the curve would lie on the line the surface cuts
// across the other face of the curve, both from one crossing to the
// other, and neither the lens between them nor its absence could be told:
// a disc 0.015 mm wider than a square block, its circles through the
// block's sides, was refused.
func (c *SCurve) keepLens(pts []SCurvePt, from int) []SCurvePt {
	a, b := pts[from].P, pts[len(pts)-1].P
	most, at := 0.0, -1
	for i := from + 1; i < len(pts)-1; i++ {
		if pts[i].Vertex {
			return pts
		}
		if d := distanceToSegment(pts[i].P, a, b); d > most {
			most, at = d, i
		}
	}
	ar := c.arcOver(a, b)
	if ar.sag <= geom.LengthEps {
		return pts
	}
	if at > 0 && most > ar.sag/2 {
		pts[at].Vertex = true
		return pts
	}
	off := func(p geom.Vector) float64 { return distanceToSegment(p, a, b) }
	k := ar.furthest(off)
	t, i := ar.ta+(ar.tb-ar.ta)*k, from+1
	for i < len(pts)-1 && (c.chordEnd(pts[i].P).t < t) == (ar.ta < ar.tb) {
		i++
	}
	return slices.Insert(pts, i, SCurvePt{P: ar.at(k), Vertex: true})
}
