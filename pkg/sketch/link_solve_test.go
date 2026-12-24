package sketch_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// placePart puts the part of link group g at to, turned by degrees about
// axis from how its file drew it.
func placePart(d *api.Doc, g api.Group, to, axis api.Vec, degrees float64) {
	d.With(func(sk *sketch.Sketch) {
		q := geom.QuaternionFromAxisAngle(axis.WithMagnitude(1), degrees*math.Pi/180)
		for i, v := range []float64{to.X, to.Y, to.Z, q.W, q.X, q.Y, q.Z} {
			sk.MustParam(g.H.Param(i)).Val = v
		}
		sk.MarkGroupDirty(g.H, false)
	})
	d.Edit.Regen()
}

// edgeAlong is g's first line that runs along dir.
func edgeAlong(t testing.TB, g api.Group, dir api.Vec) api.Entity {
	t.Helper()
	return first(t, g, "line", func(e api.Entity) bool {
		v := e.End().Pos().Minus(e.Start().Pos())
		return v.Magnitude() > 1 && v.Cross(dir).Magnitude() < 1e-6*v.Magnitude()
	})
}

// offParallel is the sine of the angle between two lines.
func offParallel(a, b api.Entity) float64 {
	u, v := a.End().Pos().Minus(a.Start().Pos()), b.End().Pos().Minus(b.Start().Pos())
	return u.Cross(v).Magnitude() / (u.Magnitude() * v.Magnitude())
}

// An edge of a free part made parallel to an upright one, with the plane
// they stand on active, is held: the plane sees the upright one as a
// point, and a parallel of what it sees would hold nothing and be called
// redundant. It takes two of the part's six freedoms, from wherever the
// part starts, square to the edge too, and goes on holding when the part
// is turned.
func TestParallelToUprightEdge(t *testing.T) {
	t.Parallel()
	for _, start := range []struct {
		axis    api.Vec
		degrees float64
	}{
		{api.V(1, 0, 0), 0}, {api.V(1, 0, 0), 1}, {api.V(1, 2, 0), 60}, {api.V(1, 0, 0), 90},
		{api.V(0, 1, 0), 90}, {api.V(1, 0, 0), 179}, {api.V(1, 1, 3), 100},
	} {
		t.Run(fmt.Sprintf("%g about %v", start.degrees, start.axis), func(t *testing.T) {
			t.Parallel()
			d, a, b := matePart(t)
			d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
			d.Edit.Regen()
			post, edge := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(0, 0, 1))
			placePart(d, b, api.V(50, -20, 10), start.axis, start.degrees)
			if b.Dof() != 6 {
				t.Fatalf("%d DOF before the constraint, want 6", b.Dof())
			}
			d.Sketch.InWorkplane(d.Workplane("XY"))
			c := d.Constrain.Parallel(edge, post)
			d.Edit.Regen()
			if !b.Solved() || b.Dof() != 4 || offParallel(edge, post) > 1e-8 {
				t.Fatalf("solved %v with %d DOF, %g off parallel: %s; want solved with 4",
					b.Solved(), b.Dof(), offParallel(edge, post), b.Describe())
			}
			placePart(d, b, api.V(-300, 80, 5), api.V(2, 1, 1), 25)
			if !b.Solved() || offParallel(edge, post) > 1e-8 {
				t.Errorf("turned by 25°: solved %v, %g off parallel", b.Solved(), offParallel(edge, post))
			}
			c.Delete()
			d.Edit.Regen()
			if b.Dof() != 6 {
				t.Errorf("%d DOF once it is deleted, want 6", b.Dof())
			}
		})
	}
}

// A constraint that holds nothing the others don't is still redundant: a
// second pair of the parts' upright edges, and a parallel kept in the
// workplane that sees both its edges end on, as an older file may have it,
// of which the message says why.
func TestParallelStillRedundant(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	upright := func(g api.Group) (es []api.Entity) {
		for _, e := range g.Entities() {
			if e.Kind() == "line" && offParallelTo(e, api.V(0, 0, 1)) < 1e-9 {
				es = append(es, e)
			}
		}
		return es
	}
	ua, ub := upright(a), upright(b)
	d.Sketch.InWorkplane(d.Workplane("XY"))
	d.Constrain.Parallel(ub[0], ua[0])
	second := d.Constrain.Parallel(ub[1], ua[1])
	d.Edit.Regen()
	if why := b.Describe(); b.Solved() || !strings.Contains(why, "over-determine each other") {
		t.Errorf("two parallels of one direction: %s", why)
	}
	second.Delete()
	seen := d.Constrain.Raw(core.ConstraintParallel, api.Entity{}, api.Entity{}, ub[1], ua[1], false, false)
	d.Edit.Regen()
	if why := b.Describe(); b.Solved() || !strings.Contains(why, seen.String()) || !strings.Contains(why, "end on") {
		t.Errorf("a parallel in the workplane: %s", why)
	}
}

func offParallelTo(e api.Entity, dir api.Vec) float64 {
	v := e.End().Pos().Minus(e.Start().Pos())
	return v.Cross(dir).Magnitude() / v.Magnitude()
}

// Perpendicular to an edge the workplane sees end on is made in 3d too:
// in the plane that edge has no direction to be square to.
func TestPerpendicularToUprightEdge(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	post, edge := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(1, 0, 0))
	placePart(d, b, api.V(50, -20, 10), api.V(1, 3, 0), 40)
	d.Sketch.InWorkplane(d.Workplane("XY"))
	d.Constrain.Perpendicular(edge, post)
	d.Edit.Regen()
	if off := offParallel(edge, post); !b.Solved() || b.Dof() != 5 || math.Abs(off-1) > 1e-9 {
		t.Errorf("solved %v with %d DOF, sine %g: %s; want solved with 5, square", b.Solved(), b.Dof(), off, b.Describe())
	}
}

// One mate brings a part to it from any distance, turned any way: a point
// on a point, a distance between two, a point in a plane.
func TestOneMateFromAfar(t *testing.T) {
	t.Parallel()
	for _, mate := range []struct {
		name string
		dof  int
		make func(d *api.Doc, p api.Entity)
		off  func(p api.Entity) float64
	}{
		{"point", 3, func(d *api.Doc, p api.Entity) { d.Constrain.Coincident(p, d.Origin()) },
			func(p api.Entity) float64 { return p.Pos().Magnitude() }},
		{"distance", 5, func(d *api.Doc, p api.Entity) { d.Constrain.Distance(p, d.Origin(), 7) },
			func(p api.Entity) float64 { return p.Pos().Magnitude() - 7 }},
		{"plane", 5, func(d *api.Doc, p api.Entity) { d.Constrain.On(p, d.Workplane("XY")) },
			func(p api.Entity) float64 { return p.Pos().Z }},
	} {
		for _, far := range []float64{10, 200, 1e4} {
			t.Run(fmt.Sprintf("%s/%g", mate.name, far), func(t *testing.T) {
				t.Parallel()
				d, _, b := matePart(t)
				corner := edgeAlong(t, b, api.V(0, 0, 1)).End()
				for _, dir := range []api.Vec{api.V(1, 0, 0), api.V(1, 2, 3), api.V(-2, 1, -1)} {
					for _, degrees := range []float64{0, 40, 130} {
						placePart(d, b, dir.WithMagnitude(far), api.V(1, 0.4, 2), degrees)
						n := len(b.Constraints())
						mate.make(d, corner)
						d.Edit.Regen()
						if off := mate.off(corner); !b.Solved() || b.Dof() != mate.dof || math.Abs(off) > 1e-6 {
							t.Errorf("%g along %v, turned by %g: solved %v with %d DOF, %g off; want solved with %d",
								far, dir, degrees, b.Solved(), b.Dof(), off, mate.dof)
						}
						for _, c := range b.Constraints()[n:] {
							c.Delete()
						}
					}
				}
			})
		}
	}
}

// A part is turned from along an edge to square to it, and from square to
// along it, where to first order no turn does either.
func TestDirectionsFromStandstill(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
	d.Edit.Regen()
	post, edge := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(0, 0, 1))
	for _, start := range []float64{0, 90, 180} {
		placePart(d, b, api.V(50, 0, 0), api.V(1, 0, 0), start)
		c := d.Constrain.Perpendicular(edge, post)
		d.Edit.Regen()
		if off := offParallel(edge, post); !b.Solved() || b.Dof() != 5 || math.Abs(off-1) > 1e-9 {
			t.Errorf("square from %g°: solved %v with %d DOF, sine %g", start, b.Solved(), b.Dof(), off)
		}
		c.Delete()
		placePart(d, b, api.V(50, 0, 0), api.V(1, 0, 0), start)
		c = d.Constrain.Parallel(edge, post)
		d.Edit.Regen()
		if off := offParallel(edge, post); !b.Solved() || b.Dof() != 4 || off > 1e-8 {
			t.Errorf("parallel from %g°: solved %v with %d DOF, sine %g", start, b.Solved(), b.Dof(), off)
		}
		c.Delete()
	}
}
