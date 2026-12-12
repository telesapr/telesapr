package export

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/persist/step"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// slabShell is the slab between a and b along n, wide enough to cut any
// solid of these tests apart.
func slabShell(n geom.Vector, a, b float64, tol srf.Tolerance) *srf.SShell {
	n = n.WithMagnitude(1)
	side := geom.Vector{X: 1}
	if math.Abs(n.X) > 0.9 {
		side = geom.Vector{Y: 1}
	}
	u := n.Cross(side).WithMagnitude(30)
	v := n.Cross(u)
	sh := &srf.SShell{Tol: tol}
	sh.MakePrism([]geom.Vector{u.Plus(v).ScaledBy(-1), u.Minus(v), u.Plus(v), v.Minus(u)},
		n.ScaledBy(a), n.ScaledBy(b), core.NewRGBA(100, 100, 100, 255))
	return sh
}

// TestStepFacesSharingPatches writes a ball cut in two by a slab off its
// middle: the two pieces' round faces lie on the same patches of the
// sphere, the smaller on two of them, or on one alone. Each is written as
// a face of its own. Until 2026-12-12 the patches' trims all went into one
// face with two bounds, which is the ball between the cuts, and the file
// gave no sign of it (a clip's ball out of both sides of its arm); a piece
// holding the pole stopped the export with a panic.
func TestStepFacesSharingPatches(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.05, 64)
	// The ball's mesh is 0.6% short of it at this tolerance.
	const r = 10.0
	for _, c := range []struct {
		name string
		n    geom.Vector
		// The slab is from lo to hi along n.
		lo, hi float64
		scale  float64
	}{
		{"across a seam", geom.Vector{X: 1}, 3, 7, 1},
		{"across the equator", geom.Vector{X: 1, Y: 1}, 3, 7, 1},
		{"on one patch", geom.Vector{X: 1, Y: 1, Z: math.Sqrt2}, 7, 9, 1},
		{"round the pole", geom.Vector{Z: 1}, 3, 7, 1},
		{"on one patch in inches", geom.Vector{X: 1, Y: 1, Z: math.Sqrt2}, 7, 9, 25.4},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			exact := math.Pi * (4*r*r*r/3 - r*r*(c.hi-c.lo) + (c.hi*c.hi*c.hi-c.lo*c.lo*c.lo)/3)
			solid := ballShell(t, geom.Vector{}, r, tol)
			for i := range solid.Surface {
				solid.Surface[i].Sheet = 1
			}
			cut := srf.SShell{Tol: tol}
			cut.MakeFromDifferenceOf(solid, slabShell(c.n, c.lo, c.hi, tol))
			if v := solidVolume(t, &cut); math.Abs(v-exact) > 1e-2*exact {
				t.Fatalf("the model's volume %.2f, want %.2f", v, exact)
			}
			sk := sketch.NewSketch()
			sk.NewFile()
			sk.GenerateAll()
			g := &sk.Groups[len(sk.Groups)-1]
			g.RunningShell = cut
			var warnings []string
			o := options(&warnings)
			o.StepOneSurfacePerFace = true
			o.Scale = c.scale
			var buf bytes.Buffer
			if err := WriteStep(&buf, sk, g, o); err != nil {
				t.Fatal(err)
			}
			if len(warnings) > 0 {
				t.Errorf("warned %q", warnings)
			}
			// Two round faces and the two flat ones of the cuts.
			if n := strings.Count(buf.String(), "=ADVANCED_FACE("); n != 4 {
				t.Errorf("%d faces written, want 4", n)
			}
			res, err := step.Read(buf.Bytes(), step.Options{ChordTolPct: 0.05})
			if err != nil {
				t.Fatal(err)
			}
			if p := res.Report.Problem(); p != "" {
				t.Errorf("read back: %s", p)
			}
			want := exact / (c.scale * c.scale * c.scale)
			if v := res.Mesh.CalculateVolume(); math.Abs(v-want) > 1e-2*want {
				t.Errorf("read back %.4f mm³, want %.4f", v, want)
			}
		})
	}
}
