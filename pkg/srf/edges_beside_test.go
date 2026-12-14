package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// ridgeOnRod is a rod of radius 14.68 whose lower end tapers over the
// last tenth of a millimetre, united with one turn of a ridge of the
// given pitch that comes out of that end beside the circle the taper
// starts at, from the angle start about the axis: M30x0.5's first turn.
func ridgeOnRod(pitch, start float64, tol Tolerance) *SShell {
	rod := lathedProfile([]geom.Vector{{X: 0, Z: 0}, {X: 14.58, Z: 0}, {X: 14.68, Z: 0.1}, {X: 14.68, Z: 3}, {X: 0, Z: 3}}, tol)
	pts := []geom.Vector{{X: 14.5, Z: -0.42}, {X: 15, Z: -0.15}, {X: 15, Z: -0.1}, {X: 14.5, Z: 0.17}}
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: pts[0]}
	for i := range pts {
		sbls.Outer.Curves = append(sbls.Outer.Curves, SBezierFrom2(pts[i], pts[(i+1)%len(pts)]))
	}
	ridge := &SShell{Tol: tol}
	ridge.MakeFromHelicalRevolutionOf(sbls, geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{},
		start, start+2*math.Pi+0.5, 0, pitch*(1+0.5/(2*math.Pi)))
	out := &SShell{}
	out.MakeFromUnionOf(rod, ridge)
	return out
}

// TestMatchEdgesBeside unites a fine ridge with a rod it runs out of
// beside a circle, climbing less in a chord than the chord sags. The
// Boolean is right and its mesh crosses itself there; with points at the
// same places on both edges it does not, and no point that was there
// has moved. A ridge climbing steeper crosses nothing and is left be.
func TestMatchEdgesBeside(t *testing.T) {
	t.Parallel()
	cured := 0
	for _, pitch := range []float64{0.5, 3} {
		for _, start := range []float64{0.4, 0.7, 1, 1.3} {
			t.Run(fmt.Sprintf("%g from %g", pitch, start), func(t *testing.T) {
				sh := ridgeOnRod(pitch, start, Tol(0.025, 20))
				if sh.BooleanFailed {
					t.Fatal("the union failed")
				}
				was := sh.Clone()
				before := sh.Clone()
				crossed := before.meshCrosses()
				if did := sh.MatchEdgesBeside(); did != crossed {
					t.Errorf("mesh crossed %v, edges matched %v", crossed, did)
				}
				after := sh.Clone()
				if after.meshCrosses() {
					t.Error("the mesh crosses itself still")
				}
				if crossed {
					cured++
				}
				for i := range was.Curve {
					now, n := sh.Curve[i].Points, 0
					for _, p := range was.Curve[i].Points {
						for n < len(now) && now[n].P != p.P {
							n++
						}
					}
					if n == len(now) {
						t.Fatalf("curve %d lost a point it had", i)
					}
					if !crossed && len(now) != len(was.Curve[i].Points) {
						t.Errorf("curve %d has points put in for nothing", i)
					}
				}
			})
		}
	}
	if cured == 0 {
		t.Error("no union's mesh crossed itself: the test tries nothing")
	}
}
