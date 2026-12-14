package topo

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
)

// Mitres at an inside corner. Where two pivot ends (rollingpivot.go)
// meet the crease at one point, as round a pocket in a flat face, the
// ball rolling either way, carried on past the crease along its own
// wall's plane, stays inside the solid, and the fillet is the outside of
// the two swept surfaces: a mitre where they cross, from the crease up
// to where both touch the face they share, a radius past the vertex.
// That is what the balls take away; a corner swung round the crease
// would leave the overlap and come to a cusp on it. Where the two feet
// lie at different depths, as round a pocket in a cone, the fillets'
// ends pivot instead (a corner patch, rollingpivot_corner.go).
//
// Fillets of two radii meet in a mitre too, at one depth or two: the
// kinked mitre of rollingkink.go, turned inside out. The smaller fillet,
// carried on past the crease, ends where it crosses the larger's swept
// surface; the larger is kinked where its arcs pass the smaller's foot
// on the smaller's wall: above that it ends at the smaller's swept
// surface, below it at the smaller's wall's plane carried past the
// crease. That wall grows past the crease along the larger's end section,
// from the crease at the larger's depth up to the kink, where at a convex
// crease it is cut back the same way. It is what the two balls carried
// past the crease take away, as OpenCASCADE's makeFillet and makeChamfer
// make it: chamfers to the closed form d²D/2 − d³/6 at each such corner
// of a flat face, d the smaller distance and D the larger.
//
// A chain of one radius whose other end is so kinked, or copies such a
// mitre, meets a chain of its own radius at two depths in the same
// kinked mitre, the end whose foot lies deeper on the crease taking the
// larger's part (rbEnd.deeper): a corner patch doesn't join the sections
// a kink splits. It is what the two balls carried past the crease take
// away, and OpenCASCADE's makeFillet makes such a corner so, its faces
// within 0.0005 mm of ours (TestFilletPivotRadii); where it meets no
// kink the corner is a patch, as OpenCASCADE's is.
//
// Past the crease an end's point on its own wall lies inside the mate's
// swept surface and in along the chain outside it, the other way round
// from a mitre at a convex crease: on the creased side the root is where
// the gap rises through zero, at the crease, and in the band where the
// two surfaces lie inside each other the mitre is its edge in along the
// chain.

// pivotSameFoot is how near two pivot ends' feet on the crease are taken
// as one at least.
const pivotSameFoot = 10 * geom.LengthEps

// insideMitres makes a mitre of each pair of pivot ends of rbs, traced,
// whose feet on the crease are one point or whose radii differ; and then
// of each pair of one radius at two depths where either chain is kinked,
// or copies a kink, at its other end, kinked at the deeper foot
// (rbEnd.deeper): a corner patch doesn't join the sections a kink
// splits, and a mitre goes on along the rim, a chain at a time, as far
// as such corners go.
func insideMitres(rbs []*rollingBall) error {
	mitre := func(rb *rollingBall, k int) {
		end := rb.ends[k]
		for _, x := range []*rbEnd{end, end.mate.ends[end.mateK]} {
			x.pivot, x.mitre, x.curved, x.concave = false, true, true, true
		}
	}
	feet := func(rb *rollingBall, k int) (geom.Vector, geom.Vector, error) {
		end := rb.ends[k]
		qa, err := rb.creaseFoot(k)
		if err != nil {
			return qa, qa, err
		}
		qb, err := end.mate.creaseFoot(end.mateK)
		return qa, qb, err
	}
	// deeper ranks end k and its mate, of feet qa and qb.
	deeper := func(rb *rollingBall, k int, qa, qb geom.Vector) {
		end := rb.ends[k]
		at := rb.t.Vertices[end.v].P
		if qa.Minus(at).Magnitude() > qb.Minus(at).Magnitude() {
			end.deeper = true
		} else {
			end.mate.ends[end.mateK].deeper = true
		}
	}
	pivots := func(yield func(*rollingBall, int) bool) {
		for _, rb := range rbs {
			if rb.closed {
				continue
			}
			for k, end := range rb.ends {
				if end != nil && end.pivot && end.mate != nil && !yield(rb, k) {
					return
				}
			}
		}
	}
	for rb, k := range pivots {
		end := rb.ends[k]
		if rb.creaseSize(k) == end.mate.creaseSize(end.mateK) {
			qa, qb, err := feet(rb, k)
			if err != nil {
				return err
			}
			if qa.Minus(qb).Magnitude() > math.Max(rb.tol, pivotSameFoot) {
				if rb.sharedSize(k) != end.mate.sharedSize(end.mateK) {
					// Chamfers of one distance on their walls and two on the
					// face they share: of two sizes all the same, so a kinked
					// mitre, not a patch from one distance to the other.
					deeper(rb, k, qa, qb)
					mitre(rb, k)
				}
				continue
			}
		}
		mitre(rb, k)
	}
	ranked := func(rb *rollingBall) bool { return rb.mateRank(0) != 0 || rb.mateRank(1) != 0 }
	for changed := true; changed; {
		changed = false
		for rb, k := range pivots {
			end := rb.ends[k]
			if !ranked(rb) && !ranked(end.mate) {
				continue
			}
			qa, qb, err := feet(rb, k)
			if err != nil {
				return err
			}
			mitre(rb, k)
			deeper(rb, k, qa, qb)
			changed = true
		}
	}
	return nil
}

// creaseFoot is where the ball's section at pivot end k touches the
// crease, its creased side's foot: worked out with the end face's normal
// turned on past the end, as blendOpen turns it.
func (rb *rollingBall) creaseFoot(k int) (geom.Vector, error) {
	end := rb.ends[k]
	n, d, sign := end.n, end.d, end.sign
	if end.n.Dot(rb.beyond(k)) < 0 {
		end.n, end.d, end.sign = end.n.ScaledBy(-1), -end.d, -end.sign
	}
	s, err := rb.pivotS(k)
	end.n, end.d, end.sign = n, d, sign
	if err != nil {
		return geom.Vector{}, err
	}
	sec, err := rb.section(s)
	if err != nil {
		return geom.Vector{}, err
	}
	return sec.foot[rb.creaseSide(k)].p, nil
}

// insideMitreFoot is mitreFoot at a concave crease: on the creased side
// the root where the gap rises through zero, from three radii past the
// vertex; on the face both share the tangency, which lies about a radius
// past it, further where that face curves away.
func (rb *rollingBall) insideMitreFoot(k, i int, gap func(float64) (float64, rbSection, bool),
	arc func(float64) float64, zone, step float64) (float64, rbSection, error) {
	at := rb.t.Vertices[rb.ends[k].v].P
	from := -3 * rb.pastR(k)
	if rb.ends[k].ban[i] >= 0 || rb.flat {
		rb.warmSections(scanAt(from, zone, step, arc)...)
		prev, prevG := math.NaN(), math.NaN()
		for x := from; x <= zone; x += step {
			g, _, ok := gap(arc(x))
			if !ok {
				continue
			}
			if !math.IsNaN(prevG) && prevG < 0 && g >= 0 {
				lo, hi := prev, x
				for range 80 {
					m := (lo + hi) / 2
					if gm, _, _ := gap(arc(m)); gm < 0 {
						lo = m
					} else {
						hi = m
					}
				}
				s := arc((lo + hi) / 2)
				_, sec, _ := gap(s)
				return s, sec, nil
			}
			prev, prevG = x, g
		}
		return 0, rbSection{}, filletErr(at, "the fillet's mitre at the inside corner doesn't reach the crease here")
	}
	best, bestG := math.NaN(), math.Inf(1)
	rb.warmSections(scanAt(from, zone, step, arc)...)
	for x := from; x <= zone; x += step {
		if g, _, ok := gap(arc(x)); ok && g < bestG {
			best, bestG = x, g
		}
	}
	if math.IsNaN(best) {
		return 0, rbSection{}, filletErr(at, "the fillet's mitre at the inside corner can't be found")
	}
	lo, hi := best-step, best+step
	gr := (math.Sqrt(5) - 1) / 2
	for range 80 {
		a, b := hi-gr*(hi-lo), lo+gr*(hi-lo)
		rb.warmSections(arc(a), arc(b))
		ga, _, oka := gap(arc(a))
		gb, _, okb := gap(arc(b))
		if oka && (!okb || ga < gb) {
			hi = b
		} else {
			lo = a
		}
	}
	s := arc((lo + hi) / 2)
	g, sec, ok := gap(s)
	if !ok || math.Abs(g) > rb.tol {
		return 0, sec, filletErr(at, "the fillet's two sides don't meet in a mitre on the face here (%.3g mm apart)", g)
	}
	return s, sec, nil
}

// insideMitreRoot is mitreRoot at a concave crease: a point three radii
// past the vertex lies outside the mate's swept surface, falls into the
// band about the plane that halves the turn, and comes out again on the
// chain's own side of it, where the fillet is kept; the root is the
// band's edge in along the chain.
func (rb *rollingBall) insideMitreRoot(k int, h func(float64) (float64, rbSection),
	arc func(float64) float64, zone float64) (float64, rbSection, error) {
	at := rb.t.Vertices[rb.ends[k].v].P
	lo, hi := -3*rb.pastR(k), zone
	rb.warmSections(arc(lo), arc(hi))
	gl, _ := h(lo)
	gh, _ := h(hi)
	// A chamfer's mate is a plane, not a ball's surface: carried on past
	// the crease, it stays above the point all the way from three radii
	// past the vertex, so the band reaches back past where the search
	// starts and the height only rises through zero, as round the inner
	// apex of a band wrapped onto a tube.
	planeBand := rb.flat && gl <= 0
	if !(gl > 0) && !planeBand || !(gh > 0) {
		return 0, rbSection{}, filletErr(at, "the fillet's mitre at the inside corner can't be found")
	}
	deep := lo
	if !planeBand {
		a, b := lo, hi
		gr := (math.Sqrt(5) - 1) / 2
		for b-a > mitreBandEps*rb.r {
			x1, x2 := b-gr*(b-a), a+gr*(b-a)
			rb.warmSections(arc(x1), arc(x2))
			g1, _ := h(x1)
			g2, _ := h(x2)
			if g1 < g2 || math.IsNaN(g2) {
				b = x2
			} else {
				a = x1
			}
		}
		deep = (a + b) / 2
		if gd, _ := h(deep); !(gd <= 0) {
			return 0, rbSection{}, filletErr(at, "the fillet's two sides don't meet in a mitre here")
		}
	}
	in, out := deep, hi
	for out-in > 1e-12*math.Max(1, rb.length) {
		m := (in + out) / 2
		if gm, _ := h(m); gm > 0 {
			out = m
		} else {
			in = m
		}
	}
	x := (in + out) / 2
	_, sec := h(x)
	return arc(x), sec, nil
}

// pastR is the radius by which, three times over, the searches of the
// mitre at end k start past the vertex: the larger of the chain's and
// its mate's, since with two radii the mate's swept surface, carried on
// past the crease, reaches past it by twice its own radius.
func (rb *rollingBall) pastR(k int) float64 {
	return math.Max(rb.r, rb.ends[k].mate.r)
}
