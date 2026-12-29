package srf

import (
	"errors"
	"math"
	"slices"
	"sort"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
)

// SCurvePt is one polyline vertex on a trim curve.
type SCurvePt struct {
	Vertex bool // true if this point is a vertex of the original SBezier (used for snapping)
	P      geom.Vector
	Tag    int
}

// SCurve is a trim curve in the shell: the exact SBezier form plus
// the polyline approximation, and references to the two surfaces
// it trims. SurfA is the "outer" surface (the one on the right when
// walking from Start to Finish); SurfB is the "inner" surface.
//
// NewH records the new handle assigned to this curve when it gets
// copied into a different shell during a boolean. MakeFromBoolean
// rewrites trim handles with it after CopyCurvesSplitAgainst.
type SCurve struct {
	H       core.HSCurve
	NewH    core.HSCurve
	Tag     int
	Exact   SBezier
	IsExact bool
	Deg     int

	SurfA, SurfB core.HSSurface
	AuxA, AuxB   int

	Points []SCurvePt

	// Source indicates where this curve came from during booleans.
	Source CurveSource

	// follows is, while a Boolean of helix mates is made, or for a curve
	// marched along an operand's edge, the curve whose points this one
	// took (followThinned); zero for none.
	follows core.HSCurve

	// pastChord tells that the last Boolean the curve was split for found
	// a crossing none of its chords shows (crossingsPastChord, bulgeOut).
	pastChord bool
}

// CurveSource tracks the provenance of a curve (used by
// SShell boolean operations to decide what to keep). Mirrors
// SCurve::Source in solvespace/src/srf/surface.h:208.
type CurveSource uint32

const (
	CurveSourceOrigA        CurveSource = 0
	CurveSourceOrigB        CurveSource = 1
	CurveSourceSplitA       CurveSource = 2
	CurveSourceSplitB       CurveSource = 3
	CurveSourceIntersection CurveSource = 4
)

// SShell is a watertight collection of trimmed surfaces and the
// trim curves joining them. Used as the input to SShell::MakeFromBoolean
// (Phase 4) and as the result of Group::GenerateShellAndMesh
// (Phase 5).
type SShell struct {
	Curve   []SCurve
	Surface []SSurface

	// Tol is the tolerance the shell's curves and surfaces are followed
	// at; unset, it is the tolerance of the shells it is made from, or
	// the process-wide setting.
	Tol Tolerance
	// finer is the tolerance a Boolean had to make the shell, or one it
	// was made from, at, finer than the one asked for, because two of
	// its faces lie closer than that (retryFiner): what is made of the
	// shell is followed as finely. Unset for none.
	finer Tolerance

	BooleanFailed bool

	// Fused is how far the last Boolean made into s moved round faces of
	// its second operand onto the first's, past a tenth of the chord
	// tolerance and under the tolerance (snapBetween), because the
	// Boolean of the two as drawn failed or left its mesh open; 0 if it
	// moved none so far. A feature says so on its group.
	Fused float64

	// Touch are points where the feature that built the shell knows a
	// face of another shell it will be joined with touches one of its
	// own tangent, the curves the two meet in crossing there: the
	// marcher ends each branch at such a point (touchSinks). A Boolean's
	// result takes both operands'.
	Touch []geom.Vector
	// touchFound are the points where the Boolean being made into s
	// found an operand's curve touching the other's surface tangent
	// (exactTouch), split at and marched to as Touch is.
	touchFound []geom.Vector
	// edgeVerts are the operands' edges' own vertices while the curves
	// where the operands meet are made into s (splitAtEdges).
	edgeVerts edgeVerts
	// grazes is set by a Boolean made into the shell where an edge crosses
	// a face that its chords don't (pastChord), or two faces cross
	// so flat that only their tangent planes tell their sides
	// (tangentSides): the faces lie so near each other there that their
	// meshes may cross where the trims are right.
	grazes bool
	// thinStrips has the Boolean being made into s take a strip of a face
	// that lies on one of the other operand's all over as doing so
	// (retryStrips).
	thinStrips bool
	// helixMates is set, while a Boolean is made, on its operands and
	// its result where both operands have patches of helices about one
	// axis at one rise (markHelixMates).
	helixMates bool
	// helixFaces is set with helixMates where a helicoid of one operand
	// lies on one of the other's, as a nut's flanks on its screw's
	// (helicoidsMeet).
	helixFaces bool

	// parts are where the parts of an assembly (MakeFromAssemblyOf)
	// start among the surfaces, in order, the first at 0; none for a
	// shell made otherwise, which is one part. The display mesh mends
	// each part alone (TriangulateBySurface). A transformed copy keeps
	// them; a Boolean makes a shell of one part.
	parts []int

	// index finds the surfaces a line meets, while a Boolean
	// classifies against the shell: MakeClassifyingBsps makes it,
	// CleanupAfterBoolean drops it.
	index *surfaceIndex

	// meets are the points where a curve a Boolean made into the shell
	// marched ends on an operand's curved trim between its vertices
	// (trimMeetSeed): splitAtMeets splits the trim there.
	meets []geom.Vector

	// pace is what the long loops of a Boolean made into the shell, and
	// of its triangulation, call between their steps (PaceBy); nil for
	// none.
	pace func()
	// stop is what those loops call too, at once or in order, to end
	// the work from outside (StopBy); nil for none.
	stop func()
}

// PaceBy has the Booleans made into s and its triangulation call pace
// between the steps of their long loops (the curves split, the
// intersection curves, the surfaces trimmed, the surfaces meshed), on
// the goroutine that called them: a platform with one thread, a
// browser page's, lets the page draw there during a feature that takes
// seconds. The loops then run in order on that goroutine, which gives
// the result they give at once. The pace goes with the shell: a copy
// of it (MakeFromCopyOf, Clone) and a Boolean of it with another take
// it too, so the shells a feature makes from the one it is given pace
// as it does, until PaceBy(nil). Nil, the default, paces nothing.
func (s *SShell) PaceBy(pace func()) { s.pace = pace }

// StopBy has the Booleans made into s and its triangulation call stop
// between the steps of their long loops, as PaceBy has them call pace,
// but with the loops still run at once: stop is called from several
// goroutines, often, and must be quick. It ends the work by panicking,
// which comes up on the goroutine that called the Boolean (par.For), to
// be recovered there. The shell made into is then unfinished and of no
// use; the operands are as they were once CleanupAfterBoolean has run on
// them. The stop goes with the shell as the pace does.
func (s *SShell) StopBy(stop func()) { s.stop = stop }

// Stop is the stop s was given (StopBy), nil for none: for the work on
// a shell made of s, or on its mesh, to end with s's.
func (s *SShell) Stop() func() { return s.stop }

// checkStop calls the stop s was given (StopBy), if any.
func (s *SShell) checkStop() {
	if s.stop != nil {
		s.stop()
	}
}

// takePace gives s the pace and the stop of the first of the shells it
// is made from that has one, where it has none of its own.
func (s *SShell) takePace(of ...*SShell) {
	for _, o := range of {
		if s.pace == nil {
			s.pace = o.pace
		}
		if s.stop == nil {
			s.stop = o.stop
		}
	}
}

// Pace is the pace s was given (PaceBy), nil for none: for a feature to
// give the shells it makes from nothing what the shell it works on has.
func (s *SShell) Pace() func() { return s.pace }

// Paced calls the pace s was given (PaceBy) and the stop (StopBy), if
// any: for the long loops of a feature working on s, between their steps. A nil s paces nothing.
func (s *SShell) Paced() {
	if s != nil {
		s.paced()
	}
}

// Clear resets all data.
func (s *SShell) Clear() {
	s.Curve = nil
	s.Surface = nil
	s.BooleanFailed = false
	s.finer = Tolerance{}
	s.Fused = 0
	s.index = nil
	s.parts = nil
}

// MakeFromCopyOf copies src: a transformation by the identity, which
// still rotates and translates the curves' exact forms (so turns -0
// into +0).
func (s *SShell) MakeFromCopyOf(src *SShell) {
	if s == src {
		panic("Can't make from copy of self")
	}
	s.MakeFromTransformationOf(src, geom.Vector{}, geom.QuaternionIdentity, 1.0)
}

// addAndAssignSurfaceID appends ss to s.Surface with a fresh sequential
// handle, leaving its face alone.
func (s *SShell) addAndAssignSurfaceID(ss SSurface) core.HSSurface {
	return s.addSurfaceAssignID(ss)
}

// ShellGroup is what the revolution constructors read from the group
// they build a shell for: the faces of the new surfaces are entities
// from the group's remap table.
type ShellGroup interface {
	// Remap is the handle of copy copyNumber of entity in.
	Remap(in core.HEntity, copyNumber int) core.HEntity
	// EntityExists reports whether the sketch has entity h.
	EntityExists(h core.HEntity) bool
}

// The remap keys of the faces the shell constructors assign.
const (
	remapLineToFace = 1004
	remapLatheStart = 1006
	remapLatheEnd   = 1007
)

// lineToFace is the face of the surface swept by sb: the group's copy
// of the line segment sb came from, if the sketch has it.
func lineToFace(group ShellGroup, sb *SBezier) (FaceID, bool) {
	if sb.Entity == 0 {
		return 0, false
	}
	hface := group.Remap(core.HEntity{V: sb.Entity}, remapLineToFace)
	if !group.EntityExists(hface) {
		return 0, false
	}
	return FaceID(hface.V), true
}

// addAndAssignCurveID appends sc to s.Curve with a fresh handle, one
// more than the largest in use.
func (s *SShell) addAndAssignCurveID(sc SCurve) core.HSCurve {
	return s.addCurveAs(sc, s.nextCurveID())
}

// nextCurveID is the handle addAndAssignCurveID gives the next curve:
// one more than the largest in use. A loop that adds curves one after
// another finds it once and counts on from it, the handles being those
// adding them one at a time would give, without a scan of the shell's
// curves for each.
func (s *SShell) nextCurveID() core.HSCurve {
	var maxV uint32
	for i := range s.Curve {
		if s.Curve[i].H.V > maxV {
			maxV = s.Curve[i].H.V
		}
	}
	return core.HSCurve{V: maxV + 1}
}

// addCurveAs appends sc to s.Curve with handle h, which is nextCurveID.
func (s *SShell) addCurveAs(sc SCurve, h core.HSCurve) core.HSCurve {
	sc.H = h
	s.Curve = append(s.Curve, sc)
	return h
}

// makePwlSCurvePoints samples b's polyline approximation into SCurvePt
// form, marking the first and last samples as vertices.
func makePwlSCurvePoints(b *SBezier, tol Tolerance, maxDt float64) []SCurvePt {
	var raw []geom.Vector
	b.MakePwlIntoPoints(&raw, tol, maxDt)
	pts := make([]SCurvePt, len(raw))
	for i, p := range raw {
		pts[i] = SCurvePt{P: p, Vertex: i == 0 || i == len(raw)-1}
	}
	return pts
}

// shellTrimLine pairs a trim curve handle with the extrusion side
// surface it belongs to.
type shellTrimLine struct {
	hc core.HSCurve
	hs core.HSSurface
}

// MakeFromExtrusionOf extrudes a planar BezierLoopSet from t0 to t1.
// Each curve in the set becomes a side surface trimmed by the two
// translated copies of itself (at t0 and t1) and by the trim lines
// joining consecutive curves; the outer contour and every hole are
// capped at t0 and t1 with two shared planar surfaces trimmed by the
// same translated curves.
func (s *SShell) MakeFromExtrusionOf(sbls *SBezierLoopSet, t0, t1 geom.Vector, color core.RGBA) {
	// This adds to s rather than replacing it, so that a group's loop
	// sets all extrude into one shell.
	if sbls == nil {
		return
	}

	// Make the extrusion direction consistent with respect to the
	// normal of the sketch we're extruding.
	if t0.Minus(t1).Dot(sbls.Normal) < 0 {
		t0, t1 = t1, t0
	}

	// Define a coordinate system to contain the original sketch, and
	// get a bounding box in that csys.
	n := sbls.Normal.ScaledBy(-1)
	u := n.NormalDir(0)
	v := n.NormalDir(1)
	orig := sbls.Point
	umin, umax := math.Inf(1), math.Inf(-1)
	sbls.BoundingProjd(u, orig, &umin, &umax)
	vmin, vmax := math.Inf(1), math.Inf(-1)
	sbls.BoundingProjd(v, orig, &vmin, &vmax)
	// and now fix things up so that all u and v lie between 0 and 1
	orig = orig.Plus(u.ScaledBy(umin))
	orig = orig.Plus(v.ScaledBy(vmin))
	u = u.ScaledBy(umax - umin)
	v = v.ScaledBy(vmax - vmin)

	// So we can now generate the top and bottom surfaces of the
	// extrusion, planes within a translated (and maybe mirrored)
	// version of that csys.
	s0 := FromPlane(orig.Plus(t0), u, v)
	s0.Color = color
	s0.TrimBuilt = true
	s1 := FromPlane(orig.Plus(t1).Plus(u), u.ScaledBy(-1), v)
	s1.Color = color
	s1.TrimBuilt = true
	hs0 := s.addAndAssignSurfaceID(s0)
	hs1 := s.addAndAssignSurfaceID(s1)

	// Now go through the input curves. For each one, generate its
	// surface of extrusion, its two translated trim curves, and one
	// trim line. We go through by loops so that we can assign the
	// lines correctly.
	loops := make([]*SBezierLoop, 0, 1+len(sbls.Holes))
	loops = append(loops, &sbls.Outer)
	for i := range sbls.Holes {
		loops = append(loops, &sbls.Holes[i])
	}

	for _, loop := range loops {
		var trimLines []shellTrimLine

		for bi := range loop.Curves {
			b := &loop.Curves[bi]

			// Generate the surface of extrusion of this curve, and
			// add it to the list.
			ss := FromExtrusionOf(b, t0, t1)
			ss.Color = color
			ss.TrimBuilt = true
			hsext := s.addAndAssignSurfaceID(ss)

			// Translate the curve by t0 and t1 to produce two trim
			// curves.
			bt0 := *b
			bt0.TransformedBy(t0, geom.QuaternionIdentity, 1.0)
			hc0 := s.addAndAssignCurveID(SCurve{
				IsExact: true,
				Exact:   bt0,
				Points:  makePwlSCurvePoints(&bt0, s.Tol, 0),
				SurfA:   hs0,
				SurfB:   hsext,
			})

			bt1 := *b
			bt1.TransformedBy(t1, geom.QuaternionIdentity, 1.0)
			hc1 := s.addAndAssignCurveID(SCurve{
				IsExact: true,
				Exact:   bt1,
				Points:  makePwlSCurvePoints(&bt1, s.Tol, 0),
				SurfA:   hs1,
				SurfB:   hsext,
			})

			// The translated curves trim the flat top and bottom
			// surfaces.
			appendTrim(s, hs0, STrimByEntireCurveFromShell(s, hc0, false))
			appendTrim(s, hs1, STrimByEntireCurveFromShell(s, hc1, true))

			// The translated curves also trim the surface of
			// extrusion.
			appendTrim(s, hsext, STrimByEntireCurveFromShell(s, hc0, true))
			appendTrim(s, hsext, STrimByEntireCurveFromShell(s, hc1, false))

			// And form the trim line.
			pt := b.Finish()
			lineBez := SBezierFrom2(pt.Plus(t0), pt.Plus(t1))
			hl := s.addAndAssignCurveID(SCurve{
				IsExact: true,
				Exact:   lineBez,
				Points:  makePwlSCurvePoints(&lineBez, s.Tol, 0),
			})
			// save this for later
			trimLines = append(trimLines, shellTrimLine{hc: hl, hs: hsext})
		}

		nl := len(trimLines)
		for i := range nl {
			tl := trimLines[i]
			tlp := trimLines[(i-1+nl)%nl]

			appendTrim(s, tl.hs, STrimByEntireCurveFromShell(s, tl.hc, true))
			appendTrim(s, tl.hs, STrimByEntireCurveFromShell(s, tlp.hc, false))

			if c := s.FindCurve(tl.hc); c != nil {
				c.SurfA = tl.hs
			}
			if c := s.FindCurve(tlp.hc); c != nil {
				c.SurfB = tl.hs
			}
		}
	}
}

// addSurfaceAssignID adds ss with a fresh handle (one more than the
// largest in use), leaving its Face alone.
func (s *SShell) addSurfaceAssignID(ss SSurface) core.HSSurface {
	return s.addSurfaceAs(ss, s.nextSurfaceID())
}

// nextSurfaceID is the handle addSurfaceAssignID gives the next
// surface: one more than the largest in use.
func (s *SShell) nextSurfaceID() core.HSSurface {
	var maxV uint32
	for i := range s.Surface {
		if s.Surface[i].H.V > maxV {
			maxV = s.Surface[i].H.V
		}
	}
	return core.HSSurface{V: maxV + 1}
}

// addSurfaceAs appends ss to s.Surface with handle h, which is
// nextSurfaceID, at the shell's tolerance where ss has none.
func (s *SShell) addSurfaceAs(ss SSurface, h core.HSSurface) core.HSSurface {
	ss.Tol = s.Tol.Or(ss.Tol)
	ss.H = h
	s.Surface = append(s.Surface, ss)
	return h
}

// appendTrim adds stb to the Trim list of the surface identified by
// h, looking it up by handle so callers never need to reason about
// slice-append reallocation.
func appendTrim(s *SShell, h core.HSSurface, stb STrimBy) {
	if srf := s.FindSurface(h); srf != nil {
		srf.Trim = append(srf.Trim, stb)
	}
}

// CheckNormalAxisRelationship reports whether the direction of
// revolution/extrusion ends up parallel to the normal of the sketch, on
// the side of the axis where the sketch is.
func CheckNormalAxisRelationship(sbls *SBezierLoopSet, pt, axis geom.Vector, da, dx float64) bool {
	var pto geom.Vector
	md := math.Inf(-1)
	for _, sbl := range sbls.loops() {
		for bi := range sbl.Curves {
			sb := &sbl.Curves[bi]
			// Choose the point farthest from the axis; we'll get garbage
			// if we choose a point that lies on the axis, for example.
			// (And our surface will be self-intersecting if the sketch
			// spans the axis, so don't worry about that.)
			for i := 0; i <= sb.Degree; i++ {
				p := sb.Ctrl[i]
				d := p.DistanceToLine(pt, axis)
				if d > md {
					md = d
					pto = p
				}
			}
		}
	}
	ptc := pto.ClosestPointOnLine(pt, axis)
	up := axis.Cross(pto.Minus(ptc)).ScaledBy(da)
	vp := up.Plus(axis.ScaledBy(dx))

	return vp.Dot(sbls.Normal) > 0
}

// isOnAxisLine reports whether sb is a line lying on the axis of
// revolution (pt, axis); such a curve contributes no surface.
func isOnAxisLine(sb *SBezier, pt, axis geom.Vector) bool {
	return sb.Degree == 1 &&
		sb.Ctrl[0].DistanceToLine(pt, axis) < lengthEps &&
		sb.Ctrl[1].DistanceToLine(pt, axis) < lengthEps
}

// transformedCopy returns sb moved by t and turned by q, leaving sb
// alone.
func transformedCopy(sb *SBezier, t geom.Vector, q geom.Quaternion) SBezier {
	ret := *sb
	ret.TransformedBy(t, q, 1)
	return ret
}

// addCurveTrimming adds sc to the shell and trims its SurfA and SurfB
// by it, SurfA with the given sense and SurfB with the opposite one.
func (s *SShell) addCurveTrimming(sc SCurve, backwardsA bool) {
	hc := s.addAndAssignCurveID(sc)
	appendTrim(s, sc.SurfA, STrimByEntireCurveFromShell(s, hc, backwardsA))
	appendTrim(s, sc.SurfB, STrimByEntireCurveFromShell(s, hc, !backwardsA))
}

// MakeFromHelicalRevolutionOf sweeps a planar BezierLoopSet around the
// axis (pt, axis) from angle angles to anglef while translating along
// the axis from dists to distf. The swept surfaces are split into
// sections of at most 90 degrees and capped by two planes.
//
// A line of the sketch on the axis sweeps no surface: those beside it meet
// along the axis (trimAlongAxis). startFace and endFace are
// the face ids of the caps at angles and anglef; a zero id leaves the
// cap's face at its surface handle. The swept surfaces are not given
// their lines' faces: SBezier carries no source entity.
func (s *SShell) MakeFromHelicalRevolutionOf(sbls *SBezierLoopSet, pt, axis geom.Vector,
	color core.RGBA, group ShellGroup, angles, anglef, dists, distf float64) {
	if sbls == nil {
		return
	}
	i0 := len(s.Surface) // number of pre-existing surfaces
	dist := distf - dists
	sections := int(math.Abs(anglef-angles)/(math.Pi/2) + 1)
	wedge := (anglef - angles) / float64(sections)
	startMapping, endMapping := remapLatheStart, remapLatheEnd

	if CheckNormalAxisRelationship(sbls, pt, axis, anglef-angles, distf-dists) {
		angles, anglef = anglef, angles
		dists, distf = distf, dists
		dist = -dist
		wedge = -wedge
		startMapping, endMapping = endMapping, startMapping
	}

	// Define a coordinate system to contain the original sketch, and get
	// a bounding box in that csys
	n := sbls.Normal.ScaledBy(-1)
	u := n.NormalDir(0)
	v := n.NormalDir(1)
	orig := sbls.Point
	umin, umax := math.Inf(1), math.Inf(-1)
	sbls.BoundingProjd(u, orig, &umin, &umax)
	vmin, vmax := math.Inf(1), math.Inf(-1)
	sbls.BoundingProjd(v, orig, &vmin, &vmax)
	// and now fix things up so that all u and v lie between 0 and 1
	orig = orig.Plus(u.ScaledBy(umin))
	orig = orig.Plus(v.ScaledBy(vmin))
	u = u.ScaledBy(umax - umin)
	v = v.ScaledBy(vmax - vmin)

	// So we can now generate the end caps of the extrusion within
	// a translated and rotated (and maybe mirrored) version of that csys.
	s0 := FromPlane(orig.RotatedAbout(pt, axis, angles).Plus(axis.ScaledBy(dists)),
		u.RotatedAroundAxis(axis, angles), v.RotatedAroundAxis(axis, angles))
	s0.Color = color
	s0.TrimBuilt = true

	s1 := FromPlane(orig.Plus(u).RotatedAbout(pt, axis, anglef).Plus(axis.ScaledBy(distf)),
		u.ScaledBy(-1).RotatedAroundAxis(axis, anglef), v.RotatedAroundAxis(axis, anglef))
	s1.Color = color
	s1.TrimBuilt = true

	s0.Face = FaceID(group.Remap(core.NoEntity, startMapping).V)
	s1.Face = FaceID(group.Remap(core.NoEntity, endMapping).V)

	hs0 := s.addAndAssignSurfaceID(s0)
	hs1 := s.addAndAssignSurfaceID(s1)

	// How far along the axis each section starts, and the last one ends.
	heights := make([]float64, sections+1)
	for j := range heights {
		heights[j] = dists + float64(j)*dist/float64(sections)
	}

	// Now we actually build and trim the swept surfaces. One loop at a time.
	curve := 0 // the curves of the loops, counted from 1
	for _, sbl := range sbls.loops() {
		nc := len(sbl.Curves)
		hsl := make([][]core.HSSurface, nc)

		// This is where all the NURBS are created
		for bi := range sbl.Curves {
			sb := &sbl.Curves[bi]
			curve++
			revs := make([]core.HSSurface, sections)
			for j := range sections {
				if isOnAxisLine(sb, pt, axis) {
					// This is a line on the axis of revolution; it does
					// not contribute a surface.
					revs[j] = core.HSSurface{}
				} else {
					ss := FromRevolutionOf(sb, pt, axis,
						angles+wedge*float64(j), angles+wedge*float64(j+1),
						dists+float64(j)*dist/float64(sections), dists+float64(j+1)*dist/float64(sections))
					ss.Color = color
					ss.TrimBuilt = true
					if face, ok := lineToFace(group, sb); ok {
						ss.Face = face
					} else {
						ss.Origin = helixOrigin(curve, j)
					}
					revs[j] = s.addAndAssignSurfaceID(ss)
				}
			}
			hsl[bi] = revs
		}
		// Still the same loop. Need to create trim curves
		for i := range nc {
			revs, revsp := hsl[i], hsl[(i-1+nc)%nc]
			sb := &sbl.Curves[i]
			if dist != 0 && revs[0].V == 0 {
				if n, a, b := axisRun(sbl, i, pt, axis); n > 0 && n < nc {
					s.trimAlongAxis(pt, axis, a, b, revsp, hsl[(i+n)%nc], hs0, hs1, heights)
				}
				continue
			}

			// we will need the grid t-values for this entire row of surfaces
			var tValues []float64
			if revs[0].V != 0 {
				tValues = append(tValues, 0.0)
				s.FindSurface(revs[0]).MakeTriangulationGridInto(&tValues, 0.0, 1.0, true, 0)
			}
			// we generate one more curve than we did surfaces
			for j := 0; j <= sections; j++ {
				qs := geom.QuaternionFromAxisAngle(axis, angles+wedge*float64(j))
				// we want Q*(x - p) + p = Q*x + (p - Q*p)
				ts := pt.Minus(qs.Rotate(pt)).Plus(axis.ScaledBy(dists + float64(j)*dist/float64(sections)))

				// If this input curve generated a surface, then trim that
				// surface with the rotated version of the input curve.
				if revs[0].V != 0 { // not revs[j] because crash on j==sections
					sc := SCurve{IsExact: true, Exact: transformedCopy(sb, ts, qs)}
					// make the PWL for the curve based on t value list
					for x, t := range tValues {
						sc.Points = append(sc.Points, SCurvePt{
							P:      sc.Exact.PointAt(t),
							Vertex: x == 0 || x == len(tValues)-1,
						})
					}

					// the surfaces already exists so trim with this curve
					if j < sections {
						sc.SurfA = revs[j]
					} else {
						sc.SurfA = hs1 // end cap
					}
					if j > 0 {
						sc.SurfB = revs[j-1]
					} else {
						sc.SurfB = hs0 // staring cap
					}
					s.addCurveTrimming(sc, true)
				} else if j == 0 { // curve was on the rotation axis and is shared by the end caps.
					sc := SCurve{IsExact: true, Exact: transformedCopy(sb, ts, qs)}
					sc.Points = makePwlSCurvePoints(&sc.Exact, s.Tol, 0)
					sc.SurfA = hs1 // end cap
					sc.SurfB = hs0 // staring cap
					s.addCurveTrimming(sc, true)
				}

				// And if this input curve and the one after it both generated
				// surfaces, then trim both of those by the appropriate
				// curve based on the control points.
				if j < sections && revs[j].V != 0 && revsp[j].V != 0 {
					ss := s.FindSurface(revs[j])

					var sc SCurve
					if ss.DegN == 2 {
						sc = SCurve{IsExact: true, Exact: SBezierFrom3(ss.Ctrl[0][0], ss.Ctrl[0][1], ss.Ctrl[0][2])}
						sc.Exact.Weight[1] = ss.Weight[0][1]
					} else {
						// A helix's patch, raised along the turn (helixRiseDegree).
						sc = SCurve{IsExact: true, Exact: ss.EdgeCurve(3)}
					}
					maxDt := 0.5
					if sc.Exact.Degree > 1 {
						maxDt = 0.125
					}
					sc.Points = makePwlSCurvePoints(&sc.Exact, s.Tol, maxDt)
					sc.SurfA = revs[j]
					sc.SurfB = revsp[j]
					s.addCurveTrimming(sc, false)
				}
			}
		}
	}

	if dist == 0 {
		s.MakeFirstOrderRevolvedSurfaces(pt, axis, i0)
	}
}

// helixOrigin is the local origin of the surface that section j of the
// k-th curve sweeps, for a surface no entity names: the group makes it
// its own with OriginFor. A helix has as many sections as its turns
// take, so a surface's place among the group's surfaces moves when the
// helix gets longer; this does not, and the names of its edges stay
// (roadmap 14.2).
func helixOrigin(k, j int) uint32 {
	return LocalOriginBit | uint32(k&0x1f)<<10 | uint32(j&0x3ff)
}

// LocalOriginBit marks an Origin that a shell constructor gave a
// surface from what made it, for its group to make its own with
// OriginFor in place of the surface's place in the shell.
const LocalOriginBit = 0x8000

// MakeFromRevolutionOf revolves a planar BezierLoopSet a full turn
// around the axis (pt, axis). Each curve becomes four 90-degree
// surfaces of revolution, trimmed by the rotated copies of the curve
// and by the circles swept by its endpoints.
func (s *SShell) MakeFromRevolutionOf(sbls *SBezierLoopSet, pt, axis geom.Vector, color core.RGBA, group ShellGroup) {
	if sbls == nil {
		return
	}
	i0 := len(s.Surface) // number of pre-existing surfaces

	if CheckNormalAxisRelationship(sbls, pt, axis, 1.0, 0.0) {
		axis = axis.ScaledBy(-1)
	}

	// Now we actually build and trim the surfaces.
	for _, sbl := range sbls.loops() {
		nc := len(sbl.Curves)
		hsl := make([][4]core.HSSurface, nc)

		for bi := range sbl.Curves {
			sb := &sbl.Curves[bi]
			for j := range 4 {
				if isOnAxisLine(sb, pt, axis) {
					// This is a line on the axis of revolution; it does
					// not contribute a surface.
					hsl[bi][j] = core.HSSurface{}
				} else {
					ss := FromRevolutionOf(sb, pt, axis, (math.Pi/2)*float64(j),
						(math.Pi/2)*float64(j+1), 0.0, 0.0)
					ss.Color = color
					ss.TrimBuilt = true
					if face, ok := lineToFace(group, sb); ok {
						ss.Face = face
					}
					hsl[bi][j] = s.addAndAssignSurfaceID(ss)
				}
			}
		}

		for i := range nc {
			revs, revsp := hsl[i], hsl[(i-1+nc)%nc]
			sb := &sbl.Curves[i]

			for j := range 4 {
				qs := geom.QuaternionFromAxisAngle(axis, (math.Pi/2)*float64(j))
				// we want Q*(x - p) + p = Q*x + (p - Q*p)
				ts := pt.Minus(qs.Rotate(pt))

				// If this input curve generate a surface, then trim that
				// surface with the rotated version of the input curve.
				if revs[j].V != 0 {
					sc := SCurve{IsExact: true, Exact: transformedCopy(sb, ts, qs)}
					sc.Points = makePwlSCurvePoints(&sc.Exact, s.Tol, 0)
					sc.SurfA = revs[j]
					sc.SurfB = revs[(j+3)%4]
					s.addCurveTrimming(sc, true)
				}

				// And if this input curve and the one after it both generated
				// surfaces, then trim both of those by the appropriate
				// circle.
				if revs[j].V != 0 && revsp[j].V != 0 {
					ss := s.FindSurface(revs[j])

					sc := SCurve{IsExact: true, Exact: SBezierFrom3(ss.Ctrl[0][0], ss.Ctrl[0][1], ss.Ctrl[0][2])}
					sc.Exact.Weight[1] = ss.Weight[0][1]
					sc.Points = makePwlSCurvePoints(&sc.Exact, s.Tol, 0)
					sc.SurfA = revs[j]
					sc.SurfB = revsp[j]
					s.addCurveTrimming(sc, false)
				}
			}
		}
	}

	s.MakeFirstOrderRevolvedSurfaces(pt, axis, i0)
}

// MakeFirstOrderRevolvedSurfaces rewrites the surfaces from index i0 on
// that are revolutions of a line into lower-order forms where possible:
// a revolution in a plane perpendicular to the axis becomes a degree
// (1, 1) plane, and a cylinder is transposed so that it is recognized
// as a surface of extrusion.
func (s *SShell) MakeFirstOrderRevolvedSurfaces(pt, axis geom.Vector, i0 int) {
	s.makeFirstOrderRevolvedRange(pt, axis, i0, len(s.Surface))
}

// makeFirstOrderRevolvedRange is MakeFirstOrderRevolvedSurfaces for
// the surfaces from index i0 up to i1.
func (s *SShell) makeFirstOrderRevolvedRange(pt, axis geom.Vector, i0, i1 int) {
	for i := i0; i < i1; i++ {
		srf := &s.Surface[i]

		// Revolution of a line; this is potentially a plane, which we can
		// rewrite to have degree (1, 1).
		if srf.DegM != 1 || srf.DegN != 2 {
			continue
		}
		// close start, far start, far finish
		var cs, fs, ff geom.Vector
		d0 := srf.Ctrl[0][0].DistanceToLine(pt, axis)
		d1 := srf.Ctrl[1][0].DistanceToLine(pt, axis)

		if d0 > d1 {
			cs = srf.Ctrl[1][0]
			fs = srf.Ctrl[0][0]
			ff = srf.Ctrl[0][2]
		} else {
			cs = srf.Ctrl[0][0]
			fs = srf.Ctrl[1][0]
			ff = srf.Ctrl[1][2]
		}

		// origin close, origin far
		oc := cs.ClosestPointOnLine(pt, axis)
		of := fs.ClosestPointOnLine(pt, axis)

		if oc.Equals(of) {
			// This is a plane, not a (non-degenerate) cone.
			oldn := srf.NormalAt(0.5, 0.5)

			u := fs.Minus(of)
			v := axis.Cross(u).WithMagnitude(1)

			vm := ff.Minus(of).Dot(v)
			v = v.ScaledBy(vm)

			srf.DegM = 1
			srf.DegN = 1
			srf.Ctrl[0][0] = of
			srf.Ctrl[0][1] = of.Plus(u)
			srf.Ctrl[1][0] = of.Plus(v)
			srf.Ctrl[1][1] = of.Plus(u).Plus(v)
			srf.Weight[0][0] = 1
			srf.Weight[0][1] = 1
			srf.Weight[1][0] = 1
			srf.Weight[1][1] = 1

			if oldn.Dot(srf.NormalAt(0.5, 0.5)) < 0 {
				srf.Ctrl[0][0], srf.Ctrl[1][0] = srf.Ctrl[1][0], srf.Ctrl[0][0]
				srf.Ctrl[0][1], srf.Ctrl[1][1] = srf.Ctrl[1][1], srf.Ctrl[0][1]
			}
			continue
		}

		if math.Abs(d0-d1) < lengthEps {
			// This is a cylinder; so transpose it so that we'll recognize
			// it as a surface of extrusion.
			sn := *srf

			// Transposing u and v flips the normal, so reverse u to
			// flip it again and put it back where we started.
			sn.DegM = 2
			sn.DegN = 1
			for dm := range 2 {
				for dn := range 3 {
					sn.Ctrl[dn][dm] = srf.Ctrl[1-dm][dn]
					sn.Weight[dn][dm] = srf.Weight[1-dm][dn]
				}
			}

			*srf = sn
			continue
		}
	}
}

// MakeFromTransformationOf applies (translate, rotate, scale) to every
// surface and curve of src, keeping their original handles.
// MakeFromTransformationOf adds the surfaces and curves of a, scaled,
// then rotated, then translated, keeping their handles.
func (s *SShell) MakeFromTransformationOf(a *SShell, t geom.Vector, q geom.Quaternion, scale float64) {
	// Its parts are a's, moved on past what s holds already, which is
	// then one part before them.
	switch {
	case len(s.Surface) == 0:
		s.parts = partStarts(a, 0)
	case len(a.Surface) > 0:
		s.parts = append(partStarts(s, 0), partStarts(a, len(s.Surface))...)
	}
	s.BooleanFailed = false
	s.Tol = s.Tol.Or(a.Tol)
	s.takeFiner(a)
	s.takePace(a)
	for i := range a.Surface {
		ss := FromTransformationOf(&a.Surface[i], t, q, scale, true)
		ss.Tol = s.Tol
		s.Surface = append(s.Surface, ss)
	}

	for i := range a.Curve {
		s.Curve = append(s.Curve, FromTransformationOfSCurve(&a.Curve[i], t, q, scale))
	}
}

// TriangulateInto triangulates every surface in the shell and appends
// the resulting triangles to mesh. See SSurface.TrimBuilt for the
// untrimmed case.
//
// The surfaces are triangulated at once, each into a mesh of its own;
// the meshes are joined in the surfaces' order, so the result doesn't
// depend on the timing.
func (s *SShell) TriangulateInto(mesh *SMesh) {
	ms := s.TriangulateBySurface()
	for i := range ms {
		mesh.Triangles = append(mesh.Triangles, ms[i].Triangles...)
		mesh.StraysAs(&ms[i])
	}
}

// TriangulateToMeasure is TriangulateInto for a mesh whose volume and area
// are wanted, and not that no two of its faces cross: each surface is
// meshed by itself, and the search for crossings (mendCrossings), which on
// a mesh much finer than the shell's trims takes about ten times what the
// meshing does, is left out. A surface whose mesh strays from it is meshed
// again by the constrained Delaunay mesher, without asking whether that
// mesh is unsound: the ear clipper's of a dish's cone about a pocket folds
// over itself, an eighth too large at any tolerance.
func (s *SShell) TriangulateToMeasure(mesh *SMesh) {
	ms, strays := s.triangulateEach()
	for i := range ms {
		if strays[i] {
			ms[i].Triangles = nil
			s.Surface[i].triangulate(s, &ms[i], meshCDT)
		}
		mesh.Triangles = append(mesh.Triangles, ms[i].Triangles...)
	}
}

// TriangulateBySurface is the triangles TriangulateInto makes, each
// surface's apart, in the order of the shell's surfaces: to tell, of a
// point of the mesh, which surface it stands for.
func (s *SShell) TriangulateBySurface() []SMesh {
	ms, _ := s.triangulateBySurface(false)
	return ms
}

// triangulateBySurface is TriangulateBySurface, and whether a mesh mended
// where it crossed another left its surface; asked is
// mendDelaunayCrossings'.
func (s *SShell) triangulateBySurface(asked bool) (ms []SMesh, off bool) {
	ms, strays := s.triangulateEach()
	// Each part of an assembly is mended alone: a part's mesh crossing
	// another's, where they touch, as about a hinge's pin, is no fault
	// of either, and checked together every part's triangles would be
	// searched against all the others' at each regeneration.
	for _, part := range s.surfaceParts() {
		if len(part) == len(s.Surface) {
			surfs := make([]*SSurface, len(s.Surface))
			for i := range s.Surface {
				surfs[i] = &s.Surface[i]
			}
			off = s.mendCrossings(ms, strays, surfs, asked)
			break
		}
		pms, pstrays, surfs := make([]SMesh, len(part)), make([]bool, len(part)), make([]*SSurface, len(part))
		for k, i := range part {
			pms[k], pstrays[k], surfs[k] = ms[i], strays[i], &s.Surface[i]
		}
		off = s.mendCrossings(pms, pstrays, surfs, asked) || off
		for k, i := range part {
			ms[i] = pms[k]
		}
	}
	return ms, off
}

// triangulateEach meshes each surface by itself, and tells which of the
// meshes stray from their surfaces (SSurface.triangulate).
func (s *SShell) triangulateEach() (ms []SMesh, strays []bool) {
	ms = make([]SMesh, len(s.Surface))
	strays = make([]bool, len(s.Surface))
	if len(s.Surface) < 2 || par.Workers() < 2 || s.pace != nil {
		for i := range s.Surface {
			s.paced()
			strays[i] = s.Surface[i].triangulate(s, &ms[i], meshByTol)
		}
	} else {
		par.For(len(s.Surface), func(i int) {
			s.checkStop()
			strays[i] = s.Surface[i].triangulate(s, &ms[i], meshByTol)
		})
	}
	return ms, strays
}

// Assembled tells whether the shell is of parts put side by side
// (MakeFromAssemblyOf), which may stand in one another, and not of one
// solid.
func (s *SShell) Assembled() bool { return len(s.parts) > 1 }

// surfaceParts are the shell's surfaces, by index, in the parts of an
// assembly (MakeFromAssemblyOf), each part's surfaces in order; a shell
// made any other way is one part.
func (s *SShell) surfaceParts() [][]int {
	starts := s.parts
	if len(starts) == 0 {
		starts = []int{0}
	}
	var out [][]int
	for k, from := range starts {
		to := len(s.Surface)
		if k+1 < len(starts) {
			to = starts[k+1]
		}
		part := make([]int, 0, to-from)
		for i := from; i < to; i++ {
			part = append(part, i)
		}
		out = append(out, part)
	}
	return out
}

// partStarts are where the parts of shell a start among its surfaces,
// moved on by base: a's own parts, or a alone.
func partStarts(a *SShell, base int) []int {
	if len(a.Surface) == 0 {
		return nil
	}
	if len(a.parts) == 0 {
		return []int{base}
	}
	out := make([]int, len(a.parts))
	for i, p := range a.parts {
		out[i] = base + p
	}
	return out
}

// TriangulateInto is the per-surface version: build the uv-space trim
// polygon via the surface's own STrimBy list (resolved against shell),
// triangulate it (ear-clipping for degree (1,1) planes, the adaptive uv
// grid for curved surfaces), then map every uv-space vertex/normal back
// to 3-D via PointAt/NormalAt and flip the winding to match the
// trim-contour orientation convention.
func (s *SSurface) TriangulateInto(shell *SShell, mesh *SMesh) {
	s.triangulate(shell, mesh, meshByTol)
}

// meshWith is which mesher triangulate uses.
type meshWith uint8

const (
	// meshByTol takes the tolerance's mesher for a curved surface and
	// the ear clipper for a plane.
	meshByTol meshWith = iota
	// meshCDT takes the constrained Delaunay mesher, as the mender asks
	// for a face the ear clipper meshed badly.
	meshCDT
	// meshEar takes the ear clipper, as the mender asks for a curved
	// face whose Delaunay mesh crosses the shell's.
	meshEar
)

// byCDT reports whether triangulate with meshByTol meshes s by the
// constrained Delaunay mesher.
func (s *SSurface) byCDT() bool { return s.Tol.Mesher() == MesherCDT && !s.flat() }

// triangulate is TriangulateInto, by the mesher with asks for, the
// ear clipper where the constrained Delaunay mesher refuses. It tells
// whether the ear clipper's mesh of a curved surface strays
// (earMeshStrays), or holds a sliver (earMeshSlivers), and may cross
// the faces beyond.
func (s *SSurface) triangulate(shell *SShell, mesh *SMesh, with meshWith) (strays bool) {
	s.forgetGuess()
	if len(s.Trim) == 0 && !s.TrimBuilt {
		// See SSurface.TrimBuilt: a constructor that doesn't build
		// trims yet.
		s.triangulateUntrimmedGrid(mesh)
		return false
	}

	var el SEdgeList
	s.MakeEdgesInto(shell, &el, true, nil)

	var poly SPolygon
	if !el.assembleTrimPolygon(&poly) {
		// failed to assemble polygon to trim nurbs surface in uv space
		return false
	}

	// The tolerance's mesher is for curved surfaces (Mesher). A plane's
	// mesh is its trims' points alone, which the ear clipper takes as
	// well; Delaunay's, among the fitted trims of a fillet tangent to the
	// plane, joined three points of a trim a micrometre off one line and
	// left a chord crossing the fillet's first row (the rib rounded all
	// over, TestFilletRibAllOverOracleCDT). A plane the mender asks for
	// is still meshed by the CDT.
	cdt := with == meshCDT || with == meshByTol && s.byCDT()
	start := len(mesh.Triangles)
	if s.flat() {
		if !cdt || poly.cdtTriangulateInto(mesh, s) != nil {
			mesh.Triangles = mesh.Triangles[:start]
			poly.UvTriangulateInto(mesh, s)
		}
	} else {
		// By the tolerance, the CDT gives a face back to the ear clipper
		// past its budget (cdtBudgetPerCell); the mender's asking for it
		// holds. A face given back is the ear clipper's as before the CDT
		// was the default: told to the mender where it strays.
		budget := 0
		if with == meshByTol {
			budget = -1
		}
		var err error
		if cdt {
			err = poly.cdtTriangulateBudgetInto(mesh, s, budget)
			if errors.Is(err, errCDTBudget) {
				cdt = false
			}
		}
		if !cdt || err != nil {
			mesh.Triangles = mesh.Triangles[:start]
			poly.uvGridTriangulateInto(mesh, s, &el)
			s.splitTrimDiagonals(shell, mesh, start, &el)
			strays = !cdt && s.earMeshStrays(mesh.Triangles[start:])
		}
	}

	meta := STriMeta{Face: shell.displayFace(s), RGBA: s.Color}
	off := s.trimPointsOff(shell)
	at := func(uv geom.Vector) geom.Vector {
		if p, ok := off[[2]float64{uv.X, uv.Y}]; ok {
			return p
		}
		return s.PointAt(uv.X, uv.Y)
	}
	for i := start; i < len(mesh.Triangles); i++ {
		t := &mesh.Triangles[i]
		t.Meta = meta
		t.NA = s.NormalAt(t.A.X, t.A.Y)
		t.NB = s.NormalAt(t.B.X, t.B.Y)
		t.NC = s.NormalAt(t.C.X, t.C.Y)
		t.A = at(t.A)
		t.B = at(t.B)
		t.C = at(t.C)
		// Works out that the chosen contour direction is inconsistent
		// with the triangle direction.
		t.FlipNormal()
	}
	// A trim along a pole (openPoles) has two corners at one point:
	// the triangles on it have no area and would join the pole to
	// itself.
	kept := mesh.Triangles[:start]
	for _, t := range mesh.Triangles[start:] {
		if t.A.Equals(t.B) || t.B.Equals(t.C) || t.C.Equals(t.A) {
			continue
		}
		kept = append(kept, t)
	}
	mesh.Triangles = kept
	if !cdt && !strays {
		strays = earMeshSlivers(mesh.Triangles[start:])
	}
	return strays
}

// trimPointsOff are the points of the surface's trims that it misses
// by more than LengthEps, or all of them for a surface that snaps to
// them, by their parameters on it: a file's edges lie on their faces
// only within its tolerance, and the mesh's vertices on a trim must be
// the trim's own, which the face beyond it shares, or the two meshes
// part there. Trims the kernel made lie on their surfaces, and none are
// listed.
func (s *SSurface) trimPointsOff(shell *SShell) map[[2]float64]geom.Vector {
	var out map[[2]float64]geom.Vector
	for i := range s.Trim {
		sc := shell.FindCurve(s.Trim[i].Curve)
		if sc == nil {
			continue
		}
		for _, cp := range trimRangeOf(sc, &s.Trim[i]) {
			var u, v float64
			s.ClosestPointToUV(cp.P, &u, &v, true)
			if s.SnapToTrims || s.PointAt(u, v).Minus(cp.P).Magnitude() > geom.LengthEps {
				if out == nil {
					out = map[[2]float64]geom.Vector{}
				}
				out[[2]float64{u, v}] = cp.P
			}
		}
	}
	return out
}

// trimRangeOf are the points of sc that the trim stb takes, from its
// start to its finish, as makeTrimEdgesInto walks them. A point of the
// curve past the trim lies off the patch, and its closest point, held
// at the patch's side, can be a trim point's own parameters: listed as
// a point the surface misses, it took that trim point's place in the
// mesh (a line along a cap's edge through the seam of the other
// operand's cylinder, two loops either side of a helix's axis at a
// pitch of 11, put the cap's far corner on the cylinder's mesh).
func trimRangeOf(sc *SCurve, stb *STrimBy) []SCurvePt {
	var out []SCurvePt
	walkTrim(sc, stb, func(i int, edge, start bool) {
		if edge || start {
			out = append(out, sc.Points[i])
		}
	})
	return out
}

// walkTrim calls visit with the index of each point of sc in the order
// the trim stb takes them, backwards along the curve for a Backwards
// trim, with edge set where the chord ending at the point is the trim's
// and start where the point is the trim's StartP. The trim
// starts at StartP and stops at FinishP, and runs on to the curve's end
// where its FinishP is not among the points. makeTrimEdgesInto and
// trimRangeOf both walk so, and so take the same points.
func walkTrim(sc *SCurve, stb *STrimBy, visit func(i int, edge, start bool)) {
	first, last, increment := 0, len(sc.Points)-1, 1
	if stb.Backwards {
		first, last, increment = len(sc.Points)-1, 0, -1
	}
	in := false
	for i := first; i != last+increment; i += increment {
		pt := sc.Points[i].P
		atStart, atFinish := pt.Equals(stb.StartP), pt.Equals(stb.FinishP)
		visit(i, in, atStart)
		if atStart {
			in = true
		}
		if atFinish {
			in = false
		}
	}
}

// displayFace is what the triangles of srf carry as their face: its
// entity, or for a surface no entity names its Origin, the smallest of
// its sheet's so that the patches of one face carry one. The edges
// between two faces are drawn where their triangles' faces differ, and
// a face is picked by it, so faces with only an Origin, a fillet's or
// a Boolean tool's, are drawn apart and picked as others are (roadmap
// 14.1).
func (s *SShell) displayFace(srf *SSurface) FaceID {
	if srf.Face != 0 || srf.Origin == 0 {
		return srf.Face
	}
	o := srf.Origin
	if srf.Sheet != 0 && s != nil {
		for i := range s.Surface {
			t := &s.Surface[i]
			if t.Sheet == srf.Sheet && t.Face == 0 && t.Origin != 0 && t.Origin < o {
				o = t.Origin
			}
		}
	}
	return FaceID(o)
}

// triangulateUntrimmedGrid samples the surface on a regular (u, v)
// grid, keeping only cells whose center is inside srf.Bsp (when
// present). This is the pre-item-3 triangulator, now used only as
// the fallback for surfaces with no trim curves at all.
func (s *SSurface) triangulateUntrimmedGrid(mesh *SMesh) {
	const n = 16
	for j := range n {
		for i := range n {
			u0 := float64(i) / float64(n)
			u1 := float64(i+1) / float64(n)
			v0 := float64(j) / float64(n)
			v1 := float64(j+1) / float64(n)
			// Test the cell center; keep the cell only if it's inside
			// the trim region.
			if s.Bsp != nil {
				uc := (u0 + u1) / 2
				vc := (v0 + v1) / 2
				if s.Bsp.ClassifyPoint(geom.Point2d{U: uc, V: vc}, geom.Point2d{}, s) == BspUvOutside {
					continue
				}
			}
			p00 := s.PointAt(u0, v0)
			p10 := s.PointAt(u1, v0)
			p11 := s.PointAt(u1, v1)
			p01 := s.PointAt(u0, v1)
			meta := STriMeta{Face: s.Face, RGBA: s.Color}
			mesh.AddTriangle3(meta, p00, p10, p11)
			mesh.AddTriangle3(meta, p00, p11, p01)
		}
	}
}

// MakeEdgesInto extracts the trim edges of every surface as SEdge
// entries. When a surface has no trim, emits the four boundary
// edges of the surface's uv rectangle.
func (s *SShell) MakeEdgesInto(el *SEdgeList) {
	for i := range s.Surface {
		s.Surface[i].MakeEdgesInto(s, el, false, nil)
	}
}

// MakeEdgesInto emits the pwl edges of every trim curve of srf, in uv
// space (asUV) or xyz. When useCurvesFrom is non-nil, each trim's curve
// is replaced by its split copy (newH) in that shell; that is used by
// the Booleans, since the curves from the output shell are split
// against any intersecting surfaces (and the originals aren't).
func (s *SSurface) MakeEdgesInto(shell *SShell, sel *SEdgeList, asUV bool, useCurvesFrom *SShell) {
	start := len(sel.Edges)
	defer func() {
		if asUV {
			s.openPoles(sel, start)
		}
	}()
	// A point the trims of a file's face share, where one ends and the
	// next starts, has one place in the parameters: where the surface's
	// derivative along a side vanishes at a corner, as at the end of a
	// fillet written as a patch, the closest point to it is the same in
	// space a range of parameters wide, and the search from each trim's
	// last point found a different one, so the outline didn't close. The
	// kernel's own surfaces search as they did: the last bits of their
	// trims' parameters are what the goldens record.
	var uvOf map[geom.Vector]geom.Vector
	if asUV && s.SnapToTrims {
		uvOf = map[geom.Vector]geom.Vector{}
	}
	for i := range s.Trim {
		stb := &s.Trim[i]
		sc := shell.FindCurve(stb.Curve)
		if sc == nil {
			continue
		}

		if useCurvesFrom != nil {
			sc = useCurvesFrom.FindCurve(sc.NewH)
			if sc == nil {
				continue
			}
		}

		s.makeTrimEdgesInto(sel, asUV, sc, stb, uvOf)
	}
}

// openPoles mends the uv trim edges from start on in sel where they
// meet a pole: a side of the patch that the surface folds to one
// point, as a cone's apex or a sphere's pole. The point's parameters
// there are any along that side, and the closest point the search
// finds puts every trim through it at one end of the side, so that a
// trim running up to the pole crosses the patch's uv square on a
// diagonal and the outline cuts off part of the face. Each edge's end
// at a pole takes, along the side, the parameter of the edge's other
// end, as the curve reaches the pole; a trim that leaves the pole
// where another came in is joined to it by an edge along the side,
// of no length on the surface (roadmap 24.2).
func (s *SSurface) openPoles(sel *SEdgeList, start int) {
	if s.DegM < 1 || s.DegN < 1 {
		return
	}
	ps := newPoleSides(s)
	side, along := ps.side, alongSide
	type end struct {
		i  int
		ok bool
	}
	var in, out [4]end
	var many [4]bool
	n := len(sel.Edges)
	for i := start; i < n; i++ {
		e := &sel.Edges[i]
		ka, kb := side(e.A), side(e.B)
		if ka >= 0 && kb >= 0 {
			continue
		}
		if ka >= 0 {
			along(&e.A, e.B, ka)
			many[ka] = many[ka] || out[ka].ok
			out[ka] = end{i, true}
		}
		if kb >= 0 {
			along(&e.B, e.A, kb)
			many[kb] = many[kb] || in[kb].ok
			in[kb] = end{i, true}
		}
	}
	for k := range 4 {
		if many[k] || !in[k].ok || !out[k].ok {
			continue
		}
		a, b := sel.Edges[in[k].i], sel.Edges[out[k].i]
		if !a.B.Equals(b.A) {
			sel.AddEdge(a.B, b.A, a.AuxA, a.AuxB, 0)
		}
	}
}

// foldsSide reports whether the surface folds side k of its uv square
// (0 to 3: u = 0, u = 1, v = 0, v = 1) to one point.
func (s *SSurface) foldsSide(k int) bool {
	var a, b, c geom.Vector
	if k < 2 {
		u := float64(k)
		a, b, c = s.PointAt(u, 0), s.PointAt(u, 0.5), s.PointAt(u, 1)
	} else {
		v := float64(k - 2)
		a, b, c = s.PointAt(0, v), s.PointAt(0.5, v), s.PointAt(1, v)
	}
	return a.Equals(b) && a.Equals(c)
}

// makeTrimEdgesInto walks sc's pwl from stb's start to its finish
// (backwards if stb says so), emitting edges in uv or xyz.
func (s *SSurface) makeTrimEdgesInto(sel *SEdgeList, asUV bool, sc *SCurve, stb *STrimBy, uvOf map[geom.Vector]geom.Vector) {
	var prev geom.Vector
	backwards := 0
	if stb.Backwards {
		backwards = 1
	}
	walkTrim(sc, stb, func(i int, edge, _ bool) {
		pt := sc.Points[i].P
		tpt := pt
		if asUV {
			if uv, ok := uvOf[pt]; ok {
				tpt = uv
			} else {
				var u, v float64
				s.ClosestPointToUV(pt, &u, &v, true)
				tpt = geom.Vector{X: u, Y: v}
				if uvOf != nil {
					uvOf[pt] = tpt
				}
			}
		}
		if edge {
			sel.AddEdge(prev, tpt, int(sc.H.V), backwards, 0)
		}
		prev = tpt // either uv or xyz, depending on flags
	})
}

// MakeSectionEdgesInto reports the trim curves of the shell's planar
// faces that lie in the plane n. p = d: exactly into sbl where it can,
// otherwise as pwl edges into sel.
func (s *SShell) MakeSectionEdgesInto(n geom.Vector, d float64, sel *SEdgeList, sbl *SBezierList) {
	for i := range s.Surface {
		if s.Surface[i].CoincidentWithPlane(n, d) {
			s.Surface[i].MakeSectionEdgesInto(s, sel, sbl)
		}
	}
}

// ExactSurfaceTangentAt is the direction, at p, of the curve where srfA
// meets srfB, pointing along dir.
func (s *SSurface) ExactSurfaceTangentAt(p geom.Vector, srfA, srfB *SSurface, dir geom.Vector) geom.Vector {
	var puva, puvb geom.Point2d
	srfA.ClosestPointTo(p, &puva, true)
	srfB.ClosestPointTo(p, &puvb, true)
	ts := srfA.NormalAtUv(puva).Cross(srfB.NormalAtUv(puvb))
	ts = ts.WithMagnitude(1)
	if ts.Dot(dir) < 0 {
		ts = ts.ScaledBy(-1)
	}
	return ts
}

// MakeSectionEdgesInto reports our trim curves. If a trim curve is
// exact and sbl is not nil, then add its exact form to sbl. Otherwise,
// add its piecewise linearization to sel.
func (s *SSurface) MakeSectionEdgesInto(shell *SShell, sel *SEdgeList, sbl *SBezierList) {
	for k := range s.Trim {
		stb := &s.Trim[k]
		sc := shell.FindCurve(stb.Curve)
		sb := &sc.Exact

		switch {
		case sbl != nil && sc.IsExact && (sb.Degree != 1 || sel == nil):
			var ts, tf float64
			if stb.Backwards {
				tf, _ = sb.ClosestPointTo(stb.StartP, true)
				ts, _ = sb.ClosestPointTo(stb.FinishP, true)
			} else {
				ts, _ = sb.ClosestPointTo(stb.StartP, true)
				tf, _ = sb.ClosestPointTo(stb.FinishP, true)
			}
			var junkBef, keepAft SBezier
			sb.SplitAt(ts, &junkBef, &keepAft)
			// In the kept piece, the range that used to go from ts to 1
			// now goes from 0 to 1; so rescale tf appropriately.
			tf = (tf - ts) / (1 - ts)

			var keepBef, junkAft SBezier
			keepAft.SplitAt(tf, &keepBef, &junkAft)
			snapSectionEnds(&keepBef, stb, s.Tol.ChordTolMm())

			sbl.Curves = append(sbl.Curves, keepBef)

		case sbl != nil && sel == nil && !sc.IsExact:
			// We must approximate this trim curve, as piecewise cubic sections.
			srfA := shell.FindSurface(sc.SurfA)
			srfB := shell.FindSurface(sc.SurfB)

			start, finish := stb.StartP, stb.FinishP
			if stb.Backwards {
				start, finish = finish, start
			}

			sp := 0
			for ; sp < len(sc.Points); sp++ {
				if start.Equals(sc.Points[sp].P) {
					break
				}
			}
			if sp >= len(sc.Points) {
				return
			}
			fp := sp
			for ; fp < len(sc.Points); fp++ {
				if finish.Equals(sc.Points[fp].P) {
					break
				}
			}
			if fp >= len(sc.Points) {
				return
			}
			// So now the curve we want goes from elem[sp] to elem[fp]

			for sp < fp {
				// Initially, we'll try approximating the entire trim curve
				// as a single Bezier segment
				fpt := fp

				for {
					// So construct a cubic Bezier with the correct endpoints
					// and tangents for the current span.
					st := sc.Points[sp].P
					ft := sc.Points[fpt].P
					sf := ft.Minus(st)
					m := sf.Magnitude() / 3

					var stan, ftan geom.Vector
					if srfA != nil && srfB != nil {
						stan = s.ExactSurfaceTangentAt(st, srfA, srfB, sf)
						ftan = s.ExactSurfaceTangentAt(ft, srfA, srfB, sf)
					} else {
						// A face it was made between is gone, as the one two
						// solids of different colours are united across.
						stan, ftan = sc.tangentAlong(sp, sf), sc.tangentAlong(fpt, sf)
					}

					sb := SBezierFrom4(st,
						st.Plus(stan.WithMagnitude(m)),
						ft.Minus(ftan.WithMagnitude(m)),
						ft)

					// And test how much this curve deviates from the
					// intermediate points (if any).
					tooFar := false
					for i := sp + 1; i <= fpt-1; i++ {
						p := sc.Points[i].P
						t, _ := sb.ClosestPointTo(p, false)
						pp := sb.PointAt(t)
						if pp.Minus(p).Magnitude() > s.Tol.ChordTolMm()/2 {
							tooFar = true
							break
						}
					}

					if tooFar {
						// Deviates by too much, so try a shorter span
						fpt--
						continue
					}
					// Okay, so use this piece and break.
					sbl.Curves = append(sbl.Curves, sb)
					break
				}

				// And continue interpolating, starting wherever the curve
				// we just generated finishes.
				sp = fpt
			}

		case sel != nil:
			s.makeTrimEdgesInto(sel, false, sc, stb, nil)
		}
	}
}

// tangentAlong is the curve's direction at its point k, pointing along
// dir, as its points tell it: that of the parabola through the point and
// the two nearest it.
func (sc *SCurve) tangentAlong(k int, dir geom.Vector) geom.Vector {
	n := len(sc.Points)
	i := min(max(k-1, 0), max(n-3, 0))
	if n < 3 {
		return dir
	}
	a, b, c := sc.Points[i].P, sc.Points[i+1].P, sc.Points[i+2].P
	ab, bc := b.Minus(a), c.Minus(b)
	la, lb := ab.Magnitude(), bc.Magnitude()
	if la < geom.LengthEps || lb < geom.LengthEps {
		return dir
	}
	// The slopes of the chords, and how fast they change along it.
	sa, sb := ab.ScaledBy(1/la), bc.ScaledBy(1/lb)
	turn := sb.Minus(sa).ScaledBy(1 / (la + lb))
	at := [3]float64{-la, 0, lb}[k-i]
	mid := sa.Plus(turn.ScaledBy(la))
	t := mid.Plus(turn.ScaledBy(2 * at))
	if t.Dot(dir) < 0 {
		t = t.ScaledBy(-1)
	}
	return t
}

// snapSectionEnds moves the ends of sb, a trim's piece of its exact
// curve, onto the trim's own end points where they lie apart by more
// than LengthEps but within tol. A trim's ends are the vertices the
// faces round it share; its exact curve can pass a little off one, as
// a crease line a fillet's foot was cut from does by a few millionths,
// and the piece of the curve nearest it then leaves the face's loop
// open by that much: STEP export drops a face whose loop doesn't close.
func snapSectionEnds(sb *SBezier, stb *STrimBy, tol float64) {
	start, finish := stb.StartP, stb.FinishP
	if stb.Backwards {
		start, finish = finish, start
	}
	snap := func(at *geom.Vector, want geom.Vector) {
		if d := at.Minus(want).Magnitude(); d > geom.LengthEps && d <= tol {
			*at = want
		}
	}
	snap(&sb.Ctrl[0], start)
	snap(&sb.Ctrl[sb.Degree], finish)
}

// RemapFaces rewrites each surface's face to the group's copy
// copyNumber of it.
func (s *SShell) RemapFaces(group ShellGroup, remap int) {
	for i := range s.Surface {
		ss := &s.Surface[i]
		face := core.HEntity{V: uint32(ss.Face)}
		if face == core.NoEntity {
			continue
		}

		face = group.Remap(face, remap)
		ss.Face = FaceID(face.V)
	}
}

// RemapFaces rewrites each triangle's face to the group's copy
// copyNumber of it.
func (m *SMesh) RemapFaces(group ShellGroup, remap int) {
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		face := core.HEntity{V: uint32(tr.Meta.Face)}
		if face == core.NoEntity {
			continue
		}

		face = group.Remap(face, remap)
		tr.Meta.Face = FaceID(face.V)
	}
}

// FindCurve returns the SCurve with the given handle, or nil if not found.
func (s *SShell) FindCurve(h core.HSCurve) *SCurve {
	if s == nil {
		return nil
	}
	// A shell's curves are numbered in order from 1 as they are added
	// (addAndAssignCurveID), so the curve is most often at h-1. Where a
	// Boolean dropped some (dropUntrimmed) the rest are still in order,
	// and halving finds it: a scan for each trim was a sixth of building
	// a solid's topology. A shell numbered otherwise is scanned. Handles
	// are unique, so the curve found is the one the scan would find.
	if i := int(h.V) - 1; i >= 0 && i < len(s.Curve) && s.Curve[i].H == h {
		return &s.Curve[i]
	}
	if i := sort.Search(len(s.Curve), func(i int) bool { return s.Curve[i].H.V >= h.V }); i < len(s.Curve) && s.Curve[i].H == h {
		return &s.Curve[i]
	}
	for i := range s.Curve {
		if s.Curve[i].H == h {
			return &s.Curve[i]
		}
	}
	return nil
}

// FindSurface returns the SSurface with the given handle, or nil if not found.
func (s *SShell) FindSurface(h core.HSSurface) *SSurface {
	if s == nil {
		return nil
	}
	// As FindCurve: surfaces are numbered in order from 1.
	if i := int(h.V) - 1; i >= 0 && i < len(s.Surface) && s.Surface[i].H == h {
		return &s.Surface[i]
	}
	if i := sort.Search(len(s.Surface), func(i int) bool { return s.Surface[i].H.V >= h.V }); i < len(s.Surface) && s.Surface[i].H == h {
		return &s.Surface[i]
	}
	for i := range s.Surface {
		if s.Surface[i].H == h {
			return &s.Surface[i]
		}
	}
	return nil
}

// FindCurveBySurface returns all curves that reference the given surface as
// either SurfA or SurfB.
func (s *SShell) FindCurveBySurface(h core.HSSurface) []*SCurve {
	if s == nil {
		return nil
	}
	var out []*SCurve
	for i := range s.Curve {
		if s.Curve[i].SurfA == h || s.Curve[i].SurfB == h {
			out = append(out, &s.Curve[i])
		}
	}
	return out
}

// Clone is a copy of the shell that shares nothing with it, to the bit:
// the surfaces with their trims, the curves with their points, and the
// tolerance it is followed at. What is built from them for a Boolean or
// a triangulation (the trims' BSPs and edge lists) is left for the copy
// to build again.
func (s *SShell) Clone() SShell {
	out := SShell{Tol: s.Tol, finer: s.finer, BooleanFailed: s.BooleanFailed, Fused: s.Fused, Touch: slices.Clone(s.Touch), pace: s.pace, stop: s.stop}
	out.Surface = make([]SSurface, len(s.Surface))
	for i := range s.Surface {
		ss := s.Surface[i]
		ss.Trim = append([]STrimBy(nil), ss.Trim...)
		ss.Bsp = nil
		ss.Edges = SEdgeList{}
		ss.curvedEdges = SEdgeList{}
		// The search grids are filled by whichever search runs first:
		// shared, the copy's searches would move the last bits of the
		// original's.
		ss.guess, ss.rays = nil, nil
		out.Surface[i] = ss
	}
	out.Curve = make([]SCurve, len(s.Curve))
	for i := range s.Curve {
		sc := s.Curve[i]
		sc.Points = append([]SCurvePt(nil), sc.Points...)
		out.Curve[i] = sc
	}
	return out
}
