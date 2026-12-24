package ui

import (
	"io"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// facesCanvas keeps the meshes DrawFaces is given and the faces it is
// to draw of each.
type facesCanvas struct {
	*recordingCanvas
	drawn []facesDrawn
}

type facesDrawn struct {
	mesh  *srf.SMesh
	faces []uint32
}

func (fc *facesCanvas) DrawFaces(m *srf.SMesh, faces []uint32, _ render.HFill) {
	fc.drawn = append(fc.drawn, facesDrawn{m, faces})
}

// litTriangles counts the triangles DrawFaces was asked to draw, and
// how many of them are not of part hg.
func (fc *facesCanvas) litTriangles(hg core.HGroup) (lit, others int) {
	for _, d := range fc.drawn {
		for _, tr := range d.mesh.Triangles {
			for _, f := range d.faces {
				if uint32(tr.Meta.Face) != f {
					continue
				}
				lit++
				if (core.HEntity{V: uint32(tr.Meta.Face)}).Group() != hg {
					others++
				}
				break
			}
		}
	}
	return lit, others
}

// A linked STL hovered in the list of parts lights its triangles, which
// carry no face, and only they, also with the parts drawn apart.
func TestHoverMeshPartLightsItUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cube := api.New()
	cube.Sketch.Rect(api.V(40, 0, 0), api.V(44, 4, 0))
	cube.Features.Extrude(4, "")
	stl := filepath.Join(dir, "cube.stl")
	if err := cube.File.Export(stl); err != nil {
		t.Fatal(err)
	}
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(10, 10, 0))
	doc.Features.Extrude(10, "block")
	mesh, err := doc.Assembly.Link(stl, "")
	if err != nil {
		t.Fatal(err)
	}
	mesh.SetCombine(api.Assemble)

	gw := ss.GW
	lit := func() (n int, minX float64) {
		fc := &facesCanvas{recordingCanvas: newRecordingCanvas(io.Discard)}
		g := ss.SK.Group(gw.activeGroupH())
		g.GenerateDisplayItems(ss.SK) // as drawGroup does first
		gw.drawMesh(g, drawMeshHovered, fc)
		minX = math.Inf(1)
		for _, d := range fc.drawn {
			for _, tr := range d.mesh.Triangles {
				if slices.Contains(d.faces, uint32(tr.Meta.Face)) {
					n++
					minX = min(minX, tr.A.X, tr.B.X, tr.C.X)
				}
			}
		}
		return n, minX
	}
	gw.hover.Part = mesh.H
	if n, x := lit(); n != 12 || x < 40-1e-6 {
		t.Errorf("the STL hovered lights %d triangles, from x %g", n, x)
	}
	doc.View.SetExplode("")
	move := doc.View.Explode().Parts[1].Move
	if n, x := lit(); n != 12 || math.Abs(x-(40+move.X)) > 1e-6 {
		t.Errorf("the STL hovered apart lights %d triangles, from x %g, want %g", n, x, 40+move.X)
	}
}

// run steps line as a scenario does, letting the window settle after.
func (r *uiScriptRunner) run(line string) {
	r.step(line)
	r.settle()
}

// TestHoverPartLightsItUp hovers a part's name in the list of parts and
// on its link group's screen: the part's triangles, and only they, are
// drawn hovered, nothing is added to undo, and moving off the name
// lights nothing.
func TestHoverPartLightsItUp(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	for _, line := range []string{
		"copy $testdata/ui/mechanism/fourbar_hinged.tlspr $tmp/fourbar.tlspr",
		"copy $testdata/ui/mechanism/bar20.tlspr $tmp/bar20.tlspr",
		"copy $testdata/ui/mechanism/bar50.tlspr $tmp/bar50.tlspr",
		"copy $testdata/ui/mechanism/bar60.tlspr $tmp/bar60.tlspr",
		"file $tmp/fourbar.tlspr",
		"menu File|Open...",
		"menu Assembly|Parts",
	} {
		r.run(line)
	}
	gw := r.ss.GW
	lit := func(hg core.HGroup) (int, int) {
		fc := &facesCanvas{recordingCanvas: newRecordingCanvas(io.Discard)}
		gw.drawMesh(r.ss.SK.Group(gw.activeGroupH()), drawMeshHovered, fc)
		return fc.litTriangles(hg)
	}
	undo := r.ss.SK.Undo.Cnt

	crank := core.HGroup{V: 4}
	r.run("move-tw crank")
	if gw.hover.Part != crank {
		t.Fatalf("hovering the crank's row hovers part %v", gw.hover.Part)
	}
	if n, others := lit(crank); n == 0 || others != 0 {
		t.Errorf("the crank hovered lights %d triangles, %d of other parts", n, others)
	}

	r.run("click-tw coupler")
	coupler := core.HGroup{V: 5}
	r.run("move-tw g005-coupler")
	if gw.hover.Part != coupler {
		t.Fatalf("hovering the coupler's name on its screen hovers part %v", gw.hover.Part)
	}
	if n, others := lit(coupler); n == 0 || others != 0 {
		t.Errorf("the coupler hovered lights %d triangles, %d of other parts", n, others)
	}

	r.run("twmove 1 1")
	if gw.hover.Part.V != 0 {
		t.Errorf("off the name, part %v is still hovered", gw.hover.Part)
	}
	if n, _ := lit(coupler); n != 0 {
		t.Errorf("off the name, %d triangles are lit", n)
	}
	if r.ss.SK.Undo.Cnt != undo {
		t.Errorf("hovering made %d steps of undo", r.ss.SK.Undo.Cnt-undo)
	}
}

// TestHoverGroupLightsItUp hovers a group's name in the list of groups
// and on its screen: its own lines are drawn hovered, and a group after
// the active one, whose lines are out of the model, lights nothing.
func TestHoverGroupLightsItUp(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	doc := api.NewDoc(r.ss.ScriptHost())
	doc.Active().SetName("base")
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(20, 10, 0))
	doc.Sketch.Point(api.V(30, 0, 0))
	first := doc.Active()
	box := doc.Features.Extrude(5, "box")
	doc.Features.SketchIn(doc.Workplane("XY"), "later")
	doc.Sketch.Line(api.V(0, 40, 0), api.V(9, 40, 0))
	later := doc.Active()
	doc.Activate(box)
	r.settle()
	gw := r.ss.GW

	lit := func() (curves, points int) {
		var b strings.Builder
		canvas := newRecordingCanvas(&b)
		canvas.camera = gw.Camera()
		gw.drawSelection(&gw.hover, true, canvas)
		for l := range strings.Lines(b.String()) {
			switch word, _, _ := strings.Cut(l, " "); word {
			case "point":
				points++
			default:
				curves++
			}
		}
		return curves, points
	}
	undo := r.ss.SK.Undo.Cnt
	r.run("click-tw home")
	for _, tc := range []struct {
		row    string
		group  api.Group
		points int
		none   bool
	}{{row: "base", group: first, points: 1}, {row: "box", group: box}, {row: "later", group: later, none: true}} {
		r.run("move-tw " + tc.group.String())
		if gw.hover.Group != tc.group.H {
			t.Fatalf("hovering %s's row hovers group %v", tc.row, gw.hover.Group)
		}
		curves, points := lit()
		if points != tc.points || tc.none != (curves == 0) {
			t.Errorf("%s hovered lights %d lines and %d points, want %d points", tc.row, curves, points, tc.points)
		}
		if !gw.hover.IsEmpty() {
			t.Errorf("%s hovered counts as an item to click", tc.row)
		}
	}
	r.run("twmove 1 1")
	if curves, points := lit(); curves+points != 0 || gw.hover.Group.V != 0 {
		t.Errorf("off the name, %d lines and %d points are lit", curves, points)
	}
	if r.ss.SK.Undo.Cnt != undo {
		t.Error("hovering made a step of undo")
	}
}
