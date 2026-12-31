//go:build cgo && !nogl

package gl

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/srf"
)

// edgedRod is a rod of n sides on a box, and their edges: those of the box
// and the rod's ends tagged, those along the rod not, which show only on its
// contour. An edge of no length is among them.
func edgedRod(n int) (*srf.SMesh, *srf.SOutlineList) {
	m := box(geom.Vector{X: -9, Y: -9, Z: -9}, geom.Vector{X: 9, Y: 9, Z: -5}, blue)
	at := func(i int, z float64) geom.Vector {
		s, c := math.Sincos(2 * math.Pi * float64(i%n) / float64(n))
		return geom.Vector{X: 6 * c, Y: 6 * s, Z: z}
	}
	for i := range n {
		a, b, c, d := at(i, -5), at(i+1, -5), at(i+1, 9), at(i, 9)
		wall, top := srf.STriMeta{Face: 20, RGBA: green}, srf.STriMeta{Face: 21, RGBA: green}
		m.AddTriangle3(wall, a, b, c)
		m.AddTriangle3(wall, a, c, d)
		m.AddTriangle3(top, geom.Vector{Z: 9}, d, c)
	}
	var ol srf.SOutlineList
	m.MakeOutlinesInto(&ol, srf.EdgeSharpOrFace)
	ol.AddEdge(geom.Vector{Z: 9}, geom.Vector{Z: 9}, geom.Vector{X: 1}, geom.Vector{Y: 1}, 1)
	return m, &ol
}

// drawEdged draws the mesh and its edges as drawAs asks in the stroke s, cut
// by a plane if asked, and something through the batch before and after.
func drawEdged(r *Renderer, cam render.Camera, m *srf.SMesh, ol *srf.SOutlineList, s render.Stroke, drawAs render.DrawOutlinesAs, cut bool) *image.RGBA {
	r.SetLighting(lighting())
	r.SetCamera(cam)
	r.StartFrame()
	line := r.InternStroke(render.Stroke{Layer: render.LayerFront, Color: red, Width: 1, Unit: render.UnitPX})
	if cut {
		keep := srf.HalfSpace{N: geom.Vector{X: 1, Y: 2, Z: 3}.WithMagnitude(1), D: 3}
		r.SetClipPlane(&keep)
	}
	r.DrawMesh(m, r.InternFill(render.Fill{}), 0)
	r.DrawLine(geom.Vector{X: -14, Y: 12}, geom.Vector{X: 14, Y: 12}, line)
	r.DrawOutlines(ol, r.InternStroke(s), drawAs)
	r.DrawLine(geom.Vector{X: -14, Y: -12}, geom.Vector{X: 14, Y: -12}, line)
	r.DrawMesh(box(geom.Vector{X: 10, Y: 10}, geom.Vector{X: 12, Y: 12, Z: 2}, white), r.InternFill(render.Fill{}), 0)
	r.SetClipPlane(nil)
	r.FinishFrame()
	return r.ReadFrame()
}

// Finished edges, kept on the card, are drawn as the same edges sent with
// the frame are, to the pixel, but for one here and there where the software
// GL rounds a depth the other way: whichever are asked for, in each stroke,
// before and behind the solid, cut by a plane, and looking along its faces,
// where rounding would tell first.
func TestKeptOutlinesLookTheSame(t *testing.T) {
	g := newGL(t)
	m, sent := edgedRod(48)
	kept := &srf.SOutlineList{Outlines: sent.Outlines}
	kept.Finish()
	views := map[string]render.Camera{"iso": isoCamera()}
	for name, turn := range map[string][2]geom.Vector{
		"front":  {{X: 1}, {Z: 1}},
		"top":    {{X: 1}, {Y: 1}},
		"turned": {{X: math.Cos(0.3), Y: math.Sin(0.3)}, {Z: 1}},
	} {
		c := isoCamera()
		c.ProjRight, c.ProjUp = turn[0], turn[1]
		views[name] = c
	}
	persp := isoCamera()
	// All of the solid is well before the eye: where it reaches the eye, the
	// last bits of a coordinate move pixels, by the driver's rounding.
	persp.Tangent = 0.002
	views["perspective"] = persp
	strokes := map[string]render.Stroke{
		"thin":   {ZIndex: 1, Color: white, Width: 1, Unit: render.UnitPX},
		"clear":  {ZIndex: 1, Color: white.WithAlpha(120), Width: 3, Unit: render.UnitPX},
		"behind": {Layer: render.LayerOccluded, Color: red, Width: 1, Unit: render.UnitPX},
		"wide":   {ZIndex: 1, Color: white, Width: 5, Unit: render.UnitPX},
		"dashed": {ZIndex: 1, Color: white, Width: 1, Unit: render.UnitPX, StipplePattern: core.StippleDash, StippleScale: 4},
	}
	none := drawEdged(g, views["iso"], m, &srf.SOutlineList{}, strokes["thin"], 0, false)
	for view, cam := range views {
		for name, s := range strokes {
			for _, as := range []render.DrawOutlinesAs{render.EmphasizedAndContour, render.EmphasizedWithoutContour, render.ContourOnly} {
				for _, cut := range []bool{false, true} {
					what := fmt.Sprintf("%s, %s, as %d, cut %v", view, name, as, cut)
					want := drawEdged(g, cam, m, sent, s, as, cut)
					// macOS's software renderer has drawn the same calls in two ways,
					// which says nothing of the kept edges.
					if n := diff(drawEdged(g, cam, m, sent, s, as, cut), want, 0); n > 2 {
						t.Logf("%s: not compared, %d pixels differ between two frames of the same calls", what, n)
						continue
					}
					drawEdged(g, cam, m, kept, s, as, cut)
					got := drawEdged(g, cam, m, kept, s, as, cut)
					// Edges lie on the faces they border, and in perspective macOS's
					// software renderer rounds the depths of the program's lines and
					// of those sent apart: up to 14 pixels, not the same ones each
					// run. A wrong choice of edges is 250 or more.
					limit := 2
					if cam.Tangent != 0 {
						limit = 40
					}
					if n := diff(got, want, 0); n > limit {
						dump(t, "kept", got)
						dump(t, "sent", want)
						t.Errorf("%s: %d pixels differ", what, n)
					}
					if view == "iso" && !cut && bytes.Equal(got.Pix, none.Pix) {
						t.Errorf("%s: no edge is drawn", what)
					}
				}
			}
		}
	}
	if n := len(g.outlines.kept); n != 1 {
		t.Errorf("%d lists of edges kept, of one finished", n)
	}
	if err := g.outlines.program.err; err != nil {
		t.Error(err)
	}
	if n := g.lastErr; n != 0 {
		t.Errorf("GL error %#x", n)
	}
}

// Edges made again in the same place are drawn as they are now, none are
// drawn of a list with none, and no more than keptBuffers are kept.
func TestKeptOutlinesChange(t *testing.T) {
	g := newGL(t)
	s := render.Stroke{ZIndex: 1, Color: white, Width: 1, Unit: render.UnitPX}
	ol := &srf.SOutlineList{}
	for i := range 2 * keptBuffers {
		m := box(geom.Vector{X: float64(-8 + i), Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, blue)
		ol.Clear()
		m.MakeOutlinesInto(ol, srf.EdgeSharp)
		sent := &srf.SOutlineList{Outlines: append([]srf.SOutline(nil), ol.Outlines...)}
		ol.Finish()
		want := drawEdged(g, isoCamera(), m, sent, s, render.EmphasizedAndContour, false)
		for frame := range 3 {
			got := drawEdged(g, isoCamera(), m, ol, s, render.EmphasizedAndContour, false)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("made again %d times, frame %d: %d pixels are of other edges", i, frame, diff(got, want, 0))
			}
			// The first frame sends them.
			if n := len(g.outlines.kept); n != min(i+min(frame, 1), keptBuffers) {
				t.Errorf("made again %d times, frame %d: %d lists kept", i, frame, n)
			}
		}
	}
	m := box(geom.Vector{}, geom.Vector{X: 8, Y: 8, Z: 8}, blue)
	empty := &srf.SOutlineList{}
	want := drawEdged(g, isoCamera(), m, empty, s, render.EmphasizedAndContour, false)
	empty.Finish()
	for range 2 {
		if got := drawEdged(g, isoCamera(), m, empty, s, render.EmphasizedAndContour, false); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("of no edges, %d pixels are drawn", diff(got, want, 0))
		}
	}
}
