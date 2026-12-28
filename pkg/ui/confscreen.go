package ui

// The configuration screen: settings that are not specific to the file
// being edited.

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// toF32 rounds to a single-precision float, as the setting is stored.
func toF32(v float64) float64 { return float64(float32(v)) }

func (tw *textWindow) ScreenChangeColor(link int, v uint32) {
	tw.ShowEditControlWithColorPicker(13, tw.ss.ModelColor[v])

	tw.edit.meaning = editColor
	tw.edit.i = int(v)
}

func (tw *textWindow) ScreenChangeChordTolerance(link int, v uint32) {
	tw.ShowEditControl(3, cFormatG(6, tw.ss.ChordTol))
	tw.edit.meaning = editChordTolerance
	tw.edit.i = 0
}

func (tw *textWindow) ScreenChangeMaxSegments(link int, v uint32) {
	tw.ShowEditControl(3, fmt.Sprintf("%d", tw.ss.MaxSegments))
	tw.edit.meaning = editMaxSegments
	tw.edit.i = 0
}

func (tw *textWindow) ScreenChangeExportChordTolerance(link int, v uint32) {
	tw.ShowEditControl(3, cFormatG(6, tw.ss.ExportChordTol))
	tw.edit.meaning = editChordTolerance
	tw.edit.i = 1
}

func (tw *textWindow) ScreenChangeExportMaxSegments(link int, v uint32) {
	tw.ShowEditControl(3, fmt.Sprintf("%d", tw.ss.ExportMaxSegments))
	tw.edit.meaning = editMaxSegments
	tw.edit.i = 1
}

func (tw *textWindow) ScreenChangeGridSpacing(link int, v uint32) {
	tw.ShowEditControl(3, tw.ss.MmToString(tw.ss.GridSpacing, true))
	tw.edit.meaning = editGridSpacing
}

func (tw *textWindow) ScreenChangeDigitsAfterDecimal(link int, v uint32) {
	tw.ShowEditControl(14, fmt.Sprintf("%d", tw.ss.UnitDigitsAfterDecimal()))
	tw.edit.meaning = editDigitsAfterDecimal
}

func (tw *textWindow) ScreenChangeDigitsAfterDecimalDegree(link int, v uint32) {
	tw.ShowEditControl(14, fmt.Sprintf("%d", tw.ss.AfterDecimalDegree))
	tw.edit.meaning = editDigitsAfterDecimalDegree
}

func (tw *textWindow) ScreenChangeUseSIPrefixes(link int, v uint32) {
	tw.ss.UseSIPrefixes = !tw.ss.UseSIPrefixes
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeExportScale(link int, v uint32) {
	tw.ShowEditControl(5, fmt.Sprintf("%.3f", tw.ss.ExportScale))
	tw.edit.meaning = editExportScale
}

func (tw *textWindow) ScreenChangeExportOffset(link int, v uint32) {
	tw.ShowEditControl(3, tw.ss.MmToString(tw.ss.ExportOffset, true))
	tw.edit.meaning = editExportOffset
}

func (tw *textWindow) ScreenChangeArcDimDefault(link int, v uint32) {
	tw.ss.ArcDimDefaultDiameter = !tw.ss.ArcDimDefaultDiameter
}

func (tw *textWindow) ScreenChangeShowFullFilePath(link int, v uint32) {
	tw.ss.ShowFullFilePath = !tw.ss.ShowFullFilePath
	tw.ss.UpdateWindowTitles()
}

func (tw *textWindow) ScreenChangeFixExportColors(link int, v uint32) {
	tw.ss.FixExportColors = !tw.ss.FixExportColors
}

func (tw *textWindow) ScreenChangeExportBackgroundColor(link int, v uint32) {
	tw.ss.ExportBackgroundColor = !tw.ss.ExportBackgroundColor
}

func (tw *textWindow) ScreenChangeBackFaces(link int, v uint32) {
	tw.ss.DrawBackFaces = !tw.ss.DrawBackFaces
	tw.ss.GW.Invalidate(true)
}

func (tw *textWindow) ScreenChangeTurntableNav(link int, v uint32) {
	ss := tw.ss
	ss.TurntableNav = !ss.TurntableNav
	ss.GW.standUpright()
}

// ScreenChangeTurntableY changes the axis the turntable keeps upright
// between Z and Y.
func (tw *textWindow) ScreenChangeTurntableY(link int, v uint32) {
	tw.ss.TurntableY = !tw.ss.TurntableY
	tw.ss.GW.standUpright()
}

// ScreenChangeZoomAboutMiddle has the wheel zoom about the middle of the
// window or about the pointer.
func (tw *textWindow) ScreenChangeZoomAboutMiddle(link int, v uint32) {
	tw.ss.ZoomAboutMiddle = !tw.ss.ZoomAboutMiddle
}

// ScreenChangeKeepDrawingTool turns keeping the drawing tool after a shape
// on or off.
func (tw *textWindow) ScreenChangeKeepDrawingTool(link int, v uint32) {
	tw.ss.KeepDrawingTool = !tw.ss.KeepDrawingTool
}

// ScreenChangeStartHint shows or hides the lines an empty drawing says how
// to begin with.
func (tw *textWindow) ScreenChangeStartHint(link int, v uint32) {
	tw.ss.HideStartHint = !tw.ss.HideStartHint
	tw.ss.GW.Invalidate(false)
}

// ScreenChangeLabelScale edits the size every label is drawn at.
func (tw *textWindow) ScreenChangeLabelScale(link int, v uint32) {
	tw.ShowEditControl(3, strconv.Itoa(tw.ss.LabelScale))
	tw.edit.meaning = editLabelScale
}

// ScreenChangeUseOpenGL switches between the OpenGL and the software
// renderer (an extension).
func (tw *textWindow) ScreenChangeUseOpenGL(link int, v uint32) {
	tw.ss.SetUseOpenGL(!tw.ss.UseGL())
}

// ScreenChangeDragSolidsLate turns making the solids off the thread
// during a drag, drawn a frame or more behind the pointer, on or off
// (an extension).
func (tw *textWindow) ScreenChangeDragSolidsLate(link int, v uint32) {
	tw.ss.DragSolidsLate = !tw.ss.DragSolidsLate
}

// ScreenChangeAgentConfirm turns asking before each script of a
// program that connected through Script > Allow AI Connections on or
// off (an extension).
func (tw *textWindow) ScreenChangeAgentConfirm(link int, v uint32) {
	tw.ss.AgentConfirm = !tw.ss.AgentConfirm
}

// ScreenChangeAgentGuarded turns keeping an AI program's scripts to
// the document's folder and the folders set on or off (an extension).
func (tw *textWindow) ScreenChangeAgentGuarded(link int, v uint32) {
	tw.ss.SetAgentFiles(!tw.ss.AgentGuarded, tw.ss.AgentFolders)
}

// ScreenChangeAgentFolders edits the folders an AI program's scripts
// may use besides the document's (an extension), separated as the
// system separates a list of paths.
func (tw *textWindow) ScreenChangeAgentFolders(link int, v uint32) {
	tw.ShowEditControl(3, strings.Join(tw.ss.AgentFolders, string(filepath.ListSeparator)))
	tw.edit.meaning = editAgentFolders
}

// ScreenChangeScriptLibrary edits the folder scripts import packages
// of their own from (an extension); emptied, it is the default again.
func (tw *textWindow) ScreenChangeScriptLibrary(link int, v uint32) {
	tw.ShowEditControl(3, tw.ss.ScriptLibrary)
	tw.edit.meaning = editScriptLibrary
}

func (tw *textWindow) ScreenChangeCameraNav(link int, v uint32) {
	tw.ss.CameraNav = !tw.ss.CameraNav
}

func (tw *textWindow) ScreenChangeImmediatelyEditDimension(link int, v uint32) {
	tw.ss.ImmediatelyEditDimension = !tw.ss.ImmediatelyEditDimension
	tw.ss.GW.Invalidate(true)
}

func (tw *textWindow) ScreenChangeShowContourAreas(link int, v uint32) {
	tw.ss.ShowContourAreas = !tw.ss.ShowContourAreas
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeCheckClosedContour(link int, v uint32) {
	tw.ss.CheckClosedContour = !tw.ss.CheckClosedContour
	// The check is made when loops are found, so the solids are
	// generated again for the change to show, as the script's call does.
	tw.ss.GenerateAll(sketch.GenerateAll)
	tw.ss.GW.Invalidate(false)
}

// ScreenChangeColorByFreedom turns the colouring of entities by
// constraint state on or off (an extension).
func (tw *textWindow) ScreenChangeColorByFreedom(link int, v uint32) {
	tw.ss.ColorByFreedom = !tw.ss.ColorByFreedom
	tw.ss.GW.Invalidate(false)
}

// ScreenChangeShaded turns the shading by appearances on or off
// (roadmap 19.1).
func (tw *textWindow) ScreenChangeShaded(link int, v uint32) {
	tw.ss.Shaded = !tw.ss.Shaded
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeAutomaticLineConstraints(link int, v uint32) {
	tw.ss.AutomaticLineConstraints = !tw.ss.AutomaticLineConstraints
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeShadedTriangles(link int, v uint32) {
	tw.ss.ExportShadedTriangles = !tw.ss.ExportShadedTriangles
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangePwlCurves(link int, v uint32) {
	tw.ss.ExportPwlCurves = !tw.ss.ExportPwlCurves
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeCanvasSizeAuto(link int, v uint32) {
	tw.ss.ExportCanvasSizeAuto = link == 't'
	tw.ss.GW.Invalidate(false)
}

func (tw *textWindow) ScreenChangeCanvasSize(link int, v uint32) {
	ss := tw.ss
	var d float64
	switch v {
	case 0:
		d = ss.ExportMargin.Left
	case 1:
		d = ss.ExportMargin.Right
	case 2:
		d = ss.ExportMargin.Bottom
	case 3:
		d = ss.ExportMargin.Top

	case 10:
		d = ss.ExportCanvas.Width
	case 11:
		d = ss.ExportCanvas.Height
	case 12:
		d = ss.ExportCanvas.Dx
	case 13:
		d = ss.ExportCanvas.Dy

	default:
		return
	}
	col := 13
	if v < 10 {
		col = 11
	}
	tw.ShowEditControl(col, ss.MmToString(d, true))
	tw.edit.meaning = editCanvasSize
	tw.edit.i = int(v)
}

func (tw *textWindow) ScreenChangeGCodeParameter(link int, v uint32) {
	ss := tw.ss
	var buf string
	switch link {
	case 'd':
		tw.edit.meaning = editGCodeDepth
		buf += ss.MmToString(ss.GCode.Depth, true)

	case 'h':
		tw.edit.meaning = editGCodeSafeHeight
		buf += ss.MmToString(ss.GCode.SafeHeight, true)

	case 's':
		tw.edit.meaning = editGCodePasses
		buf += strconv.Itoa(ss.GCode.Passes)

	case 'F':
		tw.edit.meaning = editGCodeFeed
		buf += ss.MmToString(ss.GCode.Feed, true)

	case 'P':
		tw.edit.meaning = editGCodePlungeFeed
		buf += ss.MmToString(ss.GCode.PlungeFeed, true)
	}
	tw.ShowEditControl(14, buf)
}

func (tw *textWindow) ScreenChangeAutosaveInterval(link int, v uint32) {
	tw.ShowEditControl(3, strconv.Itoa(tw.ss.AutosaveInterval))
	tw.edit.meaning = editAutosaveInterval
}

func (tw *textWindow) ScreenChangeFindConstraintTimeout(link int, v uint32) {
	tw.ShowEditControl(3, strconv.Itoa(tw.ss.TimeoutRedundantConstr))
	tw.edit.meaning = editFindConstraintTimeout
}

func (tw *textWindow) ScreenChangeAnimationSpeed(link int, v uint32) {
	tw.ShowEditControl(3, strconv.Itoa(tw.ss.AnimationSpeed))
	tw.edit.meaning = editAnimationSpeed
}

// ShowConfiguration is the configuration screen.
func (tw *textWindow) ShowConfiguration() {
	ss := tw.ss
	tw.Printf(true, "%Ft user color (r, g, b)")

	for i := range modelColors {
		bg := byte('a')
		if i&1 != 0 {
			bg = 'd'
		}
		c := &ss.ModelColor[i]
		tw.Printf(false, "%Bp   #%d:  %Bz  %Bp  (%@, %@, %@) %f%D%Ll%Fl[change]%E",
			bg, i, c, bg,
			float64(c.RedF()), float64(c.GreenF()), float64(c.BlueF()),
			lf(tw.ScreenChangeColor), i)
	}

	tw.Printf(false, "")
	tw.Printf(false, "%Ft chord tolerance (in percents)%E")
	tw.Printf(false, "%Ba   %@ %% %Fl%Ll%f%D[change]%E; %@ mm, %d triangles",
		ss.ChordTol, lf(tw.ScreenChangeChordTolerance), 0, ss.ChordTolMm(),
		len(ss.SK.Group(ss.GW.activeGroupH()).DisplayMesh.Triangles))
	tw.Printf(false, "%Ft max piecewise linear segments%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.MaxSegments, lf(tw.ScreenChangeMaxSegments))

	tw.Printf(false, "")
	tw.Printf(false, "%Ft export chord tolerance (in mm)%E")
	tw.Printf(false, "%Ba   %@ %Fl%Ll%f%D[change]%E",
		ss.ExportChordTol, lf(tw.ScreenChangeExportChordTolerance), 0)
	tw.Printf(false, "%Ft export max piecewise linear segments%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.ExportMaxSegments, lf(tw.ScreenChangeExportMaxSegments))

	tw.Printf(false, "%Ft snap grid spacing%E")
	tw.Printf(false, "%Ba   %s %Fl%Ll%f%D[change]%E",
		ss.MmToString(ss.GridSpacing, false), lf(tw.ScreenChangeGridSpacing), 0)

	tw.Printf(false, "")
	tw.Printf(false, "%Ft digits after decimal point to show%E")
	tw.Printf(false, "%Ba%Ft   distances: %Fd%d %Fl%Ll%f%D[change]%E (e.g. '%s')",
		ss.UnitDigitsAfterDecimal(), lf(tw.ScreenChangeDigitsAfterDecimal), 0,
		ss.MmToString(ss.StringToMm("1.23456789"), false))
	tw.Printf(false, "%Bd%Ft   angles:    %Fd%d %Fl%Ll%f%D[change]%E (e.g. '%s')",
		ss.AfterDecimalDegree, lf(tw.ScreenChangeDigitsAfterDecimalDegree), 0,
		ss.DegreeToString(1.23456789))
	tw.Printf(false, "  %Fd%f%Ll%s  use SI prefixes for distances%E",
		lf(tw.ScreenChangeUseSIPrefixes), checkMark(ss.UseSIPrefixes))

	tw.Printf(false, "")
	tw.Printf(false, "%Ft export scale factor (1:1=mm, 1:25.4=inch)")
	tw.Printf(false, "%Ba   1:%# %Fl%Ll%f%D[change]%E",
		ss.ExportScale, lf(tw.ScreenChangeExportScale), 0)
	tw.Printf(false, "%Ft cutter radius offset (0=no offset) ")
	tw.Printf(false, "%Ba   %s %Fl%Ll%f%D[change]%E",
		ss.MmToString(ss.ExportOffset, false), lf(tw.ScreenChangeExportOffset), 0)

	tw.Printf(false, "")
	tw.Printf(false, "  %Fd%f%Ll%s  export shaded 2d triangles%E",
		lf(tw.ScreenChangeShadedTriangles), checkMark(ss.ExportShadedTriangles))
	if math.Abs(ss.ExportOffset) > core.LengthEps {
		tw.Printf(false, "  %Fd%s  curves as piecewise linear%E "+
			"(since cutter radius is not zero)", checkTrue)
	} else {
		tw.Printf(false, "  %Fd%f%Ll%s  export curves as piecewise linear%E",
			lf(tw.ScreenChangePwlCurves), checkMark(ss.ExportPwlCurves))
	}
	tw.Printf(false, "  %Fd%f%Ll%s  fix white exported lines%E",
		lf(tw.ScreenChangeFixExportColors), checkMark(ss.FixExportColors))
	tw.Printf(false, "  %Fd%f%Ll%s  export background color%E",
		lf(tw.ScreenChangeExportBackgroundColor), checkMark(ss.ExportBackgroundColor))

	tw.Printf(false, "")
	tw.Printf(false, "%Ft export canvas size:  "+
		"%f%Fd%Lf%s fixed%E  "+
		"%f%Fd%Lt%s auto%E",
		lf(tw.ScreenChangeCanvasSizeAuto), radioMark(!ss.ExportCanvasSizeAuto),
		lf(tw.ScreenChangeCanvasSizeAuto), radioMark(ss.ExportCanvasSizeAuto))

	if ss.ExportCanvasSizeAuto {
		tw.Printf(false, "%Ft (by margins around exported geometry)")
		tw.Printf(false, "%Ba%Ft   left:   %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportMargin.Left, false), lf(tw.ScreenChangeCanvasSize), 0)
		tw.Printf(false, "%Bd%Ft   right:  %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportMargin.Right, false), lf(tw.ScreenChangeCanvasSize), 1)
		tw.Printf(false, "%Ba%Ft   bottom: %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportMargin.Bottom, false), lf(tw.ScreenChangeCanvasSize), 2)
		tw.Printf(false, "%Bd%Ft   top:    %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportMargin.Top, false), lf(tw.ScreenChangeCanvasSize), 3)
	} else {
		tw.Printf(false, "%Ft (by absolute dimensions and offsets)")
		tw.Printf(false, "%Ba%Ft   width:    %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportCanvas.Width, false), lf(tw.ScreenChangeCanvasSize), 10)
		tw.Printf(false, "%Bd%Ft   height:   %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportCanvas.Height, false), lf(tw.ScreenChangeCanvasSize), 11)
		tw.Printf(false, "%Ba%Ft   offset x: %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportCanvas.Dx, false), lf(tw.ScreenChangeCanvasSize), 12)
		tw.Printf(false, "%Bd%Ft   offset y: %Fd%s %Fl%Ll%f%D[change]%E",
			ss.MmToString(ss.ExportCanvas.Dy, false), lf(tw.ScreenChangeCanvasSize), 13)
	}

	tw.Printf(false, "")
	tw.Printf(false, "%Ft exported g code parameters")
	tw.Printf(false, "%Ba%Ft   depth:     %Fd%s %Fl%Ld%f[change]%E",
		ss.MmToString(ss.GCode.Depth, false), lf(tw.ScreenChangeGCodeParameter))
	tw.Printf(false, "%Bd%Ft   passes:    %Fd%d %Fl%Ls%f[change]%E",
		ss.GCode.Passes, lf(tw.ScreenChangeGCodeParameter))
	tw.Printf(false, "%Ba%Ft   feed:      %Fd%s %Fl%LF%f[change]%E",
		ss.MmToString(ss.GCode.Feed, false), lf(tw.ScreenChangeGCodeParameter))
	tw.Printf(false, "%Bd%Ft   plunge fd: %Fd%s %Fl%LP%f[change]%E",
		ss.MmToString(ss.GCode.PlungeFeed, false), lf(tw.ScreenChangeGCodeParameter))

	tw.Printf(false, "")
	tw.Printf(false, "  %Fd%f%Ll%s  draw triangle back faces in red%E",
		lf(tw.ScreenChangeBackFaces), checkMark(ss.DrawBackFaces))
	tw.Printf(false, "  %Fd%f%Ll%s  check sketch for closed contour%E",
		lf(tw.ScreenChangeCheckClosedContour), checkMark(ss.CheckClosedContour))
	tw.Printf(false, "  %Fd%f%Ll%s  show areas of closed contours%E",
		lf(tw.ScreenChangeShowContourAreas), checkMark(ss.ShowContourAreas))
	tw.Printf(false, "  %Fd%f%Ll%s  enable automatic line constraints%E",
		lf(tw.ScreenChangeAutomaticLineConstraints), checkMark(ss.AutomaticLineConstraints))
	tw.Printf(false, "  %Fd%f%Ll%s  colour entities by constraint state%E",
		lf(tw.ScreenChangeColorByFreedom), checkMark(ss.ColorByFreedom))
	tw.Printf(false, "  %Fd%f%Ll%s  shade solids by their appearance%E",
		lf(tw.ScreenChangeShaded), checkMark(ss.Shaded))
	tw.Printf(false, "  %Fd%f%Ll%s  use camera mouse navigation%E",
		lf(tw.ScreenChangeCameraNav), checkMark(ss.CameraNav))
	tw.Printf(false, "  %Fd%f%Ll%s  use turntable mouse navigation%E",
		lf(tw.ScreenChangeTurntableNav), checkMark(ss.TurntableNav))
	tw.Printf(false, "  %Fd%f%Ll%s  edit newly added dimensions%E",
		lf(tw.ScreenChangeImmediatelyEditDimension), checkMark(ss.ImmediatelyEditDimension))
	tw.Printf(false, "  %Fd%f%Ll%s  arc default is diameter%E",
		lf(tw.ScreenChangeArcDimDefault), checkMark(ss.ArcDimDefaultDiameter))
	tw.Printf(false, "  %Fd%f%Ll%s  display the full path in the title bar%E",
		lf(tw.ScreenChangeShowFullFilePath), checkMark(ss.ShowFullFilePath))
	tw.Printf(false, "  %Fd%f%Ll%s  draw with OpenGL%E",
		lf(tw.ScreenChangeUseOpenGL), checkMark(ss.UseGL()))
	tw.Printf(false, "  %Fd%f%Ll%s  ask before an AI program's script runs%E",
		lf(tw.ScreenChangeAgentConfirm), checkMark(ss.AgentConfirm))
	tw.Printf(false, "  %Fd%f%Ll%s  keep an AI program's scripts to the drawing's folder and these:%E",
		lf(tw.ScreenChangeAgentGuarded), checkMark(ss.AgentGuarded))
	folders := strings.Join(ss.AgentFolders, string(filepath.ListSeparator))
	if folders == "" {
		folders = "no others"
	}
	tw.Printf(false, "%Ba     %s %Fl%Ll%f[change]%E", folders, lf(tw.ScreenChangeAgentFolders))
	tw.Printf(false, "")
	tw.Printf(false, "%Ft script library folder%E")
	library := ss.ScriptLibrary
	if library == "" {
		library = "telesapr/library in the configuration folder"
	}
	tw.Printf(false, "%Ba   %s %Fl%Ll%f[change]%E", library, lf(tw.ScreenChangeScriptLibrary))
	tw.Printf(false, "")
	tw.Printf(false, "%Ft autosave interval (in minutes)%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.AutosaveInterval, lf(tw.ScreenChangeAutosaveInterval))
	tw.Printf(false, "")
	tw.Printf(false, "%Ft redundant constraint timeout (in ms)%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.TimeoutRedundantConstr, lf(tw.ScreenChangeFindConstraintTimeout))
	tw.Printf(false, "")
	tw.Printf(false, "%Ft animation speed (in ms; 0 to disable)%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.AnimationSpeed, lf(tw.ScreenChangeAnimationSpeed))
	// Last, so that the rows above stay where they were.
	tw.Printf(false, "")
	tw.Printf(false, "  %Fd%f%Ll%s  while dragging, make solids off the thread (they lag)%E",
		lf(tw.ScreenChangeDragSolidsLate), checkMark(ss.DragSolidsLate))
	tw.Printf(false, "  %Fd%f%Ll%s  turntable navigation keeps Y upright, not Z%E",
		lf(tw.ScreenChangeTurntableY), checkMark(ss.TurntableY))
	tw.Printf(false, "  %Fd%f%Ll%s  the wheel zooms about the middle of the window%E",
		lf(tw.ScreenChangeZoomAboutMiddle), checkMark(ss.ZoomAboutMiddle))
	tw.Printf(false, "  %Fd%f%Ll%s  keep the drawing tool after a shape, until Esc%E",
		lf(tw.ScreenChangeKeepDrawingTool), checkMark(ss.KeepDrawingTool))
	tw.Printf(false, "  %Fd%f%Ll%s  say how to begin on an empty drawing%E",
		lf(tw.ScreenChangeStartHint), checkMark(!ss.HideStartHint))
	tw.Printf(false, "")
	tw.Printf(false, "%Ft size of all labels (in %% of their style's)%E")
	tw.Printf(false, "%Ba   %d %Fl%Ll%f[change]%E",
		ss.LabelScale, lf(tw.ScreenChangeLabelScale))

	if tw.canvas != nil {
		vendor, renderer, version := tw.canvas.Ident()
		tw.Printf(false, "")
		tw.Printf(false, " %Ftgl vendor   %E%s", vendor)
		tw.Printf(false, " %Ft   renderer %E%s", renderer)
		tw.Printf(false, " %Ft   version  %E%s", version)
	}
}

// The clamps below are std::min and std::max (geom.Min/Max), which keep
// the bound when the value is NaN, where Go's min and max give NaN.

// EditControlDoneForConfiguration takes an edited configuration value,
// and reports whether the edit was one of the configuration's.
func (tw *textWindow) EditControlDoneForConfiguration(s string) bool {
	ss := tw.ss
	switch tw.edit.meaning {
	case editLightIntensity:
		ss.LightIntensity[tw.edit.i] = geom.Min(1.0, geom.Max(0.0, atof(s)))
		ss.GW.Invalidate(false)
	case editLightAmbient:
		ss.AmbientIntensity = geom.Min(1.0, geom.Max(0.0, atof(s)))
		ss.GW.Invalidate(false)
	case editLightDirection:
		if x, y, z, ok := scanVector3(s); ok {
			ss.LightDir[tw.edit.i] = vec3(x, y, z)
			ss.GW.Invalidate(false)
		} else {
			ss.Error("Bad format: specify coordinates as x, y, z")
		}
	case editColor:
		if x, y, z, ok := scanVector3(s); ok {
			ss.ModelColor[tw.edit.i] = rgbfVec(vec3(x, y, z).ClampWithin(0, 1))
		} else {
			ss.Error("Bad format: specify color as r, g, b")
		}
	case editChordTolerance:
		if tw.edit.i == 0 {
			ss.ChordTol = geom.Max(0.0, atof(s))
			ss.GenerateAll(sketch.GenerateAll)
		} else {
			ss.ExportChordTol = geom.Max(0.0, atof(s))
		}
	case editMaxSegments:
		if tw.edit.i == 0 {
			ss.MaxSegments = min(1000, max(7, atoi(s)))
			ss.GenerateAll(sketch.GenerateAll)
		} else {
			ss.ExportMaxSegments = min(1000, max(7, atoi(s)))
		}
	case editCameraTangent:
		ss.CameraTangentSetting = geom.Min(2.0, geom.Max(0.0, atof(s))) / 1000.0
		ss.GW.Invalidate(false)
		if !ss.UsePerspectiveProj {
			ss.Message("The perspective factor will have no effect until you " +
				"enable View -> Use Perspective Projection.")
		}
	case editGridSpacing:
		ss.GridSpacing = toF32(geom.Min(1e4, geom.Max(1e-3, ss.StringToMm(s))))
		ss.GW.Invalidate(false)
	case editExplodeDistance:
		ss.ExplodeDistance = geom.Min(1e4, geom.Max(-1e4, ss.StringToMm(s)))
		ss.SK.MarkGroupDirty(ss.GW.activeGroupH(), true)
	case editDigitsAfterDecimal:
		v := atoi(s)
		if v < 0 || v > 8 {
			ss.Error("Specify between 0 and %d digits after the decimal.", 8)
		} else {
			ss.SetUnitDigitsAfterDecimal(v)
			ss.GW.Invalidate(false)
		}
	case editDigitsAfterDecimalDegree:
		v := atoi(s)
		if v < 0 || v > 4 {
			ss.Error("Specify between 0 and %d digits after the decimal.", 4)
		} else {
			ss.AfterDecimalDegree = v
			ss.GW.Invalidate(false)
		}
	case editExportScale:
		if e := ss.exprFromString(s); e != nil {
			ev := ss.evalExpr(e)
			if math.Abs(ev) < 0.001 || isUnreasonable(ev) {
				ss.Error("Export scale must not be zero!")
			} else {
				ss.ExportScale = toF32(ev)
			}
		}
	case editExportOffset:
		if e := ss.exprFromString(s); e != nil {
			ev := ss.ExprToMm(e)
			if isUnreasonable(ev) || ev < 0 {
				ss.Error("Cutter radius offset must not be negative!")
			} else {
				ss.ExportOffset = toF32(ev)
			}
		}
	case editCanvasSize:
		e := ss.exprFromString(s)
		if e == nil {
			break
		}
		d := toF32(ss.ExprToMm(e))
		switch tw.edit.i {
		case 0:
			ss.ExportMargin.Left = d
		case 1:
			ss.ExportMargin.Right = d
		case 2:
			ss.ExportMargin.Bottom = d
		case 3:
			ss.ExportMargin.Top = d

		case 10:
			ss.ExportCanvas.Width = d
		case 11:
			ss.ExportCanvas.Height = d
		case 12:
			ss.ExportCanvas.Dx = d
		case 13:
			ss.ExportCanvas.Dy = d
		}
	case editGCodeDepth:
		if e := ss.exprFromString(s); e != nil {
			ss.GCode.Depth = toF32(ss.ExprToMm(e))
		}
	case editGCodeSafeHeight:
		if e := ss.exprFromString(s); e != nil {
			ss.GCode.SafeHeight = toF32(ss.ExprToMm(e))
		}
	case editGCodePasses:
		if e := ss.exprFromString(s); e != nil {
			ss.GCode.Passes = int(ss.evalExpr(e))
		}
		ss.GCode.Passes = max(1, min(1000, ss.GCode.Passes))
	case editGCodeFeed:
		if e := ss.exprFromString(s); e != nil {
			ss.GCode.Feed = toF32(ss.ExprToMm(e))
		}
	case editGCodePlungeFeed:
		if e := ss.exprFromString(s); e != nil {
			ss.GCode.PlungeFeed = toF32(ss.ExprToMm(e))
		}
	case editAutosaveInterval:
		interval := atoi(s)
		if interval != 0 {
			if interval >= 1 {
				ss.AutosaveInterval = interval
				ss.ScheduleAutosave()
			} else {
				ss.Error("Bad value: autosave interval should be positive")
			}
		} else {
			ss.Error("Bad format: specify interval in integral minutes")
		}
	case editFindConstraintTimeout:
		timeout := atoi(s)
		if timeout != 0 {
			if timeout >= 1 {
				ss.TimeoutRedundantConstr = timeout
			} else {
				ss.TimeoutRedundantConstr = 1000
			}
		}
	case editAgentFolders:
		var folders []string
		for _, f := range filepath.SplitList(s) {
			if f = strings.TrimSpace(f); f != "" {
				folders = append(folders, f)
			}
		}
		ss.SetAgentFiles(ss.AgentGuarded, folders)
	case editScriptLibrary:
		ss.SetScriptLibrary(strings.TrimSpace(s))
	case editLabelScale:
		if scale := atoi(s); scale > 0 {
			ss.LabelScale = clampLabelScale(scale)
		} else {
			ss.LabelScale = 100
		}
		ss.GW.Invalidate(true)
	case editAnimationSpeed:
		speed := atoi(s)
		if speed >= 0 {
			ss.AnimationSpeed = speed
		} else {
			ss.AnimationSpeed = 800
		}

	default:
		return false
	}
	return true
}

// isUnreasonable is true for NaN and huge values.
func isUnreasonable(x float64) bool {
	return math.IsNaN(x) || x > 1e11 || x < -1e11
}
