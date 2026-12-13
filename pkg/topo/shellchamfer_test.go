package topo_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// cutPass is one chamfer or fillet a sweep's solid is given: the sizes at
// its uprights, the edges of its bottom and those of its top, 0 for edges
// left sharp, and a chamfer's second distance over its first, or 0.
type cutPass struct {
	flat            bool
	up, bottom, top float64
	second          float64
}

// cutPrism gives the prism sh, its top at h, the passes in turn: the solid
// and the steps that made it, or errNoFillet.
func cutPrism(t *testing.T, sh *srf.SShell, h float64, passes []cutPass) (*srf.SShell, []topo.FilletStep, error) {
	t.Helper()
	for i := range sh.Surface {
		if sh.Surface[i].Face == 0 {
			sh.Surface[i].Face = srf.FaceID(i + 1)
		}
	}
	const first = 1 << 29
	cur := sh
	var steps []topo.FilletStep
	for k, pass := range passes {
		before := cur.Clone()
		tp := build(t, &before)
		var picks []topo.FilletPick
		for e := range tp.Edges {
			if tp.Edges[e].Seam {
				continue
			}
			a, b := tp.Vertices[tp.Edges[e].V[0]].P, tp.Vertices[tp.Edges[e].V[1]].P
			size := 0.0
			switch {
			case math.Abs(a.Z-b.Z) > h/2:
				size = pass.up
			case max(a.Z, b.Z) < 1e-6:
				size = pass.bottom
			case min(a.Z, b.Z) > h-1e-6:
				size = pass.top
			}
			if size == 0 {
				continue
			}
			p := topo.FilletPick{A: a, B: b, R: size, D2: pass.second * size}
			if !tp.Straight(e) {
				p = topo.FilletPick{At: tp.Edges[e].Points[len(tp.Edges[e].Points)/2], Arc: true, R: size, D2: pass.second * size}
			}
			picks = append(picks, p)
		}
		next := before.Clone()
		if err := topo.FilletPicks(&next, picks, 1, uint32(first+k<<16), pass.flat); err != nil {
			return nil, nil, fmt.Errorf("%w: %w", errNoFillet, err)
		}
		steps = append(steps, topo.FilletStep{Before: &before, Picks: picks, Flat: pass.flat})
		cur = &next
	}
	return cur, steps, nil
}

// chamferedShell is a prism cut by passes and hollowed, open at the top.
type chamferedShell struct {
	out    *srf.SShell
	note   string
	volume float64
	// faces is the volume of the same shell made by moving the faces of
	// the finished solid (ShellSolid), 0 where that can't be, or where the
	// inside runs straight out past a chamfer.
	faces float64
}

// hollowed makes the shell and checks it: sound, and its wall, measured
// on the finished solid, no thinner than thick.
func hollowed(t *testing.T, sh *srf.SShell, h float64, passes []cutPass, thick float64) (chamferedShell, error) {
	t.Helper()
	var cs chamferedShell
	cur, steps, err := cutPrism(t, sh, h, passes)
	if err != nil {
		return cs, err
	}
	tp := build(t, steps[0].Before)
	top := srf.FaceID(0)
	for f := range tp.Faces {
		s := tp.Surface(f)
		if n := s.NormalAt(0.5, 0.5); n.Z > 0.9*n.Magnitude() {
			top = tp.Faces[f].ID
		}
	}
	const cavity = 1 << 30
	open := []srf.FaceID{top}
	runsOut := topo.RimRunsOut(cur, steps, open, thick)
	if at := build(t, cur).FacesWithID(top); !runsOut {
		if by, err := topo.ShellSolid(cur, at, thick, cavity); err == nil {
			var m srf.SMesh
			by.TriangulateInto(&m)
			cs.faces = m.CalculateVolume()
		}
	}
	if cs.out, cs.note, err = topo.ShellFilleted(cur, topo.ShellBase{}, steps, open, thick, cavity); err != nil {
		return cs, err
	}
	var all, outside srf.SMesh
	cs.out.TriangulateInto(&all)
	if rep := check.Solid(cs.out, &all); !rep.Sound() {
		return cs, fmt.Errorf("unsound: %s", rep.String())
	}
	cs.volume = all.CalculateVolume()
	// Past a sharp rim, or one whose chamfer or fillet only rounds the
	// wall's end, the wall ends; else it is measured up to the top.
	limit := h - thick
	for _, p := range passes {
		if p.flat && p.top > 0 && !runsOut {
			limit = h + 1
		}
	}
	var inside []srf.SMesh
	for i, m := range cs.out.TriangulateBySurface() {
		n := cs.out.Surface[i].NormalAt(0.5, 0.5)
		switch {
		case cs.out.Surface[i].Origin >= cavity:
			inside = append(inside, m)
		case n.Z < 0.999*n.Magnitude():
			outside.Triangles = append(outside.Triangles, m.Triangles...)
		}
	}
	for _, m := range inside {
		for j := 0; j < len(m.Triangles); j += 1 + len(m.Triangles)/40 {
			tr := &m.Triangles[j]
			p := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
			if p.Z >= limit {
				continue
			}
			if d := outside.DistanceFrom(p, 0); d < thick-max(3*cs.out.Tol.ChordTolMm(), 0.03*thick) {
				return cs, fmt.Errorf("thin: the wall measures %g at %v", d, p)
			}
		}
	}
	return cs, nil
}

// Prisms chamfered at the uprights, the bottom, the mouth, and at them
// together, at one distance and at two, alone, after a fillet and before
// one, by distances from those the thickness eats to well over it. None
// may come out unsound or thin, nor unlike the shell made of the finished
// solid's own faces where that can be made. Of the 2580 solids the kernel
// can cut, 2424 are hollowed, 206 of them thicker than asked at a corner,
// as their note tells, and 156 refused by name: 67 at corners whose
// chamfers can't keep the wall, 80 whose chamfer inside is too wide for a
// rounded corner, 9 for an edge too short.
func TestShellChamferedSweep(t *testing.T) {
	t.Parallel()
	tol := srf.Tol(0.03, 1000)
	const h = 20.0
	v := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	prismOf := func(pts ...geom.Vector) *srf.SShell {
		sh := &srf.SShell{Tol: tol}
		sh.MakePrism(pts, geom.Vector{}, geom.Vector{Z: h}, core.NewRGBA(100, 100, 100, 255))
		return sh
	}
	shapes := map[string]func() *srf.SShell{
		"box":         func() *srf.SShell { return prismOf(v(0, 0), v(40, 0), v(40, 30), v(0, 30)) },
		"wedge":       func() *srf.SShell { return prismOf(v(0, 0), v(40, 0), v(12, 30)) },
		"ell":         func() *srf.SShell { return prismOf(v(0, 0), v(40, 0), v(40, 18), v(20, 18), v(20, 36), v(0, 36)) },
		"hexagon":     func() *srf.SShell { return prismOf(regular(6, 22)...) },
		"rounded box": func() *srf.SShell { return roundedBox(40, 30, 7, h, tol) },
		"cylinder":    func() *srf.SShell { return cylinder(16, h, tol) },
	}
	hows := map[string]func(d, second float64) []cutPass{
		"uprights":          func(d, s float64) []cutPass { return []cutPass{{flat: true, up: d, second: s}} },
		"bottom":            func(d, s float64) []cutPass { return []cutPass{{flat: true, bottom: d, second: s}} },
		"mouth":             func(d, s float64) []cutPass { return []cutPass{{flat: true, top: d, second: s}} },
		"ends":              func(d, s float64) []cutPass { return []cutPass{{flat: true, bottom: d, top: d, second: s}} },
		"all":               func(d, s float64) []cutPass { return []cutPass{{flat: true, up: d, bottom: d, top: d, second: s}} },
		"all but the mouth": func(d, s float64) []cutPass { return []cutPass{{flat: true, up: d, bottom: d, second: s}} },
		"rounded uprights, then ends": func(d, s float64) []cutPass {
			return []cutPass{{up: 4}, {flat: true, bottom: d, top: d, second: s}}
		},
		"uprights, then rounded bottom": func(d, s float64) []cutPass {
			return []cutPass{{flat: true, up: d, second: s}, {bottom: 1.5}}
		},
	}
	axis := sweep.Axis{Name: "how"}
	for _, how := range []string{"uprights", "bottom", "mouth", "ends", "all", "all but the mouth", "rounded uprights, then ends", "uprights, then rounded bottom"} {
		axis.Values = append(axis.Values, how)
	}
	var made, thicker, byFaces, refused atomic.Int32
	sweep.Grid{
		Axes: []sweep.Axis{
			{Name: "shape", Values: []any{"box", "wedge", "ell", "hexagon", "rounded box", "cylinder"}},
			axis,
			sweep.Floats("d", 0.3, 0.7, 1.1, 1.9, 3, 4.5),
			sweep.Floats("second", 0, 0.5, 1.8),
			sweep.Floats("thick", 0.5, 1, 2, 3),
		},
		MaxFailRate: 0.0452,
		Sample:      40,
	}.Run(func(p sweep.Point) error {
		shape, how := p.String("shape"), p.String("how")
		if (shape == "rounded box" || shape == "cylinder") && how != "bottom" && how != "mouth" && how != "ends" {
			return nil
		}
		cs, err := hollowed(t, shapes[shape](), h, hows[how](p.Float("d"), p.Float("second")), p.Float("thick"))
		switch {
		case errors.Is(err, errNoFillet):
			return nil
		case err != nil && (strings.HasPrefix(err.Error(), "unsound") || strings.HasPrefix(err.Error(), "thin")):
			t.Errorf("%v: %v", p, err)
		case err != nil && cs.faces != 0:
			byFaces.Add(1)
			return nil
		case err != nil:
			refused.Add(1)
			t.Logf("%v: %v", p, err)
			return err
		case cs.faces != 0 && cs.note == "" && math.Abs(cs.volume-cs.faces) > 4e-3*cs.faces:
			t.Errorf("%v: volume %g, by the solid's faces %g; note %q", p, cs.volume, cs.faces, cs.note)
		}
		made.Add(1)
		if cs.note != "" {
			thicker.Add(1)
		}
		return nil
	}).Require(t)
	t.Logf("made %d, %d of them thicker in places; made by the solid's faces only %d; refused %d",
		made.Load(), thicker.Load(), byFaces.Load(), refused.Load())
}
