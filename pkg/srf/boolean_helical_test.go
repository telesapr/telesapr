package srf

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// TestBooleanMirroredHelicesSameAsSerial unites mirrored helices of
// TestBooleanMirroredHelices on one goroutine and on eight: the screws
// the Boolean sets on its operands' patches (markHelixMates) are read
// by every goroutine, and the meshes are the same. It sets the
// process's parallel mode, so it does not run in parallel.
func TestBooleanMirroredHelicesSameAsSerial(t *testing.T) {
	if testing.Short() {
		t.Skip("helices united twice")
	}
	tol := Tol(0.01, 20)
	run := func(mode ParallelMode, turns, pitch float64) []STriangle {
		SetParallelMode(mode)
		defer SetParallelMode(ParallelOn)
		if mode != ParallelOff {
			par.SetWorkers(8)
		}
		out := SShell{Tol: tol}
		out.MakeFromUnionOf(mirroredHelix(2, 4, turns, pitch, tol), mirroredHelix(-4, -2, turns, pitch, tol))
		var m SMesh
		out.TriangulateInto(&m)
		return m.Triangles
	}
	for _, c := range [][2]float64{{1, 10}, {2, 12}} {
		if !reflect.DeepEqual(run(ParallelOff, c[0], c[1]), run(ParallelOn, c[0], c[1])) {
			t.Errorf("%g turns at a pitch of %g: on eight goroutines differs from one", c[0], c[1])
		}
	}
}

// mirroredHelix is the helix of the rectangle from x0 to x1, z 0 to 6,
// about the z axis by turns whole turns rising pitch a turn.
func mirroredHelix(x0, x1, turns, pitch float64, tol Tolerance) *SShell {
	sh := &SShell{Tol: tol}
	sh.MakeFromHelicalRevolutionOf(revolvedLoop(x0, x1, 0), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{},
		noFaces{}, 0, turns*2*math.Pi, 0, turns*pitch)
	return sh
}

// TestBooleanMirroredHelices unites two rectangles on opposite sides of
// a helix's axis, x 2 to 4 and -4 to -2, 6 high, each swept by one
// helix: at a pitch of 10 each loop's turn runs 1 into the other's, and
// at 12 they touch, one's top on the other's bottom. The patches of the
// two lie on one cylinder or one helicoid cut at other angles, the
// helicoids' rows crossing the other's cylinders and end caps, and
// every one of these Booleans failed or was not sound (roadmap K3,
// 2026-12-06). Each union is sound at a coarse and a fine chord
// tolerance and has the volume of the two helices less their overlap:
// each is the rectangle, 12 mm², carried round its centre 3 from the
// axis, and at a pitch of 10 they share a band 1 high where each turn
// meets the other's, over all but half a turn at either end.
func TestBooleanMirroredHelices(t *testing.T) {
	t.Parallel()
	helix := 12 * 2 * math.Pi * 3
	for _, c := range []struct {
		turns, pitch float64
		chord        float64
	}{
		{1, 10, 0.01}, {2, 10, 0.01}, {1, 12, 0.01}, {2, 12, 0.01}, {0.5, 12, 0.01},
		{1, 10, 0.003}, {2, 12, 0.003},
	} {
		t.Run(fmt.Sprintf("turns %g pitch %g chord %g", c.turns, c.pitch, c.chord), func(t *testing.T) {
			t.Parallel()
			if testing.Short() && c.turns > 1 {
				t.Skip("two turns of helices")
			}
			tol := Tol(c.chord, 20)
			a, b := mirroredHelix(2, 4, c.turns, c.pitch, tol), mirroredHelix(-4, -2, c.turns, c.pitch, tol)
			out := SShell{Tol: tol}
			out.MakeFromUnionOf(a, b)
			if out.BooleanFailed {
				t.Fatal("the Boolean failed")
			}
			v, sound := soundVolume(&out)
			if !sound {
				t.Error("the union is not sound")
			}
			want := 2 * helix * c.turns
			if c.pitch == 10 {
				want -= 2 * 3 * 2 * (2*math.Pi*c.turns - math.Pi)
			}
			if math.Abs(v-want) > 3e-3*want {
				t.Errorf("volume %g, want %g", v, want)
			}
		})
	}
}

// TestHelicalPatchesFaceToFace finds the screw of a helix's patches and
// tells which patches of two helices about one axis lie on one
// helicoid: at a pitch of 12, the rectangles 6 high either side of the
// axis touch turn on turn, one's top helicoid the other's bottom, cut at
// other angles; at 10 they overlap and no helicoid of one is the
// other's. A helix's patches have no screw outside a Boolean whose
// operands share it (markHelixMates).
func TestHelicalPatchesFaceToFace(t *testing.T) {
	t.Parallel()
	tol := Tol(0.01, 20)
	for _, c := range []struct {
		pitch float64
		same  bool
	}{{12, true}, {10, false}} {
		a, b := mirroredHelix(2, 4, 2, c.pitch, tol), mirroredHelix(-4, -2, 2, c.pitch, tol)
		if _, ok := helicalOf(&a.Surface[0]); ok {
			t.Fatal("a patch has a screw outside a Boolean")
		}
		fitted := 0
		for i := range a.Surface {
			if h, ok := fitHelical(&a.Surface[i]); ok {
				fitted++
				if want := c.pitch / (2 * math.Pi); math.Abs(math.Abs(h.k)-want) > 1e-9*want {
					t.Errorf("pitch %g: rise %g a radian, want %g", c.pitch, h.k, want)
				}
				if h.axis.Cross(geom.Vector{Z: 1}).Magnitude() > 1e-9 || h.pt.DistanceToLine(geom.Vector{}, geom.Vector{Z: 1}) > 1e-9 {
					t.Errorf("pitch %g: axis through %v along %v", c.pitch, h.pt, h.axis)
				}
			}
		}
		if fitted == 0 {
			t.Fatalf("pitch %g: no patch fitted", c.pitch)
		}
		unmark := markHelixMates(a, b, &SShell{})
		same := 0
		for i := range a.Surface {
			for j := range b.Surface {
				if sameHelicalSurface(&a.Surface[i], &b.Surface[j]) {
					same++
				}
			}
		}
		unmark()
		if (same > 0) != c.same {
			t.Errorf("pitch %g: %d pairs of patches on one helicoid", c.pitch, same)
		}
		if _, ok := helicalOf(&a.Surface[0]); ok || a.helixMates {
			t.Errorf("pitch %g: the marks stay after the Boolean", c.pitch)
		}
	}
}
