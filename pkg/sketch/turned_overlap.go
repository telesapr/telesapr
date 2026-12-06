package sketch

import (
	"errors"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// ErrTurnedProfilesOverlap is the problem of a lathe, a revolve or a
// helix of loops on opposite sides of the axis whose turned shapes
// overlap, or touch, and could not be united into one solid: some
// helices whose pitch brings one loop's turn into or onto the other's
// (rectangles 6 high at a pitch of 11, or touching at 12 over a turn
// and a half), a pair on a plane leaning to the axis revolved a little
// way. Each loop's solid
// alone is sound, but the two together, appended, are not one solid,
// and their overlap would be counted twice.
var ErrTurnedProfilesOverlap = errors.New("loops on opposite sides of the axis sweep through the same space")

// overlapAdvice is what that problem tells the user to do about it.
const overlapAdvice = "draw them on one side of the axis, or move them apart"

// overlapSamples is how many pieces each curve is cut into for its
// loop set's extent along and out from the axis; the extent is widened
// by overlapPad of the profile's reach, far more than a curve that
// fine strays from its chords, so that a pair is never taken for apart
// where it meets.
const (
	overlapSamples = 64
	overlapPad     = 1e-3
)

// turnedExtent is a loop set's extent in the half-plane a turn about an
// axis folds every point onto, along the axis (z) and out from it (r);
// the side of the line it lies on, +1 or -1, where the motion runs
// along its plane; whether that plane holds the axis; and a point of
// the set past the line.
type turnedExtent struct {
	z0, z1, r0, r1 float64
	side           float64
	planar         bool
	at             geom.Vector
}

// meets reports whether the extents meet within pad, the first moved
// along the axis by any shift from lo to hi.
func (a turnedExtent) meets(b turnedExtent, lo, hi, pad float64) bool {
	return a.z0+lo <= b.z1+pad && b.z0 <= a.z1+hi+pad && a.r0 <= b.r1+pad && b.r0 <= a.r1+pad
}

// turnedExtentOf is the loop set's extent about the axis through pt
// along the unit axis; ok false where the set reaches neither side of
// the line where the motion runs along its plane, or the plane is
// square to the axis, every set turning in circles of its own plane.
func turnedExtentOf(sbls *srf.SBezierLoopSet, pt, axis geom.Vector) (e turnedExtent, ok bool) {
	n := sbls.Normal.WithMagnitude(1)
	var g func(geom.Vector) float64
	if e.planar = holdsAxis(sbls, n, pt, axis); e.planar {
		side := n.Cross(axis).WithMagnitude(1)
		g = func(q geom.Vector) float64 { return q.Minus(pt).Dot(side) }
	} else {
		// As turnStraddle's velocity along the normal, for a turn
		// alone: an advance along the axis moves every point alike.
		across := n.Cross(axis)
		if across.Magnitude() < 1e-12 {
			return e, false
		}
		scale, c := 1/across.Magnitude(), -pt.Dot(across)
		g = func(q geom.Vector) float64 { return (q.Dot(across) + c) * scale }
	}
	if p, hi := loopSetReaches(sbls, g, 1); hi {
		e.side, e.at = 1, p
	} else if p, lo := loopSetReaches(sbls, g, -1); lo {
		e.side, e.at = -1, p
	} else {
		return e, false
	}
	e.z0, e.z1, e.r0, e.r1 = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, l := range loopsOf(sbls) {
		for i := range l.Curves {
			b := &l.Curves[i]
			for k := range overlapSamples + 1 {
				q := b.PointAt(float64(k) / overlapSamples).Minus(pt)
				z := q.Dot(axis)
				r := q.Minus(axis.ScaledBy(z)).Magnitude()
				e.z0, e.z1 = math.Min(e.z0, z), math.Max(e.z1, z)
				e.r0, e.r1 = math.Min(e.r0, r), math.Max(e.r1, r)
			}
		}
	}
	return e, true
}

// turnedMeeting is a point where the turned shapes of two of the loop
// sets may meet, turned about the axis through pt along the unit axis
// by da while advancing dx along it, and whether there is one. Only
// sets on opposite sides of the line where the motion runs along their
// plane can: on one side every point of the plane turns through a
// circle no other point of that side does, so sets apart in the plane
// stay apart. A set on the other side is carried onto the first's
// half-plane by half a turn in a plane that holds the axis, and by some
// turn short of a whole one in a plane leaning to it, plus any number
// of whole turns, as far as the motion turns; a helix moves it along
// the axis by its advance over that turn. So a revolve of less than half
// a turn keeps sets through the axis apart. The extents are compared,
// not the loops, so a pair taken to meet may not: it is united all the
// same, which costs a Boolean and makes the same solid.
func turnedMeeting(sets []srf.SBezierLoopSet, pt, axis geom.Vector, da, dx float64) (geom.Vector, bool) {
	if len(sets) < 2 {
		return geom.Vector{}, false
	}
	turn := math.Abs(da)
	k := 0.0
	if turn > 0 {
		k = math.Abs(dx) / turn
	}
	var ext []turnedExtent
	reach := 1.0
	for i := range sets {
		if e, ok := turnedExtentOf(&sets[i], pt, axis); ok {
			reach = math.Max(reach, math.Max(e.r1, math.Max(math.Abs(e.z0), math.Abs(e.z1))))
			ext = append(ext, e)
		}
	}
	pad := overlapPad*reach + core.LengthEps
	for i := range ext {
		for j := i + 1; j < len(ext); j++ {
			if at, ok := extentsMeet(ext[i], ext[j], pt, axis, turn, k, pad); ok {
				return at, true
			}
		}
	}
	return geom.Vector{}, false
}

// overlapTurnEps is how far short of the turn that would carry one set
// onto the other a motion may stop and still be taken to reach it: a
// revolve of exactly half a turn brings the sets' end faces together.
const overlapTurnEps = 1e-9

// extentsMeet is where the turned shapes of the sets of extents a and b
// may meet, turned by turn radians and moved k along the axis a radian,
// and whether they may.
func extentsMeet(a, b turnedExtent, pt, axis geom.Vector, turn, k, pad float64) (geom.Vector, bool) {
	if a.side == b.side || a.planar != b.planar {
		return geom.Vector{}, false
	}
	shift, ok := 0.0, false
	if a.planar {
		// Carried onto each other by half a turn and whole turns
		// more, either way.
		for off := math.Pi; off <= turn+overlapTurnEps; off += 2 * math.Pi {
			if a.meets(b, -k*off, -k*off, pad) {
				shift, ok = -k*off, true
				break
			}
			if a.meets(b, k*off, k*off, pad) {
				shift, ok = k*off, true
				break
			}
		}
	} else if turn > 0 && a.meets(b, -k*turn, k*turn, pad) {
		ok = true
	}
	if !ok {
		return geom.Vector{}, false
	}
	// Marked in the middle of where they meet, out from the axis
	// towards b's point.
	z := (math.Max(a.z0+shift, b.z0) + math.Min(a.z1+shift, b.z1)) / 2
	r := (math.Max(a.r0, b.r0) + math.Min(a.r1, b.r1)) / 2
	q := b.at.Minus(pt)
	out := q.Minus(axis.ScaledBy(q.Dot(axis)))
	if out.Magnitude() < core.LengthEps {
		out = axis.NormalDir(0)
	}
	return pt.Plus(axis.ScaledBy(z)).Plus(out.WithMagnitude(r)), true
}

// uniteTurned is the solid of the loop sets turned by build, each set's
// alone and then united, for sets whose turned shapes meet; nil where a
// Boolean fails or the union is not sound.
func uniteTurned(sets []srf.SBezierLoopSet, tol srf.Tolerance, build func(sh *srf.SShell, set *srf.SBezierLoopSet)) *srf.SShell {
	parts := make([]*srf.SShell, 0, len(sets))
	for i := range sets {
		sh := &srf.SShell{Tol: tol}
		build(sh, &sets[i])
		parts = append(parts, sh)
	}
	return joinStretches(parts, tol)
}

// turnSets turns the loop sets into the group's shell with build, each
// appended to it, or, where turnedMeeting finds two whose turned shapes
// may meet, united; where they can't be, the group's problem is set and
// it makes no solid.
func (g *Group) turnSets(sk *Sketch, sets []srf.SBezierLoopSet, pt, axis geom.Vector, da, dx float64, build func(sh *srf.SShell, set *srf.SBezierLoopSet)) {
	at, meet := turnedMeeting(sets, pt, axis, da, dx)
	if !meet {
		for i := range sets {
			build(&g.ThisShell, &sets[i])
		}
		return
	}
	if sh := uniteTurned(sets, g.ThisShell.Tol, build); sh != nil {
		g.ThisShell = *sh
		return
	}
	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	g.setProblem(&at, "%v: %s", ErrTurnedProfilesOverlap, overlapAdvice)
}
