//go:build cgo && !nogl

package gl

import (
	"slices"
	"unsafe"

	glapi "github.com/go-gl/gl/v2.1/gl"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A solid's finished edges (srf.SOutlineList.Finish) are kept on the card as
// its mesh is (buffers.go). Which of them are drawn depends on the view, an
// edge being on the contour where one of its faces is toward the viewer and
// the other away, so the program that draws them asks that of each, as
// srf.SOutline.IsVisible does, and puts those not drawn out of the view: a
// frame sends no lines and looks at none, and they are drawn in their order,
// which the blending of smooth lines shows. Dashed, waved and wide lines are
// drawn one by one in the renderer.

// outlineVertex is an end of an edge as the buffer holds it.
type outlineVertex struct {
	at [3]float32
	// left has the edge's tag, 1 or 0, after its left normal.
	left  [4]float32
	right [3]float32
}

// The places of the attributes, which are none that a driver may give the
// arrays of the fixed function: NVIDIA's has the vertex at 0, the normal at
// 2 and the colour at 3.
const (
	outlineLeft  = 6
	outlineRight = 7
)

// The normals are unit vectors, whose products in single precision are wrong
// by a third of eps at most. drawAs is render.DrawOutlinesAs.
const outlineVertexShader = `#version 120
attribute vec4 left;
attribute vec3 right;
uniform vec3 projDir;
uniform float eps;
uniform int drawAs;
void main() {
	float l = dot(left.xyz, projDir);
	float r = dot(right, projDir);
	bool contour = (l > -eps) == (r < eps) || (r > -eps) == (l < eps);
	bool tagged = left.w != 0.0;
	bool drawn = contour;
	if (drawAs == 0) drawn = contour || tagged;
	if (drawAs == 1) drawn = !contour && tagged;
	gl_ClipVertex = gl_ModelViewMatrix * gl_Vertex;
	gl_Position = drawn ? ftransform() : vec4(0.0, 0.0, 2.0, 1.0);
}
`

const outlineFragmentShader = `#version 120
uniform vec4 color;
void main() { gl_FragColor = color; }
`

// outlineBuffers are the edges kept, and the program that draws them.
type outlineBuffers struct {
	kept    cardBuffers[int32] // about each, how many vertices it has
	program shaderProgram
	// seen is the mark of the last list drawn that was not kept, and frame
	// the frame it was drawn in.
	seen  *srf.Mark
	frame uint64
	// verts is where a list's vertices are put together.
	verts []outlineVertex
}

// outlineBufferOf is the buffer of the edges ol, made in the second frame
// that draws them, or nil in the first, or where they are not finished or
// the card has no room for them. A drag makes the edges again each frame,
// and to fill a buffer drawn from once takes longer than to send them.
func (r *Renderer) outlineBufferOf(ol *srf.SOutlineList) *cardBuffer[int32] {
	mark := ol.Mark()
	if mark == nil {
		return nil
	}
	b := &r.outlines
	if k := b.kept.find(mark); k != nil {
		return k
	}
	if b.seen != mark {
		b.seen, b.frame = mark, r.frame
	}
	if b.frame == r.frame {
		return nil
	}
	b.verts = slices.Grow(b.verts[:0], 2*len(ol.Outlines))
	for i := range ol.Outlines {
		o := &ol.Outlines[i]
		if o.A.Equals(o.B) {
			continue
		}
		nl, tag := float32s(o.NL), float32(0)
		if o.Tag != 0 {
			tag = 1
		}
		v := outlineVertex{at: float32s(o.A), left: [4]float32{nl[0], nl[1], nl[2], tag}, right: float32s(o.NR)}
		b.verts = append(b.verts, v)
		v.at = float32s(o.B)
		b.verts = append(b.verts, v)
	}
	if len(b.verts) == 0 {
		return nil
	}
	return addBuffer(&b.kept, mark, b.verts, int32(len(b.verts)))
}

// drawKeptOutlines draws the edges drawAs picks from their buffer, looking
// along projDir, in a stroke of plain lines, and reports false when they are
// not kept or the program can't be had.
func (r *Renderer) drawKeptOutlines(ol *srf.SOutlineList, hcs render.HStroke, drawAs render.DrawOutlinesAs, projDir geom.Vector) bool {
	p := &r.outlines.program
	if !p.made {
		p.make(outlineVertexShader, outlineFragmentShader,
			map[string]uint32{"left": outlineLeft, "right": outlineRight},
			"projDir", "eps", "drawAs", "color")
	}
	if p.err != nil {
		return false
	}
	k := r.outlineBufferOf(ol)
	if k == nil {
		return false
	}
	c := r.selectStroke(hcs).Color
	r.unSelectPrimitive()
	glapi.UseProgram(p.id)
	glapi.Uniform3f(p.loc["projDir"], float32(projDir.X), float32(projDir.Y), float32(projDir.Z))
	glapi.Uniform1f(p.loc["eps"], geom.LengthEps)
	glapi.Uniform1i(p.loc["drawAs"], int32(drawAs))
	glapi.Uniform4f(p.loc["color"], c.RedF(), c.GreenF(), c.BlueF(), c.AlphaF())

	const stride = int32(unsafe.Sizeof(outlineVertex{}))
	glapi.BindBuffer(glapi.ARRAY_BUFFER, k.id)
	// It turns the batch's other arrays off, whose pointers are the
	// renderer's own memory and may be short of these vertices.
	glapi.InterleavedArrays(glapi.V3F, stride, nil)
	glapi.VertexAttribPointerWithOffset(outlineLeft, 4, glapi.FLOAT, false, stride, unsafe.Offsetof(outlineVertex{}.left))
	glapi.VertexAttribPointerWithOffset(outlineRight, 3, glapi.FLOAT, false, stride, unsafe.Offsetof(outlineVertex{}.right))
	places := [2]uint32{outlineLeft, outlineRight}
	for _, at := range places {
		glapi.EnableVertexAttribArray(at)
	}
	glapi.DrawArrays(glapi.LINES, 0, k.about)
	for _, at := range places {
		glapi.DisableVertexAttribArray(at)
	}
	r.doneBuffer()
	glapi.UseProgram(0)
	return true
}
