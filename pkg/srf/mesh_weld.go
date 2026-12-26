package srf

import (
	"cmp"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// weldPoint is how near two corners of a mesh Boolean's triangles are for
// weld to make them one, and weldLine how near a corner is to a side for
// it to bend the side through the corner. Corners stay weldPoint apart, so
// a side bent is two shorter ones, and bending ends. weldHair is how wide
// a gap is at most that is left by rounding and closed.
const (
	weldPoint = 2 * lengthEps
	weldLine  = lengthEps
	weldHair  = 10 * lengthEps
)

// MakeVertexToVertexOf adds the mesh that combine makes, a Boolean of two,
// with its triangles split where a corner of one lies on a side of another,
// so that they meet corner to corner (SKdNode.SnapToMesh), and without the
// degenerate ones, which would be split again by every Boolean after.
//
// Where that leaves the mesh open, though the two operands, of, are closed,
// all its triangles are welded, and where that does too, the Boolean is made
// again looking where every piece lies (checked), and welded. The first that
// is closed is taken, and where none is, the one with the fewest faults.
// With an operand that is open none would be but by chance, and every
// Boolean on it after would cost several times as much: it is left as it is.
func (m *SMesh) MakeVertexToVertexOf(combine func(*SMesh), of ...*SMesh) {
	var raw, best SMesh
	combine(&raw)
	whole := SMesh{Triangles: slices.Clone(raw.Triangles)}
	whole.RemoveDegenerateTriangles()
	root := SKdNodeFrom(&whole)
	root.SnapToMesh(&whole)
	root.MakeMeshInto(&best)
	if !best.closed() && !slices.ContainsFunc(of, func(o *SMesh) bool { return !o.closed() }) {
		best = raw.welded(best, combine)
	}
	m.Triangles = append(m.Triangles, best.Triangles...)
}

// welded is raw, the open mesh that combine made, welded, or made again and
// welded, as MakeVertexToVertexOf says; or best, where neither has fewer
// faults than it.
func (m *SMesh) welded(best SMesh, combine func(*SMesh)) SMesh {
	faults := best.faults()
	unchecked := slices.Clone(m.Triangles)
	for _, checked := range []bool{false, true} {
		raw := SMesh{Triangles: m.Triangles}
		if checked {
			raw = SMesh{checked: true}
			combine(&raw)
			if slices.Equal(raw.Triangles, unchecked) {
				break
			}
		}
		raw.weld()
		if n := raw.faults(); n < faults {
			best, faults = SMesh{Triangles: raw.Triangles}, n
			if best.closed() {
				break
			}
		}
	}
	return best
}

// closed reports whether the sides of the mesh's triangles are run along as
// often one way as the other, corner for corner or, where two differ by
// rounding, within LengthEps.
func (m *SMesh) closed() bool {
	type side struct{ a, b geom.Vector }
	net := make(map[side]int, 3*len(m.Triangles)/2)
	for i := range m.Triangles {
		for j := range 3 {
			a, b := m.Triangles[i].vertex(j), m.Triangles[i].vertex((j+1)%3)
			switch c := cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z)); {
			case c < 0:
				net[side{a, b}]++
			case c > 0:
				net[side{b, a}]--
			}
		}
	}
	// Sides that have their mates corner for corner count as often one way
	// as the other for every side near them too, so only the rest are
	// compared with each other: both ways, as which corner of a side is
	// first may differ by rounding.
	type run struct {
		side
		by int
	}
	var rest []run
	for s, by := range net {
		if by != 0 {
			rest = append(rest, run{s, by}, run{side{s.b, s.a}, -by})
		}
	}
	slices.SortFunc(rest, func(r, q run) int { return cmp.Compare(r.a.X, q.a.X) })
	from := 0
	for _, r := range rest {
		if r.by < 0 {
			continue // the other way along, it is looked at
		}
		for rest[from].a.X < r.a.X-lengthEps {
			from++
		}
		along, back := 0, 0
		for _, q := range rest[from:] {
			if q.a.X > r.a.X+lengthEps {
				break
			}
			if q.a.Equals(r.a) && q.b.Equals(r.b) {
				along += max(q.by, 0)
				back += max(-q.by, 0)
			}
		}
		// One mate is enough, as it is to MakeCertainEdgesInto: a side
		// just within LengthEps of this one may be nearer to another.
		if back != 1 && along != back {
			return false
		}
	}
	return true
}

// faults is how many edges of the mesh have no mate or cross it.
func (m *SMesh) faults() int {
	var bad SEdgeList
	SKdNodeFrom(m).MakeCertainEdgesInto(&bad, EdgeNakedOrSelfInter, true, nil, nil, 0)
	return len(bad.Edges)
}

// weld makes the mesh vertex to vertex where its triangles meet side to
// side within a millionth of a millimetre, as a mesh Boolean leaves them:
// corners nearer than weldPoint are made one, and a side that passes a
// corner nearer than weldLine is bent through it.
//
// Both depend on the corners and sides alone, not on the triangle that is
// looked at, so what two triangles share they share after it, and a
// surface closed before is closed after. A triangle whose corners become
// one, or whose sides bend onto each other, is gone, and its neighbours
// meet. SKdNode.SnapToMesh, which splits the triangles one at a time at
// one corner after another, leaves some open: where two corners are a hair
// more than LengthEps apart, one near a side and the other not, and where
// a triangle it made is degenerate, and so passed over, or is dropped.
func (m *SMesh) weld() {
	w := newMeshWeld(m)
	out := make([]STriangle, 0, len(m.Triangles))
	for i := range m.Triangles {
		c := w.corner[i]
		var round []int32
		for j := range 3 {
			round = append(append(round, c[j]), w.side(c[j], c[(j+1)%3])...)
		}
		out = w.fill(out, m.Triangles[i].Meta, round)
	}
	m.Triangles = w.closeHairs(out)
}

// meshWeld is the corners of a mesh, welded.
type meshWeld struct {
	pts    []geom.Vector
	corner [][3]int32 // of each triangle, among pts
	order  []int32    // pts, as a tree (build)
	sides  map[[2]int32][]int32
}

func newMeshWeld(m *SMesh) *meshWeld {
	w := &meshWeld{corner: make([][3]int32, len(m.Triangles)), sides: map[[2]int32][]int32{}}
	exact := make(map[geom.Vector]int32, len(m.Triangles))
	near := map[[3]int64][]int32{}
	cell := func(x float64) int64 { return int64(math.Floor(x / weldPoint)) }
	for i := range m.Triangles {
		for j := range 3 {
			p := m.Triangles[i].vertex(j)
			at, ok := exact[p]
			if !ok {
				at = w.weldTo(near, [3]int64{cell(p.X), cell(p.Y), cell(p.Z)}, p)
				exact[p] = at
			}
			w.corner[i][j] = at
		}
	}
	w.order = make([]int32, len(w.pts))
	for i := range w.order {
		w.order[i] = int32(i)
	}
	w.build(w.order, 0)
	return w
}

// weldTo is the corner at p, whose cell is c: the first within weldPoint
// of it, or itself. No two corners are nearer than that, and p moves no
// further, however many corners lie in a row.
func (w *meshWeld) weldTo(near map[[3]int64][]int32, c [3]int64, p geom.Vector) int32 {
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, i := range near[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					if w.pts[i].Minus(p).MagSquared() < weldPoint*weldPoint {
						return i
					}
				}
			}
		}
	}
	w.pts = append(w.pts, p)
	at := int32(len(w.pts) - 1)
	near[c] = append(near[c], at)
	return at
}

// build orders the corners of o as a tree: the middle one divides the
// others by its coordinate axis, those less before it, and so on in each
// half by the next axis.
func (w *meshWeld) build(o []int32, axis int) {
	if len(o) < 2 {
		return
	}
	slices.SortFunc(o, func(a, b int32) int {
		return cmp.Or(cmp.Compare(w.pts[a].Element(axis), w.pts[b].Element(axis)), cmp.Compare(a, b))
	})
	mid := len(o) / 2
	w.build(o[:mid], (axis+1)%3)
	w.build(o[mid+1:], (axis+1)%3)
}

// beside is the corner of o nearest the side from a to b, and how near it
// is, where that is less than d and the corner is beside the side, not
// past an end of it; else at and d as given.
func (w *meshWeld) beside(o []int32, axis int, a, b, at int32, d float64) (int32, float64) {
	if len(o) == 0 {
		return at, d
	}
	mid := len(o) / 2
	pa, pb, c := w.pts[a], w.pts[b], w.pts[o[mid]]
	if o[mid] != a && o[mid] != b {
		along := pb.Minus(pa)
		if t := c.Minus(pa).Dot(along); t > 0 && t < along.MagSquared() {
			if q := c.DistanceToLine(pa, along); q < d {
				at, d = o[mid], q
			}
		}
	}
	lo, hi := pa.Element(axis), pb.Element(axis)
	if lo > hi {
		lo, hi = hi, lo
	}
	x := c.Element(axis)
	if lo-weldLine <= x {
		at, d = w.beside(o[:mid], (axis+1)%3, a, b, at, d)
	}
	if hi+weldLine >= x {
		at, d = w.beside(o[mid+1:], (axis+1)%3, a, b, at, d)
	}
	return at, d
}

// side is the corners that the side from a to b bends through, in order
// from a, without its ends: the nearest beside it, then those of the two
// sides that makes. It is found for one way along the side, so that the
// triangles on its two sides bend alike.
func (w *meshWeld) side(a, b int32) []int32 {
	if a > b {
		s := slices.Clone(w.side(b, a))
		slices.Reverse(s)
		return s
	}
	key := [2]int32{a, b}
	if s, ok := w.sides[key]; ok {
		return s
	}
	var s []int32
	if at, d := w.beside(w.order, 0, a, b, -1, weldLine); d < weldLine {
		s = slices.Concat(w.side(a, at), []int32{at}, w.side(at, b))
	}
	w.sides[key] = s
	return s
}

// fill adds the area inside the closed path round to out, as triangles:
// none where the path goes out and back.
func (w *meshWeld) fill(out []STriangle, meta STriMeta, round []int32) []STriangle {
	round = withoutSpurs(round)
	for len(round) > 3 {
		k := w.ear(round)
		n := len(round)
		out = append(out, STriangleFrom(meta, w.pts[round[(k+n-1)%n]], w.pts[round[k]], w.pts[round[(k+1)%n]]))
		round = withoutSpurs(slices.Delete(round, k, k+1))
	}
	if len(round) == 3 {
		out = append(out, STriangleFrom(meta, w.pts[round[0]], w.pts[round[1]], w.pts[round[2]]))
	}
	return out
}

// closeHairs fills the gaps no wider than weldHair that ts still has. A
// surface that was closed to within its corners' noise is open, after its
// sides are bent, along closed paths only, a hair wide: where a side was
// bent through a corner that the two shorter sides beside it just missed,
// or where the Boolean dropped a triangle of no width. A wider gap is no
// such thing, and stays for the check to find.
func (w *meshWeld) closeHairs(ts []STriangle) []STriangle {
	at := make(map[geom.Vector]int32, len(w.pts))
	for i, p := range w.pts {
		at[p] = int32(i)
	}
	// How often each side is run along one way more than the other, by
	// its lower corner first.
	net := make(map[[2]int32]int, 3*len(ts)/2)
	for i := range ts {
		for j := range 3 {
			a, b := at[ts[i].vertex(j)], at[ts[i].vertex((j+1)%3)]
			if a < b {
				net[[2]int32{a, b}]++
			} else {
				net[[2]int32{b, a}]--
			}
		}
	}
	// The sides missing, as the triangle that fills a gap runs along them.
	missing := map[int32][]int32{}
	var from []int32
	for e, n := range net {
		if n > 0 {
			e[0], e[1] = e[1], e[0]
		}
		for range max(n, -n) {
			missing[e[0]] = append(missing[e[0]], e[1])
			from = append(from, e[0])
		}
	}
	if len(from) == 0 {
		return ts
	}
	for _, to := range missing {
		slices.Sort(to)
	}
	slices.Sort(from)
	metas := map[geom.Vector]STriMeta{}
	for i := range ts {
		for j := range 3 {
			if p := ts[i].vertex(j); len(missing[at[p]]) > 0 {
				metas[p] = ts[i].Meta
			}
		}
	}
	for _, start := range from {
		// Go on until a corner comes back: the path since is closed.
		path := []int32{start}
		for len(path) > 0 {
			last := path[len(path)-1]
			to := missing[last]
			if len(to) == 0 {
				break
			}
			missing[last] = to[1:]
			if k := slices.Index(path, to[0]); k >= 0 {
				ts = append(ts, w.hair(path[k:], metas[w.pts[path[k]]])...)
				path = path[:k+1]
				continue
			}
			path = append(path, to[0])
		}
	}
	return ts
}

// hair is the triangles that fill the gap round, all narrower than
// weldHair, or none where it is not filled by such. A gap along a line is
// filled as a triangle's area is; one that turns a corner, where two sides
// that meet both miss it, by its narrowest corners first.
func (w *meshWeld) hair(round []int32, meta STriMeta) []STriangle {
	wide := func(t STriangle) bool { return t.MinAltitude() >= weldHair }
	if ts := w.fill(nil, meta, slices.Clone(round)); !slices.ContainsFunc(ts, wide) {
		return ts
	}
	var ts []STriangle
	for left := slices.Clone(round); len(left) > 2; {
		n := len(left)
		at, best := 0, STriangle{}
		for k := range n {
			t := STriangleFrom(meta, w.pts[left[(k+n-1)%n]], w.pts[left[k]], w.pts[left[(k+1)%n]])
			if k == 0 || t.MinAltitude() < best.MinAltitude() {
				at, best = k, t
			}
		}
		if wide(best) {
			return nil
		}
		ts = append(ts, best)
		left = withoutSpurs(slices.Delete(left, at, at+1))
	}
	return ts
}

// withoutSpurs is the closed path round without the places where it goes
// out and back along one side, and without a corner twice in a row.
func withoutSpurs(round []int32) []int32 {
	for i := 0; i < len(round); {
		n := len(round)
		switch {
		case n < 3:
			return nil
		case round[i] == round[(i+1)%n]:
			round = slices.Delete(round, i, i+1)
			i = 0
		case round[(i+n-1)%n] == round[(i+1)%n]:
			round = slices.Delete(round, i, i+1)
			i = 0
		default:
			i++
		}
	}
	return round
}

// ear is the corner of the path round to cut off next. The path is a
// triangle with more corners along its sides, so what is cut off must not
// leave those of one side alone in a line: of the corners whose cut passes
// no other the widest is taken, for its longest side.
func (w *meshWeld) ear(round []int32) int {
	n := len(round)
	// Which way the path goes round, by its area.
	var area geom.Vector
	first := w.pts[round[0]]
	for i := range n {
		area = area.Plus(w.pts[round[i]].Minus(first).Cross(w.pts[round[(i+1)%n]].Minus(first)))
	}
	best, at, free := math.Inf(-1), 0, false
	for i := range n {
		a, b, c := w.pts[round[(i+n-1)%n]], w.pts[round[i]], w.pts[round[(i+1)%n]]
		ab, bc, ca := b.Minus(a), c.Minus(b), a.Minus(c)
		q := ab.Cross(bc).Dot(area) / max(ab.MagSquared(), bc.MagSquared(), ca.MagSquared())
		if free && q <= best {
			continue
		}
		passes := false
		for k := 2; k < n-1 && !passes; k++ {
			passes = w.pts[round[(i+k)%n]].OnLineSegment(a, c, weldLine)
		}
		if ok := !passes && q > 0; ok && !free || ok == free && q > best {
			best, at, free = q, i, ok
		}
	}
	return at
}
