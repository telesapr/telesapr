package topo_test

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// arcIn is the arc of less than half a turn from a to b about c, in the
// XZ plane.
func arcIn(a, b, c geom.Vector) srf.SBezier {
	u, w := a.Minus(c), b.Minus(c)
	half := math.Acos(u.Dot(w)/(u.Magnitude()*w.Magnitude())) / 2
	sb := srf.SBezierFrom3(a, c.Plus(u.Plus(w).WithMagnitude(u.Magnitude()/math.Cos(half))), b)
	sb.Weight[1] = math.Cos(half)
	return sb
}

// ballAndRod is a solid turned about the z axis whose outline has a
// corner p between a cylinder of radius 4 and a ball of radius 6 about
// the origin, with the direction along the cylinder into its face there:
// a rod ending in a dome, a rod standing on a ball, and a ball with a
// hole bored through it.
func ballAndRod(shape string, tol srf.Tolerance) (sh *srf.SShell, p geom.Vector, up float64) {
	z := math.Sqrt(36 - 16)
	p = v(4, 0, z)
	line := srf.SBezierFrom2
	var cs []srf.SBezier
	switch shape {
	case "dome":
		cs = []srf.SBezier{line(v(0, 0, -6), v(4, 0, -6)), line(v(4, 0, -6), p), arcIn(p, v(0, 0, 6), v(0, 0, 0)),
			line(v(0, 0, 6), v(0, 0, -6))}
		up = -1
	case "rod":
		cs = []srf.SBezier{arcIn(v(0, 0, -6), v(6, 0, 0), v(0, 0, 0)), arcIn(v(6, 0, 0), p, v(0, 0, 0)),
			line(p, v(4, 0, 12)), line(v(4, 0, 12), v(0, 0, 12)), line(v(0, 0, 12), v(0, 0, -6))}
		up = 1
	case "bore":
		cs = []srf.SBezier{arcIn(v(4, 0, -z), v(6, 0, 0), v(0, 0, 0)), arcIn(v(6, 0, 0), p, v(0, 0, 0)), line(p, v(4, 0, -z))}
		up = -1
	}
	sh = &srf.SShell{Tol: tol}
	ls := srf.SBezierLoopSet{Normal: v(0, 1, 0)}
	ls.Outer.Curves = cs
	sh.MakeFromRevolutionOf(&ls, v(0, 0, 0), v(0, 0, 1), core.NewRGBA(100, 100, 100, 255), nil)
	nameFaces(sh)
	return sh, p, up
}

// rodFace and otherFace are the identities nameFaces gives.
const rodFace, otherFace srf.FaceID = 7, 8

// nameFaces gives the faces of a shell turned about z that stand
// upright, the cylinder's, the identity rodFace, and all others otherFace.
func nameFaces(sh *srf.SShell) {
	for i := range sh.Surface {
		s := &sh.Surface[i]
		s.Face = otherFace
		if math.Abs(s.NormalAt(0.5, 0.5).WithMagnitude(1).Z) < 1e-9 && math.Abs(s.NormalAt(0.5, 0.1).WithMagnitude(1).Z) < 1e-9 &&
			math.Abs(s.NormalAt(0.1, 0.5).WithMagnitude(1).Z) < 1e-9 {
			s.Face = rodFace
		}
	}
}

// ballAndRodCut is what a chamfer of ballAndRod's corner p takes or
// puts: by Green's theorem, π∮r²dz round the region between the edge,
// the point rod along the cylinder from it, the point of the ball at the
// distance ball from it, and the ball's own arc back.
func ballAndRodCut(p geom.Vector, up float64, shape string, rod, ball float64) float64 {
	// The ball's point: at the chord ball from p, over the angle
	// 2·asin(ball/12), towards the pole under a dome, else the equator.
	a0 := math.Atan2(p.Z, p.X)
	da := 2 * math.Asin(ball/12)
	if shape != "dome" {
		da = -da
	}
	q := func(a float64) (r, z float64) { return 6 * math.Cos(a), 6 * math.Sin(a) }
	// ∫r²dz along a line is dz(r0² + r0r1 + r1²)/3.
	line := func(r0, z0, r1, z1 float64) float64 { return (z1 - z0) * (r0*r0 + r0*r1 + r1*r1) / 3 }
	qr, qz := q(a0 + da)
	sum := line(p.X, p.Z, p.X, p.Z+up*rod) + line(p.X, p.Z+up*rod, qr, qz)
	// Along the arc back to p: ∫216cos³a da.
	anti := func(a float64) float64 { return 216 * (math.Sin(a) - math.Pow(math.Sin(a), 3)/3) }
	sum += anti(a0) - anti(a0+da)
	return math.Abs(math.Pi * sum)
}

// A chamfer of two distances on an edge only the rolling ball cuts: the
// circle where a cylinder meets a ball, convex (a domed rod's, a bored
// ball's) and concave (a rod on a ball). The chamfer is the cone between
// the circles at the first distance along the first face and the second
// along the other, each measured from the edge straight to the circle,
// as one distance is on both. The second distance was ignored there,
// with nothing said, until 2026-12-14.
func TestChamferTwoRollingCoaxial(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Parallel: true,
		Axes: []sweep.Axis{
			sweep.Strings("shape", "dome", "rod", "bore"),
			sweep.Floats("rod", 0.3, 1, 2.5),
			sweep.Floats("ball", 0.3, 1, 2.5),
			sweep.Floats("tol", 0.02, 0.005, 0.001),
		},
		Sample: 27,
	}.Run(func(pt sweep.Point) error {
		shape, rod, ball := pt.String("shape"), pt.Float("rod"), pt.Float("ball")
		sh, p, up := ballAndRod(shape, fine(pt.Float("tol")))
		before := surfaceVolume(t, sh)
		at := v(p.X*math.Sqrt2/2, p.X*math.Sqrt2/2, p.Z)
		// Either face's distance first.
		pick := topo.FilletPick{At: at, Arc: true, R: rod, D2: ball, First: rodFace}
		if rod > ball {
			pick = topo.FilletPick{At: at, Arc: true, R: ball, D2: rod, First: otherFace}
		}
		err := topo.FilletPicks(sh, []topo.FilletPick{pick}, 1, 1<<30, true)
		if err != nil {
			return err
		}
		if err := soundErr(sh); err != nil {
			return err
		}
		got, want := math.Abs(surfaceVolume(t, sh)-before), ballAndRodCut(p, up, shape, rod, ball)
		// Within a tenth of the chord tolerance over the chamfer's width.
		if math.Abs(got-want) > 0.1*pt.Float("tol")*2*math.Pi*p.X*(rod+ball) {
			return fmt.Errorf("took %.6f, want %.6f (%.2g off)", got, want, got/want-1)
		}
		return nil
	}).Require(t)
}

// soundErr is why sh meshed is no sound solid, or nil.
func soundErr(sh *srf.SShell) error {
	var m srf.SMesh
	sh.TriangulateInto(&m)
	if rep := check.Solid(sh, &m); !rep.Sound() {
		return fmt.Errorf("unsound: %s", rep.String())
	}
	return nil
}

// nameLying gives the faces of sh that lie flatter than they stand the
// identity 1, and those that stand 2.
func nameLying(sh *srf.SShell) {
	for i := range sh.Surface {
		s := &sh.Surface[i]
		s.Face = 2
		if math.Abs(s.NormalAt(0.5, 0.5).WithMagnitude(1).Z) > 0.5 {
			s.Face = 1
		}
	}
}

// lyingAndWall are picks with d's distances, pick i's on the face that
// lies (nameLying) and on its wall.
func lyingAndWall(picks []topo.FilletPick, d [][2]float64) []topo.FilletPick {
	for i := range picks {
		picks[i].R, picks[i].D2, picks[i].First = d[i][0], d[i][1], 1
	}
	return picks
}

// Chamfers of two distances of a flat pocket's rim, alone and meeting at
// its inside corners, by the rolling ball: along each edge half the
// product of its distances, and at a corner what both chamfers, carried
// past the crease, take away, ∫ab dh, a and b how far each reaches past
// its wall at the depth h. Edges whose distances differ meet in a kinked
// mitre, the one that reaches deeper down its own wall as the larger
// (creaseSize), whichever reaches further across the top.
func TestChamferTwoRollingPocketRim(t *testing.T) {
	t.Parallel()
	const n = 4
	rim := [n]topo.FilletPick{
		{A: v(10, 10, 20), B: v(30, 10, 20)}, {A: v(30, 10, 20), B: v(30, 20, 20)},
		{A: v(30, 20, 20), B: v(10, 20, 20)}, {A: v(10, 20, 20), B: v(10, 10, 20)},
	}
	long := [n]float64{20, 10, 20, 10}
	// corner is ∫(a0 - a0/a1 h)(b0 - b0/b1 h) dh down to the shallower.
	corner := func(a, b [2]float64) float64 {
		h := min(a[1], b[1])
		return a[0] * b[0] * (h - h*h/2*(1/a[1]+1/b[1]) + h*h*h/(3*a[1]*b[1]))
	}
	for _, d := range [][][2]float64{
		{{1, 2}},
		{{1, 2}, {1, 2}},
		{{2, 1}, {2, 1}},
		{{1, 2}, {2, 2}},
		{{1, 2}, {2, 1}},
		{{2, 1}, {1, 2}},
		{{3, 0.5}, {0.5, 3}},
		{{0.3, 4}, {4, 0.3}},
		{{1, 2}, {2, 1}, {1, 0.5}},
		{{1, 2}, {1, 2}, {1, 2}, {1, 2}},
		{{1, 2}, {2, 1}, {1.5, 3}, {0.5, 1.2}},
		{{1, 2}, {2, 2}, {1.5, 2}, {0.5, 2}},
	} {
		for _, tol := range []float64{0.02, 0.001} {
			t.Run(fmt.Sprintf("%v at %g", d, tol), func(t *testing.T) {
				t.Parallel()
				sh := pocketed(srf.Tol(tol, 20))
				nameLying(sh)
				want := 0.0
				for i := range d {
					want += long[i] * d[i][0] * d[i][1] / 2
					if i+1 < len(d) || len(d) == n {
						want += corner(d[i], d[(i+1)%n])
					}
				}
				picks := lyingAndWall(slices.Clone(rim[:len(d)]), d)
				if err := topo.FilletPicks(sh, picks, 1, 1<<30, true); err != nil {
					t.Fatal(err)
				}
				if got := 40*30*20 - 20*10*12 - sound(t, sh); math.Abs(got-want) > 1e-6*want {
					t.Errorf("took %.6f, want %.6f", got, want)
				}
			})
		}
	}
}

// lensInset is the area of the lens of lensCubics left inside its two
// sides moved in by a0 and a1, each carried on past its ends along its
// tangents, as a chamfer's edge is.
func lensInset(a0, a1 float64) float64 {
	side := func(c [4]geom.Vector, a float64) (xs, ys []float64) {
		const n = 2000
		sb := srf.SBezierFrom4(c[0], c[1], c[2], c[3])
		put := func(p, d geom.Vector) {
			q := p.Plus(v(-d.Y, d.X, 0).WithMagnitude(a))
			xs, ys = append(xs, q.X), append(ys, q.Y)
		}
		d0, d1 := c[1].Minus(c[0]), c[3].Minus(c[2])
		put(c[0].Minus(d0.WithMagnitude(10)), d0)
		for i := range n + 1 {
			s := float64(i) / n
			put(sb.PointAt(s), sb.TangentAt(s))
		}
		put(c[3].Plus(d1.WithMagnitude(10)), d1)
		if xs[0] > xs[len(xs)-1] {
			slices.Reverse(xs)
			slices.Reverse(ys)
		}
		return xs, ys
	}
	at := func(xs, ys []float64, x float64) float64 {
		i, _ := slices.BinarySearch(xs, x)
		return ys[i-1] + (x-xs[i-1])/(xs[i]-xs[i-1])*(ys[i]-ys[i-1])
	}
	lens := lensCubics()
	x0, y0 := side(lens[0], a0)
	x1, y1 := side(lens[1], a1)
	const n = 4000
	sum := 0.0
	for i := range n {
		x := 20 * (float64(i) + 0.5) / n
		sum += max(0, at(x1, y1, x)-at(x0, y0, x))
	}
	return sum * 20 / n
}

// Chamfers of two distances of the two chains round the top of a lens,
// mitred at its sharp uprights: at each height the solid is the outline
// with either side moved in by how far its chamfer reaches there.
func TestChamferTwoRollingLens(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("rolling-ball chamfers of several distances, slow")
	}
	full := lensInset(0, 0)
	for _, d := range sweep.Pick([][][2]float64{
		{{1, 0.5}, {0.5, 1}},
		{{0.5, 1}, {0.5, 1}},
		{{1, 0.5}, {1, 0.5}},
		{{0.5, 1.5}, {1.5, 1.5}},
		{{2, 0.5}, {0.5, 2}},
	}, 0) {
		for _, tol := range []float64{0.02, 0.005} {
			t.Run(fmt.Sprintf("%v at %g", d, tol), func(t *testing.T) {
				t.Parallel()
				sh := cubicPrism(lensCubics(), fine(tol))
				nameLying(sh)
				before := surfaceVolume(t, sh)
				reach := func(e [2]float64, h float64) float64 { return max(0, e[0]*(1-h/e[1])) }
				const n = 200
				deep, want := max(d[0][1], d[1][1]), 0.0
				for i := range n {
					h := (float64(i) + 0.5) / n * deep
					want += (full - lensInset(reach(d[0], h), reach(d[1], h))) * deep / n
				}
				if err := topo.FilletPicks(sh, lyingAndWall(topPicks(lensCubics()), d), 1, 1<<30, true); err != nil {
					t.Fatal(err)
				}
				sound(t, sh)
				if got := before - surfaceVolume(t, sh); math.Abs(got-want) > 2e-4*want {
					t.Errorf("took %.6f, want %.6f (%.2g off)", got, want, got/want-1)
				}
			})
		}
	}
}

// Chamfers of two distances of two edges of the rim of a pocket in a
// cone, which meet at its inside corner at two depths, against
// OpenCASCADE's of the same edges and distances (Part::Chamfer with two
// distances an edge, 2026-12-14).
func TestChamferTwoRollingDish(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("rolling-ball chamfers of two distances of a pocket's rim in a cone, slow")
	}
	for _, c := range sweep.Pick([]struct {
		d   [][2]float64
		occ float64
	}{
		{[][2]float64{{1, 2}, {2, 1}}, 35.647050},
		{[][2]float64{{2, 1}, {1, 2}}, 35.866625},
		{[][2]float64{{1, 1}, {2, 1}}, 29.809740},
		{[][2]float64{{2, 1}, {1, 1}}, 23.830390},
		{[][2]float64{{1, 2}, {1, 1}}, 23.613748},
		{[][2]float64{{1, 1}, {1, 2}}, 29.818507},
		{[][2]float64{{1.5, 0.5}, {0.5, 1.5}}, 13.334342},
		{[][2]float64{{0.5, 1.5}, {1.5, 1.5}}, 31.239717},
	}, 4) {
		t.Run(fmt.Sprint(c.d), func(t *testing.T) {
			t.Parallel()
			sh := dishPocket(fine(0.01))
			nameLying(sh)
			if err := topo.FilletPicks(sh, lyingAndWall(dishRim("x+", "y+"), c.d), 1, 1<<30, true); err != nil {
				t.Fatal(err)
			}
			sound(t, sh)
			// Within 0.1%: at 0.002 mm they lie within 0.013%.
			if took := dishVolume() - surfaceVolume(t, sh); math.Abs(took-c.occ) > 1e-3*c.occ {
				t.Errorf("took %.6f, OpenCASCADE %.6f", took, c.occ)
			}
		})
	}
}

// The four arcs of one circle picked together are chamfered as the
// circle is, at their two distances; arcs picked at distances that
// differ, or on the other face, or rounded at two radii, are refused:
// the circle took the first pick's, with nothing said.
func TestChamferTwoRollingOneChain(t *testing.T) {
	t.Parallel()
	arcs := func(change func(i int, p *topo.FilletPick)) []topo.FilletPick {
		var out []topo.FilletPick
		for i := range 4 {
			s, c := math.Sincos(math.Pi * (0.25 + 0.5*float64(i)))
			p := topo.FilletPick{At: v(4*c, 4*s, math.Sqrt(20)), Arc: true, R: 1, D2: 2, First: rodFace}
			change(i, &p)
			out = append(out, p)
		}
		return out
	}
	for name, c := range map[string]struct {
		change func(i int, p *topo.FilletPick)
		flat   bool
		want   string
	}{
		"alike":        {func(int, *topo.FilletPick) {}, true, ""},
		"turned round": {func(i int, p *topo.FilletPick) { p.R, p.D2, p.First = 2, 1, otherFace }, true, ""},
		"one other": {func(i int, p *topo.FilletPick) {
			if i == 2 {
				p.D2 = 1.5
			}
		}, true, "other distances on its faces"},
		"one swapped": {func(i int, p *topo.FilletPick) {
			if i == 2 {
				p.First = otherFace
			}
		}, true, "other distances on its faces"},
		"two radii": {func(i int, p *topo.FilletPick) {
			p.D2 = 0
			if i == 2 {
				p.R = 1.5
			}
		}, false, "another radius"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sh, p, up := ballAndRod("dome", fine(0.01))
			before := surfaceVolume(t, sh)
			err := topo.FilletPicks(sh, arcs(c.change), 1, 1<<30, c.flat)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("%v, want a refusal of %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			sound(t, sh)
			got, want := before-surfaceVolume(t, sh), ballAndRodCut(p, up, "dome", 1, 2)
			if math.Abs(got-want) > 2e-3*want {
				t.Errorf("took %.6f, want %.6f", got, want)
			}
		})
	}
}
