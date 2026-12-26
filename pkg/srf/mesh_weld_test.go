package srf

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestMeshBooleanOfOpenMeshMadeOnce: a Boolean that comes out open is made
// again to close it, but not where an operand was open already. Trying at
// every Boolean on such a mesh, which no try can close, made one of a
// hundred of them take six times as long.
func TestMeshBooleanOfOpenMeshMadeOnce(t *testing.T) {
	t.Parallel()
	whole := boxMesh(geom.Vector{}, geom.Vector{X: 2, Y: 2, Z: 2})
	open := &SMesh{Triangles: slices.Clone(whole.Triangles[1:])}
	tool := boxMesh(geom.Vector{X: 1, Y: 1, Z: 1}, geom.Vector{X: 3, Y: 3, Z: 3})
	for _, tc := range []struct {
		name  string
		of    *SMesh
		spoil bool // the Boolean loses a triangle
		made  int
		shut  bool
	}{
		{"closed", whole, false, 1, true},
		{"closed, a triangle lost", whole, true, 2, false},
		{"open", open, false, 1, false},
	} {
		made := 0
		var out SMesh
		out.MakeVertexToVertexOf(func(m *SMesh) {
			made++
			m.MakeFromUnionOf(tc.of, tool)
			if tc.spoil {
				m.Triangles = m.Triangles[1:]
			}
		}, tc.of, tool)
		if made != tc.made || out.closed() != tc.shut {
			t.Errorf("%s: made %d times, closed %v; want %d, %v", tc.name, made, out.closed(), tc.made, tc.shut)
		}
	}
}

// TestMeshClosedAsSearched: closed says what the search of the whole mesh
// for edges with no mate says, of meshes whose corners differ by rounding,
// less than LengthEps or a little more, and of ones with a triangle missing
// or there twice.
func TestMeshClosedAsSearched(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(1, 2))
	was := map[bool]int{}
	for i := range 400 {
		m := boxMesh(geom.Vector{}, geom.Vector{X: 2, Y: 2, Z: 2})
		m.MakeFromCopyOf(boxMesh(geom.Vector{X: 2}, geom.Vector{X: 3, Y: 2, Z: 2}))
		by := []float64{0, 0.2, 0.4, 0.8}[i%4] * lengthEps
		off := func(p geom.Vector) geom.Vector {
			return p.Plus(geom.Vector{X: by * (rnd.Float64() - 0.5), Y: by * (rnd.Float64() - 0.5), Z: by * (rnd.Float64() - 0.5)})
		}
		for k := range m.Triangles {
			tr := &m.Triangles[k]
			tr.A, tr.B, tr.C = off(tr.A), off(tr.B), off(tr.C)
		}
		switch i / 4 % 4 {
		case 1:
			m.Triangles = slices.Delete(m.Triangles, 5, 6)
		case 2:
			m.Triangles = append(m.Triangles, m.Triangles[7])
		}
		var leaky bool
		SKdNodeFrom(m).MakeCertainEdgesInto(&SEdgeList{}, EdgeNakedOrSelfInter, true, nil, &leaky, 0)
		if m.closed() == leaky {
			t.Errorf("mesh %d, corners off by %g: closed %v, the search finds it open %v", i, by, m.closed(), leaky)
		}
		was[leaky]++
	}
	if was[true] < 50 || was[false] < 50 {
		t.Errorf("open %d and closed %d of the meshes: too few of one", was[true], was[false])
	}
}
