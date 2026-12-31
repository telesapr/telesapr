package solver

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
)

// A damped solve converges where Newton's does, holds what it is told is
// dragged, and leaves a system already solved to the bit as it is.
func TestDampedSolve(t *testing.T) {
	t.Parallel()
	ch := makeChainDimensioned(60, false, 20)
	ch.last = ch.unknowns[11]
	ch.system().Solve(ch.g, true, false, true)
	for step := range 4 {
		ch.sk[ch.last].Val += 0.5
		s := ch.system()
		s.Damped = true
		s.Dragged = map[core.HParam]bool{ch.last: true}
		if how, _, _ := s.Solve(ch.g, true, false, false); how != core.SolveOkay {
			t.Fatalf("step %d: %v", step, how)
		}
	}
	before := snapshot(ch.sk)
	s := ch.system()
	s.Damped = true
	if how, _, _ := s.Solve(ch.g, true, false, false); how != core.SolveOkay {
		t.Fatalf("solved again: %v", how)
	}
	for h, p := range ch.sk {
		if q := before[h]; p.Val != q.Val {
			t.Errorf("param %d moved from %v to %v, though all held", h.V, q.Val, p.Val)
		}
	}
}

// Equations nothing satisfies end a damped solve unsolved, its unknown
// where the equations are nearest to holding: x² + 1 = 0 at x = 0.
func TestDampedSolveOfNoSolution(t *testing.T) {
	t.Parallel()
	x := core.HParam{V: 1}
	sk := map[core.HParam]*core.Param{x: {H: x, Val: 3}}
	s := &System{Damped: true, SK: func(h core.HParam) *core.Param { return sk[h] }}
	s.AddParam(*sk[x])
	e := core.NewParam(x)
	s.setEquations([]core.Equation{{H: core.HEquation{V: 1}, Expr: e.Times(e).Plus(core.NewConstant(1))}})
	s.WriteJacobian(0)
	if s.NewtonSolve() {
		t.Fatal("solved")
	}
	if v := s.findParam(x).Val; v < -0.1 || v > 0.1 {
		t.Errorf("ended at %v, want near 0", v)
	}
}
