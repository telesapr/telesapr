package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// With the parts drawn apart, a part's sketch is drawn moved with it,
// as are a cosmetic thread on a part and what the picker finds there;
// the ground's sketch stays. Turned off, all are where the model has
// them.
func TestExplodeMovesSketchesAndThreads(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(60, 40, 0))
	doc.Features.Extrude(-5, "plate")
	postSketch := doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(45, 15, 0), api.V(55, 25, 0))
	doc.Features.Extrude(20, "post").SetCombine(api.Assemble)
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Circle(api.V(15, 20, 0), 5)
	rod := doc.Features.Extrude(30, "rod")
	rod.SetCombine(api.Assemble)
	doc.Features.ThreadOnFace(rod.Solid().FaceAt(api.V(20, 20, 15)),
		api.ThreadOptions{Designation: "M10", Length: 18, Cosmetic: true})

	sk := ss.SK
	gw := ss.GW
	g := sk.Group(gw.activeGroupH())
	g.GenerateDisplayItems(sk)
	marks := cosmeticThreadMarks(sk, g)
	var line, plateLine *core.Entity
	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Type != core.EntityLineSegment {
			continue
		}
		switch e.Group {
		case postSketch.H:
			line = e
		case sk.GroupOrder[1]:
			plateLine = e
		}
	}
	if line == nil || plateLine == nil {
		t.Fatal("no line in the post's or the plate's sketch")
	}
	at := gw.pointGetDrawNum(sk.Entity(line.Point[0]))

	doc.View.SetExplode("2")
	parts := doc.View.Explode().Parts
	if len(parts) != 3 {
		t.Fatalf("parts %+v", parts)
	}
	post, rodMove := parts[1].Move, parts[2].Move
	if mv := gw.entityExplodeOffset(line); mv.Minus(post).Magnitude() > 1e-9 {
		t.Errorf("the post's sketch drawn moved by %v, want %v", mv, post)
	}
	if mv := gw.entityExplodeOffset(plateLine); mv.Magnitude() != 0 {
		t.Errorf("the plate's sketch drawn moved by %v", mv)
	}
	moved := cosmeticThreadMarks(sk, g)
	if len(moved.Edges) != len(marks.Edges) || len(marks.Edges) == 0 {
		t.Fatalf("%d thread marks, %d before", len(moved.Edges), len(marks.Edges))
	}
	for i := range marks.Edges {
		if d := moved.Edges[i].A.Minus(marks.Edges[i].A).Minus(rodMove); d.Magnitude() > 1e-9 {
			t.Fatalf("thread mark %d moved by %v, want the rod's %v", i, moved.Edges[i].A.Minus(marks.Edges[i].A), rodMove)
		}
	}
	// The line is picked where it is drawn, not where the model has it.
	near := func(p geom.Vector) bool {
		op := &render.ObjectPicker{Cam: gw.Camera(), SelRadius: 10, Point: gw.ProjectPoint(p), MinDistance: 1e12, MaxZIndex: -1}
		gw.drawEntity(line, entityDrawDefault, op)
		return op.MinDistance < 1
	}
	if !near(at.Plus(post)) || near(at) {
		t.Errorf("the post's sketch picked at %v %v, where it is drawn %v", at, near(at), near(at.Plus(post)))
	}

	doc.View.ClearExplode()
	if p := gw.pointGetDrawNum(sk.Entity(line.Point[0])); p != at {
		t.Errorf("the post's sketch drawn at %v with the view off, want %v", p, at)
	}
}

// The exploded view draws the parts apart, in the window and in what
// Render writes, and picks no face of the solid while it is on; turned
// off, the picture and the picking are as before.
func TestExplodeRender(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(60, 40, 0))
	doc.Features.Extrude(-5, "plate")
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(45, 15, 0), api.V(55, 25, 0))
	doc.Features.Extrude(20, "post").SetCombine(api.Assemble)

	dir := t.TempDir()
	render := func(name string) []byte {
		path := filepath.Join(dir, name+".png")
		if err := doc.File.Render(path, 320, 240, "isometric"); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	gw := ss.GW
	facePicked := func() bool {
		// A point of the plate's top, away from the post and every
		// line of the sketches.
		gw.HitTestMakeSelection(gw.ProjectPoint(geom.Vector{X: 20, Y: 8}))
		return gw.hover.Face != 0 || gw.hover.Entity.V != 0 && ss.SK.Entity(gw.hover.Entity).IsFace()
	}

	before := render("before")
	if !facePicked() {
		t.Fatal("no face picked with the view off")
	}
	doc.View.SetExplode("2")
	if !gw.exploded() {
		t.Fatal("not exploded")
	}
	if bytes.Equal(render("exploded"), before) {
		t.Error("the exploded picture is the one before")
	}
	if facePicked() {
		t.Error("a face picked with the parts exploded")
	}
	doc.View.ClearExplode()
	if !bytes.Equal(render("after"), before) {
		t.Error("the picture after the view is off is not the one before")
	}
	if !facePicked() {
		t.Error("no face picked after the view is off")
	}
}
