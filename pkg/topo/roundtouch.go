package topo

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// flatFace is a face on a plane, by its outward normal.
type flatFace struct {
	f int
	n geom.Vector
}

// roundFace is a face on a cylinder.
type roundFace struct {
	f  int
	on srf.RoundFace
}

// RoundTouches lists the lines along which a cylinder of the solid touches
// a flat face of it, as a hole's side the side of its block, or another
// cylinder, as the hole beside it, leaving a wall of no thickness. The mesh
// shows such a line (MeshLies) only where it runs through its vertices:
// elsewhere the chords leave a gap of up to their sag. A face that ends
// where it meets the cylinder smoothly, as beside a fillet, touches nothing.
func (t *Topology) RoundTouches() [][]geom.Vector {
	var flats []flatFace
	var rounds []roundFace
	for f := range t.Faces {
		if n, ok := t.planarNormal(f); ok {
			flats = append(flats, flatFace{f, n})
		} else if s := t.Surface(f); s != nil {
			if on, ok := srf.RoundFaceOf(s); ok && !on.IsCone() {
				rounds = append(rounds, roundFace{f, on})
			}
		}
	}
	var segs [][2]geom.Vector
	for i, r := range rounds {
		for _, fl := range flats {
			// The axis to the plane, square to it.
			h := t.Surface(fl.f).Ctrl[0][0].Minus(r.on.Point).Dot(fl.n)
			if math.Abs(math.Abs(h)-r.on.Radius) > geom.LengthEps {
				continue
			}
			if lo, hi, ok := t.spanOfBoth(r.f, fl.f, r.on.Axis); ok && math.Abs(r.on.Axis.Dot(fl.n))*(hi-lo) < geom.LengthEps {
				foot := r.on.Point.Plus(fl.n.ScaledBy(h))
				segs = append(segs, t.touching(foot, r.on.Axis, lo, hi, t.roundSide(r, rounds), t.flatSide(fl, r.on.Axis, flats))...)
			}
		}
		for _, o := range rounds[:i] {
			foot, ok := touchingRounds(r.on, o.on)
			if !ok {
				continue
			}
			if lo, hi, ok := t.spanOfBoth(r.f, o.f, r.on.Axis); ok && r.on.Axis.Cross(o.on.Axis).Magnitude()*(hi-lo) < geom.LengthEps {
				segs = append(segs, t.touching(foot, r.on.Axis, lo, hi, t.roundSide(r, rounds), t.roundSide(o, rounds))...)
			}
		}
	}
	return joinLying(segs)
}

// touchingRounds is a point of the line two cylinders of parallel axes
// touch along, one beside the other or inside it; false where they don't,
// or are one cylinder.
func touchingRounds(a, b srf.RoundFace) (geom.Vector, bool) {
	if a.Axis.Cross(b.Axis).Magnitude() > 1e-6 {
		return geom.Vector{}, false
	}
	d := b.Point.Minus(a.Point)
	d = d.Minus(a.Axis.ScaledBy(d.Dot(a.Axis)))
	apart := d.Magnitude()
	if apart < geom.LengthEps {
		return geom.Vector{}, false
	}
	d = d.ScaledBy(1 / apart)
	switch {
	case math.Abs(apart-(a.Radius+b.Radius)) < geom.LengthEps, math.Abs(apart-(a.Radius-b.Radius)) < geom.LengthEps:
		return a.Point.Plus(d.ScaledBy(a.Radius)), true
	case math.Abs(apart-(b.Radius-a.Radius)) < geom.LengthEps:
		return a.Point.Minus(d.ScaledBy(a.Radius)), true
	}
	return geom.Vector{}, false
}

// touchSide is one of two surfaces that touch along a line: the faces of
// the solid on it, and the point of it a small way round, or across, from
// x on the line, to either side by the sign of the way.
type touchSide struct {
	faces  []int
	beside func(x geom.Vector, way float64) geom.Vector
}

// roundSide is the cylinder of r as a side.
func (t *Topology) roundSide(r roundFace, rounds []roundFace) touchSide {
	var faces []int
	for _, o := range rounds {
		if math.Abs(o.on.Radius-r.on.Radius) < geom.LengthEps && o.on.Axis.Cross(r.on.Axis).Magnitude() < 1e-6 &&
			o.on.Point.DistanceToLine(r.on.Point, r.on.Axis) < geom.LengthEps {
			faces = append(faces, o.f)
		}
	}
	return touchSide{faces, func(x geom.Vector, way float64) geom.Vector {
		c := r.on.Point.Plus(r.on.Axis.ScaledBy(x.Minus(r.on.Point).Dot(r.on.Axis)))
		sin, cos := math.Sincos(way / r.on.Radius)
		out := x.Minus(c)
		return c.Plus(out.ScaledBy(cos)).Plus(r.on.Axis.Cross(out).ScaledBy(sin))
	}}
}

// flatSide is the plane of fl, touched along a line in the direction
// along, as a side.
func (t *Topology) flatSide(fl flatFace, along geom.Vector, flats []flatFace) touchSide {
	var faces []int
	at := t.Surface(fl.f).Ctrl[0][0]
	for _, o := range flats {
		if o.n.Dot(fl.n) > 1-1e-9 && math.Abs(t.Surface(o.f).Ctrl[0][0].Minus(at).Dot(fl.n)) < geom.LengthEps {
			faces = append(faces, o.f)
		}
	}
	across := along.Cross(fl.n)
	return touchSide{faces, func(x geom.Vector, way float64) geom.Vector { return x.Plus(across.ScaledBy(way)) }}
}

// spanOfBoth is how far along the unit axis both faces reach; false where
// that is no length.
func (t *Topology) spanOfBoth(f, g int, axis geom.Vector) (lo, hi float64, ok bool) {
	lo, hi = t.spanAlong(f, axis)
	glo, ghi := t.spanAlong(g, axis)
	lo, hi = max(lo, glo), min(hi, ghi)
	return lo, hi, hi-lo >= liesLeast
}

// spanAlong is how far face f's edges reach along the unit axis.
func (t *Topology) spanAlong(f int, axis geom.Vector) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, l := range t.Faces[f].Loops {
		for _, ce := range t.Loops[l].CoEdges {
			for _, p := range t.Edges[t.CoEdges[ce].Edge].Points {
				h := p.Dot(axis)
				lo, hi = min(lo, h), max(hi, h)
			}
		}
	}
	return lo, hi
}

const (
	// touchSteps is into how many parts the line two faces touch along is
	// cut between two vertices of theirs, each asked about at its middle:
	// a hole may cross it there.
	touchSteps = 4
	// touchBeside is how far to either side of the line, in mm, both faces
	// must go on.
	touchBeside = 100 * geom.LengthEps
)

// touching are the parts, from lo to hi along the axis, of the line through
// foot along it where the solid has both a's and b's faces, going on to both
// sides.
func (t *Topology) touching(foot, axis geom.Vector, lo, hi float64, a, b touchSide) [][2]geom.Vector {
	cuts := []float64{lo, hi}
	for _, f := range slices.Concat(a.faces, b.faces) {
		for _, l := range t.Faces[f].Loops {
			for _, ce := range t.Loops[l].CoEdges {
				if z := t.Vertices[t.Start(ce)].P.Dot(axis); z > lo && z < hi {
					cuts = append(cuts, z)
				}
			}
		}
	}
	slices.Sort(cuts)
	at := func(z float64) geom.Vector { return foot.Plus(axis.ScaledBy(z - foot.Dot(axis))) }
	var segs [][2]geom.Vector
	for i := 1; i < len(cuts); i++ {
		if cuts[i]-cuts[i-1] < liesLeast {
			continue
		}
		step := (cuts[i] - cuts[i-1]) / touchSteps
		for k := range touchSteps {
			z := cuts[i-1] + float64(k)*step
			if x := at(z + step/2); t.goesOn(a, x) && t.goesOn(b, x) {
				segs = append(segs, [2]geom.Vector{at(z), at(z + step)})
			}
		}
	}
	return segs
}

// goesOn reports whether the solid has faces of s on both sides of x.
func (t *Topology) goesOn(s touchSide, x geom.Vector) bool {
	return t.onOneOf(s.faces, s.beside(x, -touchBeside)) && t.onOneOf(s.faces, s.beside(x, touchBeside))
}

// onOneOf reports whether p is on one of the faces, its edges included.
func (t *Topology) onOneOf(faces []int, p geom.Vector) bool {
	return slices.ContainsFunc(faces, func(f int) bool {
		s := t.Surface(f)
		var u, v float64
		s.ClosestPointToUV(p, &u, &v, true)
		q := s.PointAt(u, v)
		return q.Equals(p) && (t.overFace(f, s, u, v) || t.onBoundary(f, q))
	})
}
