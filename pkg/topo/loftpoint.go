package topo

import (
	"errors"
	"fmt"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// MakePointedLoft is the shell of the straight loft from closed loop a to
// the point tip: over each curve of the loop the lines from it to the tip,
// a triangle over a line and a cone over any other curve. The loop's plane
// closes the one end and the faces meet at the tip in the other. The faces
// get origins from origin up, the cap's first, and color.
func MakePointedLoft(a []srf.SBezier, tip geom.Vector, color core.RGBA, origin uint32, tol srf.Tolerance) (*srf.SShell, error) {
	if err := checkLoop(a); err != nil {
		return nil, err
	}
	n := newell(a)
	if n.Magnitude() == 0 {
		return nil, errors.New("the profile encloses no area")
	}
	height := tip.Minus(a[0].Start()).Dot(n.WithMagnitude(1))
	if height > -geom.LengthEps && height < geom.LengthEps {
		return nil, errors.New("the point lies in the plane of the profile")
	}
	// Counter-clockwise about the way to the tip, as MakeRuledLoft.
	if height < 0 {
		a = reverseLoop(a)
		n = n.ScaledBy(-1)
	}
	sh := &srf.SShell{Tol: tol}
	next := origin
	add := func(s srf.SSurface, loop []srf.SBezier) error {
		s.Color = color
		s.Origin = next
		next++
		_, err := AddFace(sh, s, [][]srf.SBezier{loop})
		return err
	}
	if err := add(capPlane(a, n.ScaledBy(-1)), a); err != nil {
		return nil, err
	}
	for i := range a {
		up := srf.SBezierFrom2(a[i].Finish(), tip)
		down := srf.SBezierFrom2(tip, a[i].Start())
		if err := add(conePatch(a[i], tip), []srf.SBezier{a[i], up, down}); err != nil {
			return nil, err
		}
	}
	t, err := Build(sh)
	if err != nil {
		return nil, err
	}
	if probs := t.Validate(); len(probs) > 0 {
		return nil, fmt.Errorf("the loft's surface is not closed: %s", probs[0].Msg)
	}
	return sh, nil
}

// conePatch is the surface of the lines from curve a to tip: a plane over
// a line, and else a cone, u from the tip at 0 to the curve at 1, its side
// at the tip folded to that point with the weights of the curve, so that
// the lines run evenly.
func conePatch(a srf.SBezier, tip geom.Vector) srf.SSurface {
	if a.Degree == 1 {
		tri := []geom.Vector{a.Start(), a.Finish(), tip}
		return planeOver(tri, newellOf(tri))
	}
	s := srf.SSurface{DegM: 1, DegN: a.Degree}
	for j := 0; j <= a.Degree; j++ {
		s.Ctrl[0][j], s.Weight[0][j] = tip, a.Weight[j]
		s.Ctrl[1][j], s.Weight[1][j] = a.Ctrl[j], a.Weight[j]
	}
	return s
}
