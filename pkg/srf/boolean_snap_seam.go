package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// Two cylinders of one radius whose axes cross touch at two points, where
// the ellipses they meet in cross (intersectEqualCylinders). A seam of one
// that passes a hair beside such a point cuts a face of its own off the
// result between itself and the ellipses: 0.017 mm wide where the seam of a
// cylinder of radius 46 passes 0.0085 mm off, and less than LengthEps away
// from the other cylinder all over, so that neither its sides nor chords clear
// of the other's can be told. The face is none of the shape's: it is there for
// where the circle the cylinder was drawn from begins. A cylinder turned about
// its own axis is the same cylinder, so where the Boolean failed, one whose side
// is whole is turned until the seam runs through the point.

// retryTurned makes the failed Boolean of a and b into s again with their
// cylinders' seams on the points where they touch (turnToTouches), and tells
// whether that made it. Only a Boolean that failed: a tee at 45° is made with
// some seams off the points and not with them on (failCrossingTouch, which
// meshes the result here as well).
func (s *SShell) retryTurned(a, b *SShell, op SurfaceCombineAs) bool {
	ta, tb := turnToTouches(a, b)
	if ta == a && tb == b {
		return false
	}
	w := SShell{Tol: s.Tol, finer: s.finer, Touch: s.Touch, pace: s.pace, stop: s.stop}
	w.makeBoolean(ta, snapOperands(ta, tb, op), op)
	if w.BooleanFailed {
		return false
	}
	*s = w
	return true
}

// turnToTouches is a and b with their cylinders' seams turned onto the
// points where they touch (turnedToTouches), or a and b themselves where
// there are none to turn.
func turnToTouches(a, b *SShell) (*SShell, *SShell) {
	sa, sb := roundSidesOf(a), roundSidesOf(b)
	chord := a.Tol.Or(b.Tol).ChordTolMm()
	return turnedToTouches(a, b, sa, sb, chord), turnedToTouches(b, a, sb, sa, chord)
}

// turnedToTouches is s, whose cylinders are sides, with each that has a seam
// beside a point where one of o's, others, touches it, and not through it,
// turned about its axis to take the seam there; or s itself. Beside is where
// the two cylinders are still within the chord tolerance of each other, a
// seam d off the point being about d²/2r from the other one.
func turnedToTouches(s, o *SShell, sides, others []roundSide, chord float64) *SShell {
	out := s
	for _, side := range sides {
		angle := side.toTouch(s, o, others)
		if d := math.Abs(angle) * side.r; d <= seamOnTouch || d*d >= 2*side.r*chord || !side.whole(s) {
			continue
		}
		if out == s {
			c := s.Clone()
			c.parts = slices.Clone(s.parts)
			out = &c
		}
		side.turn(out, angle)
	}
	return out
}

// seamOnTouch is how far off a touching point a seam may pass and be taken
// for running through it.
const seamOnTouch = geom.LengthEps / 100

// roundSide is the patches of a shell on one cylinder.
type roundSide struct {
	c, dir geom.Vector
	r      float64
	// patches are the places of the patches in the shell, and curves the
	// curves that trim them.
	patches []int
	curves  map[core.HSCurve]bool
}

// roundSidesOf are the cylinders of s.
func roundSidesOf(s *SShell) []roundSide {
	var sides []roundSide
	for i := range s.Surface {
		srf := &s.Surface[i]
		var of SBezier
		var along geom.Vector
		if srf.DegN != 1 || !srf.IsExtrusion(&of, &along) {
			continue
		}
		c, dir, r, ok := cylinderOfExtrusion(&of, along)
		if !ok {
			continue
		}
		k := slices.IndexFunc(sides, func(d roundSide) bool {
			return math.Abs(d.r-r) < lengthEps && d.dir.Cross(dir).Magnitude() < 1e-9 && c.DistanceToLine(d.c, d.dir) < lengthEps
		})
		if k < 0 {
			k = len(sides)
			sides = append(sides, roundSide{c: c, dir: dir, r: r, curves: map[core.HSCurve]bool{}})
		}
		sides[k].patches = append(sides[k].patches, i)
		for _, t := range srf.Trim {
			sides[k].curves[t.Curve] = true
		}
	}
	return sides
}

// toTouch is the least angle about d's axis that takes a seam of d onto a
// point where one of others, the cylinders of o, touches it; 0 where none
// does, or a seam is there.
func (d *roundSide) toTouch(s, o *SShell, others []roundSide) float64 {
	least := math.Inf(1)
	for _, e := range others {
		if math.Abs(d.r-e.r) > lengthEps {
			continue
		}
		ec, ok := equalCylindersOf(&s.Surface[d.patches[0]], &o.Surface[e.patches[0]])
		if !ok {
			continue
		}
		for h := range d.curves {
			sc := s.FindCurve(h)
			if sc == nil || !sc.IsExact || sc.Exact.Degree != 1 {
				continue
			}
			q := sc.Exact.Start().Minus(ec.o)
			for _, e := range []geom.Vector{ec.e1, ec.e1.ScaledBy(-1)} {
				angle := math.Atan2(d.dir.Dot(q.Cross(e)), q.Dot(e))
				if math.Abs(angle) < math.Abs(least) || angle == -least && angle > 0 {
					least = angle
				}
			}
		}
	}
	if math.IsInf(least, 1) {
		return 0
	}
	return least
}

// whole tells whether d is all of a cylinder's side, ending on whole circles
// of flat faces square to its axis and on nothing else: turned about the axis
// it is then the same solid. Not a side with a hole in it, nor one whose rim
// another curve ends at.
func (d *roundSide) whole(s *SShell) bool {
	for i := range s.Surface {
		srf := &s.Surface[i]
		mine := slices.Contains(d.patches, i)
		for _, t := range srf.Trim {
			if !d.curves[t.Curve] {
				continue
			}
			sc := s.FindCurve(t.Curve)
			if sc == nil || !sc.IsExact {
				return false
			}
			switch sc.Exact.Degree {
			case 1:
				if !mine || sc.Exact.Finish().Minus(sc.Exact.Start()).WithMagnitude(1).Cross(d.dir).Magnitude() > 1e-9 {
					return false
				}
			case 2:
				var c geom.Vector
				var r float64
				if !sc.Exact.IsCircle(d.dir, &c, &r) || c.DistanceToLine(d.c, d.dir) > lengthEps {
					return false
				}
				if !mine && !(srf.isPlane() && srf.NormalAt(0.5, 0.5).WithMagnitude(1).Cross(d.dir).Magnitude() < 1e-9) {
					return false
				}
			default:
				return false
			}
		}
	}
	var ends []geom.Vector
	for h := range d.curves {
		for _, p := range s.FindCurve(h).Points {
			if p.Vertex {
				ends = append(ends, p.P)
			}
		}
	}
	for i := range s.Curve {
		sc := &s.Curve[i]
		if d.curves[sc.H] {
			continue
		}
		for _, p := range sc.Points {
			if p.Vertex && slices.ContainsFunc(ends, p.P.Equals) {
				return false
			}
		}
	}
	return true
}

// turn turns d, a side of s, by angle about its axis: its patches, their
// curves, and those curves' trims of the flat faces it ends at.
func (d *roundSide) turn(s *SShell, angle float64) {
	q := geom.QuaternionFromAxisAngle(d.dir, angle)
	turned := func(p geom.Vector) geom.Vector { return d.c.Plus(q.Rotate(p.Minus(d.c))) }
	for _, i := range d.patches {
		srf := &s.Surface[i]
		for m := range srf.DegM + 1 {
			for n := range srf.DegN + 1 {
				srf.Ctrl[m][n] = turned(srf.Ctrl[m][n])
			}
		}
	}
	for i := range s.Curve {
		sc := &s.Curve[i]
		if !d.curves[sc.H] {
			continue
		}
		for k := range sc.Exact.Degree + 1 {
			sc.Exact.Ctrl[k] = turned(sc.Exact.Ctrl[k])
		}
		for k := range sc.Points {
			sc.Points[k].P = turned(sc.Points[k].P)
		}
	}
	for i := range s.Surface {
		for k := range s.Surface[i].Trim {
			t := &s.Surface[i].Trim[k]
			if d.curves[t.Curve] {
				t.StartP, t.FinishP = turned(t.StartP), turned(t.FinishP)
			}
		}
	}
}
