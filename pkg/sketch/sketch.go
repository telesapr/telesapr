package sketch

import (
	"fmt"
	"image"
	"sort"
	"time"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/solver"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/ttf"
)

type Sketch struct {
	Groups      []Group
	GroupOrder  []core.HGroup
	Constraints []core.Constraint
	Requests    []Request
	Styles      []core.Style

	Entities []core.Entity
	Params   []core.Param

	// Units is the document's unit of length: what the values of
	// lengths that the user types, and that a file stores as text, are
	// in. The sketch itself is in millimetres.
	Units core.Unit

	// Parameters is the table of named values that expressions on
	// constraints and groups use, in the order the user made them.
	// Not to be confused with Params, the solver's unknowns.
	Parameters []Parameter
	// Configurations are named sets of the parameters' expressions,
	// and ActiveConfiguration the one the table holds now, or ""
	// (config.go).
	Configurations      []Configuration
	ActiveConfiguration string
	// Datums are names given to entities the model offers others,
	// as a part offers an assembly (datum.go).
	Datums []Datum
	// Drawing is the model's sheet of views, or nil (drawing.go).
	Drawing *Drawing
	// ExprErrors lists the stored expressions of constraints and
	// groups that the last regeneration could not evaluate.
	ExprErrors []ExprError

	// BrokenReferences lists what the last regeneration that deleted
	// something deleted, and why. It stays until another regeneration
	// deletes something, an undo or redo, or ClearBrokenReferences.
	BrokenReferences []BrokenReference
	// Mended lists what the load of a damaged file put back, a
	// sentence fragment each (mend.go); ClearBrokenReferences empties
	// it with BrokenReferences.
	Mended []string
	// LeftOut is what the load of a damaged file left out of the model
	// and a save writes back (leftout.go), or nil.
	LeftOut *LeftOut
	// broken collects them during a regeneration; names are those of
	// the groups and requests at the end of the last one.
	broken []BrokenReference
	names  knownNames

	// Images are the loaded image files, by the file name image
	// requests give; nil for one that couldn't be read.
	Images map[string]*Image

	// ReloadAllLinked reloads the files the sketch links, from wherever
	// the sketch was loaded; undo calls it. Nil for a sketch that
	// wasn't loaded from a file.
	ReloadAllLinked func(sk *Sketch)
	// ReloadLinked reloads the files of the link groups hgs only, as
	// ReloadAllLinked reloads them all (ReloadLinks). Nil where only
	// ReloadAllLinked is set, which ReloadLinks then calls.
	ReloadLinked func(sk *Sketch, hgs []core.HGroup)
	// ReadLinkedModel reads the model that link group g of sk places,
	// its own links read and regenerated with what g passes into it, as
	// a glTF export of a linked sub-assembly needs its parts apart; nil
	// where g's file is not a model or can't be read. Nil for a sketch
	// whose links nothing read, which exports a linked sub-assembly as
	// one node.
	ReadLinkedModel func(sk *Sketch, g *Group) *Sketch

	// Active is the group the user works in; if unset or gone,
	// ActiveGroup picks one on load.
	Active core.HGroup

	// View is the screen projection; nil is DefaultView.
	View *View

	// Section is the section view, nil when it is off; see SetSection.
	Section *Section
	// partsHidden are the linked parts left out of the view (HidePart),
	// a state of the view as Section is: not saved, no step of undo.
	partsHidden map[core.HGroup]bool

	// Explode is the exploded view, nil when it is off; see SetExplode.
	Explode *Explode

	// Show holds the view's show flags Entity::IsVisible reads; nil is
	// DefaultVisibility.
	Show *Visibility

	// ChordTolPct is the display chord tolerance as a percentage of the
	// model's size; 0 is the default, 0.1.
	ChordTolPct float64

	// Fonts is the font list text entities are drawn with; nil for
	// ttf.DefaultFonts.
	Fonts *ttf.FontList

	// Settings is the user's settings store, which the default styles
	// are read from and saved to; nil for none.
	Settings core.Settings

	// MaxSegments is the most segments a curve is cut into for the
	// display; 0 is the default, 20.
	MaxSegments int

	// Mesher is how curved surfaces are triangulated; the zero value is
	// the constrained Delaunay mesher (srf.MesherCDT).
	Mesher srf.Mesher

	// Exporting, while set, is the tolerance a regeneration follows
	// curves and surfaces at, for a file; unset, the tolerance comes
	// from the model's size and ChordTolPct.
	Exporting srf.Tolerance
	// tol is the tolerance of the last regeneration (Tol).
	tol srf.Tolerance
	// size is the model's largest dimension in mm, as the last
	// regeneration that measured it found (sizeTol); 0 before one did.
	size float64

	// CheckClosedContour is whether a sketch's loops are checked for
	// self-intersection, which is slow.
	CheckClosedContour bool

	// FindToFixTimeout bounds the search for the constraints that make
	// a group inconsistent; 0 is the default, a second. The search is
	// bounded by the clock, so a test that records what it finds sets
	// it long.
	FindToFixTimeout time.Duration

	// Generation counts completed GenerateAll runs, so a GUI can tell
	// when its per-entity drawing caches are stale.
	Generation uint64

	// Unsaved is whether the sketch changed since it was saved.
	Unsaved bool
	// revision tells this state of the content from others (Revision).
	revision Revision

	scheduledGenerateAll bool
	// scheduledAdded is the group just added whose regeneration is
	// scheduled (ScheduleAdded), which Refresh then makes as
	// GenerateAdded does; zero for none.
	scheduledAdded core.HGroup
	// makeThrough is the group past the active one that a regeneration
	// solves and makes up to while MakeThrough runs; zero otherwise.
	makeThrough core.HGroup

	// freedom caches GroupFreedom.
	freedom []freedomCache
	// partFreedom caches PartFreedoms.
	partFreedom *partFreedomCache
	// lent are the mates of groups between a mechanism's parts that its
	// system solves, each with the mechanism's first part
	// (mechanismLayout), as the last regeneration found them; a map
	// made new each time, never written into.
	lent map[core.HConstraint]core.HGroup

	// Deleted counts what regeneration pruned because it depended on
	// something deleted, until GenerateAll reports it.
	Deleted struct {
		Requests, Constraints, NonTrivialConstraints, Groups int
	}

	// Hooks is what the sketch tells whoever owns it and asks of them;
	// nil is NoHooks.
	Hooks Hooks

	// DeferShells, while set, has a regeneration leave each group's
	// solid as it was, marked ShellsStale (shelljob.go); Hooks.Cancel
	// stops one between groups.
	DeferShells bool
	// saved is the solid of the file the sketch was read from, drawn
	// until the sketch's own is made (saved_solid.go).
	saved *savedSolid

	// NoSolidCache has every solid made again at each regeneration, as
	// before solids were kept by what they were made from
	// (solid_cache.go); for a measure of what keeping them saves.
	NoSolidCache bool
	solids       *solidCache
	// trials are the solids fillets' and chamfers' trials made, for
	// the regeneration after to take (edit_trial.go).
	trials *editTrials
	// NoSolverCache has every group's equations written out again at
	// each solve (solver_cache.go); for a measure of what keeping them
	// saves.
	NoSolverCache bool
	systems       map[core.HGroup]*solver.System
	// pulled are the params of a mechanism's part pulled since the last
	// regeneration (mechanism_pull.go), which its solve keeps as near
	// as it can, as it does the window's dragged ones; cleared at the
	// end of each regeneration.
	pulled []core.HParam
	// planPulled is the first group of the mechanism a pull placed by
	// its plan since the last regeneration (mechanism_drag.go), whose
	// solve the placement stands for; cleared with pulled.
	planPulled core.HGroup
	// edits and moves are the dimensions the user changed and the points
	// they moved since the last solve of their groups, which that solve
	// follows (continuation.go); cleared at the end of each regeneration.
	edits []dimEdit
	moves []pointMove
	// joins are the new constraints that put an arc's centre elsewhere,
	// for the next solve of their group (carry.go).
	joins []core.HConstraint
	// toTurn are the constraints on an angle between two directions just
	// made or changed, which the next solve of their group may turn the
	// directions for first (turn_lines.go), and awaiting the angles made
	// references until they are given a value (standstill.go).
	toTurn   []core.HConstraint
	awaiting map[core.HConstraint]bool
	// lockedAt is where the locks hold their points while directions are
	// opened and turned, or nil for where the points are, and heldLengths
	// the lengths the turned lines are held at meanwhile, and aims the
	// angles of those being turned to an axis.
	lockedAt    map[core.HEquation]float64
	heldLengths []lengthHeld
	aims        []aim
	// stiffTurns has writeEqSystem weigh the turns of linked parts against
	// their moves (link_solve.go).
	stiffTurns bool
	// damped has writeEqSystem ask for damped steps, for a drag solved
	// again after Newton's went astray (continuation_near.go).
	damped bool
	// NoFollow has every solve take an edit or a drag in one step and
	// leave what turned over, as before continuation.go; for a measure
	// of what following them saves.
	NoFollow bool
	// Followed counts the solves that followed an edit or a drag, and
	// FollowSteps the steps they took before the last (continuation.go):
	// a regeneration with nothing edited or dragged adds to neither.
	Followed, FollowSteps int
	// FollowedFiner counts the edits followed again in finer steps
	// (continuation_finer.go).
	FollowedFiner int
	// FollowedNear counts the solves of a drag made again with damped
	// steps (continuation_near.go), for the tests.
	FollowedNear int
	// NoMechanismPlan has every mechanism solved from where its parts
	// are, as before its plan (mechanism_plan.go); for a measure of what
	// the plan does. PlanCompiles counts the plans compiled, PlanPlaced
	// the solves the plan placed the parts for, PlanSolved those it
	// stood for, PlanPulls the pulls and turns it took
	// (mechanism_drag.go); NoMechanismPlan has those go along the null
	// space too.
	NoMechanismPlan                                 bool
	PlanCompiles, PlanPlaced, PlanSolved, PlanPulls int
	plans                                           map[core.HGroup]*mechanismPlan
	// FollowedDrives counts the solves of a mechanism that followed a
	// change of its drive in steps, and FollowDriveSteps the steps kept
	// (mechanism_follow.go). NoFollow turns that off too.
	FollowedDrives, FollowDriveSteps int
	// FollowMeshSteps counts the steps mechanisms with gear or rack mates
	// were followed in to count their turns (mechanism_mesh.go).
	FollowMeshSteps int
	// solvedKeys names, by its first group, the constraints of each
	// mechanism at its last solve that solved every member, and
	// homotopy is what writeEqSystem takes off a mechanism's equations
	// while a change of its drive is followed (mechanism_follow.go);
	// pulling is set while a pull solves its steps, which follow the
	// mechanism's freedom already.
	solvedKeys map[core.HGroup]string
	homotopy   *homotopy
	pulling    bool
	// orderCache is the order shape a follow built last
	// (flip_shape_cache.go).
	orderCache *orderShapeCache

	// Clipboard holds what was copied.
	Clipboard Clipboard

	// Undo/redo stacks.
	Undo UndoStack
	Redo UndoStack

	// Handle -> index caches for GetEntity and GetParam. They are
	// validated on every lookup and rebuilt on a miss, so appending to
	// or reordering Entities and Params needs no bookkeeping.
	entityIndex map[core.HEntity]int
	paramIndex  map[core.HParam]int
	// groupIndex finds Groups by handle for Group. Unlike the two above
	// it is not mended on a miss, which is searched for instead: groups
	// are looked up from the goroutines that make solids, so it is made
	// only where the group order is (orderGroups), on the sketch's own
	// goroutine, and a new map replaces the old rather than changing it.
	groupIndex map[core.HGroup]int

	// Timings, when set, collects how long each group's regeneration
	// takes (telesapr-cli --profile).
	Timings *Timings
}

func NewSketch() *Sketch {
	return &Sketch{
		CheckClosedContour: true,
		Groups:             make([]Group, 0),
		GroupOrder:         make([]core.HGroup, 0),
		Constraints:        make([]core.Constraint, 0),
		Requests:           make([]Request, 0),
		Styles:             make([]core.Style, 0),
		Entities:           make([]core.Entity, 0),
		Params:             make([]core.Param, 0),
	}
}

func (s *Sketch) Constraint(h core.HConstraint) *core.Constraint {
	for i := range s.Constraints {
		if s.Constraints[i].H == h {
			return &s.Constraints[i]
		}
	}
	return nil
}

func (s *Sketch) Entity(h core.HEntity) *core.Entity {
	if i, ok := s.entityIndex[h]; ok && i < len(s.Entities) && s.Entities[i].H == h {
		return &s.Entities[i]
	}
	// The list is kept sorted by handle, and a regeneration moves its
	// entities after each group: found by halves, the index is mended
	// for the one entity rather than made again for them all.
	if i := sort.Search(len(s.Entities), func(i int) bool { return s.Entities[i].H.V >= h.V }); i < len(s.Entities) && s.Entities[i].H == h && s.entityIndex != nil {
		s.entityIndex[h] = i
		return &s.Entities[i]
	}
	s.entityIndex = make(map[core.HEntity]int, len(s.Entities))
	for i := range s.Entities {
		s.entityIndex[s.Entities[i].H] = i
	}
	if i, ok := s.entityIndex[h]; ok {
		return &s.Entities[i]
	}
	return nil
}

// MustEntity is GetEntity for handles that must exist.
func (s *Sketch) MustEntity(h core.HEntity) *core.Entity {
	e := s.Entity(h)
	if e == nil {
		panic(fmt.Sprintf("entity %08x not found", h.V))
	}
	return e
}

// MustParam is GetParam for handles that must exist.
func (s *Sketch) MustParam(h core.HParam) *core.Param {
	p := s.Param(h)
	if p == nil {
		panic(fmt.Sprintf("param %08x not found", h.V))
	}
	return p
}

// SeedParam sets param h to v, adding it if the group it belongs to has
// not been generated yet: the next regeneration takes v as where the
// param's solve starts, as it does a value from the regeneration
// before.
func (s *Sketch) SeedParam(h core.HParam, v float64) {
	if p := s.Param(h); p != nil {
		p.Val = v
		return
	}
	s.Params = append(s.Params, core.Param{H: h, Val: v})
}

func (s *Sketch) Param(h core.HParam) *core.Param {
	// An entity's unused param slots hold NoParam, which no param has;
	// looked up, it would miss the index and build it again whole.
	if h == core.NoParam {
		return nil
	}
	if i, ok := s.paramIndex[h]; ok && i < len(s.Params) && s.Params[i].H == h {
		return &s.Params[i]
	}
	// As for Entity.
	if i := sort.Search(len(s.Params), func(i int) bool { return s.Params[i].H.V >= h.V }); i < len(s.Params) && s.Params[i].H == h && s.paramIndex != nil {
		s.paramIndex[h] = i
		return &s.Params[i]
	}
	s.paramIndex = make(map[core.HParam]int, len(s.Params))
	for i := range s.Params {
		s.paramIndex[s.Params[i].H] = i
	}
	if i, ok := s.paramIndex[h]; ok {
		return &s.Params[i]
	}
	return nil
}

func (s *Sketch) Request(h core.HRequest) *Request {
	for i := range s.Requests {
		if s.Requests[i].H == h {
			return &s.Requests[i]
		}
	}
	return nil
}

func (s *Sketch) Group(h core.HGroup) *Group {
	if i, ok := s.groupIndex[h]; ok && i < len(s.Groups) && s.Groups[i].H == h {
		return &s.Groups[i]
	}
	for i := range s.Groups {
		if s.Groups[i].H == h {
			return &s.Groups[i]
		}
	}
	return nil
}

// indexGroups makes the index Group finds groups by: the first group of
// a handle, as Group's search finds it.
func (s *Sketch) indexGroups() {
	index := make(map[core.HGroup]int, len(s.Groups))
	for i := range s.Groups {
		if _, ok := index[s.Groups[i].H]; !ok {
			index[s.Groups[i].H] = i
		}
	}
	s.groupIndex = index
}

func (s *Sketch) Style(h core.HStyle) *core.Style {
	for i := range s.Styles {
		if s.Styles[i].H == h {
			return &s.Styles[i]
		}
	}
	return nil
}

// AddReferences adds the references group and its three coordinate
// plane workplanes, which every sketch has. Call it on an empty sketch.
func (s *Sketch) AddReferences() {
	// Our initial group, that contains the references.
	s.Groups = append(s.Groups, Group{
		H:       core.HGroup{V: core.HGroupReferences},
		Type:    GroupDrawing3D,
		Order:   0,
		Name:    "#references",
		Visible: true,
		Scale:   1,
	})

	// Let's create three two-d coordinate systems, for the coordinate
	// planes; these are our references, present in every sketch.
	for _, hr := range []core.HRequest{HRequestReferenceXY, HRequestReferenceYZ, HRequestReferenceZX} {
		s.Requests = append(s.Requests, Request{
			H:         hr,
			Type:      RequestWorkplane,
			Group:     core.HGroup{V: core.HGroupReferences},
			Workplane: core.FreeIn3D,
		})
	}
}

// The Add* functions add an item with a new handle, one more than the
// largest in use, counting what was left out (LeftOut).

func (s *Sketch) AddGroup(g Group) core.HGroup {
	g.H = s.nextGroupHandle()
	s.Groups = append(s.Groups, g)
	return g.H
}

// nextGroupHandle is the handle AddGroup gives the group it adds next.
func (s *Sketch) nextGroupHandle() core.HGroup {
	top, _, _ := s.LeftOut.topHandles()
	for i := range s.Groups {
		top = maxU32(top, s.Groups[i].H.V)
	}
	return core.HGroup{V: top + 1}
}

func (s *Sketch) AddRequest(r Request) core.HRequest {
	_, top, _ := s.LeftOut.topHandles()
	for i := range s.Requests {
		top = maxU32(top, s.Requests[i].H.V)
	}
	r.H.V = top + 1
	s.Requests = append(s.Requests, r)
	return r.H
}

// RoomForRequests is how many requests can still be added before their
// handles run out (core.MaxRequest).
func (s *Sketch) RoomForRequests() int {
	_, top, _ := s.LeftOut.topHandles()
	for i := range s.Requests {
		top = max(top, s.Requests[i].H.V)
	}
	return max(0, core.MaxRequest-int(top))
}

func (s *Sketch) AddEntity(e core.Entity) core.HEntity {
	var top uint32
	for i := range s.Entities {
		top = maxU32(top, s.Entities[i].H.V)
	}
	e.H.V = top + 1
	s.Entities = append(s.Entities, e)
	return e.H
}

func (s *Sketch) AddParam(p core.Param) core.HParam {
	var top uint32
	for i := range s.Params {
		top = maxU32(top, s.Params[i].H.V)
	}
	p.H.V = top + 1
	s.Params = append(s.Params, p)
	return p.H
}

func (s *Sketch) AddConstraint(c core.Constraint) core.HConstraint {
	_, _, top := s.LeftOut.topHandles()
	for i := range s.Constraints {
		top = maxU32(top, s.Constraints[i].H.V)
	}
	c.H.V = top + 1
	s.Constraints = append(s.Constraints, c)
	return c.H
}

func (s *Sketch) AddStyle(st core.Style) core.HStyle {
	var top uint32
	for i := range s.Styles {
		top = maxU32(top, s.Styles[i].H.V)
	}
	st.H.V = top + 1
	s.Styles = append(s.Styles, st)
	return st.H
}

func maxU32(a, b uint32) uint32 {
	if b > a {
		return b
	}
	return a
}

func (s *Sketch) Clear() {
	s.Groups = s.Groups[:0]
	s.GroupOrder = s.GroupOrder[:0]
	s.Constraints = s.Constraints[:0]
	s.Requests = s.Requests[:0]
	s.Styles = s.Styles[:0]
	s.Entities = s.Entities[:0]
	s.Params = s.Params[:0]
	s.Parameters = nil
	s.ExprErrors = nil
	s.ClearBrokenReferences()
	s.LeftOut = nil
	s.Section = nil
	s.Explode = nil
	s.names = knownNames{}
	s.Units = core.UnitMM
}

// CalculateEntityBBox returns the bounding box of the non-construction
// entities. Circles and arcs count their Bezier control points, which
// is not exact for arcs.
//
// Without includingInvisible, hidden entities (ActVisible off, or
// ForceHidden) are skipped.
func (s *Sketch) CalculateEntityBBox(includingInvisible bool) core.BBox {
	box := core.BBox{}
	first := true

	includePoint := func(point geom.Vector) {
		if first {
			box.MinP = point
			box.MaxP = point
			first = false
		} else {
			box.Include(point, 0)
		}
	}

	// The arcs, found once rather than a search of the requests for
	// each point.
	arcs := make(map[core.HRequest]bool)
	for i := range s.Requests {
		if s.Requests[i].Type == RequestArcOfCircle {
			arcs[s.Requests[i].H] = true
		}
	}
	rt := &Runtime{Sketch: s}
	for i := range s.Entities {
		e := &s.Entities[i]
		if e.Construction {
			continue
		}
		if !includingInvisible && (!e.ActVisible || e.ForceHidden) {
			continue
		}

		// arc center point shouldn't be included in bounding box calculation
		if e.IsPoint() && e.H.IsFromRequest() && arcs[e.H.Request()] && e.H == e.H.Request().Entity(1) {
			continue
		}

		if e.IsPoint() {
			includePoint(e.PointGetNum(s))
			continue
		}

		switch e.Type {
		// Circles and arcs are special cases. We calculate their bounds
		// based on Bezier curve bounds. This is not exact for arcs,
		// but the implementation is rather simple.
		case core.EntityCircle, core.EntityArcOfCircle:
			var sbl srf.SBezierList
			GenerateEntityBeziers(e, &sbl, rt)

			for _, sb := range sbl.Curves {
				for j := 0; j <= sb.Degree; j++ {
					includePoint(sb.Ctrl[j])
				}
			}
		}
	}

	return box
}

func (s *Sketch) RunningMeshGroupFor(h core.HGroup) *Group {
	for g := s.Group(h); g != nil; g = g.PreviousGroup(s) {
		if g.IsMeshGroup() {
			return g
		}
	}
	return nil
}

// ParamsToMap returns the current param values as a map from handle
// to float64. Used by Constraint::ModifyToSatisfy and other places
// that need direct param access.
func (s *Sketch) ParamsToMap() map[core.HParam]float64 {
	out := make(map[core.HParam]float64, len(s.Params))
	for _, p := range s.Params {
		out[p.H] = p.Val
	}
	return out
}

// EntitiesToMap returns the entities indexed by their handle.
func (s *Sketch) EntitiesToMap() map[core.HEntity]core.Entity {
	out := make(map[core.HEntity]core.Entity, len(s.Entities))
	for _, e := range s.Entities {
		out[e.H] = e
	}
	return out
}

// Image is a loaded image file: its size in pixels, which sets an image
// request's aspect ratio, and its pixels, for drawing.
type Image struct {
	Width, Height int
	Pixels        image.Image
}

// image is the loaded image for file, or nil (also for a nil sketch).
func (s *Sketch) image(file string) *Image {
	if s == nil {
		return nil
	}
	return s.Images[file]
}
