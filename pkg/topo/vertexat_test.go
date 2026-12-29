package topo

import (
	"math/rand/v2"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// vertexAt looks only at the cells a vertex within LengthEps of a point
// can be in: with points a fraction of LengthEps to either side of the
// cells' borders, on both sides of zero and far from it, it finds the
// vertices a search of all of them does.
func TestVertexAtFindsAcrossCells(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(1, 2))
	const cell = 4 * vertexEps
	at := func() float64 {
		far := []float64{0, 12.5, -999}[rnd.IntN(3)]
		return far + float64(rnd.IntN(3)-1)*cell + (rnd.Float64()*2.4-1.2)*vertexEps
	}
	var top Topology
	index := map[vertexKey][]int{}
	found, crossed := 0, 0
	for range 12000 {
		p := geom.Vector{X: at(), Y: at(), Z: at()}
		near := map[int]bool{}
		for v := range top.Vertices {
			if top.Vertices[v].P.EqualsTol(p, vertexEps) {
				near[v] = true
			}
		}
		had := len(top.Vertices)
		v := top.vertexAt(p, index)
		if len(near) == 0 {
			if v != had {
				t.Fatalf("%v: found vertex %d at %v, further than LengthEps", p, v, top.Vertices[v].P)
			}
			continue
		}
		if !near[v] {
			t.Fatalf("%v: got vertex %d, want one of %v", p, v, near)
		}
		found++
		q := func(x float64) int64 { return int64(x / cell) }
		if o := top.Vertices[v].P; q(o.X) != q(p.X) || q(o.Y) != q(p.Y) || q(o.Z) != q(p.Z) {
			crossed++
		}
	}
	if found < 1000 || crossed < 500 {
		t.Errorf("%d points found a vertex, %d of them in another cell: too few to tell", found, crossed)
	}
}
