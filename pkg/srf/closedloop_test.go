package srf

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
)

// sphereLoopSet is the half disc of radius r on the z axis, in the
// y=0 plane, wound as profileLoopSet winds its rectangle: two rational
// quarter arcs and the diameter along the axis.
func sphereLoopSet(r float64) *SBezierLoopSet {
	w := math.Sqrt(0.5)
	lo, mid, hi := geom.Vector{Z: -r}, geom.Vector{X: r}, geom.Vector{Z: r}
	a := SBezierFrom3(lo, geom.Vector{X: r, Z: -r}, mid)
	a.Weight[1] = w
	b := SBezierFrom3(mid, geom.Vector{X: r, Z: r}, hi)
	b.Weight[1] = w
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: lo}
	sbls.Outer.Curves = []SBezier{a, b, SBezierFrom2(hi, lo)}
	return sbls
}

// patchUpSphere is a lathed sphere of radius r about c, turned so that
// the middle of its first curved patch faces +Z: a cap about the top
// then lies inside that one patch. It is lathed at tol.
func patchUpSphere(r float64, c geom.Vector, tol Tolerance) *SShell {
	sh := SShell{Tol: tol}
	sh.MakeFromRevolutionOf(sphereLoopSet(r), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
	var d geom.Vector
	for i := range sh.Surface {
		if s := &sh.Surface[i]; s.DegM > 1 || s.DegN > 1 {
			d = s.PointAt(0.5, 0.5).WithMagnitude(1)
			break
		}
	}
	// Z goes to u x v = d under FromBasis(u, v); its inverse takes d to Z.
	u := geom.Vector{Z: 1}.Cross(d).WithMagnitude(1)
	if u.Magnitude() < 0.5 {
		u = geom.Vector{X: 1}
	}
	q := geom.QuaternionFromBasis(u, d.Cross(u)).Inverse()
	out := SShell{Tol: tol}
	out.MakeFromTransformationOf(&sh, c, q, 1)
	return &out
}

// capVolume is the volume of a spherical cap of height k on a sphere of
// radius r.
func capVolume(r, k float64) float64 { return math.Pi * k * k * (3*r - k) / 3 }

// meshIsSound reports whether the shell's mesh is watertight and does
// not cross itself.
func meshIsSound(sh *SShell) bool {
	var m SMesh
	sh.TriangulateInto(&m)
	return meshSound(&m)
}

// meshSound reports whether m is watertight and does not cross itself.
func meshSound(m *SMesh) bool {
	if m.IsEmpty() {
		return false
	}
	var naked SEdgeList
	var inters, leaks bool
	SKdNodeFrom(m).MakeCertainEdgesInto(&naked, EdgeNakedOrSelfInter, true, &inters, &leaks, 0)
	return !inters && !leaks && len(naked.Edges) == 0
}

// soundVolume meshes sh once and gives the mesh's volume and whether it
// is sound, as meshIsSound says. A test that asks both of meshIsSound
// and shellVolume meshes the shell twice, and at a fine chord the
// meshing, not the Boolean, is most of its time.
func soundVolume(sh *SShell) (float64, bool) {
	var m SMesh
	sh.TriangulateInto(&m)
	return m.CalculateVolume(), meshSound(&m)
}

// TestSphereThroughFace unites a box with a sphere that bulges through
// its top face in a small cap. The circle where they meet crosses no
// trim edge of either surface, so only the search for closed loops
// inside the patches finds it.
func TestSphereThroughFace(t *testing.T) {
	t.Parallel()
	tol := Tol(0.005, 20)
	const r, top = 10.0, 9.3
	box := extrudedBox(geom.Vector{X: -15, Y: -15, Z: -15}, geom.Vector{X: 15, Y: 15, Z: top}, tol)
	sphere := patchUpSphere(r, geom.Vector{}, tol)
	boxV := 30 * 30 * (top + 15)
	capVol := capVolume(r, r-top)
	for _, c := range []struct {
		name string
		op   SurfaceCombineAs
		want float64
	}{
		{"union", SurfaceUnion, boxV + capVol},
		{"difference", SurfaceDiff, boxV - (4*math.Pi*r*r*r/3 - capVol)},
		{"intersection", SurfaceInter, 4*math.Pi*r*r*r/3 - capVol},
	} {
		var out SShell
		out.MakeFromBoolean(box, sphere, c.op)
		if out.BooleanFailed {
			t.Errorf("%s: boolean failed", c.name)
			continue
		}
		if !meshIsSound(&out) {
			t.Errorf("%s: mesh not watertight", c.name)
		}
		// The mesh's chords lose a little of the sphere: at most the chord
		// tolerance over its area, the most a mesh within the tolerance
		// can lose.
		sphereArea := 4*math.Pi*r*r - 2*math.Pi*r*(r-top)
		if got := shellVolume(&out); math.Abs(got-c.want) > tol.ChordTolMm()*sphereArea {
			t.Errorf("%s: volume %.4f, want %.4f", c.name, got, c.want)
		}
	}
}

// sphereFaceCase unites, subtracts and intersects the box below z = top
// with a sphere of radius r at c, and checks each result: the Boolean
// succeeds, the mesh is watertight, and the volumes add up as sets do,
// union + intersection = box + sphere and difference + intersection =
// box, to a small fraction of the sphere's volume. The solids are
// built at tol.
func sphereFaceCase(r, top float64, c geom.Vector, tol Tolerance) error {
	box := func() *SShell {
		return extrudedBox(geom.Vector{X: -20, Y: -20, Z: -20}, geom.Vector{X: 20, Y: 20, Z: top}, tol)
	}
	vols := map[SurfaceCombineAs]float64{}
	for _, op := range []SurfaceCombineAs{SurfaceUnion, SurfaceDiff, SurfaceInter} {
		var out SShell
		out.MakeFromBoolean(box(), patchUpSphere(r, c, tol), op)
		if out.BooleanFailed {
			return fmt.Errorf("%v: boolean failed", op)
		}
		v, sound := soundVolume(&out)
		if !sound {
			return fmt.Errorf("%v: mesh not watertight", op)
		}
		vols[op] = v
	}
	boxV, sphereV := shellVolume(box()), shellVolume(patchUpSphere(r, c, tol))
	allow := 1e-2 * sphereV
	if d := vols[SurfaceUnion] + vols[SurfaceInter] - boxV - sphereV; math.Abs(d) > allow {
		return fmt.Errorf("union + intersection off by %.4g", d)
	}
	if d := vols[SurfaceDiff] + vols[SurfaceInter] - boxV; math.Abs(d) > allow {
		return fmt.Errorf("difference + intersection off by %.4g", d)
	}
	return nil
}

// TestSphereThroughFaceSweep runs sphereFaceCase over the sphere's
// radius, how far it bulges through the face, and where it sits under
// the face: small caps lie inside one patch of the sphere, larger ones
// cross its seams.
func TestSphereThroughFaceSweep(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	grid := sweep.Grid{
		Parallel: true,
		Axes: []sweep.Axis{
			sweep.Floats("r", 3, 7, 10),
			sweep.Floats("bulge", 0.02, 0.05, 0.1, 0.2, 0.4),
			sweep.Floats("dx", 0, 0.37, 1.9),
			sweep.Floats("dy", 0, -0.61, 2.3),
		},
		MaxFailRate: sphereFaceMaxFailRate,
		Sample:      12,
	}
	grid.Run(func(p sweep.Point) error {
		r := p.Float("r")
		c := geom.Vector{X: p.Float("dx"), Y: p.Float("dy")}
		return sphereFaceCase(r, r*(1-p.Float("bulge")), c, tol)
	}).Require(t)
}

// sphereFaceMaxFailRate is the fraction of TestSphereThroughFaceSweep's
// grid allowed to fail: none since roadmap 24.1. The last, a cap so
// small (bulge 0.02) that its patch's grid kept clear of it, joined
// two points of the cut on either side of a patch's seam by an edge
// lying in the box's face (splitTrimDiagonals). It was 1 of 135 after
// roadmap 13.2, which mended nine intersections whose band of sphere
// laid a sliver flat on the plane's face (folded in triangulate.go);
// 10 on 2026-10-02 and 2026-10-03, and 99 before the closed loops were
// searched for.
const sphereFaceMaxFailRate = 0

// crossedCylinder is a solid cylinder of radius r, along x through the
// point (0, dy, 0) turned by angle degrees about y, long enough to
// pass through the solid cylinder of radius 5 and height 20 on the z
// axis. It is built at tol.
func crossedCylinder(r, dy, angle float64, tol Tolerance) *SShell {
	cyl := lathedTube(0, r, -30, 30, tol)
	// Lay it along x, then turn it about y.
	q := geom.QuaternionFromAxisAngle(geom.Vector{Y: 1}, (90+angle)*math.Pi/180)
	out := SShell{Tol: tol}
	out.MakeFromTransformationOf(cyl, geom.Vector{Y: dy, Z: 10}, q, 1)
	return &out
}

// cylinderCase combines the upright cylinder with a crossed one and
// checks the results as sphereFaceCase does, the solids built at tol.
func cylinderCase(r, dy, angle float64, tol Tolerance) error {
	upright := func() *SShell { return lathedTube(0, 5, 0, 20, tol) }
	vols := map[SurfaceCombineAs]float64{}
	for _, op := range []SurfaceCombineAs{SurfaceUnion, SurfaceDiff, SurfaceInter} {
		var out SShell
		out.MakeFromBoolean(upright(), crossedCylinder(r, dy, angle, tol), op)
		if out.BooleanFailed {
			return fmt.Errorf("%v: boolean failed", op)
		}
		v, sound := soundVolume(&out)
		if !sound {
			return fmt.Errorf("%v: mesh not watertight", op)
		}
		vols[op] = v
	}
	a, b := shellVolume(upright()), shellVolume(crossedCylinder(r, dy, angle, tol))
	allow := 1e-2 * math.Min(a, b)
	if d := vols[SurfaceUnion] + vols[SurfaceInter] - a - b; math.Abs(d) > allow {
		return fmt.Errorf("union + intersection off by %.4g", d)
	}
	if d := vols[SurfaceDiff] + vols[SurfaceInter] - a; math.Abs(d) > allow {
		return fmt.Errorf("difference + intersection off by %.4g", d)
	}
	return nil
}

// TestSphereCapNoFold intersects a sphere with the box below a plane
// that cuts it well above its middle: the band of sphere next to the
// flat cap must not lay a triangle of three rim points flat on the
// cap's face, which overlaps it (roadmap 13.2).
func TestSphereCapNoFold(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	r := 7.0
	box := extrudedBox(geom.Vector{X: -20, Y: -20, Z: -20}, geom.Vector{X: 20, Y: 20, Z: r * 0.6}, tol)
	out := SShell{Tol: tol}
	out.MakeFromBoolean(box, patchUpSphere(r, geom.Vector{}, tol), SurfaceInter)
	if out.BooleanFailed || !meshIsSound(&out) {
		t.Fatalf("failed %v, sound %v", out.BooleanFailed, meshIsSound(&out))
	}
}

// TestSphereCutAlongAxis cuts a lathed sphere by a plane parallel to
// its axis, a little off it, so that the circle of the cut runs near
// both poles: the sphere's patches there must not join two points of
// that circle by an edge, which lies in the plane's face, inside its
// outline, and crosses its triangles (roadmap 24.1).
func TestSphereCutAlongAxis(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	const r = 7.0
	sphere := func() *SShell {
		sh := SShell{Tol: tol}
		sh.MakeFromRevolutionOf(sphereLoopSet(r), geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
		return &sh
	}
	for _, x := range []float64{0.146 * r, 0.3 * r, 0.6 * r} {
		box := extrudedBox(geom.Vector{X: x, Y: -20, Z: -20}, geom.Vector{X: 20, Y: 20, Z: 20}, tol)
		for _, op := range []SurfaceCombineAs{SurfaceDiff, SurfaceInter} {
			out := SShell{Tol: tol}
			out.MakeFromBoolean(sphere(), box, op)
			if out.BooleanFailed || !meshIsSound(&out) {
				t.Errorf("x = %g, %v: failed %v, sound %v", x, op, out.BooleanFailed, meshIsSound(&out))
			}
		}
	}
}

// TestCylinderAcrossEndSeam crosses the upright cylinder at 45 degrees
// so that the ellipse where the crossed one meets the upright's flat
// end runs across the seam between two quarters of that end. Each
// quarter must get its own part of the curve, split at the seam, or
// neither quarter's trim closes and the union fails (roadmap 13.2).
func TestCylinderAcrossEndSeam(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	if err := cylinderCase(4, 0.7, 60, tol); err != nil {
		t.Fatal(err)
	}
	out := SShell{Tol: tol}
	out.MakeFromBoolean(lathedTube(0, 5, 0, 20, tol), crossedCylinder(4, 0.7, 45, tol), SurfaceUnion)
	if out.BooleanFailed || !meshIsSound(&out) {
		t.Fatalf("union: failed %v, sound %v", out.BooleanFailed, meshIsSound(&out))
	}
}

// TestCylinderThroughCylinderSweep crosses cylinders over the second's
// radius, its offset from the first's axis and its angle to the first.
func TestCylinderThroughCylinderSweep(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	grid := sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 1, 2.5, 4),
			sweep.Floats("dy", 0, 0.7, 2.9),
			sweep.Floats("angle", 0, 15, 30, 45, 60, 75),
		},
		MaxFailRate: cylinderMaxFailRate,
		Sample:      10,
		Parallel:    true,
	}
	grid.Run(func(p sweep.Point) error {
		return cylinderCase(p.Float("r"), p.Float("dy"), p.Float("angle"), tol)
	}).Require(t)
}

// cylinderMaxFailRate is the fraction of TestCylinderThroughCylinderSweep's
// grid allowed to fail: none since roadmap 24.1. The last two, from
// 13.2 to 24.1, were differences (r=4 at dy=0, 30 degrees, and dy=0.7,
// 45 degrees) where the crossed cylinder's seam pierces the upright
// wall: the wall's strip there was ear-clipped into a sliver the full
// height of the wall with the pierce point a hair off its long edge,
// which turned over in xyz (SContour.grazed). It was 2 from 13.2 to
// 24.1, 11 on 2026-10-03 and 19 on 2026-10-02.
const cylinderMaxFailRate = 0

// sweepTol is the tolerance the sweeps run at: fine enough that the
// volumes of the meshes add up as the solids' do.
func sweepTol() Tolerance { return Tol(0.01, 20) }

// lathedCone is the solid cone of base radius r on z = 0 and apex at
// height h on the z axis, lathed from a triangle: its curved patches
// fold to a point at the apex. It is lathed at tol.
func lathedCone(r, h float64, tol Tolerance) *SShell {
	p := []geom.Vector{{}, {X: r}, {Z: h}}
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: p[0]}
	for i := range p {
		sbls.Outer.Curves = append(sbls.Outer.Curves, SBezierFrom2(p[i], p[(i+1)%3]))
	}
	sh := SShell{Tol: tol}
	sh.MakeFromRevolutionOf(sbls, geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
	return &sh
}

// coneSegment is the volume of the part of the cone of base radius r
// and height h beyond the plane x = d.
func coneSegment(r, h, d float64) float64 {
	const n = 20000
	v := 0.0
	for i := range n {
		z := (float64(i) + 0.5) * h / n
		if rz := r * (1 - z/h); rz > d {
			v += (rz*rz*math.Acos(d/rz) - d*math.Sqrt(rz*rz-d*d)) * h / n
		}
	}
	return v
}

// TestConeCutNearApex cuts a cone by planes parallel to its axis,
// near it: the cut runs up close to the apex, where the curved patches
// fold to a point. Each patch's outline in uv must run along the
// folded side, not across the patch on a diagonal to one corner of
// it, or the Boolean drops part of the cut; and the patch, which has
// no grid along its straight lines, must not be meshed by chords
// across the cone (roadmap 24.2).
func TestConeCutNearApex(t *testing.T) {
	t.Parallel()
	tol := sweepTol()
	const r, h = 6.0, 9.0
	cone := lathedCone(r, h, tol)
	whole := math.Pi * r * r * h / 3
	for _, d := range []float64{0.4, 0.8772, 2} {
		box := extrudedBox(geom.Vector{X: d, Y: -20, Z: -20}, geom.Vector{X: 20, Y: 20, Z: 20}, tol)
		want := map[SurfaceCombineAs]float64{SurfaceDiff: whole - coneSegment(r, h, d), SurfaceInter: coneSegment(r, h, d)}
		for _, op := range []SurfaceCombineAs{SurfaceDiff, SurfaceInter} {
			out := SShell{Tol: tol}
			out.MakeFromBoolean(cone, box, op)
			if out.BooleanFailed || !meshIsSound(&out) {
				t.Errorf("d = %g, %v: failed %v, sound %v", d, op, out.BooleanFailed, meshIsSound(&out))
				continue
			}
			if got := shellVolume(&out); math.Abs(got-want[op]) > 5e-3*whole {
				t.Errorf("d = %g, %v: volume %.4f, want %.4f", d, op, got, want[op])
			}
		}
	}
}

// drop is a solid lathed about the z axis from one cubic, from the origin
// out to about w and up to h, narrow at the top as a drop is, leaning by
// angle about y and moved to c.
func drop(w, h, angle float64, c geom.Vector, tol Tolerance) *SShell {
	lo, hi := geom.Vector{}, geom.Vector{Z: h}
	sbls := &SBezierLoopSet{Normal: geom.Vector{Y: 1}, Point: lo}
	sbls.Outer.Curves = []SBezier{
		SBezierFrom4(lo, geom.Vector{X: w, Z: -h / 5}, geom.Vector{X: 1.6 * w, Z: 1.1 * h}, hi),
		SBezierFrom2(hi, lo),
	}
	sh := SShell{Tol: tol}
	sh.MakeFromRevolutionOf(sbls, geom.Vector{}, geom.Vector{Z: 1}, core.RGBA{}, noFaces{})
	// A quarter's middle faces x, so that the drops meet inside a patch of each.
	turn := geom.QuaternionFromAxisAngle(geom.Vector{Y: 1}, angle).Times(geom.QuaternionFromAxisAngle(geom.Vector{Z: 1}, math.Pi/4))
	out := SShell{Tol: tol}
	out.MakeFromTransformationOf(&sh, c, turn, 1)
	return &out
}

// TestLoopFoundAtCoarseTolerance: two lathed drops that run into each
// other in a loop inside one patch of each. The march round the loop took
// a step so long, at a chord tolerance of a fiftieth of their size, that
// its end was still a few millionths of a millimetre off the two
// surfaces after the projection's ten rounds; it was taken for the
// loop's leaving the patch, the loop was dropped, and the solid was the
// two drops standing in each other, with nothing said.
func TestLoopFoundAtCoarseTolerance(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		chord, w1, h1, w2, h2, angle float64
		at                           geom.Vector
	}{
		{2, 40, 113, 34, 122, 2.7, geom.Vector{X: -57, Y: 6, Z: 24}},
		{3, 34, 148, 29, 136, 3.3, geom.Vector{X: -42, Y: -14, Z: 59}},
		{4, 47, 129, 51, 133, 3.2, geom.Vector{X: -53, Y: 13, Z: 24}},
		{4, 40, 137, 27, 113, 2.9, geom.Vector{X: -45, Y: -2, Z: 21}},
		{3, 50, 120, 43, 150, 3.4, geom.Vector{X: -64, Y: 8, Z: 45}},
		{4, 44, 115, 30, 146, 3.2, geom.Vector{X: -55, Y: 14, Z: 51}},
	} {
		t.Run(fmt.Sprintf("%g_%g", c.chord, c.w1), func(t *testing.T) {
			t.Parallel()
			// The length of the loop where the two meet, in the result
			// of op at a chord tolerance.
			loop := func(chord float64, op SurfaceCombineAs) float64 {
				tol := Tol(chord, 20)
				out := SShell{Tol: tol}
				out.MakeFromBoolean(drop(c.w1, c.h1, 0, geom.Vector{}, tol), drop(c.w2, c.h2, c.angle, c.at, tol), op)
				if out.BooleanFailed || !meshIsSound(&out) {
					t.Errorf("chord %g, %v: failed %v, or not sound", chord, op, out.BooleanFailed)
				}
				l := 0.0
				for _, sc := range out.Curve {
					for k := 1; sc.Source == CurveSourceIntersection && k < len(sc.Points); k++ {
						l += sc.Points[k].P.Minus(sc.Points[k-1].P).Magnitude()
					}
				}
				return l
			}
			want := loop(0.25, SurfaceUnion)
			for _, op := range []SurfaceCombineAs{SurfaceUnion, SurfaceDiff, SurfaceInter} {
				if got := loop(c.chord, op); math.Abs(got-want) > 0.15*want {
					t.Errorf("%v: the two meet along %g mm, want %g", op, got, want)
				}
			}
		})
	}
}
