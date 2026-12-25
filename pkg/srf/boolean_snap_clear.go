package srf

// A round side within a tenth of the chord tolerance of a plane is moved
// to touch it (snapTangent). That is right for a pin that stands on a plate,
// but a hole that comes so near a face from inside is left with a wall of
// no thickness along the line where they touch: the solid touches itself
// there, the plane's mesh has edges across the line, and the mesh crosses
// itself, with right trims and nothing in regeneration to say so. Where the
// line runs from side to side of the plane, as beside a hole right through,
// the mesh follows it and crosses nothing, and four triangles meet along it.
// As drawn the wall has a thickness, or the hole a slit out through the face.

// snapToTouch is snapOperands. Where a round of b or a was moved to touch
// a plane on the way, unmoved is b fused without that move, else nil.
func snapToTouch(a, b *SShell, op SurfaceCombineAs) (touching, unmoved *SShell) {
	b = snapToSpheres(a, snapToCones(a, snapToCylinders(a, snapToPlanes(a, b), 0), 0), 0)
	fuse := func(b *SShell) *SShell {
		defer markHelixMates(a, b, &SShell{}, op)()
		return fuseCoincidentEdges(a, b)
	}
	if t := snapTangent(a, b, 0); t != b {
		return fuse(t), fuse(b)
	}
	return fuse(b), nil
}

// snapClear is snapOperands without the move that makes a round touch a
// plane.
func snapClear(a, b *SShell, op SurfaceCombineAs) *SShell {
	b, unmoved := snapToTouch(a, b, op)
	if unmoved != nil {
		return unmoved
	}
	return b
}

// retryClear looks at s, the Boolean of a and b with a round of one moved
// to touch a plane of the other. Where it failed, or its mesh is unsound or
// touches itself along a line, it is made with unmoved, b without that move,
// and where that isn't sound either of drawn, b with nothing fused, at a
// finer chord tolerance (retryFiner). It tells whether s is sound, as it was
// or made so.
//
// Two solids to be united that don't meet as drawn are left touching: the
// union would be the two of them a hair apart, and closed, where a check
// says of s that they only touch.
func (s *SShell) retryClear(a, unmoved, drawn *SShell, op SurfaceCombineAs) bool {
	if !s.BooleanFailed {
		ms, off := s.triangulateBySurface(true)
		if !off && !touchAlongEdge(ms) && meshesClose(ms) {
			return true
		}
	}
	w := SShell{Tol: s.Tol, finer: s.finer, Touch: s.Touch, pace: s.pace, stop: s.stop}
	w.makeBoolean(a, unmoved, op)
	if !w.BooleanFailed && op == SurfaceUnion && len(w.Pieces()) >= len(a.Pieces())+len(unmoved.Pieces()) {
		return false
	}
	if !w.BooleanFailed && !w.meshUnsound() {
		*s = w
		return true
	}
	return s.retryFinerBy(snapClear, a, drawn, s.Tol.ChordTolMm(), op)
}

// touchAlongEdge tells whether more than two triangles of ms, a shell's
// meshes, share an edge: the solid touches itself along it. The line where
// a round touches a plane is a curve of the shell twice, its ends the last
// digits apart, so corners as near as that are taken as one.
func touchAlongEdge(ms []SMesh) bool {
	var m SMesh
	for i := range ms {
		m.Triangles = append(m.Triangles, ms[i].Triangles...)
	}
	seen := make(map[[2]int32]bool, 3*len(m.Triangles))
	for _, c := range newMeshWeld(&m).corner {
		for j := range c {
			side := [2]int32{c[j], c[(j+1)%3]}
			if side[0] == side[1] {
				continue
			}
			if seen[side] {
				return true
			}
			seen[side] = true
		}
	}
	return false
}
