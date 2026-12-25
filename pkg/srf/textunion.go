package srf

import (
	"cmp"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// The outlines of a text are contours of its letters, one after another.
// Where letters overlap, as a script's do, or an "A" and a "V" drawn
// together by their kerning, their contours cross, and what they bound is
// no profile. UniteOutlines makes them one contour around both.
//
// What is inside is told as a font is drawn, by the winding number: a
// point is in the text where the contours go around it, all together, a
// number of times that is not zero. Holes run the other way from the
// contours they are in. So the contours are cut where they cross, the
// pieces with the text on one side only are kept, and those with text on
// both sides, inside a neighbour, are dropped.

// The lengths below are in heights of a capital, the unit of the plane
// the work is done in.
const (
	// unitePoint is how near two points are one.
	unitePoint = 1e-5
	// uniteAside is how far beside a piece it's looked which side the
	// text is on: more than the last digits of a place in a long text.
	uniteAside = 1e-9
	// uniteThin is the area under which a contour bounds nothing: a
	// stroke of a font for engraving goes out and back along one line.
	uniteThin = 1e-6
)

// outlineCurve is a curve of a text's outline in the plane of the text.
type outlineCurve struct {
	c      []geom.Point2d // two to four control points
	lo, hi geom.Point2d   // the box around them
	loop   int            // the contour it is of
	a, b   int            // its ends, among uniter.points
}

func newOutlineCurve(c []geom.Point2d) outlineCurve {
	o := outlineCurve{c: c, lo: c[0], hi: c[0]}
	for _, p := range c[1:] {
		o.lo.U, o.lo.V = min(o.lo.U, p.U), min(o.lo.V, p.V)
		o.hi.U, o.hi.V = max(o.hi.U, p.U), max(o.hi.V, p.V)
	}
	return o
}

func (o *outlineCurve) apart(p *outlineCurve) bool {
	return o.hi.U < p.lo.U-unitePoint || p.hi.U < o.lo.U-unitePoint ||
		o.hi.V < p.lo.V-unitePoint || p.hi.V < o.lo.V-unitePoint
}

// split splits the curve at t.
func (o *outlineCurve) split(t float64) (bef, aft outlineCurve) {
	n := len(o.c)
	tmp := slices.Clone(o.c)
	l, r := make([]geom.Point2d, n), make([]geom.Point2d, n)
	l[0], r[n-1] = tmp[0], tmp[n-1]
	for k := 1; k < n; k++ {
		for i := range n - k {
			tmp[i] = blend2d(tmp[i], tmp[i+1], t)
		}
		l[k], r[n-1-k] = tmp[0], tmp[n-1-k]
	}
	bef, aft = newOutlineCurve(l), newOutlineCurve(r)
	return bef, aft
}

func blend2d(a, b geom.Point2d, t float64) geom.Point2d {
	return geom.Point2d{U: a.U*(1-t) + b.U*t, V: a.V*(1-t) + b.V*t}
}

func (o *outlineCurve) at(t float64) geom.Point2d {
	var tmp [4]geom.Point2d
	n := copy(tmp[:], o.c)
	for k := n - 1; k > 0; k-- {
		for i := range k {
			tmp[i] = blend2d(tmp[i], tmp[i+1], t)
		}
	}
	return tmp[0]
}

// tangent is the curve's derivative at t.
func (o *outlineCurve) tangent(t float64) geom.Point2d {
	var tmp [4]geom.Point2d
	n := len(o.c) - 1
	for i := range n {
		d := o.c[i+1].Minus(o.c[i])
		tmp[i] = geom.Point2d{U: d.U * float64(n), V: d.V * float64(n)}
	}
	for k := n - 1; k > 0; k-- {
		for i := range k {
			tmp[i] = blend2d(tmp[i], tmp[i+1], t)
		}
	}
	return tmp[0]
}

func cross2d(a, b geom.Point2d) float64 { return a.U*b.V - a.V*b.U }

// uniter unites the contours of one text.
type uniter struct {
	src     []SBezier // the curves as they came
	curves  []outlineCurve
	loops   [][2]int // each contour's curves, from and to
	points  []geom.Vector
	flat    []geom.Point2d // points, in the plane
	grid    map[[2]int64][]int
	cuts    [][]outlineCut // of each curve
	crossed bool
}

type outlineCut struct {
	t     float64
	point int
}

// UniteOutlines unites the contours of a text, in the plane through origin
// with a capital's width u and height v, where they overlap. Contours that
// don't are returned as they are, and so are contours that can't be
// united: they are then refused as a profile, with the place they cross.
func UniteOutlines(curves []SBezier, origin, u, v geom.Vector) []SBezier {
	outline := ProfileOutline(curves)
	w := uniter{src: outline, grid: map[[2]int64][]int{}, cuts: make([][]outlineCut, len(outline))}
	if !w.read(origin, u, v) {
		return curves
	}
	w.cross()
	if !w.crossed {
		return curves
	}
	kept := w.boundary()
	if len(kept) == len(outline) && !slices.ContainsFunc(kept, func(p outlinePiece) bool { return p.from.t > 0 || p.to.t < 1 }) {
		return curves // the letters touch, and no more
	}
	if out, ok := w.chain(kept); ok {
		return out
	}
	return curves
}

// ProfileOutline is the curves of a text's outline without what some fonts
// have and no profile can: a curve of no length is left out, and one that
// runs along a line past its end and back is the line between its ends.
// Neither has a text on one side, which would be taken for an overlap.
// The text is drawn with its curves as the font has them.
func ProfileOutline(curves []SBezier) []SBezier {
	if !slices.ContainsFunc(curves, func(sb SBezier) bool { return isPoint(sb) || foldsBack(sb) }) {
		return curves
	}
	out := make([]SBezier, 0, len(curves))
	for _, sb := range curves {
		switch {
		case isPoint(sb):
		case foldsBack(sb):
			line := SBezierFrom2(sb.Start(), sb.Finish())
			line.Entity, line.Sheet, line.AuxA, line.AuxB = sb.Entity, sb.Sheet, sb.AuxA, sb.AuxB
			out = append(out, line)
		default:
			out = append(out, sb)
		}
	}
	return out
}

// isPoint reports whether all of sb is one point.
func isPoint(sb SBezier) bool {
	for _, c := range sb.Ctrl[1 : sb.Degree+1] {
		if !c.Equals(sb.Ctrl[0]) {
			return false
		}
	}
	return true
}

// foldsBack reports whether sb lies on one line and runs past an end of it:
// all its control points are on the line through its ends, one not between
// them.
func foldsBack(sb SBezier) bool {
	a, along := sb.Start(), sb.Finish().Minus(sb.Start())
	if sb.Degree < 2 || along.Magnitude() < lengthEps {
		return false
	}
	past := false
	for _, c := range sb.Ctrl[1:sb.Degree] {
		if c.DistanceToLine(a, along) > lengthEps {
			return false
		}
		t := c.Minus(a).DivProjected(along) * along.Magnitude()
		past = past || t < -lengthEps || t > along.Magnitude()+lengthEps
	}
	return past
}

// read takes the curves into the plane and finds the contours: false when
// one doesn't close, as the mark for a missing font.
func (w *uniter) read(origin, u, v geom.Vector) bool {
	h := v.Dot(v)
	if h < lengthEps*lengthEps || u.Dot(u) < lengthEps*lengthEps {
		return false
	}
	w.curves = make([]outlineCurve, len(w.src))
	start := 0
	for i := range w.src {
		sb := &w.src[i]
		c := make([]geom.Point2d, sb.Degree+1)
		for k := range c {
			d := sb.Ctrl[k].Minus(origin)
			c[k] = geom.Point2d{U: d.Dot(u) / h, V: d.Dot(v) / h}
		}
		w.curves[i] = newOutlineCurve(c)
		w.curves[i].loop = len(w.loops)
		if i > start && !sb.Start().Equals(w.src[i-1].Finish()) {
			return false
		}
		if sb.Finish().Equals(w.src[start].Start()) {
			w.loops = append(w.loops, [2]int{start, i + 1})
			start = i + 1
		}
	}
	return start == len(w.src)
}

// area is the area contour l bounds, less than zero for one that runs
// clockwise, by its control points: near enough to tell it from nothing.
func (w *uniter) area(l int) float64 {
	sum := 0.0
	for _, o := range w.curves[w.loops[l][0]:w.loops[l][1]] {
		for k := range len(o.c) - 1 {
			sum += cross2d(o.c[k], o.c[k+1]) / 2
		}
	}
	return sum
}

// point is the number of the point at p, one there already if any is.
func (w *uniter) point(p geom.Point2d, in3d geom.Vector) int {
	key := [2]int64{int64(math.Floor(p.U / (4 * unitePoint))), int64(math.Floor(p.V / (4 * unitePoint)))}
	for du := int64(-1); du <= 1; du++ {
		for dv := int64(-1); dv <= 1; dv++ {
			for _, i := range w.grid[[2]int64{key[0] + du, key[1] + dv}] {
				if w.flat[i].DistanceTo(p) < unitePoint {
					return i
				}
			}
		}
	}
	w.points, w.flat = append(w.points, in3d), append(w.flat, p)
	w.grid[key] = append(w.grid[key], len(w.points)-1)
	return len(w.points) - 1
}

// cut remembers to cut curve i at t, where point p is, unless that is one
// of its ends.
func (w *uniter) cut(i int, t float64, p int) {
	o := &w.curves[i]
	if p == o.a || p == o.b || slices.ContainsFunc(w.cuts[i], func(c outlineCut) bool { return c.point == p }) {
		return
	}
	w.cuts[i] = append(w.cuts[i], outlineCut{t, p})
	w.crossed = true
}

// cross finds where the contours cross and where the end of a curve lies
// on another, and whether they overlap at all.
func (w *uniter) cross() {
	boxes := make([]outlineCurve, len(w.loops))
	thin := make([]bool, len(w.loops))
	for l, r := range w.loops {
		var c []geom.Point2d
		for i := r[0]; i < r[1]; i++ {
			c = append(c, w.curves[i].lo, w.curves[i].hi)
		}
		boxes[l] = newOutlineCurve(c)
		thin[l] = math.Abs(w.area(l)) < uniteThin
	}
	// The curves' own ends come first, so that a cut beside one is at it.
	for i := range w.curves {
		o := &w.curves[i]
		o.a = w.point(o.c[0], w.src[i].Start())
		o.b = w.point(o.c[len(o.c)-1], w.src[i].Finish())
	}
	for l, r := range w.loops {
		for m := l; m < len(w.loops); m++ {
			if thin[l] || thin[m] || boxes[l].apart(&boxes[m]) {
				continue
			}
			for i := r[0]; i < r[1]; i++ {
				from := w.loops[m][0]
				if m == l {
					// Its neighbour too: what they share is an end of
					// both, no cut, but they may cross again after it.
					from = i + 1
				}
				for j := from; j < w.loops[m][1]; j++ {
					if !w.curves[i].apart(&w.curves[j]) {
						w.crossPair(i, j)
					}
				}
			}
		}
	}
	if w.crossed {
		return
	}
	// Contours can overlap and be cut nowhere: one all inside another that
	// runs the same way, or two that cross where both have a corner.
	var near []outlinePiece
	for l, r := range w.loops {
		if thin[l] {
			continue
		}
		near = near[:0]
		for m, q := range w.loops {
			if thin[m] || boxes[l].apart(&boxes[m]) {
				continue
			}
			for _, o := range w.curves[q[0]:q[1]] {
				near = append(near, outlinePiece{o: o, net: 1})
			}
		}
		for i := r[0]; i < r[1]; i++ {
			if left, right := sidesOf(near, &w.curves[i]); left == right {
				w.crossed = true
				return
			}
		}
	}
}

// crossPair finds where curves i and j cross.
func (w *uniter) crossPair(i, j int) {
	a, b := &w.curves[i], &w.curves[j]
	w.endsOn(i, j)
	w.endsOn(j, i)
	if a.a == b.a && a.b == b.b || a.a == b.b && a.b == b.a {
		// They may lie along each other, whole.
		m := a.at(0.5)
		if _, d := b.nearest(m); d < unitePoint {
			w.crossed = true
			return
		}
	}
	if len(a.c) == 2 && len(b.c) == 2 {
		da, db := a.c[1].Minus(a.c[0]), b.c[1].Minus(b.c[0])
		det := cross2d(da, db)
		if math.Abs(det) < 1e-12*(da.Magnitude()*db.Magnitude()) || det == 0 {
			return // one direction: endsOn has them
		}
		d := b.c[0].Minus(a.c[0])
		w.crossAt(i, j, cross2d(d, db)/det, cross2d(d, da)/det)
		return
	}
	if len(a.c) == 2 {
		w.crossLine(i, j)
		return
	}
	if len(b.c) == 2 {
		w.crossLine(j, i)
		return
	}
	// The pieces of the two whose boxes meet, halved until they are small,
	// are where the search for a crossing starts.
	type pair struct {
		a, b           outlineCurve
		s0, s1, t0, t1 float64
	}
	todo := []pair{{*a, *b, 0, 1, 0, 1}}
	var next []pair
	for range 9 {
		next = next[:0]
		for _, p := range todo {
			a0, a1 := p.a.split(0.5)
			b0, b1 := p.b.split(0.5)
			s, t := (p.s0+p.s1)/2, (p.t0+p.t1)/2
			for _, q := range [4]pair{{a0, b0, p.s0, s, p.t0, t}, {a0, b1, p.s0, s, t, p.t1}, {a1, b0, s, p.s1, p.t0, t}, {a1, b1, s, p.s1, t, p.t1}} {
				if !q.a.apart(&q.b) {
					next = append(next, q)
				}
			}
		}
		if len(next) > 128 {
			w.crossShallow(i, j)
			return
		}
		todo, next = next, todo
	}
	for _, p := range todo {
		if s, t, ok := meet(a, b, (p.s0+p.s1)/2, (p.t0+p.t1)/2); ok {
			w.crossAt(i, j, s, t)
		}
	}
}

// crossLine finds where the line i crosses curve j: where the curve goes
// from one side of the line to the other.
func (w *uniter) crossLine(i, j int) {
	a, b := &w.curves[i], &w.curves[j]
	along := a.c[1].Minus(a.c[0])
	l := along.MagSquared()
	if l == 0 {
		return
	}
	side := func(p geom.Point2d) float64 { return cross2d(along, p.Minus(a.c[0])) }
	var v [4]float64
	for k, c := range b.c {
		v[k] = side(c)
	}
	stops := stretches(v[:len(b.c)])
	for k := range len(stops) - 1 {
		lo, hi := stops[k], stops[k+1]
		from, to := side(b.at(lo)) > 0, side(b.at(hi)) > 0
		if from == to {
			continue
		}
		for range 60 {
			mid := (lo + hi) / 2
			if (side(b.at(mid)) > 0) == to {
				hi = mid
			} else {
				lo = mid
			}
		}
		w.crossAt(i, j, b.at(lo).Minus(a.c[0]).Dot(along)/l, lo)
	}
}

// crossShallow finds where curves i and j cross that keep near each other
// all along, as the feet of two letters do: where one passes from one side
// of the other to its other side.
func (w *uniter) crossShallow(i, j int) {
	a, b := &w.curves[i], &w.curves[j]
	const steps = 256
	was, before := 0.0, 0.0
	for k := range steps + 1 {
		s := float64(k) / steps
		p := a.at(s)
		t, d := b.nearest(p)
		if math.IsInf(d, 1) || t <= 0 || t >= 1 || d < unitePoint {
			continue // beside no point of b, or on it
		}
		side := cross2d(b.tangent(t), p.Minus(b.at(t)))
		if was*side < 0 {
			lo, hi := before, s
			for range 50 {
				mid := (lo + hi) / 2
				q := a.at(mid)
				tm, _ := b.nearest(q)
				if cross2d(b.tangent(tm), q.Minus(b.at(tm)))*side > 0 {
					hi = mid
				} else {
					lo = mid
				}
			}
			tm, d := b.nearest(a.at(lo))
			if d < unitePoint {
				w.crossAt(i, j, lo, tm)
			}
		}
		was, before = side, s
	}
}

// meet finds where a at s and b at t are one point, by Newton's method
// from s and t.
func meet(a, b *outlineCurve, s, t float64) (float64, float64, bool) {
	for range 30 {
		d := b.at(t).Minus(a.at(s))
		if d.Magnitude() < 1e-13 {
			break
		}
		da, db := a.tangent(s), b.tangent(t)
		det := cross2d(da, db)
		if det == 0 {
			return 0, 0, false
		}
		s += cross2d(d, db) / det
		t += cross2d(d, da) / det
		if !(math.Abs(s-0.5) < 1 && math.Abs(t-0.5) < 1) {
			return 0, 0, false
		}
	}
	return s, t, a.at(s).DistanceTo(b.at(t)) < unitePoint/100
}

// crossAt cuts curves i and j at s and t, where they cross, if that is
// within both.
func (w *uniter) crossAt(i, j int, s, t float64) {
	const over = 1e-9
	if s < -over || s > 1+over || t < -over || t > 1+over {
		return
	}
	p := w.point(w.curves[i].at(s), w.src[i].PointAt(s))
	w.cut(i, s, p)
	w.cut(j, t, p)
}

// endsOn cuts curve j at the ends of curve i that lie on it.
func (w *uniter) endsOn(i, j int) {
	o := &w.curves[i]
	for _, p := range [2]int{o.a, o.b} {
		if p == w.curves[j].a || p == w.curves[j].b {
			continue
		}
		if t, d := w.curves[j].nearest(w.flat[p]); d < unitePoint {
			w.cut(j, t, p)
		}
	}
}

// nearest is the parameter of the curve's point nearest to p, and how far
// that is; both are rough where p is far from the curve.
func (o *outlineCurve) nearest(p geom.Point2d) (t, d float64) {
	if p.U < o.lo.U-unitePoint || p.U > o.hi.U+unitePoint || p.V < o.lo.V-unitePoint || p.V > o.hi.V+unitePoint {
		return 0, math.Inf(1)
	}
	n := 1
	if len(o.c) > 2 {
		n = 16
	}
	d = math.Inf(1)
	for i := range n + 1 {
		if s := float64(i) / float64(n); o.at(s).DistanceTo(p) < d {
			t, d = s, o.at(s).DistanceTo(p)
		}
	}
	for range 20 {
		q, dq := o.at(t), o.tangent(t)
		l := dq.U*dq.U + dq.V*dq.V
		if l == 0 {
			break
		}
		step := ((p.U-q.U)*dq.U + (p.V-q.V)*dq.V) / l
		t = min(1, max(0, t+step))
		if math.Abs(step) < 1e-14 {
			break
		}
	}
	return t, o.at(t).DistanceTo(p)
}

// boundary cuts the contours and keeps the pieces between text and none.
func (w *uniter) boundary() []outlinePiece {
	// Pieces that lie along each other are one, that the contours run
	// along net times, less those that run the other way.
	var all []outlinePiece
	from := map[[2]int][]int{} // by the ends, the less first
	for i := range w.curves {
		for _, p := range w.pieces(i) {
			if p.o.a == p.o.b && len(p.o.c) == 2 {
				continue // a line of no length
			}
			ends := [2]int{min(p.o.a, p.o.b), max(p.o.a, p.o.b)}
			same := slices.IndexFunc(from[ends], func(k int) bool { return all[k].o.along(&p.o) })
			if same < 0 {
				p.net = 1
				from[ends] = append(from[ends], len(all))
				all = append(all, p)
				continue
			}
			if q := &all[from[ends][same]]; q.o.a == p.o.a && (p.o.a != p.o.b || q.o.tangent(0.5).Dot(p.o.tangent(0.5)) > 0) {
				q.net++
			} else {
				q.net--
			}
		}
	}
	// The contours of a text run with it all on one side, but a font may
	// have one that runs the other way, and one that crosses itself has a
	// part that does. Their pieces are turned to run as the most do, or
	// they would make no contour with the others.
	var kept []outlinePiece
	onLeft := 0
	for i := range all {
		p := &all[i]
		left, right := sidesOf(all, &p.o)
		if left == right {
			continue
		}
		// What is left of a net below zero runs against the piece that
		// came first.
		p.turned = p.net < 0
		if p.left = left != p.turned; p.left {
			onLeft++
		}
		kept = append(kept, *p)
	}
	most := 2*onLeft > len(kept)
	out := kept[:0]
	for _, p := range kept {
		if p.left != most {
			p.turned = !p.turned
		}
		if p.turned {
			p.o.a, p.o.b = p.o.b, p.o.a
			p.sb.Reverse()
		}
		if n := len(out) - 1; n >= 0 && !p.turned && !out[n].turned && out[n].curve == p.curve && out[n].to == p.from {
			// Another contour touches this one there and doesn't take
			// it over: it is no corner of it.
			out[n] = w.piece(p.curve, out[n].from, p.to)
			continue
		}
		out = append(out, p)
	}
	return out
}

// outlinePiece is a piece of a contour between two cuts, as a curve of the
// plane and as it is in space.
type outlinePiece struct {
	o   outlineCurve
	sb  SBezier
	net int // how many times the contours run along it

	turned bool // whether it runs against its curve once kept
	left   bool // whether the text is on its left

	curve    int // the curve it is of, and where on it
	from, to outlineCut
}

// pieces is curve i cut where others cross it.
func (w *uniter) pieces(i int) []outlinePiece {
	cuts := slices.Clone(w.cuts[i])
	slices.SortFunc(cuts, func(a, b outlineCut) int { return cmp.Compare(a.t, b.t) })
	from := outlineCut{0, w.curves[i].a}
	var out []outlinePiece
	for _, c := range append(cuts, outlineCut{1, w.curves[i].b}) {
		out = append(out, w.piece(i, from, c))
		from = c
	}
	return out
}

// piece is curve i between two cuts, its ends moved onto the points they
// are.
func (w *uniter) piece(i int, from, to outlineCut) outlinePiece {
	o, src := w.curves[i], w.src[i]
	p := outlinePiece{o: o, sb: src, curve: i, from: from, to: to}
	if to.t < 1 {
		p.o, _ = p.o.split(to.t)
		var bef, aft SBezier
		p.sb.SplitAt(to.t, &bef, &aft)
		p.sb = bef
	}
	if from.t > 0 {
		_, p.o = p.o.split(from.t / to.t)
		var bef, aft SBezier
		p.sb.SplitAt(from.t/to.t, &bef, &aft)
		p.sb = aft
	}
	// In the plane too, or a ray could pass between two pieces.
	c := slices.Clone(p.o.c)
	c[0], c[len(c)-1] = w.flat[from.point], w.flat[to.point]
	p.o = newOutlineCurve(c)
	p.o.a, p.o.b, p.o.loop = from.point, to.point, o.loop
	p.sb.Ctrl[0], p.sb.Ctrl[p.sb.Degree] = w.points[from.point], w.points[to.point]
	p.sb.Entity, p.sb.Sheet, p.sb.AuxA, p.sb.AuxB = src.Entity, src.Sheet, src.AuxA, src.AuxB
	return p
}

// along reports whether two pieces are one curve, whichever way they run.
func (o *outlineCurve) along(p *outlineCurve) bool {
	if !(o.a == p.a && o.b == p.b || o.a == p.b && o.b == p.a) {
		return false
	}
	_, d := o.nearest(p.at(0.5))
	return d < unitePoint
}

// sidesOf reports whether the text is to the left of a piece, and whether
// it is to the right. No other piece lies along it, so just beside it is
// near enough, however thin the text is there.
func sidesOf(all []outlinePiece, o *outlineCurve) (left, right bool) {
	m, d := o.at(0.5), o.tangent(0.5)
	if d.Magnitude() == 0 {
		if d = o.c[len(o.c)-1].Minus(o.c[0]); d.Magnitude() == 0 {
			return false, false
		}
	}
	d = d.WithMagnitude(uniteAside)
	n := geom.Point2d{U: -d.V, V: d.U}
	return windingAt(all, m.Plus(n)) != 0, windingAt(all, m.Minus(n)) != 0
}

// windingAt is how many times the contours go around p, by the pieces that
// the ray from p along +U crosses.
func windingAt(all []outlinePiece, p geom.Point2d) int {
	n := 0
	for i := range all {
		o := &all[i].o
		if o.hi.V <= p.V || o.lo.V > p.V || o.hi.U < p.U || all[i].net == 0 {
			continue
		}
		n += all[i].net * o.passes(p)
	}
	return n
}

// passes counts the times the curve crosses the ray from p along +U, up
// less down. Each stretch that only rises or only falls crosses it once
// if its ends are on two sides.
func (o *outlineCurve) passes(p geom.Point2d) int {
	if o.lo.U > p.U {
		// All of it is to the right, and what it does between its ends
		// comes to nothing.
		switch from, to := o.c[0].V > p.V, o.c[len(o.c)-1].V > p.V; {
		case from == to:
			return 0
		case to:
			return 1
		default:
			return -1
		}
	}
	var v [4]float64
	for k, c := range o.c {
		v[k] = c.V
	}
	stops := stretches(v[:len(o.c)])
	n := 0
	for k := range len(stops) - 1 {
		lo, hi := stops[k], stops[k+1]
		va, vb := o.at(lo).V, o.at(hi).V
		if (va <= p.V) == (vb <= p.V) {
			continue
		}
		up := vb > va
		for range 60 {
			mid := (lo + hi) / 2
			if (o.at(mid).V > p.V) == up {
				hi = mid
			} else {
				lo = mid
			}
		}
		if o.at(lo).U <= p.U {
			continue
		}
		if up {
			n++
		} else {
			n--
		}
	}
	return n
}

// turnsOf are the parameters where a coordinate stops rising or falling,
// from its values at a curve's control points.
func turnsOf(v []float64) []float64 {
	var out []float64
	add := func(t float64) {
		if t > 0 && t < 1 {
			out = append(out, t)
		}
	}
	switch len(v) {
	case 3:
		d0, d1 := v[1]-v[0], v[2]-v[1]
		if d0 != d1 {
			add(d0 / (d0 - d1))
		}
	case 4:
		d0, d1, d2 := v[1]-v[0], v[2]-v[1], v[3]-v[2]
		a, b, c := d0-2*d1+d2, d1-d0, d0
		disc := b*b - a*c
		if disc < 0 {
			break
		}
		// The two roots of a t² + 2 b t + c, without a difference of
		// near numbers.
		q := -(b + math.Copysign(math.Sqrt(disc), b))
		if a != 0 {
			add(q / a)
		}
		if q != 0 {
			add(c / q)
		}
		slices.Sort(out)
	}
	return out
}

// stretches are the parameters between which a coordinate only rises or
// only falls, from its values at a curve's control points.
func stretches(v []float64) []float64 {
	return append(append([]float64{0}, turnsOf(v)...), 1)
}

// chain puts the kept pieces into contours, in the order of the text:
// false when they don't close, for every point must have as many pieces
// leaving as coming.
func (w *uniter) chain(kept []outlinePiece) ([]SBezier, bool) {
	leaving := make([][]int, len(w.points))
	for i := range kept {
		leaving[kept[i].o.a] = append(leaving[kept[i].o.a], i)
	}
	used := make([]bool, len(kept))
	var out []SBezier
	for first := range kept {
		at := first
		for !used[at] {
			used[at] = true
			out = append(out, kept[at].sb)
			next := -1
			for _, k := range leaving[kept[at].o.b] {
				// At a point two contours touch in, a contour goes on
				// along its own letter.
				if (!used[k] || k == first) && (next < 0 || kept[k].o.loop == kept[at].o.loop) {
					next = k
				}
			}
			if next < 0 {
				return nil, false
			}
			at = next
		}
	}
	return out, len(out) > 0
}
