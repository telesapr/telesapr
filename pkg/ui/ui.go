package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// Command is a menu or toolbar command.
type Command uint32

const (
	cmdNone Command = 0
	// File
	cmdNew Command = 100 + iota - 1
	cmdOpen
	cmdOpenRecent
	cmdSave
	cmdSaveAs
	cmdExportImage
	cmdExportMesh
	cmdExportSurfaces
	cmdExportView
	cmdExportSection
	cmdExportSelection
	cmdLineUpDimensions
	cmdExportWireframe
	cmdImport
	cmdExit
	// View
	cmdZoomIn
	cmdZoomOut
	cmdZoomToFit
	cmdShowGrid
	cmdDimSolidModel
	cmdPerspectiveProj
	cmdExplodeSketch
	cmdOntoWorkplane
	cmdNearestOrtho
	cmdNearestIso
	cmdCenterView
	cmdPreviousGroup
	cmdNextGroup
	cmdShowToolbar
	cmdShowTextWnd
	cmdUnitsInches
	cmdUnitsFeetInches
	cmdUnitsMm
	cmdUnitsMeters
	cmdFullScreen
	// Edit
	cmdUndo
	cmdRedo
	cmdCut
	cmdCopy
	cmdPaste
	cmdPasteTransform
	cmdDelete
	cmdSelectChain
	cmdSelectAll
	cmdSnapToGrid
	cmdRotate90
	cmdUnselectAll
	cmdRegenAll
	cmdEditLineStyles
	cmdViewProjection
	cmdConfiguration
	// Request
	cmdSelWorkplane
	cmdFreeIn3D
	cmdDatumPoint
	cmdWorkplane
	cmdLineSegment
	cmdConstrSegment
	cmdCircle
	cmdArc
	cmdRectangle
	cmdCubic
	cmdTTFText
	cmdImage
	cmdSplitCurves
	cmdTangentArc
	cmdConstruction
	// Group
	cmdGroup3D
	cmdGroupWrkpl
	cmdGroupExtrude
	cmdGroupHelix
	cmdGroupLathe
	cmdGroupRevolve
	cmdGroupRot
	cmdGroupTrans
	cmdGroupLink
	cmdGroupRecent
	// Constrain
	cmdDistanceDia
	cmdRefDistance
	cmdMinDistance
	cmdMaxDistance
	cmdAngle
	cmdRefAngle
	cmdOtherAngle
	cmdReference
	cmdEqual
	cmdRatio
	cmdDifference
	cmdOnEntity
	cmdOnSegment
	cmdSymmetric
	cmdAtMidpoint
	cmdHorizontal
	cmdVertical
	cmdParallel
	cmdPerpendicular
	cmdOrientedSame
	cmdWhereDragged
	cmdComment
	// Analyze
	cmdVolume
	cmdArea
	cmdPerimeter
	cmdInterference
	cmdNakedEdges
	cmdShowDOF
	cmdCenterOfMass
	cmdTracePt
	cmdStopTracing
	cmdStepDim
	// Help
	cmdLocale
	cmdWebsite
	cmdGithub
	cmdAbout
	// Script
	cmdScriptConsole
	cmdScriptRun
	cmdScriptStop
	// Commands of this program's own, after the original ones so that
	// their numbers stay.
	cmdCheckSolid
	cmdRayCheck
	cmdGroupThread
	cmdParameters
	cmdFindCommand
	cmdMeasure
	cmdMoveGroupEarlier
	cmdMoveGroupLater
	cmdBrokenReferences
	cmdSectionView
	cmdGroupMirror
	cmdGroupChamfer
	cmdGroupSweep
	cmdGroupFillet
	cmdGroupLoft
	cmdGroupShell
	cmdScriptAgent
	cmdGroupPathPattern
	cmdBillOfMaterials
	cmdMotionStudy
	cmdMateConcentric
	cmdMateFlush
	cmdMateHinge
	cmdDrawingSheet
	cmdExportDrawing
	cmdMoveGroupToEnd
	cmdShowDrawingSheet
	cmdDraftSelectedSides
	cmdLoftGuides
	cmdShowWorkplanes
	cmdShowNormals
	cmdShowPoints
	cmdShowConstruction
	cmdShowReferences
	cmdShowComments
	cmdShowConstraintsAll
	cmdShowConstraintsDim
	cmdShowConstraintsNone
	cmdShowShaded
	cmdShowFaces
	cmdShowEdges
	cmdShowOutlines
	cmdShowMesh
	cmdShowOccludedInvisible
	cmdShowOccludedStippled
	cmdShowOccludedVisible
	cmdGroupSketchOnFace
	cmdGroupDependencies
	cmdMateScrew
	cmdGroupWrap
	cmdClearance
	cmdDatums
	cmdExportScript
	cmdMateHingeDriven
	cmdMateConcentricDriven
	cmdMateBall
	cmdMateCylindrical
	cmdMatePlanar
	cmdMateSlot
	cmdGroupLinkAtOrigin
	cmdFixPart
	cmdFreePart
	cmdDuplicatePart
	cmdOpenPart
	cmdExplodeParts
	cmdParts
	cmdArcThrough
	cmdArcCenter
	cmdGroupHole
	cmdMateGear
	cmdMateRack
	cmdDockTextWnd
	cmdThemeDark
	cmdThemeLight
	cmdThemeDesktop
)

// Pending is an operation to be completed by doing something with the
// mouse.
type Pending uint32

const (
	pendingNone Pending = iota
	pendingCommand
	pendingDraggingPoints
	pendingDraggingNewPoint
	pendingDraggingNewLinePoint
	pendingDraggingNewCubicPoint
	pendingDraggingNewArcPoint
	pendingDraggingConstraint
	pendingDraggingRadius
	pendingDraggingNormal
	pendingDraggingNewRadius
	pendingDraggingMarquee
	pendingBendingNewArc
	pendingDraggingNewArcStart
	pendingDraggingNewArcEnd
	pendingDraggingArc
	pendingDraggingHandle
)

// showConstraintMode says which constraints are drawn.
type showConstraintMode uint32

const (
	sCMNoShow showConstraintMode = iota
	sCMShowAll
	sCMShowDim
)

// DrawOccludedAs says how lines hidden by the solid are drawn.
type DrawOccludedAs uint32

const (
	occludedInvisible DrawOccludedAs = iota
	occludedStippled
	occludedVisible
)

// Selection is a selected or hovered entity or constraint.
type Selection struct {
	Tag        int
	Entity     core.HEntity
	Constraint core.HConstraint
	// Edge is an edge of the solid, by name, when its A is not zero.
	Edge topo.Name
	// Face is a face of the solid that no entity names, as a fillet's
	// or a Boolean tool's, by its identity (roadmap 14.1).
	Face srf.FaceID
	// Solid is the group whose running solid Edge or Face is of, when
	// it is not the active group's: a chamfer's edge picked from its
	// screen is of the solid before the chamfer. Zero for the active
	// group's.
	Solid core.HGroup
	// At is where on Edge or Face the mouse picked it, nil when it was
	// picked otherwise, as from a list: a datum on a face or an edge
	// neither flat nor round keeps the place (Datums.NameFaceAt).
	At *geom.Vector
	// Part is a linked part lit up whole, as its row in the list of
	// parts or the name on its link group's screen is hovered. Only the
	// hover has it: nothing selects a part, and IsEmpty leaves it out,
	// so a click in the view never acts on it.
	Part core.HGroup
	// Group is a group whose lines and curves are lit up, as its name
	// in the list of groups or on its screen is hovered; like Part, of
	// the hover alone.
	Group      core.HGroup
	Emphasized bool
}

// Equals compares what is selected.
func (s *Selection) Equals(b *Selection) bool {
	return s.Entity == b.Entity && s.Constraint == b.Constraint && s.Edge == b.Edge && s.Face == b.Face && s.Solid == b.Solid && s.Part == b.Part && s.Group == b.Group
}

// IsEmpty reports whether nothing is selected.
func (s *Selection) IsEmpty() bool {
	return s.Entity.V == 0 && s.Constraint.V == 0 && s.Edge.A == 0 && s.Face == 0
}

// Clear selects nothing.
func (s *Selection) Clear() {
	s.Entity, s.Constraint = core.HEntity{}, core.HConstraint{}
	s.Edge = topo.Name{}
	s.Face, s.Solid, s.At = 0, core.HGroup{}, nil
	s.Part, s.Group = core.HGroup{}, core.HGroup{}
	s.Emphasized = false
}

// Hover is a hovered item and how near the cursor it is.
type Hover struct {
	ZIndex    int
	Distance  float64
	Depth     float64
	Selection Selection
	// Hidden is a line behind a face of the solid where the mouse is
	// near it: a click picks the face rather than it.
	Hidden bool
}

// groupedSelection is the selection sorted by kind.
type groupedSelection struct {
	point      []core.HEntity
	entity     []core.HEntity
	anyNormal  []core.HEntity
	vector     []core.HEntity
	face       []core.HEntity
	constraint []core.HConstraint
	// solidEdge lists the edges of the solid selected, and solidFace
	// its faces that no entity names, which n does not count.
	solidEdge []topo.Name
	solidFace []srf.FaceID

	points           int
	entities         int
	workplanes       int
	faces            int
	lineSegments     int
	circlesOrArcs    int
	arcs             int
	cubics           int
	periodicCubics   int
	anyNormals       int
	vectors          int
	constraints      int
	stylables        int
	constraintLabels int
	withEndpoints    int
	n                int
}

// pendingState is the operation in progress: the command chosen, or the
// drag.
type pendingState struct {
	operation Pending
	command   Command

	request    core.HRequest
	point      core.HEntity
	points     []core.HEntity
	requests   []core.HRequest
	circle     core.HEntity
	normal     core.HEntity
	constraint core.HConstraint

	// arcFirst is the point of the arc being drawn that was clicked
	// first, which is its start or its end as it goes one way or the
	// other (sketch.ShapeArc), and arcClockwise the way it goes about its
	// normal, where the mouse chooses that; arcTurn is the angle from its
	// start the mouse was at last.
	arcFirst     core.HEntity
	arcClockwise bool
	arcTurn      float64

	description string
	filename    string

	hasSuggestion bool
	suggestion    sketch.Suggestion
}

// graphicsWindow is the window with the model and the toolbar.
type graphicsWindow struct {
	// waiting is the command that waits for its selection (waiting.go).
	waiting waitingState

	// handle is the arrow at the active group's measure (handle.go).
	handle handleState

	// What the window draws beside the sketch: the points being
	// traced and their paths (tracepoints.go), the naked edges Analyze found, the line a drag
	// with Ctrl shows, where an export's origin was, and the centre of
	// mass.
	traced     []tracedPoint
	nakedEdges srf.SEdgeList
	// gapMarks are the gaps and the thinnest wall Analyze > Clearance
	// and Walls found, and thinSpots the walls thinner than asked for.
	gapMarks  []gapMark
	thinSpots srf.SEdgeList
	extraLine struct {
		Draw     bool
		PtA, PtB geom.Vector
	}
	justExported struct {
		Draw, ShowOrigin bool
		Pt, U, V         geom.Vector
	}
	centerOfMass struct {
		Draw, Dirty bool
		Position    geom.Vector
	}

	// hoverTris is the grid hiddenBySolid looks triangles up in.
	hoverTris *hoverGrid
	ss        *Application

	window platform.Window

	openRecentMenu platform.Menu
	linkRecentMenu platform.Menu

	showGridMenuItem      platform.MenuItem
	dimSolidModelMenuItem platform.MenuItem
	measureMenuItem       platform.MenuItem
	sectionMenuItem       platform.MenuItem
	sectionMenuOn         bool
	// explodeMenuItemParts is View > Explode Parts, checked while the
	// exploded view is on; lastExplode is the factor it had when it
	// was last turned off, which turning it on again takes.
	explodeMenuItemParts platform.MenuItem
	explodeMenuOn        bool
	lastExplode          string
	// sheetShown shows the drawing sheet in place of the model (roadmap
	// 29.1); sheet is the sheet last made for it.
	sheetShown    bool
	sheet         sheetCache
	sheetMenuItem platform.MenuItem
	// inPicture is set while a picture is drawn (writePicture), which
	// has no toolbar over it to leave room for (freeArea).
	inPicture bool
	// plain draws the model in its own colours whatever the theme is, for
	// a picture (canvasColors).
	plain bool
	// solid is the active group's solid as last recoloured (solidShown).
	solid shownSolid
	// solidsNew is set when a job put in solids with their display made
	// (Application.solidsPutIn), until they are drawn.
	solidsNew bool
	// sectionCap is the section view's cap, as last computed.
	sectionCap              sectionCap
	perspectiveProjMenuItem platform.MenuItem
	explodeMenuItem         platform.MenuItem
	showToolbarMenuItem     platform.MenuItem
	showTextWndMenuItem     platform.MenuItem
	dockTextWndMenuItem     platform.MenuItem
	scriptConsoleMenuItem   platform.MenuItem
	scriptAgentMenuItem     platform.MenuItem
	showMenuItems           map[Command]platform.MenuItem // View > Show
	enablementItems         map[Command]platform.MenuItem // entries greyed when they can't run
	enabledState            map[Command]bool              // as the platform last showed them
	fullScreenMenuItem      platform.MenuItem

	unitsMmMenuItem         platform.MenuItem
	unitsMetersMenuItem     platform.MenuItem
	unitsInchesMenuItem     platform.MenuItem
	unitsFeetInchesMenuItem platform.MenuItem

	themeMenuItems [3]platform.MenuItem // View > Theme, as themeChoices

	inWorkplaneMenuItem platform.MenuItem
	in3dMenuItem        platform.MenuItem

	undoMenuItem platform.MenuItem
	redoMenuItem platform.MenuItem

	canvas          render.ViewportCanvas
	persistentDirty bool

	// The map from 2d screen coordinates to the coordinates of the 3d
	// sketch points: offset, projRight, projUp and scale. The sketch
	// reads it too, as View.
	view sketch.View

	orig struct {
		mouseDown         bool
		offset            geom.Vector
		projRight         geom.Vector
		projUp            geom.Vector
		mouse             geom.Point2d
		mouseOnButtonDown geom.Point2d
		marqueePoint      geom.Vector
		startedMoving     bool
	}
	// The projection the entities' screen bounding boxes were made for.
	cached struct {
		offset    geom.Vector
		projRight geom.Vector
		projUp    geom.Vector
		scale     float64
	}

	// Most recent mouse position, updated every time the mouse moves.
	currentMousePosition geom.Point2d

	// When the user is dragging a point, don't solve multiple times
	// without allowing a paint in between.
	havePainted bool

	context struct{ active bool }

	animateTimer platform.Timer
	// animating is set while AnimateOnto turns the view, which ends at
	// animateEnd.
	animating  bool
	animateEnd func()

	pending pendingState

	// The constraint being edited with the on-screen textbox.
	constraintBeingEdited core.HConstraint

	hoverList                   []Hover
	hover                       Selection
	hoverWasSelectedOnMousedown bool
	// keptTool is the command that draws the shape in progress, which
	// KeepDrawingTool has draw another when it is done.
	keptTool  Command
	selection []Selection
	gs        groupedSelection

	toolbarHovered Command

	// This sets what gets displayed.
	show sketch.Visibility

	showConstraints     showConstraintMode
	showTextWindow      bool
	showShaded          bool
	showFaces           bool
	showFacesDrawing    bool
	showFacesNonDrawing bool
	showMesh            bool

	drawOccludedAs DrawOccludedAs

	showSnapGrid  bool
	dimSolidModel bool
	// measuring is the measure mode (MenuMeasure), an extension.
	measuring bool

	// Per-entity drawing caches, for the sketch generation they were
	// made in.
	entityCaches map[core.HEntity]*entityDrawCache
	cacheGen     uint64
	cacheSketch  *sketch.Sketch

	// The lighting of the frame being painted, and the persistent part of
	// the last frame.
	lighting   render.Lighting
	persistent persistentLayer
}

// maxSelectableFaces limits the faces selected at once.
const maxSelectableFaces = 3

func newGraphicsWindow(ss *Application) *graphicsWindow {
	gw := &graphicsWindow{ss: ss}
	gw.view = sketch.DefaultView()
	// What graphicsWindow::Init sets; the sketch reads the show flags
	// even before the window is made.
	gw.show = sketch.DefaultVisibility()
	return gw
}
