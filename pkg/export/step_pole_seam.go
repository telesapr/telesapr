package export

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// The seam of a sheet that closes round (its grid's ClosedU), and the
// runs along it that a face of the sheet written as one surface takes:
// between two loops that go round it (seamLoops), and from a loop out
// to a pole the face holds and back (poleSeams).

// crossings are the curves of loop l that start where it passes from
// the grid's last column of patches to the first, or back: where it
// crosses the seam. False where the grid has too few columns to tell
// which way a loop passes between two.
func (sh *stepSheet) crossings(l stepLoop) ([]int, bool) {
	ni := 0
	for _, c := range sh.grid.Cells {
		ni = max(ni, c.I+1)
	}
	if ni < 3 {
		return nil, false
	}
	var at []int
	for k := range l.cols {
		prev := l.cols[(k+len(l.cols)-1)%len(l.cols)]
		if d := l.cols[k] - prev; d == ni-1 || d == 1-ni {
			at = append(at, k)
		}
	}
	return at, true
}

// seam is the sheet's seam: the sides at u = 0 of the first column's
// patches, from v = 0 up.
func (sh *stepSheet) seam() ([]srf.SBezier, bool) {
	ps, err := sh.grid.Surface.Patches()
	if err != nil || len(ps) == 0 {
		return nil, false
	}
	var seam []srf.SBezier
	for j := range ps[0] {
		seam = append(seam, ps[0][j].EdgeCurve(3))
	}
	return seam, true
}

// seamAlong is where along the seam a point is: its piece and
// parameter, as one number, piece plus parameter; false off it.
func seamAlong(seam []srf.SBezier, p geom.Vector) (float64, bool) {
	for j := range seam {
		t, _ := seam[j].ClosestPointTo(p, true)
		if t >= -1e-9 && t <= 1+1e-9 && seam[j].PointAt(t).EqualsTol(p, 100*geom.LengthEps) {
			return float64(j) + max(0, min(1, t)), true
		}
	}
	return 0, false
}

// seamRun is the seam from ta up to tb, piece by piece, from pa to pb
// exactly; none where they meet.
func seamRun(seam []srf.SBezier, ta, tb float64, pa, pb geom.Vector) []srf.SBezier {
	var up []srf.SBezier
	for j := int(ta); j < len(seam) && float64(j) < tb; j++ {
		c := seam[j]
		lo, hi := max(0, ta-float64(j)), min(1, tb-float64(j))
		if hi-lo < 1e-12 {
			continue
		}
		if hi < 1 {
			var bef, aft srf.SBezier
			c.SplitAt(hi, &bef, &aft)
			c = bef
			lo /= hi
		}
		if lo > 0 {
			var bef, aft srf.SBezier
			c.SplitAt(lo, &bef, &aft)
			c = aft
		}
		up = append(up, c)
	}
	if len(up) > 0 {
		up[0].Ctrl[0], up[len(up)-1].Ctrl[up[len(up)-1].Degree] = pa, pb
	}
	return up
}

// reversedRun is a run of curves the other way.
func reversedRun(run []srf.SBezier) []srf.SBezier {
	var out []srf.SBezier
	for _, c := range slices.Backward(run) {
		c.Reverse()
		out = append(out, c)
	}
	return out
}

// poleSeams gives a sphere's face of several patches written as one
// surface a run along its seam, out and back, from a pole it holds to
// a loop, as OpenCASCADE writes such a face. A loop that jumps along
// the other pole, as a ball's less half its cap cut off by a plane
// through its axis, bounds either side of it, and without the run
// OpenCASCADE took the face for the cap that was cut off (452 of
// 3736 mm³). The run goes along the sheet's seam to the nearest point
// off a pole where a loop meets it; where none does, the surface's seam
// is put through the loops' corner nearest the pole, and the run goes
// along that meridian (seamAt, else the zero vector). A
// face that holds a pole and whose loops reach no pole, as a ball's
// with a hole through it, is left as it is: OpenCASCADE reads it.
//
// joined and ok are what seamLoops made of the chained loops. Where it
// failed, the face is still written as one when a single loop crosses
// the seam, once, the way back hidden in the jump along a pole (the
// cut's side at 10° or 75° from the lathe's start), or goes round once,
// and a run from a pole the face holds meets it there.
func (sh *stepSheet) poleSeams(shell *srf.SShell, a analytic, chained, joined []stepLoop, ok bool) (loops []stepLoop, seamAt geom.Vector, _ bool) {
	loops = joined
	if !ok {
		once := 0
		for _, l := range chained {
			at, known := sh.crossings(l)
			if !known || len(at) > 1 {
				return nil, seamAt, false
			}
			once += len(at)
		}
		if once != 1 {
			return nil, seamAt, false
		}
		loops = chained
	}
	seam, known := sh.seam()
	if !known || len(seam) == 0 {
		return joined, seamAt, ok
	}
	type pole struct {
		p geom.Vector
		t float64
	}
	poles := []pole{{seam[0].Start(), 0}, {seam[len(seam)-1].Finish(), float64(len(seam))}}
	isPole := func(p geom.Vector) bool {
		return p.EqualsTol(poles[0].p, 100*geom.LengthEps) || p.EqualsTol(poles[1].p, 100*geom.LengthEps)
	}
	onLoop := func(p geom.Vector) bool {
		for _, l := range loops {
			for _, c := range l.curves {
				if c.Start().EqualsTol(p, 100*geom.LengthEps) {
					return true
				}
			}
		}
		return false
	}
	var held []pole
	reached := false
	var mesh *srf.SMesh
	for _, pl := range poles {
		if onLoop(pl.p) {
			reached = true
			continue
		}
		if mesh == nil {
			mesh = &srf.SMesh{}
			for _, h := range sh.patches {
				shell.FindSurface(h).TriangulateInto(shell, mesh)
			}
		}
		if meshReaches(mesh, pl.p) {
			held = append(held, pl)
		}
	}
	insert := func(li, k int, out []srf.SBezier) {
		back := reversedRun(out)
		l := loops[li]
		var nl stepLoop
		nl.curves = slices.Concat(l.curves[:k], out, back, l.curves[k:])
		nl.cols = slices.Concat(l.cols[:k], make([]int, len(out)+len(back)), l.cols[k:])
		loops = slices.Clone(loops)
		loops[li] = nl
	}
	added := false
	for _, pl := range held {
		// The nearest point along the seam from the pole, off a pole,
		// where a loop's curve starts.
		bestL, bestK, best := -1, -1, 0.0
		for li, l := range loops {
			for k, c := range l.curves {
				t, on := seamAlong(seam, c.Start())
				if !on || isPole(c.Start()) {
					continue
				}
				if d := math.Abs(t - pl.t); bestL < 0 || d < best {
					bestL, bestK, best = li, k, d
				}
			}
		}
		if bestL >= 0 {
			p := loops[bestL].curves[bestK].Start()
			t, _ := seamAlong(seam, p)
			var out []srf.SBezier
			if pl.t < t {
				out = reversedRun(seamRun(seam, pl.t, t, pl.p, p))
			} else {
				out = seamRun(seam, t, pl.t, p, pl.p)
			}
			if len(out) > 0 {
				insert(bestL, bestK, out)
				added = true
			}
			continue
		}
		if !reached || len(held) != 1 {
			continue
		}
		// No loop meets the sheet's seam but at the pole it jumps along:
		// the seam through the loops' corner nearest the pole, a corner
		// so that the curves the face shares with its neighbours stay
		// whole.
		bestL, bestK, best = -1, -1, 0.0
		for li, l := range loops {
			for k, c := range l.curves {
				if offAxis(a, c.Start()) < 1e-3*a.major {
					continue
				}
				if d := c.Start().Minus(pl.p).Magnitude(); bestL < 0 || d < best-geom.LengthEps {
					bestL, bestK, best = li, k, d
				}
			}
		}
		if bestL < 0 {
			continue
		}
		p := loops[bestL].curves[bestK].Start()
		insert(bestL, bestK, meridianArc(a, p, pl.p))
		seamAt, added = p, true
	}
	if !ok && !added {
		return nil, seamAt, false
	}
	return loops, seamAt, true
}

// offAxis is how far p lies from a's axis.
func offAxis(a analytic, p geom.Vector) float64 {
	rel := p.Minus(a.origin)
	return rel.Minus(a.axis.ScaledBy(rel.Dot(a.axis))).Magnitude()
}

// meridianArc is the arc of the sphere a from p to its pole q along the
// meridian through p, as rational quadratics of at most a quarter turn.
func meridianArc(a analytic, p, q geom.Vector) []srf.SBezier {
	x := p.Minus(a.origin).WithMagnitude(1)
	z := q.Minus(a.origin).WithMagnitude(1)
	y := z.Minus(x.ScaledBy(z.Dot(x))).WithMagnitude(1)
	total := math.Acos(max(-1, min(1, x.Dot(z))))
	n := max(1, int(math.Ceil(total/(math.Pi/2)-1e-9)))
	at := func(t float64) geom.Vector {
		s, c := math.Sincos(t)
		return a.origin.Plus(x.ScaledBy(c * a.major)).Plus(y.ScaledBy(s * a.major))
	}
	var out []srf.SBezier
	for i := range n {
		t0, t1 := total*float64(i)/float64(n), total*float64(i+1)/float64(n)
		h := (t1 - t0) / 2
		mid := at(t0 + h).Minus(a.origin).ScaledBy(1 / math.Cos(h)).Plus(a.origin)
		b := srf.SBezierFrom3(at(t0), mid, at(t1))
		b.Weight[1] = math.Cos(h)
		out = append(out, b)
	}
	out[0].Ctrl[0], out[n-1].Ctrl[2] = p, q
	return out
}

// meshReaches reports whether a triangle of mesh has a corner at p.
func meshReaches(mesh *srf.SMesh, p geom.Vector) bool {
	for _, tr := range mesh.Triangles {
		for _, q := range []geom.Vector{tr.A, tr.B, tr.C} {
			if q.EqualsTol(p, 100*geom.LengthEps) {
				return true
			}
		}
	}
	return false
}
