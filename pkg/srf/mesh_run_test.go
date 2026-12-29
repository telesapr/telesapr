package srf

import (
	"slices"
	"sync"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// partMesh is n triangles told apart by their face, from first on, the
// second of them with no area.
func partMesh(first, n int) *SMesh {
	m := &SMesh{}
	for i := range n {
		x := float64(first + i)
		c := geom.Vector{X: x, Y: 1}
		if i == 1 {
			c = geom.Vector{X: x}
		}
		t := STriangleFrom(STriMeta{Face: FaceID(first + i)}, geom.Vector{X: x}, geom.Vector{X: x + 1}, c)
		t.Tag = 7
		m.Triangles = append(m.Triangles, t)
	}
	return m
}

// joined is the assembly of parts with nothing shared.
func joined(parts ...*SMesh) []STriangle {
	var m SMesh
	for _, p := range parts {
		m.MakeFromCopyOf(p)
	}
	m.RemoveDegenerateTriangles()
	return m.Triangles
}

// The meshes of an assembly's groups are the parts' one after another, and
// share them: each takes the memory of its own part.
func TestAssemblyOntoShares(t *testing.T) {
	t.Parallel()
	var parts []*SMesh
	soFar := make([]SMesh, 41)
	for i := 1; i < len(soFar); i++ {
		p := partMesh(100*i, 5)
		if i == 7 {
			p = &SMesh{}
		}
		p.Stray = MeshStray{Far: float64(i % 9)}
		parts = append(parts, p)
		soFar[i].MakeFromAssemblyOnto(&soFar[i-1], p)
	}
	arrays := map[*STriangle]bool{}
	for i := 1; i < len(soFar); i++ {
		m := &soFar[i]
		if !slices.Equal(m.Triangles, joined(parts[:i]...)) {
			t.Fatalf("the mesh after %d parts isn't theirs", i)
		}
		if want := float64(min(i, 8)); m.Stray.Far != want {
			t.Errorf("after %d parts the mesh strays %g, want %g", i, m.Stray.Far, want)
		}
		if want := len(joined(parts[i-1])); m.OwnTriangles() != want {
			t.Errorf("after %d parts %d triangles are the mesh's own, want %d", i, m.OwnTriangles(), want)
		}
		arrays[&m.Triangles[0]] = true
	}
	if len(arrays) > 7 {
		t.Errorf("%d arrays hold 40 meshes", len(arrays))
	}
}

// A part made again goes onto the solid before it while the meshes made of
// the part as it was stay as they were, as an undo needs them.
func TestAssemblyOntoAgain(t *testing.T) {
	t.Parallel()
	a, b, c, b2 := partMesh(1, 4), partMesh(10, 4), partMesh(20, 4), partMesh(30, 3)
	var none, ma, mab, mabc, mab2, mab2c SMesh
	ma.MakeFromAssemblyOnto(&none, a)
	mab.MakeFromAssemblyOnto(&ma, b)
	mabc.MakeFromAssemblyOnto(&mab, c)
	mab2.MakeFromAssemblyOnto(&ma, b2)
	mab2c.MakeFromAssemblyOnto(&mab2, c)
	check := func(when string) {
		t.Helper()
		for _, x := range []struct {
			m    *SMesh
			want []STriangle
		}{
			{&ma, joined(a)}, {&mab, joined(a, b)}, {&mabc, joined(a, b, c)},
			{&mab2, joined(a, b2)}, {&mab2c, joined(a, b2, c)},
		} {
			if !slices.Equal(x.m.Triangles, x.want) {
				t.Errorf("%s: a mesh of %d triangles isn't its parts'", when, len(x.m.Triangles))
			}
		}
	}
	check("made again")

	// Whatever is done to a copy, or to a mesh cleared and filled again,
	// is done in an array of its own.
	cp := mab.ExactCopy()
	if &cp.Triangles[0] != &mab.Triangles[0] {
		t.Error("an exact copy shares nothing")
	}
	cp.AddTriangle(c.Triangles[0])
	cp.PrecomputeTransparency()
	cp.RemoveDegenerateTriangles()
	cp.Triangles[0].Tag = 9
	check("a copy added to")
	cp = mab.ExactCopy()
	cp.Triangles = cp.Triangles[:1]
	cp.PrecomputeTransparency()
	cp.Triangles[0].Tag = 9
	check("a copy cut short")
	cp = mabc.ExactCopy()
	cp.Clear()
	cp.MakeFromCopyOf(b2)
	check("a copy cleared and filled")

	// One added to is no longer the start of the run it was of.
	cp = ma.ExactCopy()
	cp.AddTriangle(c.Triangles[0])
	var on SMesh
	on.MakeFromAssemblyOnto(&cp, b)
	if want := joined(a, &SMesh{Triangles: c.Triangles[:1]}, b); !slices.Equal(on.Triangles, want) {
		t.Error("a part put onto a mesh added to isn't after what was added")
	}
	check("a part put onto a copy added to")
}

// The solid so far may be gone on from in several goroutines at once, as
// the interface's and a job's, and read meanwhile.
func TestAssemblyOntoAtOnce(t *testing.T) {
	t.Parallel()
	a := partMesh(1, 50)
	var none, ma SMesh
	ma.MakeFromAssemblyOnto(&none, a)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			from, parts := ma.ExactCopy(), []*SMesh{a}
			for i := range 20 {
				p := partMesh(1000*(g+1)+10*i, 6)
				parts = append(parts, p)
				var next SMesh
				next.MakeFromAssemblyOnto(&from, p)
				from = next
				if !slices.Equal(from.Triangles, joined(parts...)) {
					t.Errorf("goroutine %d: the mesh after %d parts isn't theirs", g, i+1)
					return
				}
			}
		})
	}
	wg.Wait()
}

// A mesh passed on is as it was, its degenerate triangles too, which can be
// the mates of others' sides, and shared from the second time on; a part
// assembled onto it leaves them out, as onto any mesh.
func TestPassingKeepsAll(t *testing.T) {
	t.Parallel()
	a, b := partMesh(1, 4), partMesh(10, 4)
	a.Stray = MeshStray{Far: 2}
	var once, twice, on, passed SMesh
	once.MakeFromPassing(a)
	twice.MakeFromPassing(&once)
	for i, m := range []*SMesh{&once, &twice} {
		if !slices.Equal(m.Triangles, a.Triangles) || m.Stray.Far != 2 {
			t.Errorf("passed on %d times, the mesh isn't as it was", i+1)
		}
	}
	if &once.Triangles[0] == &a.Triangles[0] || &twice.Triangles[0] != &once.Triangles[0] {
		t.Error("a mesh that shares nothing is shared, or one that shares isn't")
	}
	if once.OwnTriangles() != 4 || twice.OwnTriangles() != 0 {
		t.Errorf("%d and %d triangles are the meshes' own, want 4 and 0", once.OwnTriangles(), twice.OwnTriangles())
	}
	on.MakeFromAssemblyOnto(&twice, b)
	if !slices.Equal(on.Triangles, joined(a, b)) {
		t.Error("a part put onto a mesh passed on isn't after its sound triangles")
	}
	if !slices.Equal(twice.Triangles, a.Triangles) {
		t.Error("a part put onto a mesh passed on changed it")
	}
	passed.MakeFromPassing(&on)
	on2 := SMesh{}
	on2.MakeFromAssemblyOnto(&passed, a)
	if !slices.Equal(on2.Triangles, joined(a, b, a)) {
		t.Error("a part put onto an assembly passed on isn't after it")
	}
}
