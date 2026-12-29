package srf

import (
	"sync"
	"sync/atomic"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// edgeFinder searches a mesh's k-d tree for the mates of edges, and what
// they cross, on several goroutines at once: what FindEdgeOn marks in the
// triangles, that it has seen them, each edgeSearch marks in a list of its
// own (findEdgeOnce).
type edgeFinder struct {
	kd *SKdNode
	// searches are those not in use.
	searches sync.Pool
}

// newEdgeFinder is a finder over the tree, whose triangles' tags it takes.
func newEdgeFinder(kd *SKdNode) *edgeFinder {
	var tris []*STriangle
	kd.ClearTags()
	kd.ListTrianglesInto(&tris)
	for i, tr := range tris {
		tr.Tag = i + 1
	}
	return &edgeFinder{kd: kd, searches: sync.Pool{New: func() any {
		return &edgeSearch{kd: kd, seen: make([]int32, len(tris))}
	}}}
}

// edgeSearch is one goroutine's searches of an edgeFinder, one after
// another.
type edgeSearch struct {
	kd   *SKdNode
	seen []int32
	// q numbers the searches made.
	q int32
}

// find is FindEdgeOn.
func (e *edgeSearch) find(a, b geom.Vector, coplanarIsInter bool) (info EdgeOnInfo) {
	e.q++
	e.kd.findEdgeOnce(a, b, coplanarIsInter, &info, e.seen, e.q)
	return info
}

// open tells whether the edge a -> b, about which info was found, has no
// mate: coincident edges run both ways in equal numbers.
func (e *edgeSearch) open(a, b geom.Vector, coplanarIsInter bool, info *EdgeOnInfo) bool {
	return info.Count != 1 && info.Count != e.find(b, a, coplanarIsInter).Count
}

// edgeChunk is how many triangles' edges one iteration of a loop looks at.
const edgeChunk = 128

// chunksOf is how many chunks n triangles are.
func chunksOf(n int) int { return (n + edgeChunk - 1) / edgeChunk }

// eachChunk calls fn at once for each chunk of tris, with its number and
// a search to use.
func (f *edgeFinder) eachChunk(tris []STriangle, fn func(c int, tris []STriangle, e *edgeSearch)) {
	par.For(chunksOf(len(tris)), func(c int) {
		e := f.searches.Get().(*edgeSearch)
		defer f.searches.Put(e)
		fn(c, tris[c*edgeChunk:min(len(tris), (c+1)*edgeChunk)], e)
	})
}

// unmated are the edges of tris that have no mate in the tree, in their
// order.
func (f *edgeFinder) unmated(tris []STriangle) [][2]geom.Vector {
	chunks := make([][][2]geom.Vector, chunksOf(len(tris)))
	f.eachChunk(tris, func(c int, tris []STriangle, e *edgeSearch) {
		for i := range tris {
			for j := range 3 {
				a, b := tris[i].vertex(j), tris[i].vertex((j+1)%3)
				if info := e.find(a, b, false); e.open(a, b, false, &info) {
					chunks[c] = append(chunks[c], [2]geom.Vector{a, b})
				}
			}
		}
	})
	var out [][2]geom.Vector
	for _, c := range chunks {
		out = append(out, c...)
	}
	return out
}

// unsound tells of each of ms asked for whether an edge of its triangles
// crosses the tree's mesh, or has no mate in it. It is stopped and paced
// as a Boolean into of is (loop); of may be nil.
func (f *edgeFinder) unsound(of *SShell, ms []SMesh, asked func(i int) bool) []bool {
	type chunk struct{ mesh, from int }
	var chunks []chunk
	for i := range ms {
		if asked(i) {
			for c := range chunksOf(len(ms[i].Triangles)) {
				chunks = append(chunks, chunk{i, c * edgeChunk})
			}
		}
	}
	// Which chunk finds a mesh unsound first differs from run to run, not
	// whether one does.
	bad := make([]atomic.Bool, len(ms))
	if of == nil {
		of = &SShell{}
	}
	loop(true, of, len(chunks), func(k int) {
		c := chunks[k]
		if bad[c.mesh].Load() {
			return
		}
		e := f.searches.Get().(*edgeSearch)
		defer f.searches.Put(e)
		tris := ms[c.mesh].Triangles
		for i := range tris[c.from:min(len(tris), c.from+edgeChunk)] {
			tr := &tris[c.from+i]
			for j := range 3 {
				a, b := tr.vertex(j), tr.vertex((j+1)%3)
				if info := e.find(a, b, true); info.IntersectsMesh || e.open(a, b, true, &info) {
					bad[c.mesh].Store(true)
					return
				}
			}
		}
	})
	out := make([]bool, len(ms))
	for i := range bad {
		out[i] = bad[i].Load()
	}
	return out
}
