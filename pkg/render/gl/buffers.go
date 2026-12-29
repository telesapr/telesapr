//go:build cgo && !nogl

package gl

import (
	"slices"
	"unsafe"

	glapi "github.com/go-gl/gl/v2.1/gl"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A finished mesh (srf.SMesh.Finish) is kept in a buffer on the graphics
// card while it is drawn frame after frame, as the view turns: a frame then
// sends no triangles, only which runs of them to draw. A mesh without a
// mark goes through the batch (arrays.go), and looks the same.

// keptMeshes is how many meshes are kept: the solid's, and those before it
// that a change of the active group, a hidden part or an undo comes back to.
// A drag, which finishes a mesh a frame, goes round them.
const keptMeshes = 3

// meshVertex is a vertex as the buffer holds it: GL's C4F_N3F_V3F.
type meshVertex struct {
	color      [4]float32
	normal, at [3]float32
}

// meshRun is n vertices from first on whose triangles have the same key.
type meshRun[K any] struct {
	first, n int32
	key      K
}

// addRun adds a triangle, the i-th, to the runs.
func addRun[K comparable](runs []meshRun[K], i int, key K) []meshRun[K] {
	if n := len(runs); n > 0 && runs[n-1].key == key {
		runs[n-1].n += 3
		return runs
	}
	return append(runs, meshRun[K]{first: int32(3 * i), n: 3, key: key})
}

// meshBuffer is a mesh kept on the card.
type meshBuffer struct {
	of     *srf.MeshMark
	id     uint32
	colors []meshRun[core.RGBA]
	faces  []meshRun[uint32]
}

// meshBuffers are the meshes kept, the last drawn first.
type meshBuffers struct {
	kept []*meshBuffer
	// verts is where a mesh's vertices are put together.
	verts []meshVertex
	// first and count are the runs of one call.
	first, count []int32
}

// bufferOf is mesh m's buffer, made if there is none, or nil where the mesh
// is not finished or the card has no room for it.
func (r *Renderer) bufferOf(m *srf.SMesh) *meshBuffer {
	mark := m.Mark()
	if mark == nil || len(m.Triangles) == 0 {
		return nil
	}
	b := &r.buffers
	if i := slices.IndexFunc(b.kept, func(k *meshBuffer) bool { return k.of == mark }); i >= 0 {
		k := b.kept[i]
		b.kept = slices.Insert(slices.Delete(b.kept, i, i+1), 0, k)
		return k
	}
	k := &meshBuffer{}
	if n := len(b.kept); n == keptMeshes {
		k.id = b.kept[n-1].id
		b.kept = b.kept[:n-1]
	} else {
		glapi.GenBuffers(1, &k.id)
	}
	k.of = mark
	b.verts = slices.Grow(b.verts[:0], 3*len(m.Triangles))
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		k.colors = addRun(k.colors, i, tr.Meta.RGBA)
		k.faces = addRun(k.faces, i, uint32(tr.Meta.Face))
		na, nb, nc := tr.NA, tr.NB, tr.NC
		if na.EqualsExactly(geom.Vector{}) {
			na = tr.Normal()
			nb, nc = na, na
		}
		c := tr.Meta.RGBA
		color := [4]float32{c.RedF(), c.GreenF(), c.BlueF(), c.AlphaF()}
		b.verts = append(b.verts,
			meshVertex{color, float32s(na), float32s(tr.A)},
			meshVertex{color, float32s(nb), float32s(tr.B)},
			meshVertex{color, float32s(nc), float32s(tr.C)})
	}
	// An error of before is not this buffer's.
	glapi.GetError()
	glapi.BindBuffer(glapi.ARRAY_BUFFER, k.id)
	glapi.BufferData(glapi.ARRAY_BUFFER, len(b.verts)*int(unsafe.Sizeof(meshVertex{})), unsafe.Pointer(&b.verts[0]), glapi.STATIC_DRAW)
	glapi.BindBuffer(glapi.ARRAY_BUFFER, 0)
	if glapi.GetError() != glapi.NO_ERROR {
		glapi.DeleteBuffers(1, &k.id)
		return nil
	}
	b.kept = slices.Insert(b.kept, 0, k)
	return k
}

func float32s(v geom.Vector) [3]float32 {
	return [3]float32{float32(v.X), float32(v.Y), float32(v.Z)}
}

// useBuffer has GL read vertices from the buffer until doneBuffer, each in
// its triangle's colour, or without colors in the one color.
func (r *Renderer) useBuffer(k *meshBuffer, colors bool, color core.RGBA) {
	r.unSelectPrimitive()
	glapi.BindBuffer(glapi.ARRAY_BUFFER, k.id)
	// All the arrays at once, from the buffer's start: setting each at its
	// offset takes a pointer that is none, which checkptr stops at.
	glapi.InterleavedArrays(glapi.C4F_N3F_V3F, 0, nil)
	if !colors {
		glapi.DisableClientState(glapi.COLOR_ARRAY)
		glapi.Color4f(color.RedF(), color.GreenF(), color.BlueF(), color.AlphaF())
	}
}

// doneBuffer has GL read the batch's arrays again.
func (r *Renderer) doneBuffer() {
	glapi.BindBuffer(glapi.ARRAY_BUFFER, 0)
	r.batch.enabled, r.batch.set = false, [4]unsafe.Pointer{}
}

// addFaces adds a run of the buffer in use to the next drawRuns.
func (b *meshBuffers) addFaces(f *meshRun[uint32]) {
	if n := len(b.first); n > 0 && b.first[n-1]+b.count[n-1] == f.first {
		b.count[n-1] += f.n
		return
	}
	b.first, b.count = append(b.first, f.first), append(b.count, f.n)
}

// drawRuns draws the runs added, in their order.
func (b *meshBuffers) drawRuns() {
	if len(b.first) > 0 {
		glapi.MultiDrawArrays(glapi.TRIANGLES, &b.first[0], &b.count[0], int32(len(b.first)))
	}
	b.first, b.count = b.first[:0], b.count[:0]
}

// drawBufferLit draws a kept mesh with GL's own lighting: a run for each
// change of colour, where a side takes the triangles'.
func (r *Renderer) drawBufferLit(k *meshBuffer, front, back bool) {
	r.useBuffer(k, false, core.RGBA{})
	defer r.doneBuffer()
	if !front && !back {
		last := k.colors[len(k.colors)-1]
		glapi.DrawArrays(glapi.TRIANGLES, 0, last.first+last.n)
		return
	}
	for _, c := range k.colors {
		if front {
			materialRGBA(glapi.FRONT, c.key)
		}
		if back {
			materialRGBA(glapi.BACK, c.key)
		}
		glapi.DrawArrays(glapi.TRIANGLES, c.first, c.n)
	}
}

// drawBufferShaded draws a kept mesh with the shaded program in use, the
// faces of each material together as drawMeshShaded does.
func (r *Renderer) drawBufferShaded(k *meshBuffer, color core.RGBA, setMaterial func(render.Material)) {
	r.useBuffer(k, color.IsEmpty(), color)
	defer r.doneBuffer()
	runs := map[render.Material][]int{}
	var order []render.Material
	for i := range k.faces {
		mat := r.materialOf(k.faces[i].key)
		if _, ok := runs[mat]; !ok {
			order = append(order, mat)
		}
		runs[mat] = append(runs[mat], i)
	}
	for _, mat := range order {
		setMaterial(mat)
		for _, i := range runs[mat] {
			r.buffers.addFaces(&k.faces[i])
		}
		r.buffers.drawRuns()
	}
}

// drawBufferFaces fills the faces of a kept mesh in the one color.
func (r *Renderer) drawBufferFaces(k *meshBuffer, faces []uint32, color core.RGBA) {
	r.useBuffer(k, false, color)
	defer r.doneBuffer()
	for i := range k.faces {
		if slices.Contains(faces, k.faces[i].key) {
			r.buffers.addFaces(&k.faces[i])
		}
	}
	r.buffers.drawRuns()
}
