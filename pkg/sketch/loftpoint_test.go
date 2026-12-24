package sketch_test

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// A loft to a sketch of a point alone is a pyramid or a cone, whichever of
// the two is first, and in a workplane or in 3D; it cuts and joins as any
// solid, follows the point and comes back from a file.
func TestLoftToPoint(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		draw  func(d *api.Doc)
		area  float64
		faces int
	}{
		{"pyramid", func(d *api.Doc) { d.Sketch.Rect(api.V(-5, -5, 0), api.V(5, 5, 0)) }, 100, 5},
		{"cone", func(d *api.Doc) { d.Sketch.Circle(api.V(0, 0, 0), 5) }, math.Pi * 25, 5},
	} {
		for _, first := range []bool{false, true} {
			d := api.New()
			d.With(func(sk *sketch.Sketch) { sk.ChordTolPct = 0.001 })
			base := d.Features.SketchIn(d.Workplane("XY"), "base")
			tc.draw(d)
			tip := d.Features.Sketch3D("tip")
			p := d.Sketch.Point(api.V(2, 1, 12))
			step(d)
			before := saved(t, d)
			from, to := base, tip
			if first {
				from, to = to, from
			}
			l := d.Features.Loft(from, to, "")
			if s := l.Problem(); s != "" {
				t.Fatalf("%s: %s", tc.name, s)
			}
			volume := func(want float64) {
				t.Helper()
				if r := l.Analyze().Check(); !r.Sound() || math.Abs(r.Volume-want) > 5e-3*want {
					t.Errorf("%s: %s, want %g", tc.name, r.String(), want)
				}
			}
			volume(tc.area * 12 / 3)
			if n := len(l.Solid().Faces()); n != tc.faces {
				t.Errorf("%s: %d faces", tc.name, n)
			}
			undoRedo(t, d, before)
			p.MoveTo(api.V(-3, 0, 24))
			volume(tc.area * 24 / 3)
			// The tip cut off half way up leaves seven eighths.
			d.Features.SketchAt(above(d, 12), api.V(1, 0, 0), api.V(0, 1, 0), "")
			d.Sketch.Rect(api.V(-40, -40, 12), api.V(40, 40, 12))
			cut := d.Features.Extrude(20, "")
			cut.SetCombine(sketch.CombineDifference)
			if r := cut.Analyze().Check(); !r.Sound() || math.Abs(r.Volume-tc.area*7) > 1e-2*tc.area*7 {
				t.Errorf("%s, its tip cut off: %s, want %g", tc.name, r.String(), tc.area*7)
			}
		}
	}
}

// A loft to a point comes back from its file as it was.
func TestLoftToPointSaved(t *testing.T) {
	t.Parallel()
	d := api.New()
	base := d.Features.SketchIn(d.Workplane("XY"), "base")
	d.Sketch.Circle(api.V(0, 0, 0), 5)
	tip := d.Features.Sketch3D("tip")
	d.Sketch.Point(api.V(2, 1, 12))
	l := d.Features.Loft(base, tip, "")
	back := roundTrip(t, d)
	if g := back.Group(l.Name()); g.Problem() != "" || len(g.Solid().Faces()) != 5 {
		t.Errorf("reopened: problem %q, %d faces", g.Problem(), len(g.Solid().Faces()))
	}
}

// What a loft to a point can't be is said, and makes no solid.
func TestLoftToPointRefused(t *testing.T) {
	t.Parallel()
	d := api.New()
	bottom, top := twoProfiles(d, 10, 4, 6)
	tip := d.Features.Sketch3D("tip")
	d.Sketch.Point(api.V(0, 0, 12))
	flat := d.Features.Sketch3D("flat")
	d.Sketch.Point(api.V(1, 0, 0))
	refused := func(part string, f func()) {
		t.Helper()
		defer func() {
			if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), part) {
				t.Errorf("%q expected, got %v", part, err)
			}
		}()
		f()
	}
	refused("both profiles are points", func() { d.Features.Loft(tip, flat, "") })
	refused("in the plane of the profile", func() { d.Features.Loft(bottom, flat, "") })
	refused("can't go through more", func() { d.Features.LoftThrough([]api.Group{bottom, top, tip}, "") })
	l := d.Features.Loft(bottom, tip, "")
	l.AsLoft().SetTangency(1, 0)
	if p := l.Problem(); !strings.Contains(p, "runs straight") {
		t.Errorf("held square to the base: problem %q", p)
	}
}
