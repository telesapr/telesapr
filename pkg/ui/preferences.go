package ui

import (
	"cmp"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
)

// The preferences are a table of rows in sections, folded until opened,
// and a word typed at the top shows the rows that have it, of every
// section. A new setting is a row in the section it belongs to.

// prefSection is a section of the preferences, as an index into
// prefTitles.
type prefSection uint32

const (
	prefDrawing prefSection = iota
	prefMouse
	prefDisplay
	prefExport
	prefGCode
	prefPrograms
	prefFiles
	numPrefSections
)

var prefTitles = [numPrefSections]string{
	prefDrawing:  "drawing and dimensions",
	prefMouse:    "mouse and view",
	prefDisplay:  "colours and display",
	prefExport:   "export",
	prefGCode:    "g-code",
	prefPrograms: "scripts and AI programs",
	prefFiles:    "files",
}

// prefRow is one setting: the words it is found by, which are those it
// shows, and what prints it.
type prefRow struct {
	section prefSection
	words   string
	show    func()
}

// tick is the row of a setting that is on or off.
func (tw *textWindow) tick(section prefSection, label string, on bool, toggle func(int, uint32)) prefRow {
	return prefRow{section, label, func() {
		tw.Printf(false, "  %Fd%f%Ll%s  %s%E", lf(toggle), checkMark(on), label)
	}}
}

// value is the row of a setting with a value to change: its title, the
// value, and what follows the link.
func (tw *textWindow) value(section prefSection, title, val, after string, change func(int, uint32)) prefRow {
	return prefRow{section, title, func() {
		tw.Printf(false, "%Ft %s%E", title)
		tw.Printf(false, "%Ba   %{%s%}%Ll%f%D%;%s", val, lf(change), 0, after)
	}}
}

// preferences are the rows, in the order they are shown.
func (tw *textWindow) preferences() []prefRow {
	return slices.Concat(tw.drawingPrefs(), tw.mousePrefs(), tw.displayPrefs(),
		tw.exportPrefs(), tw.gcodePrefs(), tw.programPrefs(), tw.filePrefs())
}

func (tw *textWindow) drawingPrefs() []prefRow {
	ss := tw.ss
	return []prefRow{
		tw.value(prefDrawing, "snap grid spacing", ss.MmToString(ss.GridSpacing, false), "", tw.ScreenChangeGridSpacing),
		{prefDrawing, "digits after decimal point to show, distances and angles", func() {
			tw.Printf(false, "%Ft digits after decimal point to show%E")
			tw.Printf(false, "%Ba%Ft   distances: %Fd%{%d%}%Ll%f%D%; (e.g. '%s')",
				ss.UnitDigitsAfterDecimal(), lf(tw.ScreenChangeDigitsAfterDecimal), 0,
				ss.MmToString(ss.StringToMm("1.23456789"), false))
			tw.Printf(false, "%Bd%Ft   angles:    %Fd%{%d%}%Ll%f%D%; (e.g. '%s')",
				ss.AfterDecimalDegree, lf(tw.ScreenChangeDigitsAfterDecimalDegree), 0,
				ss.DegreeToString(1.23456789))
		}},
		tw.tick(prefDrawing, "use SI prefixes for distances", ss.UseSIPrefixes, tw.ScreenChangeUseSIPrefixes),
		tw.tick(prefDrawing, "keep the drawing tool after a shape, until Esc", ss.KeepDrawingTool, tw.ScreenChangeKeepDrawingTool),
		tw.tick(prefDrawing, "enable automatic line constraints", ss.AutomaticLineConstraints, tw.ScreenChangeAutomaticLineConstraints),
		tw.tick(prefDrawing, "edit newly added dimensions", ss.ImmediatelyEditDimension, tw.ScreenChangeImmediatelyEditDimension),
		tw.tick(prefDrawing, "arc default is diameter", ss.ArcDimDefaultDiameter, tw.ScreenChangeArcDimDefault),
		tw.tick(prefDrawing, "check sketch for closed contour", ss.CheckClosedContour, tw.ScreenChangeCheckClosedContour),
		tw.tick(prefDrawing, "show areas of closed contours", ss.ShowContourAreas, tw.ScreenChangeShowContourAreas),
		tw.tick(prefDrawing, "say how to begin on an empty drawing", !ss.HideStartHint, tw.ScreenChangeStartHint),
		tw.value(prefDrawing, "redundant constraint timeout (in ms)", strconv.Itoa(ss.TimeoutRedundantConstr), "",
			tw.ScreenChangeFindConstraintTimeout),
	}
}

func (tw *textWindow) mousePrefs() []prefRow {
	ss := tw.ss
	return []prefRow{
		tw.tick(prefMouse, "use camera mouse navigation", ss.CameraNav, tw.ScreenChangeCameraNav),
		tw.tick(prefMouse, "use turntable mouse navigation", ss.TurntableNav, tw.ScreenChangeTurntableNav),
		tw.tick(prefMouse, "turntable navigation keeps Y upright, not Z", ss.TurntableY, tw.ScreenChangeTurntableY),
		tw.tick(prefMouse, "the wheel zooms about the middle of the window", ss.ZoomAboutMiddle, tw.ScreenChangeZoomAboutMiddle),
		tw.tick(prefMouse, "show an arrow to drag at a group's depth, angle or size", !ss.HideHandles, tw.ScreenChangeHandles),
		tw.tick(prefMouse, "while dragging, make solids off the thread (they lag)", ss.DragSolidsLate, tw.ScreenChangeDragSolidsLate),
		tw.value(prefMouse, "animation speed (in ms; 0 to disable)", strconv.Itoa(ss.AnimationSpeed), "", tw.ScreenChangeAnimationSpeed),
	}
}

func (tw *textWindow) displayPrefs() []prefRow {
	ss := tw.ss
	rows := []prefRow{
		{prefDisplay, "theme: dark, light or as the desktop", func() {
			tw.Printf(false, "%Ft theme%E")
			for i, c := range themeChoices {
				tw.Printf(false, "%Bp   %Fd%D%f%Ll%s %s%E", parity(i), i, lf(tw.ScreenChangeTheme),
					radioMark(ss.Theme == c.theme), c.label)
			}
		}},
		{prefDisplay, "user color (r, g, b)", func() {
			tw.Printf(false, "%Ft user color (r, g, b)")
			for i := range modelColors {
				c := &ss.ModelColor[i]
				tw.Printf(false, "%Bp   #%d:  %Bz  %Bp  %{%@, %@, %@%}%f%D%Ll%;",
					parity(i), i, c, parity(i),
					float64(c.RedF()), float64(c.GreenF()), float64(c.BlueF()),
					lf(tw.ScreenChangeColor), i)
			}
		}},
		tw.tick(prefDisplay, "colour entities by constraint state", ss.ColorByFreedom, tw.ScreenChangeColorByFreedom),
		tw.tick(prefDisplay, "shade solids by their appearance", ss.Shaded, tw.ScreenChangeShaded),
		tw.tick(prefDisplay, "draw triangle back faces in red", ss.DrawBackFaces, tw.ScreenChangeBackFaces),
		tw.value(prefDisplay, "chord tolerance (in percents)", fmt.Sprintf("%.2f %%", ss.ChordTol),
			fmt.Sprintf("; %.2f mm, %d triangles", ss.ChordTolMm(), len(ss.SK.Group(ss.GW.activeGroupH()).DisplayMesh.Triangles)),
			tw.ScreenChangeChordTolerance),
		tw.value(prefDisplay, "max piecewise linear segments", strconv.Itoa(ss.MaxSegments), "", tw.ScreenChangeMaxSegments),
		tw.value(prefDisplay, "size of all labels (in % of their style's)", strconv.Itoa(ss.LabelScale), "", tw.ScreenChangeLabelScale),
		tw.tick(prefDisplay, "draw with OpenGL", ss.UseGL(), tw.ScreenChangeUseOpenGL),
	}
	if tw.canvas != nil {
		rows = append(rows, prefRow{prefDisplay, "gl vendor renderer version opengl", func() {
			vendor, renderer, version := tw.canvas.Ident()
			tw.Printf(false, " %Ftgl vendor   %E%s", vendor)
			tw.Printf(false, " %Ft   renderer %E%s", renderer)
			tw.Printf(false, " %Ft   version  %E%s", version)
		}})
	}
	return rows
}

func (tw *textWindow) exportPrefs() []prefRow {
	ss := tw.ss
	rows := []prefRow{
		tw.value(prefExport, "export chord tolerance (in mm)", fmt.Sprintf("%.2f", ss.ExportChordTol), "", tw.ScreenChangeExportChordTolerance),
		tw.value(prefExport, "export max piecewise linear segments", strconv.Itoa(ss.ExportMaxSegments), "", tw.ScreenChangeExportMaxSegments),
		{prefExport, "export scale factor (1:1=mm, 1:25.4=inch)", func() {
			tw.Printf(false, "%Ft export scale factor (1:1=mm, 1:25.4=inch)")
			tw.Printf(false, "%Ba   %{1:%#%}%Ll%f%D%;", ss.ExportScale, lf(tw.ScreenChangeExportScale), 0)
		}},
		tw.value(prefExport, "cutter radius offset (0=no offset)", ss.MmToString(ss.ExportOffset, false), "", tw.ScreenChangeExportOffset),
		tw.tick(prefExport, "export shaded 2d triangles", ss.ExportShadedTriangles, tw.ScreenChangeShadedTriangles),
	}
	if math.Abs(ss.ExportOffset) > core.LengthEps {
		rows = append(rows, prefRow{prefExport, "export curves as piecewise linear", func() {
			tw.Printf(false, "  %Fd%s  curves as piecewise linear%E (since cutter radius is not zero)", checkTrue)
		}})
	} else {
		rows = append(rows, tw.tick(prefExport, "export curves as piecewise linear", ss.ExportPwlCurves, tw.ScreenChangePwlCurves))
	}
	return append(rows,
		tw.tick(prefExport, "fix white exported lines", ss.FixExportColors, tw.ScreenChangeFixExportColors),
		tw.tick(prefExport, "export background color", ss.ExportBackgroundColor, tw.ScreenChangeExportBackgroundColor),
		prefRow{prefExport, "export canvas size, fixed or auto margins, width and height", tw.showCanvasPrefs},
	)
}

// showCanvasPrefs shows the size of the page an export draws on.
func (tw *textWindow) showCanvasPrefs() {
	ss := tw.ss
	tw.Printf(false, "%Ft export canvas size:  "+
		"%f%Fd%Lf%s fixed%E  "+
		"%f%Fd%Lt%s auto%E",
		lf(tw.ScreenChangeCanvasSizeAuto), radioMark(!ss.ExportCanvasSizeAuto),
		lf(tw.ScreenChangeCanvasSizeAuto), radioMark(ss.ExportCanvasSizeAuto))

	what := "by absolute dimensions and offsets"
	sizes := []struct {
		label string
		mm    float64
		v     int
	}{
		{"width:   ", ss.ExportCanvas.Width, 10},
		{"height:  ", ss.ExportCanvas.Height, 11},
		{"offset x:", ss.ExportCanvas.Dx, 12},
		{"offset y:", ss.ExportCanvas.Dy, 13},
	}
	if ss.ExportCanvasSizeAuto {
		what = "by margins around exported geometry"
		m := &ss.ExportMargin
		for i, mm := range []float64{m.Left, m.Right, m.Bottom, m.Top} {
			sizes[i].label, sizes[i].mm, sizes[i].v = []string{"left:  ", "right: ", "bottom:", "top:   "}[i], mm, i
		}
	}
	tw.Printf(false, "%Ft (%s)", what)
	for i, z := range sizes {
		tw.Printf(false, "%Bp%Ft   %s %Fd%{%s%}%Ll%f%D%;", parity(i), z.label,
			ss.MmToString(z.mm, false), lf(tw.ScreenChangeCanvasSize), z.v)
	}
}

func (tw *textWindow) gcodePrefs() []prefRow {
	ss := tw.ss
	return []prefRow{{prefGCode, "exported g code parameters depth passes feed plunge", func() {
		tw.Printf(false, "%Ft exported g code parameters")
		tw.Printf(false, "%Ba%Ft   depth:     %Fd%{%s%}%Ld%f%;",
			ss.MmToString(ss.GCode.Depth, false), lf(tw.ScreenChangeGCodeParameter))
		tw.Printf(false, "%Bd%Ft   passes:    %Fd%{%d%}%Ls%f%;",
			ss.GCode.Passes, lf(tw.ScreenChangeGCodeParameter))
		tw.Printf(false, "%Ba%Ft   feed:      %Fd%{%s%}%LF%f%;",
			ss.MmToString(ss.GCode.Feed, false), lf(tw.ScreenChangeGCodeParameter))
		tw.Printf(false, "%Bd%Ft   plunge fd: %Fd%{%s%}%LP%f%;",
			ss.MmToString(ss.GCode.PlungeFeed, false), lf(tw.ScreenChangeGCodeParameter))
	}}}
}

func (tw *textWindow) programPrefs() []prefRow {
	ss := tw.ss
	folders := strings.Join(ss.AgentFolders, string(filepath.ListSeparator))
	guarded := "keep an AI program's scripts to the drawing's folder and these:"
	return []prefRow{
		tw.tick(prefPrograms, "ask before an AI program's script runs", ss.AgentConfirm, tw.ScreenChangeAgentConfirm),
		{prefPrograms, guarded, func() {
			tw.Printf(false, "  %Fd%f%Ll%s  %s%E", lf(tw.ScreenChangeAgentGuarded), checkMark(ss.AgentGuarded), guarded)
			tw.Printf(false, "%Ba     %{%s%}%Ll%f%;", cmp.Or(folders, "no others"), lf(tw.ScreenChangeAgentFolders))
		}},
		tw.value(prefPrograms, "script library folder",
			cmp.Or(ss.ScriptLibrary, "telesapr/library in the configuration folder"), "", tw.ScreenChangeScriptLibrary),
	}
}

func (tw *textWindow) filePrefs() []prefRow {
	ss := tw.ss
	return []prefRow{
		tw.value(prefFiles, "autosave interval (in minutes)", strconv.Itoa(ss.AutosaveInterval), "", tw.ScreenChangeAutosaveInterval),
		tw.tick(prefFiles, "display the full path in the title bar", ss.ShowFullFilePath, tw.ScreenChangeShowFullFilePath),
	}
}

// ShowConfiguration is the preferences' screen.
func (tw *textWindow) ShowConfiguration() {
	rows := tw.preferences()
	find := strings.ToLower(tw.prefFilter)
	if find == "" {
		tw.Printf(true, "%FtPREFERENCES%E  %Fl%f%Ll[find a setting]%E", lf(tw.ScreenFindPreference))
	} else {
		tw.Printf(true, "%FtPREFERENCES%E  with %{%s%}%f%Ll%; %Fl%f%Ll[show all]%E",
			tw.prefFilter, lf(tw.ScreenFindPreference), lf(tw.ScreenAllPreferences))
		rows = slices.DeleteFunc(rows, func(r prefRow) bool { return !strings.Contains(strings.ToLower(r.words), find) })
		if len(rows) == 0 {
			tw.Printf(true, "   no setting has that in its name")
		}
	}
	for s := range numPrefSections {
		open := tw.prefOpen[s]
		switch {
		case find == "":
			mark := "[+]"
			if open {
				mark = "[−]"
			}
			tw.Printf(true, "%Ft%s%E  %Fl%Ll%D%f"+mark+"%E", prefTitles[s], uint32(s), lf(tw.ScreenTogglePreferences))
		case slices.ContainsFunc(rows, func(r prefRow) bool { return r.section == s }):
			open = true
			tw.Printf(true, "%Ft%s%E", prefTitles[s])
		}
		if !open {
			continue
		}
		for _, r := range rows {
			if r.section == s {
				r.show()
			}
		}
	}
}

// ScreenTogglePreferences opens section v of the preferences, or folds it.
func (tw *textWindow) ScreenTogglePreferences(link int, v uint32) {
	if v < uint32(numPrefSections) {
		tw.prefOpen[v] = !tw.prefOpen[v]
	}
}

// ScreenFindPreference asks for a word of the settings to show.
func (tw *textWindow) ScreenFindPreference(link int, v uint32) {
	tw.ShowEditControl(13, tw.prefFilter)
	tw.edit.meaning = editPreferenceFilter
}

// ScreenAllPreferences shows every section again.
func (tw *textWindow) ScreenAllPreferences(link int, v uint32) { tw.prefFilter = "" }
