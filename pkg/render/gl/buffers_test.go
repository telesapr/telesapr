//go:build cgo && !nogl

package gl

import (
	"bytes"
	"image"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// manyColored is boxes in a row, of colours and faces that alternate, the
// last of them seen through and with a normal at each vertex.
func manyColored() *srf.SMesh {
	var m srf.SMesh
	for i, c := range []core.RGBA{red, green, green, blue, white.WithAlpha(120)} {
		x := float64(6*i - 14)
		b := box(geom.Vector{X: x, Y: -4, Z: -4}, geom.Vector{X: x + 5, Y: 4, Z: 4}, c)
		for _, tr := range b.Triangles {
			tr.Meta.Face += srf.FaceID(i)
			if i == 4 {
				n := tr.Normal().WithMagnitude(1)
				tr.NA, tr.NB, tr.NC = n.Plus(geom.Vector{Z: 0.4}), n, n.Plus(geom.Vector{X: 0.4})
			}
			m.AddTriangle(tr)
		}
	}
	return &m
}

// drawKept draws the mesh with its front, back and picked faces filled as
// asked, and something through the batch before and after each.
func drawKept(r *Renderer, m *srf.SMesh, shaded bool, front core.RGBA, back *core.RGBA, faces []uint32) *image.RGBA {
	l := lighting()
	l.Shaded = shaded
	r.SetLighting(l)
	r.SetCamera(isoCamera())
	r.SetMaterials(func(face uint32) render.Material {
		return render.Materials[render.MaterialNames[int(face)%len(render.MaterialNames)]]
	})
	r.StartFrame()
	line := r.InternStroke(render.Stroke{Layer: render.LayerFront, Color: red, Width: 1, Unit: render.UnitPX})
	quad := r.InternFill(render.Fill{Layer: render.LayerBack, Color: green})
	r.DrawLine(geom.Vector{X: -14, Y: 12}, geom.Vector{X: 14, Y: 12}, line)
	keep := srf.HalfSpace{N: geom.Vector{Z: 1}, D: 2}
	r.SetClipPlane(&keep)
	hf, hb := r.InternFill(render.Fill{Color: front}), render.HFill(0)
	if back != nil {
		hb = r.InternFill(render.Fill{Color: *back})
	}
	r.DrawMesh(m, hf, hb)
	r.SetClipPlane(nil)
	r.DrawQuad(geom.Vector{X: -16, Y: 6}, geom.Vector{X: -10, Y: 6}, geom.Vector{X: -10, Y: 12}, geom.Vector{X: -16, Y: 12}, quad)
	r.DrawFaces(m, faces, r.InternFill(render.Fill{ZIndex: 1, Color: blue, Pattern: render.FillCheckeredB}))
	r.DrawLine(geom.Vector{X: -14, Y: -12}, geom.Vector{X: 14, Y: -12}, line)
	r.FinishFrame()
	return r.ReadFrame()
}

// A finished mesh, kept on the card, is drawn as the same mesh sent with
// the frame is, to the pixel, the first time and the next.
func TestKeptMeshLooksTheSame(t *testing.T) {
	g := newGL(t)
	sent, kept := manyColored(), manyColored()
	kept.Finish()
	none, own := core.RGBA{}, red
	for _, c := range []struct {
		name  string
		front core.RGBA
		back  *core.RGBA
		faces []uint32
	}{
		{"own colours", none, nil, nil},
		{"own colours, red back", none, &own, []uint32{2, 7}},
		{"own colours both sides", none, &none, []uint32{1}},
		{"one colour", green, &green, []uint32{3, 4, 5}},
		{"one colour, own back", green, &none, []uint32{99}},
	} {
		for _, shaded := range []bool{false, true} {
			want := drawKept(g, sent, shaded, c.front, c.back, c.faces)
			if len(g.buffers.kept) > 1 {
				t.Fatalf("%d meshes kept, of one finished", len(g.buffers.kept))
			}
			for range 2 {
				if got := drawKept(g, kept, shaded, c.front, c.back, c.faces); !bytes.Equal(got.Pix, want.Pix) {
					dump(t, "kept", got)
					dump(t, "sent", want)
					t.Errorf("%s, shaded %v: %d pixels differ", c.name, shaded, diff(got, want, 0))
				}
			}
		}
	}
	if len(g.buffers.kept) != 1 {
		t.Errorf("%d meshes kept, want the one finished", len(g.buffers.kept))
	}
	if n := g.lastErr; n != 0 {
		t.Errorf("GL error %#x", n)
	}
}

// A mesh made again in the same place is drawn as it is now, and no more
// than keptBuffers are kept however many are drawn.
func TestKeptMeshChanges(t *testing.T) {
	g := newGL(t)
	m := &srf.SMesh{}
	for i := range 2 * keptBuffers {
		b := box(geom.Vector{X: float64(-8 + i), Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, []core.RGBA{red, green, blue}[i%3])
		m.Clear()
		m.Triangles = append(m.Triangles, b.Triangles...)
		m.Finish()
		got := drawKept(g, m, false, core.RGBA{}, nil, nil)
		if want := drawKept(g, b, false, core.RGBA{}, nil, nil); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("made again %d times, %d pixels are of another mesh", i, diff(got, want, 0))
		}
		if n := len(g.buffers.kept); n != min(i+1, keptBuffers) {
			t.Errorf("%d meshes kept after %d", n, i+1)
		}
	}
}
