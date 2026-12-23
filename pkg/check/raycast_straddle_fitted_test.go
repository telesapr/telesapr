package check_test

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// sCubic is a cubic in the ZX plane, up from the origin and bending
// towards +x and back: its tightest bend, of radius 16.27, is near its
// start, its centre of curvature on +x.
var sCubic = [4]api.Vec{api.V(0, 0, 0), api.V(0, 0, 20), api.V(30, 0, 20), api.V(30, 0, 45)}

// fittedStraddleCase sweeps a rectangle on XY, x from x0 to x1 and y
// from -3 to 3, along sCubic, twisted or held to a direction where
// asked; with corner, a line leaves the cubic's end at a sharp corner of 30°,
// so the path is swept in runs joined at it.
type fittedStraddleCase struct {
	x0, x1 float64
	twist  float64
	up     api.Vec
	corner bool
}

func (c fittedStraddleCase) build(d *api.Doc) {
	d.Edit.SetChordTolerance(0.01)
	d.Features.Sketch3D("path")
	path := []api.Entity{d.Sketch.Cubic(sCubic[0], sCubic[1], sCubic[2], sCubic[3])}
	if c.corner {
		path = append(path, d.Sketch.Line(sCubic[3], api.V(40, 0, 45+10*math.Sqrt(3))))
	}
	d.Features.SketchIn(d.Workplane("XY"), "profile")
	d.Sketch.Rect(api.V(c.x0, -3, 0), api.V(c.x1, 3, 0))
	sw := d.Features.Sweep(path, "sweep").AsSweep()
	if c.twist != 0 {
		sw.SetTwist(c.twist)
	}
	if c.up.Magnitude() > 0 {
		sw.SetSweepUp(c.up)
	}
}

// A sweep along a fitted path whose profile reaches past the centre of
// the path's curvature, so that its part beyond moves back through the
// profile's plane while the rest moves on, is refused by name, the
// problem marked where the motion runs along the plane: along a cubic,
// twisted, held to a direction, and in runs joined at a sharp corner.
// Made, the kernel fitted the profile's sides alone, which crossed one
// another: the rectangle from x 5 to 25 had a mesh of 6787 mm³ that
// failed Check Solid, where the oracle's solid is 6893, with no problem
// on the group. One on both sides of the path, 40 wide, likewise.
func TestOracleStraddlingFittedSweep(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]fittedStraddleCase{
		"one side": {x0: 5, x1: 25},
		"wide":     {x0: -20, x1: 20},
		"twisted":  {x0: 5, x1: 25, twist: 30},
		"held":     {x0: 5, x1: 25, up: api.V(0, 1, 0)},
		"runs":     {x0: 5, x1: 25, corner: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			defer func() {
				// A script's sweep that makes no solid stops the
				// script; the group keeps the problem.
				_ = recover()
				refusedAt(t, d)
			}()
			c.build(d)
		})
	}
}

// Fitted sweeps whose profile stays short of the centre of the path's
// curvature are made, sound and agreeing with the oracle: the rectangle
// from x 5 to 15 along sCubic, alone and twisted. (The oracle builds no
// runs joined at a corner; TestSweepSharpCornerBesideCubic has those.)
func TestOracleFittedSweepShortOfCentre(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]fittedStraddleCase{
		"cubic":   {x0: 5, x1: 15},
		"twisted": {x0: 5, x1: 15, twist: 30},
	} {
		if sweep.Thin() && name != "cubic" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			c.build(d)
			if p := d.Active().Problem(); p != "" {
				t.Fatalf("the kernel refused it: %s", p)
			}
			sk := d.Host().Sketch()
			if r := check.Group(sk, sk.Group(sk.ActiveGroup())); !r.Sound() {
				t.Errorf("not sound: %s", r.Summary())
			}
			if diffs := oracleOf(t, d).Diff(meshOf(d), 16, 0.05); len(diffs) != 0 {
				t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
			}
		})
	}
}
