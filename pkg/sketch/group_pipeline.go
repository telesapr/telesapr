package sketch

import (
	"context"
	"math"
	"runtime/trace"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/par"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/srf"
)

// AssembleLoops converts this group's visible, non-construction
// entities into Bezier curves and assembles them into closed loops: the
// outer loops grouped with their holes go into g.BezierLoops (and their
// pwl into g.PolyLoops), the leftovers into g.BezierOpens.
func (g *Group) AssembleLoops(sk *Sketch, rt EntityBezierResolver) (allClosed, allCoplanar, allNonZeroLen bool) {
	var sbl srf.SBezierList

	for i := range sk.Entities {
		e := &sk.Entities[i]
		if e.Group != g.H {
			continue
		}
		if e.Construction {
			continue
		}
		if e.ForceHidden {
			continue
		}

		first := sbl.Len()
		GenerateEntityBeziers(e, &sbl, rt)
		if e.Type == core.EntityTTFText {
			sbl.Curves = append(sbl.Curves[:first], srf.ProfileOutline(sbl.Curves[first:])...)
		}
	}

	allNonZeroLen = true
	for _, sb := range sbl.Curves {
		i := 1
		for ; i <= sb.Degree; i++ {
			if !sb.Ctrl[i].Equals(sb.Ctrl[0]) {
				break
			}
		}
		if i > sb.Degree {
			// This is a zero-length edge.
			allNonZeroLen = false
			g.PolyError.ErrorPoint = sb.Ctrl[0]
			return
		}
	}

	// Try to assemble all these Beziers into loops. The closed loops go into
	// bezierLoops, with the outer loops grouped with their holes. The
	// leftovers, if any, go in bezierOpens.
	g.BezierLoops.FindOuterFacesFrom(&sbl, &g.PolyLoops, nil,
		sk.tol,
		&allClosed, &g.PolyError.NotClosed,
		&allCoplanar, &g.PolyError.ErrorPoint,
		&g.BezierOpens)
	return
}

// GenerateLoops rebuilds this group's loops: for sketch-like groups it
// assembles them from the group's entities and records the polygon
// error, otherwise it just clears them. The self-intersection check is
// slow, so it runs only with the sketch's CheckClosedContour.
func (g *Group) GenerateLoops(sk *Sketch, rt EntityBezierResolver) {
	defer sk.timed(g.H, timingLoops)()
	g.PolyLoops.Clear()
	g.BezierLoops.Clear()
	g.BezierOpens = nil

	if g.Type == GroupDrawing3D || g.Type == GroupDrawingWorkplane ||
		g.IsCopyGroup() || g.Type == GroupLinked {
		allClosed, allCoplanar, allNonZeroLen := g.AssembleLoops(sk, rt)
		switch {
		case !allNonZeroLen:
			g.PolyError.How = int(core.PolyZeroLenEdge)
		case !allCoplanar:
			g.PolyError.How = int(core.PolyNotCoplanar)
		case !allClosed:
			g.PolyError.How = int(core.PolyNotClosed)
		default:
			g.PolyError.How = int(core.PolyGood)
			// The self-intersecting check is kind of slow, so don't run
			// it unless requested.
			if sk.CheckClosedContour {
				if g.PolyLoops.SelfIntersecting(&g.PolyError.ErrorPoint) {
					g.PolyError.How = int(core.PolySelfIntersecting)
				}
			}
		}
	}
}

// GenerateShellAndMesh builds this group's shell (by extrusion,
// revolution, step and repeat, or linking), and combines it with the
// previous group's running shell by the group's Boolean. A group forced
// to a mesh combines meshes instead (see combineMeshes).
func (g *Group) GenerateShellAndMesh(sk *Sketch) {
	defer trace.StartRegion(context.Background(), "solid").End()
	defer sk.timed(g.H, timingSolid)()
	defer func() { g.DisplayDirty = true }()
	// The pace a feature gave the shells it made (srf.SShell.PaceBy) is
	// taken back once the group's solid is made: kept, a cached solid
	// would hold it.
	defer g.dropPace()
	g.BooleanFailed, g.passesSolid = false, false
	g.Problem = GroupProblem{}
	g.Note = ""
	g.forgetTopology()
	g.solidTol = sk.tol
	// A chamfered thread's or a buttress nut's groups are made at a
	// finer tolerance than the sketch's where it needs one
	// (threadSolidTol): the sketch's is set
	// to it while this group's solid is made, which every step below
	// reads, and set back after. solidTol keeps the sketch's, which is
	// what tells a solid made at another regeneration's tolerance.
	if fine, ok := sk.threadSolidTol(g); ok {
		was := sk.tol
		sk.tol = fine
		defer func() { sk.tol = was }()
	}

	srcg := g

	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	// What the group's own steps build into its shell paces as its
	// Boolean does (srf.SShell.PaceBy).
	g.ThisShell.PaceBy(sk.kernelPace())
	g.ThisMesh.Clear()
	g.RunningShell.Clear()
	g.RunningShell.Tol = sk.tol
	g.RunningMesh.Clear()

	// A group left out passes the solid so far through.
	if g.SuppressedBy.V != 0 {
		g.passSolid(sk)
		return
	}

	// A sketch on a face that lost its face says so first.
	if g.faceProblem != "" {
		g.setProblem(nil, "%s", g.faceProblem)
	}
	// A sketch that is no good as a profile says so, as does a solid
	// made from it.
	g.reportPolyProblem(sk)

	// Copies that would leave a group's solid out of the model make none
	// and say so.
	if b, src := sk.lostByCopies(g); b != nil {
		g.setProblem(nil, "no copies are made: they are joined to the solid before %s, which would leave out %s; move %s before %s or after the copies",
			src.DescriptionString(), b.DescriptionString(), b.DescriptionString(), src.DescriptionString())
		g.passesSolid = true
		g.passSolid(sk)
		return
	}

	// Whether a union of two of a step and repeat's copies failed.
	copiesFailed := false
	switch g.Type {
	case GroupTranslate, GroupRotate:
		// A step and repeat gets merged against the group's previous group,
		// not our own previous group.
		srcg = sk.Group(g.OpA)

		if !srcg.Suppress {
			if !g.IsForcedToMesh(sk) {
				copiesFailed = g.generateForStepAndRepeatShell(sk, &srcg.ThisShell, &g.ThisShell, srcg.MeshCombine)
			} else {
				var prevm srf.SMesh
				prevm.MakeFromCopyOf(&srcg.ThisMesh)
				srcg.ThisShell.TriangulateInto(&prevm)
				g.generateForStepAndRepeatMesh(sk, &prevm, &g.ThisMesh, srcg.MeshCombine)
			}
		}
	case GroupMirror:
		srcg = sk.Group(g.OpA)
		if !srcg.Suppress && g.checkMirror(sk) {
			if !g.IsForcedToMesh(sk) {
				src := &srcg.ThisShell
				if g.mirrorsSolid(sk) {
					src = &srcg.RunningShell
				}
				g.generateMirrorShell(sk, src, &g.ThisShell, srcg.MeshCombine)
			} else {
				var prevm srf.SMesh
				if g.MirrorSolid {
					prevm.MakeFromCopyOf(&srcg.RunningMesh)
					srcg.RunningShell.TriangulateInto(&prevm)
				} else {
					prevm.MakeFromCopyOf(&srcg.ThisMesh)
					srcg.ThisShell.TriangulateInto(&prevm)
				}
				g.generateMirrorMesh(sk, &prevm, &g.ThisMesh, srcg.MeshCombine)
			}
		}
	case GroupPathPattern:
		srcg = sk.Group(g.OpA)
		switch {
		case g.IsForcedToMesh(sk):
			g.setProblem(nil, "a pattern along a path is made of solids, not of triangle meshes")
		case !srcg.Suppress && g.checkPattern(sk):
			g.generatePatternShell(sk, &srcg.ThisShell, &g.ThisShell, srcg.MeshCombine)
		}
	case GroupChamfer:
		if g.generateChamferShell(sk) {
			// Circular edges: it made the solid itself.
			return
		}
	case GroupSweep:
		g.generateSweepShell(sk)
	case GroupLoft:
		g.generateLoftShell(sk)
	case GroupHole:
		g.generateHoleShell(sk)
	case GroupWrap:
		if !g.IsForcedToMesh(sk) {
			// It combines the band with the solid so far by Booleans of
			// its own, loop set by loop set where it must.
			g.generateWrapShell(sk)
			return
		}
		g.generateWrapBand(sk)
	case GroupFillet:
		// It edits the solid so far into its running shell; no Boolean.
		g.generateFilletShell(sk)
		return
	case GroupShell:
		// It hollows the solid so far into its running shell, by a
		// Boolean of its own.
		g.generateShellShell(sk)
		return
	case GroupExtrude:
		g.generateExtrudeShell(sk)
	case GroupLathe, GroupRevolve:
		g.generateRevolveShell(sk)
	case GroupHelix:
		g.generateHelixShell(sk)
		g.reportThreadPart(sk)
	case GroupDrawingWorkplane:
		// A cosmetic thread's sketch.
		g.reportThreadPart(sk)
	case GroupLinked:
		g.generateLinkedShell(sk)
	}

	// Surfaces no entity names get an identity from this group, so
	// the edges of the faces they bound can be named.
	// A constructor may have given one a local origin from what made
	// it, which holds when the group makes more or fewer surfaces.
	for i := range g.ThisShell.Surface {
		s := &g.ThisShell.Surface[i]
		switch {
		case s.Face != 0:
		case s.Origin == 0:
			s.Origin = srf.OriginFor(g.H.V, i)
		case s.Origin&^0xffff == 0 && s.Origin&srf.LocalOriginBit != 0:
			s.Origin = srf.OriginFor(g.H.V, int(s.Origin))
		}
	}

	// A builder that made the group's shell anew left it no pace.
	g.ThisShell.PaceBy(sk.kernelPace())
	if srcg.MeshCombine != CombineAssemble {
		g.ThisShell.MergeCoincidentSurfaces()
	}

	// So now we've got the mesh or shell for this group. Combine it with
	// the previous group's mesh or shell with the requested Boolean, and
	// we're done.
	prevg := srcg.RunningMeshGroup(sk)

	// A mirror of the solid so far made the whole of it: no Boolean with
	// what it already holds.
	if g.Type == GroupMirror && g.mirrorsSolid(sk) {
		switch {
		case g.Suppress || srcg.Suppress:
			g.RunningShell.MakeFromCopyOf(&srcg.RunningShell)
			g.RunningMesh = srcg.RunningMesh.ExactCopy()
		case !g.IsForcedToMesh(sk):
			g.RunningShell.MakeFromCopyOf(&g.ThisShell)
			g.RunningShell.MergeCoincidentSurfaces()
			g.BooleanFailed = g.RunningShell.BooleanFailed
		default:
			g.combineMeshes(nil, CombineUnion)
		}
		return
	}

	if !g.IsForcedToMesh(sk) {
		var prevs srf.SShell
		if prevg != nil {
			prevs = prevg.RunningShell
		}
		// A group that adds no solid, as a sketch, passes the solid so far
		// through as it is, whatever its own combine mode: merged, the
		// coplanar faces of the parts of an assembly before it would be
		// joined across parts into faces that don't mesh.
		combines := len(g.ThisShell.Surface) > 0 && !g.Suppress
		g.RunningShell.PaceBy(sk.kernelPace())
		g.generateForBooleanShell(&prevs, &g.ThisShell, &g.RunningShell, srcg.MeshCombine)
		g.StepsInTurn = combines && (copiesFailed || g.RunningShell.BooleanFailed) && (g.Type == GroupTranslate || g.Type == GroupRotate)
		if g.StepsInTurn {
			g.combineStepsInTurn(sk, &prevs, &srcg.ThisShell, srcg.MeshCombine)
		}

		if combines && srcg.MeshCombine != CombineAssemble {
			g.RunningShell.MergeCoincidentSurfaces()
			if !g.RunningShell.BooleanFailed && sk.flatPartsBefore(g) {
				// In the shell, as the kernel leaves it, for what reads
				// that: Check Solid, and the parts' cuts.
				g.RunningShell.BooleanFailed = !shellCloses(&g.RunningShell)
			}
			if sk.makesThread(g) {
				// A fine ridge runs beside the cone it comes out of, and
				// the meshes of the two cross there.
				g.RunningShell.MatchEdgesBeside()
			}
		}

		// If the Boolean failed, then we should note that in the text screen
		// for this group.
		g.BooleanFailed = g.RunningShell.BooleanFailed
		g.noteFused(g.RunningShell.Fused)
	} else {
		g.combineMeshes(prevg, srcg.MeshCombine)
	}
}

// passSolid makes the solid so far at g that of the group before it.
func (g *Group) passSolid(sk *Sketch) {
	if prevg := g.PreviousGroup(sk); prevg != nil {
		g.RunningShell.MakeFromCopyOf(&prevg.RunningShell)
		g.RunningMesh = prevg.RunningMesh.ExactCopy()
	}
}

// dropPace takes away the pace the group's shells were given while its
// solid was made (srf.SShell.PaceBy), where they have one.
func (g *Group) dropPace() {
	if g.ThisShell.Pace() != nil {
		g.ThisShell.PaceBy(nil)
	}
	if g.RunningShell.Pace() != nil {
		g.RunningShell.PaceBy(nil)
	}
}

// stepsOf returns the range of copies a step and repeat makes.
func (g *Group) stepsOf() (n, a0 int) {
	n, a0 = int(g.ValA), 0
	if g.Subtype == GroupOneSided && g.SkipFirst {
		a0++
		n++
	}
	return n, a0
}

// stepTransform is the translation and rotation of step a of n.
func (g *Group) stepTransform(sk *Sketch, a, n int) (geom.Vector, geom.Quaternion) {
	ap := a*2 - stepOffset(g.Subtype, n)

	trans := geom.Vector{
		X: paramFloat(sk, g.H.Param(0)),
		Y: paramFloat(sk, g.H.Param(1)),
		Z: paramFloat(sk, g.H.Param(2)),
	}
	if g.Type == GroupTranslate {
		return trans.ScaledBy(float64(ap)), geom.QuaternionIdentity
	}
	theta := float64(ap) * paramFloat(sk, g.H.Param(3))
	c, sn := libm.Cos(theta), libm.Sin(theta)
	axis := geom.Vector{
		X: paramFloat(sk, g.H.Param(4)),
		Y: paramFloat(sk, g.H.Param(5)),
		Z: paramFloat(sk, g.H.Param(6)),
	}
	q := geom.Quaternion{W: c, X: sn * axis.X, Y: sn * axis.Y, Z: sn * axis.Z}
	// Rotation is centered at t; so A(x - t) + t = Ax + (t - At)
	return trans.Minus(q.Rotate(trans)), q
}

// stepTransforms is stepTransform for every step of n.
func (g *Group) stepTransforms(sk *Sketch, n int) ([]geom.Vector, []geom.Quaternion) {
	ts, qs := make([]geom.Vector, n), make([]geom.Quaternion, n)
	for a := range n {
		ts[a], qs[a] = g.stepTransform(sk, a, n)
	}
	return ts, qs
}

// generateForStepAndRepeatShell makes the transformed copies of steps
// and combines them, a pair at a time.
// It reports whether a union of two of them failed.
func (g *Group) generateForStepAndRepeatShell(sk *Sketch, steps, outs *srf.SShell, forWhat CombineAs) (failed bool) {
	n, a0 := g.stepsOf()
	ts, qs := g.stepTransforms(sk, n)
	return g.unionCopies(sk, steps, outs, forWhat, ts, qs, a0, func(a int) int { return stepRemap(a, n) })
}

// transformedCopies are the copies of steps that ts and qs move it to,
// from a0 on (those before a0 are left empty), with their faces
// remapped by remap.
func (g *Group) transformedCopies(sk *Sketch, steps *srf.SShell, ts []geom.Vector, qs []geom.Quaternion,
	a0 int, remap func(a int) int) []srf.SShell {
	n := len(ts)
	transd := make([]srf.SShell, n)
	par.For(n-a0, func(i int) {
		a := a0 + i
		transd[a].MakeFromTransformationOf(steps, ts[a], qs[a], 1.0)
	})
	for a := a0; a < n; a++ {
		// We need to rewrite any plane face entities to the transformed ones.
		transd[a].RemapFaces(shellGroup{g: g, sk: sk}, remap(a))
	}
	return transd
}

// combineStepsInTurn makes a step and repeat's running shell by
// combining its copies of steps with the solid so far prevs one at a
// time, as that many groups of one copy each would, where the union of
// its copies, or that union's Boolean with prevs, failed: copies that
// overlap, as those of a cut turned about an axis that runs through it,
// meet one another in ways their union can fail on where each of them
// meets the solid so far soundly. The running shell is left as it was
// when the Boolean of a copy fails too, and for a combine other than a
// union or a difference, which copies taken in turn don't give.
func (g *Group) combineStepsInTurn(sk *Sketch, prevs, steps *srf.SShell, how CombineAs) {
	if how != CombineUnion && how != CombineDifference {
		return
	}
	n, a0 := g.stepsOf()
	ts, qs := g.stepTransforms(sk, n)
	copies := g.transformedCopies(sk, steps, ts, qs, a0, func(a int) int { return stepRemap(a, n) })
	cur := *prevs
	for a := a0; a < n; a++ {
		var next srf.SShell
		next.PaceBy(sk.kernelPace())
		g.generateForBooleanShell(&cur, &copies[a], &next, how)
		if next.BooleanFailed {
			return
		}
		next.MergeCoincidentSurfaces()
		cur = next
	}
	g.RunningShell = cur
}

// unionCopies makes the copies of steps that ts and qs move it to, from
// a0 on, with their faces remapped by remap, and combines them a pair
// at a time. It reports whether a union of two of them failed.
func (g *Group) unionCopies(sk *Sketch, steps, outs *srf.SShell, forWhat CombineAs,
	ts []geom.Vector, qs []geom.Quaternion, a0 int, remap func(a int) int) (failed bool) {
	n := len(ts)

	transd := g.transformedCopies(sk, steps, ts, qs, a0, remap)
	workA := make([]srf.SShell, n)
	// Each pair's union writes its own slot.
	fails := make([]bool, n)

	soFar, scratch := transd, workA
	// do the boolean operations on pairs of equal size
	for n > 1 {
		// The pairs share nothing, so they are combined at once.
		skipFirst := a0 == 1
		par.For((n+1)/2, func(i int) {
			a := 2 * i
			scratch[a/2].Clear()
			// combine a pair of shells
			switch {
			case a == 0 && skipFirst: // if the first was skipped just copy the 2nd
				// if the first was skipped just copy the 2nd
				scratch[a/2].MakeFromCopyOf(&soFar[a+1])
				soFar[a+1].Clear()

			case a == n-1: // for an odd number just copy the last one
				// for an odd number just copy the last one
				scratch[a/2].MakeFromCopyOf(&soFar[a])
				soFar[a].Clear()

			case forWhat == CombineAssemble:
				scratch[a/2].MakeFromAssemblyOf(&soFar[a], &soFar[a+1])
				soFar[a].Clear()
				soFar[a+1].Clear()

			default:
				scratch[a/2].MakeFromUnionOf(&soFar[a], &soFar[a+1])
				fails[a/2] = fails[a/2] || scratch[a/2].BooleanFailed
				soFar[a].Clear()
				soFar[a+1].Clear()
			}
		})
		a0 = 0
		soFar, scratch = scratch, soFar
		n = (n + 1) / 2
	}
	outs.Clear()
	*outs = soFar[0]
	return slices.Contains(fails, true)
}

// generateForStepAndRepeatMesh is generateForStepAndRepeatShell for a
// group forced to a mesh.
func (g *Group) generateForStepAndRepeatMesh(sk *Sketch, steps, outs *srf.SMesh, forWhat CombineAs) {
	n, a0 := g.stepsOf()

	transd := make([]srf.SMesh, n)
	workA := make([]srf.SMesh, n)
	ts, qs := g.stepTransforms(sk, n)
	par.For(n-a0, func(i int) {
		a := a0 + i
		transd[a].MakeFromTransformationOf(steps, ts[a], qs[a], 1.0)
	})
	for a := a0; a < n; a++ {
		transd[a].RemapFaces(shellGroup{g: g, sk: sk}, stepRemap(a, n))
	}

	soFar, scratch := transd, workA
	for n > 1 {
		skipFirst := a0 == 1
		par.For((n+1)/2, func(i int) {
			a := 2 * i
			scratch[a/2].Clear()
			switch {
			case a == 0 && skipFirst:
				scratch[a/2].MakeFromCopyOf(&soFar[a+1])
				soFar[a+1].Clear()

			case a == n-1:
				scratch[a/2].MakeFromCopyOf(&soFar[a])
				soFar[a].Clear()

			case forWhat == CombineAssemble:
				scratch[a/2].MakeFromAssemblyOf(&soFar[a], &soFar[a+1])
				soFar[a].Clear()
				soFar[a+1].Clear()

			default:
				scratch[a/2].MakeFromUnionOf(&soFar[a], &soFar[a+1])
				soFar[a].Clear()
				soFar[a+1].Clear()
			}
		})
		a0 = 0
		soFar, scratch = scratch, soFar
		n = (n + 1) / 2
	}
	outs.Clear()
	*outs = soFar[0]
}

// generateLinkedShell makes a linked group's solid: the imported shell
// or mesh are copied over, with the group's transformation applied, and
// their face entities remapped.
func (g *Group) generateLinkedShell(sk *Sketch) {
	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	g.ThisMesh.Clear()
	if sk == nil {
		return
	}
	// Read the LINKED transform parameters: 0..2 are the offset,
	// 3..6 are the quaternion.
	offset := geom.Vector{
		X: paramFloat(sk, g.H.Param(0)),
		Y: paramFloat(sk, g.H.Param(1)),
		Z: paramFloat(sk, g.H.Param(2)),
	}
	q := geom.Quaternion{
		W: paramFloat(sk, g.H.Param(3)),
		X: paramFloat(sk, g.H.Param(4)),
		Y: paramFloat(sk, g.H.Param(5)),
		Z: paramFloat(sk, g.H.Param(6)),
	}
	scale := g.Scale
	g.ThisMesh.MakeFromTransformationOf(&g.ImpMesh, offset, q, scale)
	g.ThisMesh.RemapFaces(shellGroup{g: g, sk: sk}, 0)

	g.ThisShell.MakeFromTransformationOf(g.linkedShellAt(sk.tol), offset, q, scale)
	g.ThisShell.RemapFaces(shellGroup{g: g, sk: sk}, 0)
	g.recolorPart(&g.ThisShell, &g.ThisMesh)
}

// linkedShellAt is the shell a link read with its curves followed at t,
// the link's scale taken into account: the file holds them as they were
// cut at the part's own tolerance when it was saved, which is coarser
// than t where the model linking it asks for finer chords.
func (g *Group) linkedShellAt(t srf.Tolerance) *srf.SShell {
	if s := math.Abs(g.Scale); s > 0 && s != 1 {
		t = srf.Tol(t.ChordTolMm()/s, t.MaxSegments())
	}
	return g.ImpShell.FollowedAt(t)
}

// recolorPart gives every face of a link's part, in shell sh and mesh
// m (either nil), the colour the link has, where it has one
// (Group.PartColored); otherwise the part keeps its own colours.
func (g *Group) recolorPart(sh *srf.SShell, m *srf.SMesh) {
	if !g.PartColored {
		return
	}
	if sh != nil {
		for i := range sh.Surface {
			sh.Surface[i].Color = g.Color
		}
	}
	if m != nil {
		for i := range m.Triangles {
			m.Triangles[i].Meta.RGBA = g.Color
		}
	}
}

// shellGroup is the group as the shell constructors see it: its
// remap table gives the faces of the new surfaces.
type shellGroup struct {
	g  *Group
	sk *Sketch
}

func (sg shellGroup) Remap(in core.HEntity, copyNumber int) core.HEntity {
	return sg.g.RemapEntity(in, copyNumber)
}

func (sg shellGroup) EntityExists(h core.HEntity) bool {
	return sg.sk.Entity(h) != nil
}

// haveSource reports whether the source section of an extrusion or
// lathe is good: planar and not self-intersecting.
func (g *Group) haveSource(sk *Sketch) bool {
	if g.Type == GroupExtrude || g.Type == GroupLathe || g.Type == GroupRevolve {
		return sk.Group(g.OpA).PolyError.How == int(core.PolyGood)
	}
	return true
}

// generateExtrudeShell makes an extrusion's solid: extrude each of the
// source group's loop sets, and give the plane faces their entities so
// they can be selected.
func (g *Group) generateExtrudeShell(sk *Sketch) {
	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	g.ThisMesh.Clear()
	if !g.haveSource(sk) {
		return
	}
	src := sk.Group(g.OpA)
	translate := geom.Vector{
		X: paramFloat(sk, g.H.Param(0)),
		Y: paramFloat(sk, g.H.Param(1)),
		Z: paramFloat(sk, g.H.Param(2)),
	}

	var tbot, ttop geom.Vector
	if g.Subtype == GroupOneSided || g.Subtype == GroupOneSkewed {
		tbot, ttop = geom.Vector{}, translate.ScaledBy(2)
	} else {
		tbot, ttop = translate.ScaledBy(-1), translate.ScaledBy(1)
	}
	if g.HasDraft() && len(src.BezierLoops.Sets) > 0 {
		if g.generateDraftShell(sk, src, tbot, ttop) {
			g.annotateDraftFaces(sk, src.BezierLoops.Sets[0].Point, tbot, ttop)
			return
		}
		g.ThisShell.Clear()
		g.ThisShell.Tol = sk.tol
	}

	for k := range src.BezierLoops.Sets {
		sbls := &src.BezierLoops.Sets[k]
		is := len(g.ThisShell.Surface)
		// Extrude this outer contour (plus its inner contours, if present)
		g.ThisShell.MakeFromExtrusionOf(sbls, tbot, ttop, g.Color)

		// And for any plane faces, annotate the model with the entity for
		// that face, so that the user can select them with the mouse.
		onOrig := sbls.Point
		for i := is; i < len(g.ThisShell.Surface); i++ {
			ss := &g.ThisShell.Surface[i]

			p := ss.PointAt(0, 0)
			n := ss.NormalAt(0, 0).WithMagnitude(1)
			d := n.Dot(p)

			if i == is || i == is+1 {
				// These are the top and bottom of the shell.
				if math.Abs(onOrig.Plus(ttop).Dot(n)-d) < core.LengthEps {
					ss.Face = srf.FaceID(g.RemapEntity(core.NoEntity, RemapTop).V)
				}
				if math.Abs(onOrig.Plus(tbot).Dot(n)-d) < core.LengthEps {
					ss.Face = srf.FaceID(g.RemapEntity(core.NoEntity, RemapBottom).V)
				}
				continue
			}

			// So these are the sides
			if ss.DegM != 1 || ss.DegN != 1 {
				continue
			}

			for ei := range sk.Entities {
				e := &sk.Entities[ei]
				if e.Group != g.OpA {
					continue
				}
				if e.Type != core.EntityLineSegment {
					continue
				}

				a := sk.MustEntity(e.Point[0]).PointGetNum(sk)
				b := sk.MustEntity(e.Point[1]).PointGetNum(sk)
				a = a.Plus(ttop)
				b = b.Plus(ttop)
				// Could get taken backwards, so check all cases.
				if (a.Equals(ss.Ctrl[0][0]) && b.Equals(ss.Ctrl[1][0])) ||
					(b.Equals(ss.Ctrl[0][0]) && a.Equals(ss.Ctrl[1][0])) ||
					(a.Equals(ss.Ctrl[0][1]) && b.Equals(ss.Ctrl[1][1])) ||
					(b.Equals(ss.Ctrl[0][1]) && a.Equals(ss.Ctrl[1][1])) {
					ss.Face = srf.FaceID(g.RemapEntity(e.H, RemapLineToFace).V)
					break
				}
			}
		}
	}
}

// revolveAxis returns the point on and the unit direction of the
// axis of a LATHE/REVOLVE/HELIX group, from its predef origin point
// and axis vector entities.
func (g *Group) revolveAxis(sk *Sketch) (pt, axis geom.Vector) {
	pt = sk.MustEntity(g.Predef.Origin).PointGetNum(sk)
	axis = sk.MustEntity(g.Predef.EntityB).VectorGetNum(sk)
	return pt, axis.WithMagnitude(1)
}

// generateRevolveShell makes a lathe's or a revolve's solid: revolve
// each of the source group's loop sets about the group's axis, a full
// turn for LATHE, by the group's angle for REVOLVE.
func (g *Group) generateRevolveShell(sk *Sketch) {
	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	g.ThisMesh.Clear()
	if !g.haveSource(sk) {
		return
	}
	src := sk.Group(g.OpA)
	pt, axis := g.revolveAxis(sk)
	sg := shellGroup{g: g, sk: sk}

	angles, anglef, whole := g.revolveAngles(sk)
	if g.refuseTurned(src.BezierLoops.Sets, pt, axis, anglef-angles, 0) {
		return
	}
	build := func(sh *srf.SShell, sbls *srf.SBezierLoopSet) {
		if whole {
			sh.MakeFromRevolutionOf(sbls, pt, axis, g.Color, sg)
		} else {
			sh.MakeFromHelicalRevolutionOf(sbls, pt, axis, g.Color, sg,
				angles, anglef, 0, 0)
		}
	}
	turn := anglef - angles
	if whole {
		turn = 2 * math.Pi
	}
	g.turnSets(sk, src.BezierLoops.Sets, pt, axis, turn, 0, build)
}

// revolveAngles are the angles a lathe or a revolve turns its profile
// between, in radians, and whether that is a whole turn.
func (g *Group) revolveAngles(sk *Sketch) (angles, anglef float64, whole bool) {
	if g.Type == GroupLathe {
		return 0, 2 * math.Pi, true
	}
	anglef = paramFloat(sk, g.H.Param(3)) * 4 // why the 4 is needed?
	if g.Subtype != GroupOneSided {
		anglef *= 0.5
		angles = -anglef
	}
	return angles, anglef, math.Abs(anglef-angles) >= 2*math.Pi
}

// generateHelixShell makes a helix's solid: sweep each of the source
// group's loop sets about the group's axis while translating along it.
func (g *Group) generateHelixShell(sk *Sketch) {
	g.ThisShell.Clear()
	g.ThisShell.Tol = sk.tol
	g.ThisMesh.Clear()
	if !g.haveSource(sk) {
		return
	}
	pt, axis := g.revolveAxis(sk)
	angles, anglef, dists, distf := g.helixRange(sk)
	sets := sk.Group(g.OpA).BezierLoops.Sets
	if g.refuseTurned(sets, pt, axis, anglef-angles, distf-dists) {
		return
	}
	g.sweepHelix(sk)
	if g.Problem.Msg != "" {
		return
	}
	if fine, ok := g.ridgeRetol(sk); ok {
		g.ThisShell.Clear()
		g.ThisShell.Tol = fine
		g.sweepHelix(sk)
	}
}

// sweepHelix sweeps the source group's loop sets into ThisShell, at
// its tolerance.
func (g *Group) sweepHelix(sk *Sketch) {
	src := sk.Group(g.OpA)
	pt, axis := g.revolveAxis(sk)
	angles, anglef, dists, distf := g.helixRange(sk)
	build := func(sh *srf.SShell, sbls *srf.SBezierLoopSet) {
		sh.MakeFromHelicalRevolutionOf(sbls, pt, axis, g.Color,
			shellGroup{g: g, sk: sk}, angles, anglef, dists, distf)
	}
	if g.uniteHelixTurns(sk, src.BezierLoops.Sets, pt, axis, angles, anglef, dists, distf) {
		return
	}
	g.turnSets(sk, src.BezierLoops.Sets, pt, axis, anglef-angles, distf-dists, build)
}

// helixRange is the angles, in radians, and the distances along its
// axis a helix moves its profile between.
func (g *Group) helixRange(sk *Sketch) (angles, anglef, dists, distf float64) {
	anglef = paramFloat(sk, g.H.Param(3)) * 4 // why the 4 is needed?
	distf = paramFloat(sk, g.H.Param(7)) * 2  // dist is applied twice
	if g.Subtype != GroupOneSided {
		anglef *= 0.5
		angles = -anglef
		distf *= 0.5
		dists = -distf
	}
	return angles, anglef, dists, distf
}

// generateForBooleanShell combines prevs and thiss into outs with the
// group's MeshCombine. A pace given outs (srf.SShell.PaceBy) is
// dropped whether or not a Boolean took it.
func (g *Group) generateForBooleanShell(prevs, thiss, outs *srf.SShell, how CombineAs) {
	defer outs.PaceBy(nil)
	// If this group contributes no new mesh, then our running mesh is the
	// same as last time, no combining required. Likewise if we have a mesh
	// but it's suppressed.
	if len(thiss.Surface) == 0 || g.Suppress {
		outs.MakeFromCopyOf(prevs)
		return
	}

	// So our group's shell appears in thisShell. Combine this with the
	// previous group's shell, using the requested operation.
	switch how {
	case CombineUnion:
		outs.MakeFromUnionOf(prevs, thiss)
	case CombineDifference, CombineIntersection:
		intersect := how == CombineIntersection
		if intersect {
			outs.MakeFromIntersectionOf(prevs, thiss)
		} else {
			outs.MakeFromDifferenceOf(prevs, thiss)
		}
		// Parts assembled side by side that touch may fail a Boolean
		// each of them passes; the cut is made part by part then.
		if outs.BooleanFailed {
			var by srf.SShell
			if by.MakeFromPiecewiseOf(prevs, thiss, intersect) && !by.BooleanFailed {
				*outs = by
			}
		}
	case CombineAssemble:
		outs.MakeFromAssemblyOf(prevs, thiss)
	}
}

// combineMeshes is GenerateShellAndMesh's combine for a group forced to
// a mesh: triangulate both operands, combine the meshes, and make the
// result vertex to vertex.
func (g *Group) combineMeshes(prevg *Group, how CombineAs) {
	defer trace.StartRegion(context.Background(), "mesh boolean").End()
	prevm, thism := &srf.SMesh{}, meshOfSolid(&g.ThisShell, &g.ThisMesh)
	if prevg != nil {
		prevm = meshOfSolid(&prevg.RunningShell, &prevg.RunningMesh)
	}
	if g.Suppress {
		thism = &srf.SMesh{}
	}
	if how != CombineAssemble && thism.IsEmpty() {
		// A group that adds nothing, as a sketch, passes the solid so far
		// through as it is, whatever its own combine mode, as a solid that
		// is no mesh is passed: welded again, the parts of an assembly
		// before it would be split where they touch.
		g.RunningMesh.MakeFromPassing(prevm)
		return
	}
	if how == CombineAssemble {
		g.RunningMesh.MakeFromAssemblyOnto(prevm, thism)
		return
	}

	combine := func(outm *srf.SMesh) {
		switch how {
		case CombineUnion:
			outm.MakeFromUnionOf(prevm, thism)
		case CombineDifference:
			outm.MakeFromDifferenceOf(prevm, thism)
		case CombineIntersection:
			outm.MakeFromIntersectionOf(prevm, thism)
		}
	}
	g.RunningMesh.MakeVertexToVertexOf(combine, prevm, thism)
	g.RunningMesh.StraysAs(prevm, thism)
	g.RunningMesh.Settle()
}

// meshOfSolid is the mesh of a group's solid, to be read: its shell
// triangulated after its mesh, or the mesh itself where it has no shell.
func meshOfSolid(shell *srf.SShell, mesh *srf.SMesh) *srf.SMesh {
	if len(shell.Surface) == 0 {
		return mesh
	}
	var m srf.SMesh
	m.MakeFromCopyOf(mesh)
	shell.TriangulateInto(&m)
	return &m
}

// GenerateDisplayItems builds the mesh and outlines to display: the
// previous group's, if this group adds no solid, else the running shell
// triangulated, with the running mesh.
func (g *Group) GenerateDisplayItems(sk *Sketch) {
	// This is potentially slow (since we've got to triangulate a shell,
	// or to find the emphasized edges for a mesh), so we will run it
	// only if its inputs have changed.
	if !g.DisplayDirty {
		return
	}
	defer func() { g.DisplayDirty = false }()
	g.displayStamp++
	pg := g.RunningMeshGroup(sk)
	if s := sk.savedFor(g); s != nil {
		g.generateDisplayItemsOf(sk, &s.shell, &s.mesh)
	} else if pg != nil && len(g.ThisMesh.Triangles) == 0 && len(g.ThisShell.Surface) == 0 {
		// We don't contribute any new solid model in this group, so our
		// display items are identical to the previous group's.
		pg.GenerateDisplayItems(sk)

		g.DisplayMesh.Clear()
		g.DisplayMesh.MakeFromCopyOf(&pg.DisplayMesh)

		g.DisplayOutlines.Clear()
		if show := sk.visibility(); show.Edges || show.Outlines {
			g.DisplayOutlines.Outlines = append(g.DisplayOutlines.Outlines, pg.DisplayOutlines.Outlines...)
		}
	} else {
		g.generateOwnDisplayItems(sk)
	}

	// If we render this mesh, we need to know whether it's transparent,
	// and we'll want all transparent triangles last, to make the depth
	// test work correctly. This also sets the order the mesh exports in.
	g.DisplayMesh.PrecomputeTransparency()
	g.DisplayMesh.Finish()
	g.DisplayOutlines.Finish()
}

// generateOwnDisplayItems triangulates the running shell and adds the
// running mesh, for a group that contributes new solid model.
func (g *Group) generateOwnDisplayItems(sk *Sketch) {
	// During a drag an assembly of linked parts is drawn from their own
	// meshes moved (display_parts.go).
	if sk.dragging() && g.generateMovedDisplayItems(sk) {
		return
	}
	g.generateDisplayItemsOf(sk, &g.RunningShell, &g.RunningMesh)
}

// generateDisplayItemsOf makes the group's display of a solid, its shell
// triangulated and its mesh.
func (g *Group) generateDisplayItemsOf(sk *Sketch, shell *srf.SShell, mesh *srf.SMesh) {
	// We do contribute new solid model, so we have to triangulate the
	// shell, and edge-find the mesh.
	g.DisplayMesh.Clear()
	// Triangulated per face with the sketch's pace (srf.SShell.PaceBy),
	// as the group's solid was made.
	giveBack := sk.lendPace(shell)
	shell.TriangulateInto(&g.DisplayMesh)
	giveBack()
	g.DisplayMesh.StraysAs(mesh)
	for _, t := range mesh.Triangles {
		trn := t
		n := trn.Normal()
		trn.NA, trn.NB, trn.NC = n, n, n
		g.DisplayMesh.Triangles = append(g.DisplayMesh.Triangles, trn)
	}

	g.DisplayOutlines.Clear()
	if show := sk.visibility(); !show.Edges && !show.Outlines {
		return
	}
	var rawOutlines srf.SOutlineList
	if len(mesh.Triangles) > 0 {
		// Triangle mesh only; no shell or emphasized edges.
		mesh.MakeOutlinesInto(&rawOutlines, srf.EdgeEmphasized)
	} else {
		// The edges between faces too where they meet smoothly, as
		// about a fillet; not the seams within a face, whose patches
		// carry one face (SShell.displayFace).
		g.DisplayMesh.MakeOutlinesPacedInto(&rawOutlines, srf.EdgeSharpOrFace, sk.kernelPace())
	}
	var builder srf.PolylineBuilder
	builder.MakeFromOutlines(&rawOutlines)
	builder.GenerateOutlines(&g.DisplayOutlines)
}

// IsForcedToMesh reports whether the group is built as a triangle mesh
// instead of a shell: asked to be, an imported mesh, or combined with a
// mesh.
func (g *Group) IsForcedToMesh(sk *Sketch) bool {
	return g.ForceToMesh || g.IsTriangleMeshAssembly() || g.IsForcedToMeshBySource(sk)
}

// IsForcedToMeshBySource reports whether the group combines with a
// group forced to a mesh.
//
// It walks back through the groups it combines with, so it looks the
// groups up through one index of the sketch instead of Sketch.Group and
// PreviousGroup, each a scan of every group: with those the walk was
// quadratic in the group count, and it runs for every group regenerated.
func (g *Group) IsForcedToMeshBySource(sk *Sketch) bool {
	ix := newGroupLinks(sk)
	// Each step moves to a group earlier in the order; the bound only
	// keeps a malformed file's cycle of copies from looping.
	for range len(sk.Groups) + 1 {
		srcg := g
		if g.IsCopyGroup() && !g.passesSolid {
			// A step and repeat gets merged against the group's previous
			// group, not our own previous group.
			srcg = ix.group[g.OpA]
			if srcg == nil {
				return false
			}
			if srcg.ForceToMesh {
				return true
			}
		}
		rg := ix.runningMeshGroup(srcg)
		if rg == nil {
			return false
		}
		if rg.ForceToMesh {
			return true
		}
		g = rg
	}
	return false
}

// groupLinks finds a sketch's groups by handle, and the group before each
// in the group order, without a scan each.
type groupLinks struct {
	group map[core.HGroup]*Group
	prev  map[core.HGroup]*Group
}

func newGroupLinks(sk *Sketch) groupLinks {
	ix := groupLinks{
		group: make(map[core.HGroup]*Group, len(sk.Groups)),
		prev:  make(map[core.HGroup]*Group, len(sk.GroupOrder)),
	}
	for i := range sk.Groups {
		// The first of a handle wins, as in Sketch.Group.
		if _, ok := ix.group[sk.Groups[i].H]; !ok {
			ix.group[sk.Groups[i].H] = &sk.Groups[i]
		}
	}
	var prev *Group
	for _, gh := range sk.GroupOrder {
		current := ix.group[gh]
		if current == nil {
			continue
		}
		if _, ok := ix.prev[gh]; !ok {
			ix.prev[gh] = prev
		}
		prev = current
	}
	return ix
}

// runningMeshGroup is Group.RunningMeshGroup through the index.
func (ix groupLinks) runningMeshGroup(g *Group) *Group {
	for range len(ix.group) + 1 {
		if g == nil {
			return nil
		}
		if g.passesSolid {
			return ix.prev[g.H]
		}
		switch g.Type {
		case GroupRotate, GroupTranslate, GroupMirror, GroupPathPattern:
			g = ix.group[g.OpA]
		default:
			return ix.prev[g.H]
		}
	}
	return nil
}

// IsTriangleMeshAssembly reports whether the group links a triangle
// mesh, without a shell.
func (g *Group) IsTriangleMeshAssembly() bool {
	if g.Type != GroupLinked {
		return false
	}
	return len(g.ImpMesh.Triangles) > 0 && len(g.ImpShell.Surface) == 0
}

// IsMeshGroup returns true if this group produces a mesh output
// (EXTRUDE, LATHE, REVOLVE, HELIX, ROTATE, TRANSLATE).
func (g *Group) IsMeshGroup2() bool {
	return g.Type == GroupExtrude ||
		g.Type == GroupLathe ||
		g.Type == GroupRevolve ||
		g.Type == GroupHelix ||
		g.Type == GroupRotate ||
		g.Type == GroupTranslate
}

// SetRemapEntry installs an entry in this group's remap table.
func (g *Group) SetRemapEntry(input core.HEntity, copyNumber int, id core.EntityID) {
	if g.Remap == nil {
		g.Remap = make(core.EntityMap)
	}
	g.Remap[core.EntityKey{Input: input, CopyNumber: copyNumber}] = id
}

// ExtrusionForceVectorTo sets the extrusion vector's parameters.
func (g *Group) ExtrusionForceVectorTo(sk *Sketch, v geom.Vector) {
	sk.MustParam(g.H.Param(0)).Val = v.X
	sk.MustParam(g.H.Param(1)).Val = v.Y
	sk.MustParam(g.H.Param(2)).Val = v.Z
}

// ExtrusionGetVector returns the extrusion vector, from its parameters.
func (g *Group) ExtrusionGetVector(sk *Sketch) geom.Vector {
	return geom.Vector{
		X: sk.MustParam(g.H.Param(0)).Val,
		Y: sk.MustParam(g.H.Param(1)).Val,
		Z: sk.MustParam(g.H.Param(2)).Val,
	}
}

// TransformImportedBy moves a linked group by t and rotates it by q,
// composing them into its placement parameters.
func (g *Group) TransformImportedBy(sk *Sketch, t geom.Vector, q geom.Quaternion) {
	if g.Type != GroupLinked {
		panic("Expected a linked group")
	}

	tx, ty, tz := g.H.Param(0), g.H.Param(1), g.H.Param(2)
	qw, qx, qy, qz := g.H.Param(3), g.H.Param(4), g.H.Param(5), g.H.Param(6)
	val := func(h core.HParam) float64 { return sk.MustParam(h).Val }

	qg := geom.NewQuaternion(val(qw), val(qx), val(qy), val(qz))
	qg = q.Times(qg)

	tg := geom.Vector{X: val(tx), Y: val(ty), Z: val(tz)}
	tg = tg.Plus(t)

	sk.MustParam(tx).Val = tg.X
	sk.MustParam(ty).Val = tg.Y
	sk.MustParam(tz).Val = tg.Z

	sk.MustParam(qw).Val = qg.W
	sk.MustParam(qx).Val = qg.X
	sk.MustParam(qy).Val = qg.Y
	sk.MustParam(qz).Val = qg.Z
}

// paramFloat returns the float value of a param by handle, or 0 if missing.
// Used by generateLinkedShell to read the LINKED transform parameters.
func paramFloat(sk *Sketch, h core.HParam) float64 {
	if sk == nil {
		return 0
	}
	for i := range sk.Params {
		if sk.Params[i].H == h {
			return sk.Params[i].Val
		}
	}
	return 0
}
