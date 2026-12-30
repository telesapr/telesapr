package api

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chamferedBlock is a 40 x 30 x 10 block with 3 mm off its upper front
// edge, and a sketch in the XY plane after it.
func chamferedBlock(t *testing.T) (d *Doc, chamfer, after Group) {
	t.Helper()
	d = New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(V(0, 0, 0), V(40, 30, 0))
	block := d.Features.Extrude(10, "")
	block.AsExtrude().SetDepth(10)
	chamfer = d.Features.ChamferSolid([]SolidEdge{block.Solid().EdgeAt(V(20, 0, 10))}, 3, "")
	return d, chamfer, d.Features.SketchIn(d.Workplane("XY"), "after")
}

// slope is the chamfer's face of a block chamfered by c.
func slope(g Group, c float64) SolidFace { return g.Solid().FaceAt(V(20, c/2, 10-c/2)) }

// toSlope is how far p is from the plane of the chamfer by c, out of the
// solid.
func toSlope(p Vec, c float64) float64 {
	return p.Minus(V(0, 0, 10-c)).Dot(V(0, -math.Sqrt2/2, math.Sqrt2/2))
}

// A constraint takes a chamfer's face by its plane: the point keeps its
// distance when the chamfer is made deeper, a second constraint adds no
// second group, and the active group stays active.
func TestFacePlane(t *testing.T) {
	t.Parallel()
	d, chamfer, after := chamferedBlock(t)
	n := len(d.Groups())
	p := d.Sketch.Point(V(20, -8, 0))
	wp := d.Constrain.FacePlane(slope(chamfer, 3))
	if d.Active().H != after.H {
		t.Errorf("the active group is now %s", d.Active().Name())
	}
	gs := d.Groups()
	if len(gs) != n+1 || gs[n-1].Name() != "face-plane" || gs[n].H != after.H {
		t.Fatalf("%d groups after %d, want the plane's before the active one", len(gs), n)
	}
	c := d.Constrain.Distance(p, wp, 5)
	if got := math.Abs(toSlope(p.Pos(), 3)); !near(got, 5) {
		t.Errorf("the point is %v from the chamfer's face, want 5", got)
	}
	side := toSlope(p.Pos(), 3) > 0

	chamfer.AsChamfer().SetDistance(6)
	if got := toSlope(p.Pos(), 6); !near(math.Abs(got), 5) || got > 0 != side {
		t.Errorf("after a deeper chamfer the point is %v from its face, want 5 on the same side", got)
	}
	c.Delete()
	d.Constrain.On(p, d.Constrain.FacePlane(slope(chamfer, 6)))
	if got := toSlope(p.Pos(), 6); !near(got, 0) {
		t.Errorf("the point is %v off the face it is put on", got)
	}
	if m := len(d.Groups()); m != n+1 {
		t.Errorf("a second constraint made it %d groups, want %d", m, n+1)
	}

	// The same after saving and opening.
	file := filepath.Join(t.TempDir(), "f.tlspr")
	if err := d.File.Save(file); err != nil {
		t.Fatal(err)
	}
	o, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	o.Groups()[3].AsChamfer().SetDistance(4)
	if got := toSlope(o.Entity(p.H.V).Pos(), 4); !near(got, 0) {
		t.Errorf("in the file opened, the point is %v off the face", got)
	}
}

// The plane of a sketch on the face, or of a datum naming it, is taken
// where there is one before the active group, but not one after it.
func TestFacePlaneReuses(t *testing.T) {
	t.Parallel()
	d, chamfer, after := chamferedBlock(t)
	d.Activate(chamfer)
	on := d.Features.SketchOnFace(slope(chamfer, 3), "on")
	d.Activate(after)
	n := len(d.Groups())
	if wp := d.Constrain.FacePlane(slope(chamfer, 3)); wp.H != on.Workplane().H || len(d.Groups()) != n {
		t.Errorf("the plane is %v, want the sketch's on the face, %v", wp, on.Workplane())
	}

	d, chamfer, after = chamferedBlock(t)
	datum := d.Datums.NameFace("slope", slope(chamfer, 3))
	d.Activate(after)
	n = len(d.Groups())
	if wp := d.Constrain.FacePlane(slope(chamfer, 3)); wp.H == datum.Workplane().H || len(d.Groups()) != n+1 {
		t.Error("the plane of a datum after the active group was taken")
	}
}

// Two faces are made perpendicular or parallel by their normals, one an
// entity's and one a chamfer's.
func TestFacePlaneDirections(t *testing.T) {
	t.Parallel()
	d, chamfer, _ := chamferedBlock(t)
	d.Features.Sketch3D("")
	l := d.Sketch.Line(V(20, -10, 0), V(20, -14, 1))
	n := d.Constrain.FacePlane(slope(chamfer, 3)).Normal()
	d.Constrain.Parallel(l, n)
	a, b := l.Points()[0].Pos(), l.Points()[1].Pos()
	if s := b.Minus(a).WithMagnitude(1).Dot(V(0, -math.Sqrt2/2, math.Sqrt2/2)); !near(math.Abs(s), 1) {
		t.Errorf("the line is not along the face's normal: %v", s)
	}
}

func TestFacePlaneRefused(t *testing.T) {
	t.Parallel()
	d, chamfer, _ := chamferedBlock(t)
	round := d.Features.FilletSolid([]SolidEdge{chamfer.Solid().EdgeAt(V(20, 30, 10))}, 2, "")
	s := round.Solid()
	bend := s.FaceAt(V(20, 28+math.Sqrt2, 8+math.Sqrt2))
	flat := slope(round, 3)
	d.Features.SketchIn(d.Workplane("XY"), "")
	refused := func(what, want string, face SolidFace) {
		t.Helper()
		before := saved(t, d)
		defer func() {
			if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %q", what, err, want)
			}
			if !bytes.Equal(before, saved(t, d)) {
				t.Errorf("%s: refused, it changed the model", what)
			}
		}()
		d.Constrain.FacePlane(face)
	}
	refused("a round face", "is not flat", bend)
	d.Activate(chamfer)
	refused("the active group's own face", "makes it", flat)
	d.Activate(d.Groups()[1])
	refused("a face made later", "no solid", flat)
}

// saved is the file the drawing saves.
func saved(t *testing.T, d *Doc) []byte {
	t.Helper()
	file := filepath.Join(t.TempDir(), "saved.tlspr")
	if err := d.File.Save(file); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The section view cuts parallel to a chamfer's face, follows it, and
// says so while the face is gone.
func TestSectionOnFace(t *testing.T) {
	t.Parallel()
	d, chamfer, _ := chamferedBlock(t)
	f := slope(chamfer, 3)
	d.View.SetSectionOnFace(f, "-2", false)
	want := func(c, off float64) {
		t.Helper()
		s := d.View.Section()
		if !s.On || s.Err != "" || s.Face.ID() != f.ID() || s.Plane.H.V != 0 || s.PlaneName != f.Name() {
			t.Fatalf("state %+v", s)
		}
		if !near(s.Normal.Y, -math.Sqrt2/2) || !near(s.Normal.Z, math.Sqrt2/2) || !near(toSlope(s.Point, c), off) {
			t.Errorf("cut %v through %v", s.Normal, s.Point)
		}
		// The slope cuts the block's section along a line 45 degrees
		// steep, from its front to its top, over the block's length.
		if area := 40 * math.Sqrt2 * (c - off*math.Sqrt2); !s.Closed || !near(s.Area, area) {
			t.Errorf("cap %v mm² (closed %v), want %v", s.Area, s.Closed, area)
		}
	}
	want(3, -2)
	chamfer.AsChamfer().SetDistance(4)
	want(4, -2)
	chamfer.SetSuppress(SuppressWhole)
	if s := d.View.Section(); !s.On || !strings.Contains(s.Err, "no longer in the solid") {
		t.Errorf("with the chamfer suppressed: %+v", s)
	}
	chamfer.SetSuppress(Unsuppressed)
	want(4, -2)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("an offset that can't be read is taken")
			}
		}()
		d.View.SetSectionOnFace(f, "1+", false)
	}()
	want(4, -2)
}
