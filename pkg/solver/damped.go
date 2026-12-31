package solver

import (
	"math"

	"github.com/telesapr/telesapr/pkg/core"
)

// Newton's step is as long as the equations, taken as straight, ask for.
// Near a place where they lose a freedom, as an arc of radius 25 whose
// ends are held 50 apart, two of them nearly say the same, and a
// difference of a hair between them asks for a step of any length: the
// sketch lands wherever that takes it, turned half round or mirrored.
// A damped solve (Levenberg and Marquardt's) takes steps that are short
// where the equations say little, and none that leaves them worse than
// it found them, so it comes to a solution near where it started. It
// takes more steps, and is asked for only where Newton's went wrong
// (System.Damped).

const (
	// maxDampedSteps bounds the steps of a damped solve, those not kept
	// included. Where the equations lose a freedom at the solution itself
	// each step only halves the way to it.
	maxDampedSteps = 100
	// firstDamping is the damping a solve starts with, for each unit of
	// what is left of the equations; a step kept divides it by
	// dampingEase and one not kept multiplies it by dampingGrow, up to
	// maxDamping, where the steps have become too short to matter.
	firstDamping = 1e-2
	dampingEase  = 5
	dampingGrow  = 8
	maxDamping   = 1e12
)

// dampedSolve is NewtonSolve by damped steps, and reports whether every
// equation came within ConvergeTolerance of zero.
func (s *System) dampedSolve() bool {
	s.mat.Bnum = make([]float64, s.mat.m)
	params := make([]*Param, s.mat.n)
	for j, h := range s.mat.param {
		params[j] = s.findParam(h)
	}
	left := s.evalEquations()
	was := make([]float64, len(params))
	damping := firstDamping
	fresh := true
	for range maxDampedSteps {
		if s.converged() {
			return true
		}
		if math.IsNaN(left) || math.IsInf(left, 0) || damping > maxDamping {
			return false
		}
		if fresh {
			s.EvalJacobian()
		}
		x := s.dampedStep(damping * left)
		for j, p := range params {
			was[j] = p.Val
			p.Val -= x[j]
		}
		if now := s.evalEquations(); now < left {
			left, fresh = now, true
			damping /= dampingEase
			continue
		}
		for j, p := range params {
			p.Val = was[j]
		}
		s.evalEquations()
		fresh = false
		damping *= dampingGrow
	}
	return s.converged()
}

// evalEquations evaluates the equations where the unknowns are, and
// returns the size of what is left of them.
func (s *System) evalEquations() float64 {
	for i, b := range s.mat.B {
		s.mat.Bnum[i] = b.Eval(nil, nil)
	}
	return residual(s.mat.Bnum)
}

// converged reports whether every equation, as last evaluated, is within
// ConvergeTolerance of zero.
func (s *System) converged() bool {
	for _, b := range s.mat.Bnum {
		if !(math.Abs(b) <= ConvergeTolerance) {
			return false
		}
	}
	return true
}

// dampedStep is the step x = S²A'(A S²A' + lambda I)⁻¹B for the Jacobian
// A evaluated now and the params' weights S. The matrix inverted is R'R
// of the QR factors of SA' with a row of √lambda under each column, which
// keeps its condition from being squared.
func (s *System) dampedStep(lambda float64) []float64 {
	a, scale := s.scaledJacobian()
	at := a.transpose()
	root := math.Sqrt(lambda)
	for c := range at.cols {
		at.idx[c] = append(at.idx[c], at.rows+c)
		at.val[c] = append(at.val[c], root)
	}
	at.rows += at.cols
	var cache matchedCache
	x := (&stepFactor{a: a, f: factorMatched(at, &cache, false), wide: true}).solve(s.mat.Bnum)
	for c := range x {
		x[c] *= scale[c]
	}
	return x
}

// scaledJacobian is the Jacobian evaluated now with its columns scaled by
// the params' weights (paramScale), and those weights.
func (s *System) scaledJacobian() (*spMat, []float64) {
	scale := make([]float64, s.mat.n)
	for c, h := range s.mat.param {
		scale[c] = s.paramScale(h)
	}
	a := s.sparseJacobian()
	for c := range a.cols {
		for k := range a.val[c] {
			a.val[c][k] *= scale[c]
		}
	}
	return a, scale
}

// paramScale weights a param for the least squares step, so that the
// solver is encouraged to make bigger changes in some params and smaller
// in others.
func (s *System) paramScale(h core.HParam) float64 {
	scale := 1.0
	if s.isDragged(h) {
		// It's least squares, so this parameter doesn't need to be all
		// that big to get a large effect.
		scale = 1 / 20.0
	}
	if w, ok := s.Scale[h]; ok {
		scale *= w
	}
	return scale
}
