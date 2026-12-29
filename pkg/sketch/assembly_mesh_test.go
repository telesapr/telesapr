package sketch_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// An assembly of linked meshes, whose groups share the solid so far
// (srf.SMesh.MakeFromAssemblyOnto), holds after each edit, undo, redo and
// job what it would made anew with nothing kept, and an edit of one part
// leaves the solids before it as they were.
func TestAssemblyMeshEdits(t *testing.T) {
	t.Parallel()
	d := api.New()
	var parts []api.Group
	for i := range 6 {
		x := float64(20 * i)
		m := api.New()
		block(m, x, 0, x+10, 10, 5)
		stl := filepath.Join(t.TempDir(), "part.stl")
		if err := m.File.Export(stl); err != nil {
			t.Fatal(err)
		}
		p, err := d.Assembly.Link(stl, "")
		if err != nil {
			t.Fatal(err)
		}
		p.SetCombine(api.Assemble)
		parts = append(parts, p)
	}
	d.Edit.Regen()

	// meshes are the solids so far at the parts.
	meshes := func() (ms [][]srf.STriangle) {
		sk := sketchOf(d)
		for _, p := range parts {
			ms = append(ms, slices.Clone(sk.Group(p.H).RunningMesh.Triangles))
		}
		return ms
	}
	check := func(when string, volume float64) {
		t.Helper()
		got, sk := meshes(), sketchOf(d)
		sk.NoSolidCache = true
		sk.GenerateAllTyped(sketch.GenerateAll)
		sk.NoSolidCache = false
		for i, want := range meshes() {
			if len(want) == 0 || !slices.Equal(got[i], want) {
				t.Errorf("%s: the solid so far at part %d has %d triangles, not the %d made anew", when, i, len(got[i]), len(want))
			}
		}
		if v := sk.Group(parts[5].H).RunningMesh.CalculateVolume(); v < volume-1e-6 || v > volume+1e-6 {
			t.Errorf("%s: volume %g, want %g", when, v, volume)
		}
	}
	check("made", 3000)
	sk := sketchOf(d)
	if a, b := sk.Group(parts[0].H), sk.Group(parts[1].H); b.RunningMesh.OwnTriangles() != len(b.RunningMesh.Triangles)-len(a.RunningMesh.Triangles) {
		t.Error("the solid so far isn't shared")
	}

	step(d)
	parts[2].SetSuppress(api.SuppressSolid)
	d.Edit.Regen()
	check("a part left out", 2500)
	d.Edit.Undo()
	check("undone", 3000)
	d.Edit.Redo()
	check("redone", 2500)
	step(d)
	parts[2].SetSuppress(api.Unsuppressed)
	parts[4].SetCombine(api.Union)
	d.Edit.Regen()
	check("a part united in the middle", 3000)

	sk = sketchOf(d)
	job := sk.NewShellJob()
	job.Run()
	if !sk.Apply(job) {
		t.Fatal("the job wasn't applied")
	}
	check("made by a job", 3000)
}

// A group that adds nothing to a solid of triangle meshes, a sketch or a
// feature left out, passes it through as it is, and shares it, whatever its
// own combine mode and however the solid was made.
func TestMeshPassedOn(t *testing.T) {
	t.Parallel()
	for _, how := range []sketch.CombineAs{api.Union, api.Difference, api.Intersection, api.Assemble} {
		d := api.New()
		block(d, 0, 0, 20, 10, 10).SetForceToMesh(true)
		d.Features.SketchIn(d.Workplane("XY"), "")
		second := block(d, 10, 0, 30, 10, 5)
		second.SetCombine(how)
		drawn := d.Features.SketchIn(d.Workplane("XY"), "")
		left := block(d, 0, 0, 5, 5, 20)
		left.SetCombine(api.Difference)
		left.SetSuppress(api.SuppressSolid)
		last := d.Features.SketchIn(d.Workplane("XY"), "")
		d.Edit.Regen()

		sk := sketchOf(d)
		want := &sk.Group(second.H).RunningMesh
		if want.IsEmpty() {
			t.Fatalf("combine %d: no solid", how)
		}
		var first *srf.STriangle
		for _, g := range []api.Group{drawn, left, last} {
			m := &sk.Group(g.H).RunningMesh
			if !slices.Equal(m.Triangles, want.Triangles) {
				t.Errorf("combine %d: %s has another mesh than the solid before it", how, g.Name())
				continue
			}
			if first == nil {
				first = &m.Triangles[0]
			}
			if first != &m.Triangles[0] {
				t.Errorf("combine %d: %s has a copy of the solid before it", how, g.Name())
			}
		}
	}
}
