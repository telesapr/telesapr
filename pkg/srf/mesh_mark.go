package srf

// MeshMark stands for the triangles a finished mesh holds: the mesh that
// has a mark holds the same triangles as long as it has that mark, so that
// what is made from them, as a renderer's buffer on the graphics card, can
// be kept by it.
type MeshMark struct{ triangles int }

// Finish gives the mesh a new mark. Whoever writes into its triangles after
// that, other than by emptying it, adding to it or by a method that takes
// them as its own, must finish it again.
func (m *SMesh) Finish() { m.mark = &MeshMark{triangles: len(m.Triangles)} }

// Mark is the mesh's mark, or nil where it was not finished, or changed
// since.
func (m *SMesh) Mark() *MeshMark {
	if m.mark == nil || m.mark.triangles != len(m.Triangles) {
		return nil
	}
	return m.mark
}
