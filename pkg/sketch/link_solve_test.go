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

// So it is in a workplane, by what the workplane sees, from square, from
// along the edge and from near either, where the first step goes far past.
func TestDirectionsInWorkplaneFromStandstill(t *testing.T) {
	t.Parallel()
	for _, plane := range []struct {
		name   string
		normal api.Vec
		along  api.Vec
	}{{"XY", api.V(0, 0, 1), api.V(1, 0, 0)}, {"YZ", api.V(1, 0, 0), api.V(0, 1, 0)}, {"ZX", api.V(0, 1, 0), api.V(1, 0, 0)}} {
		t.Run(plane.name, func(t *testing.T) {
			t.Parallel()
			d, a, b := matePart(t)
			d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
			d.Edit.Regen()
			rail, edge := edgeAlong(t, a, plane.along), edgeAlong(t, b, plane.along)
			d.Sketch.InWorkplane(d.Workplane(plane.name))
			for _, start := range []float64{0, 1, 89, 90, 91, 179, 180, 270} {
				for _, square := range []bool{false, true} {
					placePart(d, b, api.V(50, 0, 0), plane.normal, start)
					made, want := d.Constrain.Parallel, 0.0
					if square {
						made, want = d.Constrain.Perpendicular, 1
					}
					c := made(edge, rail)
					d.Edit.Regen()
					if off := offParallel(edge, rail); !b.Solved() || b.Dof() != 5 || math.Abs(off-want) > 1e-6 {
						t.Errorf("from %g°: solved %v with %d DOF, sine %g, want solved with 5, %g", start, b.Solved(), b.Dof(), off, want)
					}
					c.Delete()
				}
			}
		})
	}
}

// A hinge of two edges is made whole from wherever the part stands, either
// edge given first: from square to the edge, and near it, no turn about the
// pinned end brings the other end nearer to the line, and the mate was left
// with its first constraint only.
func TestHingeFromSquare(t *testing.T) {
	t.Parallel()
	for _, axis := range []api.Vec{api.V(1, 0, 0), api.V(0, 1, 0), api.V(1, 2, 3)} {
		for _, at := range []api.Vec{api.V(50, 0, 0), api.V(-300, 80, 5)} {
			for _, swapped := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%v/%v", axis, at, swapped), func(t *testing.T) {
					t.Parallel()
					d, a, b := matePart(t)
					d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
					d.Edit.Regen()
					post, edge := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(0, 0, 1))
					for degrees := 0.0; degrees < 360; degrees += 15 {
						placePart(d, b, at, axis, degrees)
						on, turning := post, edge
						if swapped {
							on, turning = edge, post
						}
						cs := d.Assembly.Hinge(on, turning)
						apart := post.Start().Pos().Minus(edge.Start().Pos()).Magnitude()
						if len(cs) != 2 || !b.Solved() || b.Dof() != 1 || offParallel(edge, post) > 1e-6 || apart > 1e-6 {
							t.Errorf("turned by %g: %d constraints, solved %v with %d DOF, sine %g, %g apart; want 2, solved with 1",
								degrees, len(cs), b.Solved(), b.Dof(), offParallel(edge, post), apart)
						}
						for _, c := range cs {
							c.Delete()
						}
					}
				})
			}
		}
	}
}

// A hinge that what holds the part already keeps it from is refused, and
// leaves the part where it was with no half of the mate made; what a mate
// asks and has already is still left out.
func TestHingeRefusedWhole(t *testing.T) {
	t.Parallel()
	d, a, b := matePart(t)
	d.With(func(sk *sketch.Sketch) { sk.SeedLinkAtOrigin(a.H); sk.SeedLinkAtOrigin(b.H) })
	d.Edit.Regen()
	post, edge := edgeAlong(t, a, api.V(0, 0, 1)), edgeAlong(t, b, api.V(0, 0, 1))
	railA, railB := edgeAlong(t, a, api.V(1, 0, 0)), edgeAlong(t, b, api.V(1, 0, 0))
	placePart(d, b, api.V(50, -20, 10), api.V(1, 0, 0), 40)
	held := d.Constrain.Angle(edge, post, 40)
	d.Edit.Regen()
	before := saved(t, d)
	func() {
		defer func() {
			if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), "can't be laid along") {
				t.Errorf("a hinge of edges held at 40° is made, or refused with %v", err)
			}
		}()
		d.Assembly.Hinge(post, edge)
	}()
	if string(saved(t, d)) != string(before) {
		t.Error("the refused hinge changed the document")
	}

	// Along the edge it was turned about, nothing keeps it.
	d.Assembly.Hinge(railA, railB)
	if !b.Solved() || b.Dof() != 0 {
		t.Fatalf("hinged along the edge it was turned about: %s", b.Describe())
	}
	held.Delete()
	n := len(b.Constraints())
	d.Assembly.Flush(first(t, a, "face", func(e api.Entity) bool { return e.FaceNormal().Cross(api.V(1, 0, 0)).Magnitude() < 1e-9 }),
		first(t, b, "face", func(e api.Entity) bool { return e.FaceNormal().Cross(api.V(1, 0, 0)).Magnitude() < 1e-6 }))
	if added := len(b.Constraints()) - n; added != 1 {
		t.Errorf("flush across the hinge's axis added %d constraints, want 1: %s", added, b.Describe())
	}
}
