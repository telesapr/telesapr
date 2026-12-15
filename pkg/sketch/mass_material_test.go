package sketch_test

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// sketchAt draws next in the plane parallel to XY at height z.
func sketchAt(d *api.Doc, z float64) {
	d.Features.Sketch3D("")
	d.Features.SketchAt(d.Sketch.Point(api.V(0, 0, z)), api.V(1, 0, 0), api.V(0, 1, 0), "")
}

// massBlock extrudes the rectangle between two corners by h from z, with a
// density, and combines it so.
func massBlock(d *api.Doc, x0, y0, x1, y1, z, h, density float64, how sketch.CombineAs) api.Group {
	sketchAt(d, z)
	d.Sketch.Rect(api.V(x0, y0, z), api.V(x1, y1, z))
	g := d.Features.Extrude(h, "")
	g.SetCombine(how)
	if density > 0 {
		g.SetDensity(density)
	}
	return g
}

// wantMaterials checks the volumes, in mm³, the only part of r has of
// each density, that they add up to the part's, and its mass and centre
// along x.
func wantMaterials(t *testing.T, r sketch.MassReport, want map[float64]float64, x float64, rel float64) {
	t.Helper()
	if len(r.Parts) != 1 {
		t.Fatalf("%d parts, want 1: %+v", len(r.Parts), r.Parts)
	}
	p := r.Parts[0]
	got := map[float64]float64{}
	sum, mass := 0.0, 0.0
	for _, m := range p.Materials {
		got[m.Density] += m.Volume
		sum += m.Volume
		mass += m.Mass
		if !nearRel(m.Mass, m.Volume*m.Density/1000, 1e-9) {
			t.Errorf("%+v: its mass is not its volume at its density", m)
		}
	}
	if len(got) != len(want) || len(p.Materials) != len(want) {
		t.Errorf("materials %+v, want %v", p.Materials, want)
	}
	wantMass := 0.0
	for d, v := range want {
		wantMass += d * v / 1000
		if !nearRel(got[d], v, rel) {
			t.Errorf("%g mm³ at %g g/cm³, want %g", got[d], d, v)
		}
	}
	if !nearRel(sum, p.Volume, 1e-9) || !nearRel(mass, p.Mass, 1e-9) {
		t.Errorf("materials of %g mm³ and %g g in a part of %g and %g", sum, mass, p.Volume, p.Mass)
	}
	if !nearRel(p.Mass, wantMass, rel) {
		t.Errorf("mass %g, want %g", p.Mass, wantMass)
	}
	if c := r.CenterOfMass.X; math.Abs(c-x) > 1e-3+rel*math.Abs(x) {
		t.Errorf("centre at x %g, want %g", c, x)
	}
}

// Two blocks joined end to end weigh each at its own density, and
// overlapping, what they share is of the one joined last, as a face they
// share is of its colour.
func TestMassUnionOfTwoMaterials(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		from     float64
		resin, x float64
	}{
		// Centres: resin over 0..10 or 0..6, brass over from..20.
		{"beside", 10, 1000, (1.2*1000*5 + 8.5*1000*15) / (1.2*1000 + 8.5*1000)},
		{"overlapping", 6, 600, (1.2*600*3 + 8.5*1400*13) / (1.2*600 + 8.5*1400)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			massBlock(d, 0, 0, 10, 10, 0, 10, 1.2, api.Union)
			red := massBlock(d, c.from, 0, 20, 10, 0, 10, 8.5, api.Union)
			red.SetColor(200, 0, 0)
			r := red.Analyze().MassProperties()
			wantMaterials(t, r, map[float64]float64{1.2: c.resin, 8.5: (20 - c.from) * 100}, c.x, 1e-9)
			if r.Approximate() || r.DensityUnset() {
				t.Errorf("approximate %v, unset %v", r.Approximate(), r.DensityUnset())
			}
			if at := red.Analyze().CenterOfMass(); math.Abs(at.X-c.x) > 1e-9 {
				t.Errorf("Show Center of Mass at x %g, want %g", at.X, c.x)
			}
			// The top face where the two overlap is red.
			for _, tr := range red.Analyze().Mesh().Triangles {
				mid := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
				if mid.X > c.from && tr.Meta.Red != 200 {
					t.Errorf("the face at %v is not of the block joined last", mid)
				}
			}
		})
	}
}

// Cuts after a join take from each material what they reach, and what a
// later block joined takes in is its own: three materials, a slot over
// the first two and a block over the last two.
func TestMassUnionThenCuts(t *testing.T) {
	t.Parallel()
	d := api.New()
	massBlock(d, 0, 0, 10, 10, 0, 10, 1, api.Union)
	massBlock(d, 10, 0, 20, 10, 0, 10, 2, api.Union)
	cut := massBlock(d, 5, 2, 12, 4, -1, 12, 0, api.Difference)
	wantMaterials(t, cut.Analyze().MassProperties(), map[float64]float64{1: 1000 - 5*2*10, 2: 1000 - 2*2*10},
		(1*(1000*5-100*7.5)+2*(1000*15-40*11))/(900+2*960), 1e-9)
	// Over the second's last 3 mm and 7 beyond it.
	last := massBlock(d, 17, 0, 27, 10, 0, 10, 4, api.Union)
	r := last.Analyze().MassProperties()
	wantMaterials(t, r, map[float64]float64{1: 900, 2: 960 - 300, 4: 1000},
		(1*(1000*5-100*7.5)+2*(700*13.5-40*11)+4*1000*22)/(900+2*660+4000), 1e-9)
	// Kept between two planes across all three.
	keep := massBlock(d, 8, 0, 20, 10, 0, 10, 0, api.Intersection)
	r = keep.Analyze().MassProperties()
	if got := r.Parts[0].Materials; len(got) != 3 || !nearRel(r.Volume, 2*100-2*2*10+660+300, 1e-9) {
		t.Errorf("kept %g mm³ of %+v", r.Volume, got)
	}
	wantMaterials(t, r, map[float64]float64{1: 160, 2: 660, 4: 300},
		(1*(200*9-40*9)+2*(700*13.5-40*11)+4*300*18.5)/(160+2*660+4*300), 1e-9)
	if r.Approximate() {
		t.Errorf("approximate: %v", r.Parts[0].Notes)
	}
}

// A steel pin joined through a plate is a whole pin, and a bore down its
// middle is taken from the pin alone.
func TestMassPinInPlate(t *testing.T) {
	t.Parallel()
	const r, bore, long, thick = 5.0, 2.0, 30.0, 10.0
	d := api.New()
	massBlock(d, -20, -20, 20, 20, 0, thick, 2.7, api.Union)
	pin := func(radius float64, how sketch.CombineAs) api.Group {
		sketchAt(d, -10)
		d.Sketch.Circle(api.V(0, 0, -10), radius)
		g := d.Features.Extrude(long, "")
		g.SetCombine(how)
		return g
	}
	pin(r, api.Union).SetDensity(7.85)
	plate := 40*40*thick - math.Pi*r*r*thick
	rod := math.Pi * r * r * long
	rep := d.Active().Analyze().MassProperties()
	wantMaterials(t, rep, map[float64]float64{2.7: plate, 7.85: rod}, 0, 0.01)
	rep = pin(bore, api.Difference).Analyze().MassProperties()
	wantMaterials(t, rep, map[float64]float64{2.7: plate, 7.85: rod - math.Pi*bore*bore*long}, 0, 0.01)
	// About z: the plate's square less the pin's disc, and the pin's ring.
	about := 2.7e-3*(40*40*thick*(1600+1600)/12-math.Pi*r*r*thick*r*r/2) +
		7.85e-3*(rod*r*r/2-math.Pi*bore*bore*long*bore*bore/2)
	if !nearRel(rep.Inertia[2][2], about, 0.01) {
		t.Errorf("about z %g, want %g", rep.Inertia[2][2], about)
	}
	if rep.Approximate() {
		t.Errorf("approximate: %v", rep.Parts[0].Notes)
	}
}

// A density set on one group is that of the whole solid joined, as
// before two could be told apart: of the groups before it, of those
// after, and one set on a cut counts where no other is.
func TestMassDensityInherited(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		a, b, cut  float64
		density    float64
		unset, two bool
	}{
		{"on the first", 3, 0, 0, 3, false, false},
		{"on the last", 0, 3, 0, 3, false, false},
		{"on the cut", 0, 0, 3, 3, false, false},
		{"on a joined one, not the cut's", 3, 0, 5, 3, false, false},
		{"the same on both", 3, 3, 0, 3, false, false},
		{"none", 0, 0, 0, 1, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			massBlock(d, 0, 0, 10, 10, 0, 10, c.a, api.Union)
			massBlock(d, 10, 0, 20, 10, 0, 10, c.b, api.Union)
			g := massBlock(d, 5, 2, 12, 4, -1, 12, c.cut, api.Difference)
			r := g.Analyze().MassProperties()
			if p := r.Parts[0]; len(r.Parts) != 1 || len(p.Materials) != 0 || p.Density != c.density || p.DensitySet == c.unset || !nearRel(p.Volume, 2000-140, 1e-9) {
				t.Errorf("%+v", r.Parts)
			}
		})
	}
}

// A repeat, a mirror and a mirror of the whole solid weigh as what they
// copy, and later cuts come off each.
func TestMassCopiesOfMaterials(t *testing.T) {
	t.Parallel()
	d := api.New()
	massBlock(d, 0, 0, 100, 10, 0, 5, 1, api.Union)
	massBlock(d, 10, 2, 16, 8, 5, 5, 8, api.Union) // 180 mm³ on the bar
	rep := d.Features.Translate(3, api.V(20, 0, 0), "")
	wantMaterials(t, rep.Analyze().MassProperties(), map[float64]float64{1: 5000, 8: 540}, (5000*50+8*540*33)/(5000+8*540.0), 1e-9)
	cut := massBlock(d, 10, 2, 56, 8, 8, 5, 0, api.Difference) // the top 2 mm of each
	wantMaterials(t, cut.Analyze().MassProperties(), map[float64]float64{1: 5000, 8: 3 * 36 * 3}, (5000*50+8*324*33)/(5000+8*324.0), 1e-9)
	// Reflected in the plane x = 0, beside itself.
	m := d.Features.Mirror(d.Workplane("YZ"), "")
	m.AsMirror().SetMirrorSolid(true)
	r := m.Analyze().MassProperties()
	wantMaterials(t, r, map[float64]float64{1: 10000, 8: 648}, 0, 1e-9)
	if r.Approximate() {
		t.Errorf("approximate: %v", r.Parts[0].Notes)
	}
}

// A shell hollows both of two materials, and a chamfer takes from the one
// whose edge it cuts, exactly. One that fills a corner in is said to:
// whose the fill is isn't known.
func TestMassEditedAfterJoin(t *testing.T) {
	t.Parallel()
	edge := func(g api.Group, a, b api.Vec) api.SolidEdge {
		for _, e := range g.Solid().Edges() {
			p, q := e.Ends()
			if p.Minus(a).Magnitude()+q.Minus(b).Magnitude() < 1e-6 || p.Minus(b).Magnitude()+q.Minus(a).Magnitude() < 1e-6 {
				return e
			}
		}
		t.Fatalf("no edge from %v to %v", a, b)
		return api.SolidEdge{}
	}
	d := api.New()
	massBlock(d, 0, 0, 10, 10, 0, 10, 1, api.Union)
	top := massBlock(d, 10, 0, 20, 10, 0, 10, 2, api.Union)
	g := d.Features.ChamferSolid([]api.SolidEdge{edge(top, api.V(20, 0, 10), api.V(20, 10, 10))}, 2, "")
	r := g.Analyze().MassProperties()
	wantMaterials(t, r, map[float64]float64{1: 1000, 2: 980},
		(1000*5+2*(1000*15-20*(20-2/3.0)))/(1000+2*980.0), 1e-9)
	if r.Approximate() {
		t.Errorf("chamfered: %v", r.Parts[0].Notes)
	}

	d = api.New()
	massBlock(d, 0, 0, 10, 10, 0, 10, 1, api.Union)
	top = massBlock(d, 10, 0, 20, 10, 0, 10, 2, api.Union)
	g = d.Features.ShellSolid([]api.SolidFace{top.Solid().FaceAt(api.V(5, 5, 10))}, 1, "")
	r = g.Analyze().MassProperties()
	// Inside, 9 by 8 by 9 of each block.
	wantMaterials(t, r, map[float64]float64{1: 352, 2: 352},
		(1000*5-648*5.5+2*(1000*15-648*14.5))/(3*352.0), 1e-9)
	if r.Approximate() {
		t.Errorf("hollowed: %v", r.Parts[0].Notes)
	}

	d = api.New()
	massBlock(d, 0, 0, 20, 10, 0, 10, 1, api.Union)
	top = massBlock(d, 10, 0, 20, 10, 10, 10, 2, api.Union)
	g = d.Features.ChamferSolid([]api.SolidEdge{edge(top, api.V(10, 0, 10), api.V(10, 10, 10))}, 2, "")
	r = g.Analyze().MassProperties()
	p := r.Parts[0]
	if !r.Approximate() || !nearRel(p.Uncertain, 20, 1e-6) || !strings.Contains(strings.Join(p.Notes, ""), "filled in 20 mm³") {
		t.Errorf("a filled corner: %+v", p)
	}
	if !nearRel(p.Volume, 3020, 1e-9) || !nearRel(p.Mass, (2020+2*1000)/1000.0, 1e-6) {
		t.Errorf("volume %g, mass %g", p.Volume, p.Mass)
	}
}

// A block joined after another was assembled is a part of its own, which
// the others give way to, and a cut after it cuts them all: the parts add
// up to the model.
func TestMassJoinedToAssembly(t *testing.T) {
	t.Parallel()
	d := api.New()
	massBlock(d, 0, 0, 10, 10, 0, 10, 1, api.Union)
	massBlock(d, 10, 0, 20, 10, 0, 10, 2, api.Assemble)
	last := massBlock(d, 5, 0, 15, 10, 10, 10, 4, api.Union)
	r := last.Analyze().MassProperties()
	if len(r.Parts) != 3 || !nearRel(r.Mass, 1+2+4, 1e-9) || !nearRel(r.Volume, 3000, 1e-9) || r.Approximate() {
		t.Errorf("joined: %+v", r)
	}
	cut := massBlock(d, 8, 0, 12, 10, -1, 30, 0, api.Difference)
	r = cut.Analyze().MassProperties()
	if len(r.Parts) != 3 || !nearRel(r.Mass, 0.8+2*0.8+4*0.6, 1e-9) || r.Approximate() {
		t.Errorf("cut: %+v", r)
	}
	if v := cut.Analyze().Volume(); !nearRel(v, r.Volume, 1e-9) {
		t.Errorf("the parts have %g mm³ of %g", r.Volume, v)
	}
	if c := r.CenterOfMass; c.Minus(geom.Vector{X: c.X, Y: 5, Z: c.Z}).Magnitude() > 1e-9 {
		t.Errorf("centre %v", c)
	}
}
