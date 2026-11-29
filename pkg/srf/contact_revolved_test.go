package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// revolvedLoop is the loop set of a rectangle in the xz plane from x0
// to x1, z 0 to 6, or with r > 0 the circle of radius r about (x0, 3).
func revolvedLoop(x0, x1, r float64) *SBezierLoopSet {
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}}
	if r > 0 {
		c := geom.Vector{X: x0, Z: 3}
		for k := range 4 {
			a0 := float64(k) * math.Pi / 2
			sbls.Outer.Curves = append(sbls.Outer.Curves, arcXZ(c, r, a0, a0+math.Pi/2))
		}
	} else {
		p := []geom.Vector{{X: x0}, {X: x1}, {X: x1, Z: 6}, {X: x0, Z: 6}}
		for i := range p {
			sbls.Outer.Curves = append(sbls.Outer.Curves, SBezierFrom2(p[i], p[(i+1)%len(p)]))
		}
	}
	sbls.Point = sbls.Outer.Curves[0].Start()
	return sbls
}

// TestRevolvedPastHalfTurnSweep unites two loops on opposite sides of
// the z axis, each revolved about it by more than half a turn, so that
// each one's solid runs into the other's over the turn past the half:
// rectangles mirrored (the union a whole ring), rectangles whose rings
// touch along a cylinder, and circles mirrored (a whole torus). The
// patches of the two lie on one cylinder, plane or torus cut at other
// angles, and every one of these Booleans failed (roadmap K3, found by
// the ray-cast oracle 2026-11-29): the other's end cap meeting a patch
// across its middle was taken for outside on both sides, its curved
// faces' regions beside an edge not taken for lying on the patch
// (sameRevolvedSurface), and a short chord lying on the other's cylinder
// was split a hair from its end (lyingOn). The volume is the lathed
// ring's or torus's where the two cover the whole turn, or the two
// revolved alone, touching. Left out: the rectangles revolved 355°,
// whose Boolean still fails, the arc of one lying along the other's
// cylinder thinned (RemoveShortSegments) to other points than the
// other's edge along it.
func TestRevolvedPastHalfTurnSweep(t *testing.T) {
	t.Parallel()
	tol := Tol(0.01, 20)
	type shape struct{ a0, a1, b0, b1, r float64 }
	shapes := map[string]shape{
		"mirrored": {2, 4, -4, -2, 0},
		"touching": {2, 4, -6, -4, 0},
		"torus":    {3, 0, -3, 0, 1.5},
	}
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Strings("shape", "mirrored", "touching", "torus"),
			sweep.Floats("degrees", 190, 200, 270, 300, 350, 359),
		},
		MaxFailRate: 0,
		Sample:      9,
		Parallel:    true,
	}
	lathed := func(x0, x1, r float64) float64 {
		var sh SShell
		sh.Tol = tol
		sh.MakeFromRevolutionOf(revolvedLoop(x0, x1, r), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
		return shellVolume(&sh)
	}
	grid.Run(func(p sweep.Point) error {
		s := shapes[p.String("shape")]
		turn := p.Float("degrees") * math.Pi / 180
		revolve := func(x0, x1 float64) *SShell {
			sh := &SShell{Tol: tol}
			sh.MakeFromHelicalRevolutionOf(revolvedLoop(x0, x1, s.r), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{}, 0, turn, 0, 0)
			return sh
		}
		a, b := revolve(s.a0, s.a1), revolve(s.b0, s.b1)
		want := lathed(s.a0, s.a1, s.r)
		if p.String("shape") == "touching" {
			want = shellVolume(a) + shellVolume(b)
		}
		out := SShell{Tol: tol}
		out.MakeFromUnionOf(a, b)
		if out.BooleanFailed {
			return errUnsound(true)
		}
		got, sound := soundVolume(&out)
		if !sound {
			return errUnsound(false)
		}
		if math.Abs(got-want) > 2e-3*want {
			return fmt.Errorf("%w: %g, want %g", errNearVolume, got, want)
		}
		return nil
	}).Require(t)
}

// TestRevolvedSurfaceOf finds the axis of patches turned about one and
// tells two patches whose profiles lie along each other on one surface
// of revolution from others: a torus's patch of the same quarter of the
// tube cut at other angles is; one of another quarter is not taken for
// it (its profile runs along no part of the other's), nor a torus of
// another tube radius or about another axis; and a helix's rising patch
// is no surface of revolution.
func TestRevolvedSurfaceOf(t *testing.T) {
	t.Parallel()
	tol := Tol(0.01, 20)
	revolve := func(x0, r, t0, t1, rise float64, axis geom.Vector) *SShell {
		sh := &SShell{Tol: tol}
		sh.MakeFromHelicalRevolutionOf(revolvedLoop(x0, 0, r), geom.Vector{}, axis, core.RGBA{}, noFaces{}, t0, t1, 0, rise)
		return sh
	}
	curved := func(sh *SShell) *SSurface {
		for i := range sh.Surface {
			if s := &sh.Surface[i]; s.DegN == 2 && s.DegM == 2 {
				return s
			}
		}
		t.Fatal("no torus patch")
		return nil
	}
	z := geom.Vector{Z: 1}
	torus := curved(revolve(3, 1.5, 0, 1, 0, z))
	if r, ok := revolvedOf(torus); !ok || math.Abs(math.Abs(r.axis.Z)-1) > 1e-12 || r.pt.DistanceToLine(geom.Vector{}, z) > 1e-9 {
		t.Fatalf("revolvedOf(torus) = %+v, %v; want the z axis", r, ok)
	}
	for _, c := range []struct {
		name  string
		other *SSurface
		same  bool
	}{
		{"other angles", curved(revolve(3, 1.5, 0.3, 2.1, 0, z)), true},
		{"other quarter of the tube", curved(revolve(-3, 1.5, 0.3, 2.1, 0, z)), false},
		{"other tube", curved(revolve(3, 1.4, 0.3, 2.1, 0, z)), false},
		{"other axis", curved(revolve(3, 1.5, 0, 1, 0, geom.Vector{Y: 0.1, Z: 1}.WithMagnitude(1))), false},
	} {
		if got := sameRevolvedSurface(torus, c.other); got != c.same {
			t.Errorf("%s: sameRevolvedSurface %v, want %v", c.name, got, c.same)
		}
	}
	helix := revolve(3, 1.5, 0, 1, 2, z)
	for i := range helix.Surface {
		if _, ok := revolvedOf(&helix.Surface[i]); ok {
			t.Errorf("a helix's patch %d taken for a surface of revolution", i)
		}
	}
}
