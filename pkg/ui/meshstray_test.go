package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// Check Solid and the mesh export tell of a mesh that lies off its faces,
// as two of them touch, and not as of an error. The solid is that of
// strayHelix in pkg/check, whose mesh crosses nothing on amd64 or arm64.
func TestMeshOffFacesTold(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Edit.SetChordTolerance(0.04)
	doc.Features.Sketch3D("")
	axis := doc.Sketch.Line(api.V(0, 0, 0), api.V(0, 10, 0))
	axis.SetConstruction(true)
	doc.Features.SketchAt(doc.Sketch.Point(api.V(5, 0, 0)), api.V(0, 0, 1), api.V(0, 1, 0), "")
	doc.Sketch.Rect(api.V(5, 0, 0), api.V(5, 6, 8))
	r := doc.Features.Helix(axis, 90, 24, "").Analyze().Check()

	var said []string
	ss.messageSink = func(text string, isError bool) {
		if isError {
			t.Errorf("an error: %q", text)
		}
		said = append(said, text)
	}
	ss.CheckSolid()
	if len(said) != 1 || !strings.HasPrefix(said[0], "The solid is sound.") || !strings.Contains(said[0], "off a curved face") {
		t.Errorf("Check Solid says %q", said)
	}
	said = nil
	ss.ExportChordTol, ss.ExportMaxSegments = r.Stray.Tol, 20
	if err := ss.ExportMeshTo(filepath.Join(t.TempDir(), "out.stl")); err != nil {
		t.Fatal(err)
	}
	if len(said) != 1 || !strings.Contains(said[0], "off a curved face") {
		t.Errorf("the export says %q", said)
	}
}
