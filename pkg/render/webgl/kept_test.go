package webgl

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// as reads what was uploaded back as Ts.
func as[T any](data []byte) []T {
	var t T
	return unsafe.Slice((*T)(unsafe.Pointer(unsafe.SliceData(data))), len(data)/int(unsafe.Sizeof(t)))
}

// faceMesh is a triangle of each of the faces, in their order, each at an X
// of its own.
func faceMesh(faces ...int) *srf.SMesh {
	m := &srf.SMesh{}
	for i, face := range faces {
		x := float64(i)
		m.AddTriangle3(srf.STriMeta{Face: srf.FaceID(face), RGBA: core.NewRGBA(uint8(10*face), 20, 30, 255)},
			geom.Vector{X: x}, geom.Vector{X: x + 1}, geom.Vector{X: x, Y: 1})
	}
	return m
}

// A finished mesh is uploaded once, with the vertices the batch would send,
// and drawn from there in the same state.
func TestKeptMeshIsSentOnce(t *testing.T) {
	t.Parallel()
	r, f := newTest()
	m := triMesh()
	own, red := r.InternFill(render.Fill{ZIndex: 1}), r.InternFill(render.Fill{ZIndex: 1, Color: core.NewRGBA(255, 0, 0, 255)})
	r.DrawMesh(m, own, red)
	r.FlushFrame()
	sent := f.draws[0]
	m.Finish()
	for range 3 {
		r.DrawMesh(m, own, red)
		r.DrawMesh(m, red, 0)
	}
	r.FlushFrame()
	if len(f.draws) != 1 || len(f.keeps) != 1 || len(f.meshes) != 6 {
		t.Fatalf("%d runs sent, %d uploads, %d drawn from the card, want 1, 1 and 6", len(f.draws), len(f.keeps), len(f.meshes))
	}
	verts := as[meshVertex](f.keeps[0].data)
	if len(verts) != 6 || f.keeps[0].l != layoutMesh {
		t.Fatalf("%d vertices in layout %d", len(verts), f.keeps[0].l)
	}
	for i, v := range verts {
		w := vert(&sent, i)
		if !slices.Equal(v.at[:], w[:3]) || !slices.Equal(v.normal[:], w[3:6]) {
			t.Errorf("vertex %d is %v, sent %v", i, v, w)
		}
		for k, c := range v.color {
			if float32(c)/255 != w[6+k] {
				t.Errorf("vertex %d has colour %v, sent %v", i, v.color, w[6:10])
			}
		}
	}
	c := f.meshes[0]
	if c.pipe != sent.pipe || c.scene != sent.scene || !c.own || !slices.Equal(c.runs, []vertexRun{{0, 6}}) {
		t.Errorf("drawn as %+v, sent as %+v %+v", c, sent.pipe, sent.scene)
	}
	if c := f.meshes[1]; c.own || c.color != [4]float32{1, 0, 0, 1} || c.pipe.twoSide {
		t.Errorf("in one colour drawn as %+v", c)
	}
}

// The runs of a kept mesh are its faces of one material, and those picked,
// joined where they lie together.
func TestKeptMeshRuns(t *testing.T) {
	t.Parallel()
	r, f := newTest()
	m := faceMesh(1, 1, 2, 3, 1, 4)
	m.Finish()
	r.SetMaterials(func(face uint32) render.Material {
		if face == 2 || face == 3 {
			return render.Materials["metal"]
		}
		return render.Materials["matte"]
	})
	r.SetLighting(render.Lighting{Shaded: true})
	h := r.InternFill(render.Fill{})
	r.DrawMesh(m, h, h)
	r.DrawFaces(m, []uint32{1, 2}, r.InternFill(render.Fill{Color: core.NewRGBA(0, 255, 0, 255), Pattern: render.FillCheckeredB}))
	r.DrawFaces(m, []uint32{99}, h)
	r.DrawFaces(m, nil, h)
	r.FlushFrame()
	if len(f.meshes) != 3 || len(f.keeps) != 1 || len(f.draws) != 0 {
		t.Fatalf("%d drawn from the card, %d uploads, %d runs sent", len(f.meshes), len(f.keeps), len(f.draws))
	}
	for i, want := range []struct {
		runs []vertexRun
		mat  string
	}{
		{[]vertexRun{{0, 6}, {12, 6}}, "matte"},
		{[]vertexRun{{6, 6}}, "metal"},
		{[]vertexRun{{0, 9}, {12, 3}}, ""},
	} {
		c := f.meshes[i]
		if !slices.Equal(c.runs, want.runs) || c.pipe.mat != render.Materials[want.mat] {
			t.Errorf("draw %d: runs %v of %+v, want %v of %s", i, c.runs, c.pipe.mat, want.runs, want.mat)
		}
	}
	if c := f.meshes[2]; c.pipe.mode != modeFlat || c.pipe.pattern != render.FillCheckeredB || c.color != [4]float32{0, 1, 0, 1} {
		t.Errorf("faces drawn as %+v", c)
	}
}

// What was drawn before a kept mesh is sent before it is drawn.
func TestKeptMeshKeepsTheOrder(t *testing.T) {
	t.Parallel()
	r, f := newTest()
	m := triMesh()
	m.Finish()
	h := r.InternFill(render.Fill{})
	r.DrawQuad(geom.Vector{}, geom.Vector{X: 1}, geom.Vector{X: 1, Y: 1}, geom.Vector{Y: 1}, h)
	r.DrawMesh(m, h, h)
	if len(f.draws) != 1 || len(f.meshes) != 1 {
		t.Errorf("%d runs sent when the mesh was drawn, want the quad", len(f.draws))
	}
}

// Buffers are filled again, the one drawn longest ago first, and a mesh the
// card has no room for is sent.
func TestKeptBuffersAreFew(t *testing.T) {
	t.Parallel()
	r, f := newTest()
	h := r.InternFill(render.Fill{})
	var ms []*srf.SMesh
	for i := range keptBuffers + 1 {
		m := faceMesh(i + 1)
		m.Finish()
		ms = append(ms, m)
	}
	for _, m := range ms[:keptBuffers] {
		r.DrawMesh(m, h, h)
	}
	r.DrawMesh(ms[0], h, h)
	r.DrawMesh(ms[keptBuffers], h, h)
	if n := len(f.keeps); n != keptBuffers+1 {
		t.Fatalf("%d uploads of %d meshes", n, keptBuffers+1)
	}
	if got, want := f.keeps[keptBuffers].asked, f.keeps[1].given; got != want {
		t.Errorf("the new mesh took buffer %d, want %d, drawn longest ago", got, want)
	}
	if c := f.meshes[len(f.meshes)-1]; c.buffer != f.keeps[1].given {
		t.Errorf("drawn from buffer %d", c.buffer)
	}
	f.full = true
	m := faceMesh(9, 9)
	m.Finish()
	r.DrawMesh(m, h, h)
	r.FlushFrame()
	if len(f.draws) != 1 || f.draws[0].verts[vertexFloats] != 1 || len(r.meshes) != keptBuffers-1 {
		t.Errorf("a mesh with no room: %d runs sent, %d kept", len(f.draws), len(r.meshes))
	}
}

// Finished edges are uploaded once and drawn from there in a plain stroke;
// dashed and wide ones are sent.
func TestKeptEdges(t *testing.T) {
	t.Parallel()
	r, f := newTest()
	ol := &srf.SOutlineList{}
	ol.AddEdge(geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 1}, geom.Vector{Z: 1}, 5)
	ol.AddEdge(geom.Vector{X: 3}, geom.Vector{X: 3}, geom.Vector{Y: 1}, geom.Vector{Z: 1}, 5) // of no length
	ol.AddEdge(geom.Vector{}, geom.Vector{Y: 10}, geom.Vector{X: 1}, geom.Vector{Z: 1}, 0)
	plain := r.InternStroke(render.Stroke{Layer: render.LayerOccluded, ZIndex: 1, Color: core.NewRGBA(255, 0, 0, 255), Width: 3, Unit: render.UnitPX})
	thin := r.InternStroke(render.Stroke{Width: 0.5, Unit: render.UnitPX})
	wide := r.InternStroke(render.Stroke{Width: 4, Unit: render.UnitPX})
	dashed := r.InternStroke(render.Stroke{Width: 1, Unit: render.UnitPX, StipplePattern: core.StippleDash, StippleScale: 1})

	r.DrawOutlines(ol, plain, render.EmphasizedAndContour)
	r.FlushFrame()
	if len(f.edges) != 0 || len(f.draws) != 1 {
		t.Fatal("edges not finished are sent")
	}
	sent := f.draws[0]
	ol.Finish()
	r.DrawOutlines(ol, plain, render.EmphasizedAndContour)
	r.DrawOutlines(ol, thin, render.ContourOnly)
	if len(f.edges) != 2 || len(f.keeps) != 1 || len(f.draws) != 1 {
		t.Fatalf("%d drawn from the card, %d uploads, %d runs sent", len(f.edges), len(f.keeps), len(f.draws))
	}
	lines := as[edgeLine](f.keeps[0].data)
	if len(lines) != edgesPerRow || f.keeps[0].l != layoutEdges {
		t.Fatalf("%d edges in layout %d, want a row", len(lines), f.keeps[0].l)
	}
	if lines[0] != (edgeLine{b: [3]float32{10}, tag: 1, left: [3]float32{0, 1}, right: [3]float32{0, 0, 1}}) ||
		lines[1] != (edgeLine{b: [3]float32{0, 10}, left: [3]float32{1}, right: [3]float32{0, 0, 1}}) {
		t.Errorf("edges %+v", lines[:2])
	}
	c := f.edges[0]
	if c.n != 2 || c.pipe != sent.pipe || c.scene != sent.scene || c.color != [4]float32{1, 0, 0, 1} ||
		c.projDir != [3]float32{0, 0, 1} || c.drawAs != render.EmphasizedAndContour || c.perspective != 0 {
		t.Errorf("drawn as %+v", c)
	}
	// 3 pixels are 1.5 mm at scale 2, and a line is a pixel wide at least.
	if c.halfWidth != 0.75 || f.edges[1].halfWidth != 0.25 {
		t.Errorf("half widths %v and %v", c.halfWidth, f.edges[1].halfWidth)
	}
	r.DrawOutlines(ol, wide, render.EmphasizedAndContour)
	r.DrawOutlines(ol, dashed, render.EmphasizedAndContour)
	r.FlushFrame()
	if len(f.edges) != 2 || len(f.draws) != 2 {
		t.Errorf("wide and dashed: %d drawn from the card, %d runs sent", len(f.edges), len(f.draws))
	}
	none := &srf.SOutlineList{}
	none.Finish()
	r.DrawOutlines(none, plain, render.EmphasizedAndContour)
	if len(f.edges) != 2 || len(f.keeps) != 1 {
		t.Error("no edges are uploaded and drawn")
	}
	f.full = true
	ol.Finish()
	r.DrawOutlines(ol, plain, render.EmphasizedAndContour)
	r.FlushFrame()
	if len(f.edges) != 2 || len(f.draws) != 3 || !slices.Equal(f.draws[2].verts, sent.verts) {
		t.Error("edges the card has no room for are not sent")
	}
}

// In perspective a line along the camera's axis runs across the screen, away
// from its middle, and its width is square to that.
func TestLineAlongTheAxisInPerspective(t *testing.T) {
	t.Parallel()
	r, _ := newTest()
	cam := testCamera()
	cam.Tangent = 0.001
	cam.Offset = geom.Vector{X: 1}
	r.SetCamera(cam)
	a, b := geom.Vector{X: 19, Y: 0}, geom.Vector{X: 19, Y: 0, Z: 50}
	if _, abn := r.lineBasis(a, b, 2); math.Abs(math.Abs(abn.Y)-1) > 1e-9 || math.Abs(abn.X) > 1e-9 || math.Abs(abn.Z) > 1e-9 {
		t.Errorf("a line along X on the screen is widened along %v", abn)
	}
}
