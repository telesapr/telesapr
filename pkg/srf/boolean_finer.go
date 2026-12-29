package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// finerTries is how many times a Boolean is made again at a finer chord
// tolerance (retryFiner), each half the one before.
const finerTries = 2

// finerSagSteps is how often a chord is halved at most to bring its sag
// under a finer tolerance: the sag falls fourfold with each halving.
const finerSagSteps = 8

// retryFiner makes the Boolean of a and b again where faces of the two
// lie closer than the chord tolerance, gap apart, and neither the
// Boolean as drawn nor the one fused gave a sound solid: at half the
// gap, then at half that. Two such faces that both bound the result, as
// the bore of a cap 0.038 mm outside its barrel's root cylinder bounds
// the ring the two engaged threads share, have meshes whose chords sag
// past each other at the tolerance asked for (0.0625 mm there), however
// right the trims are; at half the gap none can. The operands are
// followed at the finer tolerance too, as the outlines' chords sag as
// the faces do. The result keeps it (finer), so that what is made of
// it does not chord it coarser again. Where no result is sound so, the
// first that is once its mesh is refined is taken (soundRefined). It
// reports whether s is such a result.
func (s *SShell) retryFiner(a, b *SShell, gap float64, op SurfaceCombineAs) bool {
	return s.retryFinerBy(snapOperands, a, b, gap, op)
}

// retryFinerBy is retryFiner with the operands fused by snap.
func (s *SShell) retryFinerBy(snap func(a, b *SShell, op SurfaceCombineAs) *SShell, a, b *SShell, gap float64, op SurfaceCombineAs) bool {
	was := s.Tol
	chord := min(gap, was.ChordTolMm()) / 2
	var tried []SShell
	for range finerTries {
		if chord <= geom.LengthEps {
			break
		}
		// A chord's sag falls with the square of its length, so the most
		// segments a curve is cut into rises by the root.
		n := int(math.Ceil(float64(was.MaxSegments()) * math.Sqrt(was.ChordTolMm()/chord)))
		fine := was.withChord(chord, n)
		fa, ok := a.followedAt(fine)
		if !ok {
			break
		}
		s.paced()
		fb, ok := b.followedAt(fine)
		if !ok {
			break
		}
		s.paced()
		var w SShell
		w.Tol, w.pace, w.stop = fine, s.pace, s.stop
		w.Touch = s.Touch
		w.makeBoolean(fa, snap(fa, fb, op), op)
		w.finer = fine
		if !w.BooleanFailed && !w.meshUnsound() {
			*s = w
			return true
		}
		tried = append(tried, w)
		chord /= 2
	}
	// Threads of a close fit lie nearer than the chords sag even there,
	// and cross though the trims are right: a mesh refined is clear.
	for i := range tried {
		if tried[i].soundRefined() {
			*s = tried[i]
			return true
		}
	}
	return false
}

// withChord is t at the chord tolerance chord and n segments at most,
// its mesher and angular tolerance kept.
func (t Tolerance) withChord(chord float64, n int) Tolerance {
	t = t.resolved()
	t.chordTolMm, t.maxSegments, t.set = chord, n, true
	return t
}

// takeFiner sets s's tolerance to the finest of those its operands had
// to be made at (finer), where that is finer than its own: their faces
// lie so close that chords any coarser cross.
func (s *SShell) takeFiner(of ...*SShell) {
	for _, o := range of {
		if o.finer.IsSet() && (!s.finer.IsSet() || o.finer.ChordTolMm() < s.finer.ChordTolMm()) {
			s.finer = o.finer
		}
	}
	if s.finer.IsSet() && s.finer.ChordTolMm() < s.Tol.ChordTolMm() {
		s.Tol = s.finer
	}
}

// followedAt is a copy of s followed at t, finer than its own
// tolerance: its curves keep their points, and between two that the
// curve sags from by more than t's chord tolerance get points of the
// curve. False where a curve is known by its points alone, one of the
// faces it was marched between dropped by an earlier Boolean, and sags
// by more.
func (s *SShell) followedAt(t Tolerance) (*SShell, bool) {
	out := s.Clone()
	out.parts = slices.Clone(s.parts)
	out.SetTolerance(t)
	for i := range out.Curve {
		s.checkStop()
		c := &out.Curve[i]
		pts, ok := c.followed(out.FindSurface(c.SurfA), out.FindSurface(c.SurfB), t.ChordTolMm(), finerSagSteps)
		if !ok {
			return nil, false
		}
		c.Points = pts
	}
	return &out, true
}

// FollowedAt is s to be meshed at t where its curves were cut into
// points at a coarser chord tolerance, as a linked part's were when its
// file was saved: a face meshed at t still ends on its curves' points,
// and strays as far from them as their chords sag. The curves keep
// their points, with more between two that the curve sags from by more
// than t's chord tolerance, though an exact curve in about as many
// pieces as t allows stays as it is, and so does one known by its
// points alone. s itself, which isn't changed, is returned where none
// needs more, and its tolerance is left to the caller.
func (s *SShell) FollowedAt(t Tolerance) *SShell {
	if !(t.ChordTolMm() > 0) {
		return s
	}
	filled := make([][]SCurvePt, len(s.Curve))
	par.For(len(s.Curve), func(i int) {
		c := &s.Curve[i]
		steps := finerSagSteps
		if c.IsExact && len(c.Points) > 1 {
			steps = min(steps, int(math.Ceil(math.Log2(float64(t.MaxSegments())/float64(len(c.Points)-1)))))
		}
		if steps <= 0 {
			return
		}
		var sA, sB *SSurface
		if !c.IsExact {
			// Copies: projecting on a surface leaves a guess for the next
			// on it, and s may be read by others.
			sA, sB = s.FindSurface(c.SurfA).apart(), s.FindSurface(c.SurfB).apart()
		}
		if pts, ok := c.followed(sA, sB, t.ChordTolMm(), steps); ok && len(pts) > len(c.Points) {
			filled[i] = pts
		}
	})
	out := s
	for i, pts := range filled {
		if pts == nil {
			continue
		}
		if out == s {
			c := s.Clone()
			c.parts = slices.Clone(s.parts)
			out = &c
		}
		out.Curve[i].Points = pts
	}
	return out
}

// apart is a copy of s to project on, whose guesses (forgetGuess) are
// its own; nil for nil. A curved one has the grid ClosestPointTo starts
// its search from (closest_guess.go), without which each projection
// evaluated the surface at every point of it.
func (s *SSurface) apart() *SSurface {
	if s == nil {
		return nil
	}
	c := *s
	c.forgetGuess()
	c.guess, c.rays = nil, nil
	if _, _, _, plane := c.planeBasis(); !plane {
		c.guess = &guessCell{}
	}
	return &c
}

// followed is c's points, with those that bring its chords within tol of
// it, each halved up to steps times; sA and sB are the surfaces it was
// marched between. False where it was marched and is not found between
// two of them.
func (c *SCurve) followed(sA, sB *SSurface, tol float64, steps int) ([]SCurvePt, bool) {
	return c.followedBy(sA, sB, func(...geom.Vector) float64 { return tol }, steps)
}

// followedBy is followed with the tolerance tol gives for a chord from the
// points of the curve at its ends and between.
func (c *SCurve) followedBy(sA, sB *SSurface, tol func(...geom.Vector) float64, steps int) ([]SCurvePt, bool) {
	if len(c.Points) < 2 || c.IsExact && c.Exact.Degree < 2 {
		return c.Points, true
	}
	pts := []SCurvePt{c.Points[0]}
	p := c.chordEnd(c.Points[0].P)
	for k := 1; k < len(c.Points); k++ {
		q := c.chordEnd(c.Points[k].P)
		var ok bool
		if pts, ok = c.fillChord(sA, sB, pts, p, q, tol, steps); !ok {
			return nil, false
		}
		pts = append(pts, c.Points[k])
		p = q
	}
	return pts, true
}

// chordEnd is an end of a chord of a curve: its point, and for an exact
// curve its parameter there.
type chordEnd struct {
	p geom.Vector
	t float64
}

// chordEnd is the end of a chord at p, a point of c.
func (c *SCurve) chordEnd(p geom.Vector) chordEnd {
	e := chordEnd{p: p}
	if c.IsExact {
		e.t, _ = c.Exact.ClosestPointTo(p, true)
	}
	return e
}

// chordSpan is the parameters of the exact curve c at the ends of a chord
// from p to q.
func (c *SCurve) chordSpan(p, q chordEnd) (tp, tq float64) {
	tp, tq = p.t, q.t
	if start := c.Exact.Start(); start.Equals(c.Exact.Finish()) {
		// A closed curve's end is at both ends of its parameter.
		if tp > 0.5 && tq < 0.5 && p.p.Equals(start) {
			tp = 0
		} else if tp > 0.5 && tq < 0.5 && q.p.Equals(start) {
			tq = 1
		}
	}
	return tp, tq
}

// fillChord appends to pts the points of c between p and q, two of its
// points, that bring its chords within tol of it, by halving. False
// where c is marched and not found between them.
func (c *SCurve) fillChord(sA, sB *SSurface, pts []SCurvePt, p, q chordEnd, tolBy func(...geom.Vector) float64, steps int) ([]SCurvePt, bool) {
	tol := tolBy(p.p, q.p)
	mid := p.p.Plus(q.p).ScaledBy(0.5)
	half := q.p.Minus(p.p).Magnitude() / 2
	if steps == 0 || half <= tol {
		// No curve worth a chord sags from it by more than half its
		// length.
		return pts, true
	}
	var m geom.Vector
	if c.IsExact {
		tp, tq := c.chordSpan(p, q)
		m = c.Exact.PointAt((tp + tq) / 2)
		if m.Minus(mid).Magnitude() > half {
			return pts, false
		}
	} else {
		if sA == nil || sB == nil {
			return pts, false
		}
		m = sA.ClosestPointOnThisAndSurface(sB, mid)
		if !(m.Minus(mid).Magnitude() < half) || !onSurface(sA, m) || !onSurface(sB, m) {
			return pts, false
		}
	}
	if m.DistanceToLine(p.p, q.p.Minus(p.p)) <= min(tol, tolBy(m)) {
		return pts, true
	}
	at := c.chordEnd(m)
	pts, ok := c.fillChord(sA, sB, pts, p, at, tolBy, steps-1)
	if !ok {
		return pts, false
	}
	return c.fillChord(sA, sB, append(pts, SCurvePt{P: m}), at, q, tolBy, steps-1)
}
