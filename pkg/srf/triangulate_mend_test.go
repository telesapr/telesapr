package srf

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// Two faces holding one triangle, either way round and its points a
// little apart in the last digits, lie on each other; two that share
// only an edge, even run the same way as at a knife edge, do not.
func TestStackedFaces(t *testing.T) {
	t.Parallel()
	a, b := geom.Vector{X: 44, Y: 4, Z: 13}, geom.Vector{X: 44.0148, Y: 4, Z: 12.9999}
	c, d := geom.Vector{X: 44.0074, Y: 4, Z: 12.99997}, geom.Vector{X: 44, Y: 5, Z: 13}
	tri := func(p, q, r geom.Vector) SMesh {
		return SMesh{Triangles: []STriangle{STriangleFrom(STriMeta{}, p, q, r)}}
	}
	nudged := a.Plus(geom.Vector{Y: 1e-11})
	if got := stackedFaces([]SMesh{tri(a, b, c), tri(nudged, c, b), tri(c, d, b)}); !got[0] || !got[1] || got[2] {
		t.Errorf("one triangle: %v, want the first two", got)
	}
	if got := stackedFaces([]SMesh{tri(a, b, c), tri(b, a, d), tri(a, b, geom.Vector{X: 44, Y: 3, Z: 14})}); got[0] || got[1] || got[2] {
		t.Errorf("an edge: %v, want none", got)
	}
}

// An edge of another surface through a face pierces it, as does one
// crossing its plane just past its side, within the LengthEps a crossing
// is allowed; one far from the face or beside it does not, and an empty
// face is pierced by nothing.
func TestMeshCheckPierced(t *testing.T) {
	t.Parallel()
	tri := func(p, q, r geom.Vector) STriangle { return STriangleFrom(STriMeta{}, p, q, r) }
	face := SMesh{Triangles: []STriangle{tri(geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10})}}
	// through is a sliver standing across the face's plane at (x, 1),
	// its edge from z = -1 to z = 1.
	through := func(x float64) STriangle {
		return tri(geom.Vector{X: x, Y: 1, Z: -1}, geom.Vector{X: x, Y: 1, Z: 1}, geom.Vector{X: x, Y: 2, Z: 1})
	}
	far := tri(geom.Vector{X: 100, Z: -1}, geom.Vector{X: 100, Z: 1}, geom.Vector{X: 101, Z: 1})
	for _, c := range []struct {
		name  string
		other []STriangle
		want  bool
	}{
		{"through", []STriangle{far, through(3)}, true},
		{"just past the side", []STriangle{through(-0.5 * lengthEps)}, true},
		{"beside", []STriangle{through(-1)}, false},
		{"far", []STriangle{far}, false},
	} {
		ms := []SMesh{face, {Triangles: c.other}}
		if got := newMeshCheck(ms, nil).pierced(ms, 0); got != c.want {
			t.Errorf("%s: pierced %v, want %v", c.name, got, c.want)
		}
	}
	ms := []SMesh{{}, {Triangles: []STriangle{through(3)}}}
	if newMeshCheck(ms, nil).pierced(ms, 0) {
		t.Error("an empty face is pierced")
	}
}
