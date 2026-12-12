package sketch_test

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/topo"
)

// What a feature is made from, its source, is changed after it is made:
// one undo step, saved, refused where its constructor would refuse it,
// and nothing that referred to the old source's copies comes to mean
// something else.

// rectIn is a sketch of a rectangle in a workplane of the references.
func rectIn(d *api.Doc, plane, name string, a, b api.Vec) api.Group {
	g := d.Features.SketchIn(d.Workplane(plane), name)
	d.Sketch.Rect(a, b)
	return g
}

// An extrusion takes another sketch, in another plane: it goes as deep
// along that plane's normal, undo and redo come back identical, and the
// old sketch is then nothing to it.
func TestExtrudeSourceChanged(t *testing.T) {
	t.Parallel()
	d := api.New()
	side := rectIn(d, "ZX", "side", api.V(30, 0, 0), api.V(34, 0, 6))
	top := rectIn(d, "XY", "top", api.V(0, 0, 0), api.V(20, 10, 0))
	ex := d.Features.Extrude(10, "ex")
	if v := sound(t, ex, "of top"); math.Abs(v-2000) > 1e-6 {
		t.Fatalf("of top: volume %g", v)
	}
	step(d)
	before := saved(t, d)
	ex.SetSource(side)
	if v := sound(t, ex, "of side"); math.Abs(v-240) > 1e-6 {
		t.Errorf("of side: volume %g, want 240", v)
	}
	if lo, hi := ex.Analyze().Bounds(); math.Abs(lo.Y) > 1e-9 || math.Abs(hi.Y-10) > 1e-9 {
		t.Errorf("of side: from %v to %v, want 10 along +y", lo, hi)
	}
	if ex.Source().H != side.H {
		t.Errorf("the source is %s", ex.Source().Name())
	}
	undoRedo(t, d, before)
	roundTrip(t, d)
	if deps := ex.History().DependsOn(); len(deps) != 1 || deps[0].H != side.H {
		t.Errorf("made from side, it depends on %v", deps)
	}
	// The old sketch may go without it.
	top.Delete()
	if v := sound(t, ex, "top deleted"); math.Abs(v-240) > 1e-6 {
		t.Errorf("top deleted: volume %g", v)
	}
}

// Back to the source it had, a feature makes the same entities as
// before, by the same handles, and its file is what it was but for what
// it keeps of the other source's.
func TestSourceChangedBack(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := rectIn(d, "XY", "b", api.V(30, 0, 0), api.V(34, 6, 0))
	a := rectIn(d, "XY", "a", api.V(0, 0, 0), api.V(20, 10, 0))
	ex := d.Features.Extrude(10, "ex")
	handles := func() map[core.HEntity]api.Vec {
		out := map[core.HEntity]api.Vec{}
		for _, e := range ex.Entities() {
			if e.Kind() == "line" {
				out[e.H] = e.Start().Pos()
			}
		}
		return out
	}
	was := handles()
	rim := ex.Solid().EdgeAt(api.V(10, 0, 10))
	f := d.Features.FilletSolid([]api.SolidEdge{rim}, 1, "f")
	sound(t, f, "filleted")
	ex.SetSource(b)
	other := handles()
	for h := range other {
		if _, ok := was[h]; ok {
			t.Errorf("%x stands for a line of both sketches", h.V)
		}
	}
	if p := f.Problem(); !strings.Contains(p, "no longer") {
		t.Errorf("the fillet of an edge that is gone: problem %q", p)
	}
	ex.SetSource(a)
	if now := handles(); len(now) != len(was) {
		t.Errorf("%d lines back, want %d", len(now), len(was))
	} else {
		for h, p := range was {
			if q, ok := now[h]; !ok || q.Minus(p).Magnitude() > 1e-9 {
				t.Errorf("line %x from %v is now from %v", h.V, p, q)
			}
		}
	}
	sound(t, f, "filleted again")
	ex.SetSource(b)
	if now := handles(); len(now) != len(other) {
		t.Errorf("%d lines of b again, want %d", len(now), len(other))
	}
	roundTrip(t, d)
}

// What a later sketch was dimensioned to in the old source's extrusion
// is deleted and listed.
func TestSourceChangedBreaksConstraints(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := rectIn(d, "XY", "b", api.V(30, 0, 0), api.V(34, 6, 0))
	rectIn(d, "XY", "a", api.V(0, 0, 0), api.V(20, 10, 0))
	ex := d.Features.Extrude(10, "ex")
	corner := lineAlong(t, ex, api.V(0, 0, 10), api.V(20, 0, 10)).Start()
	d.Features.Sketch3D("after")
	p := d.Sketch.Point(api.V(1, 2, 12))
	d.Constrain.Coincident(p, corner)
	if len(d.Features.BrokenReferences()) != 0 {
		t.Fatal("broken before the change")
	}
	ex.SetSource(b)
	refs := d.Features.BrokenReferences()
	if len(refs) != 1 || !strings.Contains(refs[0].Missing, "ex") {
		t.Errorf("broken references %v, want the coincidence", refs)
	}
}

// A round face is named by its place in the group: the same place in
// another sketch's extrusion is another face, so what was picked by it is
// listed as broken and taken from the fillet, the shell and the sketch's
// dimension; what was picked on a flat side is a name that is gone.
func TestSourceChangedBreaksPlaces(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := d.Features.SketchIn(d.Workplane("XY"), "b")
	d.Sketch.Circle(api.V(50, 0, 0), 5)
	d.Features.SketchIn(d.Workplane("XY"), "a")
	d.Sketch.Circle(api.V(0, 0, 0), 10)
	ex := d.Features.Extrude(10, "ex")
	rim := ex.Solid().EdgeAt(api.V(10, 0, 10))
	round := ex.Solid().FaceAt(api.V(10, 0, 5))
	f := d.Features.FilletSolid([]api.SolidEdge{rim}, 1, "f")
	sound(t, f, "filleted")
	d.Datums.NameFace("axis", round)
	step(d)
	before := saved(t, d)
	ex.SetSource(b)
	if n := len(f.SolidEdges()); n != 0 {
		t.Errorf("the fillet keeps %d edges", n)
	}
	if p := f.Problem(); !strings.Contains(p, "no edges") {
		t.Errorf("the fillet: problem %q", p)
	}
	var items []string
	for _, r := range d.Features.BrokenReferences() {
		items = append(items, r.Item)
	}
	if strings.Join(items, " ") != "edge face" {
		t.Errorf("broken references %v, want an edge and a face", items)
	}
	undoRedo(t, d, before)
}

// A shell's walls are counted round the solid it hollows, so a pick on
// one is taken away with the solid's shape; the shell itself, open at the
// extrusion's top, stays open at the new one's. A dimension on the
// drawing's sheet goes as a pick does.
func TestSourceChangedUnderAShell(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := d.Features.SketchIn(d.Workplane("XY"), "b")
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(20, 0, 0), api.V(20, 10, 0), api.V(10, 10, 0), api.V(10, 20, 0), api.V(0, 20, 0))
	rectIn(d, "XY", "a", api.V(0, 0, 0), api.V(20, 20, 0))
	ex := d.Features.Extrude(10, "ex")
	sh := d.Features.ShellSolid([]api.SolidFace{ex.Solid().FaceAt(api.V(10, 10, 10))}, 1, "sh")
	sound(t, sh, "the shell")
	inside := sh.Solid().EdgeAt(api.V(1, 1, 5))
	top := sh.Solid().EdgeAt(api.V(10, 0, 10))
	c := d.Features.ChamferSolid([]api.SolidEdge{top, inside}, 0.2, "c")
	c.AsChamfer().SetEdgeDistance(0, 0.3)
	sound(t, c, "the chamfer")
	d.With(func(sk *sketch.Sketch) {
		sk.Drawing = sketch.DefaultDrawing()
		for _, n := range sk.Group(c.H).SolidEdges {
			sk.Drawing.Dimensions = append(sk.Drawing.Dimensions, sketch.DrawingDimension{View: "front", Kind: "length", Edges: []topo.Name{n}})
		}
	})
	sound(t, c, "the chamfer")
	step(d)
	before := saved(t, d)
	ex.SetSource(b)
	// The L's section is 300 and its outline 80 long.
	if v := sound(t, sh, "the L's shell"); math.Abs(v-(3000-9*(300-80+4))) > 1e-6 {
		t.Errorf("the L's shell: volume %g, want %g", v, 3000.0-9*(300-80+4))
	}
	if es := c.SolidEdges(); len(es) != 1 || es[0].Name() != top.Name() {
		t.Errorf("the chamfer keeps %v, want the top edge", es)
	}
	if n := len(sketchOf(d).Drawing.Dimensions); n != 1 {
		t.Errorf("the drawing keeps %d dimensions, want 1", n)
	}
	if refs := d.Features.BrokenReferences(); len(refs) != 2 || !strings.Contains(refs[1].Text, "a length on the drawing") {
		t.Errorf("broken references %v", refs)
	}
	undoRedo(t, d, before)
}

// Each kind of feature with a source takes another, and its volume
// follows; undo and redo come back identical.
func TestEverySourceChanged(t *testing.T) {
	t.Parallel()
	// Each makes a feature of one source, and gives another and the
	// volume the model then has.
	cases := map[string]func(d *api.Doc) (g, src api.Group, want float64){
		"lathe": func(d *api.Doc) (g, src api.Group, want float64) {
			src = rectIn(d, "XY", "b", api.V(0, 2, 0), api.V(10, 3, 0))
			rectIn(d, "XY", "a", api.V(0, 4, 0), api.V(10, 5, 0))
			axis := d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
			axis.SetConstruction(true)
			return d.Features.Lathe(axis, ""), src, math.Pi * 5 * 10
		},
		"revolve": func(d *api.Doc) (g, src api.Group, want float64) {
			src = rectIn(d, "XY", "b", api.V(0, 2, 0), api.V(10, 3, 0))
			rectIn(d, "XY", "a", api.V(0, 4, 0), api.V(10, 5, 0))
			axis := d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
			axis.SetConstruction(true)
			return d.Features.Revolve(axis, 90, ""), src, math.Pi * 5 * 10 / 4
		},
		"helix": func(d *api.Doc) (g, src api.Group, want float64) {
			src = rectIn(d, "XY", "b", api.V(0, 8, 0), api.V(1, 9, 0))
			rectIn(d, "XY", "a", api.V(0, 4, 0), api.V(2, 5, 0))
			axis := d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
			axis.SetConstruction(true)
			return d.Features.Helix(axis, 360, 5, ""), src, math.Pi * (81 - 64)
		},
		"sweep": func(d *api.Doc) (g, src api.Group, want float64) {
			d.Features.SketchIn(d.Workplane("ZX"), "path")
			line := d.Sketch.Line(api.V(3, 0, 0), api.V(3, 0, 10))
			src = rectIn(d, "XY", "b", api.V(2, -1, 0), api.V(4, 1, 0))
			rectIn(d, "XY", "a", api.V(1, -2, 0), api.V(5, 2, 0))
			return d.Features.Sweep([]api.Entity{line}, ""), src, 40
		},
		"translate": func(d *api.Doc) (g, src api.Group, want float64) {
			src = block(d, 0, 0, 10, 10, 2)
			d.Features.SketchIn(d.Workplane("XY"), "s")
			d.Sketch.Circle(api.V(0, 50, 0), 3)
			return d.Features.Translate(3, api.V(20, 0, 0), ""), src, 600
		},
		"rotate": func(d *api.Doc) (g, src api.Group, want float64) {
			src = block(d, 10, 0, 20, 5, 2)
			d.Features.SketchIn(d.Workplane("XY"), "s")
			d.Sketch.Circle(api.V(0, 50, 0), 3)
			return d.Features.Rotate(4, d.Origin(), d.Workplane("XY").Normal(), 90, ""), src, 400
		},
		"mirror": func(d *api.Doc) (g, src api.Group, want float64) {
			src = block(d, 10, 0, 20, 5, 2)
			d.Features.SketchIn(d.Workplane("XY"), "s")
			d.Sketch.Circle(api.V(0, 50, 0), 3)
			return d.Features.Mirror(d.Workplane("YZ"), ""), src, 200
		},
	}
	for name, make := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			d.Edit.SetChordTolerance(0.002)
			g, src, want := make(d)
			if p := g.Problem(); p != "" {
				t.Fatal(p)
			}
			step(d)
			before := saved(t, d)
			g.SetSource(src)
			if v := sound(t, g, name); !nearRel(v, want, 3e-3) {
				t.Errorf("volume %g, want %g", v, want)
			}
			undoRedo(t, d, before)
			// The file doesn't keep the tolerance.
			d.With(func(sk *sketch.Sketch) { sk.ChordTolPct = 0 })
			roundTrip(t, d)
		})
	}
}

// A step and repeat and a pattern moved on to a later group: the hole
// made after the one they repeated.
func TestCopiesOfALaterGroup(t *testing.T) {
	t.Parallel()
	d := api.New()
	plate := block(d, 0, 0, 100, 20, 4)
	hole := func(y float64) api.Group {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(5, y, 0), api.V(7, y+2, 0))
		h := d.Features.Extrude(4, "")
		h.SetCombine(sketch.CombineDifference)
		return h
	}
	first := hole(2)
	path := d.Features.SketchIn(d.Workplane("XY"), "path")
	line := d.Sketch.Line(api.V(6, 30, 0), api.V(66, 30, 0))
	d.Activate(first)
	d.Features.Translate(2, api.V(20, 0, 0), "t")
	d.Activate(path)
	second := hole(10)
	p := d.Features.PatternAlongPath([]api.Entity{line}, 4, "p")
	if v := sound(t, p, "of the second"); math.Abs(v-(8000-6*16)) > 1e-6 {
		t.Fatalf("of the second: volume %g", v)
	}
	// The plate, and a hole's copies, with a solid between.
	for _, src := range []api.Group{plate, first} {
		refusedWith(t, "changes the solid between", func() { p.SetSource(src) })
	}
	if p.Source().H != second.H {
		t.Errorf("after the refusals the source is %s", p.Source().Name())
	}
	d.Activate(second)
	none := d.Features.SketchIn(d.Workplane("XY"), "none")
	refusedWith(t, "makes no solid", func() { p.SetSource(none) })
	third := hole(15)
	p.SetSource(third)
	if v := sound(t, p, "of the third"); math.Abs(v-(8000-7*16)) > 1e-6 {
		t.Errorf("of the third: volume %g, want %g", v, 8000.0-7*16)
	}
}

// What can't be a source, each refused by name, the feature unchanged.
func TestSourceMisuse(t *testing.T) {
	t.Parallel()
	d := api.New()
	good := rectIn(d, "XY", "good", api.V(30, 0, 0), api.V(34, 6, 0))
	open := d.Features.SketchIn(d.Workplane("XY"), "open")
	d.Sketch.Polyline(false, api.V(0, 0, 0), api.V(5, 0, 0), api.V(5, 5, 0))
	empty := d.Features.SketchIn(d.Workplane("XY"), "empty")
	in3d := d.Features.Sketch3D("in3d")
	across := rectIn(d, "XY", "across", api.V(0, -2, 0), api.V(10, 3, 0))
	a := rectIn(d, "XY", "a", api.V(0, 4, 0), api.V(10, 5, 0))
	axis := d.Sketch.Line(api.V(0, 0, 0), api.V(10, 0, 0))
	axis.SetConstruction(true)
	lathe := d.Features.Lathe(axis, "lathe")
	later := rectIn(d, "XY", "later", api.V(0, 0, 0), api.V(1, 1, 0))
	ex := d.Features.Extrude(3, "ex")
	on := d.Features.SketchOnFace(ex.Solid().FaceAt(api.V(0.5, 0.5, 3)), "on")
	d.Sketch.Rect(api.V(0.2, 0.2, 3), api.V(0.8, 0.8, 3))
	step(d)
	saved(t, d) // the sketch on a face settles in its last bit
	before := saved(t, d)
	for _, c := range []struct {
		want   string
		g, src api.Group
	}{
		{want: "is not closed", g: lathe, src: open},
		{want: "no closed loops", g: lathe, src: empty},
		{want: "not a sketch in a workplane", g: lathe, src: in3d},
		{want: "crosses the axis", g: lathe, src: across},
		{want: "at or after", g: lathe, src: later},
		{want: "at or after", g: lathe, src: lathe},
		{want: "itself made from", g: ex, src: on},
		{want: "is not a sketch", g: ex, src: lathe},
		{want: "not made from another group", g: a, src: good},
	} {
		refusedWith(t, c.want, func() { c.g.SetSource(c.src) })
	}
	refusedWith(t, "made from one other", func() { a.Source() })
	for _, src := range []uint32{core.HGroupReferences, 999} {
		if err := sketchOf(d).SetGroupSource(ex.H, core.HGroup{V: src}); err == nil {
			t.Errorf("group %d taken as a source", src)
		}
	}
	if now := saved(t, d); string(now) != string(before) {
		t.Errorf("a refusal changed the model:\n%s\n----\n%s", now, before)
	}
	f := d.Features.FilletSolid([]api.SolidEdge{ex.Solid().EdgeAt(api.V(0.5, 0, 3))}, 0.2, "f")
	refusedWith(t, "whole solid before it", func() { f.SetSource(good) })
	good.SetSuppress(api.SuppressWhole)
	refusedWith(t, "left out of the model", func() { lathe.SetSource(good) })
}

// A draft of chosen sides names curves of the sketch it leans, which
// another sketch has not.
func TestSourceOfAPartlyDraftedExtrusion(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := rectIn(d, "XY", "b", api.V(30, 0, 0), api.V(40, 10, 0))
	a := rectIn(d, "XY", "a", api.V(0, 0, 0), api.V(20, 10, 0))
	ex := d.Features.Extrude(5, "")
	ex.AsExtrude().SetDraft(10)
	ex.AsExtrude().SetDraftFaces([]api.Entity{lineAlong(t, a, api.V(0, 0, 0), api.V(20, 0, 0))})
	sound(t, ex, "one side")
	refusedWith(t, "only some sides", func() { ex.SetSource(b) })
	ex.AsExtrude().SetDraftFaces(nil)
	ex.SetSource(b)
	sound(t, ex, "every side of b")
}

// A thread's groups are made from each other.
func TestSourceOfAThread(t *testing.T) {
	t.Parallel()
	d := api.New()
	b := rectIn(d, "XY", "b", api.V(30, 0, 0), api.V(40, 10, 0))
	d.Features.SketchIn(d.Workplane("XY"), "a")
	c := d.Sketch.Circle(api.V(0, 0, 0), 3)
	d.Features.Extrude(10, "")
	helix := d.Features.Thread(c, api.ThreadOptions{Designation: "M6", Length: 6})
	refusedWith(t, "edit the thread", func() { helix.SetSource(b) })
}

// A wrap laid onto another face: from a cylinder onto a cone beside it,
// at the same height, and the faces that can't take it refused.
func TestWrapFaceChanged(t *testing.T) {
	t.Parallel()
	d := api.New()
	// A cylinder of 10, its upper half a cone down to 6.
	d.Features.SketchIn(d.Workplane("ZX"), "half")
	d.Sketch.Polyline(true, api.V(0, 0, 0), api.V(10, 0, 0), api.V(10, 0, 20), api.V(6, 0, 40), api.V(0, 0, 40))
	axis := d.Sketch.Line(api.V(0, 0, 0), api.V(0, 0, 40))
	axis.SetConstruction(true)
	body := d.Features.Lathe(axis, "body")
	base := sound(t, body, "the body")
	cylinder, cone := body.Solid().FaceAt(api.V(10, 0, 10)), body.Solid().FaceAt(api.V(8, 0, 30))
	d.Features.SketchIn(d.Workplane("ZX"), "mark")
	d.Sketch.Rect(api.V(-2, 0, 8), api.V(2, 0, 12))
	w := d.Features.Emboss(cylinder, 1, "w")
	one := sound(t, w, "on the cylinder")
	if one <= base {
		t.Fatalf("the wrap adds %g", one-base)
	}
	step(d)
	before := saved(t, d)
	refusedWith(t, "neither a cylinder nor a cone", func() { w.AsWrap().SetFace(body.Solid().FaceAt(api.V(1, 1, 0))) })
	w.AsWrap().SetFace(cylinder) // the same: nothing changes
	if after := saved(t, d); string(after) != string(before) {
		t.Error("a refusal or the same face changed the model")
	}
	w.AsWrap().SetFace(cone)
	if f := w.AsWrap().Face(); f.ID() != cone.ID() {
		t.Errorf("the face is %x, want %x", f.ID(), cone.ID())
	}
	r := w.Analyze().Check()
	if p := w.Problem(); p != "" || !r.Sound() || r.Volume <= base {
		t.Errorf("on the cone: problem %q, %s", p, r.String())
	}
	undoRedo(t, d, before)
	roundTrip(t, d)
	// The wrap's own face comes after it, and only a wrap has one.
	faces := w.Solid().Faces()
	refusedWith(t, "at or after", func() { w.AsWrap().SetFace(faces[len(faces)-1]) })
	refusedWith(t, "AsWrap", func() { body.AsWrap() })
}

// A wrap made from another sketch, and one it can't be made from.
func TestWrapSourceChanged(t *testing.T) {
	t.Parallel()
	d := api.New()
	_, face := cylinderBody(d, 10, 40)
	small := rectIn(d, "ZX", "small", api.V(-2, 0, 10), api.V(2, 0, 14))
	flat := rectIn(d, "XY", "flat", api.V(-2, -2, 0), api.V(2, 2, 0))
	rectIn(d, "ZX", "large", api.V(-5, 0, 10), api.V(5, 0, 30))
	w := d.Features.Emboss(face, 1, "w")
	large := sound(t, w, "large")
	step(d)
	before := saved(t, d)
	refusedWith(t, "", func() { w.SetSource(flat) })
	w.SetSource(small)
	if v := sound(t, w, "small"); v >= large {
		t.Errorf("the smaller sketch raises as much: %g, %g", v, large)
	}
	undoRedo(t, d, before)
}
