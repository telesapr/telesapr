package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// Two faces a ten-thousandth of a millimetre apart along a line, as a hole
// beside the rod's side it runs along, need chords as fine as that only
// beside the line: the gap grows with the square of the distance from it,
// and the chords that keep within a share of it with the distance itself.
// Meshed as finely all over (refine), the two take tens of thousands of
// triangles and cross still; meshed by the gap at each point they take some
// hundreds, a row more each time the gap is a fraction as wide.

// gradedRounds is how many times nearMesh.grade meshes the faces that lie
// near.
const gradedRounds = 5

// nearPair is two surfaces that lie near each other and share no edge, by
// their places in nearMesh.surfs, i < j.
type nearPair struct{ i, j int }

// nearGap is what is known of a nearPair: the least gap between the two
// where meshes crossed, and on which sides of j points of i lie there.
type nearGap struct {
	least        float64
	above, below bool
}

// grade meshes the faces that lie near each other where meshes cross, their
// chords sagging at each point by no more than a share of the gap there, and
// tells whether the meshes then close and cross nothing. It gives up where
// two of the surfaces cut through each other.
func (n *nearMesh) grade() bool {
	gaps := map[nearPair]*nearGap{}
	share, flats := nearGapShare, meshEar
	g := graded{n: n, tols: make([]Tolerance, len(n.surfs)), pts: make([][]SCurvePt, len(n.of.Curve))}
	for i, f := range n.surfs {
		g.tols[i] = f.Tol
	}
	for k := range n.of.Curve {
		g.pts[k] = n.of.Curve[k].Points
	}
	for round := range gradedRounds + 1 {
		at := n.crossings()
		switch {
		case len(at) == 0 && (round == 0 || n.closed()):
			return round > 0
		case round == gradedRounds:
			return false
		case len(at) == 0:
			// A flat end between two outlines that run as near: the ear
			// clipper finds no ear in the sliver between them, or finds
			// slivers it drops.
			if flats == meshCDT {
				return false
			}
			flats = meshCDT
		default:
			found := n.gapsAt(at, gaps)
			for _, p := range gaps {
				if p.above && p.below {
					return false
				}
			}
			if len(gaps) == 0 {
				return false
			}
			if !found {
				share /= 2
			}
		}
		if !g.mesh(gaps, share, flats) {
			return false
		}
	}
	return false
}

// gapsAt adds to gaps the pairs of faces that lie near each other where
// meshes cross at at, and the gap there, and tells whether it found a new
// pair or one much nearer than known. The meshes that cross are often not
// the two's own: beside a flat end, the chords of its outline on one of them
// cross the other. So the faces beside those that cross are looked at too.
func (n *nearMesh) gapsAt(at []crossing, gaps map[nearPair]*nearGap) (found bool) {
	beside := map[int][]int{}
	facesBy := func(i int) []int {
		if _, ok := beside[i]; !ok {
			b := []int{i}
			for _, t := range n.surfs[i].Trim {
				b = append(b, n.trims[t.Curve]...)
			}
			slices.Sort(b)
			beside[i] = slices.Compact(b)
		}
		return beside[i]
	}
	apart := map[int]*SSurface{}
	for _, c := range at {
		by := slices.Concat(facesBy(c.i), facesBy(c.j))
		slices.Sort(by)
		by = slices.DeleteFunc(slices.Compact(by), func(i int) bool {
			if apart[i] == nil {
				apart[i] = n.surfs[i].apart()
			}
			return apart[i].distanceTo(c.at) >= 2*n.surfs[i].Tol.ChordTolMm()
		})
		for k, i := range by {
			for _, j := range by[k+1:] {
				if n.shareCurve(i, j) {
					continue
				}
				var u, v float64
				apart[i].ClosestPointToUV(c.at, &u, &v, false)
				on := apart[i].PointAt(u, v)
				gap := max(apart[j].distanceTo(on), lengthEps)
				p := nearPair{i, j}
				g := gaps[p]
				if g == nil {
					g = &nearGap{least: gap}
					gaps[p] = g
					found = true
				} else if gap < g.least {
					found = found || gap < g.least/2
					g.least = gap
				}
				if i == min(c.i, c.j) && j == max(c.i, c.j) {
					switch side := apart[j].sideOf(on); {
					case side > 2*lengthEps:
						g.above = true
					case side < -2*lengthEps:
						g.below = true
					}
				}
			}
		}
	}
	return found
}

// shareCurve tells whether a curve trims both surfaces i and j.
func (n *nearMesh) shareCurve(i, j int) bool {
	return slices.ContainsFunc(n.surfs[i].Trim, func(t STrimBy) bool {
		return slices.Contains(n.trims[t.Curve], j)
	})
}

// distanceTo is how far p lies from the patch, its trims left out.
func (s *SSurface) distanceTo(p geom.Vector) float64 {
	var u, v float64
	s.ClosestPointToUV(p, &u, &v, false)
	return s.PointAt(min(max(u, 0), 1), min(max(v, 0), 1)).Minus(p).Magnitude()
}

// sideOf is how far p lies off the patch along its normal, 0 where the
// nearest point is past the patch's sides.
func (s *SSurface) sideOf(p geom.Vector) float64 {
	var u, v float64
	s.ClosestPointToUV(p, &u, &v, false)
	if u < 0 || u > 1 || v < 0 || v > 1 {
		return 0
	}
	return p.Minus(s.PointAt(u, v)).Dot(s.NormalAt(u, v).WithMagnitude(1))
}

// graded meshes a nearMesh by the gaps between its faces: tols and pts are
// the surfaces' tolerances and the curves' points as they were, which each
// round begins from.
type graded struct {
	n    *nearMesh
	tols []Tolerance
	pts  [][]SCurvePt
}

// mesh meshes the surfaces of the pairs gaps holds, sagging by share of the
// gap at most, and every surface on a curve that got points for it, the flat
// ones by flats. False where one is near another over too much of it
// (gradedLooks).
func (g *graded) mesh(gaps map[nearPair]*nearGap, share float64, flats meshWith) bool {
	n := g.n
	least := make([]map[int]float64, len(n.surfs))
	for i := range least {
		least[i] = map[int]float64{}
	}
	for p, gap := range gaps {
		least[p.i][p.j], least[p.j][p.i] = gap.least, gap.least
	}
	again := make([]bool, len(n.surfs))
	near := make([]func(geom.Vector) float64, len(n.surfs))
	for i := range n.surfs {
		if len(least[i]) == 0 {
			continue
		}
		again[i] = true
		near[i] = g.tolBeside(i, least[i], share)
		// The least a cell is cut to goes by the segments.
		was := g.tols[i]
		chord := was.ChordTolMm()
		for _, gap := range least[i] {
			chord = min(chord, share*gap)
		}
		segments := int(math.Ceil(float64(was.MaxSegments()) * math.Sqrt(was.ChordTolMm()/chord)))
		n.surfs[i].Tol = was.withChord(was.ChordTolMm(), segments)
	}
	more := make([][]SCurvePt, len(n.of.Curve))
	n.each(len(n.of.Curve), func(k int) {
		c := n.of.Curve[k]
		c.Points = g.pts[k]
		more[k] = g.followed(&c, least, share)
	})
	for k, pts := range more {
		if pts == nil {
			continue
		}
		n.of.Curve[k].Points = pts
		for _, i := range n.trims[n.of.Curve[k].H] {
			again[i] = true
		}
	}
	looks := make([]int, len(n.surfs))
	for i := range again {
		n.surfs[i].near = nil
		if near[i] != nil {
			n.surfs[i].near = func(p geom.Vector) float64 {
				if looks[i]++; looks[i] > gradedLooks {
					return math.Inf(1)
				}
				return near[i](p)
			}
		}
		n.again[i] = n.again[i] || again[i]
	}
	n.each(len(n.surfs), func(i int) {
		if !again[i] {
			return
		}
		with := meshByTol
		switch {
		case n.surfs[i].flat():
			with = flats
		case near[i] != nil:
			with = meshCDT
		}
		n.ms[i].Triangles = nil
		n.strays[i] = n.surfs[i].triangulate(n.of, &n.ms[i], with)
	})
	return slices.Max(looks) <= gradedLooks
}

// gradedLooks is how many times the gap is asked for while a surface is
// meshed, at most: about ten times for each triangle. A hole along a rod,
// 0.0001 mm from its side, takes under 3000; two faces as near all over, as a
// pin in its bore, would take millions, and are meshed alike all over
// (refine) in fewer triangles.
const gradedLooks = 100000

// tolBeside is the chord tolerance to mesh surface i at beside a point: its
// own, or share of the gap to the nearest of the surfaces least holds,
// taken as the least gap found to that one at least, since a patch may run
// on past its trims and through i. It projects on copies of its own.
func (g *graded) tolBeside(i int, least map[int]float64, share float64) func(geom.Vector) float64 {
	type other struct {
		f     *SSurface
		least float64
	}
	var others []other
	for j, f := range g.n.surfs {
		if gap, ok := least[j]; ok {
			others = append(others, other{f.apart(), gap})
		}
	}
	chord := g.tols[i].ChordTolMm()
	return func(p geom.Vector) float64 {
		tol := chord
		for _, o := range others {
			tol = min(tol, share*max(o.f.distanceTo(p), o.least))
		}
		return tol
	}
}

// followed is the points of c with those that keep its chords within what
// the surfaces it trims are meshed at (tolBeside), or nil where it needs no
// more or none of them is near another.
func (g *graded) followed(c *SCurve, least []map[int]float64, share float64) []SCurvePt {
	on := g.n.trims[c.H]
	var near []func(geom.Vector) float64
	for _, i := range on {
		if len(least[i]) > 0 {
			near = append(near, g.tolBeside(i, least[i], share))
		}
	}
	if near == nil {
		return nil
	}
	var sA, sB *SSurface
	if !c.IsExact && len(on) == 2 {
		sA, sB = g.n.surfs[on[0]].apart(), g.n.surfs[on[1]].apart()
	}
	pts, ok := c.followedBy(sA, sB, func(ps ...geom.Vector) float64 {
		tol := math.Inf(1)
		for _, p := range ps {
			for _, at := range near {
				tol = min(tol, at(p))
			}
		}
		return tol
	}, gradedSagSteps)
	if !ok || len(pts) <= len(c.Points) {
		return nil
	}
	return pts
}

// gradedSagSteps is how often a chord is halved at most to keep within a
// share of a gap: a chord of 10 mm down to 0.0025.
const gradedSagSteps = 12
