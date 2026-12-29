package webgl

import (
	"slices"
	"unsafe"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// The solid drawn is kept on the graphics card, as the GL renderer keeps it
// (pkg/render/gl/buffers.go): a finished mesh (srf.SMesh.Finish) and its
// finished edges (srf.SOutlineList.Finish) are uploaded once, and a frame
// then sends only which of the mesh's triangles to draw, and from where the
// edges are seen. Lists that are not finished go through the batch, as does
// everything else, and look the same.

// keptBuffers is how many meshes are kept, and how many lists of edges: the
// solid's, and those before it that a change of the active group, a hidden
// part or an undo comes back to. A drag, which finishes a mesh a frame, goes
// round them; to upload one is less work than to send it through the batch.
const keptBuffers = 3

// layout is what a kept buffer holds.
type layout int

const (
	// layoutMesh is a meshVertex for each corner of the triangles.
	layoutMesh layout = iota
	// layoutEdges is an edgeLine for each edge, in rows of edgesPerRow.
	layoutEdges
)

// meshVertex is a corner of a kept triangle.
type meshVertex struct {
	at, normal [3]float32
	color      [4]uint8
}

// edgeLine is a kept edge as four texels of a texture: its ends, with its
// tag, 1 or 0, after the first, and the normals of the faces on either side.
// A texture, since each of the six corners of the line's two triangles reads
// the whole edge: an instance for each edge would do it as well, but took a
// browser that draws without a graphics card five times as long.
type edgeLine struct {
	a     [3]float32
	tag   float32
	b     [3]float32
	_     float32
	left  [3]float32
	_     float32
	right [3]float32
	_     float32
}

// edgesPerRow makes a row 2048 texels, as wide a texture as WebGL 2 has
// everywhere.
const edgesPerRow = 512

// vertexRun is n vertices from first on.
type vertexRun struct{ first, n int }

// faceRun is the triangles of a face that lie together in the mesh.
type faceRun struct {
	vertexRun
	face uint32
}

// kept is a buffer made from the finished list of a mark, and about it what
// drawing it takes.
type kept[T any] struct {
	of    *srf.Mark
	id    int
	about T
}

// keptList are the buffers kept of one kind, the last drawn first.
type keptList[T any] []kept[T]

// find puts the buffer of mark first, and reports whether there is one.
func (l *keptList[T]) find(mark *srf.Mark) bool {
	i := slices.IndexFunc(*l, func(k kept[T]) bool { return k.of == mark })
	if i < 0 {
		return false
	}
	k := (*l)[i]
	*l = slices.Insert(slices.Delete(*l, i, i+1), 0, k)
	return true
}

// room is the id of the buffer drawn longest ago, taken off the list, where
// keptBuffers are kept, and else 0, for a new one.
func (l *keptList[T]) room() int {
	n := len(*l)
	if n < keptBuffers {
		return 0
	}
	id := (*l)[n-1].id
	*l = (*l)[:n-1]
	return id
}

// add puts the buffer id of mark first, and reports false for 0, which is
// none.
func (l *keptList[T]) add(mark *srf.Mark, id int, about T) bool {
	if id == 0 {
		return false
	}
	*l = slices.Insert(*l, 0, kept[T]{of: mark, id: id, about: about})
	return true
}

// bytesOf is the memory of v, which the card reads as it is: WebGL is little
// endian wherever wasm runs.
func bytesOf[T any](v []T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(v))), len(v)*int(unsafe.Sizeof(v[0])))
}

// keptMesh is mesh m's buffer, made if there is none, or nil where the mesh
// is not finished or the card has no room for it.
func (r *Renderer) keptMesh(m *srf.SMesh) *kept[[]faceRun] {
	mark := m.Mark()
	if mark == nil || len(m.Triangles) == 0 {
		return nil
	}
	if r.meshes.find(mark) {
		return &r.meshes[0]
	}
	verts := slices.Grow(r.meshVerts[:0], 3*len(m.Triangles))
	for i := range m.Triangles {
		tr := &m.Triangles[i]
		na, nb, nc := triangleNormals(tr)
		c := tr.Meta.RGBA
		color := [4]uint8{c.Red, c.Green, c.Blue, c.Alpha}
		verts = append(verts, meshVertex{vec3(tr.A), vec3(na), color},
			meshVertex{vec3(tr.B), vec3(nb), color}, meshVertex{vec3(tr.C), vec3(nc), color})
	}
	r.meshVerts = verts
	if !r.meshes.add(mark, r.dev.keep(r.meshes.room(), bytesOf(verts), layoutMesh), facesOf(m)) {
		return nil
	}
	return &r.meshes[0]
}

// facesOf are the runs of the mesh's faces, in the triangles' order.
func facesOf(m *srf.SMesh) []faceRun {
	var faces []faceRun
	for i := range m.Triangles {
		face := uint32(m.Triangles[i].Meta.Face)
		if n := len(faces); n > 0 && faces[n-1].face == face {
			faces[n-1].n += 3
			continue
		}
		faces = append(faces, faceRun{vertexRun{3 * i, 3}, face})
	}
	return faces
}

// drawKeptMesh draws runs of a kept mesh in color, or if that is empty in
// the triangles' own.
func (r *Renderer) drawKeptMesh(k *kept[[]faceRun], runs []vertexRun, color core.RGBA, p pipe) {
	if len(runs) == 0 {
		return
	}
	r.flushRun()
	r.dev.drawMesh(&meshCall{buffer: k.id, runs: runs, own: color.IsEmpty(), color: colorF32(color), pipe: p, scene: r.scene})
}

// addVertexRun adds a run, to the last if it goes on from it.
func addVertexRun(runs []vertexRun, v vertexRun) []vertexRun {
	if n := len(runs); n > 0 && runs[n-1].first+runs[n-1].n == v.first {
		runs[n-1].n += v.n
		return runs
	}
	return append(runs, v)
}

// drawKeptEdges draws the finished edges drawAs picks, looking along
// projDir, in a stroke of plain lines, and reports false where they are not
// kept. The card picks them and makes a line of the stroke's width of each.
func (r *Renderer) drawKeptEdges(ol *srf.SOutlineList, s *render.Stroke, drawAs render.DrawOutlinesAs, projDir geom.Vector) bool {
	wpx := s.WidthPx(&r.camera)
	if s.StipplePattern != core.StippleContinuous || wpx > 3.0 {
		return false
	}
	mark := ol.Mark()
	if mark == nil {
		return false
	}
	if !r.edges.find(mark) {
		lines := slices.Grow(r.edgeLines[:0], len(ol.Outlines))
		for i := range ol.Outlines {
			o := &ol.Outlines[i]
			if o.A.Equals(o.B) {
				continue
			}
			e := edgeLine{a: vec3(o.A), b: vec3(o.B), left: vec3(o.NL), right: vec3(o.NR)}
			if o.Tag != 0 {
				e.tag = 1
			}
			lines = append(lines, e)
		}
		n := len(lines)
		if over := n % edgesPerRow; over != 0 {
			lines = append(lines, make([]edgeLine, edgesPerRow-over)...)
		}
		r.edgeLines = lines
		if n == 0 {
			return true
		}
		if !r.edges.add(mark, r.dev.keep(r.edges.room(), bytesOf(lines), layoutEdges), n) {
			return false
		}
	}
	k := &r.edges[0]
	r.flushRun()
	r.dev.drawEdges(&edgeCall{
		buffer: k.id, n: k.about, color: colorF32(s.Color), projDir: vec3(projDir), drawAs: drawAs,
		offset: vec3(r.camera.Offset), perspective: float32(r.camera.Tangent * r.camera.Scale),
		halfWidth: float32(max(wpx, 1) / r.camera.Scale / 2),
		pipe:      pipe{}.withLayer(s.Layer, s.ZIndex), scene: r.scene,
	})
	return true
}
