package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// slantedHelix is half a turn of a helix of pitch 6 about the z axis,
// from the parallelogram between the radii r0 and r1 whose bottom rises
// by slope over the radius and whose top lies 2 above it, zs above the
// plane z = 0 at radius 0.
func slantedHelix(r0, r1, slope, zs float64, tol Tolerance) *SShell {
	z := func(r float64) float64 { return zs + slope*r }
	pts := []geom.Vector{{X: r0, Z: z(r0)}, {X: r1, Z: z(r1)}, {X: r1, Z: z(r1) + 2}, {X: r0, Z: z(r0) + 2}}
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: pts[0]}
	for i := range pts {
		sbls.Outer.Curves = append(sbls.Outer.Curves, SBezierFrom2(pts[i], pts[(i+1)%len(pts)]))
	}
	sh := &SShell{Tol: tol}
	k := 6 / (2 * math.Pi)
	sh.MakeFromHelicalRevolutionOf(sbls, geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{}, 0, math.Pi, 0, k*math.Pi)
	return sh
}

// TestHelicoidsMeetPartly tells flanks that lie on one helicoid along
// part of their width, neither the whole of the other, as a nut's and
// its screw's, from ones a thousandth of a millimetre off each other
// and from ones that only touch end on.
func TestHelicoidsMeetPartly(t *testing.T) {
	t.Parallel()
	tol := Tol(0.05, 20)
	a := slantedHelix(2, 4, 0.5, 0, tol)
	for _, c := range []struct {
		name      string
		r0, r1, z float64
		want      bool
	}{
		{"half the width", 3, 5, 2, true},
		{"a thousandth off", 3, 5, 2.001, false},
		{"end to end", 4, 6, 2, false},
		{"apart", 3, 5, 2.5, false},
	} {
		b := slantedHelix(c.r0, c.r1, 0.5, c.z, tol)
		unmark := markHelixMates(a, b, &SShell{}, SurfaceInter)
		if a.helixFaces != c.want {
			t.Errorf("%s: helicoids meet %v", c.name, a.helixFaces)
		}
		unmark()
		if a.helixFaces || b.helixFaces {
			t.Errorf("%s: the marks stay after the Boolean", c.name)
		}
	}
}

// TestFollowedAt follows a helix at a hundredth of its chord tolerance:
// every point its curves had stays, no chord sags by more than the new
// one, and the shell it was made of is as it was.
func TestFollowedAt(t *testing.T) {
	t.Parallel()
	a := slantedHelix(2, 4, 0.5, 0, Tol(0.1, 20))
	var before []int
	for i := range a.Curve {
		before = append(before, len(a.Curve[i].Points))
	}
	fine := a.Tol.withChord(0.001, 200)
	b, ok := a.followedAt(fine)
	if !ok {
		t.Fatal("not followed")
	}
	more := 0
	for i := range b.Curve {
		ca, cb := &a.Curve[i], &b.Curve[i]
		if len(ca.Points) != before[i] {
			t.Errorf("curve %v of the shell itself changed", ca.H)
		}
		more += len(cb.Points) - len(ca.Points)
		k := 0
		for _, q := range cb.Points {
			if k < len(ca.Points) && q.P == ca.Points[k].P {
				k++
			}
		}
		if k != len(ca.Points) {
			t.Errorf("curve %v keeps %d of its %d points", ca.H, k, len(ca.Points))
		}
		if !cb.IsExact || cb.Exact.Degree < 2 {
			continue
		}
		for k := 1; k < len(cb.Points); k++ {
			p, q := cb.Points[k-1].P, cb.Points[k].P
			tp, _ := cb.Exact.ClosestPointTo(p, true)
			tq, _ := cb.Exact.ClosestPointTo(q, true)
			if d := cb.Exact.PointAt((tp+tq)/2).DistanceToLine(p, q.Minus(p)); d > 0.001 {
				t.Errorf("curve %v sags %.5f from its chord", ca.H, d)
			}
		}
	}
	if more == 0 {
		t.Error("no point was added")
	}
	if b.Tol.ChordTolMm() != 0.001 || a.Tol.ChordTolMm() != 0.1 {
		t.Errorf("tolerances %g and %g", b.Tol.ChordTolMm(), a.Tol.ChordTolMm())
	}
}
