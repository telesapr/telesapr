package sketch

import "github.com/telesapr/telesapr/pkg/srf"

// A part of a STEP file that can't be read exactly goes into the linked
// solid as the triangles of its mesh, each a flat face (Group.LinkFlat).
// Those of a curved part are thin and nearly level with their neighbours,
// thousands of them, and a Boolean that cuts through them can leave gaps
// with nothing failed in it: cut down its axis, the threaded section of a
// pen taken as 5702 triangles came out with 9 naked edges. So the solid
// such a Boolean makes is looked at, and one that does not close counts
// as failed; the group's screen says so, as of any failed Boolean, and
// offers the triangle mesh instead.

// hasFlat reports whether the group is a link, not suppressed, with flat
// triangles in its solid.
func (g *Group) hasFlat() bool {
	return g.Type == GroupLinked && g.LinkFlat > 0 && !g.Suppress && g.SuppressedBy.V == 0
}

// FlatTriangles is how many flat triangles the model's links have put in
// its solid, as LinkFlat counts them, for a model that links this one:
// its Booleans go through them too, and the file keeps the count beside
// the solid it saves.
func (sk *Sketch) FlatTriangles() int {
	n := 0
	for i := range sk.Groups {
		if g := &sk.Groups[i]; g.hasFlat() {
			n += g.LinkFlat
		}
	}
	return n
}

// flatPartsBefore reports whether a link up to group g, not suppressed,
// has flat triangles in its solid.
func (sk *Sketch) flatPartsBefore(g *Group) bool {
	for _, h := range sk.GroupOrder {
		if b := sk.Group(h); b != nil && b.hasFlat() {
			return true
		}
		if h == g.H {
			break
		}
	}
	return false
}

// shellCloses reports whether the mesh of shell sh has no naked edge.
// Parts that stand in each other are no gap.
func shellCloses(sh *srf.SShell) bool {
	var m srf.SMesh
	sh.TriangulateInto(&m)
	var naked srf.SEdgeList
	var leaks bool
	srf.SKdNodeFrom(&m).MakeCertainEdgesInto(&naked, srf.EdgeNakedOrSelfInter, false, nil, &leaks, 0)
	return !leaks
}
