package webgl

import (
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/res"
)

// scene is what a run of triangles is drawn under besides its pipe: the
// projection, the lights and the clip plane. It changes a few times a
// frame, so the device compares it with the last it applied.
type scene struct {
	mvp [16]float32

	// lightDir are the directions toward the lights in model space,
	// unit length; lightI their intensities, 0 for a light that is off.
	lightDir [2][3]float32
	lightI   [2]float32
	ambient  float32
	// view points toward the viewer and up is the camera's up, both
	// unit length, for the shaded lighting.
	view, up [3]float32

	// clip keeps what has clip . (x, y, z, 1) >= 0 when clipOn.
	clip   [4]float32
	clipOn bool
}

// drawCall is one run of triangles to draw.
type drawCall struct {
	verts []float32 // vertexFloats each, three to a triangle
	pipe  pipe
	scene scene
}

// meshCall is runs of a kept mesh's triangles to draw (kept.go).
type meshCall struct {
	buffer int
	runs   []vertexRun
	// own says each triangle has its own colour, and not color.
	own   bool
	color [4]float32
	pipe  pipe
	scene scene
}

// edgeCall is n kept edges to draw, those that drawAs picks looking along
// projDir, as lines halfWidth to either side in the model's units.
type edgeCall struct {
	buffer, n int
	color     [4]float32
	projDir   [3]float32
	// offset and perspective give the line of sight at a point p, which is
	// projDir less perspective times p + offset (Renderer.sight).
	offset      [3]float32
	perspective float32
	drawAs      render.DrawOutlinesAs
	halfWidth   float32
	pipe        pipe
	scene       scene
}

// device draws what the renderer builds. The WebGL one is in
// device_js.go; the tests' records the calls.
type device interface {
	// resize sets the size of the drawing buffer and the viewport, in
	// device pixels.
	resize(width, height int)
	// clear fills the colour buffer with color, if colorToo, and the
	// depth buffer with the far plane.
	clear(color [4]float32, colorToo bool)
	// draw draws a run. The device must not keep c.verts.
	draw(c *drawCall)
	// keep uploads data, which l says the layout of, to a buffer that stays on the
	// card: to the buffer id, which held the same layout, or to a new one
	// for 0. It gives the buffer's id, or 0 where the card has no room.
	keep(id int, data []byte, l layout) int
	drawMesh(c *meshCall)
	drawEdges(c *edgeCall)
	// invalidate drops the texture made of pm.
	invalidate(pm *res.Pixmap)
	// read is the frame drawn so far as RGBA, the bottom row first.
	read() (pix []byte, width, height int)
	ident() (vendor, renderer, version string)
	flush()
	finish()
	close()
}
