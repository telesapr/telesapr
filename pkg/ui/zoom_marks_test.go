package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// parallelLines draws two parallel lines along no axis, in space: where
// the mark of their constraint is drawn, pixels off them, is infinitely
// far at a scale of 0.
var parallelLines = []string{
	`doc.Features.Sketch3D("lines")`,
	`a := doc.Sketch.Line(V(0, 0, 0), V(30, -10, 20))`,
	`b := doc.Sketch.Line(V(0, 20, 0), V(30, 11, 20))`,
	`doc.Constrain.Parallel(a, b)`,
}

// A picture of a sketch with a parallel constraint has the sketch in it:
// the constraint's mark, pixels off its line, once threw the fit so far
// off that the picture was black. Zoom To Fit gives one view whatever
// scale and offset the window had, and again when repeated.
func TestFitPastParallelMark(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	scriptConsole(t, ss, parallelLines...)
	path := filepath.Join(t.TempDir(), "lines.png")
	if out := scriptConsole(t, ss, fmt.Sprintf(`doc.File.Render(%q, 320, 240, "isometric")`, path)); out != "nil\n" {
		t.Fatalf("the script showed %q", out)
	}
	img := decodePNG(t, path)
	b := img.Bounds()
	lit := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, g, bl, _ := img.At(x, y).RGBA(); r|g|bl != 0 {
				lit++
			}
		}
	}
	if lit < 500 {
		t.Errorf("the picture has only %d pixels that are not black", lit)
	}

	gw := ss.GW
	w := gw.window.(*headless.Window)
	w.Width, w.Height = 1200, 900
	for _, persp := range []bool{false, true} {
		ss.UsePerspectiveProj = persp
		gw.view.Offset = geom.Vector{}
		gw.MenuView(cmdZoomToFit)
		want := gw.view
		for _, scale := range []float64{want.Scale, 0.01, 300} {
			gw.view.Scale = scale
			gw.view.Offset = gw.view.Offset.Plus(gw.view.ProjRight.ScaledBy(40))
			gw.MenuView(cmdZoomToFit)
			got := gw.view
			if math.Abs(got.Scale/want.Scale-1) > 1e-6 || got.Offset.Minus(want.Offset).Magnitude() > 1e-6 {
				t.Errorf("perspective %v, fitted from a scale of %g: scale %g at %v, not %g at %v",
					persp, scale, got.Scale, got.Offset, want.Scale, want.Offset)
			}
		}
	}
}

// The places a constraint gives Zoom To Fit are the same at every scale
// and offset of the view, for every type of constraint, though many a
// mark is drawn a number of pixels off the model.
func TestHeldPointsIgnoreScale(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "tlspr", "golden", "constraint", "*", "*.tlspr"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures of constraints: %v", err)
	}
	seen := map[core.ConstraintType]bool{}
	check := func(ss *Application, name string) {
		gw := ss.GW
		for i := range ss.SK.Constraints {
			c := &ss.SK.Constraints[i]
			if !gw.constraintIsVisible(c) {
				continue
			}
			seen[c.Type] = true
			camera := gw.Camera()
			camera.Offset, camera.Scale = geom.Vector{}, 1
			want := gw.constraintHeldPoints(c, &camera)
			if len(want) == 0 {
				t.Errorf("%s: %v holds no point", name, c.Type)
			}
			if n := len(gw.constraintReferencePoints(c, &camera)); n != len(want) {
				t.Errorf("%s: %v holds %d points and is drawn at %d", name, c.Type, len(want), n)
			}
			for _, scale := range []float64{0, 0.003, 300} {
				camera.Offset, camera.Scale = geom.Vector{X: 70, Y: -40, Z: 9}, scale
				if got := gw.constraintHeldPoints(c, &camera); !slices.Equal(got, want) {
					t.Errorf("%s: %v holds %v at a scale of %g, and %v at 1", name, c.Type, got, scale, want)
				}
			}
		}
	}
	for _, f := range files {
		ss, _ := newTestApp(t)
		if err := ss.LoadFromFile(f); err != nil {
			t.Fatal(err)
		}
		ss.AfterNewFile()
		ss.GW.showConstraints = sCMShowAll
		check(ss, filepath.Join(filepath.Base(filepath.Dir(f)), filepath.Base(f)))
	}
	ss, _ := newTestApp(t)
	scriptConsole(t, ss, parallelLines...)
	check(ss, "parallel lines")

	// Every mark drawn pixels off the model is among them.
	for _, ct := range []core.ConstraintType{core.ConstraintSameOrientation, core.ConstraintEqualAngle,
		core.ConstraintAngle, core.ConstraintPerpendicular, core.ConstraintArcLineTangent,
		core.ConstraintCubicLineTangent, core.ConstraintCurveCurveTangent, core.ConstraintParallel,
		core.ConstraintSymmetric, core.ConstraintSymmetricHoriz, core.ConstraintSymmetricVert,
		core.ConstraintSymmetricLine, core.ConstraintAtMidpoint, core.ConstraintHorizontal,
		core.ConstraintVertical} {
		if !seen[ct] {
			t.Errorf("no fixture shows a %v constraint", ct)
		}
	}
}
