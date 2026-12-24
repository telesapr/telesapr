package ui

import (
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// tracedPoint is a point Analyze > Trace Point follows, and where it has
// been: a place for each regeneration since, so that the paths of the
// points traced together go in step.
type tracedPoint struct {
	Point core.HEntity
	Path  srf.SContour
}

// analyzeTracePoints traces the selected points from here on, in place of
// those traced before.
func (ss *Application) analyzeTracePoints() {
	gw := ss.GW
	gs := &gw.gs
	if gs.points == 0 || gs.points != gs.n {
		ss.Error("Bad selection for trace; select the points to trace, one or more.")
		return
	}
	gw.traced = nil
	for _, h := range gs.point[:gs.points] {
		gw.traced = append(gw.traced, tracedPoint{Point: h})
	}
	gw.ClearSelection()
}

// addToTraces adds where the traced points are now to their paths. A
// point that is no longer there is traced no more.
func (gw *graphicsWindow) addToTraces(sk *sketch.Sketch) {
	gw.traced = slices.DeleteFunc(gw.traced, func(t tracedPoint) bool { return sk.Entity(t.Point) == nil })
	for i := range gw.traced {
		t := &gw.traced[i]
		t.Path.AddPoint(sk.MustEntity(t.Point).PointGetNum(sk))
	}
}

// tracesCSV is the traced points' paths as a table: a row for each place,
// three columns for each point, headed by its name.
func (gw *graphicsWindow) tracesCSV(sk *sketch.Sketch, scale float64) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	var head []string
	rows := 0
	for _, t := range gw.traced {
		name := gw.tracedName(sk, t.Point)
		head = append(head, name+" x", name+" y", name+" z")
		rows = max(rows, len(t.Path.Points))
	}
	if err := w.Write(head); err != nil {
		return "", err
	}
	for i := range rows {
		var row []string
		for _, t := range gw.traced {
			p := t.Path.Points[i].P
			for _, v := range [...]float64{p.X, p.Y, p.Z} {
				row = append(row, fmt.Sprintf("%.10f", v/scale))
			}
		}
		if err := w.Write(row); err != nil {
			return "", err
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

// tracedName names a traced point apart from the others: the points of one
// line have its name, and are numbered as the line has them, and copies of
// one point, which share all of that, get their handles too.
func (gw *graphicsWindow) tracedName(sk *sketch.Sketch, h core.HEntity) string {
	name := func(h core.HEntity) string {
		n := sk.EntityName(h)
		if i := h.V & 0xffff; h.IsFromRequest() && i > 0 {
			n = fmt.Sprintf("%s point %d", n, i)
		}
		return n
	}
	n := name(h)
	for _, t := range gw.traced {
		if t.Point != h && name(t.Point) == n {
			return fmt.Sprintf("%s (%x)", n, h.V)
		}
	}
	return n
}

// analyzeStopTracing asks for a file for the traced paths and forgets
// them; a file that can't be written leaves them, to be saved elsewhere.
func (ss *Application) analyzeStopTracing() {
	settings := ss.Settings
	gw := ss.GW
	if len(gw.traced) == 0 {
		return
	}
	dialog := ss.Platform.CreateSaveFileDialog(gw.window)
	dialog.AddFilters(platform.CsvFileFilters)
	dialog.ThawChoices(settings, "Trace")
	dialog.SetFilename(ss.SaveFile)
	if dialog.RunModal() {
		dialog.FreezeChoices(settings, "Trace")
		text, err := gw.tracesCSV(ss.SK, ss.ExportScale)
		if err == nil {
			err = os.WriteFile(dialog.Filename(), []byte(text), 0o644)
		}
		if err != nil {
			ss.Error("Couldn't write to '%s'. %s.", dialog.Filename(), capitalize(err.Error()))
			return
		}
	}
	gw.traced = nil
	gw.Invalidate(false)
}
