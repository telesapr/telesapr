package topo

import (
	"errors"
	"maps"
	"math"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Rolling-ball fillets (roadmap 22.2): the blend along an edge between
// two faces of any kind, which step 10's exact construction doesn't
// cover: a cylinder meeting a cylinder at an angle, a spout on a pot,
// spheres, tori, B-spline faces. A ball of the fillet's radius rolls
// along the edge touching both faces; the fillet is the surface it
// sweeps between the two curves where it touches them.
//
// The ball's centre at a point of the edge is found where the two faces
// moved by the radius meet (each face's offset, as 22.1 makes it, but
// found point by point): from the tangent planes at the faces' nearest
// points, again until it stays. Its section, the arc between the two
// points it touches about its centre, lies on the surface the ball
// sweeps, whatever plane picks the ball, since each face's normal there
// is square to the way the centre moves. The fillet is the surface
// through the sections (srf.SkinThrough), sections added until it lies
// within a tenth of the chord tolerance of the faces and the ball.
//
// The faces are cut back along the curves the ball touches, which are
// the fillet's own edges: the strip between the edge and that curve
// goes, with the pieces of the seams between a face's patches that
// cross it, each seam cut where the curve crosses it, and the fillet's
// patches go in, one between each two sections.
//
// The edge is a chain of edges between the two faces, across their
// seams: closed, as where a spout meets a pot or one pipe another, or
// open, ending at each end where it meets a flat face, as a band's side
// on a cone ends at the band's end and at the base (rollingend.go). A
// chamfer is made the same way, its sections straight from the points
// at its distance along each face, in the plane square to the edge.

// errNotRolling says that the rolling ball doesn't take the edge at
// all, so that the reason step 10's construction gave stands.
var errNotRolling = errors.New("topo: not an edge for a rolling ball")

// rbFoot is the point of a face (a patch) nearest a point: the patch,
// its parameters there, the point and the face's outward normal.
type rbFoot struct {
	f    int
	u, v float64
	p, n geom.Vector
}

// rbSection is the ball at one place along the edge: its centre and
// the points it touches on each side.
type rbSection struct {
	s    float64
	c    geom.Vector
	foot [2]rbFoot
	arc  srf.BSplineCurve
	// cutN and cutD are the plane an open fillet's end section lies in
	// (conicIn), cutN zero for the ball's own.
	cutN geom.Vector
	cutD float64
	// footS are, for an end section, the arc lengths of the ball's own
	// sections each foot is taken from; hasFootS says it has them.
	footS    [2]float64
	hasFootS bool
}

// footAt is the arc length of the ball's own section side k's foot of
// sec is taken from: its own, but for an end section's.
func (sec *rbSection) footAt(k int) float64 {
	if sec.hasFootS {
		return sec.footS[k]
	}
	return sec.s
}

// rollingBall is a fillet's edge, its two sides, and the ball.
type rollingBall struct {
	t *Topology
	// fadeIn lets trace start the fillet where the crease fades in, at
	// the chain's start, as well as end it where it fades out (finish).
	fadeIn bool
	// lastFoot is, by side, one more than the place among the side's
	// faces of the one footNear last found a foot within; 0 for none.
	// It only orders the search, so a chain's sections may be found on
	// several goroutines at once (atOnce) whatever it holds.
	lastFoot [2]atomic.Int32
	// atOnce lets a chain find its sections on several goroutines at
	// once (each) and keep what it found (endSection, mitreInterior):
	// set while a mitred group's chains are blended (blendingAtOnce),
	// traced and mitred, their shell's surfaces projected on
	// independently (srf.SShell.ProjectIndependently), so that a
	// section is the same whatever was projected before it.
	atOnce bool
	// r is the ball's radius, or a chamfer's distance, the larger of its
	// two; d a chamfer's distances on side 0's faces and on side 1's.
	r      float64
	d      [2]float64
	flat   bool
	sigma  float64 // 1 for a convex edge, whose ball lies inside the solid
	pieces []ChainPiece
	verts  []int // the chain's vertices, verts[i] where piece i starts
	side   [2][]int
	// poleOf is, for a face of side taken in round a pole near the chain
	// that the edge doesn't reach (addPoleFaces), the pole.
	poleOf map[int]geom.Vector
	// poleSnaps are the sections whose foot is put on a pole it passes
	// within a speck of (nearPoles).
	poleSnaps []rbPoleSnap
	// rampSkips are the seams crossed within a ramp a hair short of an
	// inside mitre left without a section (rampSkipNear).
	rampSkips []rbRampSkip
	closed    bool
	// For an open chain, the flat faces it ends at, at its start and its
	// end.
	ends [2]*rbEnd
	// endS are the arc lengths where the points the ball touches each
	// face and its arc's middle lie in each end's flat face's plane;
	// target, where the ball's own sections take over from the conics.
	endS   [2][3]float64
	target [2]float64
	// fitCuts makes an open fillet's end sections the quintics fitted to
	// where the swept surface meets their planes, not conics
	// (planeCutSection).
	fitCuts bool
	// easeRamp has the feet of the end sections between the flat face's
	// conic and the ball's own leave the ball's at the ball's pace
	// (rampS), for a skin whose sides ran back on themselves there.
	// blendOpen sets it and keeps it where the eased blend works, and a
	// later blend of the chain starts eased: one with a section more
	// between two run-offs (rollingBallFillet's splitAt), or a lone
	// chain's at other spans after its patches failed (blendGroup).
	// That is meant. What made the skin run back is the feet's paces
	// along the edge, which come from the ends (endS, target) and are
	// the same in every blend of the chain, and an eased ramp is sound
	// wherever an even one is: its feet each move one way, its sections
	// are spaced as the even ramp's, and the misfit is checked as
	// before. Only a chain with no mitre is eased (rampable), so a
	// mitred group's chains never carry it (rbBlendState keeps it for
	// the order's sake). No test reaches a later blend of an eased chain
	// (2026-11-18).
	easeRamp bool
	// splitAt are arc lengths a section is put at besides the ball's
	// own: between the cuts of two ends that run off, so that no patch
	// is cut by both (runOffApart).
	splitAt []float64
	// spans is how many quintic spans of equal length every section is
	// split into (splitSection), 0 or 1 for one: two so that the end
	// section on a curved face can follow it round a wide corner, or a
	// section near a mitre the mitre; four for a mitre at fine tolerances.
	spans int
	// kinks are the arc parameters at which every section of a chain
	// whose end is the larger at a mitre of two radii has a corner
	// (rollingkink.go): a knot of full multiplicity, where spans'
	// knots would be.
	kinks []float64
	// mitreC are the ball's centres near each end of a mitred chain, and
	// mitreS the arc lengths of its mitre (mitreRoots).
	mitreC [2]*rbCentres
	mitreS [2][]float64
	// centresMu and rootsMu guard mitreC and mitreS, each end's worked
	// out once by whichever goroutine asks first.
	centresMu, rootsMu [2]sync.Mutex
	// mitreIn are the arc lengths between each end's mitre's ends
	// (mitreInterior), under interiorMu.
	mitreIn    [2]*rbMitreInterior
	interiorMu [2]sync.Mutex
	// endKept is each end's last section as endSection last found it,
	// under endMu, where it keeps it (keepsEndSection).
	endKept [2]*rbEndKept
	endMu   [2]sync.Mutex
	// kept are the chain's sections found while it is blended, nil
	// when they are not kept (blendingAtOnce).
	kept *rbKept
	// uvLoops are faces' trims in their patches' (u, v), filled on
	// first use under uvMu.
	uvLoops map[int][][]geom.Vector
	uvMu    sync.Mutex
	// tangentFaces are the flat faces an end that runs off past a curved
	// next face adds there, tangent to it (rollingrunoff_tangent.go).
	tangentFaces []tangentFace
	// The edge, densely, on both faces, with the arc length along it.
	pts    []geom.Vector
	tan    []geom.Vector
	arcl   []float64
	length float64
	tol    float64
	// nrm is the faces' normals at pts, zero where the crease fades
	// (fadePoint): how fast they and the edge turn spaces a chamfer's
	// sections (flatSpacing).
	nrm [][2]geom.Vector
}

// smoothEdge reports whether edge x joins two faces that meet smoothly
// along it, as the patches of one face do at a seam.
func (t *Topology) smoothEdge(x int) bool {
	if t.Edges[x].Seam {
		return true
	}
	ed := &t.Edges[x]
	fs := t.EdgeFaces(x)
	if len(ed.CoEdges) != 2 || fs[0] < 0 || fs[1] < 0 || fs[0] == fs[1] {
		return false
	}
	a, b := t.Surface(fs[0]), t.Surface(fs[1])
	if a == nil || b == nil {
		return false
	}
	for _, p := range edgeSamples(ed.Points) {
		var ua, va, ub, vb float64
		a.ClosestPointToUV(p, &ua, &va, true)
		b.ClosestPointToUV(p, &ub, &vb, true)
		na, nb := a.NormalAt(ua, va), b.NormalAt(ub, vb)
		if na.Magnitude() == 0 || nb.Magnitude() == 0 {
			continue
		}
		if na.WithMagnitude(1).Dot(nb.WithMagnitude(1)) < seamCos {
			return false
		}
	}
	return true
}

// Smooth reports whether edge e is a seam where its two faces go on
// into each other without a crease, as the patches of a loft or of a
// file's face cut along its cells do: no fillet or chamfer rounds it.
func (t *Topology) Smooth(e int) bool { return t.smoothEdge(e) }

// blendNext is the edge that goes on from e at vertex v as one edge of
// the solid between the same two faces: the only edge there, other than
// e, that is not smooth; -1 when there is none.
func (t *Topology) blendNext(e, v int) int {
	var cands []int
	for _, x := range t.Vertices[v].Edges {
		if x == e || t.smoothEdge(x) {
			continue
		}
		cands = append(cands, x)
	}
	if len(cands) > 1 {
		// A crease that fades out at v, as a loft's between two side
		// patches at its round top, is no corner there: the edge goes on
		// past it.
		cands = slices.DeleteFunc(cands, func(x int) bool { return t.smoothAt(x, t.Vertices[v].P) })
	}
	if len(cands) != 1 {
		return -1
	}
	return cands[0]
}

// smoothAt reports whether edge x's two faces meet tangentially at p, a
// point of the edge.
func (t *Topology) smoothAt(x int, p geom.Vector) bool {
	fs := t.EdgeFaces(x)
	if len(t.Edges[x].CoEdges) != 2 || fs[0] < 0 || fs[1] < 0 || fs[0] == fs[1] {
		return false
	}
	a, b := t.Surface(fs[0]), t.Surface(fs[1])
	if a == nil || b == nil {
		return false
	}
	var ua, va, ub, vb float64
	a.ClosestPointToUV(p, &ua, &va, true)
	b.ClosestPointToUV(p, &ub, &vb, true)
	na, nb := a.NormalAt(ua, va), b.NormalAt(ub, vb)
	if na.Magnitude() == 0 || nb.Magnitude() == 0 {
		return false
	}
	return na.WithMagnitude(1).Dot(nb.WithMagnitude(1)) >= seamCos
}

// blendChain is the edge of the solid through edge e, across the seams
// of the faces at it, and whether it closes.
func (t *Topology) blendChain(e int) ([]ChainPiece, []int, bool) {
	pieces := []ChainPiece{{Edge: e}}
	verts := []int{t.Edges[e].V[0]}
	seen := map[int]bool{e: true}
	v := t.Edges[e].V[1]
	for cur := e; ; {
		if v == verts[0] {
			if t.blendNext(cur, v) == e {
				return pieces, verts, true
			}
			// Back at its start across a crease, a third edge there: open,
			// both its ends at that vertex (a mitre, rollingmitre.go).
			break
		}
		nx := t.blendNext(cur, v)
		if nx < 0 || seen[nx] {
			break
		}
		seen[nx] = true
		rev := t.Edges[nx].V[1] == v
		pieces = append(pieces, ChainPiece{Edge: nx, Reversed: rev})
		verts = append(verts, v)
		cur = nx
		if rev {
			v = t.Edges[nx].V[0]
		} else {
			v = t.Edges[nx].V[1]
		}
	}
	verts = append(verts, v)
	return pieces, verts, false
}

// closeAtSquareSeam is the closed chain pieces through verts begun at
// the vertex where the seams of the faces at its sides, the smooth edges
// there other than the chain's, run most nearly square to it. The ball's
// point crosses such a seam at the vertex itself, in the section through
// it, and the fillet closes round there; a seam that leans along the
// chain, as the fillet of a rib's slope rounded before its foot, is
// crossed off the vertex, and closing there leaves the faces' trims open.
func (t *Topology) closeAtSquareSeam(pieces []ChainPiece, verts []int) ([]ChainPiece, []int) {
	n := len(pieces)
	best, bestLean := 0, math.Inf(1)
	for i := range n {
		v := verts[i]
		in, out := pieces[(i+n-1)%n], pieces[i]
		dir := edgeDirAt(t, out.Edge, v).Minus(edgeDirAt(t, in.Edge, v))
		if dir.Magnitude() < geom.LengthEps {
			continue
		}
		dir = dir.WithMagnitude(1)
		lean := 0.0
		for _, x := range t.Vertices[v].Edges {
			if x != in.Edge && x != out.Edge {
				lean = math.Max(lean, math.Abs(edgeDirAt(t, x, v).Dot(dir)))
			}
		}
		if i == 0 && lean <= squareSeam {
			// The chain begins at a square seam already, as picked.
			return pieces, verts
		}
		if lean < bestLean-1e-9 {
			best, bestLean = i, lean
		}
	}
	if best == 0 {
		return pieces, verts
	}
	rp := append(append([]ChainPiece{}, pieces[best:]...), pieces[:best]...)
	rv := append(append([]int{}, verts[best:n]...), verts[:best]...)
	return rp, rv
}

// squareSeam is how far a seam may lean along a chain, as the cosine of
// their angle, and still be square to it.
const squareSeam = 1e-6

// edgeDirAt is the direction edge x leaves vertex v along.
func edgeDirAt(t *Topology, x, v int) geom.Vector {
	pts := t.Edges[x].Points
	if t.Edges[x].V[0] == v {
		return pts[1].Minus(pts[0]).WithMagnitude(1)
	}
	return pts[len(pts)-2].Minus(pts[len(pts)-1]).WithMagnitude(1)
}

// blendChainBack goes on with an open chain before its first piece, as
// far as it goes as one edge between the same two faces.
func (t *Topology) blendChainBack(pieces []ChainPiece, verts []int) ([]ChainPiece, []int) {
	seen := map[int]bool{}
	for _, pc := range pieces {
		seen[pc.Edge] = true
	}
	cur, v := pieces[0].Edge, verts[0]
	for {
		nx := t.blendNext(cur, v)
		if nx < 0 || seen[nx] {
			return pieces, verts
		}
		seen[nx] = true
		// The piece runs into v from w.
		rev := t.Edges[nx].V[0] == v
		w := t.Edges[nx].V[0]
		if rev {
			w = t.Edges[nx].V[1]
		}
		pieces = append([]ChainPiece{{Edge: nx, Reversed: rev}}, pieces...)
		verts = append([]int{w}, verts...)
		cur, v = nx, w
	}
}

// joinedAt reports whether faces a and b are one face at vertex v, or
// two patches of one meeting smoothly there.
func (t *Topology) joinedAt(v, a, b int) bool {
	if a == b {
		return true
	}
	for _, x := range t.Vertices[v].Edges {
		fs := t.EdgeFaces(x)
		if (fs[0] == a && fs[1] == b || fs[0] == b && fs[1] == a) && (t.smoothEdge(x) || t.smoothAt(x, t.Vertices[v].P)) {
			return true
		}
	}
	return false
}

// generalBlendEdge reports whether edge e is curved, or straight with a
// curved face at it, a rolling ball's to round when step 10's
// construction doesn't take it.
func (t *Topology) generalBlendEdge(e int) bool {
	fs := t.EdgeFaces(e)
	if fs[0] < 0 || fs[1] < 0 || len(t.Edges[e].CoEdges) != 2 {
		return false
	}
	if !t.Straight(e) {
		return true
	}
	_, flat0 := t.planarNormal(fs[0])
	_, flat1 := t.planarNormal(fs[1])
	return !flat0 || !flat1
}

// newRollingBall works out the chain through edge e and its sides.
func (t *Topology) newRollingBall(e int, size blendSize, flat bool) (*rollingBall, error) {
	rb, err := t.newChain(e, size, flat)
	if err != nil {
		return nil, err
	}
	if err := rb.finish(); err != nil {
		return nil, err
	}
	return rb, nil
}

// newChain is the chain through edge e, its sides and its ends, the ends
// of its own that meet in a mitre marked; finish traces it, when every
// mitre's ends are known.
func (t *Topology) newChain(e int, size blendSize, flat bool) (*rollingBall, error) {
	at := midpoint(t.Edges[e].Points)
	pieces, verts, closed := t.blendChain(e)
	if !closed {
		// Walk back from e's start too: the chain may go on before it.
		pieces, verts = t.blendChainBack(pieces, verts)
	}
	if closed {
		pieces, verts = t.closeAtSquareSeam(pieces, verts)
	}
	rb := &rollingBall{t: t, flat: flat, pieces: pieces, verts: verts, closed: closed}
	// Each piece's faces, side by side with the first's.
	fs := t.EdgeFaces(pieces[0].Edge)
	first := fs
	cur := fs
	seen := [2]map[int]bool{{}, {}}
	for i, pc := range pieces {
		g := t.EdgeFaces(pc.Edge)
		if i > 0 {
			v := verts[i]
			switch {
			case t.joinedAt(v, cur[0], g[0]) && t.joinedAt(v, cur[1], g[1]):
			case t.joinedAt(v, cur[0], g[1]) && t.joinedAt(v, cur[1], g[0]):
				g[0], g[1] = g[1], g[0]
			default:
				return nil, filletErr(t.Vertices[v].P, "the edge goes on between other faces here")
			}
		}
		cur = g
		for k := range 2 {
			if !seen[k][g[k]] {
				seen[k][g[k]] = true
				rb.side[k] = append(rb.side[k], g[k])
			}
		}
	}
	for k := range 2 {
		for _, f := range rb.side[k] {
			if seen[1-k][f] {
				return nil, filletErr(at, "the edge has one face on both its sides")
			}
		}
	}
	d, err := t.sizeOn(e, size, flat)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(rb.side[0], t.EdgeFaces(e)[0]) {
		d[0], d[1] = d[1], d[0]
	}
	rb.d, rb.r = d, math.Max(d[0], d[1])
	rb.addPoleFaces()
	rb.tol = math.Max(t.shell.Tol.ChordTolMm()/10, 1e-6)
	if !closed {
		for k, at := range []struct {
			v     int
			faces [2]int
			edge  int
		}{{verts[0], first, pieces[0].Edge}, {verts[len(verts)-1], cur, pieces[len(pieces)-1].Edge}} {
			end, err := t.rbEndAt(at.v, at.faces, at.edge)
			if err != nil {
				return nil, err
			}
			rb.ends[k] = end
		}
		rb.edgeTurn()
		rb.markMitre()
	}
	return rb, nil
}

// finish traces the chain's edge on its faces, sets its mitres' planes,
// and finds which way it turns (turn).
func (rb *rollingBall) finish() error {
	err := rb.trace()
	if !rb.closed && rb.ends[0] != nil && !rb.ends[0].mitre && !rb.ends[0].pivot && (errors.Is(err, errFadeStart) || err != nil && len(rb.pts) == 0) {
		// The crease fades out where the chain starts, or is tangent
		// there: from its other end it may fade out towards this one.
		first := err
		rb.reverse()
		if rerr := rb.trace(); rerr == nil && rb.ends[1].fade {
			err = nil
		} else {
			rb.reverse()
			err = first
			// Faded out at both ends, as a crease that turns back past
			// where it faded does up to a ring where it fades again: the
			// fillet widens from nothing and narrows to nothing.
			rb.reset()
			rb.fadeIn = true
			if rerr := rb.trace(); rerr == nil && rb.ends[0].fade && rb.ends[1].fade {
				err = nil
			} else {
				rb.fadeIn = false
				rb.reset()
				if errors.Is(first, errFadeStart) {
					err = filletErr(rb.t.Vertices[rb.verts[0]].P, "the faces meet tangent here: a fillet rounds an edge where they meet at an angle")
				}
			}
		}
	}
	if err != nil {
		return err
	}
	rb.turn()
	if err := insideMitres([]*rollingBall{rb}); err != nil {
		return err
	}
	return rb.mitrePlane()
}

// turn sets sigma, which way the edge turns.
func (rb *rollingBall) turn() {
	// Convex when face 0 runs away from face 1's outside, seen at the
	// middle of the edge, away from an open chain's ends.
	mi := len(rb.pts) / 2
	p := rb.pts[mi]
	a, b := rb.foot(0, p), rb.foot(1, p)
	d0 := rb.into(0, mi, a.n)
	rb.sigma = 1
	if d0.Dot(b.n) > 0 {
		rb.sigma = -1
	}
}

// splitMitreSeams splits, once for each mitre, a seam of the face both
// its chains share that leaves the mitre's vertex under it, as where a
// boss's corner stands on the seam between a cylinder's quarters, at the
// point the mitre meets it: each chain's cut back then drops the piece
// back to the vertex from its own patch of the face.
func splitMitreSeams(sh *srf.SShell, bls []*rbBlend) error {
	done := map[int]bool{}
	for _, bl := range bls {
		rb := bl.rb
		if rb.closed {
			continue
		}
		for k, end := range rb.ends {
			if end == nil || !end.mitre || done[end.v] {
				continue
			}
			arc := bl.secs[0].arc
			if k == 1 {
				arc = bl.secs[len(bl.secs)-1].arc
			}
			qs, ok := rb.mitreSeam(k, arc)
			if !ok {
				continue
			}
			done[end.v] = true
			if err := splitNearest(sh, qs, rb.t.Vertices[end.v].P); err != nil {
				return filletErr(qs, "the fillet's mitre doesn't meet the seam it stands on here: make it smaller")
			}
		}
	}
	return nil
}

// mitreSeam is the point where the mitre arc at end k meets the face
// both sides share, when a seam of that face leaves the end's vertex
// through it.
func (rb *rollingBall) mitreSeam(k int, arc srf.BSplineCurve) (geom.Vector, bool) {
	t := rb.t
	end := rb.ends[k]
	qs := arc.Ctrl[len(arc.Ctrl)-1]
	if end.ban[1] >= 0 {
		qs = arc.Ctrl[0]
	}
	for _, x := range t.Vertices[end.v].Edges {
		if !t.Edges[x].Seam {
			continue
		}
		if distanceToPolyline(qs, t.Edges[x].Points) < math.Max(rb.tol, geom.LengthEps) {
			return qs, true
		}
	}
	return geom.Vector{}, false
}

// edgeTurn sets sigma before the chain is traced, as turn does from the
// traced edge: an open chain's creases are told apart by the side its
// ball lies on (concaveAt). The way into either side's face from the
// edge, found by a step that lands on that face, says it: convex where
// it runs away from the other face's outside. It is looked for at the
// middle of each piece and a quarter of the way from each end, until a
// step lands; where none does, sigma stays unset.
func (rb *rollingBall) edgeTurn() {
	step := math.Max(1e-4*rb.r, 1e-5)
	for _, pc := range rb.pieces {
		pts := rb.t.Edges[pc.Edge].Points
		n := len(pts)
		if n < 2 {
			continue
		}
		for _, i := range []int{n / 2, n / 4, 3 * n / 4} {
			i = min(max(i, 1), n-1)
			a, b := pts[i-1], pts[i]
			tan := b.Minus(a)
			if tan.Magnitude() < geom.LengthEps {
				continue
			}
			p := a.Plus(b).ScaledBy(0.5)
			f := [2]rbFoot{rb.foot(0, p), rb.foot(1, p)}
			if s, ok := rb.turnFrom(tan, f, step); ok {
				rb.sigma = s
				return
			}
		}
	}
}

// turnFrom is which way the edge turns where the ball's feet on its two
// sides are f, the edge running along tan there: whether a step of step
// from either foot, square to the edge in its face, lands on that face,
// and if so the sign of where it goes against the other face's normal.
func (rb *rollingBall) turnFrom(tan geom.Vector, f [2]rbFoot, step float64) (float64, bool) {
	for k := range 2 {
		// From the face's own point: a curved edge's chord lies off it.
		d := tan.Cross(f[k].n).WithMagnitude(1)
		for _, sg := range []float64{1, -1} {
			q := f[k].p.Plus(d.ScaledBy(sg * step))
			x := rb.foot(k, q)
			if !rb.t.onFace(x.f, x.p) || x.p.Minus(q).Magnitude() >= 0.1*step {
				continue
			}
			if d.ScaledBy(sg).Dot(f[1-k].n) > 0 {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, false
}

// foot is the point of side k's faces nearest x. Past an open chain's
// ends the ball runs on outside the solid, on the faces' surfaces
// carried on past their patches' sides: a patch that holds the point
// within its own (u, v) is taken first, else the one it lies least
// outside of.
func (rb *rollingBall) foot(k int, x geom.Vector) rbFoot {
	return rb.footNear(k, x, rbNear{end: -1})
}

// rbTried is a face footNear projected on: the foot, how far it lies
// past the face's patch in its parameters, and how far from the point.
type rbTried struct {
	ok   bool
	foot rbFoot
	out  float64
	d    float64
}

// boxDistance is how far x lies from the box of patch s's control
// points, which holds the patch.
func boxDistance(s *srf.SSurface, x geom.Vector) float64 {
	lo, hi := s.Ctrl[0][0], s.Ctrl[0][0]
	for i := 0; i <= s.DegM; i++ {
		for j := 0; j <= s.DegN; j++ {
			c := s.Ctrl[i][j]
			lo = geom.Vector{X: math.Min(lo.X, c.X), Y: math.Min(lo.Y, c.Y), Z: math.Min(lo.Z, c.Z)}
			hi = geom.Vector{X: math.Max(hi.X, c.X), Y: math.Max(hi.Y, c.Y), Z: math.Max(hi.Z, c.Z)}
		}
	}
	dx := math.Max(0, math.Max(lo.X-x.X, x.X-hi.X))
	dy := math.Max(0, math.Max(lo.Y-x.Y, x.Y-hi.Y))
	dz := math.Max(0, math.Max(lo.Z-x.Z, x.Z-hi.Z))
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// footNear is foot near an end of a mitred chain (rollingmitre.go),
// where side k's face across the crease is not taken, and past the end
// only the end's own face is: the ball there runs on along its own face
// carried on past the crease.
func (rb *rollingBall) footNear(k int, x geom.Vector, nr rbNear) rbFoot {
	return rb.footBy(k, x, nr, false)
}

// footBy is footNear, the feet projected by srf.SSurface.Project where
// robust, for a section whose plain steps didn't settle.
func (rb *rollingBall) footBy(k int, x geom.Vector, nr rbNear, robust bool) rbFoot {
	ban, only := -1, -1
	if nr.end >= 0 && rb.ends[nr.end] != nil && rb.ends[nr.end].ban[k] >= 0 {
		ban = rb.ends[nr.end].ban[k]
		if nr.past {
			only = rb.ends[nr.end].face[k]
		}
	}
	best := rbFoot{f: -1}
	bestD, bestOut := math.Inf(1), math.Inf(1)
	ext := 0.0
	if !rb.closed {
		ext = 1
	}
	// Each face is projected on (nearestOnWithin, the most of a fillet's
	// time), the face last found tried first: once a foot lies within
	// its patch, a face whose patch's box lies further off than it can't
	// do better, and is not projected on. A closed chain keeps every
	// face that holds the point (trimmedFoot), and projects on them all.
	side := rb.side[k]
	tried := make([]rbTried, len(side))
	order := make([]int, 0, len(side))
	if l := int(rb.lastFoot[k].Load()) - 1; l >= 0 && l < len(side) {
		order = append(order, l)
	}
	for i := range side {
		if len(order) == 0 || i != order[0] {
			order = append(order, i)
		}
	}
	nearest, nearestD := -1, math.Inf(1)
	for _, i := range order {
		f := side[i]
		if f == ban || only >= 0 && f != only {
			continue
		}
		s := rb.t.Surface(f)
		if !rb.closed && nearestD < math.Inf(1) && boxDistance(s, x) > nearestD+geom.LengthEps {
			continue
		}
		var u, v float64
		var p geom.Vector
		if robust {
			pr := s.Project(x, ext)
			u, v, p = pr.U, pr.V, pr.P
		} else {
			u, v, p = nearestOnWithin(s, x, ext)
		}
		out := math.Max(math.Max(-u, u-1), math.Max(-v, v-1))
		out = math.Max(0, out-1e-9)
		d := p.Minus(x).Magnitude()
		tried[i] = rbTried{ok: true, foot: rbFoot{f: f, u: u, v: v, p: p}, out: out, d: d}
		if out == 0 && d < nearestD {
			nearest, nearestD = i, d
		}
	}
	if nearest >= 0 {
		rb.lastFoot[k].Store(int32(nearest + 1))
	}
	// Chosen as when every face is projected on, in their order: a face
	// left out could not have been.
	inside := 0
	var held []rbFoot
	for _, tr := range tried {
		if !tr.ok {
			continue
		}
		if tr.out == 0 {
			inside++
			held = append(held, tr.foot)
		}
		if tr.out < bestOut-1e-12 || tr.out <= bestOut+1e-12 && tr.d < bestD {
			bestD, bestOut = tr.d, tr.out
			best = tr.foot
		}
	}
	if inside > 1 {
		// Faces that share a patch, trimmed apart, as a file's are cut
		// along its cells: the one whose trims hold the point.
		for _, f := range rb.side[k] {
			if f == best.f || f == ban || rb.t.Surface(f) != rb.t.Surface(best.f) && !sameSurface(rb.t.Surface(f), rb.t.Surface(best.f)) {
				continue
			}
			if !rb.onFaceUV(best.f, best.u, best.v) && rb.onFaceUV(f, best.u, best.v) {
				best.f = f
				break
			}
		}
	}
	if inside > 1 && rb.closed {
		best = rb.trimmedFoot(best, held, x)
	}
	s := rb.t.Surface(best.f)
	n := s.NormalAt(best.u, best.v)
	if n.Magnitude() > 0 {
		best.n = n.WithMagnitude(1)
	}
	return best
}

// trimmedFoot is the foot of a closed chain's side among the patches
// that hold the point, held: best when its face holds it too, else the
// nearest foot a face holds, within or on its trims. A flat face's patch
// can reach far past its trims, as a rib's upright side does past the
// fillet of its slope's edge rounded before its foot: the ball rolling
// round the foot would touch the plane there, outside the face, rather
// than the fillet.
func (rb *rollingBall) trimmedFoot(best rbFoot, held []rbFoot, x geom.Vector) rbFoot {
	if _, flat := rb.t.planarNormal(best.f); !flat || rb.onFaceNear(best) {
		// Only a flat face's patch reaches far past its face. A curved
		// one's foot, judged by its trims in (u, v), can fall just off
		// them where it meets the next patch (a cylinder's at chord
		// 0.002%), and taking another patch's foot there lost the ball.
		return best
	}
	bestD := math.Inf(1)
	out := best
	for _, h := range held {
		if h.f == best.f || !rb.onFaceNear(h) {
			continue
		}
		if d := h.p.Minus(x).Magnitude(); d < bestD {
			bestD, out = d, h
		}
	}
	return out
}

// onFaceNear reports whether foot ft lies on its face: inside its trims,
// or on them within the chord tolerance.
func (rb *rollingBall) onFaceNear(ft rbFoot) bool {
	if rb.onFaceUV(ft.f, ft.u, ft.v) {
		return true
	}
	tol := 2 * math.Max(rb.t.shell.Tol.ChordTolMm(), 10*geom.LengthEps)
	for _, l := range rb.t.Faces[ft.f].Loops {
		for _, ce := range rb.t.Loops[l].CoEdges {
			if polylineDistance(rb.t.Edges[rb.t.CoEdges[ce].Edge].Points, ft.p) < tol {
				return true
			}
		}
	}
	return false
}

// into is the direction from the edge into side k's face at dense point
// i, square to the edge, in the face's tangent plane, whose normal is n.
func (rb *rollingBall) into(k, i int, n geom.Vector) geom.Vector {
	d := rb.tan[i].Cross(n).WithMagnitude(1)
	p := rb.pts[i]
	step := math.Max(1e-4*rb.r, 1e-5)
	// The side whose point, put back on the face, is nearer the step out
	// than the other's: the face goes on there.
	for _, sg := range []float64{1, -1} {
		q := p.Plus(d.ScaledBy(sg * step))
		f := rb.foot(k, q)
		if rb.t.onFace(f.f, f.p) && f.p.Minus(q).Magnitude() < 0.1*step {
			return d.ScaledBy(sg)
		}
	}
	return d
}

// onFaceUV reports whether (u, v) of face f's patch lies inside the
// face's trims, their loops in (u, v) found once.
func (rb *rollingBall) onFaceUV(f int, u, v float64) bool {
	in := false
	for _, uv := range rb.faceUV(f) {
		if len(uv) > 2 && pointInPolygon(geom.Vector{X: u, Y: v}, uv) {
			in = !in
		}
	}
	return in
}

// faceUV is face f's trims in its patch's (u, v), found once. Two
// goroutines finding them at once find the same (atOnce): the first
// kept is the one both use.
func (rb *rollingBall) faceUV(f int) [][]geom.Vector {
	rb.uvMu.Lock()
	loops, ok := rb.uvLoops[f]
	rb.uvMu.Unlock()
	if ok {
		return loops
	}
	s := rb.t.Surface(f)
	for _, l := range rb.t.Faces[f].Loops {
		loops = append(loops, rb.t.loopUV(s, rb.t.Loops[l].CoEdges))
	}
	rb.uvMu.Lock()
	defer rb.uvMu.Unlock()
	if kept, ok := rb.uvLoops[f]; ok {
		return kept
	}
	if rb.uvLoops == nil {
		rb.uvLoops = map[int][][]geom.Vector{}
	}
	rb.uvLoops[f] = loops
	return loops
}

// sameSurface reports whether two patches are the same surface: of one
// degree, their control points and weights equal.
func sameSurface(a, b *srf.SSurface) bool {
	if a.DegM != b.DegM || a.DegN != b.DegN {
		return false
	}
	for i := 0; i <= a.DegM; i++ {
		for j := 0; j <= a.DegN; j++ {
			if !a.Ctrl[i][j].Equals(b.Ctrl[i][j]) || a.Weight[i][j] != b.Weight[i][j] {
				return false
			}
		}
	}
	return true
}

// onFace reports whether p, on face f's surface, lies inside the face.
func (t *Topology) onFace(f int, p geom.Vector) bool {
	s := t.Surface(f)
	var u, v float64
	s.ClosestPointToUV(p, &u, &v, true)
	in := false
	for _, l := range t.Faces[f].Loops {
		uv := t.loopUV(s, t.Loops[l].CoEdges)
		if len(uv) > 2 && pointInPolygon(geom.Vector{X: u, Y: v}, uv) {
			in = !in
		}
	}
	return in
}

// onEdge is the point of both sides' faces in the plane through x
// square to d, near x, with their normals there.
func (rb *rollingBall) onEdge(x, d geom.Vector, nr rbNear) (geom.Vector, rbFoot, rbFoot, bool) {
	return rb.onEdgeBy(x, d, nr, false)
}

// onEdgeBy is onEdge, its feet found robustly where robust (footBy).
func (rb *rollingBall) onEdgeBy(x, d geom.Vector, nr rbNear, robust bool) (geom.Vector, rbFoot, rbFoot, bool) {
	rb.t.shell.Paced()
	p := x
	var a, b rbFoot
	for range 60 {
		a, b = rb.footBy(0, p, nr, robust), rb.footBy(1, p, nr, robust)
		if math.Abs(a.n.Dot(b.n.Cross(d))) < 1e-9 {
			return p, a, b, false
		}
		q := meet3(a.n, a.n.Dot(a.p), b.n, b.n.Dot(b.p), d, d.Dot(x))
		moved := q.Minus(p).Magnitude()
		p = q
		if moved < 1e-12 {
			break
		}
	}
	return p, a, b, true
}

// trace finds the edge densely on both faces, and its tangents.
func (rb *rollingBall) trace() error {
	t := rb.t
	var raw []geom.Vector
	for _, pc := range rb.pieces {
		pts := t.Edges[pc.Edge].Points
		if pc.Reversed {
			pts = reversed(pts)
		}
		raw = append(raw, pts[:len(pts)-1]...)
	}
	segs := len(raw)
	if !rb.closed {
		last := rb.pieces[len(rb.pieces)-1]
		pts := t.Edges[last.Edge].Points
		if last.Reversed {
			pts = reversed(pts)
		}
		raw = append(raw, pts[len(pts)-1])
	}
	total := 0.0
	for i := range segs {
		total += raw[(i+1)%len(raw)].Minus(raw[i]).Magnitude()
	}
	// Pieces short against the radius and the edge, so that the edge's
	// tangent turns little from one to the next.
	h := math.Min(rb.r/4, total/256)
	// Along a mitred or pivoting chain the faces across its crease are
	// not taken near each end (footNear): at the crease itself the wall's
	// two patches are both nearest, and the tangent must be its own side's.
	run := 0.0
	near := func() rbNear {
		k := 1
		if run < total/2 {
			k = 0
		}
		if !rb.mitreAt(k) && !rb.pivotAt(k) {
			return rbNear{end: -1}
		}
		return rbNear{end: k, pivot: rb.pivotAt(k)}
	}
	// The crease's turn at a point: the sine of the angle between the
	// faces, signed by which way they turn about the edge.
	var na, nb geom.Vector
	turnAt := func(x, d geom.Vector) (geom.Vector, geom.Vector, float64, bool) {
		p, fa, fb, ok := rb.onEdge(x, d, near())
		na, nb = fa.n, fb.n
		if !ok {
			return p, geom.Vector{}, 0, false
		}
		tn := fa.n.Cross(fb.n)
		if tn.Magnitude() < 1e-9 {
			return p, geom.Vector{}, 0, false
		}
		return p, tn, tn.Dot(d), true
	}
	fades := !rb.closed && rb.ends[1] != nil && !rb.ends[1].mitre && !rb.ends[1].pivot
	// fadesIn: the crease may fade out at the chain's start too, as one
	// that turns back past where it faded does from there; its first
	// points, where the faces meet tangent, are passed over until the
	// crease turns (fadeIn).
	fadesIn := !rb.closed && rb.ends[0] != nil && !rb.ends[0].mitre && !rb.ends[0].pivot && rb.fadeIn
	sign0 := 0.0
	if fadesIn {
		// Which way the crease turns is where it turns most: at its
		// faded start it may still turn by a hair the way the crease it
		// faded from did.
		most := 0.0
		for i := 0; i+1 < len(raw); i++ {
			if _, _, turn, ok := turnAt(raw[i], raw[i+1].Minus(raw[i]).WithMagnitude(1)); ok && math.Abs(turn) > math.Abs(most) {
				most = turn
			}
		}
		if most != 0 {
			sign0 = math.Copysign(1, most)
		}
	}
	var prev, lastFlat geom.Vector
	flat := false
traced:
	for i := 0; i <= segs; i++ {
		a, b := raw[i%len(raw)], raw[(i+1)%len(raw)]
		n := int(math.Ceil(b.Minus(a).Magnitude() / h))
		if i == segs {
			if rb.closed {
				break
			}
			// An open edge's last point, its tangent the last piece's.
			a, b = raw[i-1], raw[i]
			n = 1
		}
		d := b.Minus(a).WithMagnitude(1)
		for j := range n {
			x := a.Plus(b.Minus(a).ScaledBy(float64(j) / float64(n)))
			if i == segs {
				x = b
			}
			p, tn, turn, ok := turnAt(x, d)
			// fadePoint below finds normals of its own.
			xa, xb := na, nb
			if fadesIn && len(rb.pts) == 0 && (!ok || turn*sign0 < fadeSine) {
				lastFlat, flat = x, true
				continue
			}
			if sign0 == 0 && ok {
				sign0 = math.Copysign(1, turn)
			}
			if flat && len(rb.pts) == 0 {
				// The crease fades in: the fillet starts where it widens
				// from nothing (rbEnd.fade).
				fp, ftn := rb.fadePoint(x, lastFlat, d, sign0, turnAt)
				rb.pts = append(rb.pts, fp)
				rb.tan = append(rb.tan, ftn)
				rb.nrm = append(rb.nrm, [2]geom.Vector{})
				rb.ends[0].fade, rb.ends[0].p = true, fp
			}
			if !ok || turn*sign0 < fadeSine {
				if !fades || len(rb.pts) == 0 {
					return filletErr(x, "the faces meet tangent here: a fillet rounds an edge where they meet at an angle")
				}
				if len(rb.pts) < 4 {
					return errFadeStart
				}
				// The crease fades out: the fillet ends where it narrows to
				// nothing (rbEnd.fade).
				fp, ftn := rb.fadePoint(prev, x, d, sign0, turnAt)
				rb.pts = append(rb.pts, fp)
				rb.tan = append(rb.tan, ftn)
				rb.nrm = append(rb.nrm, [2]geom.Vector{})
				rb.ends[1].fade, rb.ends[1].p = true, fp
				break traced
			}
			tn = tn.WithMagnitude(1)
			if tn.Dot(d) < 0 {
				tn = tn.ScaledBy(-1)
			}
			rb.pts = append(rb.pts, p)
			rb.tan = append(rb.tan, tn)
			rb.nrm = append(rb.nrm, [2]geom.Vector{xa, xb})
			prev = x
		}
		if i < segs {
			run += b.Minus(a).Magnitude()
		}
	}
	rb.arcl = make([]float64, len(rb.pts)+1)
	for i := range rb.pts {
		rb.arcl[i+1] = rb.arcl[i] + rb.pts[(i+1)%len(rb.pts)].Minus(rb.pts[i]).Magnitude()
	}
	rb.length = rb.arcl[len(rb.pts)]
	if !rb.closed {
		// Open, the edge runs from its first point to its last.
		rb.length = rb.arcl[len(rb.pts)-1]
	}
	return nil
}

// fadeSine is the sine of the angle between a crease's faces below
// which a fillet that fades out ends: there the fillet is narrower than
// a few ten-thousandths of its radius, and how far the crease stands out
// from it, a fraction of that again, is nothing to the tolerance.
const fadeSine = 1e-4

// errFadeStart says that a chain's crease fades out near its start: it
// is traced again the other way (rollingBall.reverse).
var errFadeStart = errors.New("topo: the crease fades out at the chain's start")

// fadePoint is where along the edge from good, where the crease turns
// by more than fadeSine, to bad, where it doesn't, it turns by fadeSine,
// on the edge, and the edge's tangent there.
func (rb *rollingBall) fadePoint(good, bad, d geom.Vector, sign float64,
	turnAt func(x, d geom.Vector) (geom.Vector, geom.Vector, float64, bool)) (geom.Vector, geom.Vector) {
	p, tn, _, _ := turnAt(good, d)
	for range 60 {
		mid := good.Plus(bad).ScaledBy(0.5)
		mp, mtn, turn, ok := turnAt(mid, d)
		if ok && turn*sign >= fadeSine {
			good, p, tn = mid, mp, mtn
		} else {
			bad = mid
		}
		if bad.Minus(good).Magnitude() < 1e-9*math.Max(1, rb.r) {
			break
		}
	}
	tn = tn.WithMagnitude(1)
	if tn.Dot(d) < 0 {
		tn = tn.ScaledBy(-1)
	}
	return p, tn
}

// reverse turns an open chain round, its ends swapped: a crease that
// fades out at its start fades out at its end.
func (rb *rollingBall) reverse() {
	n := len(rb.pieces)
	pieces := make([]ChainPiece, n)
	for i, pc := range rb.pieces {
		pieces[n-1-i] = ChainPiece{Edge: pc.Edge, Reversed: !pc.Reversed}
	}
	rb.pieces = pieces
	slices.Reverse(rb.verts)
	rb.ends[0], rb.ends[1] = rb.ends[1], rb.ends[0]
	rb.reset()
}

// reset forgets what trace found, to trace the chain again.
func (rb *rollingBall) reset() {
	for _, end := range rb.ends {
		end.fade = false
	}
	rb.pts, rb.tan, rb.arcl, rb.nrm = nil, nil, nil, nil
}

// along is the point and tangent of the dense edge at arc length s,
// taken round the closed edge.
func (rb *rollingBall) along(s float64) (geom.Vector, geom.Vector) {
	if !rb.closed {
		// Past an open edge's ends, on along the tangent there.
		n := len(rb.pts)
		switch {
		case s <= 0:
			return rb.pts[0].Plus(rb.tan[0].ScaledBy(s)), rb.tan[0]
		case s >= rb.length:
			return rb.pts[n-1].Plus(rb.tan[n-1].ScaledBy(s - rb.length)), rb.tan[n-1]
		}
	}
	s = math.Mod(s, rb.length)
	if s < 0 {
		s += rb.length
	}
	i := sort.SearchFloat64s(rb.arcl, s)
	if i > 0 {
		i--
	}
	if i >= len(rb.pts) {
		i = len(rb.pts) - 1
	}
	j := (i + 1) % len(rb.pts)
	l := rb.arcl[i+1] - rb.arcl[i]
	f := (s - rb.arcl[i]) / l
	if !rb.anyMitre() {
		p := rb.pts[i].Plus(rb.pts[j].Minus(rb.pts[i]).ScaledBy(f))
		d := rb.tan[i].ScaledBy(1 - f).Plus(rb.tan[j].ScaledBy(f)).WithMagnitude(1)
		return p, d
	}
	// Near a mitre the sections run along the chain across many of the
	// dense points, and a quintic can't follow the corner the planes
	// they lie in would turn by at each: cubic Hermite pieces, the
	// point's with the tangents, the tangent's with its turn at the
	// points. Elsewhere a section is at one arc length, and the pieces
	// stay straight, as every other fillet was made.
	f2, f3 := f*f, f*f*f
	h00, h10, h01, h11 := 2*f3-3*f2+1, f3-2*f2+f, 3*f2-2*f3, f3-f2
	p := rb.pts[i].ScaledBy(h00).Plus(rb.tan[i].ScaledBy(h10 * l)).
		Plus(rb.pts[j].ScaledBy(h01)).Plus(rb.tan[j].ScaledBy(h11 * l))
	d := rb.tan[i].ScaledBy(h00).Plus(rb.turnAt(i).ScaledBy(h10 * l)).
		Plus(rb.tan[j].ScaledBy(h01)).Plus(rb.turnAt(j).ScaledBy(h11 * l)).WithMagnitude(1)
	return p, d
}

// turnAt is the derivative along the edge of its tangent at its dense
// point i: from the tangents either side, weighted by how near they are;
// at an open edge's ends, from the one beside it.
func (rb *rollingBall) turnAt(i int) geom.Vector {
	n := len(rb.pts)
	slope := func(a int) geom.Vector { // from point a to the next
		b := (a + 1) % n
		return rb.tan[b].Minus(rb.tan[a]).ScaledBy(1 / (rb.arcl[a+1] - rb.arcl[a]))
	}
	if !rb.closed {
		switch i {
		case 0:
			return slope(0)
		case n - 1:
			return slope(n - 2)
		}
	}
	prev := (i + n - 1) % n
	hp, hn := rb.arcl[prev+1]-rb.arcl[prev], rb.arcl[i+1]-rb.arcl[i]
	return slope(prev).ScaledBy(hn).Plus(slope(i).ScaledBy(hp)).ScaledBy(1 / (hp + hn))
}

// ballSection is the ball at arc length s along the edge: in the plane
// square to the edge there, touching both faces.
func (rb *rollingBall) ballSection(s float64) (rbSection, error) {
	rb.t.shell.Paced()
	if sec, ok := rb.keptSection(s); ok {
		return sec, nil
	}
	var sec rbSection
	var err error
	if rb.flat {
		sec, err = rb.chamferSection(s)
	} else {
		sec, err = rb.ballSectionBy(s, false)
	}
	if err == nil {
		rb.keepSection(s, sec)
	}
	return sec, err
}

// ballSectionBy is ballSection, its feet found robustly where robust
// (footBy): an argument, not a field of the chain, so that its sections
// may be found at once.
func (rb *rollingBall) ballSectionBy(s float64, robust bool) (rbSection, error) {
	x, d := rb.along(s)
	near := rb.nearEnd(s)
	p, a, b, ok := rb.onEdgeBy(x, d, near, robust)
	sec := rbSection{s: s}
	if !ok {
		return sec, filletErr(x, "the faces meet tangent here: a fillet rounds an edge where they meet at an angle")
	}
	sr := rb.sigma * rb.r
	c := meet3(a.n, a.n.Dot(p)-sr, b.n, b.n.Dot(p)-sr, d, d.Dot(x))
	converged := false
	for range 200 {
		a, b = rb.footBy(0, c, near, robust), rb.footBy(1, c, near, robust)
		if math.Abs(a.n.Dot(b.n.Cross(d))) < 1e-9 {
			break
		}
		cn := meet3(a.n, a.n.Dot(a.p)-sr, b.n, b.n.Dot(b.p)-sr, d, d.Dot(x))
		moved := cn.Minus(c).Magnitude()
		c = cn
		if moved < 1e-11*math.Max(1, rb.r) {
			converged = true
			break
		}
	}
	a, b = rb.footBy(0, c, near, robust), rb.footBy(1, c, near, robust)
	for k, f := range []rbFoot{a, b} {
		dist := c.Minus(f.p)
		eps := 1e-6 * math.Max(1, rb.r)
		if onPatchEdge(f.u) || onPatchEdge(f.v) {
			// At the edge between two patches that meet smoothly within
			// seamCos, as a loft's crease fading out at its top, the ball
			// touching both comes within that angle's sag of each.
			eps += 2 * rb.r * (1 - seamCos)
		}
		if !converged || math.Abs(dist.Magnitude()-rb.r) > eps || math.Abs(dist.Dot(f.n)+sr) > eps {
			if !robust {
				// The steps may have stopped short of a foot on a twisted
				// patch: the section again, the feet projected robustly,
				// put on the poles it passes as section puts it.
				sec, err := rb.ballSectionBy(s, true)
				if err == nil {
					rb.snapPoles(&sec)
				}
				return sec, err
			}
			return sec, filletErr(f.p, "the ball the fillet rolls doesn't touch the face on side %d here: "+
				"the fillet runs off the face, or its radius is too large for the face's curve", k+1)
		}
	}
	sec.c, sec.foot = c, [2]rbFoot{a, b}
	sec.arc = rb.arcOf(c, a.p, b.p)
	return sec, nil
}

// chamferSection is a chamfer's section at arc length s along the edge:
// in the plane square to the edge there, the line between the points of
// each face at the chamfer's distance on it from the edge.
func (rb *rollingBall) chamferSection(s float64) (rbSection, error) {
	x, d := rb.along(s)
	near := rb.nearEnd(s)
	p, a, b, ok := rb.onEdge(x, d, near)
	sec := rbSection{s: s}
	if !ok {
		return sec, filletErr(x, "the faces meet tangent here: a chamfer cuts an edge where they meet at an angle")
	}
	at := [2]rbFoot{a, b}
	// The distance is from the edge, where the faces' tangent planes
	// meet: past an open end the faces go on as their surfaces, and the
	// edge they meet in turns from the tangent the section is square to.
	along := d
	if m := a.n.Cross(b.n); m.Magnitude() > 1e-9 && (s < 0 || s > rb.length) && !rb.closed {
		if along = m.WithMagnitude(1); along.Dot(d) < 0 {
			along = along.ScaledBy(-1)
		}
	}
	// apart is the distance from the edge of a point of the section e
	// from it, at unit length.
	apart := func(e geom.Vector) float64 { return e.Minus(along.ScaledBy(e.Dot(along))).Magnitude() }
	for k := range 2 {
		dir := d.Cross(at[k].n)
		if dir.Magnitude() < 1e-12 {
			return sec, filletErr(x, "the faces meet tangent here: a chamfer cuts an edge where they meet at an angle")
		}
		dir = dir.WithMagnitude(1)
		// Into face k: away from the other face's outside at a convex
		// edge, towards it at a concave one.
		if rb.sigma*dir.Dot(at[1-k].n) > 0 {
			dir = dir.ScaledBy(-1)
		}
		q := p.Plus(dir.ScaledBy(rb.d[k] / apart(dir)))
		converged := false
		for range 100 {
			f := rb.footNear(k, q, near)
			y := f.p.Minus(d.ScaledBy(d.Dot(f.p.Minus(p))))
			if y.Minus(p).Magnitude() < 1e-12 {
				break
			}
			e := y.Minus(p).WithMagnitude(1)
			qn := p.Plus(e.ScaledBy(rb.d[k] / apart(e)))
			moved := qn.Minus(q).Magnitude()
			q = qn
			if moved < 1e-11*math.Max(1, rb.r) {
				converged = true
				break
			}
		}
		f := rb.footNear(k, q, near)
		if !converged || f.p.Minus(q).Magnitude() > 1e-6*math.Max(1, rb.r) {
			return sec, filletErr(q, "the chamfer's cut doesn't reach the face on side %d here: the chamfer runs off "+
				"the face, or its distance is too large for the face's curve", k+1)
		}
		sec.foot[k] = f
	}
	sec.c = sec.foot[0].p.Plus(sec.foot[1].p).ScaledBy(0.5)
	sec.arc = rb.arcOf(sec.c, sec.foot[0].p, sec.foot[1].p)
	return sec, nil
}

// arcOf is the section from f0 to f1 about c, as a B-spline curve: the
// arc of the circle, or for a chamfer the line.
func (rb *rollingBall) arcOf(c, f0, f1 geom.Vector) srf.BSplineCurve {
	if rb.flat {
		return srf.BSplineCurve{Deg: 2, Knots: []float64{0, 0, 0, 1, 1, 1},
			Ctrl: []geom.Vector{f0, f0.Plus(f1).ScaledBy(0.5), f1}, Weight: []float64{1, 1, 1}}
	}
	da, db := f0.Minus(c), f1.Minus(c)
	cosT := da.Dot(db) / (da.Magnitude() * db.Magnitude())
	theta := math.Acos(math.Max(-1, math.Min(1, cosT)))
	w := math.Cos(theta / 2)
	mid := c.Plus(da.Plus(db).WithMagnitude(rb.r / w))
	return srf.BSplineCurve{Deg: 2, Knots: []float64{0, 0, 0, 1, 1, 1},
		Ctrl: []geom.Vector{f0, mid, f1}, Weight: []float64{1, w, 1}}
}

// homog is a section's control points in homogeneous coordinates.
func homog(c srf.BSplineCurve) []geom.Vector4 {
	out := make([]geom.Vector4, len(c.Ctrl))
	for i := range c.Ctrl {
		out[i] = geom.Vector4FromWeighted(c.Weight[i], c.Ctrl[i])
	}
	return out
}

// derivative is the sections' homogeneous control points' derivative
// along the edge at s, per unit of arc length.
func (rb *rollingBall) derivative(s float64) ([]geom.Vector4, error) {
	h := 1e-4 * math.Min(rb.r, rb.length)
	a, err := rb.section(s - h)
	if err != nil {
		return nil, err
	}
	b, err := rb.section(s + h)
	if err != nil {
		return nil, err
	}
	ha, hb := homog(a.arc), homog(b.arc)
	out := make([]geom.Vector4, len(ha))
	for i := range ha {
		out[i] = hb[i].Minus(ha[i]).ScaledBy(1 / (2 * h))
	}
	return out, nil
}

// crossings are the arc lengths where the ball's point on side k moves
// from one patch to the next, at a seam, found from a scan. Between each
// two samples on different faces the seams are found by halving, from
// one to the next, on their own (each): what they find is then taken in
// order.
func (rb *rollingBall) crossings(scan []rbSection) ([]float64, [][2]int, []int, error) {
	var at []float64
	var pairs [][2]int
	var sides []int
	n := len(scan)
	pairsN := n
	if !rb.closed {
		pairsN = n - 1
	}
	// The samples on different faces, by side and in order.
	type gap struct{ k, i int }
	var gaps []gap
	for k := range 2 {
		for i := range pairsN {
			if scan[i].foot[k].f != scan[(i+1)%n].foot[k].f {
				gaps = append(gaps, gap{k, i})
			}
		}
	}
	found := make([][]rbSeamStep, len(gaps))
	errs := make([]error, len(gaps))
	rb.eachWhile(len(gaps), func(g int) bool {
		found[g], errs[g] = rb.seamSteps(scan[gaps[g].i], scan[(gaps[g].i+1)%n], gaps[g].k)
		return errs[g] == nil
	})
	for g, gp := range gaps {
		if errs[g] != nil {
			return nil, nil, nil, errs[g]
		}
		k := gp.k
		for _, st := range found[g] {
			s, fa, fh := st.s, st.fa, st.fh
			// A face the ball's point is on for no length is a
			// vertex it passes: the crossing before is this one.
			if last := len(at) - 1; last >= 0 && sides[last] == k && math.Abs(at[last]-s) < geom.LengthEps {
				if pairs[last][0] == fh {
					at, pairs, sides = at[:last], pairs[:last], sides[:last]
				} else {
					pairs[last][1] = fh
				}
			} else {
				at = append(at, s)
				pairs = append(pairs, [2]int{fa, fh})
				sides = append(sides, k)
			}
		}
	}
	return at, pairs, sides, nil
}

// rbSeamStep is a seam side k's foot crosses between two samples: at arc
// length s, from face fa to face fh.
type rbSeamStep struct {
	s      float64
	fa, fh int
}

// seamSteps are the seams side k's foot crosses between samples a and b
// of the scan, in order, each found by halving on from the one before:
// a face may lie between the two samples' (a patch cut narrow round a
// hole).
func (rb *rollingBall) seamSteps(a, b rbSection, k int) ([]rbSeamStep, error) {
	var out []rbSeamStep
	fa, fb := a.foot[k].f, b.foot[k].f
	end := b.s
	if end < a.s {
		end += rb.length
	}
	from := a.s
	for crossed := 0; fa != fb; crossed++ {
		if crossed == maxCrossingsBetween {
			return nil, filletErr(a.c, "the ball crosses too many faces' seams here")
		}
		lo, hi, fh := from, end, fb
		for it := 0; it < 60 && hi-lo > 1e-10*rb.length; it++ {
			m := (lo + hi) / 2
			sec, err := rb.section(m)
			if err != nil {
				return nil, err
			}
			if f := sec.foot[k].f; f == fa {
				lo = m
			} else {
				hi, fh = m, f
			}
		}
		s := (lo + hi) / 2
		if rb.closed {
			s = math.Mod(s, rb.length)
		}
		out = append(out, rbSeamStep{s: s, fa: fa, fh: fh})
		fa, from = fh, hi
	}
	return out, nil
}

// maxCrossingsBetween is how many faces' seams the ball may cross between
// two samples of the scan along the edge.
const maxCrossingsBetween = 8

// fit is the fillet's surface through the sections at arc lengths ss,
// rising from ss[0] to less than a turn round the edge past it, and
// round to ss[0] again: the first section is the last too, and the
// surface's derivative across is the same at both.
func (rb *rollingBall) fit(ss []float64) (*srf.BSplineSurface, []rbSection, []float64, error) {
	secs := make([]rbSection, 0, len(ss)+1)
	for _, s := range ss {
		sec, err := rb.section(s)
		if err != nil {
			return nil, nil, nil, err
		}
		sec.s = s
		secs = append(secs, sec)
	}
	last := secs[0]
	last.s = ss[0] + rb.length
	secs = append(secs, last)
	ts := make([]float64, len(secs))
	curves := make([]srf.BSplineCurve, len(secs))
	for i := range secs {
		ts[i] = (secs[i].s - ss[0]) / rb.length
		curves[i] = secs[i].arc
	}
	ts[len(ts)-1] = 1
	d, err := rb.derivative(ss[0])
	if err != nil {
		return nil, nil, nil, err
	}
	for i := range d {
		d[i] = d[i].ScaledBy(rb.length)
	}
	sf, err := srf.SkinThrough(curves, ts, d, d)
	if err != nil {
		return nil, nil, nil, err
	}
	return sf, secs, ts, nil
}

// misfit is how far the surface strays at t, between two of its
// sections, from the faces it should touch and from the ball (for a
// chamfer, the line) at arc length s, and where. With near, the ball is
// the one nearest the surface's middle point about s, as between an
// oblique end section and the next.
func (rb *rollingBall) misfit(sf *srf.BSplineSurface, t, s float64, near bool) (float64, geom.Vector) {
	p0, p1, pm := sf.PointAt(0, t), sf.PointAt(1, t), sf.PointAt(0.5, t)
	nr := rb.nearEnd(s)
	e := rb.footNear(0, p0, nr).p.Minus(p0).Magnitude()
	e = math.Max(e, rb.footNear(1, p1, nr).p.Minus(p1).Magnitude())
	where := pm
	if near && rb.flat {
		k := 0
		if s >= rb.length/2 {
			k = 1
		}
		// An end on a curved face is curved across, and so is an end
		// section fitted to where a flat face's plane cuts the chamfer
		// (fitCuts), the chamfer's rulings along a curved edge leaning out
		// of that plane: there the surface keeps to the nearest ruling.
		curved := k < len(rb.ends) && rb.ends[k] != nil && (rb.ends[k].curved || rb.fitCuts)
		for _, u := range []float64{0.25, 0.5, 0.75} {
			p := sf.PointAt(u, t)
			line := []geom.Vector{p0, p1}
			if curved {
				sec, err := rb.section(rb.nearestSection(p, s))
				if err != nil {
					return math.Inf(1), p
				}
				line = []geom.Vector{sec.foot[0].p, sec.foot[1].p}
			}
			// Elsewhere near the ends a chamfer's rulings run between the
			// points its oblique sections touch the faces: flat across.
			d := distanceToPolyline(p, line)
			if nr.end >= 0 && !nr.pivot {
				// Near a mitre, against sections fitted a few times the
				// tolerance, as a fillet's are.
				d /= 3
			}
			if d > e {
				e, where = d, p
			}
		}
		return e, where
	}
	across := []float64{0.5}
	if near {
		// Between oblique sections the surface is checked across too,
		// against the conics' own fit to the balls, a few times the
		// tolerance.
		across = []float64{0.25, 0.5, 0.75}
	}
	for _, u := range across {
		p := sf.PointAt(u, t)
		if near && !rb.flat && nr.end >= 0 && !nr.pivot {
			// Near a mitre's ends the ball's centres are kept densely
			// (centresNear): the nearest of them, not a search of
			// sections.
			if c, ok := rb.nearestCentre(nr.end, p); ok {
				if d := math.Abs(p.Minus(c).Magnitude()-rb.r) / 3; d > e {
					e, where = d, c
				}
				continue
			}
		}
		su := s
		if near || rb.flat {
			// A chamfer is flat across, and a point of the surface slid
			// along the edge lies off the line at s though on the chamfer:
			// its nearest line.
			su = rb.nearestSection(p, s)
		}
		sec, err := rb.section(su)
		if err != nil {
			return math.Inf(1), p
		}
		var d float64
		if rb.flat {
			d = distanceToPolyline(p, []geom.Vector{sec.foot[0].p, sec.foot[1].p})
		} else {
			d = math.Abs(p.Minus(sec.c).Magnitude() - rb.r)
		}
		if near {
			d /= 3
		}
		if d > e {
			e, where = d, sec.c
		}
	}
	return e, where
}

// nearestSection is the arc length, from s, of the section whose ball's
// centre (for a chamfer, its line) is nearest p: by parabolas through
// three.
func (rb *rollingBall) nearestSection(p geom.Vector, s float64) float64 {
	dist := func(s float64) float64 {
		sec, err := rb.section(s)
		if err != nil {
			return math.Inf(1)
		}
		if rb.flat {
			d := distanceToPolyline(p, []geom.Vector{sec.foot[0].p, sec.foot[1].p})
			return d * d
		}
		return sec.c.Minus(p).MagSquared()
	}
	h := 0.05 * rb.r
	for range 6 {
		a, b, c := dist(s-h), dist(s), dist(s+h)
		den := a - 2*b + c
		if math.IsInf(a+b+c, 0) || !(den > 0) {
			break
		}
		step := h * (a - c) / (2 * den)
		step = math.Max(-2*h, math.Min(2*h, step))
		s += step
		if math.Abs(step) < 1e-9*math.Max(1, rb.r) {
			break
		}
		h = math.Max(math.Abs(step), 1e-6*rb.r)
	}
	return s
}

// mitreSpans are the spans a mitred chain's sections are tried in, in
// turn, the first's refusal the one given. Four come last: where two or
// one do, what they make is kept as it was.
var mitreSpans = []int{2, 1, 4}

// withSpans is the blend of the open chain with its sections in spans.
func (rb *rollingBall) withSpans(spans int) (*srf.BSplineSurface, []rbSection, []rbCrossing, error) {
	rb.spans = spans
	return rb.blendOpen()
}

// refineNear is how near the tolerance, as a share of it, a span's
// misfit is split in blend's late rounds.
const refineNear = 0.75

// blend is the fillet's surface, its sections, and the arc lengths of
// the crossings of seams among them.
func (rb *rollingBall) blend() (*srf.BSplineSurface, []rbSection, []rbCrossing, error) {
	if rb.anyMitre() {
		// A mitre runs nearly along the chain where it meets the face both
		// sides share: one quintic follows it only at coarse tolerances,
		// two spans do down to fine ones, four finer still (mitreSpans).
		var sf *srf.BSplineSurface
		var secs []rbSection
		var cross []rbCrossing
		var err error
		for i, spans := range mitreSpans {
			fsf, fsecs, fcross, ferr := rb.withSpans(spans)
			if ferr == nil {
				return fsf, fsecs, fcross, nil
			}
			if i == 0 {
				sf, secs, cross, err = fsf, fsecs, fcross, ferr
			}
		}
		rb.spans = 0
		return sf, secs, cross, err
	}
	if !rb.closed {
		sf, secs, cross, err := rb.blendOpen()
		if err != nil && !rb.flat && !rb.fitCuts {
			// Along a curved edge the swept surface is no tube, and a
			// plane cuts no conic from it: near the ends the conics
			// stray from it by more than the tolerance however close
			// the sections. The sections fitted to the cuts take their
			// place; where the conics do, they are kept.
			rb.fitCuts = true
			if fsf, fsecs, fcross, ferr := rb.blendOpen(); ferr == nil {
				return fsf, fsecs, fcross, nil
			}
			rb.fitCuts = false
		}
		if err != nil && rb.anyCurvedEnd() {
			// Round a corner wide for its dome the face's height is no
			// quintic within the tolerance; two spans follow it.
			rb.spans = 2
			if fsf, fsecs, fcross, ferr := rb.blendOpen(); ferr == nil {
				return fsf, fsecs, fcross, nil
			}
			// Both: the sections near the ends fitted to their cuts, in
			// two spans each; for a chamfer ending on a doubly curved
			// face, where its rulings twist, as for a fillet.
			rb.fitCuts = true
			if fsf, fsecs, fcross, ferr := rb.blendOpen(); ferr == nil {
				return fsf, fsecs, fcross, nil
			}
			rb.fitCuts = false
			rb.spans = 0
		}
		return sf, secs, cross, err
	}
	n := int(math.Min(2000, math.Max(64, 4*rb.length/rb.r)))
	rb.poleSnaps = nil // found again from this scan (nearPoles)
	scan := make([]rbSection, n)
	for i := range scan {
		sec, err := rb.section(rb.length * float64(i) / float64(n))
		if err != nil {
			return nil, nil, nil, err
		}
		scan[i] = sec
	}
	at, pairs, sides, err := rb.crossings(scan)
	if err != nil {
		return nil, nil, nil, err
	}
	at, pairs, sides = rb.nearPoles(at, pairs, sides)
	// A crossing at the chain's start is where the fillet closes round
	// (closeAtSquareSeam). Found past it, or short of its end, by more
	// than a millionth of the chain but within the tolerance, as a foot
	// on a trim within the tolerance is on the face (onFaceNear), it is
	// put at the start; one found closer stays where it is.
	snap := math.Max(1e-6*rb.length, 4*rb.t.shell.Tol.ChordTolMm())
	for i, s := range at {
		if off := math.Min(s, rb.length-s); off >= 1e-6*rb.length && off < snap {
			at[i] = 0
		}
	}
	start := 0.0
	if len(at) > 0 {
		start = at[0]
		for _, s := range at {
			start = math.Min(start, s)
		}
	}
	unwrap := func(s float64) float64 {
		d := math.Mod(s-start, rb.length)
		if d < 0 {
			d += rb.length
		}
		return start + d
	}
	var cross []rbCrossing
	breaks := []float64{start}
	for i, s := range at {
		u := unwrap(s)
		cross = append(cross, rbCrossing{s: u, faces: pairs[i], side: sides[i]})
		if u != start {
			breaks = append(breaks, u)
		}
	}
	slices.Sort(breaks)
	breaks = append(breaks, start+rb.length)
	// Sections between the crossings, no further apart than a twelfth of
	// the edge or two radii, or for a chamfer as the edge bends
	// (firstSections).
	h := math.Min(rb.length/12, 2*rb.r)
	var ss []float64
	for i := 0; i+1 < len(breaks); i++ {
		a, b := breaks[i], breaks[i+1]
		if b-a < 1e-6*rb.length {
			// Crossings on the two sides at one place: one section for both.
			continue
		}
		ss = append(ss, rb.firstSections(a, b, h)...)
	}
	for round := 0; ; round++ {
		sf, secs, ts, err := rb.fit(ss)
		if err != nil {
			return nil, nil, nil, err
		}
		var more []float64
		worst, where := 0.0, geom.Vector{}
		var errs []float64
		for i := 0; i+1 < len(secs); i++ {
			sm := (secs[i].s + secs[i+1].s) / 2
			if _, err := rb.section(sm); err != nil {
				return nil, nil, nil, err
			}
			e, at := rb.misfit(sf, (ts[i]+ts[i+1])/2, sm, false)
			errs = append(errs, e)
			if e > rb.tol {
				more = append(more, sm)
				if e > worst {
					worst, where = e, at
				}
			}
		}
		if len(more) == 0 {
			return sf, secs, cross, nil
		}
		if round >= 2 {
			// A section put in moves the fit of the spans beside it a
			// little, the surface being skinned through all of them:
			// where every span is just under the tolerance, one goes over
			// each round, round the edge. Late rounds split the spans near
			// it too.
			more = more[:0]
			for i, e := range errs {
				if e > refineNear*rb.tol {
					more = append(more, (secs[i].s+secs[i+1].s)/2)
				}
			}
		}
		if round == 10 || len(ss)+len(more) > 600 {
			return nil, nil, nil, filletErr(where, "the fillet's surface can't be fitted to within %.3g mm here (%.3g)",
				rb.tol, worst)
		}
		ss = append(ss, more...)
		slices.Sort(ss)
	}
}

// rbCrossing is where the ball's point on one side crosses a seam from
// one patch of the face to the next.
type rbCrossing struct {
	s     float64
	faces [2]int
	side  int
}

// runOffApart is the refusal of a fillet both of whose ends run off
// faces, their cuts sharing a patch: where the two cuts lie apart along
// the edge, it carries the arc length between them, at which a section
// put (splitAt) gives each cut patches of its own.
func (rb *rollingBall) runOffApart(endCuts []rbEndCut, at geom.Vector) error {
	err := &FilletError{Msg: "the fillet runs off faces at both its ends: make it smaller", At: at}
	if len(endCuts) != 2 || endCuts[0].off == nil || endCuts[1].off == nil || len(rb.splitAt) >= maxRunOffSplits {
		return err
	}
	// An end that runs off both its faces cuts up to the further of its
	// two p2 (rollingrunoff_both.go).
	guess := rb.length / 2
	s0, s1 := math.Inf(-1), math.Inf(1)
	for _, ro := range endCuts[0].runOffs() {
		s0 = max(s0, rb.nearestSection(ro.p2, guess))
	}
	for _, ro := range endCuts[1].runOffs() {
		s1 = min(s1, rb.nearestSection(ro.p2, guess))
	}
	// End 0's cut runs from the start to s0, end 1's from s1 to the end:
	// apart when s0 comes first, by more than a sliver of a patch.
	if !(s1-s0 > 1e-3*rb.r) {
		return err
	}
	err.splitAt = (s0 + s1) / 2
	return err
}

// runOffAcrossTol is how near both surfaces the curves across a
// fillet where it runs off onto a curved face keep (acrossPatch).
const runOffAcrossTol = 1e-7

// maxRunOffSplits is how many sections runOffApart may add to one
// fillet, one at a time, before the fillet is refused.
const maxRunOffSplits = 3

// rollingBallFillet rounds the closed edge through edge e, between two
// curved faces, at size, as the package comment above says. The
// fillet's patches get origin as their origin and sheet.
func rollingBallFillet(sh *srf.SShell, t *Topology, e int, size blendSize, origin uint32, flat bool) error {
	rb, err := t.newRollingBall(e, size, flat)
	if err != nil {
		return err
	}
	for {
		sf, secs, cross, err := rb.blend()
		if err != nil {
			return err
		}
		bl, err := rb.patches(sf, secs, cross)
		if err != nil {
			return err
		}
		// The shell is changed only when the blend goes in: a fillet whose
		// two run-offs share a patch is blended again with a section
		// between them.
		var cp srf.SShell
		cp.MakeFromCopyOf(sh)
		err = putBlends(&cp, []*rbBlend{bl}, origin)
		var fe *FilletError
		if errors.As(err, &fe) && fe.splitAt > 0 {
			rb.splitAt = append(rb.splitAt, fe.splitAt)
			continue
		}
		if err != nil {
			return err
		}
		*sh = cp
		return nil
	}
}

// rbBlend is a chain's fillet: its surface's patches, a row or two
// along the edge, its sections and the crossings of seams among them.
type rbBlend struct {
	rb    *rollingBall
	all   [][]srf.SSurface
	secs  []rbSection
	cross []rbCrossing
	// rowLoops are, by row and patch, the loops of the patches a foot
	// that runs off its face along the chain cuts (rollingrunoff_dip.go).
	rowLoops map[[2]int][]srf.SBezier
}

// patches is the blend of surface sf, cut into its patches.
func (rb *rollingBall) patches(sf *srf.BSplineSurface, secs []rbSection, cross []rbCrossing) (*rbBlend, error) {
	at := midpoint(rb.pts)
	all, err := sf.Patches()
	if err != nil {
		return nil, filletErr(at, "the fillet's surface can't be cut into patches: %v", err)
	}
	// One row of patches along the edge, or two where the sections are
	// split (spans): side 0's first, on to side 1's; a row more than
	// kinks where there are.
	rows := len(all) == 1 || len(all) == rb.spans
	if len(rb.kinks) > 0 {
		rows = len(all) == len(rb.kinks)+1
	}
	if !rows {
		return nil, filletErr(at, "the fillet's sections are not single arcs")
	}
	m := len(all[0])
	if m != len(secs)-1 || len(all[len(all)-1]) != m {
		return nil, filletErr(at, "the fillet's surface has %d patches for %d sections", m, len(secs))
	}
	return &rbBlend{rb: rb, all: all, secs: secs, cross: cross}, nil
}

// putBlends cuts the faces at each blend's edge back to it and puts its
// patches in, those of blend i with origin origin+i, and checks that the
// solid is closed: blends that meet in mitres go in together.
func putBlends(sh *srf.SShell, bls []*rbBlend, origin uint32) error {
	at := midpoint(bls[0].rb.pts)
	t := bls[0].rb.t
	loops := make([]map[int][]srf.SBezier, len(bls))
	order, err := cutOrder(bls)
	if err != nil {
		return err
	}
	corners, err := pivotCorners(bls)
	if err != nil {
		return err
	}
	if err := splitMitreSeams(sh, bls); err != nil {
		return err
	}
	for _, i := range order {
		var err error
		if loops[i], err = bls[i].cutBack(sh); err != nil {
			return err
		}
	}
	dropUnusedCurves(sh)
	for _, c := range corners {
		if err := c.cut(sh); err != nil {
			return err
		}
	}
	if len(corners) > 0 {
		dropUnusedCurves(sh)
	}
	seamCuts, err := mitreSeams(sh, bls)
	if err != nil {
		return err
	}

	// The fillet's patches.
	patchLoops := make([][][][]srf.SBezier, len(bls))
	for i, bl := range bls {
		patchLoops[i] = make([][][]srf.SBezier, len(bl.all))
		for r, row := range bl.all {
			patchLoops[i][r] = make([][]srf.SBezier, len(row))
			for b := range row {
				loop := patchLoop(&row[b])
				if l, ok := loops[i][b]; ok {
					loop = l
				}
				if l, ok := bl.rowLoops[[2]int{r, b}]; ok {
					loop = l
				}
				patchLoops[i][r][b] = loop
			}
		}
	}
	splitAtMitres(bls, patchLoops)
	splitAtPivots(bls, corners, patchLoops)
	splitAtSeams(bls, seamCuts, patchLoops)
	fa := NewFaceAdder(sh)
	for i, bl := range bls {
		color := t.Surface(bl.rb.side[0][0]).Color
		// The blend's patches go in together (addAll), each turned to
		// face out at once.
		var faces []faceToAdd
		for r, row := range bl.all {
			for b := range row {
				p := row[b]
				loop := patchLoops[i][r][b]
				if len(loop) == 0 {
					continue
				}
				p.Color = color
				p.Origin = origin + uint32(i)
				p.Sheet = origin + uint32(i)
				faces = append(faces, faceToAdd{s: p, loops: [][]srf.SBezier{loop}})
			}
		}
		if _, at, err := fa.addAll(faces); err != nil {
			return filletErr(faces[at].loops[0][0].Start(), "the fillet's face can't be put in: %v", err)
		}
		if err := bl.rb.putTangentFaces(fa); err != nil {
			return err
		}
	}
	for _, c := range corners {
		i := slices.Index(bls, c.a)
		if err := c.put(fa, t.Surface(c.a.rb.side[0][0]).Color, origin+uint32(i)); err != nil {
			return err
		}
	}
	t2, err := Build(sh)
	if err != nil {
		return filletErr(at, "%v", err)
	}
	if probs := t2.Validate(); len(probs) > 0 {
		return filletErr(probs[0].At, "the fillet leaves the solid open: %s", probs[0].Msg)
	}
	return nil
}

// splitAtMitres splits the sides of the patches at the chains' mitred
// ends where a patch across the mitre has a corner on them. Chains of two
// radii share their mitre's curve but not how it is split into patches:
// each chain's rows end where its own kinks are, and the smaller copies
// the larger's first span whole, so a corner of one side's patches can
// lie inside a side of the other's, which must then be split there for
// the two to share their edges.
func splitAtMitres(bls []*rbBlend, loops [][][][]srf.SBezier) {
	if len(bls) < 2 {
		return
	}
	type at struct{ i, b int }
	var ends []at
	for i, bl := range bls {
		m := len(bl.all[0])
		for k, end := range bl.rb.ends {
			if end != nil && end.mitre && end.mate != bl.rb {
				ends = append(ends, at{i, k * (m - 1)})
			}
		}
	}
	var corners []geom.Vector
	for _, e := range ends {
		for r := range loops[e.i] {
			for _, c := range loops[e.i][r][e.b] {
				corners = append(corners, c.Start())
			}
		}
	}
	for _, e := range ends {
		for r := range loops[e.i] {
			loop := loops[e.i][r][e.b]
			var out []srf.SBezier
			for _, c := range loop {
				out = append(out, splitAtPoints(c, corners)...)
			}
			loops[e.i][r][e.b] = out
		}
	}
}

// splitAtPoints is c split at those of pts that lie on it, short of its
// ends, within mitreCornerTol.
func splitAtPoints(c srf.SBezier, pts []geom.Vector) []srf.SBezier {
	var ts []float64
	lo, hi, boxed := hullBox(&c)
	for _, p := range pts {
		if p.Minus(c.Start()).Magnitude() < mitreCornerTol || p.Minus(c.Finish()).Magnitude() < mitreCornerTol {
			continue
		}
		// A point clear of the box of c's control points is clear of c
		// (its weights all positive): not looked for along it, which on
		// a ring of mitred chains was every patch's side against every
		// corner.
		if boxed && outsideBox(p, lo, hi, 2*mitreCornerTol) {
			continue
		}
		// Written so that a search that didn't converge, NaN, splits
		// nothing.
		t, _ := c.ClosestPointTo(p, true)
		if !(t > 0 && t < 1) || !(c.PointAt(t).Minus(p).Magnitude() <= mitreCornerTol) {
			continue
		}
		ts = append(ts, t)
	}
	if len(ts) == 0 {
		return []srf.SBezier{c}
	}
	slices.Sort(ts)
	// A point given twice, as a corner two patches share, splits once.
	ts = slices.CompactFunc(ts, func(a, b float64) bool { return c.PointAt(a).Minus(c.PointAt(b)).Magnitude() < mitreCornerTol })
	var out []srf.SBezier
	rest, done := c, 0.0
	for _, t := range ts {
		var bef, aft srf.SBezier
		rest.SplitAt((t-done)/(1-done), &bef, &aft)
		out = append(out, bef)
		rest, done = aft, t
	}
	return append(out, rest)
}

// hullBox is the box of b's control points, and whether b lies in it:
// a rational curve whose weights are all positive lies in the hull of
// its control points.
func hullBox(b *srf.SBezier) (lo, hi geom.Vector, ok bool) {
	lo, hi = b.Ctrl[0], b.Ctrl[0]
	for i := 0; i <= b.Degree; i++ {
		if !(b.Weight[i] > 0) {
			return lo, hi, false
		}
		p := b.Ctrl[i]
		lo = geom.Vector{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = geom.Vector{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	return lo, hi, true
}

// outsideBox reports whether p lies further than m outside the box lo,
// hi along an axis.
func outsideBox(p, lo, hi geom.Vector, m float64) bool {
	return p.X < lo.X-m || p.X > hi.X+m || p.Y < lo.Y-m || p.Y > hi.Y+m || p.Z < lo.Z-m || p.Z > hi.Z+m
}

// mitreCornerTol is how near a side a corner of a patch across a mitre
// lies when the side is split at it: both are the same curve's.
const mitreCornerTol = 1e-6

// cutBack cuts the faces at the blend's edge back along the curves the
// ball touches them, and its ends' faces to its ends; it gives the loops
// an end that runs off a face cuts the patches it crosses to, by patch.
func (bl *rbBlend) cutBack(sh *srf.SShell) (map[int][]srf.SBezier, error) {
	rb, t, all, secs, cross := bl.rb, bl.rb.t, bl.all, bl.secs, bl.cross
	at := midpoint(rb.pts)
	row := all[0]
	m := len(row)
	// sideRow is the row of patches along side k.
	sideRow := func(k int) []srf.SSurface { return all[k*(len(all)-1)] }
	// The fillet's corner at section j on side k.
	corner := func(j, k int) geom.Vector {
		row := sideRow(k)
		i := 0
		if k == 1 {
			i = row[0].DegM
		}
		if j == m {
			if !rb.closed {
				return row[m-1].Ctrl[i][row[m-1].DegN]
			}
			j = 0
		}
		return row[j].Ctrl[i][0]
	}
	onChain := map[int]bool{}
	for _, v := range rb.verts {
		onChain[v] = true
	}
	isChain := map[int]bool{}
	chainCurve := map[core.HSCurve]bool{}
	onChainLine := func(p geom.Vector) bool {
		for _, pc := range rb.pieces {
			if distanceToPolyline(p, t.Edges[pc.Edge].Points) < 10*geom.LengthEps {
				return true
			}
		}
		return false
	}
	for _, pc := range rb.pieces {
		isChain[pc.Edge] = true
		ed := &t.Edges[pc.Edge]
		chainCurve[ed.Curve] = true
		for _, ce := range ed.CoEdges {
			chainCurve[t.CoEdges[ce].Curve] = true
		}
	}

	// Each seam the ball's point crosses is cut there; the piece from
	// the edge to the cut goes.
	type pair struct{ a, b geom.Vector }
	var drop []pair
	// The patches round a pole the strip takes whole (seamPole).
	swallowed := map[int]bool{}
	for _, c := range cross {
		j, best := -1, 1e-5*rb.length
		for i := range secs {
			if rb.closed && i == m {
				continue
			}
			d := math.Abs(secs[i].s - c.s)
			if rb.closed {
				// Round the closed edge: a crossing just before the start's.
				d = math.Min(d, math.Abs(d-rb.length))
			}
			if d < best {
				j, best = i, d
			}
		}
		if j < 0 {
			return nil, filletErr(at, "a seam's crossing is not among the fillet's sections")
		}
		q := corner(j, c.side)
		if sn, ok := rb.poleSnapAt(c); ok {
			// Through a pole (nearPoles): no seam is cut, those from the
			// pole to the edge go, and the patches between them.
			p, ok := rb.passPole(sn.v, c, isChain, func(v int) bool {
				return onChain[v] || onChainLine(t.Vertices[v].P)
			})
			if !ok {
				return nil, filletErr(q, "the fillet's edge passes through a pole of the face: make it a little smaller or larger")
			}
			for _, w := range p.to {
				drop = append(drop, pair{t.Vertices[p.v].P, t.Vertices[w].P})
			}
			for _, f := range p.swallowed {
				swallowed[f] = true
			}
			continue
		}
		// The seam between the two patches from a vertex of the edge, the
		// one nearest the crossing: two patches may meet along two seams,
		// either side of a hole.
		// The seam may end at a vertex of the chain, or part way along one
		// of its edges, as a file's patches' seams do on a whole circle.
		x, v, near := -1, -1, math.Inf(1)
		for y := range t.Edges {
			fs := t.EdgeFaces(y)
			if isChain[y] || ((fs[0] != c.faces[0] || fs[1] != c.faces[1]) && (fs[0] != c.faces[1] || fs[1] != c.faces[0])) {
				continue
			}
			for _, cv := range t.Edges[y].V {
				if !onChain[cv] && !onChainLine(t.Vertices[cv].P) {
					continue
				}
				if d := distanceToPolyline(q, t.Edges[y].Points); d < near {
					x, v, near = y, cv, d
				}
			}
		}
		if x < 0 {
			// The seam may start at a pole of the face, where all its
			// patches' seams meet (a cone's apex, a sphere's top) inside
			// the strip the fillet takes: the cut runs to the pole, and the
			// seams from it to the edge go, and the patches between them
			// the ball's point never reaches.
			p, ok := rb.seamPole(c, cross, q, isChain, func(v int) bool {
				return onChain[v] || onChainLine(t.Vertices[v].P)
			})
			speck := rb.poleSpeck()
			if !ok {
				if rb.atSeamEnd(c.faces, q, speck) {
					return nil, filletErr(q, "the fillet's edge passes through a pole of the face: make it a little smaller or larger")
				}
				return nil, filletErr(q, "the fillet crosses a seam of a face that doesn't reach the edge: make it smaller")
			}
			if q.Minus(t.Vertices[p.v].P).Magnitude() < speck {
				// Split there, the seam's piece to the pole is a speck the
				// faces round it can't be trimmed by; two crossings that
				// near it were put through it (nearPoles).
				return nil, filletErr(q, "the fillet's edge passes through a pole of the face: make it a little smaller or larger")
			}
			if err := splitNearest(sh, q, t.Vertices[p.v].P); err != nil {
				return nil, filletErr(q, "the fillet is wider than a patch of the face here: make it smaller")
			}
			drop = append(drop, pair{q, t.Vertices[p.v].P})
			for _, w := range p.to {
				drop = append(drop, pair{t.Vertices[p.v].P, t.Vertices[w].P})
			}
			for _, f := range p.swallowed {
				swallowed[f] = true
			}
			continue
		}
		// By the curve nearest the point: a curve may run along both
		// seams, and an earlier cut gives it new handles.
		if err := splitNearest(sh, q, t.Vertices[v].P); err != nil {
			return nil, filletErr(q, "the fillet is wider than a patch of the face here: make it smaller")
		}
		drop = append(drop, pair{q, t.Vertices[v].P})
	}

	// An open chain's ends: each side's face cut back along the flat
	// face's edge to where the fillet's end meets it, and that piece of
	// the edge gone from the flat face too, which takes the fillet's end.
	var endCuts []rbEndCut
	if !rb.closed {
		for k, end := range rb.ends {
			if !end.mitre {
				continue
			}
			arc := secs[0].arc
			if k == 1 {
				arc = secs[len(secs)-1].arc
			}
			q, v := arc.Ctrl[0], t.Vertices[end.v].P
			if end.ban[1] >= 0 {
				q = arc.Ctrl[len(arc.Ctrl)-1]
			}
			if end.shared != nil {
				// The end that fitted the mitre cuts the crease, once.
				var err error
				if q, v, err = rb.mitreCut(sh, k, arc); err != nil {
					return nil, err
				}
			}
			// A seam of the face both sides share that leaves the vertex
			// under the mitre, cut there before (splitMitreSeams): the piece
			// back to the vertex goes from this chain's patch of the face.
			if qs, ok := rb.mitreSeam(k, arc); ok {
				drop = append(drop, pair{qs, t.Vertices[end.v].P})
			}
			if rb.mateKinked(k) {
				// The larger end cut the crease, at its own depth.
				q = rb.mateCreaseEnd(k)
			}
			drop = append(drop, pair{q, v})
		}
		for k, end := range rb.ends {
			if end.mitre || end.fade || end.pivot {
				// endCuts is by end: a mitre end cuts nothing more, nor
				// does a pivot's, whose corner cuts the crease (pivotCorner),
				// and where the crease fades out there is no face to cut.
				endCuts = append(endCuts, rbEndCut{})
				continue
			}
			sec := secs[0]
			if k == 1 {
				sec = secs[len(secs)-1]
			}
			cut, err := rb.cutEnd(sh, end, sec.arc)
			if err != nil {
				return nil, err
			}
			for i := range 2 {
				if cut.goes[i] == nil && cut.offOn(i) == nil {
					drop = append(drop, pair{cut.q[i], t.Vertices[end.v].P})
				}
			}
			if cut.off != nil && len(all) > 1 {
				return nil, filletErr(t.Vertices[end.v].P, "the fillet runs off a face at one end and "+
					"ends on a curved face too wide to follow at the other: make it smaller")
			}
			endCuts = append(endCuts, cut)
		}
	}
	// Ends that run off: where the fillet takes side j's face whole, only
	// where the end sections cross the next faces; else where the
	// contact comes back under them too.
	cons, err := rb.consumedRunOff(row, endCuts, isChain)
	if err != nil {
		return nil, err
	}
	for k, cut := range endCuts {
		ro := cut.off
		if ro == nil {
			continue
		}
		w := t.Vertices[ro.w].P
		if cut.also != nil {
			// Both sides run off (rollingrunoff_both.go).
			for _, ro := range cut.runOffs() {
				if err := rb.runOffCuts(sh, row, k, ro); err != nil {
					return nil, err
				}
				drop = append(drop, pair{t.Vertices[cut.end.v].P, t.Vertices[ro.w].P},
					pair{t.Vertices[ro.w].P, ro.p2})
			}
			if err := rb.bothRunOffs(row, k, cut); err != nil {
				return nil, err
			}
			continue
		}
		if cons != nil {
			if err := rb.runOffCross(sh, row, k, ro); err != nil {
				return nil, err
			}
			ro.consumed, ro.first, ro.after = true, 0, m
			if cons.whole {
				ro.whole, ro.wholeLead = endCuts[1-k].off, k == 0
			} else {
				ro.r = t.Vertices[cons.r].P
			}
			drop = append(drop, pair{t.Vertices[cut.end.v].P, w})
			continue
		}
		if err := rb.runOffCuts(sh, row, k, ro); err != nil {
			return nil, err
		}
		drop = append(drop, pair{t.Vertices[cut.end.v].P, w}, pair{w, ro.p2})
	}
	// The fillet's patches an end that runs off cuts, as loops, and the
	// curves across them in the next face's plane.
	loops := map[int][]srf.SBezier{}
	var across [2][]srf.SBezier
	switch {
	case cons != nil && cons.whole:
		var cut []srf.SBezier
		if loops, cut, err = rb.wholeLoops(sh, row, endCuts); err != nil {
			return nil, err
		}
		across = [2][]srf.SBezier{cut, cut}
	case cons != nil:
		if loops, across, err = rb.consumedLoops(sh, row, endCuts, cons); err != nil {
			return nil, err
		}
	}
	acrossOf := map[*rbRunOff][]srf.SBezier{}
	for k, cut := range endCuts {
		if cut.off == nil {
			continue
		}
		if cons != nil {
			acrossOf[cut.off] = across[k]
			continue
		}
		ls, as, err := rb.clipRunOffs(sh, row, cut)
		if err != nil {
			return nil, err
		}
		for b, l := range ls {
			if _, ok := loops[b]; ok {
				return nil, rb.runOffApart(endCuts, at)
			}
			loops[b] = l
		}
		maps.Copy(acrossOf, as)
	}
	// Feet that run off their faces along the chain and come back, cut
	// by the faces they run onto (rollingrunoff_dip.go).
	var dips []*rbDip
	for k := range 2 {
		if cons != nil && k == cons.j {
			continue
		}
		on, err := rb.dipsOn(k, sideRow(k), isChain, endCuts)
		if err != nil {
			return nil, err
		}
		dips = append(dips, on...)
	}
	if len(dips) > 0 {
		bl.rowLoops = map[[2]int][]srf.SBezier{}
		if err := rb.cutDips(sh, all, dips, loops, bl.rowLoops, func(a, b geom.Vector) { drop = append(drop, pair{a, b}) }); err != nil {
			return nil, err
		}
	}

	// Where the crease fades out, the edge goes on past the fillet: it
	// is split there, and only the piece the fillet takes goes. A crease
	// may fade out at both ends, as one that turns back past where it
	// faded does between there and a ring where it fades again. The end
	// at 1 is taken first: the loop's sides before its end section stay
	// where they are for the end at 0.
	faded := map[int]bool{}
	for _, k := range []int{1, 0} {
		end := rb.ends[k]
		if end == nil || !end.fade {
			continue
		}
		if len(all) != 1 {
			return nil, filletErr(end.p, "a fillet that fades out is one row of patches")
		}
		if err := rb.splitAtFade(sh, k, chainCurve); err != nil {
			return nil, err
		}
		// The end patch's end section, from foot to foot, goes by the
		// point where the crease fades out.
		b := k * (m - 1)
		l, ok := loops[b]
		if ok && !faded[b] {
			return nil, filletErr(end.p, "the fillet fades out where it runs off a face: make it smaller")
		}
		if !ok {
			l = patchLoop(&row[b])
		}
		p := end.p
		if k == 1 {
			l = append(append(append([]srf.SBezier{}, l[:2]...), fadeLine(l[2].Start(), p), fadeLine(p, l[2].Finish())), l[3:]...)
		} else {
			l = append([]srf.SBezier{fadeLine(l[0].Start(), p), fadeLine(p, l[0].Finish())}, l[1:]...)
		}
		loops[b], faded[b] = l, true
	}

	// The faces at the edge, cut back along the fillet's edges.
	nextH := newCurveHandle(sh)
	for k := range 2 {
		if cons != nil && k == cons.j {
			// Side j's face goes whole, below.
			for _, f := range rb.side[k] {
				if swallowed[f] {
					return nil, filletErr(at, "the fillet crosses a seam from a pole of a face it takes whole: make it smaller")
				}
			}
			continue
		}
		pieces := map[int][]int{}
		for b := range m {
			// Between two sections' feet on this side, which near an end
			// are the ball's own at arc lengths of their own (footAt): a
			// seam crossed there is between those (rampCrossings).
			sec, err := rb.section((secs[b].footAt(k) + secs[b+1].footAt(k)) / 2)
			if err != nil {
				return nil, err
			}
			f := sec.foot[k].f
			pieces[f] = append(pieces[f], b)
		}
		poleFwd := rb.poleForwards(sh, k, chainCurve)
		kDips := dipsAt(dips, k)
		for _, f := range rb.side[k] {
			s := sh.FindSurface(t.Faces[f].Surface)
			if s == nil {
				return nil, filletErr(at, "a face at the edge is not in the shell")
			}
			fwd, found := rb.forward(sh, s, chainCurve)
			if pf, ok := poleFwd[f]; ok && !found {
				fwd, found = pf, true
			}
			var kept []srf.STrimBy
			for _, tb := range s.Trim {
				if chainCurve[tb.Curve] {
					continue
				}
				gone := false
				for _, d := range drop {
					if tb.StartP.Equals(d.a) && tb.FinishP.Equals(d.b) || tb.StartP.Equals(d.b) && tb.FinishP.Equals(d.a) {
						gone = true
					}
				}
				if !gone {
					kept = append(kept, tb)
				}
			}
			if swallowed[f] && len(pieces[f]) == 0 {
				// Round the pole, with no foot on it: its loop there goes
				// whole, and what the patch has elsewhere stays, closed.
				if !trimsClose(kept) {
					return nil, filletErr(at, "the fillet crosses a seam from a pole of a face that runs on past the fillet: make it smaller")
				}
				if len(kept) > 0 {
					s.Trim = kept
					forget(s)
					delete(swallowed, f)
				}
				continue
			}
			delete(swallowed, f)
			if len(pieces[f]) > 0 && !found {
				return nil, filletErr(at, "a face the fillet touches is not along the edge")
			}
			for _, b := range pieces[f] {
				sb, ok := rb.contactPiece(sideRow(k), endCuts, k, b)
				if !ok {
					continue
				}
				for _, sb := range dipPieces(sb, b, kDips) {
					var pts []geom.Vector
					sb.MakePwlIntoPoints(&pts, sh.Tol, 0)
					pts[0], pts[len(pts)-1] = sb.Start(), sb.Finish()
					nc := srf.SCurve{H: nextH, Exact: sb, IsExact: true, Deg: sb.Degree, SurfA: s.H}
					nextH.V++
					for _, p := range pts {
						nc.Points = append(nc.Points, srf.SCurvePt{Vertex: true, P: p})
					}
					tb := srf.STrimBy{Curve: nc.H, StartP: sb.Start(), FinishP: sb.Finish(), Start: 0, Finish: 1}
					if !fwd {
						tb.Backwards, tb.StartP, tb.FinishP = true, sb.Finish(), sb.Start()
					}
					kept = append(kept, tb)
					sh.Curve = append(sh.Curve, nc)
				}
				for ke := range rb.ends {
					if !rb.mateKinked(ke) || b != ke*(m-1) || rb.ends[ke].ban[k] < 0 {
						continue
					}
					// On this side's wall from the fillet's last foot, where
					// the larger fillet's mitre meets it, along that mitre's
					// second span down to the crease.
					spans := rb.mateWallSpans(ke)
					if fwd != (ke == 1) {
						slices.Reverse(spans)
						for i := range spans {
							spans[i].Reverse()
						}
					}
					for _, span := range spans {
						var spts []geom.Vector
						span.MakePwlIntoPoints(&spts, sh.Tol, 0)
						spts[0], spts[len(spts)-1] = span.Start(), span.Finish()
						wc := srf.SCurve{H: nextH, Exact: span, IsExact: true, Deg: span.Degree, SurfA: s.H}
						nextH.V++
						for _, p := range spts {
							wc.Points = append(wc.Points, srf.SCurvePt{Vertex: true, P: p})
						}
						sh.Curve = append(sh.Curve, wc)
						kept = append(kept, srf.STrimBy{Curve: wc.H, StartP: span.Start(), FinishP: span.Finish(), Start: 0, Finish: 1})
					}
				}
				for fk := range 2 {
					if !faded[b] || b != fk*(m-1) || !rb.ends[fk].fade {
						continue
					}
					// On from the fillet's end foot to where the crease
					// fades out, which the fillet's end patch shares.
					line := fadeLine(sb.Start(), rb.ends[fk].p)
					if fk == 1 {
						line = fadeLine(sb.Finish(), rb.ends[fk].p)
					}
					if fwd != (fk == 1) {
						line.Reverse()
					}
					lc := srf.SCurve{H: nextH, Exact: line, IsExact: true, Deg: 1, SurfA: s.H,
						Points: []srf.SCurvePt{{Vertex: true, P: line.Start()}, {Vertex: true, P: line.Finish()}}}
					nextH.V++
					sh.Curve = append(sh.Curve, lc)
					kept = append(kept, srf.STrimBy{Curve: lc.H, StartP: line.Start(), FinishP: line.Finish(), Start: 0, Finish: 1})
				}
			}
			s.Trim = kept
			forget(s)
		}
	}
	for k, cut := range endCuts {
		if cut.end == nil {
			// A mitre end: its mate's fillet closes it.
			continue
		}
		if ro := cut.off; ro != nil {
			// The end section's part under the next faces' planes, from side
			// 1-j's cut, or the other p1, to p1.
			part := endSectionPart(row, k, cut)
			if cut.also != nil {
				e := &runOffEdit{rb: rb, sh: sh, h: &nextH}
				if err := e.closeRunOffBoth(cut, part, acrossOf); err != nil {
					return nil, err
				}
				continue
			}
			if err := rb.closeRunOff(sh, cut, part, acrossOf[ro], &nextH); err != nil {
				return nil, err
			}
			continue
		}
		if err := rb.closeEnd(sh, cut, &nextH); err != nil {
			return nil, err
		}
	}
	if err := rb.closeDips(sh, dips, &nextH); err != nil {
		return nil, err
	}
	if cons != nil {
		dropSurfaceOf(sh, t, cons.f)
	}
	for _, f := range slices.Sorted(maps.Keys(swallowed)) {
		dropSurfaceOf(sh, t, f)
	}
	return loops, nil
}

// fadeLine is the line from a to b.
func fadeLine(a, b geom.Vector) srf.SBezier {
	var sb srf.SBezier
	sb.Degree = 1
	sb.Ctrl[0], sb.Ctrl[1] = a, b
	sb.Weight[0], sb.Weight[1] = 1, 1
	return sb
}

// splitAtFade splits the chain's curves at the point where the crease
// fades out at end k, and leaves in chainCurve only the pieces between
// that point and the fillet's other end: the rest of the edge stays.
func (rb *rollingBall) splitAtFade(sh *srf.SShell, k int, chainCurve map[core.HSCurve]bool) error {
	t, p := rb.t, rb.ends[k].p
	v := t.Vertices[rb.verts[len(rb.verts)-1]].P
	if k == 0 {
		v = t.Vertices[rb.verts[0]].P
	}
	if err := splitNearest(sh, p, v); err != nil {
		return filletErr(p, "the edge can't be split where its crease fades out")
	}
	// The pieces from p: back along the fillet's own edge, or on past
	// it, the way the edge runs on past the end.
	on := rb.tan[len(rb.tan)-1]
	if k == 0 {
		on = rb.tan[0].ScaledBy(-1)
	}
	for i := range sh.Curve {
		c := &sh.Curve[i]
		at := pointIndex(c, p)
		if at < 0 || len(c.Points) < 2 || at != 0 && at != len(c.Points)-1 {
			continue
		}
		next := c.Points[1].P
		if at != 0 {
			next = c.Points[len(c.Points)-2].P
		}
		if next.Minus(p).Dot(on) < 0 {
			chainCurve[c.H] = true
		} else {
			delete(chainCurve, c.H)
		}
	}
	return nil
}

// forward reports whether surface s's face runs the edge along the way
// the chain does, from a trim of it along the edge, and whether it has
// one.
func (rb *rollingBall) forward(sh *srf.SShell, s *srf.SSurface, chainCurve map[core.HSCurve]bool) (bool, bool) {
	for _, tb := range s.Trim {
		if !chainCurve[tb.Curve] {
			continue
		}
		c := sh.FindCurve(tb.Curve)
		if c == nil || len(c.Points) < 2 {
			continue
		}
		i0, i1 := pointIndex(c, tb.StartP), pointIndex(c, tb.FinishP)
		if i0 < 0 {
			continue
		}
		step := 1
		if i1 >= 0 && i1 < i0 || i1 == i0 && tb.Backwards {
			step = -1
		}
		j := i0 + step
		if j < 0 || j >= len(c.Points) {
			continue
		}
		p, q := c.Points[i0].P, c.Points[j].P
		if rb.mitred() && p.Equals(rb.t.Vertices[rb.ends[0].v].P) && j+step >= 0 && j+step < len(c.Points) {
			// A mitred chain's vertex is its first point and its last, the
			// tangents there half a turn apart: compare a step on.
			p, q = q, c.Points[j+step].P
		}
		best, bestD := 0, math.Inf(1)
		for i, x := range rb.pts {
			if d := x.Minus(p).Magnitude(); d < bestD {
				best, bestD = i, d
			}
		}
		return q.Minus(p).Dot(rb.tan[best]) > 0, true
	}
	return false, false
}

// splitNearest splits the shell's curve nearest p, of those running
// through p and v, at p, with every trim along it; and any other curve
// along the same edge, as a Boolean leaves one for each face.
func splitNearest(sh *srf.SShell, p, v geom.Vector) error {
	bestD := math.Inf(1)
	type cand struct {
		h core.HSCurve
		d float64
	}
	var cands []cand
	for i := range sh.Curve {
		c := &sh.Curve[i]
		if pointIndex(c, v) < 0 {
			continue
		}
		pts := make([]geom.Vector, len(c.Points))
		for j := range c.Points {
			pts[j] = c.Points[j].P
		}
		d := distanceToPolyline(p, pts)
		cands = append(cands, cand{c.H, d})
		bestD = math.Min(bestD, d)
	}
	if len(cands) == 0 {
		return ErrNotOnEdge
	}
	for _, c := range cands {
		if c.d <= bestD+geom.LengthEps {
			if err := splitCurve(sh, c.h, p); err != nil {
				return err
			}
		}
	}
	return nil
}

// nearestOnWithin is the point of patch s nearest x, within the patch
// carried on by ext past each of its sides in (u, v): from the kernel's
// guess, by Gauss-Newton steps, which the kernel's own first-order
// steps leave short of for a point off the surface. It keeps these
// plain steps rather than srf.SSurface.Project: most of the points it
// is given are on faces far from the ball, where the steps don't settle
// and the answer is thrown away, and Project's refining them made the
// fillets of TestFilletOnOtherSolids four times slower, none better.
// onPatchEdge reports whether parameter u is at an end of a patch's
// range.
func onPatchEdge(u float64) bool {
	return math.Abs(u) < 1e-9 || math.Abs(u-1) < 1e-9
}

// longStep is the step in (u, v), summed, past which nearestOnWithin
// checks that it brings the point nearer.
const longStep = 1e-3

func nearestOnWithin(s *srf.SSurface, x geom.Vector, ext float64) (float64, float64, geom.Vector) {
	var u, v float64
	s.ClosestPointToUV(x, &u, &v, false)
	clamp := func(a float64) float64 { return math.Max(-ext, math.Min(1+ext, a)) }
	u, v = clamp(u), clamp(v)
	for range 80 {
		var p, tu, tv geom.Vector
		s.PointAndTangentsAt(u, v, &p, &tu, &tv, true)
		d := x.Minus(p)
		a11, a12, a22 := tu.Dot(tu), tu.Dot(tv), tv.Dot(tv)
		b1, b2 := tu.Dot(d), tv.Dot(d)
		det := a11*a22 - a12*a12
		if !(math.Abs(det) > 1e-300) {
			break
		}
		du, dv := (a22*b1-a12*b2)/det, (a11*b2-a12*b1)/det
		nu, nv := clamp(u+du), clamp(v+dv)
		// A long step that takes the point further away has overshot
		// round a twisted patch's curve, as at a loft's corner: halved
		// until it doesn't. The short steps near the foot are left alone,
		// cheap and to the last bit as they were.
		for range 12 {
			if math.Abs(du)+math.Abs(dv) < longStep || s.PointAt(nu, nv).Minus(x).Magnitude() <= d.Magnitude()*(1+1e-9)+1e-12 {
				break
			}
			du, dv = du/2, dv/2
			nu, nv = clamp(u+du), clamp(v+dv)
		}
		moved := math.Abs(nu-u) + math.Abs(nv-v)
		u, v = nu, nv
		if moved < 1e-15 {
			break
		}
	}
	return u, v, s.PointAt(u, v)
}
