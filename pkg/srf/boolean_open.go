package srf

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// trimsOpen reports whether s's faces do not close: whether some curve is
// the edge of more of them one way along than the other. In a closed
// solid every stretch of an edge bounds one face each way, however the
// two split it, so the trims of a curve, taken as arrows, add to nothing.
// It reads no more than the trims' ends, a thousandth of the time meshing
// the solid to tell takes (meshUnsound).
func (s *SShell) trimsOpen() bool {
	type run struct {
		along geom.Vector
		// whole is the trims all the way round a closed curve, which add
		// nothing to along, less those the other way.
		whole int
	}
	runs := make(map[core.HSCurve]run, len(s.Curve))
	for i := range s.Surface {
		for _, t := range s.Surface[i].Trim {
			r := runs[t.Curve]
			r.along = r.along.Plus(t.FinishP.Minus(t.StartP))
			if t.StartP.Equals(t.FinishP) {
				if t.Backwards {
					r.whole--
				} else {
					r.whole++
				}
			}
			runs[t.Curve] = r
		}
	}
	for _, r := range runs {
		if r.whole != 0 || r.along.Magnitude() > splitEndTol {
			return true
		}
	}
	return false
}

// retryOpen looks at s, the Boolean of a and b, where no faces of the two
// were found nearer than the chord tolerance (snapBetween, which knows
// round ones). They can be all the same: an M9x0.75 screw and its nut are
// clear by less than a tenth of a millimetre, and at a tolerance of 0.125
// the chords of one's crest pass through the other's flank. Cut there, the
// faces' outlines closed, whole flanks kept on one side and their
// neighbours dropped: a solid that isn't closed, of a Boolean that did not
// fail. Two solids that cross at a grazing angle, or whose edges meet
// within the tolerance, fail outright. And where two faces lie so near each
// other that only their tangent planes or their exact curves tell where they
// cross (grazes), the trims are right and the meshes on them may cross. So a
// Boolean that is open, or failed, or grazes and has such a mesh, is made
// again at half the chord tolerance and at a quarter (retryFiner). Where neither is sound, it fails: nothing in regeneration
// meshes the solid to tell. Where a or b was unsound itself, as an
// assembly whose parts stand in each other, s is left as it is, the fault
// not being this Boolean's.
func (s *SShell) retryOpen(a, b *SShell, op SurfaceCombineAs) {
	if !s.BooleanFailed && (!s.trimsOpen() && !s.grazes || !s.meshUnsound()) {
		return
	}
	if a.meshUnsound() || b.meshUnsound() {
		return
	}
	if !s.retryFiner(a, b, s.Tol.ChordTolMm(), op) {
		s.BooleanFailed = true
	}
}
