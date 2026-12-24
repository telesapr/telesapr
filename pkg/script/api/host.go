// Package api is what a script sees of a sketch: a Doc and the groups,
// requests, entities, constraints and parameters in it. Those are held
// by handle, so they stay valid when the sketch regenerates, and are
// looked up again at every call; a Doc therefore always shows the
// drawing as it is.
//
// The calls are where the window's commands are. What changes a
// drawing is in a field of Doc for each menu, doc.Sketch.Line for
// Sketch > Line Segment, doc.Features.Extrude for Features > Extrude,
// and MenuCalls says which call each entry of the menu is. What only
// one kind of group has is on a view of it, g.AsFillet().SetRadius;
// g.History() and g.Analyze() hold what the Features > Move Group and
// Analyze commands do with a group.
//
// Lengths and coordinates are in millimetres, whatever the document's
// unit, and angles in degrees. Only text typed for a value, as the
// SetExpr methods take, is in the document's unit (View.Units), as it
// is in the user interface.
//
// A call that can't do what it was asked, because of what it was given
// or of the sketch's state, panics with an error; the interpreter
// reports it and goes on. What reads or writes files returns an error
// instead.
//
// The package is plain Go: a script that works can be compiled as it
// is.
package api

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/persist/link"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// ExportKind is what Export writes.
type ExportKind int

const (
	// ExportMesh is the triangle mesh of the solid (STL, OBJ, ...).
	ExportMesh ExportKind = iota
	// ExportView is the 2d view of the sketch (SVG, DXF, PDF, ...).
	ExportView
	// ExportWireframe is the 3d wireframe (DXF, STEP).
	ExportWireframe
	// ExportSurfaces is the exact surfaces of the solid (STEP).
	ExportSurfaces
	// ExportSection is the section of the solid by a plane (SVG, DXF,
	// PDF, ...): the section view's plane when it is on, and otherwise
	// the active workplane.
	ExportSection
	// ExportSelection is the selected lines, curves and edges of the
	// solid alone, as the view shows them (SVG, DXF, PDF, ...).
	ExportSelection
)

// Host owns a sketch on behalf of a Doc: it is the program around the
// sketch, with or without windows. All of it but Run must be called
// inside Run.
type Host interface {
	// Sketch is the sketch as it is now; it changes when a file loads.
	Sketch() *sketch.Sketch
	// Run runs fn on the goroutine that owns the sketch and waits for
	// it. A panic in fn is raised in the caller.
	Run(fn func())
	// Changing is called before each change to the sketch, so that the
	// first one in a script's step can be remembered for undo.
	Changing()
	// ChangingFor runs fn, which changes the sketch, or fails and leaves
	// it as it was. It is Changing before one that changes it; after one
	// that fails, the sketch has what there was to undo, to redo and to
	// save, and the step has changed nothing more.
	ChangingFor(fn func() error) error
	// Remembered says that a change remembered n states for undo
	// itself, as a menu command does: the first change of a script's
	// step keeps the first of them, a later one keeps none, so that
	// the step stays one step of undo and can be rolled back whole.
	Remembered(n int)
	// Regenerate regenerates what is dirty, now.
	Regenerate()
	// AddGroup adds g after the active group, activates it and
	// regenerates. seed, if not nil, is called once g has its handle
	// and before it is first regenerated, to give its parameters the
	// values its first solve starts from (SeedParam).
	AddGroup(g sketch.Group, seed func(sk *sketch.Sketch, hg core.HGroup)) core.HGroup
	// DeleteGroup deletes a group, and with it what depends on it.
	DeleteGroup(hg core.HGroup)
	// Activate makes a group the one that is worked in.
	Activate(hg core.HGroup)
	Undo() bool
	Redo() bool
	// Commands lists the menu's commands, "Menu > Entry", as RunCommand
	// takes them; none on a host without a window.
	Commands() []string
	// RunCommand runs a menu command by its label; an error on a host
	// with no window.
	RunCommand(label string) error
	// MmPerUnit is the size in mm of the unit lengths are shown in.
	MmPerUnit() float64
	Load(path string) error
	Save(path string) error
	Export(kind ExportKind, path string) error
	// Render draws the sketch, seen with right to the right and up
	// up and fitted to the picture, into a PNG file.
	Render(path string, width, height int, right, up geom.Vector) error
	// ExportDrawing writes the drawing d of the model to a vector file.
	ExportDrawing(path string, d *sketch.Drawing) error
	// MeasureDrawing measures the drawing's dimensions.
	MeasureDrawing(d *sketch.Drawing) ([]float64, []error)
	// ShowDrawingSheet shows the drawing sheet in the window in place of
	// the model, or the model again; an error with no window.
	ShowDrawingSheet(show bool) error
	// DrawingSheetShown reports whether the window shows the sheet.
	DrawingSheetShown() bool
	// Selection is what is selected in the user interface, if any.
	Selection() []sketch.Selection
	Select(sel []sketch.Selection)
	// Hovered is what the mouse is over in the user interface, if
	// anything.
	Hovered() sketch.Selection
	// SetChordTolerance sets how closely meshes follow curves, as a
	// percentage of the model's size: for the application, its setting,
	// as Configuration sets it, which it gives every sketch it
	// regenerates; for a bare sketch, the sketch's own.
	SetChordTolerance(pct float64)
	// SetMaxSegments sets the most pieces a curve is cut into for
	// display and meshes, as Configuration sets it.
	SetMaxSegments(n int)
	// SetCheckClosedContour sets whether a sketch's closed loops are
	// checked for crossing themselves, as Configuration sets it.
	SetCheckClosedContour(on bool)
	// ExportOptions are the export settings, as Configuration shows
	// them.
	ExportOptions() ExportOptions
	// SetExportOptions sets them, the options already checked.
	SetExportOptions(o ExportOptions)
}

// errUnsupported is what a sketch without a program around it answers
// to what only the program can do.
var errUnsupported = errors.New("not available for a sketch opened without the application")

// SketchHost is a Host for a bare sketch, with no user interface: what
// Open and New make outside the application.
type SketchHost struct {
	sk       *sketch.Sketch
	saveFile string
	changed  bool
	// wasUnsaved is whether the sketch had changes that weren't saved
	// before the step's first change, or that state wasn't saved since:
	// what Rollback leaves it with.
	wasUnsaved bool
	// forgot is whether the step let go changes that weren't saved
	// (ForgetChanges), which Rollback brings back.
	forgot bool
	// runs counts the changes made in Run (RunChanges), and depth is
	// how deep Run calls are nested.
	runs  uint64
	depth int
	// export is the export options, nil until set: the settings
	// store's, which has the defaults.
	export *ExportOptions
}

var _ Host = (*SketchHost)(nil)

// NewSketchHost hosts sk, which was loaded from or will be saved to
// saveFile ("" for none).
func NewSketchHost(sk *sketch.Sketch, saveFile string) *SketchHost {
	h := &SketchHost{sk: sk, saveFile: saveFile}
	h.adopt(sk)
	return h
}

func (h *SketchHost) adopt(sk *sketch.Sketch) {
	if h.sk != nil && h.sk != sk {
		sk.Follow(h.sk)
	}
	h.sk = sk
	sk.ReloadAllLinked = func(sk *sketch.Sketch) { link.ReloadAllLinked(sk, h.saveFile) }
	sk.ReloadLinked = func(sk *sketch.Sketch, hgs []core.HGroup) {
		link.ReloadAll(sk, h.saveFile, link.Options{Only: hgs})
	}
	sk.ReadLinkedModel = func(sk *sketch.Sketch, g *sketch.Group) *sketch.Sketch {
		return link.ReadLinkedModel(sk, h.saveFile, g)
	}
	sk.GenerateAll()
	sk.Active = sk.ActiveGroup()
	if g := sk.Group(sk.Active); g != nil && g.Type == sketch.GroupDrawingWorkplane &&
		g.ActiveWorkplane.V == 0 {
		g.ActiveWorkplane = g.H.Entity(0)
	}
	sk.Unsaved = false
}

// Sketch is the hosted sketch.
func (h *SketchHost) Sketch() *sketch.Sketch { return h.sk }

// Run runs fn at once: a bare sketch has no goroutine of its own.
func (h *SketchHost) Run(fn func()) {
	if h.depth > 0 {
		fn()
		return
	}
	h.depth++
	from := h.sk.Revision().Change
	defer func() {
		h.depth--
		h.runs += h.sk.Revision().Change - from
	}()
	fn()
}

// RunChanges is how far the sketch's revision (sketch.Revision) moved
// inside Run calls: the changes scripts made, told from those made
// between them by whoever else holds the sketch. It is read inside Run.
func (h *SketchHost) RunChanges() uint64 { return h.runs }

// BeginEval starts a step of a script: its first change is remembered
// for undo.
func (h *SketchHost) BeginEval() { h.changed, h.forgot = false, false }

// EndEval ends a step of a script: what it changed is regenerated.
func (h *SketchHost) EndEval() { h.Regenerate() }

// Changing remembers the sketch for undo before the first change of
// a script's step.
func (h *SketchHost) Changing() {
	if !h.changed {
		h.changed, h.wasUnsaved = true, h.sk.Unsaved || h.forgot
		h.sk.UndoRemember()
		return
	}
	// The step's undo state was remembered at its first change; a
	// reader of the revision is to know of this one too.
	h.sk.NoteChange()
}

// ChangingFor is Changing for a fn that leaves the sketch as it was when
// it fails.
func (h *SketchHost) ChangingFor(fn func() error) error {
	changed, undo, redo, unsaved := h.changed, h.sk.Undo, h.sk.Redo, h.sk.Unsaved
	h.Changing()
	err := fn()
	if err != nil {
		h.changed, h.sk.Undo, h.sk.Redo, h.sk.Unsaved = changed, undo, redo, unsaved
	}
	return err
}

// Remembered folds the n steps of undo a change remembered itself into
// the script's step: the first of them is the step if the step has
// none yet.
func (h *SketchHost) Remembered(n int) {
	if n <= 0 {
		return
	}
	if !h.changed {
		// The change has been made: whether there were others is gone.
		h.changed, h.wasUnsaved = true, true
		n--
	}
	h.sk.UndoDropNewest(n)
}

// Rollback takes back what the script's last step changed, for good:
// it can't be done again as what Undo takes back can. It is false if
// the step changed nothing. A sketch that was saved before the step is
// so again, and one whose changes the step let go has them again.
func (h *SketchHost) Rollback() bool {
	if h.forgot {
		h.sk.Unsaved = true
	}
	if !h.changed {
		return false
	}
	h.changed = false
	if !h.sk.UndoUndo() {
		return false
	}
	h.sk.UndoClearStack(&h.sk.Redo)
	h.sk.Unsaved = h.wasUnsaved
	return true
}

// Regenerate regenerates what is dirty.
func (h *SketchHost) Regenerate() { h.sk.Refresh() }

// AddGroup adds g after the active group, activates it, and
// regenerates it and what follows it, a group that makes a solid at the
// next read; seed is as for Host.AddGroup.
func (h *SketchHost) AddGroup(g sketch.Group, seed func(sk *sketch.Sketch, hg core.HGroup)) core.HGroup {
	sk := h.sk
	hg := sk.AddGroupAfterActive(g)
	if seed != nil {
		seed(sk, hg)
	}
	gg := sk.Group(hg)
	if gg.Type == sketch.GroupLinked && sk.ReloadAllLinked != nil {
		sk.ReloadAllLinked(sk)
	}
	sk.Active = hg
	if gg.IsMeshGroup() {
		// Made at the next read, so that what a script sets on it
		// first, as the combine mode, is made once.
		sk.ScheduleAdded(hg)
		return hg
	}
	sk.GenerateAdded(hg)
	gg = sk.Group(hg)
	if gg != nil && gg.Type == sketch.GroupDrawingWorkplane {
		gg.ActiveWorkplane = gg.H.Entity(0)
	}
	return hg
}

// DeleteGroup deletes a group, and regenerates. When the active group
// goes, with it or as it used it, the last group before it that is
// left is made active.
func (h *SketchHost) DeleteGroup(hg core.HGroup) {
	sk := h.sk
	order := slices.Clone(sk.GroupOrder)
	was := sk.Active
	if hg == sk.Active {
		if prev := sk.Group(hg).PreviousGroup(sk); prev != nil {
			sk.Active = prev.H
		}
	}
	for i := range sk.Groups {
		if sk.Groups[i].H == hg {
			sk.Groups = append(sk.Groups[:i], sk.Groups[i+1:]...)
			break
		}
	}
	sk.GenerateAll()
	sk.ActivateSurvivor(order, was)
}

// Activate makes a group the active one.
func (h *SketchHost) Activate(hg core.HGroup) {
	h.sk.Active = hg
	// Only the group itself is made again, as the window's activation
	// does: the groups after it keep what they were made as until a
	// change before them, so that one left as before
	// (Sketch.LeftAsBefore) is one a change left so.
	h.sk.MarkGroupDirty(hg, true)
}

// Undo takes back the last step, and reports whether there was one.
func (h *SketchHost) Undo() bool {
	// What the script's step did so far is gone with it.
	h.changed = false
	if !h.sk.UndoUndo() {
		return false
	}
	h.sk.Unsaved = true // It is not what was saved last.
	return true
}

// Redo does again the last step undone, and reports whether there was
// one.
func (h *SketchHost) Redo() bool {
	h.changed = false
	if !h.sk.UndoRedo() {
		return false
	}
	h.sk.Unsaved = true
	return true
}

// MmPerUnit is 1: with no interface, lengths are shown in mm.
func (h *SketchHost) MmPerUnit() float64 { return h.sk.Units.MmPer() }

// Load replaces the sketch by the one in a .tlspr file.
func (h *SketchHost) Load(path string) error {
	doc, err := loadModel(path)
	if err != nil {
		return err
	}
	h.saveFile = path
	h.adopt(doc.Sketch)
	h.forgot = false
	return nil
}

// ForgetChanges lets the sketch's unsaved changes go
// (FileMenu.ForgetChanges).
func (h *SketchHost) ForgetChanges() {
	h.forgot = h.forgot || h.sk.Unsaved
	h.sk.Unsaved = false
}

// loadModel opens a .tlspr file. A .slvs file is refused, since it is
// imported, and so is a file with parts this version doesn't know,
// which a save would lose.
func loadModel(path string) (*tlspr.Document, error) {
	if strings.EqualFold(filepath.Ext(path), ".slvs") {
		return nil, fmt.Errorf("%s is a SolveSpace model; convert it with Import first", path)
	}
	doc, err := tlspr.LoadFile(path)
	if err != nil {
		return nil, err
	}
	if len(doc.Warnings) > 0 {
		var b strings.Builder
		for _, w := range doc.Warnings {
			b.WriteString("\n  ")
			b.WriteString(w.Error())
		}
		return nil, fmt.Errorf("%s has parts this version doesn't know, which a save would lose:%s", path, b.String())
	}
	return doc, nil
}

// checkSavePath refuses to save anywhere but a .tlspr file.
func checkSavePath(path string) error {
	switch ext := filepath.Ext(path); {
	case strings.EqualFold(ext, "."+tlspr.Extension), strings.EqualFold(ext, "."+tlspr.PackedExtension):
		return nil
	case strings.EqualFold(ext, ".slvs"):
		return fmt.Errorf("can't save %s: TeleSAPR doesn't write SolveSpace models; save as .%s", path, tlspr.Extension)
	default:
		return fmt.Errorf("can't save %s: a sketch is saved as a .%s file", path, tlspr.Extension)
	}
}

// Save writes the sketch to a .tlspr file, its links made relative to
// it.
func (h *SketchHost) Save(path string) error {
	if err := checkSavePath(path); err != nil {
		return err
	}
	h.sk.GenerateAll()
	err := tlspr.SaveFile(h.sk, h.saveFile, path, tlspr.Options{})
	if le, ok := errors.AsType[*tlspr.LinkError](err); ok {
		return fmt.Errorf("the sketch links '%s', so it can only be saved on the same volume", le.Link)
	}
	if err != nil {
		return err
	}
	h.saveFile = path
	h.sk.Unsaved = false
	// The file has what the step did so far, and what it let go.
	h.wasUnsaved, h.forgot = true, false
	return nil
}

// Export writes the mesh as STL, 3MF or glTF; the other formats need
// the application around the sketch.
func (h *SketchHost) Export(kind ExportKind, path string) error {
	if ext := filepath.Ext(path); kind != ExportMesh || !slices.ContainsFunc([]string{".stl", ".3mf", ".glb"}, func(e string) bool { return strings.EqualFold(ext, e) }) {
		return fmt.Errorf("export of %s: %w", filepath.Base(path), errUnsupported)
	}
	o := h.ExportOptions()
	return h.sk.ExportMeshTo(path, sketch.ExportSettings{ChordTol: o.ChordTol, MaxSegments: o.MaxSegments, Scale: o.Scale, AngleTol: o.AngleTol, Strict: o.StrictMesh})
}

// ExportOptions are the options set, or those of the settings store.
func (h *SketchHost) ExportOptions() ExportOptions {
	if h.export != nil {
		return *h.export
	}
	return thawExportOptions(h.sk.SettingsStore())
}

// SetExportOptions keeps the options; only the mesh export reads them.
func (h *SketchHost) SetExportOptions(o ExportOptions) { h.export = &o }

// SetMaxSegments sets the sketch's own.
func (h *SketchHost) SetMaxSegments(n int) { h.sk.MaxSegments = n }

// SetCheckClosedContour sets the sketch's own.
func (h *SketchHost) SetCheckClosedContour(on bool) { h.sk.CheckClosedContour = on }

// ExportDrawing fails: drawing needs the application around the
// sketch, or telesapr-cli export-drawing.
func (h *SketchHost) ExportDrawing(path string, _ *sketch.Drawing) error {
	return fmt.Errorf("drawing %s: %w", filepath.Base(path), errUnsupported)
}

// ShowDrawingSheet fails: there is no window to show the sheet in.
func (h *SketchHost) ShowDrawingSheet(bool) error {
	return fmt.Errorf("showing the drawing sheet: %w", errUnsupported)
}

// DrawingSheetShown is false: there is no window.
func (h *SketchHost) DrawingSheetShown() bool { return false }

// MeasureDrawing fails for each dimension, for the same reason.
func (h *SketchHost) MeasureDrawing(d *sketch.Drawing) ([]float64, []error) {
	errs := make([]error, len(d.Dimensions))
	for i := range errs {
		errs[i] = fmt.Errorf("drawing: %w", errUnsupported)
	}
	return make([]float64, len(d.Dimensions)), errs
}

// Render fails: drawing needs the application around the sketch.
func (h *SketchHost) Render(path string, _, _ int, _, _ geom.Vector) error {
	return fmt.Errorf("picture %s: %w", filepath.Base(path), errUnsupported)
}

// Selection is nothing: there is no interface to select in.
func (h *SketchHost) Selection() []sketch.Selection { return nil }

// Select does nothing, for the same reason.
func (h *SketchHost) Select([]sketch.Selection) {}

// Hovered is nothing, for the same reason.
func (h *SketchHost) Hovered() sketch.Selection { return sketch.Selection{} }

// SetChordTolerance sets the sketch's chord tolerance. The linked
// solids are read again at it: a solid keeps the tolerance it was
// read at.
func (h *SketchHost) SetChordTolerance(pct float64) {
	was := h.sk.ChordTolPercent()
	h.sk.ChordTolPct = pct
	if h.sk.ChordTolPercent() != was && h.sk.ReloadAllLinked != nil {
		h.sk.ReloadAllLinked(h.sk)
	}
}

// Commands is empty: a sketch with no window has no menu.
func (h *SketchHost) Commands() []string { return nil }

// RunCommand is an error: a sketch with no window has no menu.
func (h *SketchHost) RunCommand(label string) error {
	return fmt.Errorf("no window to run %q in: commands need the application", label)
}

// FileNamer is a Host that knows the file its sketch was opened from or
// saved to, "" for none: what a link's relative path is relative to.
type FileNamer interface {
	FileName() string
}

// FileName is the file the sketch was opened from or saved to.
func (h *SketchHost) FileName() string { return h.saveFile }
