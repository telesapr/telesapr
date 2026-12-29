package ui

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A chamfer's face is no entity's: the section view, a section's export
// and the constraints can't take it, and say what to select in its place,
// also with a workplane active, where the first two cut in that as if
// nothing were selected. What they say to do works.
func TestSolidFaceNote(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	p.DialogResponses = slices.Repeat([]platform.Response{platform.ResponseOK}, 6)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
	block := doc.Features.Extrude(10, "")
	doc.Features.ChamferSolid([]api.SolidEdge{block.Solid().EdgeAt(api.V(20, 0, 10))}, 3, "")
	slope := doc.Active().Solid().FaceAt(api.V(20, 1.5, 8.5))
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	at := doc.Sketch.Point(api.V(5, 5, 0))
	if ss.GW.ActiveWorkplane().V == 0 {
		t.Fatal("no workplane is active")
	}
	face := Selection{Face: srf.FaceID(slope.ID())}
	said := func(what string, run func()) {
		t.Helper()
		n := len(p.DialogsShown)
		run()
		if len(p.DialogsShown) == n {
			t.Errorf("%s: no message", what)
			return
		}
		d := p.DialogsShown[len(p.DialogsShown)-1]
		if m := d.Message + d.Description; !strings.Contains(m, "choose Sketch On Face with it") {
			t.Errorf("%s: %s", what, m)
		}
	}

	ss.GW.ClearSelection()
	ss.GW.MakeSelected(&face)
	said("section view", ss.GW.MenuSectionView)
	if ss.SK.Section != nil {
		t.Error("the section view cut in the active workplane, with a face selected")
	}
	for _, cmd := range []Command{cmdOnEntity, cmdDistanceDia, cmdParallel, cmdPerpendicular} {
		ss.GW.ClearSelection()
		ss.GW.MakeSelected(&face)
		ss.GW.MakeSelectedEntity(at.H)
		said("a constraint", func() { ss.MenuConstrain(cmd) })
	}
	ss.GW.ClearSelection()
	ss.GW.MakeSelected(&face)
	if err := ss.ExportSectionTo(filepath.Join(t.TempDir(), "s.svg")); err == nil || !strings.Contains(err.Error(), "Sketch On Face") {
		t.Errorf("export of a section: %v", err)
	}

	// Without the face, the message is as it was.
	ss.GW.ClearSelection()
	ss.MenuConstrain(cmdPerpendicular)
	if d := p.DialogsShown[len(p.DialogsShown)-1]; strings.Contains(d.Message+d.Description, "Sketch On Face") {
		t.Errorf("no face selected: %s", d.Message+d.Description)
	}

	// The workplane of a sketch on the face does for it.
	on := doc.Features.SketchOnFace(doc.Active().Solid().FaceAt(api.V(20, 1.5, 8.5)), "")
	ss.GW.ClearSelection()
	ss.GW.MakeSelectedEntity(on.Workplane().H)
	ss.GW.MenuSectionView()
	if ss.SK.Section == nil {
		t.Fatal("no section in the workplane on the face")
	}
	if n := doc.View.Section().Normal; math.Abs(math.Abs(n.Z)-math.Sqrt2/2) > 1e-6 || math.Abs(math.Abs(n.Y)-math.Sqrt2/2) > 1e-6 {
		t.Errorf("the section's normal is %v, want the chamfer's", n)
	}
}
