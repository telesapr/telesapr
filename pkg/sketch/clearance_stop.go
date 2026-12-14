package sketch

import (
	"context"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
)

// The checks of the gaps and of the walls that can be stopped, as the
// check for interfering parts (interference_stop.go) can: the parts'
// shells and meshes carry a stop (srf.SShell.StopBy,
// srf.NewMeshTreeBy), which the loops of their triangulation, the
// search for the nearest points of two meshes and the following of
// points onto surfaces call, and the rays of a wall check call between
// two triangles. Where it ends the check, it panics, and untilDone
// recovers it in one place.

// clearanceCheck is a check of the gaps as it goes: what is found so
// far, and how many of the pairs of parts are done.
type clearanceCheck struct {
	found       []Clearance
	pairs, done int
}

// ClearancesStopped is the error of a check of gaps that was stopped:
// Done of Pairs, the pairs of parts, were compared. Pairs is 0 where it
// was stopped before it had the parts.
type ClearancesStopped struct {
	Done, Pairs int
	// Cause is why the check's context was done.
	Cause error
}

func (e *ClearancesStopped) Error() string {
	if e.Pairs == 0 {
		return fmt.Sprintf("the clearance check was stopped before it compared any parts: %v", e.Cause)
	}
	return fmt.Sprintf("the clearance check was stopped with %d of %d pairs of parts checked: %v", e.Done, e.Pairs, e.Cause)
}

func (e *ClearancesStopped) Unwrap() error { return e.Cause }

// ClearancesContext is Clearances that ends soon after ctx is done, also
// inside the meshing of a part, the search for the nearest points of two
// meshes and the following of them onto the surfaces, and gives the
// processors back. It then returns the gaps found so far, the nearest
// first, and a ClearancesStopped that unwraps to the context's cause.
// A partial result proves nothing about the rest: a pair that is not
// listed may be nearer than any that is, so the nearest gap found is not
// the nearest gap. Not stopped, the result is Clearances'. The sketch is
// as it was.
func (sk *Sketch) ClearancesContext(ctx context.Context, upTo core.HGroup, below float64) ([]Clearance, error) {
	return sk.clearancesContext(ctx, upTo, below, false)
}

// ClearancesWithinContext is ClearancesWithin that can be stopped, as
// ClearancesContext is, and with the same limits on what a stopped
// result tells.
func (sk *Sketch) ClearancesWithinContext(ctx context.Context, upTo core.HGroup, below float64) ([]Clearance, error) {
	return sk.clearancesContext(ctx, upTo, below, true)
}

func (sk *Sketch) clearancesContext(ctx context.Context, upTo core.HGroup, below float64, bySolid bool) ([]Clearance, error) {
	ck := &clearanceCheck{}
	if untilDone(ctx, func(stop func()) { ck.run(sk, upTo, below, bySolid, stop) }) {
		return ck.found, nil
	}
	sk.cleanAfterStop()
	return ck.found, &ClearancesStopped{Done: ck.done, Pairs: ck.pairs, Cause: context.Cause(ctx)}
}

// wallCheck is a check of walls as it goes: how many parts there are,
// and how many were measured to their end.
type wallCheck struct{ parts, done int }

// WallThicknessStopped is the error of a wall check that was stopped:
// Done of Parts, the solids measured, were measured to their end; the
// one stopped in the middle of, if any, is in the report as far as it
// came, by its Samples. Parts is 0 where it was stopped before it had
// the parts.
type WallThicknessStopped struct {
	Done, Parts int
	// Samples is how many points had been measured.
	Samples int
	// Cause is why the check's context was done.
	Cause error
}

func (e *WallThicknessStopped) Error() string {
	if e.Parts == 0 {
		return fmt.Sprintf("the wall check was stopped before it measured anything: %v", e.Cause)
	}
	return fmt.Sprintf("the wall check was stopped with %d of %d solids measured to their end and %d points in all: %v", e.Done, e.Parts, e.Samples, e.Cause)
}

func (e *WallThicknessStopped) Unwrap() error { return e.Cause }

// WallThicknessContext is WallThickness that ends soon after ctx is done,
// also inside the meshing of a part and between two rays, and gives the
// processors back. It then returns the report of what was measured so
// far and a WallThicknessStopped that unwraps to the context's cause.
// A partial report proves nothing about the rest of the walls: its
// Thinnest is the thinnest of the points measured, not of the model's,
// and a model with no point listed in Thin may have one thinner than
// below all the same. The points measured before a stop are those of the
// mesh, not followed onto the surfaces. Not stopped, the result is
// WallThickness's. The sketch is as it was.
func (sk *Sketch) WallThicknessContext(ctx context.Context, upTo core.HGroup, below float64) (WallReport, error) {
	r := WallReport{Thinnest: ThinSpot{Thickness: math.Inf(1)}}
	ck := &wallCheck{}
	var err error
	if untilDone(ctx, func(stop func()) { err = r.run(sk, upTo, below, stop, ck) }) {
		if err != nil {
			return WallReport{}, err
		}
		return r, nil
	}
	sk.cleanAfterStop()
	return r, &WallThicknessStopped{Done: ck.done, Parts: ck.parts, Samples: r.Samples, Cause: context.Cause(ctx)}
}

// cleanAfterStop clears what the Booleans, triangulations and searches
// of a check that was stopped left in the surfaces of the groups'
// shells, which the check's copies of them share.
func (sk *Sketch) cleanAfterStop() {
	for _, hg := range sk.GroupOrder {
		if g := sk.Group(hg); g != nil {
			g.ThisShell.CleanupAfterBoolean()
			g.RunningShell.CleanupAfterBoolean()
		}
	}
}
