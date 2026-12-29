//go:build cgo && !nogl

package gl

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/render/soft"
	"github.com/telesapr/telesapr/pkg/res"
	"github.com/telesapr/telesapr/pkg/srf"
)

var (
	red   = core.NewRGBA(220, 40, 40, 255)
	green = core.NewRGBA(40, 200, 40, 255)
	blue  = core.NewRGBA(40, 80, 230, 255)
	white = core.NewRGBA(255, 255, 255, 255)
	black = core.NewRGBA(0, 0, 0, 255)
)

const width, height = 240, 180

// offscreenContext is what the tests need of an offscreen context.
type offscreenContext interface {
	Context
	Destroy()
}

// newGL makes a renderer on an offscreen context (offscreen, in the
// file of the system's backend), or skips the test where there is
// none. The calling test's goroutine stays on its thread, as GL
// wants.
func newGL(t *testing.T) *Renderer {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	ctx := offscreen(t, width, height)
	t.Cleanup(ctx.Destroy)
	r, err := New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return r.(*Renderer)
}

func isoCamera() render.Camera {
	var c render.Camera
	c.LoadIdentity()
	c.Width, c.Height, c.PixelRatio = width, height, 1
	c.Scale = 5
	c.ProjRight = geom.Vector{X: 0.7071, Y: -0.7071}
	c.ProjUp = geom.Vector{X: 0.4082, Y: 0.4082, Z: 0.8165}
	c.NormalizeProjectionVectors()
	return c
}

func lighting() render.Lighting {
	return render.Lighting{
		BackgroundColor:  black,
		AmbientIntensity: 0.3,
		LightIntensity:   [2]float64{1.0, 0.5},
		LightDirection:   [2]geom.Vector{{X: -1, Y: 1}, {X: 1}},
	}
}

// box is an axis-aligned box mesh, its faces outward and numbered.
func box(lo, hi geom.Vector, color core.RGBA) *srf.SMesh {
	var m srf.SMesh
	v := func(x, y, z int) geom.Vector {
		p := lo
		if x == 1 {
			p.X = hi.X
		}
		if y == 1 {
			p.Y = hi.Y
		}
		if z == 1 {
			p.Z = hi.Z
		}
		return p
	}
	quads := [][4][3]int{
		{{0, 0, 0}, {0, 1, 0}, {1, 1, 0}, {1, 0, 0}},
		{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}},
		{{0, 0, 0}, {1, 0, 0}, {1, 0, 1}, {0, 0, 1}},
		{{0, 1, 0}, {0, 1, 1}, {1, 1, 1}, {1, 1, 0}},
		{{0, 0, 0}, {0, 0, 1}, {0, 1, 1}, {0, 1, 0}},
		{{1, 0, 0}, {1, 1, 0}, {1, 1, 1}, {1, 0, 1}},
	}
	for i, q := range quads {
		meta := srf.STriMeta{Face: srf.FaceID(i + 1), RGBA: color}
		a, b, c, d := v(q[0][0], q[0][1], q[0][2]), v(q[1][0], q[1][1], q[1][2]),
			v(q[2][0], q[2][1], q[2][2]), v(q[3][0], q[3][1], q[3][2])
		m.AddTriangle3(meta, a, b, c)
		m.AddTriangle3(meta, a, c, d)
	}
	return &m
}

// scene draws a bit of everything a canvas can draw.
func scene(c render.ViewportCanvas) {
	c.SetLighting(lighting())
	c.SetCamera(isoCamera())
	c.StartFrame()

	front := c.InternFill(render.Fill{Layer: render.LayerNormal, Color: core.RGBA{}})
	// Cut by a plane, as the section view does: the near top corner of
	// the box is taken away, so its inside shows.
	keep := srf.HalfSpace{N: geom.Vector{X: 1, Y: 1, Z: 1}.WithMagnitude(1), D: 6}
	c.SetClipPlane(&keep)
	back := c.InternFill(render.Fill{Layer: render.LayerNormal, Color: red})
	c.DrawMesh(box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, blue), front, back)
	c.SetClipPlane(nil)

	thin := c.InternStroke(render.Stroke{Layer: render.LayerNormal, ZIndex: 1, Color: white, Width: 1, Unit: render.UnitPX})
	fat := c.InternStroke(render.Stroke{Layer: render.LayerFront, Color: red, Width: 6, Unit: render.UnitPX})
	dashed := c.InternStroke(render.Stroke{Layer: render.LayerFront, Color: green, Width: 2, Unit: render.UnitPX,
		StipplePattern: core.StippleDash, StippleScale: 4})
	c.DrawLine(geom.Vector{X: -8, Y: -8, Z: 8}, geom.Vector{X: 8, Y: -8, Z: 8}, thin)
	c.DrawLine(geom.Vector{X: -14, Y: 12}, geom.Vector{X: 14, Y: 12}, fat)
	c.DrawLine(geom.Vector{X: -14, Y: -14}, geom.Vector{X: 14, Y: -14}, dashed)

	var p srf.SPolygon
	p.Normal = geom.Vector{Z: 1}
	sq := func(r float64) {
		p.AddEmptyContour()
		sc := &p.Contours[len(p.Contours)-1]
		for _, xy := range [][2]float64{{-r, -r}, {r, -r}, {r, r}, {-r, r}, {-r, -r}} {
			sc.AddPoint(geom.Vector{X: xy[0] + 12, Y: xy[1] - 12, Z: 10})
		}
	}
	sq(4)
	sq(2)
	poly := c.InternFill(render.Fill{Layer: render.LayerFront, Color: green})
	c.DrawPolygon(&p, poly)
	checker := c.InternFill(render.Fill{Layer: render.LayerFront, Color: red, Pattern: render.FillCheckeredA})
	c.DrawQuad(geom.Vector{X: -16, Y: 6, Z: 10}, geom.Vector{X: -10, Y: 6, Z: 10},
		geom.Vector{X: -10, Y: 12, Z: 10}, geom.Vector{X: -16, Y: 12, Z: 10}, checker)
	c.FlushFrame()

	ui := render.CameraForPixels(*c.Camera())
	c.SetCamera(ui)
	u := &render.UICanvas{Canvas: c}
	u.DrawRect(10, 60, 10, 30, white.WithAlpha(128), white, 0)
	u.DrawBitmapText("GL", 20, 30, red, 0)
	c.FlushFrame()
	c.FinishFrame()
}

func newSoft() *soft.Renderer {
	r := soft.New()
	return r
}

// diff counts the pixels where a channel differs by more than tol.
func diff(a, b *image.RGBA, tol int) int {
	n := 0
	for i := 0; i+3 < len(a.Pix); i += 4 {
		for k := range 3 {
			d := int(a.Pix[i+k]) - int(b.Pix[i+k])
			if d > tol || d < -tol {
				n++
				break
			}
		}
	}
	return n
}

func dump(t *testing.T, name string, img *image.RGBA) {
	dir := os.Getenv("TELESAPR_GL_DUMP")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// scene2 draws the rest: outlines, edges, vector text, points, faces,
// the occluded, depth-only and back layers, the other checkerboard,
// and dotted lines, whose dots are points.
func scene2(c render.ViewportCanvas) {
	c.SetLighting(lighting())
	c.SetCamera(isoCamera())
	c.StartFrame()

	m := box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, green)
	c.DrawMesh(m, c.InternFill(render.Fill{Color: core.RGBA{}}), 0)
	selected := c.InternFill(render.Fill{ZIndex: 1, Color: blue, Pattern: render.FillCheckeredB})
	c.DrawFaces(m, []uint32{2, 6}, selected)

	var ol srf.SOutlineList
	m.MakeOutlinesInto(&ol, srf.EdgeSharp)
	edge := c.InternStroke(render.Stroke{ZIndex: 2, Color: white, Width: 1.5, Unit: render.UnitPX})
	for _, as := range []render.DrawOutlinesAs{render.EmphasizedAndContour, render.EmphasizedWithoutContour, render.ContourOnly} {
		c.DrawOutlines(&ol, edge, as)
	}
	hidden := c.InternStroke(render.Stroke{Layer: render.LayerOccluded, Color: red, Width: 1, Unit: render.UnitPX,
		StipplePattern: core.StippleDot, StippleScale: 3})
	c.DrawOutlines(&ol, hidden, render.EmphasizedAndContour)

	var el srf.SEdgeList
	el.AddEdge(geom.Vector{X: -16, Y: -16}, geom.Vector{X: -16, Y: 16}, 0, 0, 0)
	el.AddEdge(geom.Vector{X: -16, Y: 16}, geom.Vector{X: 16, Y: 16}, 0, 0, 0)
	dots := c.InternStroke(render.Stroke{Layer: render.LayerFront, Color: red, Width: 6, Unit: render.UnitPX,
		StipplePattern: core.StippleDashDot, StippleScale: 5})
	c.DrawEdges(&el, dots)
	if c.DrawBeziers(&srf.SBezierList{}, dots) {
		panic("the renderer says it drew curves")
	}

	text := c.InternStroke(render.Stroke{Layer: render.LayerFront, Color: white, Width: 1, Unit: render.UnitPX})
	c.DrawVectorText("section", 3, geom.Vector{X: -14, Y: -14, Z: 12}, geom.Vector{X: 1}, geom.Vector{Y: 1}, text)
	point := c.InternStroke(render.Stroke{Layer: render.LayerFront, Color: red, Width: 7, Unit: render.UnitPX})
	c.DrawPoint(geom.Vector{X: 14, Y: -14, Z: 12}, point)

	// Depth only: it hides the line behind it but shows nothing.
	depth := c.InternFill(render.Fill{Layer: render.LayerDepthOnly, Color: white})
	c.DrawQuad(geom.Vector{X: 10, Y: 6, Z: 20}, geom.Vector{X: 16, Y: 6, Z: 20},
		geom.Vector{X: 16, Y: 12, Z: 20}, geom.Vector{X: 10, Y: 12, Z: 20}, depth)
	c.DrawLine(geom.Vector{X: 8, Y: 9, Z: 15}, geom.Vector{X: 18, Y: 9, Z: 15}, edge)
	back := c.InternFill(render.Fill{Layer: render.LayerBack, Color: core.NewRGBA(50, 50, 50, 255)})
	c.DrawQuad(geom.Vector{X: -20, Y: -20}, geom.Vector{X: -20, Y: -12},
		geom.Vector{X: -12, Y: -12}, geom.Vector{X: -12, Y: -20}, back)
	c.FlushFrame()
	c.FinishFrame()
}

// The GL renderer follows the software one: the same scene differs
// only in a few pixels, at antialiased line edges and triangle seams.
func TestMatchesSoftware(t *testing.T) {
	for i, draw := range []func(render.ViewportCanvas){scene, scene2} {
		g := newGL(t)
		draw(g)
		got := g.ReadFrame()
		s := newSoft()
		draw(s)
		want := s.ReadFrame()
		if got.Bounds() != want.Bounds() {
			t.Fatalf("bounds %v, software %v", got.Bounds(), want.Bounds())
		}
		dump(t, fmt.Sprintf("gl%d", i+1), got)
		dump(t, fmt.Sprintf("soft%d", i+1), want)
		n := diff(got, want, 24)
		t.Logf("scene %d: %d of %d pixels differ", i+1, n, width*height)
		if n > width*height/50 {
			t.Errorf("scene %d: %d of %d pixels differ from the software renderer", i+1, n, width*height)
		}
		g.Clear()
		if g.CreateBatch() != nil {
			t.Error("the GL 1 renderer batches")
		}
	}
}

func TestFaceColour(t *testing.T) {
	g := newGL(t)
	g.SetLighting(render.Lighting{BackgroundColor: black, AmbientIntensity: 1})
	c := isoCamera()
	c.ProjRight, c.ProjUp = geom.Vector{X: 1}, geom.Vector{Y: 1}
	g.SetCamera(c)
	g.StartFrame()
	hcf := g.InternFill(render.Fill{Color: core.RGBA{}})
	g.DrawMesh(box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, red), hcf, 0)
	g.FinishFrame()
	img := g.ReadFrame()
	px := img.RGBAAt(width/2, height/2)
	// Ambient light only, of intensity one: the face shows its colour.
	if d := int(px.R) - int(red.Red); d < -2 || d > 2 || px.G > red.Green+2 || px.B > red.Blue+2 {
		t.Errorf("centre pixel %v, want the face colour %v", px, red)
	}
	if bg := img.RGBAAt(2, 2); bg.R != 0 || bg.G != 0 || bg.B != 0 || bg.A != 255 {
		t.Errorf("corner pixel %v, want the opaque background", bg)
	}
	if v, r, ver := g.Ident(); v == "" || r == "" || ver == "" {
		t.Errorf("ident %q %q %q", v, r, ver)
	}
}

// A pixmap drawn, changed and invalidated is uploaded again.
func TestInvalidatePixmap(t *testing.T) {
	g := newGL(t)
	g.SetLighting(lighting())
	g.SetCamera(render.CameraForPixels(isoCamera()))
	pm := res.NewPixmap(res.FormatRGBA, 4, 4)
	set := func(c core.RGBA) {
		for i := 0; i+3 < len(pm.Data); i += 4 {
			pm.Data[i], pm.Data[i+1], pm.Data[i+2], pm.Data[i+3] = c.Red, c.Green, c.Blue, 255
		}
	}
	u := &render.UICanvas{Canvas: g}
	for _, c := range []core.RGBA{red, green} {
		set(c)
		g.InvalidatePixmap(pm)
		g.StartFrame()
		u.DrawPixmap(pm, 0, 0, 0)
		g.FinishFrame()
		px := g.ReadFrame().RGBAAt(1, height-2)
		if px.R != c.Red || px.G != c.Green || px.B != c.Blue {
			t.Errorf("pixmap pixel %v, want %v", px, c)
		}
	}
}

// shadedScene draws boxes of three materials lit Shaded (roadmap 19.1,
// 19.2).
func shadedScene(c render.ViewportCanvas) {
	l := lighting()
	l.Shaded = true
	c.SetLighting(l)
	c.SetCamera(isoCamera())
	if mc, ok := c.(render.MaterialCanvas); ok {
		mc.SetMaterials(func(face uint32) render.Material {
			return render.Materials[render.MaterialNames[int(face)%len(render.MaterialNames)]]
		})
	}
	c.StartFrame()
	front := c.InternFill(render.Fill{Color: core.RGBA{}})
	c.DrawMesh(box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, green), front, 0)
	c.FinishFrame()
}

// The GL program lights each pixel as the software renderer lights
// each vertex: on flat faces seen without perspective they are the
// same, and the shaded box differs from the one lit by the fixed
// function.
func TestShadedMatchesSoftware(t *testing.T) {
	g := newGL(t)
	shadedScene(g)
	got := g.ReadFrame()
	s := newSoft()
	shadedScene(s)
	want := s.ReadFrame()
	dump(t, "gl-shaded", got)
	dump(t, "soft-shaded", want)
	if n := diff(got, want, 8); n > width*height/100 {
		t.Errorf("%d of %d pixels differ from the software renderer", n, width*height)
	}
	plain := newSoft()
	plain.SetLighting(lighting())
	plain.SetCamera(isoCamera())
	plain.StartFrame()
	plain.DrawMesh(box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, green),
		plain.InternFill(render.Fill{Color: core.RGBA{}}), 0)
	plain.FinishFrame()
	if n := diff(want, plain.ReadFrame(), 8); n == 0 {
		t.Error("shaded and fixed-function lighting are the same")
	}
}

// A view is cut by the plane in the same place whatever view was drawn
// before it, a perspective one too, whose projection Mesa kept a part of.
func TestClipPlaneAfterPerspective(t *testing.T) {
	g := newGL(t)
	m := box(geom.Vector{X: -8, Y: -8, Z: -8}, geom.Vector{X: 8, Y: 8, Z: 8}, blue)
	draw := func(r render.ViewportCanvas, cam render.Camera, shaded bool) *image.RGBA {
		l := lighting()
		l.Shaded = shaded
		r.SetLighting(l)
		r.SetCamera(cam)
		r.StartFrame()
		keep := srf.HalfSpace{N: geom.Vector{X: 1, Y: 2, Z: 3}.WithMagnitude(1), D: 3}
		r.SetClipPlane(&keep)
		r.DrawMesh(m, r.InternFill(render.Fill{}), 0)
		r.SetClipPlane(nil)
		r.FinishFrame()
		return r.ReadFrame()
	}
	parallel, perspective := isoCamera(), isoCamera()
	perspective.Tangent = 0.02
	for _, shaded := range []bool{false, true} {
		first := draw(g, parallel, shaded)
		if n := diff(first, draw(soft.New(), parallel, shaded), 60); n > 60 {
			t.Errorf("shaded %v: %d pixels differ from the software renderer's", shaded, n)
		}
		draw(g, perspective, shaded)
		if n := diff(draw(g, parallel, shaded), first, 0); n != 0 {
			t.Errorf("shaded %v: %d pixels differ after a perspective view", shaded, n)
		}
	}
}
