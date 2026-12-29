package srf

import (
	"math"
	"slices"
	"sync"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// This file ports the SKdNode part of solvespace/src/mesh.cpp: a
// kd-tree over a mesh's triangles, used to find the edges of the mesh
// that have no mate (naked), that cross other triangles, or that
// outline it.

// kdTreeEps is how close to a node's splitting plane a triangle must be
// to go on both sides.
const kdTreeEps = 20 * lengthEps

// SKdNode is a node of the kd-tree: an interior node splits space at
// coordinate Which == C, a leaf holds a list of triangles.
type SKdNode struct {
	Which int // whether C is x, y, or z
	C     float64

	Gt, Lt *SKdNode

	Tris []*STriangle
}

// glibcRand reproduces glibc's rand() (the TYPE_3 additive feedback
// generator of random_r) after srand(seed), so that the kd-tree, and so
// the order in which it finds edges, comes out as the goldens record.
type glibcRand struct {
	r []int32
	i int
}

func newGlibcRand(seed uint32) *glibcRand {
	if seed == 0 {
		seed = 1
	}
	g := &glibcRand{r: make([]int32, 344)}
	g.r[0] = int32(seed)
	for i := 1; i < 31; i++ {
		// r[i] = (16807 * r[i-1]) % 2147483647, without overflow
		hi := g.r[i-1] / 127773
		lo := g.r[i-1] % 127773
		word := 16807*lo - 2836*hi
		if word < 0 {
			word += 2147483647
		}
		g.r[i] = word
	}
	for i := 31; i < 34; i++ {
		g.r[i] = g.r[i-31]
	}
	for i := 34; i < 344; i++ {
		g.r[i] = int32(uint32(g.r[i-31]) + uint32(g.r[i-3]))
	}
	g.i = 344
	return g
}

func (g *glibcRand) rand() int {
	v := int32(uint32(g.r[g.i-31]) + uint32(g.r[g.i-3]))
	g.r = append(g.r, v)
	g.i++
	return int(uint32(v) >> 1)
}

// SKdNodeFrom builds the kd-tree over copies of mesh m's triangles, in
// the shuffled order glibcRand gives them.
func SKdNodeFrom(m *SMesh) *SKdNode {
	return SKdNodeFromPaced(m, nil)
}

// kdPaceAt is the fewest triangles a node of the tree holds for
// SKdNodeFromPaced to pace before splitting it.
const kdPaceAt = 2048

// SKdNodeFromPaced is SKdNodeFrom calling pace, when not nil, before it
// splits each node of kdPaceAt triangles or more, as a shell's pace is
// called (SShell.PaceBy). The tree is SKdNodeFrom's.
func SKdNodeFromPaced(m *SMesh, pace func()) *SKdNode {
	copies := make([]STriangle, len(m.Triangles))
	copy(copies, m.Triangles)
	tra := make([]*STriangle, len(copies))
	for i := range copies {
		tra[i] = &copies[i]
	}

	rnd := newGlibcRand(0)
	n := len(tra)
	for n > 1 {
		k := rnd.rand() % n
		n--
		tra[k], tra[n] = tra[n], tra[k]
	}

	// The list is built by prepending, which reverses the order.
	tll := make([]*STriangle, len(tra))
	for i, tr := range tra {
		tll[len(tra)-1-i] = tr
	}
	return skdNodeFromList(tll, pace)
}

// skdNodeFromList builds the kd-tree over tll, calling pace as
// SKdNodeFromPaced says.
func skdNodeFromList(tll []*STriangle, pace func()) *SKdNode {
	ret := &SKdNode{}
	if len(tll) == 0 {
		return ret
	}
	if pace != nil && len(tll) >= kdPaceAt {
		pace()
	}

	// Each axis is tallied alone, those of a large node at once.
	var axes [3]kdSplit
	if pace == nil && len(tll) >= kdAtOnceAt {
		par.For(3, func(i int) { axes[i] = kdSplitAt(tll, i) })
	} else {
		for i := range axes {
			axes[i] = kdSplitAt(tll, i)
		}
	}
	var badness [3]float64
	for i, ax := range axes {
		badness[i] = math.Pow(float64(ax.lt), 4) + math.Pow(float64(ax.gt), 4)
	}
	which := 2
	if badness[0] < badness[1] && badness[0] < badness[2] {
		which = 0
	} else if badness[1] < badness[2] {
		which = 1
	}

	at := axes[which].at
	if len(tll) < 3 || len(tll) == axes[which].gt || len(tll) == axes[which].lt {
		ret.Tris = tll
		return ret
	}

	// Each list is prepended to, reversing the order.
	var lgt, llt []*STriangle
	for _, tr := range slices.Backward(tll) {

		a, b, c := tr.A.Element(which), tr.B.Element(which), tr.C.Element(which)

		if a < at+kdTreeEps || b < at+kdTreeEps || c < at+kdTreeEps {
			llt = append(llt, tr)
		}
		if a > at-kdTreeEps || b > at-kdTreeEps || c > at-kdTreeEps {
			lgt = append(lgt, tr)
		}
	}

	ret.Which = which
	ret.C = at
	// Each side is built from its own list alone, so the two sides of
	// a large node are built at once: the same tree. A paced build stays
	// on its goroutine, which the pace must be called from.
	if pace == nil && len(tll) >= kdAtOnceAt {
		par.For(2, func(i int) {
			if i == 0 {
				ret.Gt = skdNodeFromList(lgt, nil)
			} else {
				ret.Lt = skdNodeFromList(llt, nil)
			}
		})
		return ret
	}
	ret.Gt = skdNodeFromList(lgt, pace)
	ret.Lt = skdNodeFromList(llt, pace)
	return ret
}

// kdSplit is where a node would be split along one axis: at the mean of
// its triangles' coordinates, with lt and gt of them on the two sides.
type kdSplit struct {
	at     float64
	lt, gt int
}

// kdSplitAt is the split of tll along axis i.
func kdSplitAt(tll []*STriangle, i int) (k kdSplit) {
	for _, tr := range tll {
		k.at += tr.A.Element(i)
		k.at += tr.B.Element(i)
		k.at += tr.C.Element(i)
	}
	k.at /= float64(len(tll) * 3)
	for _, tr := range tll {
		a, b, c := tr.A.Element(i), tr.B.Element(i), tr.C.Element(i)
		if a < k.at+kdTreeEps || b < k.at+kdTreeEps || c < k.at+kdTreeEps {
			k.lt++
		}
		if a > k.at-kdTreeEps || b > k.at-kdTreeEps || c > k.at-kdTreeEps {
			k.gt++
		}
	}
	return k
}

// kdAtOnceAt is the fewest triangles a node of the tree holds for its
// two sides to be built on goroutines of their own, and its axes to be
// tallied on theirs: below it, a side takes less than starting one.
const kdAtOnceAt = 4096

// ClearTags zeroes the tags of every triangle in the tree.
func (n *SKdNode) ClearTags() {
	if n.Gt != nil && n.Lt != nil {
		n.Gt.ClearTags()
		n.Lt.ClearTags()
		return
	}
	for _, tr := range n.Tris {
		tr.Tag = 0
	}
}

// AddTriangle adds tr to every leaf whose region it touches.
func (n *SKdNode) AddTriangle(tr *STriangle) {
	if n.Gt != nil && n.Lt != nil {
		ta, tb, tc := tr.A.Element(n.Which), tr.B.Element(n.Which), tr.C.Element(n.Which)
		if ta < n.C+kdTreeEps || tb < n.C+kdTreeEps || tc < n.C+kdTreeEps {
			n.Lt.AddTriangle(tr)
		}
		if ta > n.C-kdTreeEps || tb > n.C-kdTreeEps || tc > n.C-kdTreeEps {
			n.Gt.AddTriangle(tr)
		}
		return
	}
	// The leaf's list is prepended to.
	n.Tris = append([]*STriangle{tr}, n.Tris...)
}

// MakeMeshInto adds each triangle of the tree to m once.
func (n *SKdNode) MakeMeshInto(m *SMesh) {
	if n.Gt != nil {
		n.Gt.MakeMeshInto(m)
	}
	if n.Lt != nil {
		n.Lt.MakeMeshInto(m)
	}
	for _, tr := range n.Tris {
		if tr.Tag != 0 {
			continue
		}
		m.Triangles = append(m.Triangles, *tr)
		tr.Tag = 1
	}
}

// ListTrianglesInto lists each triangle of the tree once.
func (n *SKdNode) ListTrianglesInto(tl *[]*STriangle) {
	if n.Gt != nil {
		n.Gt.ListTrianglesInto(tl)
	}
	if n.Lt != nil {
		n.Lt.ListTrianglesInto(tl)
	}
	for _, tr := range n.Tris {
		if tr.Tag != 0 {
			continue
		}
		*tl = append(*tl, tr)
		tr.Tag = 1
	}
}

// SnapToVertex splits every triangle with an edge that goes through v
// (but not a vertex at v) so that it has a vertex there: the triangle
// is modified, and the new one goes in extras.
func (n *SKdNode) SnapToVertex(v geom.Vector, extras *SMesh) {
	if n.Gt != nil && n.Lt != nil {
		vc := v.Element(n.Which)
		if vc < n.C+kdTreeEps {
			n.Lt.SnapToVertex(v, extras)
		}
		if vc > n.C-kdTreeEps {
			n.Gt.SnapToVertex(v, extras)
		}
		// Nothing bad happens if the triangle to be split appears in both
		// branches; the first call will split the triangle, so that the
		// second call will do nothing, because the modified triangle will
		// already contain v
		return
	}

	for _, tr := range n.Tris {
		// Do a cheap bbox test first
		mightHit := true

		for k := range 3 {
			trA, trB, trC := tr.A.Element(k), tr.B.Element(k), tr.C.Element(k)
			vk := v.Element(k)
			if trA < vk-kdTreeEps && trB < vk-kdTreeEps && trC < vk-kdTreeEps {
				mightHit = false
				break
			}
			if trA > vk+kdTreeEps && trB > vk+kdTreeEps && trC > vk+kdTreeEps {
				mightHit = false
				break
			}
		}
		if !mightHit {
			continue
		}

		if tr.A.Equals(v) {
			tr.A = v
			continue
		}
		if tr.B.Equals(v) {
			tr.B = v
			continue
		}
		if tr.C.Equals(v) {
			tr.C = v
			continue
		}

		if tr.IsDegenerate() {
			continue
		}

		if v.OnLineSegment(tr.A, tr.B, geom.LengthEps) {
			extras.AddTriangle(STriangleFrom(tr.Meta, tr.A, v, tr.C))
			tr.A = v
			continue
		}
		if v.OnLineSegment(tr.B, tr.C, geom.LengthEps) {
			extras.AddTriangle(STriangleFrom(tr.Meta, tr.B, v, tr.A))
			tr.B = v
			continue
		}
		if v.OnLineSegment(tr.C, tr.A, geom.LengthEps) {
			extras.AddTriangle(STriangleFrom(tr.Meta, tr.C, v, tr.B))
			tr.C = v
			continue
		}
	}
}

// SnapToMesh snaps the tree to each vertex of each triangle of m; if m
// is the mesh the tree was made from, the result is vertex-to-vertex.
func (n *SKdNode) SnapToMesh(m *SMesh) {
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		if tr.IsDegenerate() {
			continue
		}
		for j := range 3 {
			v := tr.vertex(j)

			var extra SMesh
			n.SnapToVertex(v, &extra)

			for k := range extra.Triangles {
				tra := extra.Triangles[k]
				n.AddTriangle(&tra)
			}
		}
	}
}

// SplitLinesAgainstTriangle splits the edges of sel against tr, and
// tags those that tr hides when looking down z.
func (n *SKdNode) SplitLinesAgainstTriangle(sel *SEdgeList, tr *STriangle) {
	var seln SEdgeList

	tn := tr.Normal().WithMagnitude(1)
	td := tn.Dot(tr.A)

	// Consider front-facing triangles only.
	if tn.Z <= geom.LengthEps {
		return
	}

	// If the edge crosses our triangle's plane, then split into above
	// and below parts. Note that we must preserve auxA, which contains
	// the style associated with this line, as well as the tag, which
	// contains the occlusion status.
	for i := range sel.Edges {
		se := &sel.Edges[i]
		da := se.A.Dot(tn) - td
		db := se.B.Dot(tn) - td
		if (da < -geom.LengthEps && db > geom.LengthEps) ||
			(db < -geom.LengthEps && da > geom.LengthEps) {
			m := geom.AtIntersectionOfPlaneAndLine(tn, td, se.A, se.B)
			seln.AddEdge(m, se.B, se.AuxA, 0, se.Tag)
			se.B = m
		}
	}
	for _, se := range seln.Edges {
		sel.AddEdge(se.A, se.B, se.AuxA, 0, se.Tag)
	}
	seln.Edges = nil

	for i := range sel.Edges {
		se := &sel.Edges[i]
		pt := se.A.Plus(se.B).ScaledBy(0.5)
		if pt.Dot(tn)-td > -geom.LengthEps {
			// Edge is in front of or on our plane (remember, tn.z > 0)
			// so it is exempt from further splitting
			se.AuxB = 1
		} else {
			// Edge is behind our plane, needs further splitting
			se.AuxB = 0
		}
	}

	// Considering only the (x, y) coordinates, split the edge against our
	// triangle.
	a, b, c := tr.A.ProjectXy(), tr.B.ProjectXy(), tr.C.ProjectXy()

	nrm := [3]geom.Point2d{
		b.Minus(a).Normal().WithMagnitude(1),
		c.Minus(b).Normal().WithMagnitude(1),
		a.Minus(c).Normal().WithMagnitude(1),
	}

	d := [3]float64{nrm[0].Dot(b), nrm[1].Dot(c), nrm[2].Dot(a)}

	// Split all of the edges where they intersect the triangle edges
	for i := range 3 {
		for k := range sel.Edges {
			se := &sel.Edges[k]
			if se.AuxB != 0 {
				continue
			}

			ap, bp := se.A.ProjectXy(), se.B.ProjectXy()
			da := nrm[i].Dot(ap) - d[i]
			db := nrm[i].Dot(bp) - d[i]
			if (da < -geom.LengthEps && db > geom.LengthEps) ||
				(db < -geom.LengthEps && da > geom.LengthEps) {
				dab := db - da
				spl := se.A.ScaledBy(db / dab).Plus(se.B.ScaledBy(-da / dab))
				seln.AddEdge(spl, se.B, se.AuxA, 0, se.Tag)
				se.B = spl
			}
		}
		for _, se := range seln.Edges {
			// The split pieces are all behind the triangle, since only
			// edges behind the triangle got split. So their auxB is 0.
			sel.AddEdge(se.A, se.B, se.AuxA, 0, se.Tag)
		}
		seln.Edges = nil
	}

	for k := range sel.Edges {
		se := &sel.Edges[k]
		var occluded bool
		if se.AuxB != 0 {
			// Lies above or on the triangle plane, so triangle doesn't
			// occlude it.
			occluded = false
		} else {
			// Test the segment to see if it lies outside the triangle
			// (i.e., outside wrt at least one edge), and keep it only
			// then.
			pt := se.A.Plus(se.B).ScaledBy(0.5).ProjectXy()
			occluded = true
			for i := range 3 {
				// If the test point lies on the boundary of our triangle,
				// then we still discard the edge.
				if nrm[i].Dot(pt)-d[i] > geom.LengthEps {
					occluded = false
				}
			}
		}

		if occluded {
			se.Tag = 1
		}
	}
}

// OcclusionTestLine splits orig against the mesh into sel, tagging the
// hidden pieces.
func (n *SKdNode) OcclusionTestLine(orig SEdge, sel *SEdgeList, cnt int) {
	if n.Gt != nil && n.Lt != nil {
		ac, bc := orig.A.Element(n.Which), orig.B.Element(n.Which)
		// We can ignore triangles that are separated in x or y, but triangles
		// that are separated in z may still contribute
		if ac < n.C+kdTreeEps || bc < n.C+kdTreeEps || n.Which == 2 {
			n.Lt.OcclusionTestLine(orig, sel, cnt)
		}
		if ac > n.C-kdTreeEps || bc > n.C-kdTreeEps || n.Which == 2 {
			n.Gt.OcclusionTestLine(orig, sel, cnt)
		}
		return
	}

	for _, tr := range n.Tris {
		if tr.Tag == cnt {
			continue
		}

		n.SplitLinesAgainstTriangle(sel, tr)
		tr.Tag = cnt
	}
}

// EdgeOnInfo is what FindEdgeOn learns about an edge.
type EdgeOnInfo struct {
	Count          int
	FrontFacing    bool
	IntersectsMesh bool
	Tr             *STriangle
	Ai, Bi         int
}

// FindEdgeOn looks for triangles that are mates of the edge a -> b (an
// edge b -> a of theirs), counting them in info.Count; it also reports
// whether the edge crosses the mesh. With coplanarIsInter, an edge
// crossing a triangle on its boundary counts too. Triangles tagged cnt
// were seen already.
func (n *SKdNode) FindEdgeOn(a, b geom.Vector, cnt int, coplanarIsInter bool, info *EdgeOnInfo) {
	if n.Gt != nil && n.Lt != nil {
		ac, bc := a.Element(n.Which), b.Element(n.Which)
		if ac < n.C+kdTreeEps || bc < n.C+kdTreeEps {
			n.Lt.FindEdgeOn(a, b, cnt, coplanarIsInter, info)
		}
		if ac > n.C-kdTreeEps || bc > n.C-kdTreeEps {
			n.Gt.FindEdgeOn(a, b, cnt, coplanarIsInter, info)
		}
		return
	}

	// We are a leaf node; so we iterate over all the triangles in our
	// linked list.
	for _, tr := range n.Tris {
		if tr.Tag == cnt {
			continue
		}
		tr.edgeOn(a, b, coplanarIsInter, info)
		// Ensure that we don't count this triangle twice if it appears
		// in two buckets of the kd tree.
		tr.Tag = cnt
	}
}

// edgeOn is FindEdgeOn's test of the edge a -> b against triangle tr:
// a mate of it counted in info, or its crossing the triangle.
func (tr *STriangle) edgeOn(a, b geom.Vector, coplanarIsInter bool, info *EdgeOnInfo) {
	// Test if this triangle matches up with the given edge
	switch {
	case (a.Equals(tr.B) && b.Equals(tr.A)) ||
		(a.Equals(tr.C) && b.Equals(tr.B)) ||
		(a.Equals(tr.A) && b.Equals(tr.C)):

		info.Count++
		// Record whether this triangle is front- or back-facing.
		info.FrontFacing = tr.Normal().Z > lengthEps
		// Record the triangle
		info.Tr = tr
		// And record which vertices a and b correspond to
		info.Ai = vertexIndex(tr, a)
		info.Bi = vertexIndex(tr, b)

	case (a.Equals(tr.A) && b.Equals(tr.B)) ||
		(a.Equals(tr.B) && b.Equals(tr.C)) ||
		(a.Equals(tr.C) && b.Equals(tr.A)):

		// It's an edge of this triangle, okay.

	default:
		// Check for self-intersection
		nn := tr.Normal().WithMagnitude(1)
		d := tr.A.Dot(nn)
		pa, pb := a.Dot(nn)-d, b.Dot(nn)-d
		// It's an intersection if neither point lies in-plane,
		// and the edge crosses the plane (should handle in-plane
		// intersections separately but don't yet).
		if (pa < -lengthEps || pa > lengthEps) &&
			(pb < -lengthEps || pb > lengthEps) &&
			pa*pb < 0 {
			// The edge crosses the plane of the triangle; now see if
			// it crosses inside the triangle.
			if tr.containsPointProjdWithin(b.Minus(a), a) && tr.edgeCrossesWithin(nn, d, a, b) {
				if coplanarIsInter {
					info.IntersectsMesh = true
				} else {
					p := geom.AtIntersectionOfPlaneAndLine(nn, d, a, b)
					ta, tb, tc := tr.A, tr.B, tr.C
					// An intersection on an edge of the triangle happens
					// when our edge is from a triangle coplanar with
					// another triangle in the mesh: the edge is not
					// tested against the triangles whose plane holds
					// it, but it is against the coplanar triangle's
					// neighbours, which it meets on their edges. That
					// is no intersection.
					onEdge := p.DistanceToLine(ta, tb.Minus(ta)) < lengthEps ||
						p.DistanceToLine(tb, tc.Minus(tb)) < lengthEps ||
						p.DistanceToLine(tc, ta.Minus(tc)) < lengthEps
					if !onEdge {
						info.IntersectsMesh = true
					}
				}
			}
		}
	}
}

func vertexIndex(tr *STriangle, p geom.Vector) int {
	if p.Equals(tr.A) {
		return 0
	}
	if p.Equals(tr.B) {
		return 1
	}
	return 2
}

func (tr *STriangle) vertex(i int) geom.Vector {
	switch i {
	case 0:
		return tr.A
	case 1:
		return tr.B
	}
	return tr.C
}

func (tr *STriangle) vertexNormal(i int) geom.Vector {
	switch i {
	case 0:
		return tr.NA
	case 1:
		return tr.NB
	}
	return tr.NC
}

type triPair struct{ a, b *STriangle }

// checkAndAddTrianglePair reports whether the pair (a, b), in either
// order, was seen already, and records it.
func checkAndAddTrianglePair(pairs map[triPair]bool, a, b *STriangle) bool {
	if pairs[triPair{a, b}] || pairs[triPair{b, a}] {
		return true
	}
	pairs[triPair{a, b}] = true
	return false
}

// MakeCertainEdgesInto picks certain classes of edges out from the
// mesh: naked edges (with no anti-parallel mate) and self-intersecting
// edges, or turning, emphasized or sharp edges. inter and leaky, when
// not nil, report whether any edge was self-intersecting or naked.
func (n *SKdNode) MakeCertainEdgesInto(sel *SEdgeList, how EdgeKind, coplanarIsInter bool,
	inter, leaky *bool, auxA int) {
	if inter != nil {
		*inter = false
	}
	if leaky != nil {
		*leaky = false
	}

	var tris []*STriangle
	n.ClearTags()
	n.ListTrianglesInto(&tris)

	if how == EdgeNakedOrSelfInter || how == EdgeSelfInter {
		n.badEdgesInto(sel, tris, how, coplanarIsInter, inter, leaky, auxA)
		return
	}
	edgeTris := map[triPair]bool{}
	cnt := 1234
	for _, tr := range tris {
		for j := range 3 {
			a := tr.vertex(j)
			b := tr.vertex((j + 1) % 3)

			var info EdgeOnInfo
			n.FindEdgeOn(a, b, cnt, coplanarIsInter, &info)

			switch how {
			case EdgeTurning:
				if tr.Normal().Z < lengthEps && info.Count == 1 && info.FrontFacing {
					if checkAndAddTrianglePair(edgeTris, tr, info.Tr) {
						break
					}
					// This triangle is back-facing (or on edge), and
					// this edge has exactly one mate, and that mate is
					// front-facing. So this is a turning edge.
					sel.AddEdge(a, b, auxA, 0, 0)
				}

			case EdgeEmphasized:
				if info.Count == 1 && tr.Meta.Face != info.Tr.Meta.Face {
					if checkAndAddTrianglePair(edgeTris, tr, info.Tr) {
						break
					}
					// The two triangles that join at this edge come from
					// different faces; either really different faces,
					// or one is from a face and the other is zero (i.e.,
					// not from a face).
					sel.AddEdge(a, b, auxA, 0, 0)
				}

			case EdgeSharp:
				if info.Count == 1 && isSharp(tr, j, &info) {
					if checkAndAddTrianglePair(edgeTris, tr, info.Tr) {
						break
					}
					// The two triangles that join at this edge meet at a sharp
					// angle. This implies they come from different faces.
					sel.AddEdge(a, b, auxA, 0, 0)
				}
			}

			cnt++
		}
	}
}

// badEdgesChunk is how many triangles one iteration of badEdgesInto
// looks at.
const badEdgesChunk = 512

// badEdgesInto is MakeCertainEdgesInto for the naked and the
// self-intersecting edges (how), of the triangles tris listed from n.
// Each edge's search of the tree is alone (findEdgeOnce), reading the
// tree only, so the triangles are looked at in chunks at once and the
// edges found added in their order: the list is the one a loop over
// them makes. On a solid of a hundred thousand triangles this was a
// second of the check that a fillet's result is closed. The tags are
// left numbering the triangles, not as FindEdgeOn leaves them: what
// reads them clears them first.
func (n *SKdNode) badEdgesInto(sel *SEdgeList, tris []*STriangle, how EdgeKind, coplanarIsInter bool,
	inter, leaky *bool, auxA int) {
	for i, tr := range tris {
		tr.Tag = i + 1
	}
	type found struct {
		edges        [][2]geom.Vector
		inter, leaky bool
	}
	chunks := make([]found, (len(tris)+badEdgesChunk-1)/badEdgesChunk)
	seen := sync.Pool{New: func() any { s := make([]int32, len(tris)); return &s }}
	par.For(len(chunks), func(c int) {
		f := &chunks[c]
		sp := seen.Get().(*[]int32)
		defer seen.Put(sp)
		lo := c * badEdgesChunk
		for i, tr := range tris[lo:min(len(tris), lo+badEdgesChunk)] {
			for j := range 3 {
				a := tr.vertex(j)
				b := tr.vertex((j + 1) % 3)
				// Each search is numbered apart from every other, so that
				// what one marked seen is no other's.
				q := int32(2 * (3*(lo+i) + j))
				var info EdgeOnInfo
				n.findEdgeOnce(a, b, coplanarIsInter, &info, *sp, q+1)
				if how == EdgeNakedOrSelfInter && info.Count != 1 {
					// There should be one anti-parallel edge, but there
					// may be several parallel coincident ones.
					var parallelInfo EdgeOnInfo
					n.findEdgeOnce(b, a, coplanarIsInter, &parallelInfo, *sp, q+2)
					if info.Count != parallelInfo.Count {
						f.edges = append(f.edges, [2]geom.Vector{a, b})
						f.leaky = true
					}
				}
				if info.IntersectsMesh {
					f.edges = append(f.edges, [2]geom.Vector{a, b})
					f.inter = true
				}
			}
		}
	})
	for _, f := range chunks {
		for _, e := range f.edges {
			sel.AddEdge(e[0], e[1], auxA, 0, 0)
		}
		if inter != nil && f.inter {
			*inter = true
		}
		if leaky != nil && f.leaky {
			*leaky = true
		}
	}
}

// findEdgeOnce is FindEdgeOn for a tree whose triangles' tags number
// them from 1 (badEdgesInto), the triangles this search q has seen
// marked in seen, not in their tags: searches may run at once.
func (n *SKdNode) findEdgeOnce(a, b geom.Vector, coplanarIsInter bool, info *EdgeOnInfo, seen []int32, q int32) {
	if n.Gt != nil && n.Lt != nil {
		ac, bc := a.Element(n.Which), b.Element(n.Which)
		if ac < n.C+kdTreeEps || bc < n.C+kdTreeEps {
			n.Lt.findEdgeOnce(a, b, coplanarIsInter, info, seen, q)
		}
		if ac > n.C-kdTreeEps || bc > n.C-kdTreeEps {
			n.Gt.findEdgeOnce(a, b, coplanarIsInter, info, seen, q)
		}
		return
	}
	for _, tr := range n.Tris {
		if seen[tr.Tag-1] == q {
			continue
		}
		tr.edgeOn(a, b, coplanarIsInter, info)
		seen[tr.Tag-1] = q
	}
}

// isSharp reports whether the vertex normals of tr's edge j differ from
// those of its mate info.Tr.
func isSharp(tr *STriangle, j int, info *EdgeOnInfo) bool {
	na0 := tr.vertexNormal(j).WithMagnitude(1.0)
	nb0 := tr.vertexNormal((j + 1) % 3).WithMagnitude(1.0)
	na1 := info.Tr.vertexNormal(info.Ai).WithMagnitude(1.0)
	nb1 := info.Tr.vertexNormal(info.Bi).WithMagnitude(1.0)
	return !((na0.Equals(na1) && nb0.Equals(nb1)) ||
		(na0.Equals(nb1) && nb0.Equals(na1)))
}
