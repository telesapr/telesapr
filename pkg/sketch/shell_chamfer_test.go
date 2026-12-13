package sketch_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// section is a closed outline in a half plane through an axis: points at
// X from it and Z along it.
type section []api.Vec

// turned is the volume the section makes turned about its axis.
func (s section) turned() float64 {
	v := 0.0
	for i, p := range s {
		q := s[(i+1)%len(s)]
		v += (p.X*q.Z - q.X*p.Z) * (p.X + q.X)
	}
	return math.Abs(v) * math.Pi / 3
}

// cutBy is what of the section lies on the side of the line through p and
// q, moved by in towards at, that at is on.
func (s section) cutBy(p, q, at api.Vec, in float64) section {
	n := api.V(p.Z-q.Z, 0, q.X-p.X)
	n = n.ScaledBy(1 / n.Magnitude())
	if at.Minus(p).Dot(n) < 0 {
		n = n.ScaledBy(-1)
	}
	side := func(x api.Vec) float64 { return x.Minus(p).Dot(n) - in }
	var out section
	for i, a := range s {
		b := s[(i+1)%len(s)]
		da, db := side(a), side(b)
		if da >= 0 {
			out = append(out, a)
		}
		if da*db < 0 {
			out = append(out, a.Plus(b.Minus(a).ScaledBy(da/(da-db))))
		}
	}
	return out
}

// barrel turns a cylinder of radius big from 0 to long along Z.
func barrel(d *api.Doc, big, long float64) api.Group {
	d.Features.SketchIn(d.Workplane("ZX"), "")
	axis := d.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, long+5))
	axis.SetConstruction(true)
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(big, 0, 0), api.V(big, 0, long), api.V(0, 0, long))
	return d.Features.Lathe(axis, "")
}

// barrelShell is the volume of the barrel chamfered by down along its
// side and by in across its end at 0 or, with mouth, at long, and
// hollowed to walls k open at long: its section's, the inside's chamfer
// the solid's moved in by k. Where that misses the inside's corner, were
// the end a wall, the inside goes straight on.
func barrelShell(big, long, down, in, k float64, mouth bool) (solid, shell float64) {
	mid := api.V(big/2, 0, long/2)
	rect := func(r, z0, z1 float64) section {
		return section{api.V(0, 0, z0), api.V(r, 0, z0), api.V(r, 0, z1), api.V(0, 0, z1)}
	}
	if down == 0 || in == 0 {
		solid = rect(big, 0, long).turned()
		return solid, solid - rect(big-k, k, long).turned()
	}
	p, q, corner := api.V(big, 0, down), api.V(big-in, 0, 0), api.V(big-k, 0, k)
	if mouth {
		p, q, corner = api.V(big, 0, long-down), api.V(big-in, 0, long), api.V(big-k, 0, long-k)
	}
	inner := rect(big-k, k, long)
	// The corner is cut where a small piece round it is.
	near := section{corner, corner.Plus(api.V(-1e-6, 0, 0)), corner.Plus(api.V(0, 0, 1e-6))}
	if len(near.cutBy(p, q, mid, k)) == 0 {
		inner = inner.cutBy(p, q, mid, k)
	}
	solid = rect(big, 0, long).cutBy(p, q, mid, 0).turned()
	return solid, solid - inner.turned()
}

// A turned barrel, the pen's case, chamfered at its closed end or its
// mouth, at one distance and at two, by less than the thickness eats and
// by more: the volume is its section's turned, and the wall at the closed
// end's chamfer measures the thickness.
func TestShellChamferedBarrel(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("d", 0.4, 1, 1.6, 4),
			sweep.Floats("second", 0, 0.7, 3),
			sweep.Floats("thick", 1, 2),
			{Name: "at", Values: []any{"closed end", "mouth"}},
		},
		MaxFailRate: 0,
		Sample:      8,
	}.Run(func(p sweep.Point) error {
		const big, long = 10.0, 30.0
		d1, d2, k, mouth := p.Float("d"), p.Float("second"), p.Float("thick"), p.String("at") == "mouth"
		d := api.New()
		d.Edit.SetChordTolerance(0.02)
		body := barrel(d, big, long)
		at := api.V(big, 0, 0)
		if mouth {
			at.Z = long
		}
		f := d.Features.ChamferSolid([]api.SolidEdge{body.Solid().EdgeAt(at)}, d1, "")
		if d2 == 0 {
			d2 = d1
		} else {
			f.AsChamfer().SetSecondDistance(d2)
		}
		// Which face is the first the solid tells, by what the cut took.
		took := math.Pi*big*big*long - (body.Analyze().Volume() - f.Analyze().Volume())
		solid, want := barrelShell(big, long, d1, d2, k, mouth)
		if other, w := barrelShell(big, long, d2, d1, k, mouth); math.Abs(other-took) < math.Abs(solid-took) {
			want = w
		}
		top := api.V(1, 1, long)
		check := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("refused: %v", r)
				}
			}()
			return shellCheck(d, f, f.Solid().FaceAt(top), k, want, 6e-3)
		}
		err := check()
		if mouth && d1 == 0.4 && d2 == 3 {
			// A chamfer this flat, moved in, passes the axis below the
			// mouth: the leaning wall leaves no opening.
			if err == nil {
				return errors.New("a wall that closes the mouth is not refused")
			}
			if !strings.HasPrefix(err.Error(), "refused") {
				return err
			}
			return nil
		}
		if err != nil {
			return err
		}
		s := d.Groups()[len(d.Groups())-1]
		if w := leastWall(s, k, top, api.V(0, 0, 1)); w < k-0.03 {
			return fmt.Errorf("the thinnest wall measures %g", w)
		}
		if thin := s.Analyze().WallThickness(0).Thinnest; !mouth && math.Abs(thin.Thickness-k) > 0.05 {
			return fmt.Errorf("the wall thickness measures %g", thin.Thickness)
		}
		return nil
	}).Require(t)
}

// ringCut is what a chamfer takes off the edges round one end of a box a
// by b, down along its sides and in across the end.
func ringCut(a, b, down, in float64) float64 {
	return down * ((a+b)*in - 4*in*in/3)
}

// Every edge round a box's bottom chamfered, or every upright, by less
// than the thickness eats and by more, open at the top: the volume, and
// the wall's thickness measured.
func TestShellChamferedBox(t *testing.T) {
	t.Parallel()
	const a, b, c = 40.0, 30.0, 20.0
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("d", 0.4, 1, 1.5, 3, 5),
			sweep.Floats("thick", 0.5, 1, 2, 3),
			{Name: "at", Values: []any{"bottom", "uprights"}},
		},
		MaxFailRate: 0,
		Sample:      10,
	}.Run(func(p sweep.Point) error {
		cut, k, bottom := p.Float("d"), p.Float("thick"), p.String("at") == "bottom"
		d := api.New()
		d.Edit.SetChordTolerance(0.03)
		d.Sketch.Rect(api.V(0, 0, 0), api.V(a, b, 0))
		ex := d.Features.Extrude(c, "")
		var es []api.SolidEdge
		for _, e := range ex.Solid().Edges() {
			if p, q := e.Ends(); bottom && p.Z+q.Z < 1 || !bottom && math.Abs(p.Z-q.Z) > 1 {
				es = append(es, e)
			}
		}
		f := d.Features.ChamferSolid(es, cut, "")
		// At a square edge the inside's is cut back by less than the solid's
		// by the thickness's part over the corner.
		in := math.Max(cut-(2-math.Sqrt2)*k, 0)
		took, left := ringCut(a, b, cut, cut), ringCut(a-2*k, b-2*k, in, in)
		if !bottom {
			took, left = 2*cut*cut*c, 2*in*in*(c-k)
		}
		want := a*b*c - took - ((a-2*k)*(b-2*k)*(c-k) - left)
		if err := shellCheck(d, f, f.Solid().FaceAt(api.V(a/2, b/2, c)), k, want, 1e-4); err != nil {
			return err
		}
		s := d.Groups()[len(d.Groups())-1]
		if thin := s.Analyze().WallThickness(0).Thinnest; math.Abs(thin.Thickness-k) > 1e-3 {
			return fmt.Errorf("the wall thickness measures %g", thin.Thickness)
		}
		return nil
	}).Require(t)
}

// The mouth of a box chamfered: by so little that the thickness eats it
// the inside runs straight out, by more the wall leans in along it, as
// thick as elsewhere, all in one box cut by two distances.
func TestShellChamferedMouth(t *testing.T) {
	t.Parallel()
	const a, b, c, k = 40.0, 30.0, 20.0, 2.0
	for _, cut := range []float64{0.5, 1.1, 1.3, 4} {
		d := api.New()
		d.Sketch.Rect(api.V(0, 0, 0), api.V(a, b, 0))
		ex := d.Features.Extrude(c, "")
		var es []api.SolidEdge
		for _, e := range ex.Solid().Edges() {
			if p, q := e.Ends(); p.Z+q.Z > 2*c-1 {
				es = append(es, e)
			}
		}
		f := d.Features.ChamferSolid(es, cut, "")
		inside := (a - 2*k) * (b - 2*k) * (c - k)
		if cut > (2-math.Sqrt2)*k {
			// The chamfer moved in meets the top √2k past the solid's, the
			// side wall k in.
			in := cut + (math.Sqrt2-1)*k
			inside -= ringCut(a-2*k, b-2*k, in, in)
		}
		want := a*b*c - ringCut(a, b, cut, cut) - inside
		if err := shellCheck(d, f, f.Solid().FaceAt(api.V(a/2, b/2, c)), k, want, 1e-6); err != nil {
			t.Errorf("cut by %g: %v", cut, err)
		}
	}
}

// The solids a shell hollows by how they were made, chamfered at edges
// that stick out and go in, at one distance and at two, with and without
// fillets beside: the wall, measured on the finished solid, is the
// thickness.
func TestShellChamferedKinds(t *testing.T) {
	t.Parallel()
	lathed := func(d *api.Doc, draw func()) api.Entity {
		d.Features.SketchIn(d.Workplane("ZX"), "")
		axis := d.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, 60))
		axis.SetConstruction(true)
		draw()
		return axis
	}
	up, down := api.V(0, 0, 1), api.V(0, 0, -1)
	for name, c := range map[string]struct {
		make     func(d *api.Doc) api.Group
		edges    []api.Vec
		rounded  []api.Vec
		open, at api.Vec
		second   bool
	}{
		"a barrel with a collar": {func(d *api.Doc) api.Group {
			return d.Features.Lathe(lathed(d, func() {
				d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(8, 0, 0), api.V(8, 0, 20), api.V(14, 0, 20),
					api.V(14, 0, 40), api.V(6, 0, 55), api.V(0, 0, 55))
			}), "")
		}, []api.Vec{api.V(8, 0, 20), api.V(14, 0, 40)}, []api.Vec{api.V(14, 0, 20), api.V(6, 0, 55)}, down, api.V(2, 0, 0), true},
		"a cap with a domed end": {func(d *api.Doc) api.Group {
			return d.Features.Lathe(lathed(d, func() {
				end := 20 + 10*math.Sqrt2
				d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
				d.Sketch.Line(api.V(10, 0, 0), api.V(10, 0, 30))
				d.Sketch.Arc(api.V(0, 0, 20), api.V(0, 0, end), api.V(10, 0, 30))
				d.Sketch.Line(api.V(0, 0, end), api.V(0, 0, 0))
			}), "")
		}, []api.Vec{api.V(10, 0, 30)}, nil, down, api.V(1, 0, 0), false},
		"a quarter revolve": {func(d *api.Doc) api.Group {
			return d.Features.Revolve(lathed(d, func() {
				d.Sketch.Polyline(true, api.V(8, 0, 0), api.V(20, 0, 0), api.V(20, 0, 15), api.V(8, 0, 15))
			}), 90, "")
		}, []api.Vec{api.V(20*math.Cos(0.7), -20*math.Sin(0.7), 0)}, nil, up, api.V(10, -10, 15), false},
		"a drafted cup": {func(d *api.Doc) api.Group {
			d.Sketch.Circle(api.V(0, 0, 0), 14)
			g := d.Features.Extrude(20, "")
			g.AsExtrude().SetDraft(-3)
			return g
		}, []api.Vec{api.V(14, 0, 0)}, nil, up, api.V(2, 3, 20), true},
		"a block with a round boss": {func(d *api.Doc) api.Group {
			d.Sketch.Rect(api.V(-20, -20, 0), api.V(20, 20, 0))
			d.Features.Extrude(10, "")
			d.Features.SketchIn(d.Workplane("XY"), "")
			d.Sketch.Circle(api.V(0, 0, 0), 9)
			return d.Features.Extrude(25, "")
		}, []api.Vec{api.V(9, 0, 10)}, []api.Vec{api.V(9, 0, 25)}, down, api.V(15, 15, 0), true},
	} {
		for _, size := range []float64{0.4, 2.5} {
			for _, second := range []float64{0, 1.5} {
				if second != 0 && !c.second || testing.Short() && (size < 1 || name != "a quarter revolve") {
					continue
				}
				t.Run(fmt.Sprintf("%s, %g and %g", name, size, second), func(t *testing.T) {
					t.Parallel()
					const thick, chord = 1.0, 0.03
					d := api.New()
					d.Edit.SetChordTolerance(chord)
					f := c.make(d)
					if len(c.rounded) > 0 {
						f = d.Features.FilletSolid(solidEdgesAt(f, c.rounded), 1.5, "")
					}
					f = d.Features.ChamferSolid(solidEdgesAt(f, c.edges), size, "")
					if second != 0 {
						f.AsChamfer().SetSecondDistance(second)
					}
					s := d.Features.ShellSolid([]api.SolidFace{f.Solid().FaceAt(c.at)}, thick, "")
					rep := s.Analyze().Check()
					if s.Problem() != "" || !rep.Sound() {
						t.Fatalf("%q, %s", s.Problem(), rep.String())
					}
					if w := leastWall(s, thick, c.at, c.open); math.Abs(w-thick) > 2*chord {
						t.Errorf("the thinnest wall measures %g, want %g", w, thick)
					}
				})
			}
		}
	}
}

// solidEdgesAt are the edges of g's solid at the points ps.
func solidEdgesAt(g api.Group, ps []api.Vec) []api.SolidEdge {
	var es []api.SolidEdge
	for _, p := range ps {
		es = append(es, g.Solid().EdgeAt(p))
	}
	return es
}

// The shell follows the model: on a reopened file, with the chamfer's
// distances changed, the chamfer suppressed, and the shell's thickness;
// and is one step of undo.
func TestShellChamferedFollows(t *testing.T) {
	t.Parallel()
	const big, long, k = 10.0, 30.0, 1.0
	d := api.New()
	d.Edit.SetChordTolerance(0.02)
	f := d.Features.ChamferSolid([]api.SolidEdge{barrel(d, big, long).Solid().EdgeAt(api.V(big, 0, 0))}, 3, "")
	step(d)
	before := saved(t, d)
	s := d.Features.ShellSolid([]api.SolidFace{f.Solid().FaceAt(api.V(1, 1, long))}, k, "")
	undoRedo(t, d, before)
	s = d.Group(s.Name())
	f = d.Group(f.Name())
	measure := func(what string, d *api.Doc, d1, d2, k float64) {
		t.Helper()
		_, want := barrelShell(big, long, d1, d2, k, false)
		_, other := barrelShell(big, long, d2, d1, k, false)
		g := d.Group(s.Name())
		r := g.Analyze().Check()
		if g.Problem() != "" || !r.Sound() || min(math.Abs(r.Volume-want), math.Abs(r.Volume-other)) > 6e-3*want {
			t.Errorf("%s: %q, %s, want volume %g", what, g.Problem(), r.String(), want)
		}
	}
	measure("made", d, 3, 3, k)
	// Not roundTrip: a lathe's chamfer alone comes back with other last
	// digits the first time its file is opened.
	file := filepath.Join(t.TempDir(), "doc.tlspr")
	if err := d.File.Save(file); err != nil {
		t.Fatal(err)
	}
	back, err := api.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	back.Edit.SetChordTolerance(0.02)
	measure("reopened", back, 3, 3, k)
	f.AsChamfer().SetDistance(5)
	measure("at 5", d, 5, 5, k)
	f.AsChamfer().SetSecondDistance(2)
	measure("at 5 and 2", d, 5, 2, k)
	f.AsChamfer().SetSecondDistance(0)
	f.AsChamfer().SetDistance(0.5)
	measure("at 0.5", d, 0.5, 0.5, k)
	s.AsShell().SetThickness(0.5)
	measure("at 0.5, walls 0.5", d, 0.5, 0.5, 0.5)
	s.AsShell().SetThickness(k)
	f.SetSuppress(api.SuppressWhole)
	measure("suppressed", d, 0, 0, k)
}

// What can't keep its walls is refused by name, and the drawing is as it
// was: a post out of a turned side, whose faces meet at an angle that
// changes round its foot, where the chamfer is cut alike on both; a chamfer's own face taken away; a feature
// after the chamfer.
func TestShellChamferedRefused(t *testing.T) {
	t.Parallel()
	refused := func(d *api.Doc, g api.Group, at api.Vec, want string) {
		t.Helper()
		before := saved(t, d)
		msg := ""
		func() {
			defer func() {
				if err, ok := recover().(error); ok {
					msg = err.Error()
				}
			}()
			d.Features.ShellSolid([]api.SolidFace{g.Solid().FaceAt(at)}, 1, "")
		}()
		if msg == "" || !strings.Contains(msg, want) {
			t.Errorf("refused with %q, want %q", msg, want)
		}
		if !bytes.Equal(saved(t, d), before) {
			t.Errorf("%s: the drawing changed", want)
		}
	}
	d := api.New()
	barrel(d, 12, 40)
	d.Features.SketchIn(d.Workplane("YZ"), "")
	d.Sketch.Circle(api.V(0, 0, 20), 6)
	post := d.Features.Extrude(22, "")
	f := d.Features.ChamferSolid([]api.SolidEdge{post.Solid().EdgeAt(api.V(12, 0, 26))}, 1, "")
	refused(d, f, api.V(2, 1, 0), "inside it would need two distances to keep the wall 1 thick")

	d = api.New()
	f = d.Features.ChamferSolid([]api.SolidEdge{barrel(d, 12, 40).Solid().EdgeAt(api.V(12, 0, 40))}, 3, "")
	refused(d, f, api.V(10.5, 0, 38.5), "one a fillet made, or a chamfer")
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(api.V(0, 0, 0), 4)
	h := d.Features.Extrude(40, "")
	h.SetCombine(api.Difference)
	refused(d, h, api.V(8, 0, 0), "")
}
