package srf

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// TestChordBesideItsArc cuts a disc by a triangle with two corners on its
// rim, at chord tolerances the side between them lies within of the rim:
// rim and side then have a chord with the same two ends (partTwins). It
// makes the Boolean once, at the tolerance asked for: MakeFromBoolean
// makes a failed one again at finer ones, where the rim has points between.
func TestChordBesideItsArc(t *testing.T) {
	t.Parallel()
	v := func(x, y, z float64) geom.Vector { return geom.Vector{X: x, Y: y, Z: z} }
	const r, high = 23.5, 10
	for _, turn := range []float64{0.1, 0.1704, 0.25, 0.4} {
		for _, chord := range []float64{0.2, 0.3, 0.4, 0.5, 0.9} {
			for _, op := range []SurfaceCombineAs{SurfaceUnion, SurfaceDiff, SurfaceInter} {
				tol := Tol(chord, 200)
				disc := extrudedCurves(circleCurves(v(0, 0, 0), v(1, 0, 0), v(0, 1, 0), r), v(0, 0, 0), v(0, 0, high), tol)
				prism := extrudedCurves(polylineCurves(v(19.5, 0, 0), v(r, 0, 0), v(r*math.Cos(turn), r*math.Sin(turn), 0)),
					v(0, 0, 0), v(0, 0, 1.5*high), tol)
				out := SShell{Tol: tol}
				out.makeBoolean(disc, prism, op)
				got, sound := soundVolume(&out)
				if out.BooleanFailed || !sound {
					t.Errorf("turn %g at %g, %v: %v", turn, chord, op, errUnsound(out.BooleanFailed))
					continue
				}
				// The rim's chords lose up to the tolerance all round.
				shared := (r - 19.5) * r * math.Sin(turn) / 2 * high
				whole := math.Pi * r * r * high
				want := map[SurfaceCombineAs]float64{
					SurfaceUnion: whole + shared/2, SurfaceDiff: whole - shared, SurfaceInter: shared,
				}[op]
				lost := 2 * math.Pi * r * high * chord
				if op == SurfaceInter {
					lost = 0
				}
				if got > want+1e-3 || got < want-lost-1e-3 {
					t.Errorf("turn %g at %g, %v: volume %g, want %g to %g", turn, chord, op, got, want-lost, want)
				}
			}
		}
	}
}
