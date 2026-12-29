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

// So have outlines.
func TestOutlineMark(t *testing.T) {
	t.Parallel()
	add := func(l *SOutlineList) {
		l.AddEdge(geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1}, geom.Vector{Z: 1}, 1)
	}
	for name, change := range map[string]func(l *SOutlineList){
		"emptied and filled": func(l *SOutlineList) { l.Clear(); add(l) },
		"added to":           add,
		"copied into":        func(l *SOutlineList) { l.MakeFromCopyOf(&SOutlineList{Outlines: l.Outlines}) },
	} {
		var l SOutlineList
		add(&l)
		if l.Mark() != nil {
			t.Fatal("outlines not finished have a mark")
		}
		l.Finish()
		first := l.Mark()
		if first == nil || l.Mark() != first {
			t.Fatal("finished outlines don't keep their mark")
		}
		change(&l)
		if l.Mark() != nil {
			t.Errorf("%s, the outlines still have their mark", name)
		}
		l.Finish()
		if l.Mark() == nil || l.Mark() == first {
			t.Errorf("%s and finished, the outlines have no mark of their own", name)
		}
	}
}
