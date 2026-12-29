package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// Two faces that lie nearer each other than their chords sag have meshes
// that cross, however right their trims are. Nothing inside the faces
// cures it alone: their outlines' chords sag as much. So the curves
// between them get more points, for the faces on either side of each,
// which keeps the mesh closed, and the two faces are meshed as finely,
// until neither's chords reach the other. The rest of the shell keeps
// its mesh. Faces that near only along a line or at a point can take more
// triangles than that allows: they are meshed by the gap at each point then
// (grade).

// nearRounds is how many times nearMesh.refine meshes the faces that
// still cross at a finer tolerance.
const nearRounds = 4

// nearGapShare is the share of the gap between two faces each may sag
// by: both then leave a fifth of it. Where a triangle strays further
// than its tolerance, the next round is finer.
const nearGapShare = 0.4

// nearFinest is the most a face's tolerance is cut in a round.
const nearFinest = 64

// nearLeastShare is the least share of the shell's chord tolerance a
// face is meshed at: at 1/1024 a chord is 1/32 as long. Faces that
// touch, or cut through each other, have no gap to reach.
const nearLeastShare = 1.0 / 1024

// nearMaxTriangles bounds about how many triangles a round makes of the
// faces that cross.
const nearMaxTriangles = 200000

// nearMesh is the meshes of some of a shell's surfaces, being refined
// where they cross.
type nearMesh struct {
	// of is the shell with curves of its own, more points on those
	// refined; its surfaces are the shell's.
	of *SShell
	// surfs are the surfaces ms are the meshes of, copies whose
	// tolerances are those they are meshed at.
	surfs  []*SSurface
	ms     []SMesh
	strays []bool
	// trims are the surfaces, by their places in surfs, that each curve
	// trims.
	trims map[core.HSCurve][]int
	// again are the surfaces meshed again, and crossed is set once
	// meshes were found to cross.
	again   []bool
	crossed bool
	// cut is set once the surfaces themselves were found to cross
	// (cutThrough).
	cut bool
}

func newNearMesh(s *SShell, ms []SMesh, strays []bool, surfs []*SSurface) *nearMesh {
	of := *s
	of.Curve = slices.Clone(s.Curve)
	n := &nearMesh{of: &of, ms: slices.Clone(ms), strays: slices.Clone(strays), trims: map[core.HSCurve][]int{}, again: make([]bool, len(ms))}
	for i, f := range surfs {
		n.surfs = append(n.surfs, f.apart())
		for _, t := range f.Trim {
			if on := n.trims[t.Curve]; !slices.Contains(on, i) {
				n.trims[t.Curve] = append(on, i)
			}
		}
	}
	return n
}

// crossing is a place where an edge of the mesh of surface i, from a to
// b, passes through surface j's.
type crossing struct {
	i, j     int
	at, a, b geom.Vector
}

// meshCheckPaceEvery is how many triangles are looked at between paces.
const meshCheckPaceEvery = 1024

// crossings are where an edge of one surface's mesh passes through a
// triangle of another's, as a check of the whole mesh finds it
// (STriangle.edgeOn).
func (n *nearMesh) crossings() []crossing {
	var all SMesh
	var face []int
	for i := range n.ms {
		all.Triangles = append(all.Triangles, n.ms[i].Triangles...)
		for range n.ms[i].Triangles {
			face = append(face, i)
		}
	}
	tree := NewMeshTreeBy(&all, n.of.paced)
	found := make([][]crossing, (len(all.Triangles)+meshCheckPaceEvery-1)/meshCheckPaceEvery)
	n.each(len(found), func(c int) {
		var near []int
		lo := c * meshCheckPaceEvery
		for k := lo; k < min(lo+meshCheckPaceEvery, len(all.Triangles)); k++ {
			tr := &all.Triangles[k]
			for e := range 3 {
				a, b := tr.vertex(e), tr.vertex((e+1)%3)
				near = tree.AppendNearSegment(near[:0], a, b, lengthEps)
				for _, o := range near {
					if face[o] == face[k] {
						continue
					}
					var info EdgeOnInfo
					other := &all.Triangles[o]
					if other.edgeOn(a, b, true, &info); !info.IntersectsMesh {
						continue
					}
					nn := other.Normal().WithMagnitude(1)
					found[c] = append(found[c], crossing{face[k], face[o], geom.AtIntersectionOfPlaneAndLine(nn, other.A.Dot(nn), a, b), a, b})
				}
			}
		}
	})
	return slices.Concat(found...)
}

// nearCutLeast is the fewest crossings cutThrough judges by, nearCutMost
// the most it looks at.
const (
	nearCutLeast = 8
	nearCutMost  = 64
)

// cutThrough tells whether the surfaces cross at at and not only their
// meshes: an edge's ends are points of its surface, or a hair off it,
// and lie on either side of the other there, on one side of it where the
// two are only near. An edge by the side of a face may reach past it,
// where the surface it is cut from runs on, so one in four is let off.
// Of the crossings of the tests' sweeps that cut themselves four in five
// and more lie so, and under half of those of meshes refined clear.
func (n *nearMesh) cutThrough(at []crossing) bool {
	if len(at) < nearCutLeast {
		return false
	}
	k := min(len(at), nearCutMost)
	through := make([]bool, k)
	n.each(k, func(i int) {
		c := at[i*len(at)/k]
		f := n.surfs[c.j].apart()
		side := func(p geom.Vector) float64 {
			var u, v float64
			f.ClosestPointToUV(p, &u, &v, false)
			d := p.Minus(f.PointAt(u, v)).Dot(f.NormalAt(u, v).WithMagnitude(1))
			if math.Abs(d) < nearCutShare*f.Tol.ChordTolMm() {
				return 0
			}
			return d
		}
		through[i] = side(c.a)*side(c.b) < 0
	})
	cut := 0
	for _, t := range through {
		if t {
			cut++
		}
	}
	return 4*cut >= 3*k
}

// nearCutShare is the share of the chord tolerance an end of an edge
// lies off a surface at least to be on a side of it.
const nearCutShare = 1e-3

// each calls f with 0 to k-1, at once unless the shell is paced.
func (n *nearMesh) each(k int, f func(int)) {
	if n.of.pace != nil {
		for i := range k {
			n.of.paced()
			f(i)
		}
		return
	}
	par.For(k, func(i int) {
		n.of.checkStop()
		f(i)
	})
}

// refine meshes the faces that cross, and those that share a curve with
// them, finer and finer until none do, and tells whether it came to
// that with the meshes closed. It gives up where the surfaces themselves
// cross (cutThrough), and where the second finer mesh crosses in as many
// places as the first: they touch, and there is no gap to mesh for.
func (n *nearMesh) refine() bool {
	was := 0
	for round := range nearRounds + 1 {
		at := n.crossings()
		if len(at) == 0 {
			return round > 0 && n.closed()
		}
		n.crossed = true
		if round == nearRounds || round > 1 && len(at) >= was {
			break
		}
		if n.cut = n.cutThrough(at); n.cut || !n.finer(at) {
			break
		}
		was = len(at)
	}
	return false
}

// closed tells whether every edge of the faces refined has its mate: two
// faces that end on curves of their own, one on the other, as a file's
// may, would part where one curve got points and the other none.
func (n *nearMesh) closed() bool {
	mc := newMeshCheck(n.ms, n.of)
	return !slices.Contains(mc.find.unsound(n.of, n.ms, func(i int) bool { return n.again[i] }), true)
}

// finer is a round of refine: it meshes the faces that cross at at, and
// tells whether there was a finer mesh to make. The tolerance a face
// needs is told from the gap between the two surfaces themselves at the
// crossings, the middle one of them, as near an edge the two share there
// is next to none; it is half what it was at least.
func (n *nearMesh) finer(at []crossing) bool {
	want := make([]float64, len(n.surfs))
	for i, f := range n.surfs {
		want[i] = f.Tol.ChordTolMm()
	}
	asked := make([]float64, len(at))
	n.each(len(at), func(k int) {
		p := at[k].at
		on := func(f *SSurface) geom.Vector {
			f = f.apart()
			var u, v float64
			f.ClosestPointToUV(p, &u, &v, false)
			return f.PointAt(u, v)
		}
		asked[k] = nearGapShare * on(n.surfs[at[k].i]).Minus(on(n.surfs[at[k].j])).Magnitude()
	})
	of := make([][]float64, len(n.surfs))
	for k, c := range at {
		of[c.i] = append(of[c.i], asked[k])
		of[c.j] = append(of[c.j], asked[k])
	}
	straight := n.straightBetween(at)
	for i, gaps := range of {
		if len(gaps) == 0 {
			continue
		}
		slices.Sort(gaps)
		was := want[i]
		want[i] = max(gaps[len(gaps)/2], was/nearFinest)
		if want[i] > was/2 {
			// Finer than the gap asks, and crossing still.
			want[i] = was / 2
			if n.hasStraight(i, straight) {
				want[i] = was
			}
		}
	}
	least := nearLeastShare * n.of.Tol.ChordTolMm()
	// A face bent both ways takes triangles as its tolerance falls.
	total := 0.0
	for i, f := range n.surfs {
		if len(of[i]) > 0 {
			total += float64(len(n.ms[i].Triangles)) * f.Tol.ChordTolMm() / max(want[i], least)
		}
	}
	coarser := max(1, total/nearMaxTriangles)
	again := make([]bool, len(n.surfs))
	some := false
	for i, f := range n.surfs {
		was := f.Tol
		chord := coarser * max(want[i], least)
		if chord >= was.ChordTolMm() {
			continue
		}
		// A chord's sag falls with the square of its length.
		segments := int(math.Ceil(float64(was.MaxSegments()) * math.Sqrt(was.ChordTolMm()/chord)))
		f.Tol = was.withChord(chord, segments)
		again[i], some = true, true
	}
	if !some && len(straight) == 0 {
		return false
	}
	n.followCurves(again, straight)
	for i := range again {
		n.again[i] = n.again[i] || again[i]
	}
	n.each(len(n.surfs), func(i int) {
		if again[i] {
			n.ms[i].Triangles = nil
			// A face that crosses is kept off the ear clipper, whatever
			// it takes.
			with := meshByTol
			if len(of[i]) > 0 && !n.surfs[i].flat() {
				with = meshCDT
			}
			n.strays[i] = n.surfs[i].triangulate(n.of, &n.ms[i], with)
		}
	})
	return true
}

// straightBetween are the straight edges between two surfaces that cross
// at at. Two ruled faces that twist about the edge they share, as a
// loft's sides from one corner to the next, are each a fan of triangles
// on it, however fine inside: one long flat triangle on the whole edge,
// turned as the face is at neither end, crosses the other's. The edge
// sags from nothing, so only points put on it for this cure that.
func (n *nearMesh) straightBetween(at []crossing) map[core.HSCurve]bool {
	pairs := map[[2]int]bool{}
	for _, c := range at {
		pairs[[2]int{min(c.i, c.j), max(c.i, c.j)}] = true
	}
	out := map[core.HSCurve]bool{}
	for i := range n.of.Curve {
		c := &n.of.Curve[i]
		on := n.trims[c.H]
		if len(on) == 2 && pairs[[2]int{min(on[0], on[1]), max(on[0], on[1])}] && c.isStraight() {
			out[c.H] = true
		}
	}
	return out
}

// hasStraight reports whether one of the curves straight trims surface i.
func (n *nearMesh) hasStraight(i int, straight map[core.HSCurve]bool) bool {
	for _, t := range n.surfs[i].Trim {
		if straight[t.Curve] {
			return true
		}
	}
	return false
}

// nearStraightParts is how many pieces a round cuts the longest chords
// of a straight edge into.
const nearStraightParts = 4

// cutStraight is the points of a straight curve with its chords cut to a
// nearStraightParts'th of the longest.
func cutStraight(pts []SCurvePt) []SCurvePt {
	long := 0.0
	for k := 1; k < len(pts); k++ {
		long = max(long, pts[k].P.Minus(pts[k-1].P).Magnitude())
	}
	out := pts[:1:1]
	for k := 1; k < len(pts); k++ {
		a, b := pts[k-1].P, pts[k].P
		parts := int(math.Ceil(b.Minus(a).Magnitude()*nearStraightParts/long - 1e-6))
		for j := 1; j < parts; j++ {
			out = append(out, SCurvePt{P: a.Plus(b.Minus(a).ScaledBy(float64(j) / float64(parts)))})
		}
		out = append(out, pts[k])
	}
	return out
}

// followCurves gives the curves that trim the surfaces again marks
// points enough for the finest of the tolerances of those they trim, the
// straight ones pieces, and marks every surface trimmed by a curve that
// got some.
func (n *nearMesh) followCurves(again []bool, straight map[core.HSCurve]bool) {
	marked := slices.Clone(again)
	more := make([][]SCurvePt, len(n.of.Curve))
	n.each(len(n.of.Curve), func(k int) {
		c := &n.of.Curve[k]
		if straight[c.H] {
			more[k] = cutStraight(c.Points)
			return
		}
		on := n.trims[c.H]
		tol := math.Inf(1)
		for _, i := range on {
			if marked[i] {
				tol = min(tol, n.surfs[i].Tol.ChordTolMm())
			}
		}
		if math.IsInf(tol, 1) {
			return
		}
		// A marched curve is found again between the two faces it trims,
		// the ones it was marched between or what was kept of them.
		var sA, sB *SSurface
		if !c.IsExact && len(on) == 2 {
			sA, sB = n.surfs[on[0]].apart(), n.surfs[on[1]].apart()
		}
		if pts, ok := c.followed(sA, sB, tol, finerSagSteps); ok && len(pts) > len(c.Points) {
			more[k] = pts
		}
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
}
