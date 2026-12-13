package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// worstChord is how far inside the cylinder of radius r about the z axis
// the middles of the chords of the curves on it lie, at most.
func worstChord(sh *SShell, r float64) float64 {
	worst := 0.0
	on := func(p geom.Vector) bool { return math.Abs(math.Hypot(p.X, p.Y)-r) < 1e-6 }
	for i := range sh.Curve {
		pts := sh.Curve[i].Points
		for k := 1; k < len(pts); k++ {
			if m := pts[k-1].P.Plus(pts[k].P).ScaledBy(0.5); on(pts[k-1].P) && on(pts[k].P) {
				worst = math.Max(worst, r-math.Hypot(m.X, m.Y))
			}
		}
	}
	return worst
}

// TestFollowedAtLinkedTolerance checks that a tube whose circles were cut at a coarse
// chord tolerance gets points between at a finer one, as many as the
// segment limit has room for, that the tube itself keeps its own, and
// that at a coarser one it is given back as it is. Its mesh then strays
// from its outside no further than asked for, which it did by as much
// as before with the tolerance of its surfaces alone made finer.
func TestFollowedAtLinkedTolerance(t *testing.T) {
	t.Parallel()
	coarse := Tol(0.1, 100)
	sh := lathedTube(2, 5, 0, 3, coarse)
	before := worstChord(sh, 5)
	if before < 0.02 {
		t.Fatalf("the tube's circles sag by %g, too little to tell", before)
	}
	fine := Tol(0.005, 100)
	out := sh.FollowedAt(fine)
	if out == sh {
		t.Fatal("the coarse tube was given back as it is")
	}
	if got := worstChord(out, 5); got > 0.005 {
		t.Errorf("followed at 0.005 its circles sag by %g", got)
	}
	if got := worstChord(sh, 5); got != before {
		t.Errorf("the tube's own circles sag by %g, were %g", got, before)
	}
	if got := sh.FollowedAt(coarse); got != sh {
		t.Error("the tube followed at its own tolerance is another")
	}
	if got := sh.FollowedAt(Tol(0, 100)); got != sh {
		t.Error("the tube followed at no tolerance is another")
	}
	if n, few := len(sh.Curve[0].Points), sh.FollowedAt(Tol(0.005, 2)); few != sh {
		t.Errorf("a limit of 2 segments cut curves of %d points further", n)
	}
	stray := func(sh *SShell) float64 {
		c := sh.Clone()
		c.SetTolerance(fine)
		var m SMesh
		c.TriangulateInto(&m)
		worst := 0.0
		for _, tr := range m.Triangles {
			for _, q := range []geom.Vector{tr.A.Plus(tr.B), tr.B.Plus(tr.C), tr.C.Plus(tr.A)} {
				if rad := math.Hypot(q.X/2, q.Y/2); math.Hypot(tr.A.X, tr.A.Y) > 4.999 && rad > 4.5 {
					worst = math.Max(worst, 5-rad)
				}
			}
		}
		return worst
	}
	if got := stray(out); got > 0.0051 {
		t.Errorf("the mesh of the followed tube strays by %g", got)
	}
	if got := stray(sh); got < 0.02 {
		t.Errorf("the mesh of the tube as cut strays by %g only", got)
	}
}

// TestFollowedAtMarched checks the same of curves known by the points
// marched along them, the meets of a tube and a cylinder across it:
// each point put between lies on both surfaces.
func TestFollowedAtMarched(t *testing.T) {
	t.Parallel()
	sh := SShell{Tol: Tol(0.1, 100)}
	sh.MakeFromDifferenceOf(lathedTube(0, 5, 0, 20, sh.Tol), crossedCylinder(4, 0.7, 45, sh.Tol))
	out := sh.FollowedAt(Tol(0.002, 100))
	more := 0
	for i := range out.Curve {
		c := &out.Curve[i]
		if c.IsExact || len(c.Points) == len(sh.Curve[i].Points) {
			continue
		}
		more++
		sA, sB := out.FindSurface(c.SurfA), out.FindSurface(c.SurfB)
		for _, p := range c.Points {
			if !onSurface(sA, p.P) || !onSurface(sB, p.P) {
				t.Errorf("curve %d: %v is off its surfaces", i, p.P)
			}
		}
	}
	if more == 0 {
		t.Error("no marched curve got points")
	}
}

// TestMeshTreeCrossings counts the triangles of two crossing sheets
// that meet, and stops where it is told to.
func TestMeshTreeCrossings(t *testing.T) {
	t.Parallel()
	var flat, upright SMesh
	for i := range 8 {
		x := float64(i)
		flat.AddTriangle(STriangle{A: v3(x, -1, 0), B: v3(x+0.9, -1, 0), C: v3(x, 1, 0)})
		upright.AddTriangle(STriangle{A: v3(x+0.1, 0, -1), B: v3(x+0.3, 0, -1), C: v3(x+0.1, 0, 1)})
	}
	a, b := NewMeshTree(&flat), NewMeshTree(&upright)
	n := 0
	a.Crossings(b, func(i, j int, at geom.Vector) bool {
		if i != j || math.Abs(at.Y) > 1e-12 || math.Abs(at.Z) > 1e-12 {
			t.Errorf("triangles %d and %d at %v", i, j, at)
		}
		n++
		return true
	})
	if n != 8 {
		t.Errorf("%d crossings, want 8", n)
	}
	n = 0
	a.Crossings(b, func(int, int, geom.Vector) bool { n++; return n < 3 })
	if n != 3 {
		t.Errorf("stopped after %d, want 3", n)
	}
	a.Crossings(NewMeshTree(&SMesh{}), func(int, int, geom.Vector) bool { t.Error("crossed nothing"); return true })
}
