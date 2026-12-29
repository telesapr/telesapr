package srf

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// brokenSheet is a bumpy sheet of n by n squares, two triangles each, with
// some triangles left out, some turned over and some doubled, and a few
// standing across it: edges with a mate, with none, with several, and
// edges that cross other triangles.
func brokenSheet(n int) *SMesh {
	rnd := rand.New(rand.NewPCG(3, 4))
	z := make([]float64, (n+1)*(n+1))
	for i := range z {
		z[i] = rnd.Float64() * 0.3
	}
	at := func(i, j int) geom.Vector {
		return geom.Vector{X: float64(i), Y: float64(j), Z: z[i*(n+1)+j]}
	}
	m := &SMesh{}
	add := func(a, b, c geom.Vector) {
		tr := STriangleFrom(STriMeta{}, a, b, c)
		switch rnd.IntN(40) {
		case 0:
		case 1:
			m.Triangles = append(m.Triangles, STriangleFrom(STriMeta{}, a, c, b))
		case 2:
			m.Triangles = append(m.Triangles, tr, tr)
		case 3:
			up := geom.Vector{Z: 1}
			mid := a.Plus(b).Plus(c).ScaledBy(1.0 / 3)
			m.Triangles = append(m.Triangles, tr, STriangleFrom(STriMeta{}, mid.Minus(up), mid.Plus(up), mid.Plus(geom.Vector{X: 0.01, Z: 1})))
		default:
			m.Triangles = append(m.Triangles, tr)
		}
	}
	for i := range n {
		for j := range n {
			add(at(i, j), at(i+1, j), at(i+1, j+1))
			add(at(i, j), at(i+1, j+1), at(i, j+1))
		}
	}
	return m
}

// An edgeFinder's searches, at once, find what FindEdgeOn finds with one
// search after another: the same edges without a mate, in the same order,
// and the same of several meshes unsound.
func TestEdgeFinderSameAsInOrder(t *testing.T) {
	t.Parallel()
	m := brokenSheet(40)
	kd := SKdNodeFrom(m)
	cnt := 0
	find := func(a, b geom.Vector, coplanar bool) (info EdgeOnInfo) {
		cnt++
		kd.FindEdgeOn(a, b, cnt, coplanar, &info)
		return info
	}
	// One mate is enough, whatever else runs along the edge.
	alone := func(a, b geom.Vector, coplanar bool) bool {
		n := find(a, b, coplanar).Count
		return n != 1 && n != find(b, a, coplanar).Count
	}
	// Meshes of a few triangles each, so that some are sound.
	const each = 7
	var ms []SMesh
	for lo := 0; lo < len(m.Triangles); lo += each {
		ms = append(ms, SMesh{Triangles: m.Triangles[lo:min(len(m.Triangles), lo+each)]})
	}
	// And one of more than a chunk, whose only bad edges may be anywhere.
	ms = append(ms, SMesh{Triangles: m.Triangles[:3*edgeChunk+5]}, SMesh{})
	var open [][2]geom.Vector
	for i := range m.Triangles {
		for j := range 3 {
			a, b := m.Triangles[i].vertex(j), m.Triangles[i].vertex((j+1)%3)
			if alone(a, b, false) {
				open = append(open, [2]geom.Vector{a, b})
			}
		}
	}
	unsound := make([]bool, len(ms))
	crossing := 0
	for k := range ms {
		for i := range ms[k].Triangles {
			for j := range 3 {
				a, b := ms[k].Triangles[i].vertex(j), ms[k].Triangles[i].vertex((j+1)%3)
				info := find(a, b, true)
				if info.IntersectsMesh {
					crossing++
				}
				if info.IntersectsMesh || alone(a, b, true) {
					unsound[k] = true
				}
			}
		}
	}
	if len(open) < 100 || crossing < 20 || !slices.Contains(unsound[:len(ms)-1], false) {
		t.Fatalf("the sheet has %d open edges and %d crossing, sound pieces %v: too few to tell",
			len(open), crossing, slices.Contains(unsound[:len(ms)-1], false))
	}

	f := newEdgeFinder(kd)
	if got := f.unmated(m.Triangles); !slices.Equal(got, open) {
		t.Errorf("%d edges without a mate, want %d, or in another order", len(got), len(open))
	}
	all := func(int) bool { return true }
	if got := f.unsound(nil, ms, all); !slices.Equal(got, unsound) {
		t.Errorf("unsound: %v, want %v", got, unsound)
	}
	// Only those asked for are looked at.
	odd := func(i int) bool { return i%2 == 1 }
	for i, bad := range f.unsound(nil, ms, odd) {
		if want := odd(i) && unsound[i]; bad != want {
			t.Errorf("mesh %d, asked %v: unsound %v, want %v", i, odd(i), bad, want)
		}
	}
	// A paced shell's pace is called, between the chunks.
	paced := 0
	s := &SShell{}
	s.PaceBy(func() { paced++ })
	if got := f.unsound(s, ms, all); !slices.Equal(got, unsound) || paced == 0 {
		t.Errorf("paced %d times, unsound %v, want %v", paced, got, unsound)
	}
}
