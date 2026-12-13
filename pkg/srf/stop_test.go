package srf

import (
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
)

// TestBooleanStopped ends a Boolean, and the meshing of what it makes,
// from inside its loops at each of a few dozen moments (SShell.StopBy):
// the stop's panic comes up in the caller, and the operands, cleaned up,
// then give the Boolean they give when it was never stopped.
func TestBooleanStopped(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	a, b := lathedTube(0, 5, 0, 20, tol), crossedCylinder(4, 0.7, 45, tol)
	type ended struct{}
	// run makes and meshes a less b, ended at the stop's call number at,
	// and returns how often the stop was called.
	run := func(at int64) (out SShell, m SMesh, calls int64, wasEnded bool) {
		var n atomic.Int64
		defer func() {
			calls = n.Load()
			if r := recover(); r != nil {
				if _, ok := r.(ended); !ok {
					panic(r)
				}
				wasEnded = true
			}
		}()
		out.StopBy(func() {
			if n.Add(1) >= at {
				panic(ended{})
			}
		})
		out.MakeFromDifferenceOf(a, b)
		out.TriangulateInto(&m)
		out.StopBy(nil)
		// The handles the operands' had in the Boolean before this one.
		for i := range out.Surface {
			out.Surface[i].NewH = core.HSSurface{}
		}
		for i := range out.Curve {
			out.Curve[i].NewH = core.HSCurve{}
		}
		return out, m, 0, false
	}
	const never = 1 << 40
	want, wantMesh, calls, wasEnded := run(never)
	if wasEnded || calls < 50 {
		t.Fatalf("ended %t after %d calls of the stop, want 50 or more", wasEnded, calls)
	}
	for k := range int64(40) {
		at := 1 + k*(calls-1)/39
		if _, _, _, wasEnded := run(at); !wasEnded {
			t.Errorf("the Boolean went on past the stop's call %d of %d", at, calls)
		}
		a.CleanupAfterBoolean()
		b.CleanupAfterBoolean()
	}
	got, gotMesh, _, _ := run(never)
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotMesh, wantMesh) {
		t.Error("after the Booleans stopped, the operands make another shell")
	}
}

// TestStopGoesWithShell checks that the stop a shell was given goes to
// a copy, a clone, its pieces and a Boolean of it with another, as the
// pace does, and not to the shell it was combined with.
func TestStopGoesWithShell(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	a, b := lathedTube(0, 5, 0, 20, tol), crossedCylinder(4, 0.7, 45, tol)
	a.StopBy(func() {})
	var out, cp, both SShell
	out.MakeFromDifferenceOf(b, a)
	cp.MakeFromCopyOf(a)
	clone := a.Clone()
	both.MakeFromAssemblyOf(a, lathedTube(0, 5, 30, 40, tol))
	for name, sh := range map[string]*SShell{"Boolean": &out, "copy": &cp, "clone": &clone, "assembly": &both, "piece": both.Pieces()[1]} {
		if sh.stop == nil {
			t.Errorf("the %s has no stop", name)
		}
	}
	if b.stop != nil {
		t.Error("the other operand was given the stop")
	}
}
