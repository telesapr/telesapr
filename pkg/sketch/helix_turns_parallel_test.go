package sketch_test

import (
	"reflect"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/par"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestHelixTurnsUnitedSameAsSerial regenerates a helix of three turns
// whose turns overlap, a rectangle 6 high at a pitch of 4, on one
// goroutine and on eight: its six half turns are united as a balanced
// tree whose unions of a level run at once (joinPairwise), three and
// then an odd two, and the solid's mesh and curves are the same to the
// bit. It sets the process's parallel mode, so it does not run in
// parallel.
func TestHelixTurnsUnitedSameAsSerial(t *testing.T) {
	if testing.Short() {
		t.Skip("a helix of three turns united twice")
	}
	run := func(mode srf.ParallelMode) ([]srf.STriangle, [][]srf.SCurvePt) {
		srf.SetParallelMode(mode)
		defer srf.SetParallelMode(srf.ParallelOn)
		if mode != srf.ParallelOff {
			par.SetWorkers(8)
		}
		d := api.New()
		d.Edit.SetChordTolerance(0.01)
		d.Features.SketchIn(d.Workplane("XY"), "")
		axis := d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		d.Sketch.Rect(api.V(2, 0, 0), api.V(4, 6, 0))
		d.Features.Helix(axis, 3*360, 3*4, "")
		sk := d.Host().Sketch()
		sk.GenerateAll()
		g := sk.Group(sk.ActiveGroup())
		if g.Problem.Msg != "" {
			t.Fatalf("the kernel refused it: %s", g.Problem.Msg)
		}
		var curves [][]srf.SCurvePt
		for i := range g.ThisShell.Curve {
			curves = append(curves, g.ThisShell.Curve[i].Points)
		}
		var m srf.SMesh
		g.ThisShell.TriangulateInto(&m)
		return m.Triangles, curves
	}
	m1, c1 := run(srf.ParallelOff)
	m8, c8 := run(srf.ParallelOn)
	if len(m1) == 0 {
		t.Fatal("no mesh")
	}
	if !reflect.DeepEqual(m1, m8) {
		t.Error("the mesh on eight goroutines differs from one's")
	}
	if !reflect.DeepEqual(c1, c8) {
		t.Error("the curves on eight goroutines differ from one's")
	}
}
