package srf

import (
	"slices"
	"sync"
)

// An assembly's solid so far, where it is of meshes, is the parts' meshes
// one after another, and each part's group holds the solid so far at it:
// kept each in an array of its own, fifty parts held the first one's
// triangles fifty times. They are kept in one array instead, a meshRun, of
// which each group's mesh is the start, as long as its parts go.
//
// What a mesh shares is never written again. The next part's triangles go
// in past the end of those before it, where no mesh looks, and only once:
// a mesh that is not the longest of its run, as the solid before a part
// that is made again while the solid cache or a job still holds the part as
// it was, is copied into a run of its own to go on from.

// meshRun is an array of triangles that several meshes are the start of.
type meshRun struct {
	mu sync.Mutex
	// tris is the longest of the meshes. A mesh made before the array was
	// last grown is the start of an earlier one, which holds the same.
	tris []STriangle
	// sound is set where none of them is degenerate, nor tagged.
	sound bool
}

// sharing reports whether the mesh's triangles are the start of a run: not
// where some were added to it since, which put them in an array of its own.
func (m *SMesh) sharing() bool { return m.run != nil && m.ran == len(m.Triangles) }

// share has the mesh be the start of run, n triangles long.
func (m *SMesh) share(run *meshRun, n int) {
	// Without the room past them, so that adding to the mesh copies it.
	m.Triangles = run.tris[:n:n]
	m.run, m.ran = run, n
}

// own gives the mesh its triangles in an array of its own, to be written.
func (m *SMesh) own() {
	m.mark = nil
	if m.run != nil {
		m.Triangles = slices.Clone(m.Triangles)
		m.run, m.ran, m.onto = nil, 0, 0
	}
}

// MakeFromAssemblyOnto makes m, an empty mesh, of the triangles of prev and
// then those of part, but the degenerate ones: MakeFromAssemblyOf and
// RemoveDegenerateTriangles, sharing prev's triangles with it where prev was
// made so too.
func (m *SMesh) MakeFromAssemblyOnto(prev, part *SMesh) {
	m.StraysAs(prev, part)
	if !prev.sharing() || !prev.run.sound {
		run := &meshRun{sound: true, tris: make([]STriangle, 0, len(prev.Triangles)+len(part.Triangles))}
		run.add(prev.Triangles)
		run.add(part.Triangles)
		m.share(run, len(run.tris))
		m.onto = 0
		return
	}
	run, n := prev.run, len(prev.Triangles)
	run.mu.Lock()
	defer run.mu.Unlock()
	m.onto = n
	if len(run.tris) != n && len(part.Triangles) > 0 {
		run = &meshRun{sound: true, tris: make([]STriangle, 0, n+len(part.Triangles))}
		run.tris = append(run.tris, prev.Triangles...)
		m.onto = 0
	}
	if room := cap(run.tris) - len(run.tris); room < len(part.Triangles) {
		// Twice as long at least, for the parts to come: the arrays left
		// behind are then no longer than the last together.
		run.tris = slices.Grow(run.tris, max(len(part.Triangles), len(run.tris)))
	}
	run.add(part.Triangles)
	if len(part.Triangles) == 0 {
		m.Triangles, m.run, m.ran = prev.Triangles, run, n
		return
	}
	m.share(run, len(run.tris))
}

// Settle has the mesh, made and not to be changed any more, share its
// triangles with those passed or copied from it.
func (m *SMesh) Settle() {
	if !m.sharing() {
		m.share(&meshRun{tris: m.Triangles}, len(m.Triangles))
		m.onto = 0
	}
}

// MakeFromPassing makes m, an empty mesh, of all of prev as it is, sharing
// its triangles where prev shares them already, and sharing its own with
// what is passed or assembled on from it. The degenerate triangles stay: a
// Boolean's mesh has some that are the mates of its other triangles' sides.
func (m *SMesh) MakeFromPassing(prev *SMesh) {
	m.StraysAs(prev)
	if prev.sharing() {
		m.Triangles, m.run, m.ran, m.onto = prev.Triangles, prev.run, prev.ran, prev.ran
		return
	}
	m.Triangles = slices.Clone(prev.Triangles)
	m.Settle()
}

// add puts the triangles that aren't degenerate at the run's end, their
// tags cleared, as RemoveDegenerateTriangles leaves them.
func (r *meshRun) add(tris []STriangle) {
	for i := range tris {
		if tris[i].IsDegenerate() {
			continue
		}
		r.tris = append(r.tris, tris[i])
		r.tris[len(r.tris)-1].Tag = 0
	}
}

// OwnTriangles is how many of the mesh's triangles it doesn't share with
// the mesh it was assembled onto (MakeFromAssemblyOnto).
func (m *SMesh) OwnTriangles() int {
	if !m.sharing() {
		return len(m.Triangles)
	}
	return len(m.Triangles) - m.onto
}
