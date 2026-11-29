package sketch

import (
	"errors"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// ErrHelixTurnsOverlap is the problem of a helix whose turns sweep
// through the same space: a loop whose extent along the axis is more
// than the helix's advance over a turn meets its own next turn, or
// another loop's on the same side of the axis. The turns are one
// helical sweep, not solids to unite, and the overlap would be counted
// twice; turns lying on each other over a face, as those of a
// rectangle exactly a pitch high, leave faces on faces. Turns touching
// along a curve, as a thread's ridges a pitch wide at their feet do,
// are made.
var ErrHelixTurnsOverlap = errors.New("the helix's turns sweep through the same space")

// turnsAdvice is what that problem tells the user to do about it.
const turnsAdvice = "make the pitch at least the profile's extent along the axis, or the profile shorter"

// foldedSet is a loop set folded into the half-plane at its reference
// direction ref, out from the axis: each point is at its distance r
// from the axis and at its height along it less the advance its turn
// from ref carries it, so that the helix's section at any angle is the
// folded set moved along the axis. seg holds its loops' chords as
// pairs of (r, z) points; side is the side of the line where the
// motion runs along the plane, as turnedExtentOf has it.
type foldedSet struct {
	seg            [][2][2]float64
	z0, z1, r0, r1 float64
	th0, th1       float64 // the turns of its points from ref
	ref            geom.Vector
	side           float64
}

// foldSet folds the loop set about the axis through pt along the unit
// axis for a helix advancing k along it a radian; ok false where the set
// reaches neither side of the line where the motion runs along its
// plane, or winds about the axis, which a fold can't take.
func foldSet(sbls *srf.SBezierLoopSet, pt, axis geom.Vector, k float64) (f foldedSet, ok bool) {
	e, ok := turnedExtentOf(sbls, pt, axis)
	if !ok {
		return f, false
	}
	q := e.at.Minus(pt)
	f.ref = q.Minus(axis.ScaledBy(q.Dot(axis)))
	if f.ref.Magnitude() < core.LengthEps {
		return f, false
	}
	f.ref = f.ref.WithMagnitude(1)
	f.side = e.side
	across := axis.Cross(f.ref)
	f.z0, f.z1, f.r0, f.r1 = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	f.th0, f.th1 = math.Inf(1), math.Inf(-1)
	for _, l := range loopsOf(sbls) {
		var pts [][2]float64
		for i := range l.Curves {
			b := &l.Curves[i]
			for s := range overlapSamples {
				d := b.PointAt(float64(s) / overlapSamples).Minus(pt)
				z := d.Dot(axis)
				out := d.Minus(axis.ScaledBy(z))
				th := math.Atan2(out.Dot(across), out.Dot(f.ref))
				if math.Abs(th) > 0.75*math.Pi {
					return f, false
				}
				p := [2]float64{out.Magnitude(), z - k*th}
				f.th0, f.th1 = math.Min(f.th0, th), math.Max(f.th1, th)
				f.r0, f.r1 = math.Min(f.r0, p[0]), math.Max(f.r1, p[0])
				f.z0, f.z1 = math.Min(f.z0, p[1]), math.Max(f.z1, p[1])
				pts = append(pts, p)
			}
		}
		for i := range pts {
			f.seg = append(f.seg, [2][2]float64{pts[i], pts[(i+1)%len(pts)]})
		}
	}
	return f, true
}

// across is the folded set's section at the height z, moved dz along
// the axis: the distances from the axis where its chords cross that
// height, in order, each pair one span inside.
func (f *foldedSet) across(z, dz float64) []float64 {
	var rs []float64
	z -= dz
	for _, s := range f.seg {
		a, b := s[0], s[1]
		if (a[1] <= z) == (b[1] <= z) {
			continue
		}
		t := (z - a[1]) / (b[1] - a[1])
		rs = append(rs, a[0]+t*(b[0]-a[0]))
	}
	slices.Sort(rs)
	return rs
}

// spansOverlap is how far the spans of a and b, each pairs of
// distances in order, overlap, and the middle of their widest overlap.
func spansOverlap(a, b []float64) (most, at float64) {
	for i := 0; i+1 < len(a); i += 2 {
		for j := 0; j+1 < len(b); j += 2 {
			lo, hi := math.Max(a[i], b[j]), math.Min(a[i+1], b[j+1])
			if hi-lo > most {
				most, at = hi-lo, (lo+hi)/2
			}
		}
	}
	return most, at
}

// overlapAt is a place (r, z) where the folded set a, moved dz along
// the axis, and b overlap by more than pad, and whether there is one.
// Between two heights where a chord of either ends, every section's
// spans move linearly, so their overlap is sought at a few heights
// inside each such slab: touching sets, whose sections overlap nowhere
// by more than the chords' sag, are apart unless their boundaries lie
// on each other (boundariesLie).
func overlapAt(a, b *foldedSet, dz, pad float64) (r, z float64, ok bool) {
	lo, hi := math.Max(a.z0+dz, b.z0), math.Min(a.z1+dz, b.z1)
	if hi-lo < -pad || math.Min(a.r1, b.r1)-math.Max(a.r0, b.r0) < -pad {
		return 0, 0, false
	}
	var zs []float64
	for _, f := range []struct {
		s  *foldedSet
		dz float64
	}{{a, dz}, {b, 0}} {
		for _, s := range f.s.seg {
			if z := s[0][1] + f.dz; z > lo && z < hi {
				zs = append(zs, z)
			}
		}
	}
	zs = append(zs, lo, hi)
	slices.Sort(zs)
	zs = slices.Compact(zs)
	for i := 0; i+1 < len(zs); i++ {
		for _, t := range []float64{0.25, 0.5, 0.75} {
			z := zs[i] + t*(zs[i+1]-zs[i])
			if most, at := spansOverlap(a.across(z, dz), b.across(z, 0)); most > pad {
				return at, z, true
			}
		}
	}
	return boundariesLie(a, b, dz, pad)
}

// boundariesLie is a place (r, z) where the boundaries of the folded
// set a, moved dz along the axis, and b lie on each other over more
// than pad, and whether there is one: turns touching over a face, not
// along a curve, as a rectangle exactly a pitch high does, leave a
// solid whose faces lie on one another, which Check Solid fails. A
// thread's ridges a pitch wide at their feet touch only at a point of
// each section, along a curve.
func boundariesLie(a, b *foldedSet, dz, pad float64) (r, z float64, ok bool) {
	shared := 0.0
	for _, sa := range a.seg {
		p0 := [2]float64{sa[0][0], sa[0][1] + dz}
		u := [2]float64{sa[1][0] - sa[0][0], sa[1][1] - sa[0][1]}
		n := math.Hypot(u[0], u[1])
		if n < pad {
			continue
		}
		u = [2]float64{u[0] / n, u[1] / n}
		for _, sb := range b.seg {
			var t [2]float64
			on := true
			for i, q := range sb {
				d := [2]float64{q[0] - p0[0], q[1] - p0[1]}
				if math.Abs(d[0]*u[1]-d[1]*u[0]) > pad {
					on = false
					break
				}
				t[i] = d[0]*u[0] + d[1]*u[1]
			}
			if !on {
				continue
			}
			lo, hi := math.Max(0, math.Min(t[0], t[1])), math.Min(n, math.Max(t[0], t[1]))
			if hi > lo {
				shared += hi - lo
				if shared > pad {
					m := (lo + hi) / 2
					return p0[0] + m*u[0], p0[1] + m*u[1], true
				}
			}
		}
	}
	return 0, 0, false
}

// helixTurnsMeet is a point where the helix of the loop sets, turned
// about the axis through pt along the unit axis by da while advancing
// dx along it, meets one of its own turns, and whether it does. Each
// set is folded into a half-plane (foldSet), where every section of the
// helix is the folded sets moved along the axis, a set again for each
// whole turn the helix makes past it, by the advance over a turn. Two
// of those copies of one set, or of two sets on one side of the axis,
// overlap where the helix meets itself; sets on opposite sides are
// turnedMeeting's.
func helixTurnsMeet(sets []srf.SBezierLoopSet, pt, axis geom.Vector, da, dx float64) (geom.Vector, bool) {
	if da == 0 || dx == 0 {
		return geom.Vector{}, false
	}
	k := dx / da
	lead := 2 * math.Pi * k
	var fs []foldedSet
	reach := 1.0
	for i := range sets {
		if f, ok := foldSet(&sets[i], pt, axis, k); ok {
			reach = math.Max(reach, math.Max(f.r1, math.Max(math.Abs(f.z0), math.Abs(f.z1))))
			fs = append(fs, f)
		}
	}
	pad := overlapPad*reach + core.LengthEps
	turn := math.Abs(da)
	for i := range fs {
		for j := i; j < len(fs); j++ {
			a, b := &fs[i], &fs[j]
			if a.side != b.side {
				continue
			}
			// b's reference turned from a's: in a's frame, b's folded
			// points are moved back by the advance over that turn, and
			// a's moved on is compared with b where it is. Copies a
			// whole turn apart either way; of one set, one way does.
			off := math.Atan2(b.ref.Dot(axis.Cross(a.ref)), b.ref.Dot(a.ref))
			spread := math.Max(a.th1, b.th1+off) - math.Min(a.th0, b.th0+off)
			for m := 1; 2*math.Pi*float64(m) <= turn+spread+overlapTurnEps; m++ {
				for _, sign := range []float64{1, -1} {
					if i == j && sign < 0 {
						continue
					}
					if r, z, ok := overlapAt(a, b, sign*float64(m)*lead+k*off, pad); ok {
						return pt.Plus(axis.ScaledBy(z)).Plus(b.ref.ScaledBy(r)), true
					}
				}
			}
		}
	}
	return geom.Vector{}, false
}

// refuseHelixTurns refuses a helix whose turns meet one another, the
// problem marked where they do.
func (g *Group) refuseHelixTurns(sets []srf.SBezierLoopSet, pt, axis geom.Vector, da, dx float64) bool {
	at, ok := helixTurnsMeet(sets, pt, axis, da, dx)
	if ok {
		g.setProblem(&at, "%v: %s", ErrHelixTurnsOverlap, turnsAdvice)
	}
	return ok
}
