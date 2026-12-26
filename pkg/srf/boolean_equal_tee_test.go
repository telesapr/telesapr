package srf

import (
	"fmt"
	"math"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// teeCylinder is a cylinder of radius r about the axis through c along
// dir (a unit vector), from -l to l along it; its circle starts at phase
// radians from u, so its patches' seams can be turned off the points
// where an equal cylinder crossing it touches it.
func teeCylinder(c, dir geom.Vector, r, l, phase float64, tol Tolerance) *SShell {
	u := dir.NormalDir(0).WithMagnitude(1)
	v := dir.Cross(u).WithMagnitude(1)
	uu := u.ScaledBy(math.Cos(phase)).Plus(v.ScaledBy(math.Sin(phase)))
	vv := dir.Cross(uu).WithMagnitude(1)
	base := c.Minus(dir.ScaledBy(l))
	return extrudedCurves(circleCurves(base, uu, vv, r), geom.Vector{}, dir.ScaledBy(2*l), tol)
}

// teeCase is two cylinders of one radius r whose axes cross at the
// origin at angle deg, each of half-length l, the second's circle turned
// by phase.
//
// With tee, the second runs only from the crossing out one way (a tee
// of pipes, not a cross), its end inside the first.
type teeCase struct {
	deg, phaseA, phaseB, r, l float64
	tee                       bool
}

func (c teeCase) String() string {
	kind := "cross"
	if c.tee {
		kind = "tee"
	}
	return fmt.Sprintf("%s %g° phases %.2f %.2f", kind, c.deg, c.phaseA, c.phaseB)
}

// shells builds the pair.
func (c teeCase) shells(tol Tolerance) (*SShell, *SShell) {
	th := c.deg * math.Pi / 180
	dir := geom.Vector{X: math.Sin(th), Z: math.Cos(th)}
	a := teeCylinder(geom.Vector{}, geom.Vector{Z: 1}, c.r, c.l, c.phaseA, tol)
	if c.tee {
		return a, teeCylinder(dir.ScaledBy(c.l/2), dir, c.r, c.l/2, c.phaseB, tol)
	}
	return a, teeCylinder(geom.Vector{}, dir, c.r, c.l, c.phaseB, tol)
}

// inter is the volume the pair share: the Steinmetz solid of two
// cylinders of radius r crossing at θ, 16 r³ / (3 sin θ), or half of it
// for a tee.
func (c teeCase) inter() float64 {
	v := 16 * c.r * c.r * c.r / (3 * math.Sin(c.deg*math.Pi/180))
	if c.tee {
		return v / 2
	}
	return v
}

// teeCases is the grid: crossings at four angles, the circles' seams on
// and off the touching points, crosses and tees.
func teeCases() []teeCase {
	var cases []teeCase
	for _, deg := range []float64{90, 75, 60, 45} {
		for _, pa := range []float64{0, 0.3} {
			for _, pb := range []float64{0, 0.785398, 1.2} {
				for _, tee := range []bool{false, true} {
					cases = append(cases, teeCase{deg, pa, pb, 2, 8, tee})
				}
			}
		}
	}
	return cases
}

// meshVolume is the volume of sh's mesh.
func meshVolume(sh *SShell) float64 {
	var m SMesh
	sh.TriangulateInto(&m)
	return m.CalculateVolume()
}

// TestBooleanEqualCylindersCrossing makes every Boolean of two cylinders
// of one radius whose axes cross, an equal-pipe tee or cross: they meet
// in two ellipses, in the planes halving the angles between the axes,
// that cross where the cylinders touch tangent. The intersection is the
// Steinmetz solid, 16 r³ / (3 sin θ).
//
// A tee's difference keeps the branch's end, inside the main pipe, whose
// rim touches the main pipe tangent at the same two points: within the
// chord tolerance of them the rim lies nearer the pipe than the pipe's
// chords do, and at 45° their meshes cross there for 3 of the 12 turns
// of the circles. Those are refused (failCrossingTouch), and counted:
// the mesher's, as other faces closer than the chord tolerance are
// (roadmap K3).
//
// The cases run side by side; under -short 8 of the 48, at 90° and 45°,
// the seams on and off the touching points, crosses and tees.
func TestBooleanEqualCylindersCrossing(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	const teeDiffCrossing = 3
	var crossing atomic.Int32
	t.Run("cases", func(t *testing.T) {
		for _, c := range teeCases() {
			if testing.Short() && (c.deg != 90 && c.deg != 45 || !(c.phaseA == 0 && c.phaseB == 0 || c.phaseA == 0.3 && c.phaseB == 1.2)) {
				continue
			}
			t.Run(c.String(), func(t *testing.T) {
				t.Parallel()
				a, b := c.shells(tol)
				va, vb := meshVolume(a), meshVolume(b)
				inter := c.inter()
				for _, op := range []struct {
					name string
					typ  SurfaceCombineAs
					want float64
				}{
					{"union", SurfaceUnion, va + vb - inter},
					{"difference", SurfaceDiff, va - inter},
					{"intersection", SurfaceInter, inter},
				} {
					out := SShell{Tol: tol}
					out.MakeFromBoolean(a, b, op.typ)
					got, sound := soundVolume(&out)
					if out.BooleanFailed || !sound {
						if c.tee && c.deg == 45 && op.typ == SurfaceDiff && out.BooleanFailed {
							crossing.Add(1)
							continue
						}
						t.Errorf("%s: %v", op.name, errUnsound(out.BooleanFailed))
						continue
					}
					// The shared part's curved sides, 16 r² / sin θ (half
					// for a tee), are meshed apart from the cylinders:
					// chords of the tolerance over them, twice for the two
					// pipes' sides.
					slack := 2 * tol.ChordTolMm() * c.inter() * 3 / c.r
					if math.Abs(got-op.want) > slack {
						t.Errorf("%s: volume %.5g, want %.5g", op.name, got, op.want)
					}
				}
			})
		}
	})
	if crossing := crossing.Load(); crossing > teeDiffCrossing {
		t.Errorf("%d tee differences at 45° refused, want at most %d", crossing, teeDiffCrossing)
	}
}

// TestEqualCylindersSeamBesideTouch crosses two cylinders of one radius with
// the seams of one, or of both, a little off the points where they touch
// tangent: the seam and the two ellipses cut a face off between them, down to
// a thousandth of a millimetre wide, whose sides couldn't be told and whose
// mesh was lost, and the Boolean failed for any seam 0.001 to 0.03 mm off. Turned
// about its axis a cylinder is the same one, and the seam runs through
// the point (turnToTouches). SolveSpace's test boolean_near_tangent_cylinders
// is the difference with a seam 0.0085 mm off.
func TestEqualCylindersSeamBesideTouch(t *testing.T) {
	t.Parallel()
	const r = 46.263647659631296
	degs, offs := []float64{90, 60, 45}, []float64{1e-6, 1e-3, 0.0085, 0.03, 0.1, 0.4}
	if testing.Short() {
		degs, offs = degs[:2], []float64{1e-3, 0.0085}
	}
	for _, deg := range degs {
		for _, off := range offs {
			for _, seams := range [][2]float64{{0, 1}, {1, 0}, {1, 1}, {1, -0.6}} {
				t.Run(fmt.Sprintf("%g_%g_%v", deg, off, seams), func(t *testing.T) {
					t.Parallel()
					c := teeCase{deg: deg, phaseA: off * seams[0] / r, phaseB: off * seams[1] / r, r: r, l: 200}
					for _, chord := range []float64{0.46, 0.09} {
						tol := Tol(chord, 20)
						a, b := c.shells(tol)
						va, vb, inter := meshVolume(a), meshVolume(b), c.inter()
						for op, want := range map[SurfaceCombineAs]float64{
							SurfaceUnion: va + vb - inter, SurfaceDiff: va - inter, SurfaceInter: inter,
						} {
							out := SShell{Tol: tol}
							out.MakeFromBoolean(a, b, op)
							got, sound := soundVolume(&out)
							if out.BooleanFailed || !sound {
								t.Errorf("chord %g, %v: %v", chord, op, errUnsound(out.BooleanFailed))
							} else if math.Abs(got-want) > 6*chord*inter/r {
								t.Errorf("chord %g, %v: volume %.6g, want %.6g", chord, op, got, want)
							}
						}
					}
				})
			}
		}
	}
}

// TestTurnToTouches: a cylinder is turned only where its side is whole. One
// with a hole through its side, or with a flat milled along it, is another
// solid when turned.
func TestTurnToTouches(t *testing.T) {
	t.Parallel()
	tol := Tol(0.1, 20)
	c := teeCase{deg: 90, phaseB: 0.001, r: 20, l: 60}
	a, b := c.shells(tol)
	if ta, tb := turnToTouches(a, b); ta != a || tb == b {
		t.Errorf("turned a %v, b %v; want b alone, whose seam is off the point", ta != a, tb != b)
	} else if got, want := meshVolume(tb), meshVolume(b); math.Abs(got-want) > 1e-3*want {
		// Not to the last digits: the last bits of the seam's place can give
		// the two meshes other chords, and do on arm64 (0.018%).
		t.Errorf("turned, the volume is %g, was %g", got, want)
	}
	for _, cutter := range []*SShell{
		teeCylinder(geom.Vector{X: 40}, geom.Vector{Z: 1}, 5, 60, 0.4, tol),
		extrudedBox(geom.Vector{X: -70, Y: -30, Z: 15}, geom.Vector{X: 70, Y: 30, Z: 30}, tol),
	} {
		cut := &SShell{Tol: tol}
		cut.MakeFromBoolean(b, cutter, SurfaceDiff)
		if cut.BooleanFailed {
			t.Fatal("the cut failed")
		}
		if _, tb := turnToTouches(a, cut); tb != cut {
			t.Error("a cylinder that isn't whole was turned")
		}
	}
}
