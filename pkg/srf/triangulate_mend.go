package srf

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
)

// mendCrossings meshes again by the ear clipper each face the
// constrained Delaunay mesher meshed that crosses the shell's mesh
// (mendDelaunayCrossings); then, by the constrained Delaunay mesher, each
// surface whose ear-clipped mesh strays from it (strays[i], its mesh
// ms[i]) or holds a sliver (earMeshSlivers) and is unsound in the
// shell's, an edge of its triangles crossing the shell's mesh or having
// no mate there, or an edge of another surface's crossing its triangles,
// and each whose triangles lie on another's (stackedFaces). The ear clipper fans long chords across a patch ruled
// one way or a trimmed corner, which pass a trim point on the wrong side
// and cross the face beyond (roadmap K4); on a plane it clips slivers
// along a straight trim, whose planes, turned anyhow, the face's own
// edges cross, and on a curved face fans slivers from a far grid point
// to a trim along a row of the grid; and where a trim runs up a
// meridian into a pole, or two faces fan from a corner along the curve
// they share, it joins the curve's points to the pole or corner on both
// faces, so slivers of both lie on each other, too thin to count as
// folded (K5). A surface whose edge runs along another's open edge,
// past its ends without stopping (runsAlongOpen), is taken too, flagged
// or not: where a trim lies within a sliver of the line joining two
// points of the surface's outline, the clipper joins them with one long
// edge and fans a strip over the face beyond. The CDT is sound there, at
// more triangles, so it takes only those surfaces, and a sound mesh is
// left as it is.
//
// surfs are the surfaces ms are the meshes of, one each: the shell's,
// or those of one of its parts (TriangulateBySurface). It tells what
// mendDelaunayCrossings does, and asked is that one's.
func (s *SShell) mendCrossings(ms []SMesh, strays []bool, surfs []*SSurface, asked bool) (off bool) {
	s, surfs, off = s.mendDelaunayCrossings(ms, strays, surfs, asked)
	s.paced()
	stacked := stackedFaces(ms)
	s.paced()
	some := false
	for i := range ms {
		some = some || strays[i] || stacked[i]
	}
	if !some {
		return off
	}
	mc := newMeshCheck(ms, s)
	// open is, once asked, the shell's edges with no mate: a T-junction
	// leaves them where a face's edge runs along another's trim points
	// without stopping at them.
	var open [][2]geom.Vector
	openDone := false
	openEdges := func() [][2]geom.Vector {
		if !openDone {
			openDone = true
			open = unmatedEdges(&mc.all, mc.kd, &mc.cnt)
		}
		return open
	}
	for i := range ms {
		s.paced()
		bad := stacked[i] || strays[i] && (mc.unsound(&ms[i]) || mc.pierced(ms, i))
		// A face whose edge runs along another's open edge is the one to
		// mesh again, flagged or not: the long edge's own triangles are
		// whole, and only the face beyond, left open, was flagged.
		if !bad && !runsAlongOpen(&ms[i], openEdges(), surfs[i].Tol.ChordTolMm()) {
			continue
		}
		var m SMesh
		surfs[i].triangulate(s, &m, meshCDT)
		ms[i] = m
	}
	return off
}

// mendDelaunayCrossings mends the faces the constrained Delaunay mesher
// meshed whose mesh crosses the shell's, or is crossed by it. Two faces
// that come within the chord tolerance of each other, as the sides of a
// triangle lofted a third of a turn round near its corners, have meshes
// each within it of its own surface that may cross there.
//
// The ear clipper is asked first (mendByEars): its rows, one per point of
// the trims, often keep clear of each other, at no more triangles than
// there were. Where they cross still, or left their surfaces, the
// Delaunay meshes are refined instead (nearMesh.refine), then by the gap
// between the faces at each point (nearMesh.grade), and a solid that can't
// be mended so either keeps meshes that cross, for a check or an export
// to find, not ones that left their surfaces far. One that is kept and
// lies off its surface says so (SMesh.Stray). The
// refined meshes have more points on the curves between them than the
// shell: of and on are the shell and the surfaces they are the meshes of,
// to mesh more of them by, and are s and surfs where nothing was refined.
//
// asked is for a Boolean asking whether its solid is sound at the
// tolerance it was made at (meshUnsound): then nothing is refined, and
// off tells whether a mesh left its surface (partsBy).
func (s *SShell) mendDelaunayCrossings(ms []SMesh, strays []bool, surfs []*SSurface, asked bool) (of *SShell, on []*SSurface, off bool) {
	drawn := slices.Clone(ms)
	byEars, off := s.mendByEars(ms, surfs)
	if asked || len(byEars) == 0 {
		return s, surfs, off
	}
	far := 0.0
	for _, i := range byEars {
		s.paced()
		// A mesh taken back below, or meshed again, takes this with it.
		ms[i].Stray = surfs[i].earMeshLeaves(&drawn[i], &ms[i])
		if off := ms[i].Stray; off.Far > 0 {
			far = max(far, off.Far/off.Tol)
		}
	}
	if far == 0 && len((&nearMesh{of: s, ms: ms}).crossings()) == 0 {
		return s, surfs, false
	}
	n := newNearMesh(s, drawn, strays, surfs)
	switch {
	case n.refine():
		copy(ms, n.ms)
		copy(strays, n.strays)
		return n.of, n.surfs, false
	case !n.crossed:
		return s, surfs, false
	}
	cut := n.cut
	n = newNearMesh(s, drawn, strays, surfs)
	switch {
	case !cut && n.grade():
		copy(ms, n.ms)
		copy(strays, n.strays)
		return n.of, n.surfs, false
	case far > earMeshStrayTol:
		copy(ms, drawn)
	}
	return s, surfs, false
}

// mendByEars meshes again by the ear clipper each face the constrained
// Delaunay mesher meshed whose mesh crosses the shell's (ms), is crossed
// by it or is open; a face meshed again is checked again against the
// faces beside it, and they against it, for a few rounds. It lists those
// faces.
//
// It tells whether one of those meshes left its surface (partsBy): on a
// cone whose rims have points in other places the ear clipper fans
// chords across the whole patch, which close and cross nothing, and the
// solid lost a tenth of the cone. A mesh so made says nothing of whether
// the solid is sound (meshUnsound).
func (s *SShell) mendByEars(ms []SMesh, surfs []*SSurface) (byEars []int, off bool) {
	byCDT := make([]bool, len(ms))
	some := false
	for i := range ms {
		byCDT[i] = surfs[i].byCDT()
		some = some || byCDT[i]
	}
	if !some || len(ms) < 2 {
		return nil, false
	}
	for range 3 {
		mc := newMeshCheck(ms, s)
		var bad []int
		for i := range ms {
			s.paced()
			if byCDT[i] && mc.unsound(&ms[i]) {
				bad = append(bad, i)
			}
		}
		if len(bad) == 0 {
			break
		}
		for _, i := range bad {
			var m SMesh
			surfs[i].triangulate(s, &m, meshEar)
			off = off || partsBy(&ms[i], &m) > earMeshStrayTol*surfs[i].Tol.ChordTolMm()
			ms[i] = m
			byCDT[i] = false
		}
		byEars = append(byEars, bad...)
	}
	return byEars, off
}

// earMeshLeaves is how far ear, the ear clipper's mesh of s, leaves the
// surface where drawn, the Delaunay one, keeps to it: nothing where it is
// nowhere twice as far from it as that and as the tolerance.
func (s *SSurface) earMeshLeaves(drawn, ear *SMesh) MeshStray {
	f := s.apart()
	tol := s.Tol.ChordTolMm()
	far, at := f.meshStray(ear)
	if far <= 2*tol {
		return MeshStray{}
	}
	if by, _ := f.meshStray(drawn); far <= 2*by {
		return MeshStray{}
	}
	return MeshStray{Far: far, Tol: tol, At: at}
}

// meshStray is how far the middles of m's triangles and of their sides
// lie from s at most, m being a mesh of it, and the one that does.
func (s *SSurface) meshStray(m *SMesh) (far float64, at geom.Vector) {
	for i := range m.Triangles {
		t := &m.Triangles[i]
		for _, p := range [...]geom.Vector{
			t.A.Plus(t.B).Plus(t.C).ScaledBy(1.0 / 3),
			t.A.Plus(t.B).ScaledBy(0.5), t.B.Plus(t.C).ScaledBy(0.5), t.C.Plus(t.A).ScaledBy(0.5),
		} {
			var u, v float64
			s.ClosestPointToUV(p, &u, &v, false)
			if d := s.PointAt(u, v).Minus(p).Magnitude(); d > far {
				far, at = d, p
			}
		}
	}
	return far, at
}

// partsBy is how far two meshes of one face part on the average: the
// volume between them, which their shared outline closes, over the area.
func partsBy(m, n *SMesh) float64 {
	area := 0.0
	for i := range m.Triangles {
		area += m.Triangles[i].Area()
	}
	if area == 0 {
		return 0
	}
	return math.Abs(m.CalculateVolume()-n.CalculateVolume()) / area
}

// meshCheck is a shell's meshes joined and their k-d tree, to tell
// whether one face's mesh crosses the rest.
type meshCheck struct {
	all SMesh
	kd  *SKdNode
	// cnt tags the triangles seen, as FindEdgeOn wants.
	cnt int
	// of, when not nil, is the shell whose meshes they are, paced every
	// meshCheckPaceEvery triangles checked (SShell.PaceBy, StopBy): one
	// face may hold most of a shell's triangles.
	of *SShell
}

// meshCheckPaceEvery is how many triangles a meshCheck checks between
// paces.
const meshCheckPaceEvery = 1024

// newMeshCheck joins ms, the meshes of shell of, which is paced now and
// then (nil for never).
func newMeshCheck(ms []SMesh, of *SShell) *meshCheck {
	mc := &meshCheck{of: of}
	for i := range ms {
		mc.all.Triangles = append(mc.all.Triangles, ms[i].Triangles...)
	}
	var pace func()
	if of != nil {
		pace = of.pace
	}
	mc.kd = SKdNodeFromPaced(&mc.all, pace)
	return mc
}

// unsound reports whether an edge of m's triangles crosses the joined
// mesh, or has no mate in it.
func (mc *meshCheck) unsound(m *SMesh) bool {
	for i := range m.Triangles {
		if i%meshCheckPaceEvery == meshCheckPaceEvery-1 {
			mc.of.Paced()
		}
		tr := &m.Triangles[i]
		for j := range 3 {
			a, b := tr.vertex(j), tr.vertex((j+1)%3)
			mc.cnt++
			var info EdgeOnInfo
			mc.kd.FindEdgeOn(a, b, mc.cnt, true, &info)
			if info.IntersectsMesh {
				return true
			}
			if info.Count != 1 {
				// Coincident edges run both ways in equal numbers.
				mc.cnt++
				var par EdgeOnInfo
				mc.kd.FindEdgeOn(b, a, mc.cnt, true, &par)
				if info.Count != par.Count {
					return true
				}
			}
		}
	}
	return false
}

// pierced tells whether an edge of another surface's mesh passes
// through a triangle of ms[i]: a sliver the ear clipper fans across a
// cone from its base to a point on its top trim cuts through the solid,
// and its own edges, each ending on a face it meets, cross nothing; the
// flat face beyond, its fan reaching that point, does.
//
// A triangle of another surface wholly outside ms[i]'s box is passed
// over: a crossing counts only within LengthEps of a triangle
// (edgeCrossesWithin), so its edges can cross nothing there. A face's
// mesh is small beside the shell's, and without the box each face
// checked walked every other face's edges through its tree, the most
// of a filleted and wrapped pen cap's regeneration and export.
func (mc *meshCheck) pierced(ms []SMesh, i int) bool {
	if ms[i].IsEmpty() {
		return false
	}
	own := SMesh{Triangles: slices.Clone(ms[i].Triangles)}
	ki := SKdNodeFrom(&own)
	hi, lo := own.Bounding()
	slack := geom.Vector{X: piercedBoxSlack, Y: piercedBoxSlack, Z: piercedBoxSlack}
	hi, lo = hi.Plus(slack), lo.Minus(slack)
	for j := range ms {
		if j == i {
			continue
		}
		for k := range ms[j].Triangles {
			tr := &ms[j].Triangles[k]
			if tr.outsideBox(hi, lo) {
				continue
			}
			for e := range 3 {
				mc.cnt++
				var info EdgeOnInfo
				ki.FindEdgeOn(tr.vertex(e), tr.vertex((e+1)%3), mc.cnt, true, &info)
				if info.IntersectsMesh {
					return true
				}
			}
		}
	}
	return false
}

// piercedBoxSlack is how far past a face's box pierced still checks
// another face's triangles: past the LengthEps edgeCrossesWithin allows,
// with room for the rounding of the crossing point.
const piercedBoxSlack = 10 * lengthEps

// outsideBox tells whether tr lies wholly outside the box from lo to hi
// on some axis.
func (tr *STriangle) outsideBox(hi, lo geom.Vector) bool {
	for a := range 3 {
		ea, eb, ec := tr.A.Element(a), tr.B.Element(a), tr.C.Element(a)
		if max(ea, eb, ec) < lo.Element(a) || min(ea, eb, ec) > hi.Element(a) {
			return true
		}
	}
	return false
}

// stackedFaces tells which meshes have a triangle on the same three
// points as another of the shell's, either way round: two faces' meshes
// lying on each other there, which close and mate edge for edge, but
// fill no volume. A sound mesh has none; where solids meet along an edge
// (a knife edge), faces share the edge, not a triangle, and are left
// alone. Points that are one differ in their last digits, so they are
// compared on a grid of lengthEps; a pair split by the grid is missed,
// which costs only a face not mended.
func stackedFaces(ms []SMesh) []bool {
	type point [3]int64
	snap := func(p geom.Vector) point {
		return point{int64(math.Round(p.X / lengthEps)), int64(math.Round(p.Y / lengthEps)), int64(math.Round(p.Z / lengthEps))}
	}
	first := map[[3]point]int{}
	out := make([]bool, len(ms))
	for i := range ms {
		for j := range ms[i].Triangles {
			tr := &ms[i].Triangles[j]
			key := [3]point{snap(tr.A), snap(tr.B), snap(tr.C)}
			slices.SortFunc(key[:], func(p, q point) int { return slices.Compare(p[:], q[:]) })
			if f, ok := first[key]; ok {
				out[i], out[f] = true, true
			} else {
				first[key] = i
			}
		}
	}
	return out
}

// unmatedEdges are the edges of m (its k-d tree kd) that have no mate:
// as many edges run b -> a there as a -> b on coincident ones. cnt tags
// triangles seen, as FindEdgeOn wants.
func unmatedEdges(m *SMesh, kd *SKdNode, cnt *int) [][2]geom.Vector {
	var out [][2]geom.Vector
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		for j := range 3 {
			a, b := tr.vertex(j), tr.vertex((j+1)%3)
			*cnt++
			var info EdgeOnInfo
			kd.FindEdgeOn(a, b, *cnt, false, &info)
			if info.Count == 1 {
				continue
			}
			*cnt++
			var par EdgeOnInfo
			kd.FindEdgeOn(b, a, *cnt, false, &par)
			if info.Count != par.Count {
				out = append(out, [2]geom.Vector{a, b})
			}
		}
	}
	return out
}

// runsAlongOpen tells whether an edge of m runs past an end of an open
// edge of the shell's mesh (open), within tol of it but not ending
// there: a T-junction. A chamfer's foot along a rod, its trim within a
// sliver of the line joining two points of the rod's end rings, leaves
// the ear clipper's long edge between those points running along the
// foot's points without stopping at them, and its strip of triangles
// over the chamfer's; every edge of the rod's mesh has its mate, so
// only the foot's edges, left open, show it.
func runsAlongOpen(m *SMesh, open [][2]geom.Vector, tol float64) bool {
	if len(open) == 0 {
		return false
	}
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		for j := range 3 {
			a, b := tr.vertex(j), tr.vertex((j+1)%3)
			for _, e := range open {
				for _, p := range e {
					if p.Minus(a).Magnitude() > lengthEps && p.Minus(b).Magnitude() > lengthEps &&
						distanceToSegment(p, a, b) < tol {
						return true
					}
				}
			}
		}
	}
	return false
}
