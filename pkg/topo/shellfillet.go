package topo

import (
	"errors"
	"fmt"
	"maps"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A shell of a solid whose last features are fillets, or chamfers
// (shellchamfer.go), or both. Offsetting its
// faces one by one would need the corners' patches offset and trimmed
// against each other again; instead the inside is made as the solid was:
// the inside of the solid before its fillets, which a shell can make,
// with the same edges rounded. A ball of radius r rolling along an edge
// that sticks out touches the walls moved in by the thickness t with
// radius r-t, about the same axis; along an edge that goes in, with
// r+t. Where r is no more than t the inside's edge stays sharp.
//
// A face taken away whose own edges are rounded keeps the fillets as its
// rim. With radii no more than the thickness the inside runs straight out
// through it. With larger ones the wall curls in over the inside: that is
// made with the face kept, and opened from the face's outline, square to
// it, as far as the wall's thickness.
//
// Where fillets of unlike radii meet, the corner may be a patch
// (fillet_setback.go) that the inside's is no offset of. The result is
// measured (measureWalls): a wall thinner than asked refuses the shell.

// ShellBase is how the solid before the fillets and chamfers was made, where a shell
// can hollow it by that, as ShellRevolved, ShellDrafted and ShellJoined
// are told; all nil for a solid of flat faces or a prism.
type ShellBase struct {
	Rev   *Revolution
	Draft *DraftedSolid
	Parts []ShellPart
}

// FilletStep is one fillet a solid was given, or with Flat one chamfer:
// the solid before it, the edges rounded or cut, and the radius or
// distance of those with none of their own.
type FilletStep struct {
	Before *srf.SShell
	Picks  []FilletPick
	R      float64
	Flat   bool
}

// errThinCorner refuses a shell whose wall would be thinner than asked
// at a fillet.
const errThinCorner = "the wall would be thinner than %g here, where fillets of different radii meet: " +
	"give the edges one radius, or the edge between the others the largest"

// errThinChamfer refuses a shell whose wall would be thinner than asked
// at a chamfer.
const errThinChamfer = "the wall would be thinner than %g at the chamfer here: " +
	"give the edges that meet here one distance, or make the shell first, then the chamfer"

// errThickChamfer refuses a shell whose wall would be more than twice as
// thick as asked at a corner where chamfers meet, or they and fillets; a
// smaller excess is told in the shell's note.
const errThickChamfer = "the wall would be %.3g thicker than the %g asked at a corner where chamfers meet: " +
	"give the edges that meet there one distance, or make the shell first, then the chamfer"

// workOrigins is the first origin of what a shell of a filleted solid is
// made of, until its faces are named (nameCavity).
const workOrigins = 1 << 30

// ShellFilleted hollows sh, which is what the fillets and chamfers steps made of the
// solid before the first, made as base says, to walls thick, taking away
// the faces with identities open. The faces of the cavity get origins
// from origin up. note, when not empty, says how the shell differs from
// the walls asked for.
func ShellFilleted(sh *srf.SShell, base ShellBase, steps []FilletStep, open []srf.FaceID, thick float64, origin uint32) (out *srf.SShell, note string, err error) {
	if thick <= 0 || math.IsNaN(thick) || math.IsInf(thick, 0) {
		return nil, "", fmt.Errorf("a shell's thickness must be more than zero, not %g", thick)
	}
	if len(steps) == 0 {
		return nil, "", errors.New("the solid has no fillets or chamfers")
	}
	fs, err := newFilletedShell(sh, steps, open, thick)
	if err != nil {
		return nil, "", err
	}
	// The ways a shell makes the base's inside, the first that leads to a
	// shell taken; the error of the last that says more than that the
	// base is not of its kind.
	for _, way := range base.insides(fs.baseTopo, steps[0].Before, thick) {
		fs.insideOf = way
		var werr error
		if out, note, werr = fs.make(origin); werr == nil {
			return out, note, nil
		}
		if !errors.Is(werr, ErrNotRevolution) && !errors.Is(werr, ErrNotDrafted) {
			err = werr
		}
	}
	return nil, "", err
}

// insideWay makes the inside of a solid, open at faces of its topology.
type insideWay func(opened map[int]bool) (*srf.SShell, error)

// insides are the ways to make the inside of the solid sh, of topology
// t, in the order the shell of it alone tries them.
func (b ShellBase) insides(t *Topology, sh *srf.SShell, thick float64) []insideWay {
	ways := []insideWay{func(opened map[int]bool) (*srf.SShell, error) {
		mode := make([]faceMode, len(t.Faces))
		for f := range opened {
			mode[f] = openFace
		}
		inner, ok, err := prismInside(t, sh, mode, thick, workOrigins)
		if !ok {
			return flatInside(t, sh, mode, thick, workOrigins)
		}
		return inner, err
	}}
	if b.Rev != nil {
		ways = append(ways, func(opened map[int]bool) (*srf.SShell, error) {
			return revolvedInsideOf(t, sh, *b.Rev, opened, thick)
		})
	}
	if b.Draft != nil {
		ways = append(ways, func(opened map[int]bool) (*srf.SShell, error) {
			inner, _, err := draftedInsideOf(t, *b.Draft, func(f int) faceMode {
				if opened[f] {
					return openFace
				}
				return keptFace
			}, thick, sh.Tol)
			return inner, err
		})
	}
	if len(b.Parts) > 1 {
		// The second way makes the inside the first checked, again
		// another way: the check, which builds the parts' insides, is
		// the first's where the faces opened are the same, as they are
		// in a ShellFilleted.
		var checked struct {
			opened map[int]bool
			err    error
		}
		check := func(opened map[int]bool) (*srf.SShell, error) {
			inner, _, err := checkedJoinedInside(t, sh, b.Parts, opened, thick)
			checked.opened, checked.err = maps.Clone(opened), err
			return inner, err
		}
		ways = append(ways, check, func(opened map[int]bool) (*srf.SShell, error) {
			if checked.opened == nil || !maps.Equal(checked.opened, opened) {
				_, _ = check(opened)
			}
			if checked.err != nil {
				return nil, checked.err
			}
			inner, _, err := joinedInside(t, sh, b.Parts, opened, buriedFace, thick, true)
			return inner, err
		})
	}
	return ways
}

// filletedShell is what ShellFilleted works with.
type filletedShell struct {
	sh       *srf.SShell
	steps    []FilletStep
	thick    float64
	baseTopo *Topology
	insideOf insideWay
	// open are the faces taken away, by identity, and opened those faces
	// of the base.
	open   map[srf.FaceID]bool
	opened map[int]bool
	// curls are the faces taken away some of whose edges are rounded more
	// than the thickness; partly those with other edges too.
	curls, partly map[srf.FaceID]bool
	// marks are the edges the chamfers cut, and flat the faces they made.
	marks []chamferMark
	flat  map[srf.FaceID]bool
}

func newFilletedShell(sh *srf.SShell, steps []FilletStep, open []srf.FaceID, thick float64) (*filletedShell, error) {
	fs := &filletedShell{sh: sh, steps: steps, thick: thick, open: map[srf.FaceID]bool{},
		curls: map[srf.FaceID]bool{}, partly: map[srf.FaceID]bool{}, flat: map[srf.FaceID]bool{}}
	bt, err := Build(steps[0].Before)
	if err != nil {
		return nil, err
	}
	var faces []int
	for _, id := range open {
		on := bt.FacesWithID(id)
		if len(on) == 0 {
			return nil, errors.New("a face taken away is one a fillet made, or a chamfer: take away a face beside it")
		}
		fs.open[id] = true
		faces = append(faces, on...)
	}
	if fs.baseTopo, fs.opened, err = shellFaces(steps[0].Before, faces); err != nil {
		return nil, err
	}
	// The rims: how the edges of the faces taken away are rounded.
	for k, st := range steps {
		if st.Flat {
			if err := fs.readChamfer(k); err != nil {
				return nil, err
			}
			continue
		}
		if err := fs.readFillet(k); err != nil {
			return nil, err
		}
	}
	if len(fs.curls) == 0 {
		return fs, nil
	}
	bases := map[srf.FaceID]bool{}
	for _, f := range fs.baseTopo.Faces {
		bases[f.ID] = true
	}
	t, err := Build(sh)
	if err != nil {
		return nil, err
	}
	for e := range t.Edges {
		ef := t.EdgeFaces(e)
		if ef[0] < 0 || ef[1] < 0 {
			continue
		}
		a, b := t.Faces[ef[0]].ID, t.Faces[ef[1]].ID
		if bases[a] && bases[b] {
			fs.partly[a], fs.partly[b] = true, true
		}
	}
	return fs, nil
}

// readFillet takes note of how the fillet step k rounded the edges of
// the faces taken away: those it was given and those it went on into.
func (fs *filletedShell) readFillet(k int) error {
	t, after, err := stepTopologies(fs.sh, fs.steps, k)
	if err != nil {
		return err
	}
	rounded, err := t.roundedEdges(fs.steps[k], after)
	if err != nil {
		return err
	}
	for _, re := range rounded {
		for _, f := range t.EdgeFaces(re.e) {
			id := t.Faces[f].ID
			if !fs.open[id] {
				continue
			}
			if re.r <= fs.thick {
				fs.partly[id] = true
				continue
			}
			if _, flat := t.planarNormal(f); !flat {
				return shellErr(midpoint(t.Edges[re.e].Points), "a curved face is taken away whose edge is rounded by more than the thickness; "+
					"a shell opens flat faces with such edges only")
			}
			fs.curls[id] = true
		}
	}
	return nil
}

// roundedEdge is an edge a fillet rounded, and its radius.
type roundedEdge struct {
	e int
	r float64
}

// roundedEdges are the edges the fillet st rounded, after being the
// solid it made: those picked, and those they go on into smoothly, which
// a fillet follows as a chamfer does (chamferedEdges), at the radius of
// the edge they go on from.
func (t *Topology) roundedEdges(st FilletStep, after *Topology) ([]roundedEdge, error) {
	var out []roundedEdge
	seen := map[int]bool{}
	for _, p := range st.Picks {
		e, err := t.PickEdge(p)
		if err != nil {
			return nil, err
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, roundedEdge{e, p.radius(st.R)})
		}
	}
	for i := 0; i < len(out); i++ { //nolint:intrange // out grows while it is walked
		re := out[i]
		for _, v := range t.Edges[re.e].V {
			for _, x := range t.Vertices[v].Edges {
				xf := t.EdgeFaces(x)
				if seen[x] || xf[0] < 0 || xf[1] < 0 || !t.runsOn(re.e, x, v) || after.hasEdge(t.Edges[x].Points) {
					continue
				}
				seen[x] = true
				out = append(out, roundedEdge{x, re.r})
			}
		}
	}
	return out, nil
}

// readChamfer takes note of what the chamfer step k cut and made.
func (fs *filletedShell) readChamfer(k int) error {
	t, after, err := stepTopologies(fs.sh, fs.steps, k)
	if err != nil {
		return err
	}
	cut, err := t.chamferedEdges(fs.steps[k], after)
	if err != nil {
		return err
	}
	had := map[srf.FaceID]bool{}
	for f := range t.Faces {
		had[t.Faces[f].ID] = true
	}
	for f := range after.Faces {
		if id := after.Faces[f].ID; !had[id] {
			fs.flat[id] = true
		}
	}
	return fs.chamferRims(t, cut)
}

// radius is the pick's own radius, or r.
func (p FilletPick) radius(r float64) float64 {
	if p.R != 0 {
		return p.R
	}
	return r
}

// make makes the shell by fs.insideOf.
func (fs *filletedShell) make(origin uint32) (*srf.SShell, string, error) {
	cavity, err := fs.cavity(fs.curls)
	if err != nil {
		return nil, "", err
	}
	thicker, err := fs.measureWalls(cavity, fs.curls, false)
	if err != nil {
		return nil, "", err
	}
	if len(fs.flat) > 0 && thicker > fs.thick {
		return nil, "", fmt.Errorf(errThickChamfer, thicker, fs.thick)
	}
	cut := []*srf.SShell{cavity}
	if len(fs.curls) > 0 {
		openings, err := fs.openings()
		if err != nil {
			return nil, "", err
		}
		cut = append(cut, openings...)
	}
	next := origin
	for _, c := range cut {
		next = nameCavity(c, next)
	}
	out, err := fs.take(cut)
	if err != nil {
		return nil, "", err
	}
	note := ""
	switch {
	case thicker > 0.05*fs.thick && len(fs.flat) > 0:
		note = fmt.Sprintf("the wall is up to %.3g thicker in places, at the chamfers or where they and the fillets meet", thicker)
	case thicker > 0.05*fs.thick:
		note = fmt.Sprintf("the wall is up to %.3g thicker at a corner where fillets of different radii meet", thicker)
	}
	return out, note, nil
}

// take is the solid less the shells cut, one after another, or, where
// that fails, less all of them joined.
func (fs *filletedShell) take(cut []*srf.SShell) (*srf.SShell, error) {
	less := func(a, b *srf.SShell) *srf.SShell {
		d := &srf.SShell{Tol: fs.sh.Tol}
		d.MakeFromDifferenceOf(a, b)
		return d
	}
	// A solid flawed before the shell keeps its flaw.
	good := func(s *srf.SShell) bool {
		return !s.BooleanFailed && (!unsound(s) || unsound(fs.sh))
	}
	out := fs.sh
	for _, c := range cut {
		if out = less(out, c); out.BooleanFailed {
			break
		}
	}
	if good(out) {
		return out, nil
	}
	if len(cut) > 1 {
		all := cut[0]
		for _, c := range cut[1:] {
			u := &srf.SShell{Tol: fs.sh.Tol}
			u.MakeFromUnionOf(all, c)
			if u.BooleanFailed {
				return nil, errInsideLeftOpen
			}
			all = u
		}
		if out = less(fs.sh, all); good(out) {
			return out, nil
		}
	}
	return nil, errInsideLeftOpen
}

// nameCavity gives the faces of a cavity origins from first up, patches
// of one origin one, and is the first origin left.
func nameCavity(sh *srf.SShell, first uint32) uint32 {
	as := map[uint32]uint32{}
	for i := range sh.Surface {
		s := &sh.Surface[i]
		n, ok := as[s.Origin]
		if !ok {
			n = first
			as[s.Origin] = n
			first++
		}
		s.Origin, s.Face = n, 0
	}
	return first
}

// cavity is the solid's inside, rounded, the faces taken away walls where
// kept has them.
func (fs *filletedShell) cavity(kept map[srf.FaceID]bool) (*srf.SShell, error) {
	opened := map[int]bool{}
	for f := range fs.opened {
		if !kept[fs.baseTopo.Faces[f].ID] {
			opened[f] = true
		}
	}
	inner, err := fs.insideOf(opened)
	if err != nil {
		return nil, err
	}
	inner.PaceBy(fs.sh.Pace())
	for i := range inner.Surface {
		inner.Surface[i].Origin, inner.Surface[i].Face = workOrigins+uint32(i), 0
		inner.Surface[i].Color = fs.sh.Surface[0].Color
	}
	opens := func(id srf.FaceID) bool { return fs.open[id] && !kept[id] }
	for k, st := range fs.steps {
		last := workOrigins + uint32(k+2)<<16 - 1
		if st.Flat {
			if out, ok := fs.cutCorners(k, inner, opens, last); ok {
				inner = out
				continue
			}
		}
		picks, err := fs.stepPicks(k, inner, opens)
		if err != nil {
			return nil, err
		}
		if len(picks) == 0 {
			continue
		}
		if inner, err = fs.cut(inner, picks, workOrigins+uint32(k+1)<<16, st.Flat); err != nil {
			if fe, ok := errors.AsType[*FilletError](err); ok {
				made := "rounded"
				if st.Flat {
					made = "chamfered"
				}
				return nil, shellErr(fe.At, "the inside's edges can't be %s as the solid's are: %s", made, fe.Msg)
			}
			return nil, err
		}
		if st.Flat {
			if inner, err = fs.trimCorners(k, inner, last); err != nil {
				return nil, err
			}
		}
	}
	return inner, nil
}

// cut is inner with picks rounded, or with flat chamfered, the faces put
// in with origins from origin.
func (fs *filletedShell) cut(inner *srf.SShell, picks []FilletPick, origin uint32, flat bool) (*srf.SShell, error) {
	again := inner.Clone()
	err := FilletPicks(inner, picks, picks[0].R, origin, flat)
	if err == nil || !flat || len(picks) > 1 {
		return inner, err
	}
	// A chamfer along part of a circle, as of a revolve of less than a
	// turn, ends inside on a face at a slant to it: the rolling ball's end
	// follows that.
	if filletOnCurvedEnd(&again, picks[0], picks[0].R, origin, true) != nil || unsound(&again) {
		return nil, err
	}
	return &again, nil
}

// stepPicks are the edges of inner that step k's go to.
func (fs *filletedShell) stepPicks(k int, inner *srf.SShell, opens func(srf.FaceID) bool) ([]FilletPick, error) {
	if fs.steps[k].Flat {
		return fs.insideChamfers(k, inner, opens)
	}
	return fs.insidePicks(fs.steps[k], inner, opens)
}

// insidePicks are the edges of inner that the fillet st's go to, with
// their radii: not those that stay sharp, nor the rims of the faces
// opens reports.
func (fs *filletedShell) insidePicks(st FilletStep, inner *srf.SShell, opens func(srf.FaceID) bool) ([]FilletPick, error) {
	t, err := Build(st.Before)
	if err != nil {
		return nil, err
	}
	it, err := Build(inner)
	if err != nil {
		return nil, err
	}
	var picks []FilletPick
	for _, p := range st.Picks {
		e, err := t.PickEdge(p)
		if err != nil {
			return nil, err
		}
		ef := t.EdgeFaces(e)
		if ef[0] < 0 || ef[1] < 0 || opens(t.Faces[ef[0]].ID) || opens(t.Faces[ef[1]].ID) {
			continue
		}
		r := p.radius(st.R)
		concave, err := t.edgeGoesIn(e)
		if err != nil {
			return nil, err
		}
		if concave {
			r += fs.thick
		} else if r -= fs.thick; r <= max(geom.LengthEps, fs.sh.Tol.ChordTolMm()) {
			// A radius the mesh can't tell from none: the wall left sharp
			// is at most 0.41 of it thicker there at a square edge.
			continue
		}
		ie, q, ok := t.movedEdge(e, it, [2]float64{fs.thick, fs.thick})
		if !ok {
			return nil, shellErr(midpoint(t.Edges[e].Points), "a thickness of %g leaves the inside no edge where the solid's is rounded", fs.thick)
		}
		ed := &it.Edges[ie]
		np := FilletPick{A: it.Vertices[ed.V[0]].P, B: it.Vertices[ed.V[1]].P, R: r}
		if !it.Straight(ie) {
			np = FilletPick{At: q, Arc: true, R: r}
		}
		picks = append(picks, np)
	}
	return picks, nil
}

// movedEdge is the edge of it, the topology of an inside, that edge e
// goes to when its faces move in by move, and a point of it: where a
// point of e goes is the point that far under both faces.
func (t *Topology) movedEdge(e int, it *Topology, move [2]float64) (int, geom.Vector, bool) {
	pts := t.Edges[e].Points
	ef := t.EdgeFaces(e)
	s := [2]*srf.SSurface{t.Surface(ef[0]), t.Surface(ef[1])}
	for _, part := range []float64{0.5, 0.35, 0.65, 0.2, 0.8, 0.08, 0.92} {
		q, ok := underBoth(s, pointAlongPolyline(pts, part), move)
		if !ok {
			continue
		}
		if ie := it.edgeAtPoint(q); ie >= 0 && !it.Edges[ie].Seam {
			return ie, q, true
		}
		// A curve's chord strays from it by the tolerance.
		if ie := it.curvedEdgeAt(q); ie >= 0 && !it.Straight(ie) && !it.Edges[ie].Seam {
			return ie, q, true
		}
	}
	return -1, geom.Vector{}, false
}

// underBoth is the point near p that lies move under the surfaces s, each
// by its own; false where they don't cross.
func underBoth(s [2]*srf.SSurface, p geom.Vector, move [2]float64) (geom.Vector, bool) {
	q := p
	for range 20 {
		var n [2]geom.Vector
		var d [2]float64
		for i := range s {
			var u, v float64
			s[i].ClosestPointToUV(q, &u, &v, true)
			n[i] = s[i].NormalAt(u, v).WithMagnitude(1)
			d[i] = -move[i] - q.Minus(s[i].PointAt(u, v)).Dot(n[i])
		}
		c := n[0].Dot(n[1])
		den := 1 - c*c
		if den < 1e-12 {
			return q, false
		}
		step := n[0].ScaledBy((d[0] - c*d[1]) / den).Plus(n[1].ScaledBy((d[1] - c*d[0]) / den))
		q = q.Plus(step)
		if step.Magnitude() < 1e-10 {
			break
		}
	}
	return q, true
}

// pointAlongPolyline is the point part of the way along pts.
func pointAlongPolyline(pts []geom.Vector, part float64) geom.Vector {
	l := 0.0
	for i := 1; i < len(pts); i++ {
		l += pts[i].Minus(pts[i-1]).Magnitude()
	}
	l *= part
	for i := 1; i < len(pts); i++ {
		d := pts[i].Minus(pts[i-1])
		m := d.Magnitude()
		if m >= l && m > 0 {
			return pts[i-1].Plus(d.ScaledBy(l / m))
		}
		l -= m
	}
	return pts[len(pts)-1]
}

// edgeGoesIn reports whether the solid's faces meet at edge e from
// inside: beside the edge, each face lies on the outer side of the other.
func (t *Topology) edgeGoesIn(e int) (bool, error) {
	// Between flat faces, and about one axis, the fillet tells.
	if fe, err := t.filletEdgeOf(e, 1e-3, false); err == nil {
		return fe.concave, nil
	}
	p := pointAlongPolyline(t.Edges[e].Points, 0.5)
	ef := t.EdgeFaces(e)
	var n [2]geom.Vector
	for i, f := range ef {
		s := t.Surface(f)
		var u, v float64
		s.ClosestPointToUV(p, &u, &v, true)
		n[i] = s.NormalAt(u, v).WithMagnitude(1)
	}
	// Across the edge in the first face, towards the second's outside.
	out := n[1].Minus(n[0].ScaledBy(n[0].Dot(n[1])))
	if out.Magnitude() < 1e-6 {
		return false, shellErr(p, "the faces at a rounded edge don't meet at an angle")
	}
	out = out.WithMagnitude(1)
	s := t.Surface(ef[0])
	for _, h := range []float64{1e-2, 1e-3, 1e-1, 1e-4} {
		over := func(sign float64) bool {
			var u, v float64
			s.ClosestPointToUV(p.Plus(out.ScaledBy(sign*h)), &u, &v, true)
			return t.overFace(ef[0], s, u, v)
		}
		if in, conv := over(1), over(-1); in != conv {
			return in, nil
		}
	}
	return false, shellErr(p, "which way a rounded edge bends can't be told")
}

// openings are what opens the faces taken away whose rounded edges curl
// in over the inside: each face's own outline, swept in by the thickness.
// Where some of its edges are not rounded so, the wall under those keeps
// its thickness: only what of it lies in the inside as it would be open.
func (fs *filletedShell) openings() ([]*srf.SShell, error) {
	t, err := Build(fs.sh)
	if err != nil {
		return nil, err
	}
	var straight *srf.SShell
	var out []*srf.SShell
	for f := range t.Faces {
		id := t.Faces[f].ID
		if !fs.curls[id] {
			continue
		}
		plug, err := t.facePrism(f, fs.thick, workOrigins+1<<24+uint32(f)<<8)
		if err != nil {
			return nil, err
		}
		if fs.partly[id] {
			if straight == nil {
				if straight, err = fs.cavity(nil); err != nil {
					return nil, err
				}
				if len(fs.flat) > 0 {
					if _, err := fs.measureWalls(straight, nil, true); err != nil {
						return nil, err
					}
				}
			}
			both := &srf.SShell{Tol: fs.sh.Tol}
			both.MakeFromIntersectionOf(straight, plug)
			if both.BooleanFailed || len(both.Surface) == 0 {
				return nil, shellErr(t.faceAnchor(f), "a face taken away, rounded along some of its edges, can't be opened")
			}
			plug = both
		}
		out = append(out, plug)
	}
	return out, nil
}

// facePrism is flat face f swept into the solid by depth.
func (t *Topology) facePrism(f int, depth float64, origin uint32) (*srf.SShell, error) {
	n, ok := t.planarNormal(f)
	if !ok {
		return nil, shellErr(t.faceAnchor(f), "a face taken away is curved")
	}
	var sbl srf.SBezierList
	for _, l := range t.Faces[f].Loops {
		for _, ce := range t.Loops[l].CoEdges {
			if t.Straight(t.CoEdges[ce].Edge) {
				sbl.Curves = append(sbl.Curves, srf.SBezierFrom2(t.Vertices[t.Start(ce)].P, t.Vertices[t.End(ce)].P))
				continue
			}
			sb, err := t.edgeCurve(ce)
			if err != nil {
				return nil, err
			}
			sbl.Curves = append(sbl.Curves, sb)
		}
	}
	var sets srf.SBezierLoopSetSet
	var poly srf.SPolygon
	closed, coplanar := false, false
	var e srf.SEdge
	var p geom.Vector
	sets.FindOuterFacesFrom(&sbl, &poly, nil, t.shell.Tol, &closed, &e, &coplanar, &p, nil)
	if !closed || !coplanar || len(sets.Sets) == 0 {
		return nil, shellErr(t.faceAnchor(f), "the outline of a face taken away does not close")
	}
	out := &srf.SShell{Tol: t.shell.Tol}
	for i := range sets.Sets {
		out.MakeFromExtrusionOf(&sets.Sets[i], geom.Vector{}, n.ScaledBy(-depth), core.RGBA{})
	}
	for i := range out.Surface {
		out.Surface[i].Origin, out.Surface[i].Color = origin+uint32(i), t.Surface(f).Color
	}
	return out, nil
}

// wallSamples is how many points of each face measureWalls measures at.
const wallSamples = 64

// measureWalls measures the wall between the solid's fillets and a cavity
// made with the faces taken away walls where kept has them: an error
// where it is thinner than asked by more than the meshes can tell, else
// how much thicker it is under the cavity's fillets. The other faces are
// the base's, whose walls its inside keeps. By a face taken away nothing
// is measured at a fillet, which rounds the rim's own end there, nor at a
// chamfer the thickness has eaten. With chamfers the walls at the
// fillets are left out, as those of a cavity run straight out past
// fillets that curl in are.
func (fs *filletedShell) measureWalls(cavity *srf.SShell, kept map[srf.FaceID]bool, chamfers bool) (thicker float64, err error) {
	wm := fs.newWallMeasure(cavity, kept, chamfers)
	if err := wm.outsideWalls(); err != nil {
		return 0, err
	}
	if err := wm.insideWalls(); err != nil {
		return 0, err
	}
	return wm.thicker, nil
}

// wallMeasure is the measuring of a shell's walls (measureWalls): the
// meshes of the solid and of its cavity, surface by surface and whole.
type wallMeasure struct {
	fs       *filletedShell
	chamfers bool
	// oc and ic are copies of the solid and the cavity, outside and
	// inside their meshes by surface, om and im whole.
	oc, ic          srf.SShell
	outside, inside []srf.SMesh
	om, im          srf.SMesh
	// rims are the faces of the base taken away, bases the identities
	// of its faces, and tol how far a wall may be off the thickness.
	rims  []int
	bases map[srf.FaceID]bool
	tol   float64
	// thicker is how much thicker than asked the wall was found.
	thicker float64
}

func (fs *filletedShell) newWallMeasure(cavity *srf.SShell, kept map[srf.FaceID]bool, chamfers bool) *wallMeasure {
	wm := &wallMeasure{fs: fs, chamfers: chamfers, oc: fs.sh.Clone(), ic: cavity.Clone(), bases: map[srf.FaceID]bool{},
		tol: max(3*fs.sh.Tol.ChordTolMm(), 0.02*fs.thick)}
	for f := range fs.baseTopo.Faces {
		id := fs.baseTopo.Faces[f].ID
		wm.bases[id] = true
		if fs.open[id] && !kept[id] {
			wm.rims = append(wm.rims, f)
		}
	}
	wm.outside, wm.inside = wm.oc.TriangulateBySurface(), wm.ic.TriangulateBySurface()
	for i := range wm.outside {
		wm.om.Triangles = append(wm.om.Triangles, wm.outside[i].Triangles...)
	}
	for i := range wm.inside {
		wm.im.Triangles = append(wm.im.Triangles, wm.inside[i].Triangles...)
	}
	return wm
}

// measure calls fn with points of m, the triangles they are the middles
// of and their distances to other; with atRims, those by the faces taken
// away too.
func (wm *wallMeasure) measure(m, other *srf.SMesh, atRims bool, fn func(tr *srf.STriangle, p geom.Vector, d float64) error) error {
	fs := wm.fs
	for j := 0; j < len(m.Triangles); j += 1 + len(m.Triangles)/wallSamples {
		tr := &m.Triangles[j]
		p := tr.A.Plus(tr.B).Plus(tr.C).ScaledBy(1.0 / 3)
		if !atRims && fs.baseTopo.nearFaces(wm.rims, p, fs.thick) {
			continue
		}
		if err := fn(tr, p, other.DistanceFrom(p, 0)); err != nil {
			return err
		}
	}
	return nil
}

// outsideWalls measures the wall from the solid's faces the fillets and
// chamfers made to the cavity.
func (wm *wallMeasure) outsideWalls() error {
	fs, tol := wm.fs, wm.tol
	for i := range wm.outside {
		fs.sh.Paced()
		if wm.bases[faceID(&wm.oc.Surface[i])] {
			continue
		}
		flat := fs.flat[faceID(&wm.oc.Surface[i])]
		if wm.chamfers && !flat {
			continue
		}
		if err := wm.measure(&wm.outside[i], &wm.im, flat, func(tr *srf.STriangle, p geom.Vector, d float64) error {
			if flat {
				atRim := fs.baseTopo.nearFaces(wm.rims, p, fs.thick)
				if atRim && fs.byEatenRim(p) {
					return nil
				}
				// An inside's chamfer is narrower than the solid's at an
				// edge that sticks out, wider at one that goes in: the wall
				// is measured from the narrower, whose points lie square
				// to the other, but for those by a floor.
				if !atRim && d > fs.thick+tol && fs.byConcave(p) {
					if x := squareTo(&wm.im, p, tr.Normal().WithMagnitude(-1)); !math.IsInf(x, 1) {
						wm.thicker = max(wm.thicker, min(x, d)-fs.thick)
					}
				}
			}
			switch {
			case d >= fs.thick-tol:
				return nil
			case flat:
				return shellErr(p, errThinChamfer, fs.thick)
			}
			return shellErr(p, errThinCorner, fs.thick)
		}); err != nil {
			return err
		}
	}
	return nil
}

// insideWalls measures the wall from the cavity's faces the fillets and
// chamfers made again to the solid.
func (wm *wallMeasure) insideWalls() error {
	fs, tol := wm.fs, wm.tol
	for i := range wm.inside {
		fs.sh.Paced()
		if wm.ic.Surface[i].Origin < workOrigins+1<<16 {
			continue
		}
		flat := fs.steps[(wm.ic.Surface[i].Origin-workOrigins)>>16-1].Flat
		if wm.chamfers && !flat {
			continue
		}
		if err := wm.measure(&wm.inside[i], &wm.om, false, func(_ *srf.STriangle, p geom.Vector, d float64) error {
			if flat && d < fs.thick-tol {
				return shellErr(p, errThinChamfer, fs.thick)
			}
			if d > fs.thick+tol && !(flat && fs.byConcave(p)) {
				wm.thicker = max(wm.thicker, d-fs.thick)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// nearFaces reports whether p is nearer than d to the surface of one of
// faces.
func (t *Topology) nearFaces(faces []int, p geom.Vector, d float64) bool {
	for _, f := range faces {
		s := t.Surface(f)
		var u, v float64
		s.ClosestPointToUV(p, &u, &v, false)
		if s.PointAt(u, v).Minus(p).Magnitude() < d-geom.LengthEps {
			return true
		}
	}
	return false
}
