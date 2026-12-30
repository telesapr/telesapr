package ui

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/platform/headless"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/srf"
)

// chamferedBlock is a 40 x 30 x 10 block with 3 mm off its upper front
// edge and 2 mm off its upper back one, the chamfers' faces, and a sketch
// in the XY plane after it with a point in it.
func chamferedBlock(t *testing.T) (ss *Application, p *headless.Platform, doc *api.Doc, front, back Selection, at api.Entity) {
	t.Helper()
	ss, p = newTestApp(t)
	p.DialogResponses = slices.Repeat([]platform.Response{platform.ResponseOK}, 20)
	doc = api.NewDoc(ss.ScriptHost())
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	doc.Sketch.Rect(api.V(0, 0, 0), api.V(40, 30, 0))
	block := doc.Features.Extrude(10, "")
	c := doc.Features.ChamferSolid([]api.SolidEdge{block.Solid().EdgeAt(api.V(20, 0, 10))}, 3, "")
	doc.Features.ChamferSolid([]api.SolidEdge{c.Solid().EdgeAt(api.V(20, 30, 10))}, 2, "")
	s := doc.Active().Solid()
	front = Selection{Face: srf.FaceID(s.FaceAt(api.V(20, 1.5, 8.5)).ID())}
	back = Selection{Face: srf.FaceID(s.FaceAt(api.V(20, 29, 9)).ID())}
	doc.Features.SketchIn(doc.Workplane("XY"), "")
	at = doc.Sketch.Point(api.V(5, -5, 0))
	if ss.GW.ActiveWorkplane().V == 0 {
		t.Fatal("no workplane is active")
	}
	return ss, p, doc, front, back, at
}

// The constraints that take a face of an extrusion take a chamfer's, which
// no entity makes, by a workplane in it put before the active group: all
// in one step of undo, and only one workplane for a face.
func TestConstrainToSolidFaces(t *testing.T) {
	t.Parallel()
	ss, p, doc, front, back, at := chamferedBlock(t)
	n := len(doc.Groups())
	var top core.HEntity
	for _, f := range doc.Groups()[2].Faces() {
		if f.FaceNormal().Z > 0.99 {
			top = f.H
		}
	}
	for _, tc := range []struct {
		what   string
		cmd    Command
		faces  []Selection
		point  bool
		types  []core.ConstraintType
		planes int
	}{
		{"distance", cmdDistanceDia, []Selection{front}, true, []core.ConstraintType{core.ConstraintPtPlaneDistance}, 1},
		{"reference", cmdRefDistance, []Selection{front}, true, []core.ConstraintType{core.ConstraintPtPlaneDistance}, 1},
		{"minimum", cmdMinDistance, []Selection{front}, true, []core.ConstraintType{core.ConstraintPtPlaneDistance}, 1},
		{"on a face", cmdOnEntity, []Selection{front}, true, []core.ConstraintType{core.ConstraintPtInPlane}, 1},
		{"on two faces", cmdOnEntity, []Selection{front, back}, true,
			[]core.ConstraintType{core.ConstraintPtInPlane, core.ConstraintPtInPlane}, 2},
		{"on two faces, one an extrusion's", cmdOnEntity, []Selection{front, {Entity: top}}, true,
			[]core.ConstraintType{core.ConstraintPtOnFace, core.ConstraintPtInPlane}, 1},
		{"parallel", cmdParallel, []Selection{front, {Entity: top}}, false, []core.ConstraintType{core.ConstraintParallel}, 1},
		{"perpendicular", cmdPerpendicular, []Selection{front, back}, false, []core.ConstraintType{core.ConstraintPerpendicular}, 2},
	} {
		before, was := tlsprOf(t, ss), len(ss.SK.Constraints)
		active := ss.SK.Active
		ss.GW.ClearSelection()
		for i := range tc.faces {
			ss.GW.MakeSelected(&tc.faces[i])
		}
		if tc.point {
			ss.GW.MakeSelectedEntity(at.H)
		}
		said := len(p.DialogsShown)
		ss.MenuConstrain(tc.cmd)
		if len(p.DialogsShown) != said {
			d := p.DialogsShown[said]
			t.Errorf("%s: %s", tc.what, d.Message+d.Description)
			continue
		}
		var types []core.ConstraintType
		for _, c := range ss.SK.Constraints[was:] {
			types = append(types, c.Type)
		}
		if !slices.Equal(types, tc.types) {
			t.Errorf("%s: constraints %v, want %v", tc.what, types, tc.types)
		}
		if got := len(doc.Groups()) - n; got != tc.planes || ss.SK.Active != active {
			t.Errorf("%s: %d groups made, active %v, want %d and %v", tc.what, got, ss.SK.Active, tc.planes, active)
		}
		after := tlsprOf(t, ss)
		ss.UndoUndo()
		if got := tlsprOf(t, ss); got != before {
			t.Errorf("%s: one undo doesn't take it all back", tc.what)
		}
		ss.UndoRedo()
		if got := tlsprOf(t, ss); got != after {
			t.Errorf("%s: redo doesn't bring it back", tc.what)
		}
		ss.UndoUndo()
	}
}

// tlsprOf is the file the model saves.
func tlsprOf(t *testing.T, ss *Application) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "m.tlspr")
	if err := api.NewDoc(ss.ScriptHost()).File.Save(file); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The section view and a section's export are cut parallel to a chamfer's
// face, also with a workplane active, and with the offset and the side
// changed on the screen it stays that face's.
func TestSectionAtSolidFace(t *testing.T) {
	t.Parallel()
	ss, _, doc, front, _, _ := chamferedBlock(t)
	ss.GW.ClearSelection()
	ss.GW.MakeSelected(&front)
	file := filepath.Join(t.TempDir(), "s.svg")
	if err := ss.ExportSectionTo(file); err != nil {
		t.Errorf("export of a section: %v", err)
	}
	ss.GW.ClearSelection()
	ss.GW.MakeSelected(&front)
	ss.GW.MenuSectionView()
	if ss.SK.Section == nil || ss.SK.Section.Face != front.Face {
		t.Fatalf("the section is %+v, want one at the chamfer's face", ss.SK.Section)
	}
	ss.TW.edit.meaning = editSectionOffset
	ss.TW.EditControlDoneForSection("-2")
	ss.TW.ScreenChangeSectionFlip(0, 0)
	s := doc.View.Section()
	if s.Face.ID() != uint32(front.Face) || s.Offset != "-2" || !s.Flip || s.Err != "" {
		t.Errorf("after changes on the screen: %+v", s)
	}
	if r := math.Sqrt2 / 2; math.Abs(s.Normal.Y-r) > 1e-6 || math.Abs(s.Normal.Z+r) > 1e-6 || s.Area == 0 {
		t.Errorf("the section's normal is %v and its area %v", s.Normal, s.Area)
	}
}

// Where such a face can't be taken, nothing is changed and the message
// says why, or what to select in its place.
func TestSolidFaceRefused(t *testing.T) {
	t.Parallel()
	ss, p, doc, front, _, at := chamferedBlock(t)
	line := doc.Sketch.Line(api.V(1, 1, 0), api.V(9, 2, 0))
	doc.Activate(doc.Groups()[4])
	fillet := doc.Features.FilletSolid([]api.SolidEdge{doc.Active().Solid().EdgeAt(api.V(0, 15, 0))}, 2, "")
	round := Selection{Face: srf.FaceID(fillet.Solid().FaceAt(api.V(2-math.Sqrt2, 15, 2-math.Sqrt2)).ID())}
	groups := doc.Groups()
	doc.Activate(groups[len(groups)-1])
	said := func(what, want string, run func(), sel ...Selection) {
		t.Helper()
		before := tlsprOf(t, ss)
		ss.GW.ClearSelection()
		for i := range sel {
			ss.GW.MakeSelected(&sel[i])
		}
		n := len(p.DialogsShown)
		run()
		if len(p.DialogsShown) == n {
			t.Errorf("%s: no message", what)
			return
		}
		d := p.DialogsShown[len(p.DialogsShown)-1]
		if m := d.Message + d.Description; !strings.Contains(m, want) {
			t.Errorf("%s: %s", what, m)
		}
		if tlsprOf(t, ss) != before || ss.SK.Section != nil {
			t.Errorf("%s: refused, it changed the model or the view", what)
		}
	}
	point := Selection{Entity: at.H}
	said("a line and a face", "choose Sketch On Face with it", func() { ss.MenuConstrain(cmdParallel) }, front, Selection{Entity: line.H})
	said("an angle", "choose Sketch On Face with it", func() { ss.MenuConstrain(cmdAngle) }, front, Selection{Entity: line.H})
	said("a round face", "is not flat", func() { ss.MenuConstrain(cmdDistanceDia) }, round, point)
	said("a section at a round face", "is not flat", ss.GW.MenuSectionView, round)
	said("nothing for a constraint", "two faces", func() { ss.MenuConstrain(cmdPerpendicular) })
	if d := p.DialogsShown[len(p.DialogsShown)-1]; strings.Contains(d.Message+d.Description, "Sketch On Face") {
		t.Errorf("no face selected: %s", d.Message+d.Description)
	}
}
