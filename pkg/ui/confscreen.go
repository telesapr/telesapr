package ui

// The preferences screen: settings that are not specific to the file
// being edited.

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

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

// ScreenChangeHandles shows or hides the arrow at the active group's own
// measure.
func (tw *textWindow) ScreenChangeHandles(link int, v uint32) {
	tw.ss.HideHandles = !tw.ss.HideHandles
	tw.ss.GW.Invalidate(false)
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
