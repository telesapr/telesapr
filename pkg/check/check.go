// Package check judges the solid a group makes by invariants that hold
// for any sound solid, whatever produced it: the mesh is closed and does
// not cross itself, the Boolean that built the shell succeeded, and the
// volume, centre of mass and extent are those expected.
//
// Tests call it on every solid they build, the Analyze menu's Check
// Solid shows it, and scripts get it as GroupAnalysis.Check.
package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/cfmt"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// Report is what Solid finds. Lengths are in millimetres, volume in
// cubic millimetres.
type Report struct {
	// Triangles is the number of triangles in the mesh.
	Triangles int
	// Faces is the number of faces of the shell, each one or more
	// patches joined smoothly (topo.Sheet); zero for a group that makes
	// a mesh and no shell.
	Faces int
	// Patches is the number of surfaces in the shell.
	Patches int
	// NakedEdges is the number of mesh edges with no mate running the
	// other way, so where the mesh is open.
	NakedEdges int
	// SelfIntersecting is the number of mesh edges that pass through a
	// triangle, or lie on a coplanar one.
	SelfIntersecting int
	// BooleanFailed is set when the Boolean that made the shell could
	// not classify every edge.
	BooleanFailed bool
	// Volume is the volume the mesh encloses.
	Volume float64
	// CenterOfMass is the centroid of that volume, zero when the volume
	// is zero.
	CenterOfMass geom.Vector
	// Min and Max are the corners of the mesh's bounding box, both zero
	// for an empty mesh.
	Min, Max geom.Vector
	// TopologyProblems counts what the shell's topology gets wrong
	// (topo.Validate): an edge not shared by exactly two faces running
	// it opposite ways, a loop that doesn't close; and, for a closed
	// mesh, an Euler characteristic that isn't the mesh's. Zero for a
	// group with no shell.
	TopologyProblems int
	// Euler is the shell's Euler characteristic, V - E + F - H: two for
	// each closed piece, less two for each hole through it.
	Euler int
	// Topology lists the topology's problems, for showing.
	Topology []topo.Problem
	// Problem is what the group's regeneration found wrong with its
	// input (Group.Problem), so that it added no solid, for a group
	// that makes one from a sketch (sketch.Group.MakesSolidFromSketch),
	// as an extrusion of a sketch that crosses itself; "" when there is
	// nothing, and for other groups, which pass the solid so far
	// through when they have a problem.
	Problem string
	// TopologyEdges are the edges of the topology's problems, to mark.
	TopologyEdges srf.SEdgeList

	// Problems holds the naked and self-intersecting edges, for drawing.
	Problems srf.SEdgeList

	// Touches is set when every naked or self-intersecting edge lies
	// where the group's part and the solid before it touch at a point or
	// along a line, as a ball resting on a plate: their union is the
	// true result and not a manifold there, not a Boolean that failed.
	// So it is where the solid touches itself at a point, as one lathed
	// from a triangle about its own tip.
	// TouchAt is a point of the contact.
	Touches bool
	TouchAt geom.Vector

	// Overlaps is set when the mesh crosses itself only because the
	// parts of an assembly (a group combined as Assemble, as the copies
	// of a step and repeat) run into or lie on one another, each sound
	// alone: the solid is as drawn. OverlapAt is a point where they do.
	Overlaps  bool
	OverlapAt geom.Vector

	// Stray is how far the mesh, and so the volume measured on it, lies
	// off the solid's surfaces where two curved ones touch, or nearly do:
	// past twice the chord tolerance, or nothing (Far is 0). The solid
	// is no less sound for it.
	Stray srf.MeshStray
}

// Empty reports whether there is no solid at all.
func (r Report) Empty() bool { return r.Triangles == 0 }

// Sound reports whether the solid is closed, does not cross itself, and
// came from a Boolean that succeeded, and the group made its part of
// it (no Problem). An empty solid is sound when nothing was asked of it.
func (r Report) Sound() bool {
	return r.NakedEdges == 0 && r.SelfIntersecting == 0 && !r.BooleanFailed && r.TopologyProblems == 0 &&
		r.Problem == ""
}

// Solid checks a shell and the mesh made from it. shell may be nil, for
// a group that makes only a mesh.
func Solid(shell *srf.SShell, mesh *srf.SMesh) Report {
	var r Report
	if shell != nil {
		r.Faces = len(shell.Surface)
		r.Patches = len(shell.Surface)
		r.BooleanFailed = shell.BooleanFailed
	}
	r.Triangles = len(mesh.Triangles)
	r.Stray = mesh.Stray
	if r.Triangles == 0 {
		return r
	}

	root := srf.SKdNodeFrom(mesh)
	// One pass lists each naked edge once and each self-intersecting
	// edge once, an edge that is both twice; the second counts only the
	// self-intersecting ones.
	root.MakeCertainEdgesInto(&r.Problems, srf.EdgeNakedOrSelfInter, true, nil, nil, 0)
	var inter srf.SEdgeList
	root.MakeCertainEdgesInto(&inter, srf.EdgeSelfInter, true, nil, nil, 0)
	r.SelfIntersecting = len(inter.Edges)
	r.NakedEdges = len(r.Problems.Edges) - r.SelfIntersecting

	r.Volume = mesh.CalculateVolume()
	if r.Volume != 0 {
		r.CenterOfMass = mesh.CenterOfMass()
	}
	r.Max, r.Min = mesh.Bounding()
	if shell != nil && len(shell.Surface) > 0 {
		tp, err := topo.Build(shell)
		r.Topology = tp.Validate()
		if err != nil && len(r.Topology) == 0 {
			r.Topology = append(r.Topology, topo.Problem{Msg: err.Error(), Edge: -1})
		}
		r.Euler = tp.Euler()
		if len(tp.Sheets) > 0 {
			r.Faces = len(tp.Sheets)
		}
		if r.NakedEdges == 0 {
			r.addTouches(tp, mesh)
		}
		for _, p := range r.Topology {
			if p.Edge < 0 || p.Edge >= len(tp.Edges) {
				continue
			}
			pts := tp.Edges[p.Edge].Points
			for k := 1; k < len(pts); k++ {
				r.TopologyEdges.AddEdge(pts[k-1], pts[k], 0, 0, 0)
			}
		}
		if err == nil && r.NakedEdges == 0 {
			r.addLies(shell, tp, mesh)
		}
		r.TopologyProblems = len(r.Topology)
	}
	return r
}

// addTouches adds to the topology's problems what only the closed mesh
// tells of. Its Euler characteristic isn't the shell's where the solid
// touches itself along a line that one of its faces passes over whole:
// the shell has no edge of four faces there. The lines are added, to be
// marked too, and the two numbers where there are none. Where the shell
// has such an edge the characteristics aren't comparable, and the mesh is
// asked for the lines beside it.
func (r *Report) addTouches(tp *topo.Topology, mesh *srf.SMesh) {
	var known []srf.SEdge
	for _, p := range r.Topology {
		if p.Edge < 0 || len(tp.Edges[p.Edge].CoEdges) < 4 {
			return
		}
		pts := tp.Edges[p.Edge].Points
		for k := 1; k < len(pts); k++ {
			known = append(known, srf.SEdge{A: pts[k-1], B: pts[k]})
		}
	}
	me := topo.MeshEuler(mesh)
	if len(r.Topology) == 0 && me == r.Euler {
		return
	}
	n := len(r.Topology)
	for _, line := range topo.MeshTouches(mesh) {
		a, b := line[0], line[len(line)-1]
		if slices.ContainsFunc(known, func(e srf.SEdge) bool {
			mid := line[0].Plus(line[1]).ScaledBy(0.5)
			return mid.OnLineSegment(e.A, e.B, geom.LengthEps)
		}) {
			continue
		}
		for k := 1; k < len(line); k++ {
			r.TopologyEdges.AddEdge(line[k-1], line[k], 0, 0, 0)
		}
		r.Topology = append(r.Topology, topo.Problem{
			Msg: "the solid touches itself along a line, " + topo.FromTo(a, b), At: a, Edge: -1})
	}
	if len(r.Topology) == n && n == 0 {
		r.Topology = append(r.Topology, topo.Problem{
			Msg: fmt.Sprintf("the shell's Euler characteristic is %d, its mesh's %d", r.Euler, me), Edge: -1})
	}
}

// addLies adds the lines the solid touches itself along that no edge of
// its mesh is shared at: where an edge lies on a face, and where a cylinder
// touches a flat face or another cylinder between the mesh's vertices. A wall there has no
// thickness. An assembly's parts may stand on one another, and are asked
// each alone.
func (r *Report) addLies(shell *srf.SShell, tp *topo.Topology, mesh *srf.SMesh) {
	lines := topo.MeshLies(mesh, shell.Assembled())
	parts := []*topo.Topology{tp}
	if shell.Assembled() {
		parts = nil
		for _, p := range shell.Pieces() {
			if t, err := topo.Build(p); err == nil {
				parts = append(parts, t)
			}
		}
	}
	for _, p := range parts {
		for _, l := range p.RoundTouches() {
			if !topo.LineAmong(l, lines) {
				lines = append(lines, l)
			}
		}
	}
	known := make([][]geom.Vector, 0, len(r.TopologyEdges.Edges))
	for _, e := range r.TopologyEdges.Edges {
		known = append(known, []geom.Vector{e.A, e.B})
	}
	for _, line := range lines {
		if topo.LineAmong(line, known) {
			continue
		}
		a, b := line[0], line[len(line)-1]
		for k := 1; k < len(line); k++ {
			r.TopologyEdges.AddEdge(line[k-1], line[k], 0, 0, 0)
		}
		r.Topology = append(r.Topology, topo.Problem{
			Msg: "the solid touches itself along a line, " + topo.FromTo(a, b), At: a, Edge: -1})
	}
}

// Group checks the solid a group's regeneration left, which is the
// solid of every group up to it: the shell of the last group that
// contributed solid model, and the mesh shown for g. Regenerate the
// sketch first; Group makes the display mesh if it is out of date.
func Group(sk *sketch.Sketch, g *sketch.Group) (r Report) {
	defer func() {
		// A draft left out is a problem too, on a solid made.
		if g.MakesSolidFromSketch() && len(g.ThisShell.Surface) == 0 && len(g.ThisMesh.Triangles) == 0 {
			r.Problem = g.Problem.Msg
		}
	}()
	g.GenerateDisplayItems(sk)
	src := g
	for len(src.ThisMesh.Triangles) == 0 && len(src.ThisShell.Surface) == 0 {
		pg := src.RunningMeshGroup(sk)
		if pg == nil {
			break
		}
		src = pg
	}
	shell := &src.RunningShell
	if src.IsForcedToMesh(sk) {
		shell = nil
	}
	r = Solid(shell, &g.DisplayMesh)
	if shell != nil && !r.BooleanFailed && r.NakedEdges+r.SelfIntersecting > 0 {
		r.TouchAt, r.Touches = touchAt(sk, src, &r.Problems, r.Volume)
		if !r.Touches && r.NakedEdges == 0 {
			r.OverlapAt, r.Overlaps = overlapAt(shell, &r.Problems)
			if !r.Overlaps {
				r.TouchAt, r.Touches = selfTouchAt(&g.DisplayMesh, &r.Problems)
			}
		}
	}
	return r
}

// String is the report on one line, every number written so it reads
// back to the same value: the form of testdata/invariants.txt.
func (r Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "tri=%d faces=%d naked=%d inter=%d failed=%t",
		r.Triangles, r.Faces, r.NakedEdges, r.SelfIntersecting, r.BooleanFailed)
	if !r.Empty() {
		fmt.Fprintf(&b, " vol=%s com=%s min=%s max=%s",
			g17(r.Volume), v17(r.CenterOfMass), v17(r.Min), v17(r.Max))
	}
	if r.Faces > 0 {
		fmt.Fprintf(&b, " topo=%d euler=%d", r.TopologyProblems, r.Euler)
	}
	if r.Patches != r.Faces {
		fmt.Fprintf(&b, " patches=%d", r.Patches)
	}
	return b.String()
}

// Faults are what Summary lists of a solid that isn't sound, one
// phrase each: the naked and self-intersecting edges, a Boolean that
// failed, the topology's problems, and where parts only touch or, assembled,
// overlap. A
// group's Problem is not among them.
func (r Report) Faults() []string {
	var out []string
	if r.NakedEdges > 0 {
		out = append(out, fmt.Sprintf("%d naked edges, so it is not closed", r.NakedEdges))
	}
	if r.SelfIntersecting > 0 {
		out = append(out, fmt.Sprintf("%d self-intersecting edges", r.SelfIntersecting))
	}
	if r.BooleanFailed {
		out = append(out, "the Boolean failed")
	}
	if r.TopologyProblems > 0 {
		out = append(out, r.TopologyText())
	}
	if r.Touches {
		out = append(out, r.TouchText())
	}
	if r.Overlaps {
		out = append(out, r.OverlapText())
	}
	return out
}

// TopologyText says what is wrong with the topology of a solid that has
// TopologyProblems: how many there are, and the first.
func (r Report) TopologyText() string {
	if r.TopologyProblems == 1 {
		return "a problem with its topology: " + r.Topology[0].Msg
	}
	return fmt.Sprintf("%d problems with its topology, the first: %s", r.TopologyProblems, r.Topology[0].Msg)
}

// Notes are what Summary says of a solid besides its faults: that its
// mesh lies off it (Stray).
func (r Report) Notes() []string {
	if r.Stray.Far == 0 {
		return nil
	}
	return []string{sketch.MeshStrayText(r.Stray)}
}

// Summary is the report for a person, in millimetres.
func (r Report) Summary() string {
	if r.Empty() {
		if r.Problem != "" {
			return "The group has no solid: " + r.Problem + "."
		}
		return "The group has no solid."
	}
	var b strings.Builder
	if r.Problem != "" {
		b.WriteString("The group added no solid: " + r.Problem + ".\n\n")
	}
	switch {
	case r.Sound():
		b.WriteString("The solid is sound: closed, not self-intersecting, and its Boolean succeeded.\n\n")
	case r.NakedEdges == 0 && r.SelfIntersecting == 0 && !r.BooleanFailed && r.TopologyProblems == 0:
		b.WriteString("The solid so far is closed, not self-intersecting, and its Boolean succeeded.\n\n")
	default:
		b.WriteString("The solid is NOT sound:\n")
		for _, f := range r.Faults() {
			b.WriteString("    " + f + "\n")
		}
		b.WriteString("\n")
	}
	for _, n := range r.Notes() {
		b.WriteString(n + "\n\n")
	}
	if r.Patches != r.Faces {
		fmt.Fprintf(&b, "Faces: %d, of %d patches\nTriangles: %d\n", r.Faces, r.Patches, r.Triangles)
	} else {
		fmt.Fprintf(&b, "Faces: %d\nTriangles: %d\n", r.Faces, r.Triangles)
	}
	fmt.Fprintf(&b, "Volume: %s mm^3\n", cfmt.Sprintf("%.6g", r.Volume))
	c := r.CenterOfMass
	fmt.Fprintf(&b, "Center of mass: (%s, %s, %s) mm\n",
		cfmt.Sprintf("%.6g", c.X), cfmt.Sprintf("%.6g", c.Y), cfmt.Sprintf("%.6g", c.Z))
	d := r.Max.Minus(r.Min)
	fmt.Fprintf(&b, "Extent: %s x %s x %s mm",
		cfmt.Sprintf("%.6g", d.X), cfmt.Sprintf("%.6g", d.Y), cfmt.Sprintf("%.6g", d.Z))
	return b.String()
}

func g17(v float64) string { return cfmt.Sprintf("%.17g", v) }

func v17(v geom.Vector) string { return g17(v.X) + "," + g17(v.Y) + "," + g17(v.Z) }

// TouchText says where and why a solid that Touches is not closed.
func (r Report) TouchText() string {
	c := r.TouchAt
	return fmt.Sprintf("its parts touch only at a point or along a line, as at (%s, %s, %s) mm, "+
		"so it is not closed there: move them apart or into one another",
		cfmt.Sprintf("%.6g", c.X), cfmt.Sprintf("%.6g", c.Y), cfmt.Sprintf("%.6g", c.Z))
}
