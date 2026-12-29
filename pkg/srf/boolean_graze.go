package srf

import (
	"maps"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// grazeMaxSin is the sine of the widest angle between two curves leaving
// a vertex along one surface at which refineGrazingMeets looks at them.
const grazeMaxSin = 0.5

// grazeSagShare is how much of the two curves' distance apart at a
// segment's middle the segment's sag off their surface may be, beside a
// grazing meet.
const grazeSagShare = 0.5

// grazeSagFloor is the share of the chord tolerance, as its inverse,
// below which a segment's sag is left alone beside a grazing meet.
const grazeSagFloor = 8

// grazeRounds is how many times refineGrazingMeets halves a segment
// beside a vertex at most.
const grazeRounds = 6

// refineGrazingMeets puts points into the Boolean's curves beside a
// vertex where two curves on one surface leave it nearly along each
// other, until each segment there sags off that surface by less than half
// of how far the two are apart at its middle, or by less than an eighth
// of the chord tolerance. Where a thread's ridge
// crosses the circle where its bore turns into the chamfer's cone, the
// ridge's foot leaves the circle at the helix's angle, 2° on a 1/2 BSF
// nut; each is chorded to the chord tolerance on its own, and at 0.5%
// the circle's chord sagged into the hole by twice as much as the curves
// were apart, through the ridge's flank beside them: crossing mesh edges
// that no meshing of the faces mends, since they are the trims' own
// segments. With rounded crests the cone's curves across a crest and the
// flank it runs into smoothly leave their vertex along each other, and
// sagged through the flank the same way. A curve's segments elsewhere
// stay as they are, and so do segments whose sag lies along the surface,
// as a cubic's beside the line it leaves tangentially in a plane.
func (s *SShell) refineGrazingMeets(a, b *SShell) {
	tol := s.Tol.ChordTolMm()
	if tol <= geom.LengthEps {
		return
	}
	// The points below are projected on the operands at once, and leave
	// their closest-point caches as they were: the trims are found from
	// them next, and a start moved moves their points in the last digits,
	// where nothing was refined.
	if _, noCache := booleanLoops(a, b); noCache {
		setNoCache(true, a, b)
		defer setNoCache(false, a, b)
	}
	at := grazePoints{}
	for range grazeRounds {
		if !s.refineGrazingOnce(a, b, tol, at) {
			return
		}
	}
}

// grazeEnd is a segment of a curve leaving one of its vertices: from
// Points[at] to Points[next].
type grazeEnd struct {
	curve, at, next int
}

// grazePoint is a point asked about on a surface of an operand.
type grazePoint struct {
	on *SSurface
	p  geom.Vector
}

// grazeFound is what is known of one: whether it lies on the surface, and
// the unit normal at the point of the surface nearest it.
type grazeFound struct {
	lies   bool
	normal geom.Vector
}

// grazePoints keeps what was found of the points asked about: a vertex is
// asked about on its surfaces for each two of the curves that leave it, and
// again in each round.
type grazePoints map[grazePoint]grazeFound

// project finds the points of want that are not known yet, at once, for the
// Boolean into into.
func (at grazePoints) project(want []grazePoint, into *SShell) {
	var ask []grazePoint
	for _, w := range want {
		if _, ok := at[w]; !ok && w.on != nil {
			at[w] = grazeFound{}
			ask = append(ask, w)
		}
	}
	found := make([]grazeFound, len(ask))
	loop(true, into, len(ask), func(i int) {
		on, p := ask[i].on, ask[i].p
		if found[i].lies = onSurface(on, p); found[i].lies {
			var uv geom.Point2d
			on.ClosestPointTo(p, &uv, true)
			found[i].normal = on.NormalAt(uv.U, uv.V).WithMagnitude(1)
		}
	})
	for i, w := range ask {
		at[w] = found[i]
	}
}

// grazeMeet is a segment, e, that may graze f's beside a vertex, p: both
// curves lie on shared.
type grazeMeet struct {
	e, f           grazeEnd
	eA, eB, fA, fB *SSurface
	shared         *SSurface
	p              geom.Vector
}

// grazeMeets are the segments beside each vertex of the curves that may
// graze another there, told without a projection.
func (s *SShell) grazeMeets(a, b *SShell) []grazeMeet {
	type cell struct{ x, y, z int64 }
	size := 10 * splitEndTol
	cellOf := func(p geom.Vector) cell {
		return cell{int64(math.Floor(p.X / size)), int64(math.Floor(p.Y / size)), int64(math.Floor(p.Z / size))}
	}
	grid := map[cell][]grazeEnd{}
	var ends []grazeEnd
	for i := range s.Curve {
		pts := s.Curve[i].Points
		for j, pt := range pts {
			if !pt.Vertex && j != 0 && j != len(pts)-1 {
				continue
			}
			c := cellOf(pt.P)
			for _, next := range [...]int{j - 1, j + 1} {
				if next >= 0 && next < len(pts) {
					e := grazeEnd{i, j, next}
					grid[c] = append(grid[c], e)
					ends = append(ends, e)
				}
			}
		}
	}
	var meets []grazeMeet
	for _, e := range ends {
		m := grazeMeet{e: e, p: s.Curve[e.curve].Points[e.at].P}
		m.eA, m.eB = s.Curve[e.curve].SurfaceA(a, b), s.Curve[e.curve].SurfaceB(a, b)
		// The cells an end within splitEndTol of p can be in: mostly the
		// one.
		reach := geom.Vector{X: 1.01 * splitEndTol, Y: 1.01 * splitEndTol, Z: 1.01 * splitEndTol}
		lo, hi := cellOf(m.p.Minus(reach)), cellOf(m.p.Plus(reach))
		for x := lo.x; x <= hi.x; x++ {
			for y := lo.y; y <= hi.y; y++ {
				for z := lo.z; z <= hi.z; z++ {
					for _, f := range grid[cell{x, y, z}] {
						if m.f = f; s.mayGraze(a, b, &m) {
							meets = append(meets, m)
						}
					}
				}
			}
		}
	}
	return meets
}

// mayGraze tells whether the curves of m's segments lie on one surface
// (m.shared) and leave one vertex, neither along the other.
func (s *SShell) mayGraze(a, b *SShell, m *grazeMeet) bool {
	if m.f.curve == m.e.curve {
		return false
	}
	ce, cf := &s.Curve[m.e.curve], &s.Curve[m.f.curve]
	if !cf.Points[m.f.at].P.EqualsTol(m.p, splitEndTol) {
		return false
	}
	m.fA, m.fB = cf.SurfaceA(a, b), cf.SurfaceB(a, b)
	m.shared = nil
	for _, x := range []*SSurface{m.eA, m.eB} {
		if x != nil && (x == m.fA || x == m.fB) {
			m.shared = x
		}
	}
	if m.shared == nil {
		return false
	}
	q, fq := ce.Points[m.e.next].P, cf.Points[m.f.next].P
	if q.Minus(m.p).Magnitude() < geom.LengthEps || fq.Minus(cf.Points[m.f.at].P).Magnitude() < geom.LengthEps {
		return false
	}
	// A curve lying on the other, as where an operand's edge and an
	// intersection curve coincide, or two faces' outlines do, is no
	// grazing meet: f's next point lies on e's segment.
	return !fq.OnLineSegment(m.p, q, splitEndTol)
}

// refineGrazingOnce halves each segment beside a grazing meet that sags
// too far, and says whether it halved any.
func (s *SShell) refineGrazingOnce(a, b *SShell, tol float64, at grazePoints) bool {
	s.checkStop()
	meets := s.grazeMeets(a, b)
	want := make([]grazePoint, 0, 4*len(meets))
	for i := range meets {
		m := &meets[i]
		for _, on := range [...]*SSurface{m.eA, m.eB, m.fA, m.fB} {
			want = append(want, grazePoint{on, m.p})
		}
	}
	at.project(want, s)
	sags := make([]bool, len(meets))
	loop(true, s, len(meets), func(i int) { sags[i] = s.grazeSagsTooFar(&meets[i], tol, at) })
	// halve[curve][segment's lower index] marks the segments to halve.
	halve := map[int]map[int]bool{}
	for i := range meets {
		if e := meets[i].e; sags[i] {
			if halve[e.curve] == nil {
				halve[e.curve] = map[int]bool{}
			}
			halve[e.curve][min(e.at, e.next)] = true
		}
	}
	curves := slices.Sorted(maps.Keys(halve))
	halved := make([]bool, len(curves))
	loop(true, s, len(curves), func(i int) {
		sc := &s.Curve[curves[i]]
		segs := halve[curves[i]]
		sA, sB := sc.SurfaceA(a, b), sc.SurfaceB(a, b)
		pts := make([]SCurvePt, 0, len(sc.Points)+len(segs))
		for j, pt := range sc.Points {
			pts = append(pts, pt)
			if !segs[j] {
				continue
			}
			if m, ok := sc.midpointOn(sA, sB, pt.P, sc.Points[j+1].P); ok {
				pts = append(pts, SCurvePt{P: m})
				halved[i] = true
			}
		}
		sc.Points = pts
	})
	return slices.Contains(halved, true)
}

// grazeSagsTooFar tells whether m's segment e, beside f's leaving the same
// vertex along a surface both curves lie on, at an angle under
// grazeMaxSin's, sags off that surface by more than grazeSagShare of how
// far the two are apart at its middle.
func (s *SShell) grazeSagsTooFar(m *grazeMeet, tol float64, at grazePoints) bool {
	ce, cf := &s.Curve[m.e.curve], &s.Curve[m.f.curve]
	q := ce.Points[m.e.next].P
	de := q.Minus(m.p)
	df := cf.Points[m.f.next].P.Minus(cf.Points[m.f.at].P)
	// The angle is the curves' own, from their surfaces' normals at the
	// vertex, not their chords'. The surfaces a curve names are its
	// operands' as they were; one the vertex isn't on tells nothing of the
	// meet here.
	te, ok := at.tangentAlong(m.eA, m.eB, m.p, de)
	if !ok {
		return false
	}
	tf, ok := at.tangentAlong(m.fA, m.fB, m.p, df)
	if !ok {
		return false
	}
	cos := te.Dot(tf)
	if cos <= 0 {
		return false
	}
	sin := math.Sqrt(max(0, 1-cos*cos))
	if sin >= grazeMaxSin {
		return false
	}
	// The sag that counts is off the surface both curves lie on: within
	// it, as along a plane, the chord stays between the curves.
	mid := m.p.Plus(q).ScaledBy(0.5)
	var uv geom.Point2d
	m.shared.ClosestPointTo(mid, &uv, true)
	sag := m.shared.PointAt(uv.U, uv.V).Minus(mid).Magnitude()
	if sag < tol/grazeSagFloor {
		return false
	}
	return sag > grazeSagShare*sin*de.Magnitude()/2
}

// grazeMinSin is the sine of the angle under which two surfaces meet
// tangentially along a curve, for refineGrazingMeets: such a curve, a
// fillet's edge along its face, runs nearly along its neighbours by its
// nature, and its points are ill made off it.
const grazeMinSin = 0.2

// tangentAlong is the unit tangent at p of the curve where sA and sB
// meet, turned to go the way of d. It is false where p is not on both, or
// they meet tangentially there, at an angle under grazeMinSin's.
func (at grazePoints) tangentAlong(sA, sB *SSurface, p, d geom.Vector) (geom.Vector, bool) {
	a, b := at[grazePoint{sA, p}], at[grazePoint{sB, p}]
	if !a.lies || !b.lies {
		return geom.Vector{}, false
	}
	t := a.normal.Cross(b.normal)
	if t.Magnitude() < grazeMinSin {
		return geom.Vector{}, false
	}
	t = t.WithMagnitude(1)
	if t.Dot(d) < 0 {
		t = t.ScaledBy(-1)
	}
	return t, true
}

// midpointOn is the point of c's curve nearest the middle of its segment
// from p to q: on its exact curve, or on both the surfaces it lies on.
// It is false where none is found near the segment.
func (c *SCurve) midpointOn(sA, sB *SSurface, p, q geom.Vector) (geom.Vector, bool) {
	mid := p.Plus(q).ScaledBy(0.5)
	l := q.Minus(p).Magnitude()
	var m geom.Vector
	switch {
	case c.IsExact:
		tp, _ := c.Exact.ClosestPointTo(p, true)
		tq, _ := c.Exact.ClosestPointTo(q, true)
		m = c.Exact.PointAt((tp + tq) / 2)
	case sA != nil && sB != nil:
		m = sA.ClosestPointOnThisAndSurface(sB, mid)
	default:
		return geom.Vector{}, false
	}
	// The point must lie between the ends, near the middle: where the
	// surfaces meet tangentially the closest point on both is ill made
	// and can slide along them.
	d := q.Minus(p)
	if t := m.Minus(p).Dot(d) / d.Dot(d); t < 0.25 || t > 0.75 || m.Minus(mid).Magnitude() > l/4 {
		return geom.Vector{}, false
	}
	if !c.IsExact && (!onSurface(sA, m) || !onSurface(sB, m)) {
		return geom.Vector{}, false
	}
	return m, true
}
