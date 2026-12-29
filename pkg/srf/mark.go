package srf

// Mark stands for what a finished list holds, a mesh's triangles or an
// outline list's lines: the list that has a mark holds the same ones as long
// as it has that mark, so that what is made from them, as a renderer's
// buffer on the graphics card, can be kept by it.
type Mark struct{ held int }

// of is the mark of a list that holds n now, or nil where it was not
// finished, or changed since.
func (k *Mark) of(n int) *Mark {
	if k == nil || k.held != n {
		return nil
	}
	return k
}

// Finish gives the mesh a new mark. Whoever writes into its triangles after
// that, other than by emptying it, adding to it or by a method that takes
// them as its own, must finish it again.
func (m *SMesh) Finish() { m.mark = &Mark{held: len(m.Triangles)} }

// Mark is the mesh's mark, or nil where it was not finished, or changed
// since.
func (m *SMesh) Mark() *Mark { return m.mark.of(len(m.Triangles)) }

// Finish gives the outlines a new mark. Whoever writes into them after that,
// other than by Clear or by adding to them, must finish them again.
func (l *SOutlineList) Finish() { l.mark = &Mark{held: len(l.Outlines)} }

// Mark is the outlines' mark, or nil where they were not finished, or
// changed since.
func (l *SOutlineList) Mark() *Mark { return l.mark.of(len(l.Outlines)) }
