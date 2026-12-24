package check_test

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// strayHelix is a quarter turn of a helix whose faces touch along the line
// where its profile starts: at this tolerance its mesh crosses nothing and
// lies three and a half tolerances off one of them. Whether such a mesh
// crosses is up to the last bits: at most sizes it does on amd64 or on
// arm64, whose multiply-adds are fused. At this one, a little longer and
// at coarser tolerances it does on neither.
func strayHelix() (*api.Doc, api.Group) {
	d := api.New()
	straddleCase{kind: "helix", degrees: 90, length: 24, z0: 0, z1: 8}.build(d)
	d.Edit.SetChordTolerance(0.04)
	return d, d.Active()
}

// A solid whose mesh lies off its faces, as two of them touch, is sound,
// and its check says how far off and where, in words too; made of
// triangles it does as well. Meshed finer it is nearer, and a solid whose
// mesh keeps to its faces has no note.
func TestCheckMeshOffFaces(t *testing.T) {
	t.Parallel()
	d, g := strayHelix()
	r := g.Analyze().Check()
	if !r.Sound() || r.Stray.Far <= 2*r.Stray.Tol {
		t.Fatalf("sound %v, off by %g at a tolerance of %g", r.Sound(), r.Stray.Far, r.Stray.Tol)
	}
	if s := r.Summary(); !strings.Contains(s, "The solid is sound") || !strings.Contains(s, "off a curved face, as at") {
		t.Errorf("the summary says %q", s)
	}
	if len(r.Notes()) != 1 || len(r.Faults()) != 0 {
		t.Errorf("notes %q, faults %q", r.Notes(), r.Faults())
	}
	at := r.Stray.At
	slack := geom.Vector{X: r.Stray.Far, Y: r.Stray.Far, Z: r.Stray.Far}
	if lo, hi := r.Min.Minus(slack), r.Max.Plus(slack); at.X < lo.X || at.Y < lo.Y || at.Z < lo.Z || at.X > hi.X || at.Y > hi.Y || at.Z > hi.Z {
		t.Errorf("the place, %v, is off the solid", at)
	}

	g.SetForceToMesh(true)
	if m := g.Analyze().Check(); math.Abs(m.Stray.Far-r.Stray.Far) > 1e-9 {
		t.Errorf("made of triangles it is off by %g, was %g", m.Stray.Far, r.Stray.Far)
	}
	g.SetForceToMesh(false)
	d.Edit.SetChordTolerance(0.02)
	if f := g.Analyze().Check(); f.Stray.Far >= r.Stray.Far {
		t.Errorf("meshed finer it is off by %g, was %g", f.Stray.Far, r.Stray.Far)
	}

	d = api.New()
	d.Sketch.Circle(api.V(0, 0, 0), 5)
	if r := d.Features.Extrude(5, "").Analyze().Check(); r.Stray.Far != 0 || len(r.Notes()) != 0 || strings.Contains(r.Summary(), "off a curved face") {
		t.Errorf("a cylinder's mesh is off by %g", r.Stray.Far)
	}
}

// Exported, such a mesh is written and the user told of it.
func TestExportMeshOffFaces(t *testing.T) {
	t.Parallel()
	d, g := strayHelix()
	tol := g.Analyze().Check().Stray.Tol
	var said []string
	d.With(func(sk *sketch.Sketch) {
		sk.Hooks = sketch.Messages(func(msg string) { said = append(said, msg) })
		es := sketch.ExportSettings{ChordTol: tol, MaxSegments: 20, Scale: 1, Strict: true}
		if err := sk.ExportMeshTo(filepath.Join(t.TempDir(), "out.stl"), es); err != nil {
			t.Error(err)
		}
	})
	if len(said) != 1 || !strings.Contains(said[0], "off a curved face") {
		t.Errorf("told %q", said)
	}
}
