package sketch_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// spandrel is the area a fillet of radius r takes off a square corner,
// 0 for a corner left sharp.
func spandrel(r float64) float64 { return (1 - math.Pi/4) * math.Max(r, 0) * math.Max(r, 0) }

// roundedRun is the volume a fillet of radius r takes off all twelve
// edges of a box a by b by c, its corners the rest of a ball's octant.
func roundedRun(a, b, c, r float64) float64 {
	if r <= 0 {
		return 0
	}
	return 4*spandrel(r)*(a+b+c-6*r) + (8-4*math.Pi/3)*r*r*r
}

// turnedCorner is the volume a fillet of radius r takes off the edge of
// a disc of radius big, its end square to its side.
func turnedCorner(big, r float64) float64 {
	if r <= 0 {
		return 0
	}
	// The square less the quarter disc, each turned at its centroid.
	square := r * r * 2 * math.Pi * (big - r/2)
	quarter := math.Pi / 4 * r * r * 2 * math.Pi * (big - r + 4*r/(3*math.Pi))
	return square - quarter
}

// shellCheck makes the shell of g open at face and says what is wrong
// with it, or with its volume, want, to the share off.
func shellCheck(d *api.Doc, g api.Group, face api.SolidFace, thick, want, off float64) error {
	s := d.Features.ShellSolid([]api.SolidFace{face}, thick, "")
	r := s.Analyze().Check()
	switch {
	case s.Problem() != "":
		return fmt.Errorf("problem: %s", s.Problem())
	case !r.Sound():
		return fmt.Errorf("unsound: %s", r.String())
	case math.Abs(r.Volume-want) > off*want:
		return fmt.Errorf("volume %g, want %g", r.Volume, want)
	}
	return nil
}

// Every edge of a box rounded, open at the top: inside, the box moved in
// with its edges rounded by what the radius is more than the thickness.
// With radii no more than the thickness the inside runs straight out at
// the top; with larger ones the wall curls in, and the top opens by the
// flat that is left of it. None may be refused.
func TestShellFilletedBox(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 0.5, 1, 1.7, 2, 3, 5),
			sweep.Floats("thick", 0.5, 1, 2, 3),
		},
		MaxFailRate: 0,
		Sample:      8,
	}.Run(func(p sweep.Point) error {
		const a, b, c = 40.0, 30.0, 20.0
		r, k := p.Float("r"), p.Float("thick")
		d := api.New()
		d.Edit.SetChordTolerance(0.03)
		d.Sketch.Rect(api.V(0, 0, 0), api.V(a, b, 0))
		ex := d.Features.Extrude(c, "")
		f := d.Features.FilletSolid(ex.Solid().Edges(), r, "")
		// The inside, closed, and the opening over it.
		ia, ib, ic, ir := a-2*k, b-2*k, c-2*k, r-k
		inside := ia*ib*ic - roundedRun(ia, ib, ic, ir) + (a-2*r)*(b-2*r)*k
		if r <= k {
			inside = ia * ib * (c - k)
		}
		want := a*b*c - roundedRun(a, b, c, r) - inside
		return shellCheck(d, f, f.Solid().FaceAt(api.V(a/2, b/2, c)), k, want, 5e-3)
	}).Require(t)
}

// A turned barrel with its closed end rounded, or its mouth, hollowed
// from either end.
func TestShellFilletedBarrel(t *testing.T) {
	t.Parallel()
	sweep.Grid{
		Axes: []sweep.Axis{
			sweep.Floats("r", 0.5, 1.5, 4),
			sweep.Floats("thick", 1, 2),
			{Name: "open", Values: []any{"rounded end", "other end"}},
		},
		MaxFailRate: 0,
		Sample:      6,
	}.Run(func(p sweep.Point) error {
		const big, long = 10.0, 30.0
		r, k := p.Float("r"), p.Float("thick")
		d := api.New()
		d.Edit.SetChordTolerance(0.02)
		d.Features.SketchIn(d.Workplane("ZX"), "")
		axis := d.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, 40))
		axis.SetConstruction(true)
		d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(big, 0, 0), api.V(big, 0, long), api.V(0, 0, long))
		body := d.Features.Lathe(axis, "")
		f := d.Features.FilletSolid([]api.SolidEdge{body.Solid().EdgeAt(api.V(big, 0, 0))}, r, "")
		ib := big - k
		var inside float64
		at := api.V(1, 0, 0)
		switch {
		case p.String("open") == "other end":
			at.Z = long
			inside = math.Pi*ib*ib*(long-k) - turnedCorner(ib, r-k)
		case r <= k:
			inside = math.Pi * ib * ib * (long - k)
		default:
			inside = math.Pi*ib*ib*(long-2*k) - turnedCorner(ib, r-k) + math.Pi*(big-r)*(big-r)*k
		}
		want := math.Pi*big*big*long - turnedCorner(big, r) - inside
		return shellCheck(d, f, f.Solid().FaceAt(at), k, want, 1e-2)
	}).Require(t)
}

// One edge of the face taken away rounded by more than the thickness,
// the others sharp: the wall under those keeps its thickness up to the
// top, and the top opens by what lies in both.
func TestShellOneRimEdgeRounded(t *testing.T) {
	t.Parallel()
	const a, b, c, r, k = 40.0, 30.0, 20.0, 3.0, 1.0
	d := api.New()
	d.Edit.SetChordTolerance(0.005)
	d.Sketch.Rect(api.V(0, 0, 0), api.V(a, b, 0))
	ex := d.Features.Extrude(c, "")
	f := d.Features.FilletSolid([]api.SolidEdge{ex.Solid().EdgeAt(api.V(a/2, 0, c))}, r, "")
	section := (b-2*k)*(c-2*k) - spandrel(r-k) + (b-r-k)*k
	want := a*b*c - spandrel(r)*a - (a-2*k)*section
	if err := shellCheck(d, f, f.Solid().FaceAt(api.V(a/2, b/2, c)), k, want, 1e-3); err != nil {
		t.Error(err)
	}
}

// Edges that go in are rounded inside by the radius and the thickness:
// a block with a round boss, its foot filleted, open at the bottom. And
// fillets made one after another are made again in their order.
func TestShellFilletedBossAndStages(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Edit.SetChordTolerance(0.02)
	d.Sketch.Rect(api.V(-20, -20, 0), api.V(20, 20, 0))
	d.Features.Extrude(10, "")
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(api.V(0, 0, 0), 9)
	b := d.Features.Extrude(25, "")
	f := d.Features.FilletSolid([]api.SolidEdge{b.Solid().EdgeAt(api.V(9, 0, 10))}, 2, "")
	// A foot's fillet: the square less the quarter disc outside a post.
	foot := func(post, r float64) float64 {
		square := r * r * 2 * math.Pi * (post + r/2)
		return square - math.Pi/4*r*r*2*math.Pi*(post+r-4*r/(3*math.Pi))
	}
	const k = 1.5
	solid := 1600*10 + math.Pi*81*15 + foot(9, 2)
	inside := (40-2*k)*(40-2*k)*(10-k) + math.Pi*(9-k)*(9-k)*15 + foot(9-k, 2+k)
	step(d)
	before := saved(t, d)
	if err := shellCheck(d, f, f.Solid().FaceAt(api.V(15, 15, 0)), k, solid-inside, 1e-2); err != nil {
		t.Error("boss: ", err)
	}
	undoRedo(t, d, before)

	// Uprights at 6, then the bottom's edges at 3 round them.
	took := func(stages bool) float64 {
		d := api.New()
		d.Edit.SetChordTolerance(0.03)
		d.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
		g := d.Features.Extrude(20, "")
		var up, low []api.SolidEdge
		for _, e := range g.Solid().Edges() {
			switch a, b := e.Ends(); {
			case math.Abs(a.Z-b.Z) > 1:
				up = append(up, e)
			case a.Z < 1:
				low = append(low, e)
			}
		}
		if stages {
			g = d.Features.FilletSolid(up, 6, "")
			g = d.Features.FilletSolid([]api.SolidEdge{g.Solid().EdgeAt(api.V(20, 0, 0))}, 3, "")
		} else {
			n := len(up)
			g = d.Features.FilletSolid(append(up, low...), 3, "")
			for i := range n {
				g.AsFillet().SetEdgeRadius(i, 6)
			}
		}
		s := d.Features.ShellSolid([]api.SolidFace{g.Solid().FaceAt(api.V(20, 15, 20))}, 2, "")
		r := s.Analyze().Check()
		if s.Problem() != "" || !r.Sound() {
			t.Errorf("stages %v: %q, %s", stages, s.Problem(), r.String())
		}
		return r.Volume
	}
	if one, two := took(false), took(true); math.Abs(one-two) > 1e-3*one {
		t.Errorf("in one fillet %g, in two %g", one, two)
	}
}

// leastWall is the least distance between the faces the shell s made and
// the others, at points farther than thick from the plane of the face
// taken away, through at with normal n.
func leastWall(s api.Group, thick float64, at, n api.Vec) float64 {
	sh := s.Analyze().Shell()
	var inside []srf.SMesh
	var outside srf.SMesh
	for i, m := range sh.TriangulateBySurface() {
		f := &sh.Surface[i]
		if f.Face == 0 && f.Origin>>16 == srf.OriginFor(s.H.V, 0)>>16 {
			inside = append(inside, m)
			continue
		}
		outside.Triangles = append(outside.Triangles, m.Triangles...)
	}
	least := math.Inf(1)
	for _, m := range inside {
		for j := 0; j < len(m.Triangles); j += 1 + len(m.Triangles)/40 {
			tr := &m.Triangles[j]
			p := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
			if math.Abs(p.Minus(at).Dot(n)) > thick {
				least = math.Min(least, outside.DistanceFrom(p, 0))
			}
		}
	}
	return least
}

// The solids a shell hollows by how they were made, each with a fillet
// smaller than the thickness and one larger: the wall, measured on the
// finished solid, is the thickness.
func TestShellFilletedKinds(t *testing.T) {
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
		open, at api.Vec
	}{
		"a barrel with a collar": {func(d *api.Doc) api.Group {
			return d.Features.Lathe(lathed(d, func() {
				d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(8, 0, 0), api.V(8, 0, 20), api.V(14, 0, 20),
					api.V(14, 0, 40), api.V(6, 0, 55), api.V(0, 0, 55))
			}), "")
		}, []api.Vec{api.V(8, 0, 20), api.V(14, 0, 20), api.V(14, 0, 40), api.V(6, 0, 55)}, down, api.V(2, 0, 0)},
		"a cap with a domed end": {func(d *api.Doc) api.Group {
			return d.Features.Lathe(lathed(d, func() {
				end := 20 + 10*math.Sqrt2
				d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
				d.Sketch.Line(api.V(10, 0, 0), api.V(10, 0, 30))
				d.Sketch.Arc(api.V(0, 0, 20), api.V(0, 0, end), api.V(10, 0, 30))
				d.Sketch.Line(api.V(0, 0, end), api.V(0, 0, 0))
			}), "")
		}, []api.Vec{api.V(10, 0, 30)}, down, api.V(1, 0, 0)},
		"a quarter revolve": {func(d *api.Doc) api.Group {
			return d.Features.Revolve(lathed(d, func() {
				d.Sketch.Polyline(true, api.V(8, 0, 0), api.V(20, 0, 0), api.V(20, 0, 15), api.V(8, 0, 15))
			}), 90, "")
		}, []api.Vec{api.V(20*math.Cos(0.7), -20*math.Sin(0.7), 0)}, up, api.V(10, -10, 15)},
		"a drafted cup": {func(d *api.Doc) api.Group {
			d.Sketch.Circle(api.V(0, 0, 0), 14)
			g := d.Features.Extrude(20, "")
			g.AsExtrude().SetDraft(-3)
			return g
		}, []api.Vec{api.V(14, 0, 0)}, up, api.V(2, 3, 20)},
		"a post out of a turned side": {func(d *api.Doc) api.Group {
			d.Features.Lathe(lathed(d, func() {
				d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(12, 0, 0), api.V(12, 0, 40), api.V(0, 0, 40))
			}), "")
			d.Features.SketchIn(d.Workplane("YZ"), "")
			d.Sketch.Circle(api.V(0, 0, 20), 6)
			return d.Features.Extrude(22, "")
		}, []api.Vec{api.V(12, 0, 26)}, down, api.V(2, 1, 0)},
	} {
		for _, r := range []float64{0.8, 2.5} {
			if testing.Short() && (r < 1 || name != "a quarter revolve") {
				continue
			}
			t.Run(fmt.Sprintf("%s, r %g", name, r), func(t *testing.T) {
				t.Parallel()
				const thick, chord = 1.0, 0.03
				d := api.New()
				d.Edit.SetChordTolerance(chord)
				g := c.make(d)
				var es []api.SolidEdge
				for _, p := range c.edges {
					es = append(es, g.Solid().EdgeAt(p))
				}
				f := d.Features.FilletSolid(es, r, "")
				s := d.Features.ShellSolid([]api.SolidFace{f.Solid().FaceAt(c.at)}, thick, "")
				rep := s.Analyze().Check()
				if s.Problem() != "" || !rep.Sound() {
					t.Fatalf("%q, %s", s.Problem(), rep.String())
				}
				if w := leastWall(s, thick, c.at, c.open); math.Abs(w-thick) > 3*chord {
					t.Errorf("the thinnest wall measures %g, want %g", w, thick)
				}
			})
		}
	}
}

// The shell follows the model: made on a reopened file, after the
// fillet's radius is changed, after the fillet is suppressed, and when
// its faces are picked anew; a radius it can't follow is a problem on the
// group, and the one before brings it back.
func TestShellFilletedFollows(t *testing.T) {
	t.Parallel()
	const big, long, k = 10.0, 30.0, 1.0
	volume := func(r float64) float64 {
		return math.Pi*(big*big*long-(big-k)*(big-k)*(long-k)) - turnedCorner(big, r) + turnedCorner(big-k, r-k)
	}
	d := api.New()
	d.Features.SketchIn(d.Workplane("ZX"), "")
	axis := d.Sketch.Line(api.V(0, 0, -5), api.V(0, 0, 40))
	axis.SetConstruction(true)
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(big, 0, 0), api.V(big, 0, long), api.V(0, 0, long))
	body := d.Features.Lathe(axis, "")
	f := d.Features.FilletSolid([]api.SolidEdge{body.Solid().EdgeAt(api.V(big, 0, 0))}, 3, "")

	d = roundTrip(t, d)
	f = d.Group(f.Name())
	s := d.Features.ShellSolid([]api.SolidFace{f.Solid().FaceAt(api.V(1, 1, long))}, k, "")
	measure := func(what string, d *api.Doc, want float64) {
		t.Helper()
		g := d.Group(s.Name())
		r := g.Analyze().Check()
		if g.Problem() != "" || !r.Sound() || math.Abs(r.Volume-want) > 0.02*want {
			t.Errorf("%s: %q, %s, want volume %g", what, g.Problem(), r.String(), want)
		}
	}
	measure("on a reopened file", d, volume(3))
	measure("reopened", roundTrip(t, d), volume(3))
	f.AsFillet().SetRadius(5)
	measure("radius 5", d, volume(5))
	f.AsFillet().SetRadius(0.5)
	measure("radius 0.5", d, volume(0.5))
	f.SetSuppress(api.SuppressWhole)
	measure("suppressed", d, volume(0))
	f.SetSuppress(api.Unsuppressed)
	f.AsFillet().SetRadius(3)
	// Open at the rounded end: the wall curls in, the opening 7 in radius.
	s.AsShell().SetFaces([]api.SolidFace{f.Solid().FaceAt(api.V(1, 1, 0))})
	inside := math.Pi*(big-k)*(big-k)*(long-2*k) - turnedCorner(big-k, 3-k) + math.Pi*(big-3)*(big-3)*k
	measure("open at the rounded end", d, math.Pi*big*big*long-turnedCorner(big, 3)-inside)
	s.AsShell().SetThickness(9.9)
	if p := d.Group(s.Name()).Problem(); p == "" {
		r := d.Group(s.Name()).Analyze().Check()
		if !r.Sound() {
			t.Errorf("walls 9.9: %s", r.String())
		}
	}
	s.AsShell().SetThickness(12)
	if p := d.Group(s.Name()).Problem(); p == "" {
		t.Error("walls that meet: no problem")
	}
	s.AsShell().SetThickness(k)
	measure("back at 1", d, math.Pi*big*big*long-turnedCorner(big, 3)-inside)
}

// What can't keep its walls, or can't be hollowed so, says why: the
// bottom rounded wider than the uprights, whose corners are patches that
// come nearer the inside's than the thickness; a fillet's own face taken
// away; a feature after the fillet.
func TestShellFilletedRefused(t *testing.T) {
	t.Parallel()
	refused := func(d *api.Doc, g api.Group, at api.Vec) (msg string) {
		defer func() {
			if err, ok := recover().(error); ok {
				msg = err.Error()
			}
		}()
		d.Features.ShellSolid([]api.SolidFace{g.Solid().FaceAt(at)}, 2, "")
		return ""
	}
	start := func(every bool) (*api.Doc, api.Group) {
		d := api.New()
		d.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
		g := d.Features.Extrude(20, "")
		var es []api.SolidEdge
		for _, e := range g.Solid().Edges() {
			if a, b := e.Ends(); every && a.Z+b.Z < 30 || a.Z+b.Z < 1 {
				es = append(es, e)
			}
		}
		f := d.Features.FilletSolid(es, 6, "")
		if every {
			for i, e := range es {
				if a, b := e.Ends(); math.Abs(a.Z-b.Z) > 1 {
					f.AsFillet().SetEdgeRadius(i, 3)
				}
			}
		}
		return d, f
	}
	d, f := start(true)
	if msg := refused(d, f, api.V(20, 15, 20)); !strings.Contains(msg, "thinner than 2") {
		t.Errorf("a wider bottom: %q", msg)
	}
	d, f = start(false)
	q := 6 * (1 - math.Sqrt2/2)
	if msg := refused(d, f, api.V(20, q, q)); !strings.Contains(msg, "a fillet made") {
		t.Errorf("a fillet's face: %q", msg)
	}
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Circle(api.V(20, 15, 0), 4)
	h := d.Features.Extrude(20, "")
	h.SetCombine(api.Difference)
	if msg := refused(d, h, api.V(5, 15, 20)); msg == "" {
		t.Error("a hole after the fillet: hollowed")
	}
}
