package topo

import (
	"math"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A chamfer made again on the inside of a shell (shellfillet.go). The
// wall at it is the thickness t, measured square to it, when the inside's
// chamfer is the solid's moved in by t. In the section square to the edge
// the faces' lines move in by t too, or stay where the face is taken
// away, so the corner they meet in comes nearer the moved chamfer at an
// edge that sticks out, and goes farther from it at one that goes in. The
// setbacks inside are where the moved chamfer's line meets the moved
// faces: at a square edge cut back by d on both, d - (2-√2)t, or
// d + (2-√2)t where it goes in. Where the corner lies no farther out than
// the moved chamfer there is nothing to cut, and the inside's edge stays
// sharp.
//
// At the rim of a face taken away the same holds of the edge the inside
// is open along. Where the chamfer would leave the inside sharp were the
// face a wall, the thickness has eaten it, and the inside runs straight
// out past it, as past a fillet; else the wall leans in along it, as
// thick as elsewhere.

// chamferedEdge is an edge a chamfer cut: its setbacks on its two faces,
// in the order of EdgeFaces, and which of the chamfer's runs of edges
// that go on smoothly into each other it is of.
type chamferedEdge struct {
	e, run  int
	d       [2]float64
	concave bool
}

// chamferedEdges are the edges the chamfer st cut, after being the solid
// it made: those picked, and those the picked ones go on into smoothly,
// which the chamfer follows.
func (t *Topology) chamferedEdges(st FilletStep, after *Topology) ([]chamferedEdge, error) {
	var out []chamferedEdge
	at := map[int]int{}
	add := func(ce chamferedEdge) error {
		var err error
		if ce.concave, err = t.edgeGoesIn(ce.e); err != nil {
			return err
		}
		at[ce.e] = len(out)
		out = append(out, ce)
		return nil
	}
	for _, p := range st.Picks {
		e, err := t.PickEdge(p)
		if err != nil {
			return nil, err
		}
		ef := t.EdgeFaces(e)
		if _, dup := at[e]; dup || ef[0] < 0 || ef[1] < 0 {
			continue
		}
		ce := chamferedEdge{e: e, run: len(out), d: [2]float64{p.radius(st.R), p.radius(st.R)}}
		if p.D2 != 0 {
			first := 0
			if a, b := t.Faces[ef[0]].ID, t.Faces[ef[1]].ID; p.First == b || p.First == 0 && b < a {
				first = 1
			}
			ce.d[1-first] = p.D2
		}
		if err := add(ce); err != nil {
			return nil, err
		}
		if last := &out[len(out)-1]; p.D2 != 0 && !t.cutAs(*last, after) {
			// The rolling ball cuts a chamfer at its first distance on both
			// faces, whatever the second.
			if last.d[0], last.d[1] = p.radius(st.R), p.radius(st.R); !t.cutAs(*last, after) {
				return nil, shellErr(midpoint(t.Edges[e].Points), "how far back the chamfer goes here can't be told from the solid")
			}
		}
	}
	for i := 0; i < len(out); i++ { //nolint:intrange // out grows while it is walked
		ce := out[i]
		for _, v := range t.Edges[ce.e].V {
			for _, x := range t.Vertices[v].Edges {
				if k, ok := at[x]; ok {
					if x != ce.e && t.runsOn(ce.e, x, v) {
						joinRuns(out, ce.run, out[k].run)
					}
					continue
				}
				xf := t.EdgeFaces(x)
				if xf[0] < 0 || xf[1] < 0 || !t.runsOn(ce.e, x, v) || after.hasEdge(t.Edges[x].Points) {
					continue
				}
				d := ce.d
				if t.crossed(ce.e, x, v) {
					d[0], d[1] = d[1], d[0]
				}
				if err := add(chamferedEdge{e: x, run: out[i].run, d: d}); err != nil {
					return nil, err
				}
			}
		}
	}
	return out, nil
}

// cutAs reports whether after has a face where the chamfer of edge ce
// with its setbacks lies, halfway along it.
func (t *Topology) cutAs(ce chamferedEdge, after *Topology) bool {
	for _, part := range []float64{0.5, 0.4, 0.6} {
		cs, ok := t.insideChamfer(ce, [2]float64{}, 0, part)
		if !ok {
			continue
		}
		if f, d := after.FaceAt(cs.mid); f >= 0 && d < 1e-4*max(1, ce.d[0], ce.d[1]) {
			return true
		}
	}
	return false
}

// joinRuns makes the runs a and b of edges one.
func joinRuns(edges []chamferedEdge, a, b int) {
	for i := range edges {
		if edges[i].run == b {
			edges[i].run = a
		}
	}
}

// runsOn reports whether edges a and b, which meet at vertex v, go on
// into each other smoothly there.
func (t *Topology) runsOn(a, b, v int) bool {
	p := t.Vertices[v].P
	na, ea := t.normalsAt(a, p)
	nb, eb := t.normalsAt(b, p)
	if !ea || !eb {
		return false
	}
	da, db := na[0].Cross(na[1]), nb[0].Cross(nb[1])
	if da.Magnitude() < 1e-6 || db.Magnitude() < 1e-6 {
		return false
	}
	if math.Abs(da.WithMagnitude(1).Dot(db.WithMagnitude(1))) < seamCos {
		return false
	}
	// Their faces too, one way round or the other.
	same := min(na[0].Dot(nb[0]), na[1].Dot(nb[1]))
	other := min(na[0].Dot(nb[1]), na[1].Dot(nb[0]))
	return max(same, other) >= seamCos
}

// crossed reports whether edge b's first face goes on from edge a's
// second, at the vertex v they run on into each other at.
func (t *Topology) crossed(a, b, v int) bool {
	p := t.Vertices[v].P
	na, _ := t.normalsAt(a, p)
	nb, _ := t.normalsAt(b, p)
	return min(na[0].Dot(nb[1]), na[1].Dot(nb[0])) > min(na[0].Dot(nb[0]), na[1].Dot(nb[1]))
}

// normalsAt are the outward normals of edge e's faces at p; false where
// it has not two.
func (t *Topology) normalsAt(e int, p geom.Vector) ([2]geom.Vector, bool) {
	var n [2]geom.Vector
	for i, f := range t.EdgeFaces(e) {
		if f < 0 {
			return n, false
		}
		_, n[i] = footOn(t.Surface(f), p)
	}
	return n, true
}

// footOn is the point of s nearest p, and its normal there.
func footOn(s *srf.SSurface, p geom.Vector) (foot, n geom.Vector) {
	var u, v float64
	s.ClosestPointToUV(p, &u, &v, true)
	return s.PointAt(u, v), s.NormalAt(u, v).WithMagnitude(1)
}

// hasEdge reports whether the solid has an edge along the curve with
// points pts.
func (t *Topology) hasEdge(pts []geom.Vector) bool {
	p := pts[len(pts)/2]
	if len(pts) == 2 {
		p = pts[0].Plus(pts[1]).ScaledBy(0.5)
	}
	if t.edgeAtPoint(p) >= 0 {
		return true
	}
	if len(pts) == 2 {
		return false
	}
	e, d := t.EdgeAt(p, false)
	return e >= 0 && d < 1e-3 && !t.Straight(e)
}

// chamferSection is a chamfer's section on a shell's inside, at a point
// of its edge.
type chamferSection struct {
	// d are the setbacks that keep the wall, on the edge's two faces, and
	// depth how far the inside's corner lies beyond the chamfer moved in;
	// no more than zero where the corner stays sharp.
	d     [2]float64
	depth float64
	// cos is the cosine of the angle at the corner between the chamfer's
	// ends, or where it stays sharp between the faces.
	cos float64
	// mid is the middle of the solid's chamfer, out its outward normal.
	mid, out geom.Vector
}

// height is how far the corner of the section's inside lies from a
// chamfer with setbacks d.
func (cs chamferSection) height(d [2]float64) float64 {
	across := math.Sqrt(d[0]*d[0] + d[1]*d[1] - 2*d[0]*d[1]*cs.cos)
	return d[0] * d[1] * math.Sqrt(max(0, 1-cs.cos*cs.cos)) / across
}

// insideChamfer is the section, part of the way along the chamfered edge
// ce, of the chamfer moved in by thick, where the edge's faces move in by
// move. It is false where the faces moved meet in no edge there.
func (t *Topology) insideChamfer(ce chamferedEdge, move [2]float64, thick, part float64) (chamferSection, bool) {
	var cs chamferSection
	ef := t.EdgeFaces(ce.e)
	s := [2]*srf.SSurface{t.Surface(ef[0]), t.Surface(ef[1])}
	p, ok := underBoth(s, pointAlongPolyline(t.Edges[ce.e].Points, part), [2]float64{})
	if !ok {
		return cs, false
	}
	q, ok := underBoth(s, p, move)
	if !ok {
		return cs, false
	}
	// into are the directions from x, where the faces meet, into them.
	into := func(x geom.Vector) (u [2]geom.Vector, along geom.Vector) {
		_, n0 := footOn(s[0], x)
		_, n1 := footOn(s[1], x)
		along = n0.Cross(n1).WithMagnitude(1)
		n := [2]geom.Vector{n0, n1}
		for k := range u {
			u[k] = along.Cross(n[k]).WithMagnitude(1)
			if (u[k].Dot(n[1-k]) > 0) != ce.concave {
				u[k] = u[k].ScaledBy(-1)
			}
		}
		return u, along
	}
	u, along := into(p)
	// The chamfer's ends: the points of the faces at its setbacks.
	var ends [2]geom.Vector
	for k := range ends {
		dir := u[k]
		for range 100 {
			x := p.Plus(dir.ScaledBy(ce.d[k]))
			foot, _ := footOn(s[k], x)
			to := foot.Minus(p)
			to = to.Minus(along.ScaledBy(to.Dot(along))).WithMagnitude(1)
			moved := to.Minus(dir).Magnitude()
			if dir = to; moved < 1e-12 {
				break
			}
		}
		ends[k] = p.Plus(dir.ScaledBy(ce.d[k]))
	}
	cs.mid = ends[0].Plus(ends[1]).ScaledBy(0.5)
	across := ends[1].Minus(ends[0]).WithMagnitude(1)
	out := along.Cross(across).WithMagnitude(1)
	if (p.Minus(ends[0]).Dot(out) < 0) != ce.concave {
		out = out.ScaledBy(-1)
	}
	cs.out = out
	cs.depth = q.Minus(ends[0]).Dot(out) + thick
	if ce.concave {
		cs.depth = -cs.depth
	}
	iu, ialong := into(q)
	cs.cos = iu[0].Dot(iu[1])
	if cs.depth <= 0 {
		return cs, true
	}
	// Where the chamfer moved in meets the faces moved in.
	for k := range ends {
		x := ends[k].Minus(out.ScaledBy(thick))
		for range 50 {
			foot, n := footOn(s[k], x)
			slope := n.Dot(across)
			if math.Abs(slope) < 1e-9 {
				return cs, false
			}
			step := (-move[k] - x.Minus(foot).Dot(n)) / slope
			x = x.Plus(across.ScaledBy(step))
			if math.Abs(step) < 1e-11 {
				break
			}
		}
		to := x.Minus(q)
		iu[k] = to.Minus(ialong.ScaledBy(to.Dot(ialong)))
		cs.d[k] = iu[k].Magnitude()
	}
	cs.cos = iu[0].Dot(iu[1]) / (cs.d[0] * cs.d[1])
	return cs, true
}

// sharpBelow is the depth at which a chamfer inside is no more than the
// kernel should cut: the edge is left sharp.
func (fs *filletedShell) sharpBelow() float64 {
	return sharpDepth(fs.sh.Tol, fs.thick)
}

func sharpDepth(tol srf.Tolerance, thick float64) float64 {
	return max(10*geom.LengthEps, min(tol.ChordTolMm(), 0.02*thick))
}

// chamferParts are where along a chamfered edge its section is worked
// out: between flat faces one will do.
func (t *Topology) chamferParts(e int) []float64 {
	flat := t.Straight(e)
	for _, f := range t.EdgeFaces(e) {
		if _, ok := t.planarNormal(f); !ok {
			flat = false
		}
	}
	if flat {
		return []float64{0.5}
	}
	return []float64{0.02, 0.15, 0.3, 0.5, 0.7, 0.85, 0.98}
}

// eaten reports whether a wall of thick leaves the inside sharp at the
// chamfered edge ce, its faces both walls.
func (t *Topology) eaten(ce chamferedEdge, thick, sharp float64) bool {
	for _, part := range t.chamferParts(ce.e) {
		if cs, ok := t.insideChamfer(ce, [2]float64{thick, thick}, thick, part); ok && cs.depth > sharp {
			return false
		}
	}
	return true
}

// RimRunsOut reports whether one of the faces open has an edge that a
// chamfer among steps cut back by so little that a wall of thick eats it:
// the inside of a shell then runs straight out past the chamfer
// (ShellFilleted), where one of the solid's faces alone, each moved in,
// would lean in along it. sh is what the steps made.
func RimRunsOut(sh *srf.SShell, steps []FilletStep, open []srf.FaceID, thick float64) bool {
	opens := map[srf.FaceID]bool{}
	for _, id := range open {
		opens[id] = true
	}
	for k, st := range steps {
		if !st.Flat {
			continue
		}
		t, after, err := stepTopologies(sh, steps, k)
		if err != nil {
			return false
		}
		edges, err := t.chamferedEdges(st, after)
		if err != nil {
			return false
		}
		for _, ce := range edges {
			ef := t.EdgeFaces(ce.e)
			if opens[t.Faces[ef[0]].ID] != opens[t.Faces[ef[1]].ID] && !ce.concave && t.eaten(ce, thick, sharpDepth(sh.Tol, thick)) {
				return true
			}
		}
	}
	return false
}

// stepTopologies are the topologies of the solids before and after step
// k of those that made sh.
func stepTopologies(sh *srf.SShell, steps []FilletStep, k int) (before, after *Topology, err error) {
	if before, err = Build(steps[k].Before); err != nil {
		return nil, nil, err
	}
	if k+1 < len(steps) {
		sh = steps[k+1].Before
	}
	after, err = Build(sh)
	return before, after, err
}

// chamferRims sorts the chamfered edges of the faces taken away, of
// solid t's edges cut: those the thickness has eaten, past which the
// inside runs straight out, and the others, along which it leans in.
func (fs *filletedShell) chamferRims(t *Topology, cut []chamferedEdge) error {
	for _, ce := range cut {
		ef := t.EdgeFaces(ce.e)
		mark := chamferMark{pts: t.Edges[ce.e].Points, concave: ce.concave, reach: max(ce.d[0], ce.d[1])}
		for _, f := range ef {
			id := t.Faces[f].ID
			if !fs.open[id] {
				continue
			}
			fs.partly[id] = true
			if mark.eaten = !ce.concave && t.eaten(ce, fs.thick, fs.sharpBelow()); mark.eaten {
				continue
			}
			if _, flat := t.planarNormal(f); !flat {
				return shellErr(midpoint(t.Edges[ce.e].Points), "a curved face is taken away whose edge is chamfered by more than the thickness hides; "+
					"a shell opens flat faces with such edges only")
			}
		}
		fs.marks = append(fs.marks, mark)
	}
	return nil
}

// chamferMark is an edge a chamfer cut, as measureWalls needs it: whether
// it goes in, whether it is the rim of a face taken away that the
// thickness has eaten, and how far the chamfer and its corners reach from
// it, the larger of its setbacks.
type chamferMark struct {
	pts            []geom.Vector
	concave, eaten bool
	reach          float64
}

// byEatenRim reports whether p lies on a chamfer the inside runs straight
// out past, or on a corner of one.
func (fs *filletedShell) byEatenRim(p geom.Vector) bool {
	for _, m := range fs.marks {
		if m.eaten && distanceToPolyline(p, m.pts) <= m.reach+fs.sh.Tol.ChordTolMm() {
			return true
		}
	}
	return false
}

// byConcave reports whether the chamfered edge nearest p goes in.
func (fs *filletedShell) byConcave(p geom.Vector) bool {
	best, bestD := chamferMark{}, math.Inf(1)
	for _, m := range fs.marks {
		if d := distanceToPolyline(p, m.pts); d < bestD {
			best, bestD = m, d
		}
	}
	return best.concave
}

// squareTo is how far m lies from p along the direction to, +Inf where it
// is not there.
func squareTo(m *srf.SMesh, p, to geom.Vector) float64 {
	d := math.Inf(1)
	for i := range m.Triangles {
		// A triangle is met from one side only: each is tried from both.
		for _, dir := range []geom.Vector{to, to.ScaledBy(-1)} {
			if _, at, ok := m.Triangles[i].Raytrace(p, dir); ok {
				if x := at.Minus(p).Dot(to); x > 0 {
					d = min(d, x)
				}
			}
		}
	}
	return d
}

// insideEdge is an edge of the inside to be chamfered as edge ce of the
// solid is.
type insideEdge struct {
	ce       chamferedEdge
	e        int
	at       geom.Vector
	sections []chamferSection
	// crossed says the inside's edge has its faces the other way round.
	crossed bool
}

// insideChamfers are the edges of inner that the chamfer step k's go to,
// with their setbacks, the faces opens reports staying where they are.
func (fs *filletedShell) insideChamfers(k int, inner *srf.SShell, opens func(srf.FaceID) bool) ([]FilletPick, error) {
	t, after, err := stepTopologies(fs.sh, fs.steps, k)
	if err != nil {
		return nil, err
	}
	cut, err := t.chamferedEdges(fs.steps[k], after)
	if err != nil {
		return nil, err
	}
	it, err := Build(inner)
	if err != nil {
		return nil, err
	}
	runs := map[int][]insideEdge{}
	var order []int
	for _, ce := range cut {
		ef := t.EdgeFaces(ce.e)
		move := [2]float64{fs.thick, fs.thick}
		rim := false
		for i, f := range ef {
			if opens(t.Faces[f].ID) {
				move[i], rim = 0, true
			}
		}
		if rim && !ce.concave && t.eaten(ce, fs.thick, fs.sharpBelow()) {
			continue
		}
		ie := insideEdge{ce: ce}
		var ok bool
		if ie.e, ie.at, ok = t.movedEdge(ce.e, it, move); ok {
			ie.crossed, ok = t.sameFaces(ce.e, it, ie.e, ie.at)
		}
		if !ok {
			// The thickness has eaten a face at the edge, as a rounded
			// corner of a smaller radius, and the walls beside it meet in a
			// sharp edge; where it is another thing the wall comes out thin
			// and measureWalls refuses it. An edge that goes in fills the
			// wall when left sharp, which is not refused there.
			if ce.concave {
				return nil, shellErr(midpoint(t.Edges[ce.e].Points), "a thickness of %g leaves the inside no edge where the solid's is chamfered", fs.thick)
			}
			continue
		}
		for _, part := range t.chamferParts(ce.e) {
			if cs, ok := t.insideChamfer(ce, move, fs.thick, part); ok {
				ie.sections = append(ie.sections, cs)
			}
		}
		if len(ie.sections) == 0 {
			return nil, shellErr(midpoint(t.Edges[ce.e].Points), "a chamfer inside that keeps the wall %g thick can't be worked out here", fs.thick)
		}
		if runs[ce.run] == nil {
			order = append(order, ce.run)
		}
		runs[ce.run] = append(runs[ce.run], ie)
	}
	var picks []FilletPick
	for _, r := range order {
		ps, err := fs.runPicks(t, it, runs[r])
		if err != nil {
			return nil, err
		}
		picks = append(picks, ps...)
	}
	return picks, nil
}

// sameFaces reports whether edge ie of the inside it, through q, lies
// between faces that face as those of the solid's edge e do, and whether
// they are the other way round.
func (t *Topology) sameFaces(e int, it *Topology, ie int, q geom.Vector) (crossed, ok bool) {
	n, ok1 := t.normalsAt(e, q)
	in, ok2 := it.normalsAt(ie, q)
	if !ok1 || !ok2 {
		return false, false
	}
	const alike = 1 - 1e-4
	if n[0].Dot(in[0]) > alike && n[1].Dot(in[1]) > alike {
		return false, true
	}
	return true, n[0].Dot(in[1]) > alike && n[1].Dot(in[0]) > alike
}

// runPicks are the picks that chamfer a run of edges of the inside, which
// one pair of setbacks must serve: those that leave the wall nowhere
// thinner than asked. Where the angle between the faces changes so along
// the run that the wall would come out thicker by a twentieth elsewhere,
// the shell is refused.
func (fs *filletedShell) runPicks(t, it *Topology, run []insideEdge) ([]FilletPick, error) {
	concave := run[0].ce.concave
	var d [2]float64
	none := true
	lead := run[0]
	// flipped reports whether an edge's faces come the other way round
	// than the run's first's: told by its setbacks on the solid, where they
	// are unlike.
	flipped := func(ie insideEdge) bool {
		return math.Abs(ie.ce.d[0]-lead.ce.d[0]) > 1e-9*lead.ce.d[0]
	}
	for _, ie := range run {
		for _, cs := range ie.sections {
			if cs.depth <= fs.sharpBelow() {
				continue
			}
			x := cs.d
			if flipped(ie) {
				x[0], x[1] = x[1], x[0]
			}
			for k := range d {
				switch {
				case none:
					d[k] = x[k]
				case concave:
					d[k] = min(d[k], x[k])
				default:
					d[k] = max(d[k], x[k])
				}
			}
			none = false
		}
	}
	if none {
		return nil, nil
	}
	pick := func(ie insideEdge, d [2]float64) FilletPick {
		if flipped(ie) {
			d[0], d[1] = d[1], d[0]
		}
		return it.insidePick(ie, d, 1e-7*fs.thick)
	}
	alike := false
	for _, ie := range run {
		if p := pick(ie, d); p.D2 == 0 || !it.needsRollingBall(ie.e, p.R) || it.cutsTwo(p, ie.e) {
			continue
		}
		// The rolling ball cuts alike on both faces.
		alike = true
		if concave {
			d[0] = min(d[0], d[1])
		} else {
			d[0] = max(d[0], d[1])
		}
		d[1] = d[0]
	}
	var picks []FilletPick
	covered := map[int]bool{}
	for _, ie := range run {
		x := d
		if flipped(ie) {
			x[0], x[1] = x[1], x[0]
		}
		for _, cs := range ie.sections {
			if math.Abs(cs.height(x)-max(0, cs.depth)) > 0.05*fs.thick {
				if alike {
					return nil, shellErr(midpoint(t.Edges[ie.ce.e].Points), "a chamfer here cuts alike on both faces, "+
						"and inside it would need two distances to keep the wall %g thick: make the shell first, then the chamfer", fs.thick)
				}
				return nil, shellErr(midpoint(t.Edges[ie.ce.e].Points), "the angle between the faces changes along this chamfered edge, "+
					"and no one chamfer inside keeps the wall %g thick along it: make the shell first, then the chamfer", fs.thick)
			}
		}
		if covered[ie.e] {
			continue
		}
		it.cover(ie.e, covered)
		picks = append(picks, pick(ie, d))
	}
	return picks, nil
}

// insidePick picks the inside's edge ie for a chamfer with setbacks d, in
// the order of the solid's edge's faces; alike where they differ by no
// more than same.
func (t *Topology) insidePick(ie insideEdge, d [2]float64, same float64) FilletPick {
	ed := &t.Edges[ie.e]
	p := FilletPick{A: t.Vertices[ed.V[0]].P, B: t.Vertices[ed.V[1]].P}
	if !t.Straight(ie.e) {
		p = FilletPick{At: ie.at, Arc: true}
	}
	p.R = d[0]
	if math.Abs(d[0]-d[1]) > same {
		f := t.EdgeFaces(ie.e)[0]
		if ie.crossed {
			f = t.EdgeFaces(ie.e)[1]
		}
		p.D2, p.First = d[1], t.Faces[f].ID
	}
	return p
}

// cutsTwo reports whether the chamfer p of edge e, of two distances, is
// cut at both; true too where it can't be cut alone, which tells nothing.
func (t *Topology) cutsTwo(p FilletPick, e int) bool {
	sh := t.shell.Clone()
	if FilletPicks(&sh, []FilletPick{p}, p.R, workOrigins+1<<25, true) != nil {
		return true
	}
	after, err := Build(&sh)
	if err != nil {
		return true
	}
	ce := chamferedEdge{e: e, d: [2]float64{p.R, p.D2}}
	if t.Faces[t.EdgeFaces(e)[0]].ID != p.First {
		ce.d[0], ce.d[1] = p.D2, p.R
	}
	if ce.concave, err = t.edgeGoesIn(e); err != nil {
		return true
	}
	return t.cutAs(ce, after)
}

// cover marks edge e and those it goes on into smoothly, which a pick of
// it chamfers too.
func (t *Topology) cover(e int, covered map[int]bool) {
	todo := []int{e}
	covered[e] = true
	for len(todo) > 0 {
		e, todo = todo[0], todo[1:]
		for _, v := range t.Edges[e].V {
			for _, x := range t.Vertices[v].Edges {
				if xf := t.EdgeFaces(x); covered[x] || xf[0] < 0 || xf[1] < 0 || !t.runsOn(e, x, v) {
					continue
				}
				covered[x] = true
				todo = append(todo, x)
			}
		}
	}
}

// insideCorners is how a chamfer step is made inside at corners where
// its chamfers meet, all sticking out. The kernel fills such a corner by
// the setbacks, and those inside, less by the thickness, fill it another
// way than the solid's moved in. So there the inside is cut by the planes
// themselves: each chamfer's, moved in, and those of the faces that fill
// the solid's corners.

// cutPlane is a plane to cut an inside by: its normal, out of the solid,
// its level along that, a point by the middle of what it cuts off, the
// direction that runs along, and how far it may go that way and across.
type cutPlane struct {
	n          geom.Vector
	level      float64
	at, along  geom.Vector
	long, wide float64
}

// far reports whether p, past the plane, lies farther from what the cut is
// to take off than that goes: in another part of the inside.
func (c cutPlane) far(p geom.Vector) bool {
	to := p.Minus(c.at)
	run := to.Dot(c.along)
	run = max(-c.long+c.wide, min(c.long-c.wide, run))
	return to.Minus(c.along.ScaledBy(run)).Magnitude() > c.wide/2
}

// less is inner without what lies past the plane; false where more than a
// corner does, another part of the inside, or the cut fails. The face it
// leaves gets origin.
func (c cutPlane) less(inner *srf.SShell, origin uint32) (*srf.SShell, bool) {
	past := false
	var m srf.SMesh
	sh := inner.Clone()
	sh.TriangulateInto(&m)
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		for _, p := range []geom.Vector{tr.A, tr.B, tr.C} {
			if p.Dot(c.n) <= c.level+10*geom.LengthEps {
				continue
			}
			if past = true; c.far(p) {
				return nil, false
			}
		}
	}
	if !past {
		return inner, true
	}
	y := c.n.Cross(c.along)
	at := c.at.Plus(c.n.ScaledBy(c.level - c.at.Dot(c.n)))
	corner := func(a, b float64) geom.Vector {
		return at.Plus(c.along.ScaledBy(a * c.long)).Plus(y.ScaledBy(b * c.wide))
	}
	block := &srf.SShell{Tol: inner.Tol}
	block.MakePrism([]geom.Vector{corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, 1)},
		geom.Vector{}, c.n.ScaledBy(c.wide), inner.Surface[0].Color)
	// side names the block's other faces: one that is left in the result
	// cut through the inside beside the corner.
	const side = workOrigins - 1
	for i := range block.Surface {
		s := &block.Surface[i]
		s.Face, s.Origin = 0, side
		if s.NormalAt(0.5, 0.5).WithMagnitude(1).Dot(c.n) < -0.5 {
			s.Origin = origin
		}
	}
	out := &srf.SShell{Tol: inner.Tol}
	out.PaceBy(inner.Pace())
	out.MakeFromDifferenceOf(inner, block)
	if out.BooleanFailed || len(out.Surface) == 0 || unsound(out) {
		return nil, false
	}
	for i := range out.Surface {
		if out.Surface[i].Origin == side && len(out.Surface[i].Trim) > 0 {
			return nil, false
		}
	}
	return out, true
}

// cutCorners is inner chamfered as step k did the solid by planes; false
// where the step has no corner filled where all edges stick out, or cuts
// edges planes can't, and the kernel's chamfer is the one to make.
func (fs *filletedShell) cutCorners(k int, inner *srf.SShell, opens func(srf.FaceID) bool, last uint32) (*srf.SShell, bool) {
	t, after, err := stepTopologies(fs.sh, fs.steps, k)
	if err != nil {
		return nil, false
	}
	cut, err := t.chamferedEdges(fs.steps[k], after)
	if err != nil {
		return nil, false
	}
	var planes []cutPlane
	for _, ce := range cut {
		ef := t.EdgeFaces(ce.e)
		if ce.concave || len(t.chamferParts(ce.e)) > 1 {
			return nil, false
		}
		move := [2]float64{fs.thick, fs.thick}
		rim := false
		for i, f := range ef {
			if opens(t.Faces[f].ID) {
				move[i], rim = 0, true
			}
		}
		if rim && t.eaten(ce, fs.thick, fs.sharpBelow()) {
			continue
		}
		cs, ok := t.insideChamfer(ce, move, fs.thick, 0.5)
		if !ok {
			return nil, false
		}
		if cs.depth <= fs.sharpBelow() {
			continue
		}
		pts := t.Edges[ce.e].Points
		run := pts[len(pts)-1].Minus(pts[0])
		wide := 4 * (max(ce.d[0], ce.d[1], cs.d[0], cs.d[1]) + fs.thick)
		planes = append(planes, cutPlane{n: cs.out, level: cs.mid.Dot(cs.out) - fs.thick, at: cs.mid,
			along: run.WithMagnitude(1), long: run.Magnitude()/2 + wide, wide: wide})
	}
	corners := fs.corners(t, after, cut)
	if len(corners) == 0 {
		return nil, false
	}
	for _, c := range planes {
		out, ok := c.less(inner, last)
		if !ok {
			return nil, false
		}
		inner = out
		last--
	}
	for _, c := range corners {
		out, ok := c.less(inner, &last)
		if !ok {
			return nil, false
		}
		inner = out
	}
	return inner, true
}

// trimCorners is inner, chamfered by the kernel as step k did the solid,
// cut by the planes of the faces that fill the solid's corners, where
// that can be done; where it can't measureWalls tells what it leaves
// thin.
func (fs *filletedShell) trimCorners(k int, inner *srf.SShell, last uint32) (*srf.SShell, error) {
	t, after, err := stepTopologies(fs.sh, fs.steps, k)
	if err != nil {
		return nil, err
	}
	cut, err := t.chamferedEdges(fs.steps[k], after)
	if err != nil {
		return nil, err
	}
	for _, c := range fs.corners(t, after, cut) {
		if out, ok := c.less(inner, &last); ok {
			inner = out
		}
	}
	return inner, nil
}

// corners are the planes, moved in by the thickness, of the faces the
// chamfer of the edges cut filled corners of t with, after being the
// solid it made, at corners whose edges all stick out; not by a rim the
// inside runs straight out past.
func (fs *filletedShell) corners(t, after *Topology, cut []chamferedEdge) []cornerCut {
	had := map[srf.FaceID]bool{}
	for f := range t.Faces {
		had[t.Faces[f].ID] = true
	}
	for _, ce := range cut {
		if cs, ok := t.insideChamfer(ce, [2]float64{}, 0, 0.5); ok {
			if f, _ := after.FaceAt(cs.mid); f >= 0 {
				had[after.Faces[f].ID] = true
			}
		}
	}
	var out []cornerCut
	for f := range after.Faces {
		if had[after.Faces[f].ID] || len(after.Faces[f].Loops) != 1 {
			continue
		}
		var pts []geom.Vector
		for _, ce := range after.Loops[after.Faces[f].Loops[0]].CoEdges {
			if !after.Straight(after.CoEdges[ce].Edge) {
				pts = nil
				break
			}
			pts = append(pts, after.Vertices[after.Start(ce)].P)
		}
		if len(pts) < 3 {
			continue
		}
		var mid geom.Vector
		for _, p := range pts {
			mid = mid.Plus(p.ScaledBy(1 / float64(len(pts))))
		}
		if !t.sticksOut(t.nearestVertex(mid)) || fs.byEatenRim(mid) {
			continue
		}
		if c := fs.facePlanes(after, f, pts); len(c) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// cornerCut is the ways to cut an inside under a face that fills a
// corner, the closer to it first, each the planes to cut by.
type cornerCut [][]cutPlane

// less is inner cut the first of the ways that can be, its faces given
// origins from last down; false where none can.
func (w cornerCut) less(inner *srf.SShell, last *uint32) (*srf.SShell, bool) {
	for _, planes := range w {
		out, ok := inner, true
		at := *last
		for _, c := range planes {
			if out, ok = c.less(out, at); !ok {
				break
			}
			at--
		}
		if ok {
			*last = at
			return out, true
		}
	}
	return nil, false
}

// facePlanes are the planes to cut an inside by under face f of t, with
// corners pts: its own moved in by the thickness. A twisted one of four
// corners bends in along one diagonal and out along the other: the planes
// of its two triangles either side of the one it bends out along, or one
// plane square to its middle, each so far in that no point of the face
// over it is nearer than the thickness.
func (fs *filletedShell) facePlanes(t *Topology, f int, pts []geom.Vector) cornerCut {
	plane := func(tri []geom.Vector, n geom.Vector, under func(geom.Vector) bool) cutPlane {
		c := cutPlane{n: n, level: tri[0].Dot(n)}
		reach := 0.0
		for _, p := range tri {
			c.at = c.at.Plus(p.ScaledBy(1 / float64(len(tri))))
		}
		for _, p := range pts {
			reach = max(reach, p.Minus(c.at).Magnitude())
		}
		if under != nil {
			const g = 12
			for i := range g + 1 {
				for j := range g + 1 {
					a, b := float64(i)/g, float64(j)/g
					p := pts[0].ScaledBy((1 - a) * (1 - b)).Plus(pts[1].ScaledBy(a * (1 - b))).
						Plus(pts[2].ScaledBy(a * b)).Plus(pts[3].ScaledBy((1 - a) * b))
					if under(p) {
						c.level = min(c.level, p.Dot(n))
					}
				}
			}
		}
		c.level -= fs.thick
		c.along = n.NormalDir(0)
		c.long = 4 * (reach + fs.thick)
		c.wide = c.long
		return c
	}
	_, n := footOn(t.Surface(f), pts[0].Plus(pts[2]).ScaledBy(0.5))
	if n0, flat := t.planarNormal(f); flat {
		return cornerCut{{plane(pts, n0, nil)}}
	}
	if len(pts) != 4 {
		return nil
	}
	// The diagonal nearer the outside is the one it bends out along.
	k := 0
	if pts[1].Plus(pts[3]).Minus(pts[0].Plus(pts[2])).Dot(n) > 0 {
		k = 1
	}
	a, b, c, d := pts[k], pts[k+1], pts[k+2], pts[(k+3)%4]
	side := c.Minus(a).Cross(n)
	var out []cutPlane
	for _, tri := range [][]geom.Vector{{a, b, c}, {a, c, d}} {
		tn := tri[1].Minus(tri[0]).Cross(tri[2].Minus(tri[0]))
		if tn.Magnitude() < geom.LengthEps*geom.LengthEps {
			continue
		}
		if tn = tn.WithMagnitude(1); tn.Dot(n) < 0 {
			tn = tn.ScaledBy(-1)
		}
		third := b
		if tri[1] == c {
			third = d
		}
		sign := third.Minus(a).Dot(side)
		out = append(out, plane(tri, tn, func(p geom.Vector) bool { return p.Minus(a).Dot(side)*sign >= 0 }))
	}
	return cornerCut{out, {plane(pts, n, func(geom.Vector) bool { return true })}}
}

// nearestVertex is the vertex nearest p.
func (t *Topology) nearestVertex(p geom.Vector) int {
	best, bestD := -1, math.Inf(1)
	for v := range t.Vertices {
		if d := t.Vertices[v].P.Minus(p).Magnitude(); d < bestD {
			best, bestD = v, d
		}
	}
	return best
}

// sticksOut reports whether every edge at vertex v does.
func (t *Topology) sticksOut(v int) bool {
	if v < 0 {
		return false
	}
	for _, e := range t.Vertices[v].Edges {
		if in, err := t.edgeGoesIn(e); err != nil || in {
			return false
		}
	}
	return true
}
