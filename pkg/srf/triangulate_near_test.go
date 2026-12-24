package srf

import (
	"fmt"
	"math"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// asDrawn is the Boolean of a and b with none of the faces fused, where
// MakeFromBoolean may move b's onto a's.
func asDrawn(a, b *SShell, op SurfaceCombineAs) *SShell {
	s := &SShell{Tol: a.Tol}
	s.makeBoolean(a, b, op)
	return s
}

// The mesh of two round faces nearer each other than their chords sag
// stays on them and crosses nothing: pins, cones and balls standing
// 0.003 to 0.03 mm off their seats, or sunk as far into them, at a chord
// tolerance of 0.1. Where the two's meshes crossed, the ear clipper's
// were taken: those of a cone 0.003 off its countersink ran 0.4 mm off it
// and closed 3 % short of the volume, and those of a pin as near its bore
// crossed at 144 edges.
func TestMeshOfNearFaces(t *testing.T) {
	t.Parallel()
	type near struct {
		fixture string
		f       float64
		op      SurfaceCombineAs
	}
	const chord = 0.1
	for _, c := range sweep.Pick([]near{
		{"cone", -0.03, SurfaceUnion}, {"pin", -0.03, SurfaceUnion}, {"drilled", 0.03, SurfaceInter},
		{"seat", -0.15, SurfaceUnion}, {"drilled", -0.03, SurfaceUnion}, {"pin", 0.03, SurfaceInter},
		{"cone", 0.15, SurfaceInter}, {"seat", 0.3, SurfaceInter}, {"cone", 0.03, SurfaceInter}, {"seat", -0.3, SurfaceUnion},
	}, 5) {
		t.Run(fmt.Sprintf("%s_%g_%d", c.fixture, c.f, c.op), func(t *testing.T) {
			t.Parallel()
			made := func(tol Tolerance) *SShell {
				a, b, _ := betweenPair(c.fixture, c.f*chord, tol)
				return asDrawn(nearTurn(a, 35), nearTurn(b, 35), c.op)
			}
			s := made(Tol(chord, 20))
			ms := s.TriangulateBySurface()
			for i := range ms {
				if d, _ := s.Surface[i].apart().meshStray(&ms[i]); d > 1.5*chord {
					t.Errorf("face %d's mesh is %.2g off it", i, d)
				}
			}
			got, sound := soundVolume(s)
			if !sound {
				t.Error("the mesh is not sound")
			}
			// What the two share is as thick as the gap: meshed for the gap,
			// its volume is no further off than the gap's share.
			want := shellVolume(made(Tol(chord/30, 100)))
			allow := 0.015
			if c.op == SurfaceInter {
				allow = 0.3
			}
			if math.Abs(got-want) > allow*want {
				t.Errorf("volume %g, want %g", got, want)
			}
		})
	}
}

// Refined, a mesh is made with the shell's pace and stop (PaceBy,
// StopBy), and is the same made in turn as at once. Stopped at any of
// its calls, it ends there.
func TestMeshOfNearFacesPaced(t *testing.T) {
	t.Parallel()
	a, b, _ := betweenPair("pin", -0.003, Tol(0.1, 20))
	s := asDrawn(a, b, SurfaceUnion)
	want := s.TriangulateBySurface()
	drawn := make([]SMesh, len(s.Surface))
	surfs := make([]*SSurface, len(s.Surface))
	for i := range s.Surface {
		surfs[i] = &s.Surface[i]
		surfs[i].triangulate(s, &drawn[i], meshByTol)
	}
	paces := 0
	s.PaceBy(func() { paces++ })
	if n := newNearMesh(s, drawn, make([]bool, len(drawn)), surfs); !n.refine() {
		t.Error("the mesh could not be refined")
	}
	if paces < len(s.Surface) {
		t.Errorf("paced %d times over %d surfaces", paces, len(s.Surface))
	}
	if got := s.TriangulateBySurface(); !reflect.DeepEqual(got, want) {
		t.Error("paced, another mesh was made")
	}
	s.PaceBy(nil)
	stopped := func(after int64) (by any, calls int64) {
		var n atomic.Int64
		s.StopBy(func() {
			if n.Add(1) > after {
				panic("stopped")
			}
		})
		defer func() { by, calls = recover(), n.Load() }()
		newNearMesh(s, drawn, make([]bool, len(drawn)), surfs).refine()
		return nil, 0
	}
	_, all := stopped(math.MaxInt64)
	for _, after := range []int64{0, all / 2, all - 1} {
		if by, _ := stopped(after); by == nil {
			t.Errorf("not stopped after %d of %d calls", after, all)
		}
	}
}

// Where the surfaces themselves cross, no finer mesh is clear: a ball
// 0.03 mm into a plate, the circle the two cut each other in missed by
// the Boolean as drawn, keeps a mesh that crosses, for a check to find,
// and the refining is given up.
func TestMeshOfCrossingFaces(t *testing.T) {
	t.Parallel()
	a, b, _ := betweenPair("ball", 0.03, Tol(0.1, 20))
	s := asDrawn(nearTurn(a, 35), nearTurn(b, 35), SurfaceUnion)
	var m SMesh
	s.TriangulateInto(&m)
	if meshSound(&m) {
		t.Error("the ball and the plate cross, and their mesh does not say so")
	}
	if len(m.Triangles) > 1000 {
		t.Errorf("%d triangles, refined for nothing", len(m.Triangles))
	}
}
