package ui

import (
	"path/filepath"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/persist/link"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/ttf"
)

// Init loads the settings, makes a new file and opens the windows.
func (ss *Application) Init() {
	ss.LoadSettings()
	// Before the windows are made, which take the platform's look.
	if host, ok := ss.Platform.(platform.ThemeHost); ok {
		host.OnDesktopTheme(ss.FollowDesktopTheme)
	}
	ss.applyTheme()
	// The platform's fonts, for the sketches the application edits and,
	// through the default, for the linked parts read outside them; a
	// platform with none, as the headless one in tests, keeps the
	// default as it is, and so does one with the default's files, as a
	// test's that set them first, so that applications made side by
	// side don't write it.
	if files := ss.Platform.FontFiles(); len(files) > 0 && !slices.Equal(files, ttf.DefaultFonts.Files()) {
		ss.fonts = ttf.NewFontList(files)
		ttf.DefaultFonts = ss.fonts
	} else {
		ss.fonts = ttf.DefaultFonts
	}

	ss.refreshTimer = ss.Platform.CreateTimer()
	ss.refreshTimer.SetOnTimeout(ss.Refresh)

	ss.autosaveTimer = ss.Platform.CreateTimer()
	ss.autosaveTimer.SetOnTimeout(ss.Autosave)

	// The default styles (colors, line widths, etc.) are also stored in
	// the configuration file, but we will automatically load those as we
	// need them.

	ss.ScheduleAutosave()

	ss.linkCheckTimer = ss.Platform.CreateTimer()
	ss.linkCheckTimer.SetOnTimeout(ss.checkLinksOnDisk)
	ss.linkCheckTimer.RunAfter(linkCheckMs)

	ss.NewFile()
	ss.AfterNewFile()

	if ss.TW.window != nil && ss.GW.window != nil {
		ss.placeWindows()
		ss.TW.window.ThawPosition(ss.Settings, "TextWindow")
		ss.GW.window.ThawPosition(ss.Settings, "GraphicsWindow")
		ss.TW.window.SetVisible(true)
		ss.GW.window.SetVisible(true)
		ss.GW.window.Focus()
	}

	// The command-line tool has no drawing on screen to offer.
	if ss.AgentAllowed && !ss.Windowless {
		if err := ss.AllowAgent(true); err != nil {
			ss.Error("AI connections can't be allowed: %v", err)
		}
	}
}

// appHooks is what the sketch tells the application and asks of it.
type appHooks struct{ ss *Application }

func (h appHooks) Message(msg string)   { h.ss.Message("%s", msg) }
func (h appHooks) ScheduleGenerateAll() { h.ss.onScheduleGenerateAll() }
func (h appHooks) Generated(requests, constraints, groups int) {
	h.ss.onGenerated(requests, constraints, groups)
}

// RegenerateAfterDelete clears the selection and the editors that could
// refer to the deleted requests, then regenerates.
func (h appHooks) RegenerateAfterDelete() bool {
	h.ss.GW.regenerateAfterDelete()
	return true
}

// ClearAfterDelete clears the selection and the editors that could
// refer to the deleted constraints; the regeneration is scheduled.
func (h appHooks) ClearAfterDelete()            { h.ss.GW.clearAfterDelete() }
func (h appHooks) DraggedParams() []core.HParam { return h.ss.MarkDraggedParams() }

// Dragging reports whether a point or a normal is being dragged: the
// display of an assembly of linked parts is then made from their own
// meshes moved, and made again as ever when the drag ends
// (sketch.DragWatcher).
func (h appHooks) Dragging() bool {
	op := h.ss.GW.pending.operation
	return op == pendingDraggingPoints || op == pendingDraggingNormal
}

// Cancel never stops a regeneration on the interface's thread; it is
// asked between groups, where a platform with no thread but the loop's
// (a browser page) is let to draw and show progress.
func (h appHooks) Cancel() bool {
	if y, ok := h.ss.Platform.(platform.Yielder); ok {
		y.Yield()
	}
	return false
}

// KernelPace lets a platform with no thread but the loop's (a browser
// page) draw and show progress inside a group's Boolean too, not only
// between groups; elsewhere the Booleans run at once and pace nothing.
func (h appHooks) KernelPace() func() {
	if y, ok := h.ss.Platform.(platform.Yielder); ok {
		return y.Yield
	}
	return nil
}

// setSketch makes sk the sketch the application edits, wired to the
// view, the show flags and the event loop.
func (ss *Application) setSketch(sk *sketch.Sketch) {
	if ss.SK != nil && ss.SK != sk {
		sk.Follow(ss.SK)
		if sj := &ss.shellJobs; sj.job != nil {
			sj.job.Cancel()
			sj.job = nil
		}
	}
	ss.SK = sk
	sk.Fonts = ss.fonts
	sk.Settings = ss.Settings
	ss.ViewUnits = sk.Units
	sk.View = &ss.GW.view
	sk.Show = &ss.GW.show
	sk.Hooks = appHooks{ss}
	sk.ReloadAllLinked = func(sk *sketch.Sketch) { link.ReloadAll(sk, ss.SaveFile, ss.linkOptions(false)) }
	sk.ReloadLinked = func(sk *sketch.Sketch, hgs []core.HGroup) {
		o := ss.linkOptions(false)
		o.Only = hgs
		link.ReloadAll(sk, ss.SaveFile, o)
	}
	sk.ReadLinkedModel = func(sk *sketch.Sketch, g *sketch.Group) *sketch.Sketch {
		return link.ReadLinkedModel(sk, ss.SaveFile, g)
	}
	ss.pixmaps = nil
	ss.applyEngineSettings()
}

// NewFile starts a new sketch.
func (ss *Application) NewFile() {
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.Units = ss.DefaultUnits
	ss.setSketch(sk)
}

// AfterNewFile generates a new or loaded sketch and resets the windows
// to it.
func (ss *Application) AfterNewFile() {
	// Clear out the traced points, which are no longer valid
	ss.GW.traced = nil
	// and the naked edges
	ss.GW.nakedEdges.Clear()
	ss.GW.clearClearanceMarks()

	// Quit export mode
	ss.GW.justExported.Draw = false
	ss.GW.centerOfMass.Draw = false
	ss.ExportMode = false

	// GenerateAll() expects the view to be valid, because it uses that
	// to fill in default values for extrusion depths etc.
	ss.GW.view.Offset = geom.Vector{}
	ss.GW.view.ProjRight = geom.Vector{X: 1}
	ss.GW.view.ProjUp = geom.Vector{Y: 1}

	// Where the file's own solid is shown, the model's are made behind it.
	later := ss.SK.ShowsSaved()
	if later {
		ss.SK.DeferShells = true
	}
	ss.GenerateAll(sketch.GenerateAll)
	if later {
		ss.SK.DeferShells = false
	}

	ss.GW.Init()
	ss.TW.Init()

	ss.SK.Unsaved = false
	ss.ScriptHost().replaced()

	ss.GW.ZoomToFit(false, false)

	// Create all the default styles; they'll get created on the fly
	// anyways, but can't hurt to do it now.
	ss.SK.CreateAllDefaultStyles()

	if later {
		ss.startShellJob()
	}
	ss.UpdateWindowTitles()
}

// UpdateWindowTitles names the file in the window title.
func (ss *Application) UpdateWindowTitles() {
	if ss.GW.window == nil || ss.TW.window == nil {
		return
	}
	making := ""
	if ss.SK != nil && ss.SK.AnyShellsStale() {
		making = " (making the solid; Esc stops)"
		if ss.SK.ShowsSaved() {
			making = " (making the solid)"
		}
	}
	ss.TW.window.SetTitle("Property Browser" + making)
	if !ss.textWindowDocked() {
		making = ""
	}
	// A docked property browser has no title of its own to say it in.
	switch {
	case ss.SaveFile == "":
		ss.GW.window.SetTitle("(new sketch)" + making)
	case making != "" || !ss.GW.window.SetTitleForFilename(ss.SaveFile):
		if ss.ShowFullFilePath {
			ss.GW.window.SetTitle(ss.SaveFile + making)
		} else {
			ss.GW.window.SetTitle(filepath.Base(ss.SaveFile) + making)
		}
	}
}

// MarkDraggedParams lists the params of what the graphics window is
// dragging: its pending points, circle and normal, and the measure of a
// handle.
func (ss *Application) MarkDraggedParams() []core.HParam {
	sk := ss.SK
	pd := &ss.GW.pending
	var dragged []core.HParam
	for i := -1; i < len(pd.points); i++ {
		hp := pd.point
		if i >= 0 {
			hp = pd.points[i]
		}
		if hp.V == 0 {
			continue
		}
		// The pending point could be one in a group that has not yet
		// been processed, in which case the lookup will fail; but
		// that's not an error.
		if pt := sk.Entity(hp); pt != nil {
			switch pt.Type {
			case core.EntityPointNTrans, core.EntityPointIn3D, core.EntityPointNRotAxisTrans:
				dragged = append(dragged, pt.Param[0], pt.Param[1], pt.Param[2])
			case core.EntityPointIn2D:
				dragged = append(dragged, pt.Param[0], pt.Param[1])
			}
		}
	}
	if pd.operation == pendingDraggingHandle && ss.GW.handle.watch != nil {
		if g := sk.Group(ss.GW.handle.watch.group); g != nil {
			dragged = append(dragged, g.MeasureParams()...)
		}
	}
	if pd.circle.V != 0 {
		if circ := sk.Entity(pd.circle); circ != nil {
			if circ.Type == core.EntityArcOfCircle {
				// An arc's radius is where its points are.
				for _, hp := range circ.Point[:3] {
					dragged = append(dragged, sk.MustEntity(hp).Param[:2]...)
				}
			} else if dist := sk.MustEntity(circ.Distance); dist.Type == core.EntityDistance {
				dragged = append(dragged, dist.Param[0])
			}
		}
	}
	if pd.normal.V != 0 {
		if norm := sk.Entity(pd.normal); norm != nil && norm.Type == core.EntityNormalIn3D {
			dragged = append(dragged, norm.Param[0], norm.Param[1], norm.Param[2], norm.Param[3])
		}
	}
	return dragged
}

// onGenerated is the user interface's part of the end of a
// regeneration.
func (ss *Application) onGenerated(requests, constraints, groups int) {
	sk := ss.SK
	ss.GW.addToTraces(sk)

	ss.GW.Invalidate(false)

	// Remove nonexistent selection items, for same reason we waited till
	// the end to put up a dialog box.
	ss.GW.ClearNonexistentSelectionItems()

	if requests > 0 || constraints > 0 || groups > 0 {
		// All sorts of interesting things could have happened; for
		// example, the active group or active workplane could have been
		// deleted. So clear all that out.
		if groups > 0 {
			ss.TW.ClearSuper()
		}
		ss.ScheduleShowTW()
		ss.GW.ClearSuper()
	}
}
