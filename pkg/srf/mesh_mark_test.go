package srf

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// A mesh has a mark from when it is finished until it is changed, and no
// two finished meshes the same one.
func TestMeshMark(t *testing.T) {
	t.Parallel()
	tri := STriangle{B: geom.Vector{X: 1}, C: geom.Vector{Y: 1}}
	for name, change := range map[string]func(m *SMesh){
		"emptied and filled": func(m *SMesh) { m.Clear(); m.AddTriangle(tri); m.AddTriangle(tri) },
		"added to":           func(m *SMesh) { m.AddTriangle(tri) },
		"sorted":             func(m *SMesh) { m.PrecomputeTransparency() },
		"cleaned":            func(m *SMesh) { m.RemoveDegenerateTriangles() },
	} {
		var m SMesh
		m.AddTriangle(tri)
		m.AddTriangle(tri)
		if m.Mark() != nil {
			t.Fatal("a mesh not finished has a mark")
		}
		m.Finish()
		first := m.Mark()
		if first == nil || m.Mark() != first {
			t.Fatal("a finished mesh doesn't keep its mark")
		}
		change(&m)
		if m.Mark() != nil {
			t.Errorf("%s, the mesh still has its mark", name)
		}
		m.Finish()
		if m.Mark() == nil || m.Mark() == first {
			t.Errorf("%s and finished, the mesh has no mark of its own", name)
		}
	}
}
