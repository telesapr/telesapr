package sketch

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A chamfer cuts each of its edges with a wedge: the region between
// the two faces that meet at the edge and the plane through the lines
// on those faces at the chamfer's distance from it. The wedge reaches
// past the faces, so that none of its sides lies on one, and past an
// end of the edge by twice the distance, so that it cuts a corner
// whose end face leans. Where the solid goes on past the end, as past a
// line along part of an edge or at a wall the edge runs into, the wedge
// stops square at it and cuts nothing of what is beyond. The wedges are
// joined, and the union is taken from the solid so far.

// NewChamfer starts a chamfer at the active group, of edges of the
// solid so far: line segments along edges between two planar faces,
// and edges of the solid itself, by name, straight and between two
// planar faces; at distance mm from each edge on both faces. It is
// what the interface and scripts add with AddGroupAfterActive.
func (sk *Sketch) NewChamfer(edges []core.HEntity, solidEdges []topo.Name, distance float64, name string) (Group, error) {
	return sk.newChamferTwo(edges, solidEdges, distance, 0, name)
}

// newChamferTwo is NewChamfer with two distances (roadmap 28.1): d1 on
// each edge's first face, d2 on the other. The first face is the one of
// the lower identity, the one the edge's name gives first; swapping the
// distances chamfers the other way round. A d2 of 0 is d1 again.
func (sk *Sketch) newChamferTwo(edges []core.HEntity, solidEdges []topo.Name, distance, d2 float64, name string) (Group, error) {
	g := NewGroup()
	g.Type = GroupChamfer
	g.Name = name
	if name == "" {
		g.Name = "chamfer"
	}
	g.MeshCombine = CombineDifference
	g.ValB = distance
	g.ValC = d2
	if len(edges) == 0 && len(solidEdges) == 0 {
		return g, errors.New("there are no edges to chamfer")
	}
	if distance <= 0 || math.IsNaN(distance) || math.IsInf(distance, 0) {
		return g, fmt.Errorf("a chamfer's distance must be more than zero, not %g", distance)
	}
	if d2 < 0 || math.IsNaN(d2) || math.IsInf(d2, 0) {
		return g, fmt.Errorf("a chamfer's second distance must be more than zero, or zero for the first again, not %g", d2)
	}
	seen := map[core.HEntity]bool{}
	for _, he := range edges {
		if seen[he] {
			return g, fmt.Errorf("edge %s is selected twice", sk.entityName(he))
		}
		seen[he] = true
	}
	seenName := map[topo.Name]bool{}
	for _, n := range solidEdges {
		if seenName[n] {
			return g, fmt.Errorf("%s is selected twice", sk.SolidEdgeName(n))
		}
		seenName[n] = true
	}
	if err := sk.chamferTrial(sk.solidAt(sk.Active), sk.nextGroupHandle(), edges, solidEdges, distance, d2, nil, nil); err != nil {
		return g, err
	}
	g.Edges = append([]core.HEntity(nil), edges...)
	g.SolidEdges = append([]topo.Name(nil), solidEdges...)
	return g, nil
}

// SetChamferEdges makes the chamfer hg cut edges and solidEdges, picked
// on the solid before it, instead of the edges it cuts now: a
// chamfer's edges can be changed after it is made. The
// chamfer is tried on a copy of the solid before it with its
// distances, so an edge it can't cut is an error here and nothing
// changes. An edge's own distances stay with it, as a fillet's edge's
// radius does. The caller remembers the undo state.
func (sk *Sketch) SetChamferEdges(hg core.HGroup, edges []core.HEntity, solidEdges []topo.Name) error {
	g, err := sk.inputGroup(hg, GroupChamfer, "edges")
	if err != nil {
		return err
	}
	edges, solidEdges = dedup(edges), dedup(solidEdges)
	if len(edges) == 0 && len(solidEdges) == 0 {
		return errors.New("there are no edges to chamfer")
	}
	if slices.Equal(edges, g.Edges) && slices.Equal(solidEdges, g.SolidEdges) {
		return nil
	}
	if err := sk.edgesBefore(hg, edges, solidEdges); err != nil {
		return err
	}
	radii := carryEdgeValues(g, g.EdgeRadii, edges, solidEdges)
	seconds := carryEdgeValues(g, g.EdgeSeconds, edges, solidEdges)
	if err := sk.chamferTrial(sk.solidBefore(g), hg, edges, solidEdges, g.ValB, g.ValC, radii, seconds); err != nil {
		return err
	}
	g.Edges, g.SolidEdges, g.EdgeRadii, g.EdgeSeconds = edges, solidEdges, radii, seconds
	sk.MarkGroupDirty(hg, false)
	return nil
}

// chamferTrial cuts edges and solidEdges of solid on a copy at distance
// and d2, or the edges' own (radii, seconds), as generateChamferShell
// will, or says why it can't: by an edit of the solid's faces, failing
// that by wedges and arcs. What NewChamfer and SetChamferEdges check
// before the chamfer is made. The faces it puts in are named as those of
// the group hg, and what the edit made is kept for that group's
// regeneration (edit_trial.go).
func (sk *Sketch) chamferTrial(solid *Group, hg core.HGroup, edges []core.HEntity, solidEdges []topo.Name, distance, d2 float64, radii, seconds []EdgeRadius) error {
	if solid == nil {
		return errors.New("there is no solid to chamfer")
	}
	segs, err := sk.chamferSegments(solid, edges, solidEdges)
	if err != nil {
		return err
	}
	leftOfRounded(solid, segs)
	picks := chamferPicks(segs, d2, radii, seconds)
	var editErr error
	if !solid.IsForcedToMesh(sk) && len(solid.RunningShell.Surface) > 0 {
		_, _, editErr = sk.editSolid(&solid.RunningShell, picks, distance, srf.OriginFor(hg.V, 0), true, trialKeep, nil)
		if editErr == nil {
			return nil
		}
		if topo.RollingRefusal(editErr) || topo.NotClosedRefusal(editErr) {
			// No wedge cuts there soundly (generateChamferShell).
			return editErr
		}
	}
	var mesh srf.SMesh
	solidMesh(solid, &mesh)
	first, err := firstFaces(solid, segs, picks)
	if err != nil {
		return editReason(err, editErr)
	}
	var arcs []topo.FilletPick
	for i, seg := range segs {
		if seg.arc {
			arcs = append(arcs, picks[i])
			continue
		}
		seg = wholeRun(solid, seg)
		if err := curvesOn(solid, seg); err != nil {
			return editReason(err, editErr)
		}
		if _, _, err := chamferWedge(&mesh, seg, segs, pickDistance(picks[i], distance), picks[i].D2, first[i]); err != nil {
			return editReason(err, editErr)
		}
	}
	if len(arcs) > 0 {
		if solid.IsForcedToMesh(sk) || len(solid.RunningShell.Surface) == 0 {
			return errNoCircularEdges
		}
		if _, _, err := sk.editSolid(&solid.RunningShell, arcs, distance, srf.OriginFor(hg.V, 0), true, trialKeep, nil); err != nil {
			return err
		}
	}
	return nil
}

// errEdgeNotFlat is why a wedge can't cut an edge: it doesn't lie
// between two flat faces. A wedge is the fallback of the fillet's local
// edit, which cuts edges between curved faces too, so where the edit
// failed first its reason is the one given (editReason).
var errEdgeNotFlat = errors.New("not an edge between two flat faces of the solid")

// errWedgeCorner is why a wedge can't cut an edge that others go on
// from: a wedge ends flat, and makes no rounded corner and no inside one.
var errWedgeCorner = errors.New("the chamfer goes on round a corner there, which a flat cut can't make")

// editReason is the error a wedge's err stands for: the local edit's,
// when the edit failed and the wedge fails only because the edge isn't
// between flat faces, or because it is no edge a wedge ends at, which
// says nothing of why the edit did.
func editReason(err, edit error) error {
	if edit != nil && (errors.Is(err, errEdgeNotFlat) || errors.Is(err, errWedgeCorner)) {
		return edit
	}
	return err
}

// chamferSegment is an edge a chamfer cuts or a fillet rounds: a
// straight one from a to b, or a circular one through at, and how
// messages name it.
type chamferSegment struct {
	a, b  geom.Vector
	at    geom.Vector
	arc   bool
	label string
}

// pick is the segment as topo picks an edge, with a chamfer's second
// distance d2, or 0.
func (s chamferSegment) pick(d2 float64) topo.FilletPick {
	return topo.FilletPick{A: s.a, B: s.b, At: s.at, Arc: s.arc, D2: d2}
}

// wholeRun is the segment a wedge cuts for seg, an edge of solid: all of
// it where the edge comes in pieces (topo.Topology.StraightRun). A
// segment that is no edge, as a line along a part of one, is cut as it
// is, and so is any on a triangle mesh, which has no edges to ask.
func wholeRun(solid *Group, seg chamferSegment) chamferSegment {
	if seg.arc || len(solid.RunningShell.Surface) == 0 {
		return seg
	}
	if tp, err := solid.Topology(); err == nil {
		seg.a, seg.b = tp.StraightRun(seg.a, seg.b)
	}
	return seg
}

// leftOfRounded makes each of segs that runs past a rounded corner of
// solid, as a line drawn before the corner was rounded does, the edge
// that is left of it, which the edit of the faces cuts on round the
// corner.
func leftOfRounded(solid *Group, segs []chamferSegment) {
	if len(solid.RunningShell.Surface) == 0 {
		return
	}
	tp, err := solid.Topology()
	if err != nil {
		return
	}
	for i := range segs {
		s := &segs[i]
		if s.arc || !tp.CurvesOn(s.a, s.b) {
			continue
		}
		if a, b, ok := tp.EdgeWithin(s.a, s.b); ok {
			s.a, s.b = a, b
		}
	}
}

// curvesOn is an error when the edge seg of solid, straight, runs on
// round a rounded corner, where a wedge would cut only the
// straight side.
func curvesOn(solid *Group, seg chamferSegment) error {
	if len(solid.RunningShell.Surface) == 0 {
		return nil
	}
	tp, err := solid.Topology()
	if err != nil {
		return nil //nolint:nilerr // a broken topology names no edges; the wedge needs none
	}
	if tp.CurvesOn(seg.a, seg.b) {
		return fmt.Errorf("%s: %w", seg.label, errWedgeCorner)
	}
	return nil
}

// firstFaces is, for each straight segment of a chamfer cut with two
// distances (its pick's D2), the outward normal of the face its first
// distance lies on (topo.Topology.FirstFaceNormal); zero for one of
// one distance.
func firstFaces(solid *Group, segs []chamferSegment, picks []topo.FilletPick) ([]geom.Vector, error) {
	out := make([]geom.Vector, len(segs))
	if !slices.ContainsFunc(picks, func(p topo.FilletPick) bool { return p.D2 != 0 }) {
		return out, nil
	}
	if len(solid.RunningShell.Surface) == 0 {
		return nil, errors.New("a chamfer of two distances needs the solid's faces, and the solid so far is a triangle mesh")
	}
	tp, err := solid.Topology()
	if err != nil {
		return nil, fmt.Errorf("the solid's topology is broken: %w", err)
	}
	for i, seg := range segs {
		if seg.arc || picks[i].D2 == 0 {
			continue
		}
		n, ok := tp.FirstFaceNormal(seg.a, seg.b)
		if !ok {
			return nil, fmt.Errorf("%s is %w", seg.label, errEdgeNotFlat)
		}
		out[i] = n
	}
	return out, nil
}

// chamferSegments are the segments of a chamfer's edges, on the solid
// whose running shell is solid's: the line segment entities, then the
// edges of the solid by name.
func (sk *Sketch) chamferSegments(solid *Group, edges []core.HEntity, names []topo.Name) ([]chamferSegment, error) {
	var out []chamferSegment
	for _, he := range edges {
		e := sk.Entity(he)
		if e == nil {
			return nil, fmt.Errorf("edge %s doesn't exist", sk.entityName(he))
		}
		if e.IsCircle() {
			// A circle or an arc of one: a circular edge, by a point on it.
			var sbl srf.SBezierList
			GenerateEntityBeziers(e, &sbl, &Runtime{Sketch: sk})
			if len(sbl.Curves) == 0 {
				return nil, fmt.Errorf("%s has no curve", sk.entityName(he))
			}
			out = append(out, chamferSegment{at: sbl.Curves[0].PointAt(0.5), arc: true,
				label: "circle " + sk.entityName(he)})
			continue
		}
		if e.Type != core.EntityLineSegment {
			return nil, fmt.Errorf("%s is neither a line segment nor a circle: only straight and circular edges are chamfered or rounded", sk.entityName(he))
		}
		out = append(out, chamferSegment{
			a:     sk.MustEntity(e.Point[0]).PointGetNum(sk),
			b:     sk.MustEntity(e.Point[1]).PointGetNum(sk),
			label: "line segment " + sk.entityName(he),
		})
	}
	if len(names) == 0 {
		return out, nil
	}
	if solid == nil || solid.IsForcedToMesh(sk) || len(solid.RunningShell.Surface) == 0 {
		return nil, errors.New("the solid so far is a triangle mesh, whose edges have no names")
	}
	tp, _ := solid.Topology()
	for _, n := range names {
		e, err := tp.Resolve(n)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sk.SolidEdgeName(n), err)
		}
		ed := &tp.Edges[e]
		if !tp.Straight(e) {
			out = append(out, chamferSegment{at: ed.Points[len(ed.Points)/2], arc: true, label: sk.SolidEdgeName(n)})
			continue
		}
		out = append(out, chamferSegment{
			a:     tp.Vertices[ed.V[0]].P,
			b:     tp.Vertices[ed.V[1]].P,
			label: sk.SolidEdgeName(n),
		})
	}
	return out, nil
}

// SolidEdgeName names an edge of a solid for a person: the faces it
// lies between.
func (sk *Sketch) SolidEdgeName(n topo.Name) string {
	s := fmt.Sprintf("the edge between %s and %s", sk.FaceName(n.A), sk.FaceName(n.B))
	if n.N > 0 {
		s += fmt.Sprintf(" (number %d of them)", n.N+1)
	}
	return s
}

// FaceName names a face of a solid by its identity: by the entity
// that made it, "top face of g003-extrude" or "side face of
// g003-extrude from r005-line-segment", or for a face no entity names,
// by its number in the group that made it, "face 4 of g003-lathe".
func (sk *Sketch) FaceName(id srf.FaceID) string {
	he := core.HEntity{V: uint32(id)}
	if g := faceGroup(id); id&(1<<30) != 0 && id&(1<<31) == 0 {
		return fmt.Sprintf("face %d of %s", uint32(id)&0xffff, sk.anyGroupName(g))
	}
	if he.IsFromRequest() {
		return "face of " + sk.entityName(he)
	}
	return sk.madeEntityName(he, "face", 0)
}

// SolidAt is the group whose running solid is the model at group hg,
// or nil when there is none: the solid whose edges a chamfer there
// cuts and the interface lets the user pick.
func (sk *Sketch) SolidAt(hg core.HGroup) *Group { return sk.solidAt(hg) }

// solidAt is SolidAt.
func (sk *Sketch) solidAt(hg core.HGroup) *Group {
	for g := sk.Group(hg); g != nil; g = g.PreviousGroup(sk) {
		if len(g.RunningShell.Surface) > 0 || len(g.RunningMesh.Triangles) > 0 {
			return g
		}
		if g.IsMeshGroup() || g.IsCopyGroup() || g.Type == GroupLinked {
			// A group that makes a solid and has none: the model is
			// empty here.
			return nil
		}
	}
	return nil
}

// solidMesh triangulates a group's running solid.
func solidMesh(g *Group, m *srf.SMesh) {
	g.RunningShell.TriangulateInto(m)
	m.Triangles = append(m.Triangles, g.RunningMesh.Triangles...)
}

// wedgeCorner is what a wedge takes from the edge it cuts: the edge's
// unit direction ed, length and middle, the outward normals of the two
// faces at it, the vectors w1 and w2 across it, and how far off it the
// solid is probed.
type wedgeCorner struct {
	ed, mid, n1, n2, w1, w2 geom.Vector
	length, probe           float64
}

// cornerForWedge is the corner at seg of the solid whose triangles are
// in mesh, for a wedge of distance d, or why no wedge cuts there: the
// segment must run along a corner of two flat faces that sticks out.
func cornerForWedge(mesh *srf.SMesh, seg chamferSegment, d float64) (wedgeCorner, error) {
	var c wedgeCorner
	a, b := seg.a, seg.b
	c.length = b.Minus(a).Magnitude()
	if c.length < core.LengthEps {
		return c, fmt.Errorf("%s has no length", seg.label)
	}
	c.ed = b.Minus(a).ScaledBy(1 / c.length)
	normals := edgeFaceNormals(mesh, a, b)
	if len(normals) != 2 {
		return c, fmt.Errorf("%s is %w (it touches %d)", seg.label, errEdgeNotFlat, len(normals))
	}
	c.n1, c.n2 = normals[0], normals[1]
	// w1 is off plane 1 and in plane 2, w2 the other way round, so
	// that the quarter behind both faces is where both components are
	// negative.
	c.w1 = c.ed.Cross(c.n2)
	c.w1 = c.w1.ScaledBy(1 / c.n1.Dot(c.w1))
	c.w2 = c.ed.Cross(c.n1)
	c.w2 = c.w2.ScaledBy(1 / c.n2.Dot(c.w2))
	c.mid = a.Plus(b).ScaledBy(0.5)
	c.probe = 0.1 * math.Min(d, c.length)
	at := func(s1, s2 float64) geom.Vector {
		return c.mid.Plus(c.w1.WithMagnitude(c.probe * s1)).Plus(c.w2.WithMagnitude(c.probe * s2))
	}
	inside := func(p geom.Vector) bool { return mesh.WindingNumber(p) > 0.5 }
	switch {
	case !inside(at(-1, -1)) || inside(at(1, 1)):
		return c, fmt.Errorf("%s is not an edge of the solid", seg.label)
	case inside(at(1, -1)) || inside(at(-1, 1)):
		return c, fmt.Errorf("%s is concave: a chamfer cuts only edges that stick out", seg.label)
	}
	return c, nil
}

// chamferWedge is the wedge that cuts edge he of the solid whose
// triangles are in mesh, at distance d: a triangle at the start of
// the edge and the vector it is swept along. With a second distance d2,
// d lies on the face whose outward normal is first and d2 on the other.
// The chamfer's edges are segs, seg or a piece of it among them: one that
// meets seg where the solid goes on is at an inside corner, which wedges
// don't make.
func chamferWedge(mesh *srf.SMesh, seg chamferSegment, segs []chamferSegment, d, d2 float64, first geom.Vector) (tri [3]geom.Vector, along geom.Vector, err error) {
	c, err := cornerForWedge(mesh, seg, d)
	if err != nil {
		return tri, along, err
	}
	a, length, ed, probe, m := seg.a, c.length, c.ed, c.probe, c.mid
	n1, n2, w1, w2 := c.n1, c.n2, c.w1, c.w2
	inside := func(p geom.Vector) bool { return mesh.WindingNumber(p) > 0.5 }
	// Face 1 goes on from the edge against w2, face 2 against w1.
	u1, u2 := w2.WithMagnitude(1).ScaledBy(-1), w1.WithMagnitude(1).ScaledBy(-1)
	d1, dd2 := d, d
	if d2 != 0 {
		// The first distance on the first face.
		if n1.Dot(first) > n2.Dot(first) {
			dd2 = d2
		} else {
			d1 = d2
		}
	}
	// The chamfer's lines on the faces must be on them: just under
	// each is solid, just over it is not.
	for _, f := range []struct {
		u, n geom.Vector
		d    float64
	}{{u1, n1, d1}, {u2, n2, dd2}} {
		q := m.Plus(f.u.ScaledBy(f.d))
		if !inside(q.Minus(f.n.ScaledBy(probe))) || inside(q.Plus(f.n.ScaledBy(probe))) {
			return tri, along, fmt.Errorf("a distance of %g is wider than a face at %s", f.d, seg.label)
		}
	}
	// past is how far the wedge goes on past the end p of the edge, out
	// along dir.
	past := func(p, dir geom.Vector) (float64, error) {
		// A point as good as on the edge's line: a face that leans over
		// the end from it has it outside.
		q := p.Plus(dir.ScaledBy(probe)).Plus(u1.Plus(u2).ScaledBy(0.01 * probe))
		if !inside(q) {
			return 2 * math.Max(d1, dd2), nil
		}
		if len(edgeFaceNormals(mesh, p, p.Plus(dir.ScaledBy(probe)))) == 2 {
			// The edge itself goes on.
			return 0, nil
		}
		for _, o := range segs {
			if !o.arc && (o.a.Equals(p) || o.b.Equals(p)) && math.Abs(o.b.Minus(o.a).WithMagnitude(1).Dot(ed)) < 1-1e-6 {
				return 0, fmt.Errorf("%s and %s: %w", seg.label, o.label, errWedgeCorner)
			}
		}
		return 0, nil
	}
	before, err := past(a, ed.ScaledBy(-1))
	if err != nil {
		return tri, along, err
	}
	after, err := past(seg.b, ed)
	if err != nil {
		return tri, along, err
	}
	p := a.Minus(ed.ScaledBy(before))
	tri = [3]geom.Vector{
		p.Plus(u1.ScaledBy(d1)),
		p.Plus(u2.ScaledBy(dd2)),
		p.Minus(u1.ScaledBy(d1).Plus(u2.ScaledBy(dd2))),
	}
	return tri, ed.ScaledBy(before + length + after), nil
}

// edgeFaceNormals are the distinct outward normals of the triangles
// of mesh that have a side along the segment from a to b.
func edgeFaceNormals(mesh *srf.SMesh, a, b geom.Vector) []geom.Vector {
	const tol = 10 * core.LengthEps
	ab := b.Minus(a)
	l2 := ab.MagSquared()
	onLine := func(p geom.Vector) (float64, bool) {
		t := p.Minus(a).Dot(ab) / l2
		return t, p.Minus(a.Plus(ab.ScaledBy(t))).Magnitude() < tol
	}
	// alongEdge reports whether the side from p to q lies on the line
	// and overlaps the segment.
	alongEdge := func(p, q geom.Vector) bool {
		tp, okp := onLine(p)
		tq, okq := onLine(q)
		if !okp || !okq {
			return false
		}
		lo, hi := math.Min(tp, tq), math.Max(tp, tq)
		eps := tol / math.Sqrt(l2)
		return math.Min(hi, 1)-math.Max(lo, 0) > eps
	}
	var normals []geom.Vector
	for i := range mesh.Triangles {
		t := &mesh.Triangles[i]
		if !alongEdge(t.A, t.B) && !alongEdge(t.B, t.C) && !alongEdge(t.C, t.A) {
			continue
		}
		n := t.Normal().WithMagnitude(1)
		dup := false
		for _, o := range normals {
			if o.Dot(n) > 1-1e-9 {
				dup = true
				break
			}
		}
		if !dup {
			normals = append(normals, n)
		}
	}
	return normals
}

// generateChamferShell joins the wedges of the group's straight edges
// into its shell, which the pipeline takes from the solid so far. With
// circular edges it makes the solid itself, and says so: a copy of the
// solid so far with those edges cut by cones (topo.FilletPicks), less
// the wedges.
func (g *Group) generateChamferShell(sk *Sketch) (done bool) {
	g.MeshCombine = CombineDifference
	if len(g.Edges) == 0 && len(g.SolidEdges) == 0 {
		g.setProblem(nil, "the chamfer has no edges")
		return false
	}
	d, d2 := g.ValB, g.ValC
	if d <= 0 {
		g.setProblem(nil, "a chamfer's distance must be more than zero")
		return false
	}
	if d2 < 0 {
		g.setProblem(nil, "a chamfer's second distance must be more than zero, or zero for the first again")
		return false
	}
	prev := g.PreviousGroup(sk)
	if prev == nil {
		g.setProblem(nil, "there is no solid to chamfer")
		return false
	}
	var mesh srf.SMesh
	solidMesh(prev, &mesh)
	if len(mesh.Triangles) == 0 {
		g.setProblem(nil, "there is no solid to chamfer")
		return false
	}
	segs, err := sk.chamferSegments(prev, g.Edges, g.SolidEdges)
	if err != nil {
		g.setProblem(nil, "%v", err)
		return false
	}
	leftOfRounded(prev, segs)
	picks := chamferPicks(segs, d2, g.EdgeRadii, g.EdgeSeconds)
	// On a shell every edge is cut by the fillet's local edit, flat:
	// straight ones as circular ones, so concave edges and chains through
	// smooth joins come too (roadmap 15.1). Where that can't be done, as
	// at a corner where a concave edge meets the cut, and on a solid
	// forced to a mesh, which has no faces to edit, straight edges are
	// cut by wedges and a Boolean, as before.
	// failed is the problem a wedge's err gives, with where it is: the
	// edit's own when the wedge only says the edge isn't between flat faces.
	var editErr error
	failed := func(err error, at *geom.Vector) {
		if reason := editReason(err, editErr); !errors.Is(err, reason) {
			err, at = reason, nil
			if fe, ok := errors.AsType[*topo.FilletError](err); ok {
				at = &fe.At
			}
		}
		g.setProblem(at, "%v", err)
	}
	if !prev.IsForcedToMesh(sk) && len(prev.RunningShell.Surface) > 0 {
		giveBack := sk.lendPace(&prev.RunningShell)
		sh, _, err := sk.editSolid(&prev.RunningShell, picks, d, srf.OriginFor(g.H.V, 0), true, trialTake, nil)
		giveBack()
		editErr = err
		if err == nil {
			g.RunningShell = sh
			g.ThisShell.MakeFromCopyOf(&sh)
			return true
		}
		if topo.RollingRefusal(err) || topo.NotClosedRefusal(err) {
			// A wedge would stand open across a curved face, or the
			// edit's solid is not closed: the edit's reason is the
			// group's.
			g.RunningShell.MakeFromCopyOf(&prev.RunningShell)
			if fe, ok := errors.AsType[*topo.FilletError](err); ok {
				at := fe.At
				g.setProblem(&at, "%v", err)
			} else {
				g.setProblem(nil, "%v", err)
			}
			return true
		}
	}
	first, err := firstFaces(prev, segs, picks)
	if err != nil {
		failed(err, nil)
		return false
	}
	var arcs []topo.FilletPick
	var straight []chamferSegment
	var firstOf []geom.Vector
	var pickOf []topo.FilletPick
	for i, seg := range segs {
		if seg.arc {
			arcs = append(arcs, picks[i])
		} else {
			straight = append(straight, seg)
			firstOf = append(firstOf, first[i])
			pickOf = append(pickOf, picks[i])
		}
	}
	var wedges []srf.SShell
	for i, seg := range straight {
		seg = wholeRun(prev, seg)
		if err := curvesOn(prev, seg); err != nil {
			failed(err, nil)
			return false
		}
		tri, along, err := chamferWedge(&mesh, seg, segs, pickDistance(pickOf[i], d), pickOf[i].D2, firstOf[i])
		if err != nil {
			m := seg.a.Plus(seg.b).ScaledBy(0.5)
			failed(err, &m)
			return false
		}
		w := srf.SShell{Tol: sk.tol}
		w.MakePrism(tri[:], geom.Vector{}, along, g.Color)
		wedges = append(wedges, w)
	}
	if len(arcs) == 0 {
		g.ThisShell = unionAll(wedges)
		return false
	}
	g.RunningShell.MakeFromCopyOf(&prev.RunningShell)
	if prev.IsForcedToMesh(sk) || len(prev.RunningShell.Surface) == 0 {
		g.setProblem(nil, "the solid so far is a triangle mesh, which has no circular edges to cut")
		return true
	}
	sh, _, err := sk.editSolid(&prev.RunningShell, arcs, d, srf.OriginFor(g.H.V, 0), true, trialTake, sk.kernelPace())
	if err != nil {
		if fe, ok := errors.AsType[*topo.FilletError](err); ok {
			at := fe.At
			g.setProblem(&at, "%v", err)
		} else {
			g.setProblem(nil, "%v", err)
		}
		return true
	}
	if len(wedges) > 0 {
		cutter := unionAll(wedges)
		var out srf.SShell
		out.MakeFromDifferenceOf(&sh, &cutter)
		sh = out
	}
	g.RunningShell = sh
	g.ThisShell.MakeFromCopyOf(&sh)
	return true
}

// pickDistance is the distance a chamfer cuts pick p at: its own, or
// the group's d.
func pickDistance(p topo.FilletPick, d float64) float64 {
	if p.R != 0 {
		return p.R
	}
	return d
}

// unionAll joins shells a pair at a time.
func unionAll(shells []srf.SShell) srf.SShell {
	for len(shells) > 1 {
		var next []srf.SShell
		for i := 0; i < len(shells); i += 2 {
			if i+1 == len(shells) {
				next = append(next, shells[i])
				continue
			}
			var u srf.SShell
			u.MakeFromUnionOf(&shells[i], &shells[i+1])
			next = append(next, u)
		}
		shells = next
	}
	if len(shells) == 0 {
		return srf.SShell{}
	}
	return shells[0]
}
