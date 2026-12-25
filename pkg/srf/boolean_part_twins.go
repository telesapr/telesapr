package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// twinRounds is how many times partTwins halves a chord: each halving
// quarters its sag, and two curves that still share one after so many
// lie nearer than the first chord's sag over 256.
const twinRounds = 4

// curveChord is the chord of the curve s.Curve[curve] that ends at its
// point k.
type curveChord struct{ curve, k int }

// partTwins gives a curve a point more where another curve has a chord
// with the same two ends, and the two pass apart between them, as a
// cylinder's circle does the side of a prism whose corners both lie on it.
// The pieces are different edges that the pieces of polygons can't tell
// apart: a chain was classified by the other's, and a face trimmed by both
// got the chord twice, where the sliver between them, thinner than the
// chord tolerance, belongs to one side only. The curve that bulges from
// the chord is halved where it is furthest off, and off the other.
func (s *SShell) partTwins() {
	for range twinRounds {
		cut := s.twinChords()
		if len(cut) == 0 {
			return
		}
		// Each curve's from its end, so that the places before hold.
		for _, t := range slices.Backward(cut) {
			c := &s.Curve[t.curve]
			mid, _ := c.chordMiddle(t.k)
			c.Points = slices.Insert(c.Points, t.k, SCurvePt{P: mid})
		}
	}
}

// twinChords are the chords partTwins halves, in the order of the curves
// and of their points.
func (s *SShell) twinChords() []curveChord {
	// The chords by the cell their middle is in, larger than the ends of
	// two that are one may lie apart.
	const size = 10 * splitEndTol
	type cell [3]int64
	cellOf := func(p geom.Vector) cell {
		at := func(x float64) int64 { return int64(math.Floor(x / size)) }
		return cell{at(p.X), at(p.Y), at(p.Z)}
	}
	chords := map[cell][]curveChord{}
	s.eachChord(func(t curveChord, p, q geom.Vector) {
		c := cellOf(p.Plus(q).ScaledBy(0.5))
		chords[c] = append(chords[c], t)
	})
	var out []curveChord
	s.eachChord(func(t curveChord, p, q geom.Vector) {
		c := cellOf(p.Plus(q).ScaledBy(0.5))
		for i := range 27 {
			near := cell{c[0] + int64(i%3) - 1, c[1] + int64(i/3%3) - 1, c[2] + int64(i/9) - 1}
			if slices.ContainsFunc(chords[near], func(o curveChord) bool { return s.bulgesFrom(t, o) }) {
				out = append(out, t)
				return
			}
		}
	})
	return out
}

// eachChord calls f with each chord, and its ends, of the curves that have
// an exact form.
func (s *SShell) eachChord(f func(t curveChord, p, q geom.Vector)) {
	for i := range s.Curve {
		c := &s.Curve[i]
		if !c.IsExact {
			continue
		}
		for k := 1; k < len(c.Points); k++ {
			if p, q := c.Points[k-1].P, c.Points[k].P; !p.Equals(q) {
				f(curveChord{i, k}, p, q)
			}
		}
	}
}

// bulgesFrom tells whether the chords t and o of two curves have the same
// ends, and t's curve leaves it between them, and o's curve too.
func (s *SShell) bulgesFrom(t, o curveChord) bool {
	if t.curve == o.curve {
		return false
	}
	ct, co := &s.Curve[t.curve], &s.Curve[o.curve]
	p, q := ct.Points[t.k-1].P, ct.Points[t.k].P
	op, oq := co.Points[o.k-1].P, co.Points[o.k].P
	if !(op.EqualsTol(p, splitEndTol) && oq.EqualsTol(q, splitEndTol) ||
		op.EqualsTol(q, splitEndTol) && oq.EqualsTol(p, splitEndTol)) {
		return false
	}
	mt, ok := ct.chordMiddle(t.k)
	if !ok || mt.Minus(p.Plus(q).ScaledBy(0.5)).Magnitude() <= missTol {
		return false
	}
	mo, ok := co.chordMiddle(o.k)
	return ok && mt.Minus(mo).Magnitude() > missTol
}

// chordMiddle is the point of the exact curve c nearest the middle of its
// chord ending at point k, and whether the curve has one between the
// chord's ends.
func (c *SCurve) chordMiddle(k int) (geom.Vector, bool) {
	p, q := c.Points[k-1].P, c.Points[k].P
	mid := p.Plus(q).ScaledBy(0.5)
	if c.Exact.Degree == 1 {
		return mid, true
	}
	t, _ := c.Exact.ClosestPointTo(mid, true)
	if t < 0 || t > 1 {
		return mid, false
	}
	at := c.Exact.PointAt(t)
	return at, at.Minus(mid).Magnitude() <= p.Minus(q).Magnitude()/2
}
