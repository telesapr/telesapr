package sketch

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A wedge has to reach out of the solid, past the two faces and past an
// open end of the edge: a side of it lying on a face would leave the
// Boolean a face on a face, and an end face may lean out over the edge's
// end. How far is free, as long as nothing else of the solid is there.
// So each reach starts at the chamfer's distances, twice them at an end,
// and is halved until only the edge's own corner is within it.

// wedgeTouch is the least a wedge reaches out: what stands nearer than
// this touches.
const wedgeTouch = 100 * core.LengthEps

// halfSpace is the points p with n·p at most d; n is a unit vector.
type halfSpace struct {
	n geom.Vector
	d float64
}

// behind is the half space whose outward normal at p is n.
func behind(p, n geom.Vector) halfSpace {
	n = n.WithMagnitude(1)
	return halfSpace{n: n, d: n.Dot(p)}
}

// beyond is the other side of h.
func (h halfSpace) beyond() halfSpace { return halfSpace{n: h.n.ScaledBy(-1), d: -h.d} }

// wedge is what a chamfer cuts an edge with: the triangle tri, across the
// edge at its start, swept by along, less what is outside caps.
type wedge struct {
	tri   [3]geom.Vector
	along geom.Vector
	caps  []halfSpace
}

// shell is the wedge as a solid.
func (w *wedge) shell(tol srf.Tolerance, color core.RGBA) srf.SShell {
	s := srf.SShell{Tol: tol}
	s.MakePrism(w.tri[:], geom.Vector{}, w.along, color)
	for _, c := range w.caps {
		// A block on the cap's plane, wider than the wedge is long.
		r := 2 * w.along.Magnitude()
		for i := range w.tri {
			r += w.tri[i].Minus(w.tri[(i+1)%3]).Magnitude()
		}
		o := w.tri[0].Plus(w.along.ScaledBy(0.5))
		o = o.Plus(c.n.ScaledBy(c.d - c.n.Dot(o)))
		u := c.n.NormalDir(0).WithMagnitude(2 * r)
		v := c.n.Cross(u).WithMagnitude(2 * r)
		off := srf.SShell{Tol: tol}
		off.MakePrism([]geom.Vector{
			o.Plus(u).Plus(v), o.Minus(u).Plus(v), o.Minus(u).Minus(v), o.Plus(u).Minus(v),
		}, geom.Vector{}, c.n.ScaledBy(2*r), color)
		var cut srf.SShell
		cut.MakeFromDifferenceOf(&s, &off)
		s = cut
	}
	return s
}

// wedgeSides are the three sides of a wedge with the cross section tri,
// swept along ed.
func wedgeSides(tri [3]geom.Vector, ed geom.Vector) []halfSpace {
	out := make([]halfSpace, 0, 3)
	for i := range tri {
		p, q, r := tri[i], tri[(i+1)%3], tri[(i+2)%3]
		n := q.Minus(p).Cross(ed)
		if n.Dot(r.Minus(p)) > 0 {
			n = n.ScaledBy(-1)
		}
		out = append(out, behind(p, n))
	}
	return out
}

// trianglesWithin calls found for the triangles of mesh that have a part
// inside all of hs, not only on their planes, until it returns true, and
// reports whether it did.
func trianglesWithin(mesh *srf.SMesh, hs []halfSpace, found func(t *srf.STriangle) bool) bool {
	const inset = 10 * core.LengthEps
	var poly, next []geom.Vector
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		poly = append(poly[:0], t.A, t.B, t.C)
		for _, h := range hs {
			next = next[:0]
			for k, p := range poly {
				q := poly[(k+1)%len(poly)]
				dp, dq := h.n.Dot(p)-h.d+inset, h.n.Dot(q)-h.d+inset
				if dp < 0 {
					next = append(next, p)
				}
				if dp < 0 != (dq < 0) {
					next = append(next, p.Plus(q.Minus(p).ScaledBy(dp/(dp-dq))))
				}
			}
			poly, next = next, poly
			if len(poly) == 0 {
				break
			}
		}
		if len(poly) > 0 && found(t) {
			return true
		}
	}
	return false
}

// clearOf reports whether nothing of mesh is inside hs.
func clearOf(mesh *srf.SMesh, hs ...halfSpace) bool {
	return !trianglesWithin(mesh, hs, func(*srf.STriangle) bool { return true })
}

// endFacet is a triangle at an end of an edge, by its outward normal and
// its face, that is of neither of the edge's own two faces.
type endFacet struct {
	n    geom.Vector
	face srf.FaceID
}

// touches reports whether p is on a side of t.
func touches(t *srf.STriangle, p geom.Vector) bool {
	const tol = 10 * core.LengthEps
	v := [3]geom.Vector{t.A, t.B, t.C}
	for i := range v {
		a, ab := v[i], v[(i+1)%3].Minus(v[i])
		s := 0.0
		if l2 := ab.MagSquared(); l2 > 0 {
			s = max(0, min(1, p.Minus(a).Dot(ab)/l2))
		}
		if p.Minus(a.Plus(ab.ScaledBy(s))).Magnitude() < tol {
			return true
		}
	}
	return false
}

// endFacets are the facets of mesh at p, one of each normal, but those
// that lie as the edge's faces, whose outward normals are n1 and n2.
func endFacets(mesh *srf.SMesh, p, n1, n2 geom.Vector) []endFacet {
	var out []endFacet
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		if !touches(t, p) {
			continue
		}
		n := t.Normal().WithMagnitude(1)
		same := func(o geom.Vector) bool { return n.Minus(o).Magnitude() < 1e-4 }
		if n.Magnitude() < 0.5 || same(n1) || same(n2) ||
			slices.ContainsFunc(out, func(f endFacet) bool { return same(f.n) }) {
			continue
		}
		out = append(out, endFacet{n: n, face: t.Meta.Face})
	}
	return out
}

// meshCurvesOn reports whether the edge from a to b of a solid of
// triangles runs on round a rounded corner: a curved face at an end of it
// goes smoothly on from the edge, along one of the edge's own two faces.
// The points of a curved face are told from those of flat faces side by
// side by their face, which an imported mesh's have none of.
func meshCurvesOn(mesh *srf.SMesh, a, b geom.Vector) bool {
	own := edgeFaceNormals(mesh, a, b)
	if len(own) != 2 {
		return false
	}
	for _, e := range [2][2]geom.Vector{{a, b}, {b, a}} {
		p, dir := e[0], e[0].Minus(e[1])
		for _, f := range endFacets(mesh, p, own[0], own[1]) {
			if f.face != 0 && (leavesSmoothly(mesh, f.face, p, dir, own[0]) || leavesSmoothly(mesh, f.face, p, dir, own[1])) {
				return true
			}
		}
	}
	return false
}

// leavesSmoothly reports whether the rim of the curved face f of mesh, in
// the plane through p with normal n, leaves p along dir. The angle from a
// circle's tangent to a chord is the one the chord is seen under from any
// other point of the circle, so three points of the rim tell.
func leavesSmoothly(mesh *srf.SMesh, f srf.FaceID, p, dir, n geom.Vector) bool {
	const tol = 10 * core.LengthEps
	rim := []geom.Vector{p}
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		if t.Meta.Face != f {
			continue
		}
		for _, v := range [3]geom.Vector{t.A, t.B, t.C} {
			if math.Abs(v.Minus(p).Dot(n)) < tol && !slices.ContainsFunc(rim, func(o geom.Vector) bool { return o.Minus(v).Magnitude() < tol }) {
				rim = append(rim, v)
			}
		}
	}
	if len(rim) < 3 {
		return false
	}
	slices.SortFunc(rim, func(u, v geom.Vector) int {
		return cmp.Compare(u.Minus(p).MagSquared(), v.Minus(p).MagSquared())
	})
	angle := func(u, v geom.Vector) float64 { return math.Atan2(u.Cross(v).Magnitude(), u.Dot(v)) }
	chord := rim[1].Minus(p)
	seen := angle(p.Minus(rim[2]), rim[1].Minus(rim[2]))
	// A quarter over, for a rim that is no circle.
	return seen > 1e-6 && angle(dir, chord) < 1.25*seen
}

// wedgeEnd is one end of a wedge: how far past the edge's end it is
// swept, and the plane it is cut off at there, if it isn't square.
type wedgeEnd struct {
	past float64
	cap  *halfSpace
}

// wedgeMaker finds how far the wedge of an edge reaches.
type wedgeMaker struct {
	mesh   *srf.SMesh
	c      wedgeCorner
	label  string
	q1, q2 geom.Vector // from the edge to the chamfer's lines on its faces
	reach  float64     // what a wedge reaches past an open end, if it can
}

// section is the wedge's cross section at p on the edge's line, reaching
// out of the faces by the part out of the distances.
func (w *wedgeMaker) section(p geom.Vector, out float64) [3]geom.Vector {
	return [3]geom.Vector{p.Plus(w.q1), p.Plus(w.q2), p.Minus(w.q1.Plus(w.q2).ScaledBy(out))}
}

// outward is how far the wedge can reach out of the two faces, between
// the ends of the edge, with nothing of the solid in the way.
func (w *wedgeMaker) outward(a, b geom.Vector) (float64, error) {
	least := wedgeTouch / min(w.q1.Magnitude(), w.q2.Magnitude())
	for out := 1.0; out > least; out /= 2 {
		hs := append(wedgeSides(w.section(a, out), w.c.ed), behind(a, w.c.ed.ScaledBy(-1)), behind(b, w.c.ed))
		if clearOf(w.mesh, append(hs, behind(a, w.c.n1).beyond())...) &&
			clearOf(w.mesh, append(hs, behind(a, w.c.n2).beyond())...) {
			if out < 1 {
				// As far from what is there as from the faces.
				out /= 2
			}
			return out, nil
		}
	}
	return 0, fmt.Errorf("another part of the solid stands on a face within the chamfer's distance of %s", w.label)
}

// openEnd is the end of the wedge past the edge's end p, out along dir,
// where the solid doesn't go on: so far that it takes in all of the edge's
// corner, whose end face may lean out, and nothing past it. sides are the
// wedge's.
func (w *wedgeMaker) openEnd(p, dir geom.Vector, sides []halfSpace) (wedgeEnd, error) {
	facets := endFacets(w.mesh, p, w.c.n1, w.c.n2)
	within := func(more ...halfSpace) []halfSpace { return append(slices.Clone(sides), more...) }
	// at is how far along dir the plane h is from p, off the edge's
	// line by q.
	at := func(h halfSpace, q geom.Vector) float64 { return (h.d - h.n.Dot(p.Plus(q))) / h.n.Dot(dir) }
	capped := func(h halfSpace) wedgeEnd {
		s := w.section(geom.Vector{}, 1)
		past := max(at(h, s[0]), at(h, s[1]), at(h, s[2]))
		if h.n.Dot(dir) > 1-1e-9 {
			return wedgeEnd{past: at(h, geom.Vector{})}
		}
		return wedgeEnd{past: past + w.reach, cap: &h}
	}
	square := behind(p.Plus(dir.ScaledBy(w.reach)), dir)
	var flat []halfSpace
	for _, f := range facets {
		if f.n.Dot(dir) < 1e-2 {
			continue
		}
		end := behind(p, f.n)
		if max(at(end, w.q1), at(end, w.q2)) < w.reach-wedgeTouch && clearOf(w.mesh, within(end.beyond(), square)...) {
			return wedgeEnd{past: w.reach}, nil
		}
		for m := w.reach; m > wedgeTouch; m /= 2 {
			if h := behind(p.Plus(dir.ScaledBy(m)), f.n); clearOf(w.mesh, within(end.beyond(), h)...) {
				if m < w.reach {
					h = behind(p.Plus(dir.ScaledBy(m/2)), f.n)
				}
				return capped(h), nil
			}
		}
		flat = append(flat, end)
	}
	// The solid is past each end face right from its plane on: the end is
	// hollow, with the same face or another at p coming out past it, and
	// the wedge has to follow it; or another part touches the face.
	hollow := len(facets) != 1 || len(flat) != 1
	own := func(t *srf.STriangle) bool {
		return slices.ContainsFunc(facets, func(f endFacet) bool { return f.face == t.Meta.Face }) || touches(t, p)
	}
	if !hollow {
		near := behind(p.Plus(dir.ScaledBy(w.reach)), facets[0].n)
		hollow = trianglesWithin(w.mesh, within(flat[0].beyond(), near), own)
	}
	if !hollow {
		return capped(flat[0]), nil
	}
	onFace := func(t *srf.STriangle) bool {
		n := t.Normal().WithMagnitude(1)
		return n.Dot(w.c.n1) > 1-1e-6 || n.Dot(w.c.n2) > 1-1e-6
	}
	if trianglesWithin(w.mesh, within(behind(p, dir).beyond(), square), func(t *srf.STriangle) bool {
		return !own(t) && !onFace(t)
	}) {
		return wedgeEnd{}, fmt.Errorf("another part of the solid is too near the end of %s", w.label)
	}
	return wedgeEnd{past: w.reach}, nil
}

// chamferWedge is the wedge that cuts edge seg of the solid whose
// triangles are in mesh, at distance d. With a second distance d2,
// d lies on the face whose outward normal is first and d2 on the other.
// The chamfer's edges are segs, seg or a piece of it among them: one that
// meets seg where the solid goes on is at an inside corner, which wedges
// don't make.
func chamferWedge(mesh *srf.SMesh, seg chamferSegment, segs []chamferSegment, d, d2 float64, first geom.Vector) (*wedge, error) {
	c, err := cornerForWedge(mesh, seg, d)
	if err != nil {
		return nil, err
	}
	inside := func(p geom.Vector) bool { return mesh.WindingNumber(p) > 0.5 }
	// Face 1 goes on from the edge against w2, face 2 against w1.
	u1, u2 := c.w2.WithMagnitude(1).ScaledBy(-1), c.w1.WithMagnitude(1).ScaledBy(-1)
	d1, dd2 := d, d
	if d2 != 0 {
		// The first distance on the first face.
		if c.n1.Dot(first) > c.n2.Dot(first) {
			dd2 = d2
		} else {
			d1 = d2
		}
	}
	// The chamfer's lines on the faces must be on them: just under
	// each is solid, just over it is not.
	for _, f := range []struct {
		u, n geom.Vector
		d    float64
	}{{u1, c.n1, d1}, {u2, c.n2, dd2}} {
		q := c.mid.Plus(f.u.ScaledBy(f.d))
		if !inside(q.Minus(f.n.ScaledBy(c.probe))) || inside(q.Plus(f.n.ScaledBy(c.probe))) {
			return nil, fmt.Errorf("a distance of %g is wider than a face at %s", f.d, seg.label)
		}
	}
	w := wedgeMaker{mesh: mesh, c: c, label: seg.label,
		q1: u1.ScaledBy(d1), q2: u2.ScaledBy(dd2), reach: 2 * max(d1, dd2)}
	out, err := w.outward(seg.a, seg.b)
	if err != nil {
		return nil, err
	}
	sides := wedgeSides(w.section(seg.a, out), c.ed)
	end := func(p, dir geom.Vector) (wedgeEnd, error) {
		// A point as good as on the edge's line: a face that leans over
		// the end from it has it outside.
		q := p.Plus(dir.ScaledBy(0.01 * c.probe)).Plus(u1.Plus(u2).ScaledBy(1e-4 * c.probe))
		if !inside(q) {
			return w.openEnd(p, dir, sides)
		}
		if len(edgeFaceNormals(mesh, p, p.Plus(dir.ScaledBy(c.probe)))) == 2 {
			// The edge itself goes on.
			return wedgeEnd{}, nil
		}
		for _, o := range segs {
			if !o.arc && (o.a.Equals(p) || o.b.Equals(p)) && math.Abs(o.b.Minus(o.a).WithMagnitude(1).Dot(c.ed)) < 1-1e-6 {
				return wedgeEnd{}, fmt.Errorf("%s and %s: %w", seg.label, o.label, errWedgeCorner)
			}
		}
		return wedgeEnd{}, nil
	}
	before, err := end(seg.a, c.ed.ScaledBy(-1))
	if err != nil {
		return nil, err
	}
	after, err := end(seg.b, c.ed)
	if err != nil {
		return nil, err
	}
	cut := &wedge{
		tri:   w.section(seg.a.Minus(c.ed.ScaledBy(before.past)), out),
		along: c.ed.ScaledBy(before.past + c.length + after.past),
	}
	for _, e := range []wedgeEnd{before, after} {
		if e.cap != nil {
			cut.caps = append(cut.caps, *e.cap)
		}
	}
	return cut, nil
}
