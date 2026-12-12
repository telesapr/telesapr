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
// TestBooleanMirroredHelices, and the half turns of a helix whose turns
// overlap (helixTurnPieces), on one goroutine and on eight: the screws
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
		var out *SShell
		if pitch < 6 {
			out = helixTurnPieces(turns, pitch, tol)
		} else {
			out = &SShell{Tol: tol}
			out.MakeFromUnionOf(mirroredHelix(2, 4, turns, pitch, tol), mirroredHelix(-4, -2, turns, pitch, tol))
		}
		var m SMesh
		out.TriangulateInto(&m)
		return m.Triangles
	}
	for _, c := range [][2]float64{{1, 10}, {2, 12}, {1, 11}, {2, 4}} {
		if !reflect.DeepEqual(run(ParallelOff, c[0], c[1]), run(ParallelOn, c[0], c[1])) {
			t.Errorf("%g turns at a pitch of %g: on eight goroutines differs from one", c[0], c[1])
		}
	}
}

// helixTurnPieces is the helix of the rectangle from x 2 to 4, z 0 to
// 6, about the z axis by turns whole turns rising pitch a turn, made as
// the sketch makes a helix whose turns overlap: the union of its half
// turns, in order.
func helixTurnPieces(turns, pitch float64, tol Tolerance) *SShell {
	var out *SShell
	k := pitch / (2 * math.Pi)
	for i := range int(2 * turns) {
		a0, a1 := float64(i)*math.Pi, float64(i+1)*math.Pi
		sh := &SShell{Tol: tol}
		sh.MakeFromHelicalRevolutionOf(revolvedLoop(2, 4, 0), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{},
			noFaces{}, a0, a1, k*a0, k*a1)
		if out == nil {
			out = sh
			continue
		}
		joined := &SShell{Tol: tol}
		joined.MakeFromUnionOf(out, sh)
		out = joined
	}
	return out
}

// TestBooleanHelixTurnPieces unites the half turns of a helix of a
// rectangle 6 high whose turns overlap, at a pitch of 4 (each turn 2
// into the next) and of 3 (each turn's top on the foot of the turn after
// next): the half turns a whole turn apart lie on one screw, and the
// Boolean takes them as it takes loops either side of the axis
// (markHelixMates). The union is sound and has the volume the turns
// cover: the rectangle's moment about the axis, 6, times the height
// covered in each direction, the pitch for each turn after the first's
// 6.
func TestBooleanHelixTurnPieces(t *testing.T) {
	t.Parallel()
	for _, pitch := range []float64{4, 3} {
		t.Run(fmt.Sprintf("pitch %g", pitch), func(t *testing.T) {
			t.Parallel()
			if testing.Short() && pitch != 4 {
				t.Skip("a second pitch")
			}
			out := helixTurnPieces(2, pitch, Tol(0.01, 20))
			if out.BooleanFailed {
				t.Fatal("the Boolean failed")
			}
			v, sound := soundVolume(out)
			if !sound {
				t.Error("the union is not sound")
			}
			if want := 6 * 2 * math.Pi * (6 + pitch); math.Abs(v-want) > 3e-3*want {
				t.Errorf("volume %g, want %g", v, want)
			}
		})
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
// helix: at a pitch of 10 each loop's turn runs 1 into the other's, at
// 11 half of 1, and at 12 they touch, one's top on the other's bottom.
// The patches of the two lie on one cylinder or one helicoid cut at
// other angles, the helicoids' rows crossing the other's cylinders and
// end caps, and every one of these Booleans failed or was not sound
// (roadmap K3, 2026-12-06); the pitch of 11, a turn and a half or three
// turns at 12, and three turns at 10 at a chord of 0.003 or a turn and a
// half at 0.01 still did until 2026-12-08. Each union is sound at a
// coarse and a fine chord tolerance and has the volume of the two
// helices less their overlap: each is the rectangle, 12 mm², carried
// round its centre 3 from the axis, and below a pitch of 12 they share a
// band 6 less half the pitch high where each turn meets the other's,
// over all but half a turn at either end.
func TestBooleanMirroredHelices(t *testing.T) {
	t.Parallel()
	helix := 12 * 2 * math.Pi * 3
	for _, c := range []struct {
		turns, pitch float64
		chord        float64
	}{
		{1, 10, 0.01}, {2, 10, 0.01}, {1, 12, 0.01}, {2, 12, 0.01}, {0.5, 12, 0.01},
		{1, 10, 0.003}, {2, 12, 0.003},
		{3, 10, 0.003}, {1.5, 10, 0.01}, {1, 11, 0.01}, {1.5, 11, 0.003},
		{1.5, 12, 0.01}, {3, 12, 0.01},
	} {
		t.Run(fmt.Sprintf("turns %g pitch %g chord %g", c.turns, c.pitch, c.chord), func(t *testing.T) {
			t.Parallel()
			if testing.Short() && c.turns > 1 {
				t.Skip("more than a turn of helices")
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
			if band, turn := 6-c.pitch/2, 2*math.Pi*c.turns; band > 0 && turn > math.Pi {
				want -= 2 * 3 * 2 * band * (turn - math.Pi)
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
		unmark := markHelixMates(a, b, &SShell{}, SurfaceUnion)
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

// TestSnapToHelixVerticesKeepsEnds snaps the other operand's vertices
// onto a helix's chord points 30 long, where alongTol allows nearly two
// ten-thousandths of a millimetre: a vertex that near an end of the
// curve is taken for the end, which stays where it was, since the trims
// of other surfaces on the curve end there; one near an interior point
// moves that point onto it; one near none is left to split at.
func TestSnapToHelixVerticesKeepsEnds(t *testing.T) {
	t.Parallel()
	c := &SCurve{IsExact: true}
	c.Exact.Degree = helixRiseDegree
	for i := range helixRiseDegree + 1 {
		c.Exact.Ctrl[i] = geom.Vector{X: 30 * float64(i) / helixRiseDegree}
		c.Exact.Weight[i] = 1
	}
	var pts []SCurvePt
	for i := range 4 {
		pts = append(pts, SCurvePt{P: geom.Vector{X: 10 * float64(i)}, Vertex: i == 0 || i == 3})
	}
	off := geom.Vector{Y: 5e-5}
	verts := []geom.Vector{pts[0].P.Plus(off), pts[1].P.Plus(off), pts[3].P.Minus(off), {X: 15}}
	got, left := snapToHelixVertices(c, pts, verts, true)
	if !got[0].P.Equals(pts[0].P) || !got[3].P.Equals(pts[3].P) {
		t.Errorf("an end moved: %v, %v", got[0].P, got[3].P)
	}
	if !got[1].P.Equals(verts[1]) || !got[1].Vertex {
		t.Errorf("the interior point is %v, want the vertex %v", got[1].P, verts[1])
	}
	if !pts[1].P.Equals(geom.Vector{X: 10}) {
		t.Error("the curve's own points were changed")
	}
	if len(left) != 1 || !left[0].Equals(verts[3]) {
		t.Errorf("left to split at %v, want only %v", left, verts[3])
	}
	if _, left := snapToHelixVertices(c, pts, verts, false); len(left) != len(verts) {
		t.Error("vertices snapped without a helix mate")
	}
}
