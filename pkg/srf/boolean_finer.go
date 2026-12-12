package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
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
// it does not chord it coarser again. It reports whether s is such a
// result.
func (s *SShell) retryFiner(a, b *SShell, gap float64, op SurfaceCombineAs) bool {
	was := s.Tol
	chord := min(gap, was.ChordTolMm()) / 2
	for range finerTries {
		if chord <= geom.LengthEps {
			return false
		}
		// A chord's sag falls with the square of its length, so the most
		// segments a curve is cut into rises by the root.
		n := int(math.Ceil(float64(was.MaxSegments()) * math.Sqrt(was.ChordTolMm()/chord)))
		fine := was.withChord(chord, n)
		fa, ok := a.followedAt(fine)
		if !ok {
			return false
		}
		fb, ok := b.followedAt(fine)
		if !ok {
			return false
		}
		var w SShell
		w.Tol, w.pace = fine, s.pace
		w.Touch = s.Touch
		w.makeBoolean(fa, snapOperands(fa, fb, op), op)
		if !w.BooleanFailed && !w.meshUnsound() {
			w.finer = fine
			*s = w
			return true
		}
		chord /= 2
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
	tol := t.ChordTolMm()
	for i := range out.Curve {
		c := &out.Curve[i]
		if len(c.Points) < 2 || c.IsExact && c.Exact.Degree < 2 {
			continue
		}
		pts := []SCurvePt{c.Points[0]}
		for k := 1; k < len(c.Points); k++ {
			var ok bool
			if pts, ok = out.fillChord(c, pts, c.Points[k-1].P, c.Points[k].P, tol, finerSagSteps); !ok {
				return nil, false
			}
			pts = append(pts, c.Points[k])
		}
		c.Points = pts
	}
	return &out, true
}

// fillChord appends to pts the points of c between p and q, two of its
// points, that bring its chords within tol of it, by halving. False
// where c is marched and not found between them.
func (s *SShell) fillChord(c *SCurve, pts []SCurvePt, p, q geom.Vector, tol float64, steps int) ([]SCurvePt, bool) {
	mid := p.Plus(q).ScaledBy(0.5)
	half := q.Minus(p).Magnitude() / 2
	if steps == 0 || half <= tol {
		// No curve worth a chord sags from it by more than half its
		// length.
		return pts, true
	}
	var m geom.Vector
	if c.IsExact {
		tp, _ := c.Exact.ClosestPointTo(p, true)
		tq, _ := c.Exact.ClosestPointTo(q, true)
		m = c.Exact.PointAt((tp + tq) / 2)
	} else {
		sA, sB := s.FindSurface(c.SurfA), s.FindSurface(c.SurfB)
		if sA == nil || sB == nil {
			return pts, false
		}
		m = sA.ClosestPointOnThisAndSurface(sB, mid)
		if !(m.Minus(mid).Magnitude() < half) || !onSurface(sA, m) || !onSurface(sB, m) {
			return pts, false
		}
	}
	if m.DistanceToLine(p, q.Minus(p)) <= tol {
		return pts, true
	}
	pts, ok := s.fillChord(c, pts, p, m, tol, steps-1)
	if !ok {
		return pts, false
	}
	return s.fillChord(c, append(pts, SCurvePt{P: m}), m, q, tol, steps-1)
}
