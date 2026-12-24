package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestExportSelectionPaths writes a selected line and circle through File
// > Export > 2d Selection and through File.ExportSelection: the same
// file, without the lines beside them. Edges of the solid are written as
// their exact curves, and as pieces where those are asked for. A point
// alone is refused before a file is made, and nothing selected greys the
// entry.
func TestExportSelectionPaths(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	doc := api.NewDoc(ss.ScriptHost())
	doc.Sketch.InWorkplane(doc.Workplane("XY"))
	rect := doc.Sketch.Rect(api.V(0, 0, 0), api.V(40, 40, 0))
	circle := doc.Sketch.Circle(api.V(20, 20, 0), 8)
	plate := doc.Features.Extrude(10, "")
	dir := t.TempDir()
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if why := ss.GW.commandUnavailable(cmdExportSelection); why != "nothing is selected" {
		t.Errorf("with nothing selected the entry says %q", why)
	}
	doc.Edit.Select(rect[0], circle)
	p.FilePaths = append(p.FilePaths, filepath.Join(dir, "window.svg"))
	ss.MenuFile(cmdExportSelection)
	ss.ScriptHost().leaveExportMode()
	doc.Edit.Select(rect[0], circle)
	if err := doc.File.ExportSelection(filepath.Join(dir, "script.svg")); err != nil {
		t.Fatal(err)
	}
	a := read("window.svg")
	if a != read("script.svg") {
		t.Errorf("the window and the script wrote different files:\n%s", a)
	}
	if n := strings.Count(a, "<path"); n != 2 || !strings.Contains(a, "A8.000,8.000") || strings.Contains(a, "<polygon") {
		t.Errorf("%d paths, want the line and the circle, and nothing shaded:\n%s", n, a)
	}

	doc.Edit.SelectEdges(plate.Solid().FaceAt(api.V(1, 1, 10)).Edges()...)
	if err := doc.File.ExportSelection(filepath.Join(dir, "edges.svg")); err != nil {
		t.Fatal(err)
	}
	if e := read("edges.svg"); !strings.Contains(e, "A8.000,8.000") || strings.Count(e, "L") < 4 {
		t.Errorf("the top face's outline and bore aren't exact:\n%s", e)
	}
	o := doc.File.ExportOptions()
	o.PwlCurves = true
	if err := doc.File.SetExportOptions(o); err != nil {
		t.Fatal(err)
	}
	if err := doc.File.ExportSelection(filepath.Join(dir, "pieces.svg")); err != nil {
		t.Fatal(err)
	}
	if e := read("pieces.svg"); strings.Contains(e, "A8.000,8.000") {
		t.Error("asked for pieces, the bore is an arc")
	}

	doc.Edit.Select(rect[0].Start())
	err := doc.File.ExportSelection(filepath.Join(dir, "point.svg"))
	if err == nil || !strings.Contains(err.Error(), "select lines") {
		t.Errorf("a point alone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "point.svg")); err == nil {
		t.Error("a refused export left a file")
	}
}
