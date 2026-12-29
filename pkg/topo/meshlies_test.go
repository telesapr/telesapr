package topo_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// prismMesh is the mesh of the prism of a convex outline, counter-clockwise
// from above, from z0 to z1.
func prismMesh(z0, z1 float64, pts ...geom.Vector) srf.SMesh {
	var m srf.SMesh
	low := func(p geom.Vector) geom.Vector { return v(p.X, p.Y, z0) }
	high := func(p geom.Vector) geom.Vector { return v(p.X, p.Y, z1) }
	add := func(a, b, c geom.Vector) { m.Triangles = append(m.Triangles, srf.STriangle{A: a, B: b, C: c}) }
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		add(low(p), low(q), high(q))
		add(low(p), high(q), high(p))
		if i > 0 && i < len(pts)-1 {
			add(low(pts[0]), low(q), low(p))
			add(high(pts[0]), high(p), high(q))
		}
	}
	return m
}

// TestMeshLies: a wedge with its edge on the side of a block touches it
// along that edge; standing clear of the block, or on it face to face as
// an assembly's part, it does not.
func TestMeshLies(t *testing.T) {
	t.Parallel()
	block := []geom.Vector{v(0, 0, 0), v(40, 0, 0), v(40, 30, 0), v(0, 30, 0)}
	wedge := func(gap float64) srf.SMesh {
		return prismMesh(2, 7, v(17, -gap, 0), v(12, -5, 0), v(22, -5, 0))
	}
	both := func(b srf.SMesh) *srf.SMesh {
		m := prismMesh(0, 10, block...)
		m.Triangles = append(m.Triangles, b.Triangles...)
		return &m
	}
	lines := topo.MeshLies(both(wedge(0)), false)
	if len(lines) != 1 {
		t.Fatalf("%d lines, want 1: %v", len(lines), lines)
	}
	a, b := lines[0][0], lines[0][len(lines[0])-1]
	if a.Z > b.Z {
		a, b = b, a
	}
	if !a.Equals(v(17, 0, 2)) || !b.Equals(v(17, 0, 7)) {
		t.Errorf("from %v to %v, want from (17, 0, 2) to (17, 0, 7)", a, b)
	}
	// An edge leaving the side at half a thousandth of a radian is on it for the
	// first few thousandths of a millimetre, and only there.
	lean := wedge(0)
	for i := range lean.Triangles {
		tr := &lean.Triangles[i]
		for _, p := range []*geom.Vector{&tr.A, &tr.B, &tr.C} {
			p.Y -= 5e-4 * (p.Z - 2)
		}
	}
	for name, c := range map[string]struct {
		m         *srf.SMesh
		assembled bool
	}{
		"leaning away from it":    {both(lean), false},
		"clear of it":             {both(wedge(1e-4)), false},
		"a part of an assembly":   {both(wedge(0)), true},
		"standing on it, a part":  {both(prismMesh(10, 15, v(5, 5, 0), v(15, 5, 0), v(15, 15, 0), v(5, 15, 0))), true},
		"a block of its own":      {both(srf.SMesh{}), false},
		"a tip of 0.02 mm":        {both(prismMesh(2, 2.02, v(17, 0, 0), v(12, -5, 0), v(22, -5, 0))), false},
		"across it, not along it": {both(prismMesh(-5, -1, block...)), false},
	} {
		if lines := topo.MeshLies(c.m, c.assembled); len(lines) != 0 {
			t.Errorf("%s: %v", name, lines)
		}
	}
}

// TestRoundTouches: a rounded block's corners run smoothly into its sides,
// and touch nothing; a hole that reaches a side touches it down its whole
// depth.
func TestRoundTouches(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.01, 50)
	if lines := build(t, roundedBox(20, 10, 3, 10, tol)).RoundTouches(); len(lines) != 0 {
		t.Errorf("a rounded box: %v", lines)
	}
	if lines := build(t, plateWithHole(19.9, 10, tol)).RoundTouches(); len(lines) != 0 {
		t.Errorf("a hole 0.1 from the sides: %v", lines)
	}
	lines := build(t, plateWithHole(20, 10, tol)).RoundTouches()
	if len(lines) != 4 {
		t.Fatalf("a hole to all four sides: %d lines, want 4: %v", len(lines), lines)
	}
	for _, l := range lines {
		a, b := l[0], l[len(l)-1]
		if math.Abs(math.Abs(a.Z-b.Z)-10) > 1e-6 || math.Abs(math.Hypot(a.X, a.Y)-20) > 1e-6 {
			t.Errorf("from %v to %v, want the hole's depth on a side", a, b)
		}
	}
}
