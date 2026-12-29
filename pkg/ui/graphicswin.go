package ui

import (
	"math"
	"os"
	"time"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/sketch"
)

func (gw *graphicsWindow) sk() *sketch.Sketch { return gw.ss.SK }

// activeGroupH is the active group, which the sketch keeps as
// Sketch.Active. A file that was saved with its last group active names
// none, and a sketch is drawn between being read and its first
// regeneration, so the sketch's own answer is asked for: a handle no
// group has would leave everything that draws the active group drawing
// nothing.
func (gw *graphicsWindow) activeGroupH() core.HGroup { return gw.sk().ActiveGroup() }

func (gw *graphicsWindow) setActiveGroup(hg core.HGroup) { gw.sk().Active = hg }

// ActivateCommand runs a command as its menu item would.
func (gw *graphicsWindow) ActivateCommand(cmd Command) {
	for _, m := range gw.ss.menu {
		if cmd == m.cmd {
			if m.fn != nil {
				gw.ss.runCommand(m.cmd, m.fn)
			}
			break
		}
	}
}

// AcceleratorForCommand is the key that runs cmd.
func (gw *graphicsWindow) AcceleratorForCommand(cmd Command) platform.KeyboardEvent {
	rawAccel := 0
	for _, m := range gw.ss.menu {
		if cmd == m.cmd {
			rawAccel = m.accel
			break
		}
	}
	return acceleratorEvent(rawAccel)
}

// acceleratorEvent is the key press that an accelerator of the menu
// table stands for.
func acceleratorEvent(rawAccel int) platform.KeyboardEvent {
	accel := platform.KeyboardEvent{Type: platform.KeyPress}
	if rawAccel&shiftMask != 0 {
		accel.ShiftDown = true
	}
	if rawAccel&ctrlMask != 0 {
		accel.ControlDown = true
	}
	switch {
	case rawAccel&fnMask != 0:
		accel.Key = platform.KeyFunction
		accel.Num = rawAccel & 0xff
	case rawAccel&pageMask != 0:
		accel.Key = platform.KeyPage
		accel.Num = rawAccel & 0xff
	default:
		accel.Key = platform.KeyCharacter
		accel.Chr = rune(rawAccel & 0xff)
	}
	return accel
}

// KeyboardEvent handles a key: Backspace is Escape, '=' is '+', the
// arrows nudge the selection, and the menu accelerators.
func (gw *graphicsWindow) KeyboardEvent(event platform.KeyboardEvent) bool {
	if event.Type == platform.KeyRelease {
		return true
	}
	if event.Key == platform.KeyArrow && !event.ControlDown {
		return gw.nudgeSelection(event.Num, event.ShiftDown)
	}
	if event.Key == platform.KeyCharacter {
		if cmd := gw.waitingCommand(); cmd != cmdNone && (event.Chr == '\r' || event.Chr == '\n') {
			gw.ss.MenuFeatures(cmd, "")
			return true
		}
		switch event.Chr {
		case '\b':
			// Treat backspace identically to escape.
			gw.MenuEdit(cmdUnselectAll)
			return true
		case '=':
			// Treat = as +, as on US keyboards.
			gw.MenuView(cmdZoomIn)
			return true
		}
	}
	// The platform doesn't handle the accelerators, so do it here.
	for _, m := range gw.ss.menu {
		if m.label == "" || m.cmd == cmdNone {
			continue
		}
		if gw.AcceleratorForCommand(m.cmd).Equals(event) {
			if gw.commandUnavailable(m.cmd) == "" {
				gw.ActivateCommand(m.cmd)
			}
			return true
		}
	}
	for _, a := range accelAliases {
		if acceleratorEvent(a.accel).Equals(event) {
			gw.ActivateCommand(a.cmd)
			return true
		}
	}
	return false
}

// PopulateMainMenu builds the menu bar from the menu table.
func (gw *graphicsWindow) PopulateMainMenu() {
	mainMenu, unique := gw.ss.Platform.MainMenu()
	if unique {
		mainMenu.Clear()
	}

	var currentSubMenu platform.Menu
	var subMenuStack []platform.Menu
	for _, m := range gw.ss.menu {
		for m.level > 0 && m.level <= len(subMenuStack) {
			currentSubMenu = subMenuStack[len(subMenuStack)-1]
			subMenuStack = subMenuStack[:len(subMenuStack)-1]
		}
		if m.label == "" {
			currentSubMenu.AddSeparator()
			continue
		}
		switch {
		case m.level == 0:
			currentSubMenu = mainMenu.AddSubMenu(m.label)
		case m.cmd == cmdOpenRecent:
			gw.openRecentMenu = currentSubMenu.AddSubMenu(m.label)
		case m.cmd == cmdGroupRecent:
			gw.linkRecentMenu = currentSubMenu.AddSubMenu(m.label)
		case m.fn == nil:
			subMenuStack = append(subMenuStack, currentSubMenu)
			currentSubMenu = currentSubMenu.AddSubMenu(m.label)
		default:
			cmd, fn := m.cmd, m.fn
			item := currentSubMenu.AddItem(m.label, func() { gw.ss.runCommand(cmd, fn) }, true)
			item.SetIndicator(m.kind)
			if m.accel != 0 {
				item.SetAccelerator(gw.AcceleratorForCommand(m.cmd))
			}
			switch m.cmd {
			case cmdShowGrid:
				gw.showGridMenuItem = item
			case cmdDimSolidModel:
				gw.dimSolidModelMenuItem = item
			case cmdMeasure:
				gw.measureMenuItem = item
			case cmdSectionView:
				gw.sectionMenuItem = item
				gw.sectionMenuOn = false
			case cmdShowDrawingSheet:
				gw.sheetMenuItem = item
				item.SetActive(gw.sheetShown)
			case cmdPerspectiveProj:
				gw.perspectiveProjMenuItem = item
			case cmdExplodeSketch:
				gw.explodeMenuItem = item
			case cmdExplodeParts:
				gw.explodeMenuItemParts = item
				gw.explodeMenuOn = false
			case cmdShowToolbar:
				gw.showToolbarMenuItem = item
			case cmdShowTextWnd:
				gw.showTextWndMenuItem = item
			case cmdDockTextWnd:
				gw.dockTextWndMenuItem = item
			case cmdScriptConsole:
				gw.scriptConsoleMenuItem = item
			case cmdScriptAgent:
				gw.scriptAgentMenuItem = item
			case cmdFullScreen:
				gw.fullScreenMenuItem = item
			case cmdUnitsMm:
				gw.unitsMmMenuItem = item
			case cmdUnitsMeters:
				gw.unitsMetersMenuItem = item
			case cmdUnitsInches:
				gw.unitsInchesMenuItem = item
			case cmdUnitsFeetInches:
				gw.unitsFeetInchesMenuItem = item
			case cmdThemeDark, cmdThemeLight, cmdThemeDesktop:
				gw.themeMenuItems[m.cmd-cmdThemeDark] = item
			case cmdSelWorkplane:
				gw.inWorkplaneMenuItem = item
			case cmdFreeIn3D:
				gw.in3dMenuItem = item
			case cmdUndo:
				gw.undoMenuItem = item
			case cmdRedo:
				gw.redoMenuItem = item
			}
			if gw.isShowCommand(m.cmd) {
				gw.addShowMenuItem(m.cmd, item)
			}
			gw.addEnablementItem(m.cmd, item)
		}
	}

	gw.PopulateRecentFiles()
	gw.syncThemeMenu()
	gw.refreshEnabled()
	gw.ss.UndoEnableMenus()

	gw.window.SetMenuBar(mainMenu)
}

func (gw *graphicsWindow) populateMenuWithPathnames(menu platform.Menu, pathnames []string, onTrigger func(string)) {
	menu.Clear()
	if len(pathnames) == 0 {
		item := menu.AddItem("(no recent files)", nil, true)
		item.SetEnabled(false)
		return
	}
	for _, pathname := range pathnames {
		menu.AddItem(pathname, func() {
			if _, err := os.Stat(pathname); err == nil {
				onTrigger(pathname)
			} else {
				gw.ss.Error("File '%s' does not exist.", pathname)
			}
		}, false)
	}
}

// PopulateRecentFiles fills the Open Recent and Link Recent menus.
func (gw *graphicsWindow) PopulateRecentFiles() {
	if gw.openRecentMenu == nil {
		return
	}
	gw.populateMenuWithPathnames(gw.openRecentMenu, gw.ss.RecentFiles, func(path string) {
		if !gw.ss.OkayToStartNewFile() {
			return
		}
		gw.ss.Report(gw.ss.Load(path))
	})
	gw.populateMenuWithPathnames(gw.linkRecentMenu, gw.ss.RecentFiles, func(path string) {
		gw.ss.settleOpened()
		gw.ss.MenuFeatures(cmdGroupLink, path)
	})
}

// Init resets the view, activates the last group, and the first time
// makes the window and its menus.
func (gw *graphicsWindow) Init() {
	gw.view.Scale = 5
	gw.view.Offset = geom.Vector{}
	gw.view.ProjRight = geom.Vector{X: 1}
	gw.view.ProjUp = geom.Vector{Y: 1}

	// Make sure those are valid; could get a mouse move without a mouse
	// down if someone depresses the button, then drags into our window.
	gw.orig.projRight = gw.view.ProjRight
	gw.orig.projUp = gw.view.ProjUp

	// And with the last group active.
	sk := gw.sk()
	if len(sk.GroupOrder) == 0 {
		panic("ui: group order can't be empty since we will activate the last group")
	}
	// A file may name the group that was active when it was saved.
	if sk.Active.V == 0 || sk.Group(sk.Active) == nil {
		gw.setActiveGroup(sk.GroupOrder[len(sk.GroupOrder)-1])
	}
	gw.ss.groupActivate(sk.Group(gw.activeGroupH()))

	gw.show = sketch.DefaultVisibility()
	gw.showConstraints = sCMShowAll
	gw.showShaded = true
	gw.showMesh = false
	gw.showFacesDrawing = false
	gw.showFacesNonDrawing = true
	gw.drawOccludedAs = occludedInvisible

	gw.showTextWindow = true

	gw.showSnapGrid = false
	gw.dimSolidModel = true
	gw.context.active = false
	gw.toolbarHovered = cmdNone

	if gw.window == nil {
		gw.window = gw.ss.Platform.CreateWindow(platform.WindowToplevel, nil)
		if gw.window != nil {
			// Do this first, so that if it causes an onRender event we
			// don't try to paint without a canvas.
			gw.window.SetMinContentSize(graphicsWindowWidth, float64(toolbarHeight(3)+4))
			ev := gw.window.Events()
			ev.OnClose = func() { gw.ss.MenuFile(cmdExit) }
			ev.OnContextLost = func() {
				gw.canvas = nil
				gw.persistentDirty = true
			}
			ev.OnRender = gw.Paint
			ev.OnKeyboardEvent = gw.KeyboardEvent
			ev.OnMouseEvent = gw.MouseEvent
			ev.OnEditingDone = gw.EditControlDone
			if gw.docker() == nil {
				gw.ss.leaveOutDocking()
			}
			gw.PopulateMainMenu()
		}
	}

	if gw.window != nil {
		gw.canvas = gw.window.CreateRenderer(gw.ss.UseGL())
		gw.persistentDirty = true
	}

	// Do this last, so that all the menus get updated correctly.
	gw.ClearSuper()
}

// AnimateOntoWorkplane turns the view onto the active workplane.
func (gw *graphicsWindow) AnimateOntoWorkplane() {
	if !gw.LockedInWorkplane() {
		return
	}
	sk := gw.sk()
	w := sk.Entity(gw.ActiveWorkplane())
	quatf := w.NormalEntity(sk).NormalGetNum(sk)

	// Get the upright axis pointing vertical, if we're on turntable nav mode:
	if gw.ss.TurntableNav {
		upright := gw.uprightAxis()
		normalRight := quatf.RotationU()
		normalUp := quatf.RotationV()
		normal := normalRight.Cross(normalUp)
		if normalRight.Dot(upright) != 0 {
			theta := libm.Atan2(normalUp.Dot(upright), normalRight.Dot(upright))
			theta -= libm.Atan2(1, 0)
			normalRight = normalRight.RotatedAroundAxis(normal, theta)
			normalUp = normalUp.RotatedAroundAxis(normal, theta)
			quatf = geom.QuaternionFromBasis(normalRight, normalUp)
		}
	}

	offsetf := sk.Entity(w.Point[0]).PointGetNum(sk).ScaledBy(-1)

	// If the view screen is open, then we need to refresh it.
	gw.ss.ScheduleShowTW()

	gw.AnimateOnto(quatf, offsetf)
}

// uprightAxis is the axis the turntable navigation keeps upright.
func (gw *graphicsWindow) uprightAxis() geom.Vector {
	if gw.ss.TurntableY {
		return geom.Vector{Y: 1}
	}
	return geom.Vector{Z: 1}
}

// standUpright turns the view so that the turntable's axis is upright, if
// the turntable navigation is on: seen from the back for Z, from the top's
// side, the XY plane, for Y.
func (gw *graphicsWindow) standUpright() {
	if !gw.ss.TurntableNav {
		return
	}
	right := geom.Vector{X: -1}
	if gw.ss.TurntableY {
		right = geom.Vector{X: 1}
	}
	gw.AnimateOnto(geom.QuaternionFromBasis(right, gw.uprightAxis()), gw.view.Offset)
}

// AnimateOnto animates the view to orientation quatf and offset
// offsetf.
func (gw *graphicsWindow) AnimateOnto(quatf geom.Quaternion, offsetf geom.Vector) {
	// Get our initial orientation and translation.
	quat0 := geom.QuaternionFromBasis(gw.view.ProjRight, gw.view.ProjUp)
	offset0 := gw.view.Offset

	// Make sure we take the shorter of the two possible paths.
	mp := quatf.Minus(quat0).Magnitude()
	mm := quatf.Plus(quat0).Magnitude()
	if mp > mm {
		quatf = quatf.ScaledBy(-1)
		mp = mm
	}
	mo := offset0.Minus(offsetf).Magnitude() * gw.view.Scale

	// Animate transition, unless it's a tiny move.
	t0 := time.Now()
	speed := float64(gw.ss.AnimationSpeed)
	dt := int32(0)
	if !(mp < 0.01 && mo < 10) {
		dt = int32(speed*0.75*mp + speed*0.0005*mo)
	}
	// Apply a minimum animation time, for small moves. This gets
	// overridden by the maximum setting so setting the animation speed to
	// 0 disables animations entirely.
	dt = max(dt, 100)
	// Don't ever animate for longer than animationSpeed ms.
	dt = min(dt, int32(gw.ss.AnimationSpeed))
	// If the resulting animation time is very short, disable it.
	if dt < 10 {
		dt = -20
	}

	dq := quatf.Times(quat0.Inverse())

	if gw.animateTimer == nil {
		gw.animateTimer = gw.ss.Platform.CreateTimer()
	}
	gw.animating = true
	gw.animateEnd = func() {
		gw.animating = false
		gw.view.ProjRight = quatf.RotationU()
		gw.view.ProjUp = quatf.RotationV()
		gw.view.Offset = offsetf
	}
	gw.animateTimer.SetOnTimeout(func() {
		if !gw.animating {
			return
		}
		tn := time.Since(t0).Milliseconds()
		if tn < int64(dt) {
			gw.animateTimer.RunAfterNextFrame()

			s := float64(tn) / float64(dt)
			gw.view.Offset = offset0.ScaledBy(1 - s).Plus(offsetf.ScaledBy(s))
			quat := dq.ToThe(s).Times(quat0).WithMagnitude(1)

			gw.view.ProjRight = quat.RotationU()
			gw.view.ProjUp = quat.RotationV()
		} else {
			gw.animateEnd()
		}
		gw.window.Invalidate()
	})
	gw.animateTimer.RunAfterNextFrame()
}

// FinishAnimation puts the view where a turn AnimateOnto started ends,
// at once, so that what reads the view sees where it is going.
func (gw *graphicsWindow) FinishAnimation() {
	if gw.animating {
		gw.animateEnd()
	}
}

// MenuView runs a View menu command.
func (gw *graphicsWindow) MenuView(id Command) {
	ss := gw.ss
	switch id {
	case cmdZoomIn:
		gw.zoomFromMenu(1)
	case cmdZoomOut:
		gw.zoomFromMenu(-1)
	case cmdZoomToFit:
		gw.ZoomToFit(false, true)
		ss.ScheduleShowTW()
	case cmdShowGrid:
		gw.toggleSnapGrid()
	case cmdDimSolidModel:
		gw.dimSolidModel = !gw.dimSolidModel
		gw.EnsureValidActives()
		gw.Invalidate(true)
	case cmdPerspectiveProj:
		gw.togglePerspective()
	case cmdExplodeSketch:
		ss.Explode = !ss.Explode
		gw.EnsureValidActives()
		ss.SK.MarkGroupDirty(gw.activeGroupH(), true)
	case cmdOntoWorkplane, cmdNearestOrtho, cmdNearestIso:
		gw.alignView(id)
	case cmdCenterView:
		gw.centerViewAtPoint()
	case cmdPreviousGroup, cmdNextGroup:
		by := 1
		if id == cmdPreviousGroup {
			by = -1
		}
		if hg, ok := ss.SK.GroupBeside(gw.activeGroupH(), by); ok {
			gw.ClearSelection()
			ss.TW.ScreenActivateGroup(0, hg.V)
		}
	case cmdShowToolbar:
		ss.ShowToolbar = !ss.ShowToolbar
		gw.EnsureValidActives()
		gw.Invalidate(false)
	case cmdShowTextWnd:
		gw.showTextWindow = !gw.showTextWindow
		gw.EnsureValidActives()
	case cmdDockTextWnd:
		ss.dockTextWindow(!ss.DockTextWindow)
	case cmdUnitsInches:
		ss.SetDocumentUnits(core.UnitInches)
	case cmdUnitsFeetInches:
		ss.SetDocumentUnits(core.UnitFeetInches)
	case cmdUnitsMm:
		ss.SetDocumentUnits(core.UnitMM)
	case cmdUnitsMeters:
		ss.SetDocumentUnits(core.UnitMeters)
	case cmdFullScreen:
		gw.window.SetFullScreen(!gw.window.IsFullScreen())
		gw.EnsureValidActives()
	default:
		panic("ui: unexpected menu ID")
	}
	gw.Invalidate(false)
}

// toggleSnapGrid runs the View menu's cmdShowGrid.
func (gw *graphicsWindow) toggleSnapGrid() {
	ss := gw.ss

	gw.showSnapGrid = !gw.showSnapGrid
	gw.EnsureValidActives()
	gw.Invalidate(false)
	if gw.showSnapGrid && !gw.LockedInWorkplane() {
		ss.Message("No workplane is active, so the grid will not appear.")
	}
}

// togglePerspective runs the View menu's cmdPerspectiveProj.
func (gw *graphicsWindow) togglePerspective() {
	ss := gw.ss

	ss.UsePerspectiveProj = !ss.UsePerspectiveProj
	gw.EnsureValidActives()
	gw.Invalidate(false)
	if ss.CameraTangentSetting < 1e-6 {
		ss.Error("The perspective factor is set to zero, so the view will " +
			"always be a parallel projection.\n\n" +
			"For a perspective projection, modify the perspective " +
			"factor in the preferences screen. A value around 0.3 " +
			"is typical.")
	}
}

// alignView runs the View menu's cmdOntoWorkplane, cmdNearestOrtho, cmdNearestIso.
func (gw *graphicsWindow) alignView(id Command) {
	ss := gw.ss

	if id == cmdOntoWorkplane && gw.LockedInWorkplane() {
		gw.AnimateOntoWorkplane()
		return
	}
	// If not in 2d mode use ORTHO logic.
	ortho := [3]geom.Vector{{X: 1}, {Y: 1}, {Z: 1}}
	sqrt2, sqrt6 := math.Sqrt(2.0), math.Sqrt(6.0)
	quat0 := geom.QuaternionFromBasis(gw.view.ProjRight, gw.view.ProjUp)
	quatf := quat0
	dmin := 1e10

	// There are 24 possible views (3*2*2*2), if all are allowed. If
	// the user is in turn-table mode, the isometric view must have
	// the upright axis facing up, leaving 8 possible views (2*1*2*2).
	requireTurntable := id == cmdNearestIso && ss.TurntableNav
	for i := range 3 {
		for j := range 3 {
			if i == j {
				continue
			}
			if requireTurntable && ortho[j] != gw.uprightAxis() {
				continue
			}
			for negi := range 2 {
				for negj := range 2 {
					ou, ov := ortho[i], ortho[j]
					if negi != 0 {
						ou = ou.ScaledBy(-1)
					}
					if negj != 0 {
						ov = ov.ScaledBy(-1)
					}
					on := ou.Cross(ov)

					var u, v geom.Vector
					if id == cmdNearestOrtho || id == cmdOntoWorkplane {
						u, v = ou, ov
					} else {
						u = ou.ScaledBy(1 / sqrt2).Plus(on.ScaledBy(-1 / sqrt2))
						v = ou.ScaledBy(-1 / sqrt6).Plus(ov.ScaledBy(2 / sqrt6).Plus(on.ScaledBy(-1 / sqrt6)))
					}

					quatt := geom.QuaternionFromBasis(u, v)
					d := geom.Min(quatt.Minus(quat0).Magnitude(), quatt.Plus(quat0).Magnitude())
					if d < dmin {
						dmin = d
						quatf = quatt
					}
				}
			}
		}
	}
	gw.AnimateOnto(quatf, gw.view.Offset)
}

// centerViewAtPoint runs the View menu's cmdCenterView.
func (gw *graphicsWindow) centerViewAtPoint() {
	ss := gw.ss

	gw.GroupSelection()
	if gw.gs.n == 1 && gw.gs.points == 1 {
		// Offset is the selected point, quaternion is same as before
		sk := gw.sk()
		pt := sk.Entity(gw.gs.point[0]).PointGetNum(sk)
		quat0 := geom.QuaternionFromBasis(gw.view.ProjRight, gw.view.ProjUp)
		gw.ClearSelection()
		gw.AnimateOnto(quat0, pt.ScaledBy(-1))
	} else {
		ss.Error("Select a point; this point will become the center of the view on screen.")
	}
}

// EnsureValidActives makes sure the active group and workplane exist,
// and updates the menus' check marks.
func (gw *graphicsWindow) EnsureValidActives() {
	ss := gw.ss
	sk := gw.sk()
	change := false
	// The active group must exist, and not be the references.
	g := sk.Group(gw.activeGroupH())
	if g == nil || g.H.V == core.HGroupReferences {
		i := 0
		for ; i < len(sk.GroupOrder); i++ {
			if sk.GroupOrder[i].V != core.HGroupReferences {
				break
			}
		}
		if i >= len(sk.GroupOrder) {
			// This can happen if the user deletes all the groups in the
			// sketch. There needs to be something, so create a plane
			// drawing group and activate that.
			gw.setActiveGroup(sk.CreateDefaultDrawingGroup())
			// We've created the default group, but not the workplane
			// entity; do it now so that drawing mode isn't switched to
			// "Free in 3d".
			ss.GenerateAll(sketch.GenerateAll)
		} else {
			gw.setActiveGroup(sk.GroupOrder[i])
		}
		ss.groupActivate(sk.Group(gw.activeGroupH()))
		change = true
	}

	// The active coordinate system must also exist.
	if gw.LockedInWorkplane() {
		if e := sk.Entity(gw.ActiveWorkplane()); e != nil {
			hgw := e.Group
			if hgw != gw.activeGroupH() && ss.GroupsInOrder(gw.activeGroupH(), hgw) {
				// The active workplane is in a group that comes after the
				// active group; so any request or constraint will fail.
				gw.SetWorkplaneFreeIn3d()
				change = true
			}
		} else {
			gw.SetWorkplaneFreeIn3d()
			change = true
		}
	}

	gw.view.Tangent = ss.CameraTangent()

	if gw.window == nil {
		return
	}

	// And update the checked state for various menus
	locked := gw.LockedInWorkplane()
	gw.in3dMenuItem.SetActive(!locked)
	gw.inWorkplaneMenuItem.SetActive(locked)

	ss.UndoEnableMenus()

	switch ss.ViewUnits {
	case core.UnitMM, core.UnitMeters, core.UnitInches, core.UnitFeetInches:
	default:
		ss.ViewUnits = core.UnitMM
	}
	gw.unitsMmMenuItem.SetActive(ss.ViewUnits == core.UnitMM)
	gw.unitsMetersMenuItem.SetActive(ss.ViewUnits == core.UnitMeters)
	gw.unitsInchesMenuItem.SetActive(ss.ViewUnits == core.UnitInches)
	gw.unitsFeetInchesMenuItem.SetActive(ss.ViewUnits == core.UnitFeetInches)

	if ss.TW.window != nil {
		ss.TW.window.SetVisible(gw.showTextWindow)
	}
	gw.showTextWndMenuItem.SetActive(gw.showTextWindow)
	if gw.dockTextWndMenuItem != nil {
		gw.dockTextWndMenuItem.SetActive(ss.DockTextWindow)
	}

	gw.showGridMenuItem.SetActive(gw.showSnapGrid)
	gw.refreshShowMenu()
	gw.refreshEnabled()
	gw.dimSolidModelMenuItem.SetActive(gw.dimSolidModel)
	gw.perspectiveProjMenuItem.SetActive(ss.UsePerspectiveProj)
	gw.explodeMenuItem.SetActive(ss.Explode)
	gw.showToolbarMenuItem.SetActive(ss.ShowToolbar)
	gw.fullScreenMenuItem.SetActive(gw.window.IsFullScreen())

	if change {
		ss.ScheduleShowTW()
	}
}

// SetWorkplaneFreeIn3d draws the active group in 3d.
func (gw *graphicsWindow) SetWorkplaneFreeIn3d() {
	// Entity::FREE_IN_3D, which is no entity.
	gw.sk().Group(gw.activeGroupH()).ActiveWorkplane = core.HEntity{}
}

// ActiveWorkplane is the active group's workplane, or FreeIn3D.
func (gw *graphicsWindow) ActiveWorkplane() core.HEntity {
	if g := gw.sk().Group(gw.activeGroupH()); g != nil {
		return g.ActiveWorkplane
	}
	return core.HEntity{}
}

// LockedInWorkplane reports whether a workplane is active.
func (gw *graphicsWindow) LockedInWorkplane() bool {
	return !core.IsFreeIn3D(gw.ActiveWorkplane())
}

// ForceTextWindowShown shows the text window.
func (gw *graphicsWindow) ForceTextWindowShown() {
	if !gw.showTextWindow {
		gw.showTextWindow = true
		gw.showTextWndMenuItem.SetActive(true)
		gw.ss.TW.window.SetVisible(true)
	}
}

// DeleteTaggedRequests deletes the tagged requests and updates the
// display.
func (gw *graphicsWindow) DeleteTaggedRequests() {
	gw.sk().DeleteTaggedRequests()
}

// regenerateAfterDelete regenerates after requests were deleted.
func (gw *graphicsWindow) regenerateAfterDelete() {
	gw.clearDeleted()
	// And regenerate to get rid of what it generates, plus anything
	// that references it (since the regen code checks for that).
	gw.ss.GenerateAll(sketch.GenerateAll)
	gw.EnsureValidActives()
	gw.ss.ScheduleShowTW()
}

// clearAfterDelete clears what could refer to constraints just deleted;
// the sketch has scheduled the regeneration of their groups.
func (gw *graphicsWindow) clearAfterDelete() {
	gw.clearDeleted()
	gw.ss.ScheduleShowTW()
}

// clearDeleted closes an edit that might be in progress for a deleted
// item and clears the selection, which could contain one.
func (gw *graphicsWindow) clearDeleted() {
	gw.window.HideEditor()
	gw.ss.TW.HideEditControl()
	gw.ClearSuper()
}

// SnapToGrid rounds p to the snap grid in the active workplane.
func (gw *graphicsWindow) SnapToGrid(p geom.Vector) geom.Vector {
	if !gw.LockedInWorkplane() {
		return p
	}
	sk := gw.sk()
	wrkpl := sk.Entity(gw.ActiveWorkplane())
	norm := wrkpl.NormalEntity(sk)
	wo := sk.Entity(wrkpl.Point[0]).PointGetNum(sk)
	wu, wv, wn := norm.NormalU(sk), norm.NormalV(sk), norm.NormalN(sk)

	pp := p.Minus(wo).DotInToCsys(wu, wv, wn)
	g := gw.ss.GridSpacing
	pp.X = math.Floor((pp.X/g)+0.5) * g
	pp.Y = math.Floor((pp.Y/g)+0.5) * g
	pp.Z = 0

	return pp.ScaleOutOfCsys(wu, wv, wn).Plus(wo)
}

// MenuEdit runs an Edit menu command.
func (gw *graphicsWindow) MenuEdit(id Command) {
	ss := gw.ss
	switch id {
	case cmdUnselectAll:
		gw.unselectAll()

	case cmdSelectAll:
		gw.selectAll()

	case cmdSelectChain:
		gw.selectEdgeChain()

	case cmdRotate90:
		gw.rotateImported90()

	case cmdSnapToGrid:
		gw.snapSelectionToGrid()

	case cmdLineUpDimensions:
		gw.lineUpDimensions()

	case cmdUndo:
		ss.UndoUndo()

	case cmdRedo:
		ss.UndoRedo()

	case cmdRegenAll:
		gw.regenerateAll()

	case cmdEditLineStyles:
		ss.TW.GoToScreen(screenListOfStyles)
		gw.ForceTextWindowShown()
		ss.ScheduleShowTW()
	case cmdViewProjection:
		ss.TW.GoToScreen(screenEditView)
		gw.ForceTextWindowShown()
		ss.ScheduleShowTW()
	case cmdConfiguration:
		ss.TW.GoToScreen(screenConfiguration)
		gw.ForceTextWindowShown()
		ss.ScheduleShowTW()

	default:
		panic("ui: unexpected menu ID")
	}
}

// unselectAll runs the Edit menu's cmdUnselectAll.
func (gw *graphicsWindow) unselectAll() {
	ss := gw.ss
	sk := gw.sk()

	if gw.cancelHandleDrag() {
		return
	}
	// Esc stops the solid being made off the thread first; but not those
	// of a file just opened, which has no other.
	if !sk.ShowsSaved() && ss.stopShellJob() {
		return
	}
	if gw.stopWaiting() {
		gw.ClearSelection()
		ss.ScheduleShowTW()
		gw.Invalidate(false)
		return
	}
	gw.GroupSelection()
	// If there's nothing selected to de-select, and no operation to
	// cancel, then perhaps they want to return to the home screen in
	// the text window.
	if gw.gs.n == 0 && gw.gs.constraints == 0 && gw.pending.operation == pendingNone {
		if !ss.TW.window.IsEditorVisible() && !gw.window.IsEditorVisible() {
			if ss.TW.shown.screen == screenStyleInfo {
				ss.TW.GoToScreen(screenListOfStyles)
			} else {
				ss.TW.ClearSuper()
			}
		}
	}
	// Some pending operations need an Undo to properly clean up on ESC.
	switch gw.pending.operation {
	case pendingDraggingNewPoint, pendingDraggingNewLinePoint,
		pendingDraggingNewArcPoint, pendingBendingNewArc, pendingDraggingNewArcStart, pendingDraggingNewArcEnd,
		pendingDraggingNewRadius:
		gw.ClearSuper()
		ss.UndoUndo()
	}
	gw.ClearSuper()
	ss.TW.HideEditControl()
	ss.GW.nakedEdges.Clear()
	ss.GW.clearClearanceMarks()
	ss.GW.justExported.Draw = false
	ss.GW.centerOfMass.Draw = false
	// This clears the marks drawn to indicate which points are still
	// free to drag.
	for i := range sk.Params {
		sk.Params[i].Free = false
	}
	if ss.ExportMode {
		ss.LeaveExportMode()
		ss.GenerateAll(sketch.GenerateAll)
	}
	gw.persistentDirty = true
}

// selectAll runs the Edit menu's cmdSelectAll.
func (gw *graphicsWindow) selectAll() {
	ss := gw.ss
	sk := gw.sk()

	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Group != gw.activeGroupH() {
			continue
		}
		if e.IsFace() || e.IsDistance() {
			continue
		}
		if !sk.EntityIsVisible(e) {
			continue
		}
		gw.MakeSelectedEntity(e.H)
	}
	gw.Invalidate(false)
	ss.ScheduleShowTW()
}

// selectEdgeChain runs the Edit menu's cmdSelectChain.
func (gw *graphicsWindow) selectEdgeChain() {
	ss := gw.ss
	sk := gw.sk()

	newlySelected := 0
	for {
		didSomething := false
		for i := range sk.Entities {
			e := &sk.Entities[i]
			if e.Group != gw.activeGroupH() {
				continue
			}
			if !e.HasEndpoints() {
				continue
			}
			if !sk.EntityIsVisible(e) {
				continue
			}
			st, fi := e.EndpointStart(sk), e.EndpointFinish(sk)

			onChain, alreadySelected := false, false
			for j := range gw.selection {
				s := &gw.selection[j]
				if s.Entity.V == 0 {
					continue
				}
				if s.Entity == e.H {
					alreadySelected = true
					continue
				}
				se := sk.Entity(s.Entity)
				if !se.HasEndpoints() {
					continue
				}
				sst, sfi := se.EndpointStart(sk), se.EndpointFinish(sk)
				if sst.Equals(st) || sst.Equals(fi) || sfi.Equals(st) || sfi.Equals(fi) {
					onChain = true
				}
			}
			if onChain && !alreadySelected {
				gw.MakeSelectedEntity(e.H)
				newlySelected++
				didSomething = true
			}
		}
		if !didSomething {
			break
		}
	}
	gw.Invalidate(false)
	ss.ScheduleShowTW()
	if newlySelected == 0 {
		ss.Error("No additional entities share endpoints with the selected entities.")
	}
}

// rotateImported90 runs the Edit menu's cmdRotate90.
func (gw *graphicsWindow) rotateImported90() {
	ss := gw.ss
	sk := gw.sk()

	gw.GroupSelection()
	var e *core.Entity
	if gw.gs.n == 1 && gw.gs.points == 1 {
		e = sk.Entity(gw.gs.point[0])
	} else if gw.gs.n == 1 && gw.gs.entities == 1 {
		e = sk.Entity(gw.gs.entity[0])
	}
	gw.ClearSelection()

	hg := gw.activeGroupH()
	if e != nil {
		hg = e.Group
	}
	g := sk.Group(hg)
	if g.Type != sketch.GroupLinked {
		ss.Error("To use this command, select a point or other " +
			"entity from an linked part, or make a link " +
			"group the active group.")
		return
	}

	ss.UndoRemember()
	// Rotate by ninety degrees about the coordinate axis closest to
	// the screen normal.
	norm := gw.view.ProjRight.Cross(gw.view.ProjUp)
	norm = norm.ClosestOrtho()
	norm = norm.WithMagnitude(1)
	qaa := geom.QuaternionFromAxisAngle(norm, math.Pi/2)

	g.TransformImportedBy(sk, geom.Vector{}, qaa)

	// and regenerate as necessary.
	sk.MarkGroupDirty(hg, false)
}

// lineUpDimensions runs the Edit menu's cmdLineUpDimensions.
func (gw *graphicsWindow) lineUpDimensions() {
	ss := gw.ss
	var picked []core.HConstraint
	for _, s := range gw.selection {
		if s.Constraint.V != 0 {
			picked = append(picked, s.Constraint)
		}
	}
	if err := ss.SK.UndoRememberFor(func() error { return ss.SK.LineUpDimensions(picked) }); err != nil {
		ss.Error("Can't line up the dimensions: %s.\n\n"+
			"Select the labels of distances, first the one that stands where the others are to.", err)
		return
	}
	gw.ClearSelection()
	gw.Invalidate(false)
}

// snapSelectionToGrid runs the Edit menu's cmdSnapToGrid.
func (gw *graphicsWindow) snapSelectionToGrid() {
	ss := gw.ss
	sk := gw.sk()

	if !gw.LockedInWorkplane() {
		ss.Error("No workplane is active. Activate a workplane " +
			"(with Sketch -> In Workplane) to define the plane " +
			"for the snap grid.")
		return
	}
	gw.GroupSelection()
	if gw.gs.points == 0 && gw.gs.constraintLabels == 0 {
		ss.Error("Can't snap these items to grid; select points, " +
			"text comments, or constraints with a label. " +
			"To snap a line, select its endpoints.")
		return
	}
	ss.UndoRemember()

	for i := range gw.selection {
		s := &gw.selection[i]
		if s.Entity.V != 0 {
			hp := s.Entity
			ep := sk.Entity(hp)
			if !ep.IsPoint() {
				continue
			}
			p := ep.PointGetNum(sk)
			ep.PointForceTo(sk, gw.SnapToGrid(p))
			gw.pending.points = append(gw.pending.points, hp)
			sk.MarkGroupDirty(ep.Group, false)
		} else if s.Constraint.V != 0 {
			c := sk.Constraint(s.Constraint)
			camera := gw.Camera()
			refs := gw.constraintReferencePoints(c, &camera)
			c.Disp.Offset = c.Disp.Offset.Plus(gw.SnapToGrid(refs[0]).Minus(refs[0]))
		}
	}
	// Regenerate, with these points marked as dragged so that they
	// get placed as close as possible to our snap grid.
	gw.ClearSelection()
}

// regenerateAll runs the Edit menu's cmdRegenAll.
func (gw *graphicsWindow) regenerateAll() {
	ss := gw.ss
	sk := gw.sk()

	sk.Images = nil
	if sk.ReloadAllLinked != nil {
		sk.ReloadAllLinked(sk)
	}
	ss.GenerateAll(sketch.GenerateUntilActive)
	ss.ScheduleShowTW()
}

// MenuSketch runs a Sketch menu command.
func (gw *graphicsWindow) MenuSketch(id Command) {
	ss := gw.ss
	var s string
	switch id {
	case cmdSelWorkplane:
		gw.sketchInWorkplane()
		return

	case cmdFreeIn3D:
		gw.sketchFreeIn3D()
		return

	case cmdTangentArc:
		gw.startTangentArc()
		return

	case cmdArc, cmdArcThrough:
		s = "click start of arc"
	case cmdArcCenter:
		s = "click center of arc"
	case cmdDatumPoint:
		s = "click to place datum point"
	case cmdLineSegment:
		s = "click first point of line segment"
	case cmdConstrSegment:
		s = "click first point of construction line segment"
	case cmdCubic:
		s = "click first point of cubic segment"
	case cmdCircle:
		s = "click center of circle"
	case cmdWorkplane:
		s = "click origin of workplane"
	case cmdRectangle:
		s = "click one corner of rectangle"
	case cmdTTFText:
		s = "click top left of text"
	case cmdImage:
		file, ok := ss.chooseLinkedImage()
		if !ok {
			return
		}
		gw.pending.filename = file
		s = "click top left of image"

	case cmdConstruction:
		gw.toggleConstruction()
		return

	case cmdSplitCurves:
		gw.SplitLinesOrCurves()
		return

	default:
		panic("ui: unexpected menu ID")
	}

	gw.pending.operation = pendingCommand
	gw.pending.command = id
	gw.pending.description = s
	ss.ScheduleShowTW()
	gw.Invalidate(false) // repaint toolbar
}

// sketchInWorkplane runs the Sketch menu's cmdSelWorkplane.
func (gw *graphicsWindow) sketchInWorkplane() {
	ss := gw.ss
	sk := gw.sk()

	gw.GroupSelection()
	g := sk.Group(gw.activeGroupH())

	switch {
	case gw.gs.n == 1 && gw.gs.workplanes == 1:
		// A user-selected workplane
		g.ActiveWorkplane = gw.gs.entity[0]
		gw.EnsureValidActives()
		ss.ScheduleShowTW()
	case g.Type == sketch.GroupDrawingWorkplane:
		// The group's default workplane
		g.ActiveWorkplane = g.H.Entity(0)
		ss.MessageAndRun(func() {
			// Align the view with the selected workplane
			gw.ClearSuper()
			gw.AnimateOntoWorkplane()
		}, "No workplane selected. Activating default workplane for this group.")
	default:
		ss.Error("No workplane is selected, and the active group does " +
			"not have a default workplane. Try selecting a " +
			"workplane, or activating a sketch-in-new-workplane " +
			"group.")
		// update checkboxes in the menus
		gw.EnsureValidActives()
	}
}

// sketchFreeIn3D runs the Sketch menu's cmdFreeIn3D.
func (gw *graphicsWindow) sketchFreeIn3D() {
	ss := gw.ss

	gw.SetWorkplaneFreeIn3d()
	gw.EnsureValidActives()
	ss.ScheduleShowTW()
	gw.Invalidate(false)
}

// startTangentArc runs the Sketch menu's cmdTangentArc.
func (gw *graphicsWindow) startTangentArc() {
	ss := gw.ss

	gw.GroupSelection()
	switch {
	case gw.gs.n > 0 && gw.gs.points == gw.gs.n:
		gw.MakeTangentArc()
	case gw.gs.n != 0:
		ss.Error("Bad selection for tangent arc at point. Select " +
			"the point of each corner to round, or select nothing to " +
			"set up arc parameters.")
	default:
		ss.TW.GoToScreen(screenTangentArc)
		gw.ForceTextWindowShown()
		ss.ScheduleShowTW()
		gw.Invalidate(false) // repaint toolbar
	}
}

// toggleConstruction runs the Sketch menu's cmdConstruction.
func (gw *graphicsWindow) toggleConstruction() {
	ss := gw.ss
	sk := gw.sk()

	// if we are drawing
	switch gw.pending.operation {
	case pendingDraggingNewPoint, pendingDraggingNewLinePoint, pendingDraggingNewArcPoint,
		pendingBendingNewArc, pendingDraggingNewArcStart, pendingDraggingNewArcEnd,
		pendingDraggingNewCubicPoint, pendingDraggingNewRadius:
		for _, hr := range gw.pending.requests {
			r := sk.Request(hr)
			r.Construction = !r.Construction
			sk.MarkGroupDirty(r.Group, false)
		}
		gw.Invalidate(false)
		return
	}
	gw.GroupSelection()
	if gw.gs.entities == 0 {
		ss.Error("No entities are selected. Select entities before " +
			"trying to toggle their construction state.")
		return
	}
	ss.UndoRemember()
	for _, he := range gw.gs.entity {
		if !he.IsFromRequest() {
			continue
		}
		r := sk.Request(he.Request())
		r.Construction = !r.Construction
		sk.MarkGroupDirty(r.Group, false)
	}
	gw.ClearSelection()
}

// ClearSuper cancels whatever is in progress and clears the selection.
func (gw *graphicsWindow) ClearSuper() {
	if gw.window != nil {
		gw.window.HideEditor()
	}
	gw.ClearPending(true)
	gw.ClearSelection()
	gw.hover.Clear()
	gw.EnsureValidActives()
}

// ToggleBool flips a show flag and does what it needs.
func (gw *graphicsWindow) ToggleBool(v *bool) {
	*v = !*v

	// The faces are shown as special stippling on the shaded triangle
	// mesh, so not meaningful to show them and hide the shaded.
	if !gw.showShaded {
		gw.showFaces = false
	}

	// If the mesh or edges were previously hidden, they haven't been
	// generated, and if we are going to show them, we need to generate
	// them first.
	sk := gw.sk()
	g := sk.Group(gw.activeGroupH())
	if *v && len(g.DisplayOutlines.Outlines) == 0 && (v == &gw.show.Edges || v == &gw.show.Outlines) {
		gw.ss.GenerateAll(sketch.GenerateUntilActive)
	}

	if v == &gw.showFaces {
		if g.Type == sketch.GroupDrawingWorkplane || g.Type == sketch.GroupDrawing3D {
			gw.showFacesDrawing = gw.showFaces
		} else {
			gw.showFacesNonDrawing = gw.showFaces
		}
	}

	gw.Invalidate(true)
	gw.ss.ScheduleShowTW()
	gw.refreshShowMenu()
}

// SuggestConstraint suggests a constraint for a new line, arc or
// circle, the request, as it is drawn (sketch.SuggestConstraint), in
// the active group, when automatic constraints are on. Lines and arcs
// get one only locked in a workplane.
func (gw *graphicsWindow) SuggestConstraint(request core.HRequest) (sketch.Suggestion, bool) {
	if !gw.ss.AutomaticLineConstraints {
		return sketch.Suggestion{}, false
	}
	wp := core.HEntity{}
	if gw.LockedInWorkplane() {
		wp = gw.ActiveWorkplane()
	}
	return gw.sk().SuggestConstraint(request, wp, gw.activeGroupH())
}

// suggestFor sets the pending suggestion for the arc or circle of
// request being drawn; none while Ctrl is held.
func (gw *graphicsWindow) suggestFor(request core.HRequest, ctrlDown bool) {
	if ctrlDown {
		gw.pending.hasSuggestion = false
		return
	}
	gw.pending.suggestion, gw.pending.hasSuggestion = gw.SuggestConstraint(request)
}

// applySuggestion adds the suggested constraint, unless it would be
// redundant.
func (gw *graphicsWindow) applySuggestion(s sketch.Suggestion) {
	gw.sk().ApplySuggestion(s)
}

// Camera is the camera for the current view and window.
func (gw *graphicsWindow) Camera() render.Camera {
	var c render.Camera
	if gw.window != nil && !gw.ss.Windowless {
		c.Width, c.Height = gw.window.ContentSize()
		c.PixelRatio = gw.window.DevicePixelRatio()
		c.GridFit = gw.window.DevicePixelRatio() == 1
	} else {
		c.Width = 297.0 // A4? Whatever...
		c.Height = 210.0
		c.PixelRatio = 1.0
		c.GridFit = c.PixelRatio == 1.0
	}
	c.Offset = gw.view.Offset
	c.ProjUp = gw.view.ProjUp
	c.ProjRight = gw.view.ProjRight
	c.Scale = gw.view.Scale
	c.Tangent = gw.ss.CameraTangent()
	return c
}

// Lighting is the lighting from the settings.
func (gw *graphicsWindow) Lighting() render.Lighting {
	ss := gw.ss
	return gw.canvasColors().lit(render.Lighting{
		BackgroundColor:  gw.background(),
		AmbientIntensity: ss.AmbientIntensity,
		LightIntensity:   ss.LightIntensity,
		LightDirection:   ss.LightDir,
		Shaded:           ss.Shaded,
	})
}

// ProjectPoint is p on the screen, in pixels from the centre.
func (gw *graphicsWindow) ProjectPoint(p geom.Vector) geom.Point2d {
	gw.view.Tangent = gw.ss.CameraTangent()
	return gw.view.ProjectPoint(p)
}

// ProjectPoint3 is p in screen pixels, depth included.
func (gw *graphicsWindow) ProjectPoint3(p geom.Vector) geom.Vector {
	gw.view.Tangent = gw.ss.CameraTangent()
	return gw.view.ProjectPoint3(p)
}

// UnProjectPoint is the point in the plane through the offset that
// projects to p.
func (gw *graphicsWindow) UnProjectPoint(p geom.Point2d) geom.Vector {
	return gw.view.UnProjectPoint(p)
}

// NormalizeProjectionVectors keeps the view orthonormal.
func (gw *graphicsWindow) NormalizeProjectionVectors() {
	gw.view.NormalizeProjectionVectors()
}

// Invalidate asks for a repaint; clearPersistent also redraws the
// things that don't change with the view.
func (gw *graphicsWindow) Invalidate(clearPersistent bool) {
	if gw.window != nil {
		if clearPersistent {
			gw.persistentDirty = true
		}
		gw.window.Invalidate()
	}
	gw.refreshEnabled()
}
