//go:build cgo && !nogl

package tkgui

import (
	"image"
	"runtime"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/render/gl"
	"github.com/telesapr/telesapr/pkg/render/soft"
	"github.com/telesapr/telesapr/pkg/srf"
)

// square is a mesh of one square face, facing +z, of half-size h.
func square(h float64, color core.RGBA) *srf.SMesh {
	var m srf.SMesh
	meta := srf.STriMeta{Face: 1, RGBA: color}
	a, b := geom.Vector{X: -h, Y: -h}, geom.Vector{X: h, Y: -h}
	c, d := geom.Vector{X: h, Y: h}, geom.Vector{X: -h, Y: h}
	m.AddTriangle3(meta, a, b, c)
	m.AddTriangle3(meta, a, c, d)
	return &m
}

// drawFace draws the square, lit by ambient light alone so that it
// shows its own colour, centred in a frame of the window's size.
func drawFace(w *Window, r render.ViewportCanvas, color core.RGBA) {
	width, height := w.ContentSize()
	var c render.Camera
	c.LoadIdentity()
	c.Width, c.Height, c.PixelRatio, c.Scale = width, height, 1, 5
	r.SetLighting(render.Lighting{BackgroundColor: core.NewRGBA(0, 0, 0, 255), AmbientIntensity: 1})
	r.SetCamera(c)
	r.StartFrame()
	r.DrawMesh(square(10, color), r.InternFill(render.Fill{}), 0)
	r.FlushFrame()
	r.FinishFrame()
}

// A window drawing with GL renders frames, and a pixel read back from
// inside a face has the face's colour.
func TestGLWindowRendersFace(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := requireGUI(t)
	w := p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	w.SetMinContentSize(320, 240)
	red := core.NewRGBA(200, 30, 40, 255)

	var r render.ViewportCanvas
	renders := 0
	var centre [3]byte
	var vendor string
	w.Events().OnRender = func() {
		if r == nil {
			r = w.CreateRenderer(true)
		}
		drawFace(w, r, red)
		frame := r.ReadFrame()
		b := frame.Bounds()
		px := frame.RGBAAt(b.Dx()/2, b.Dy()/2)
		centre = [3]byte{px.R, px.G, px.B}
		w.PresentFrame(r)
		// Asked here, since quitting frees the context.
		vendor, _, _ = r.Ident()
		renders++
	}
	w.SetVisible(true)
	run(p,
		func() { w.Invalidate() },
		func() {
			// An expose over a GL frame makes it render again.
			w.canvas.blit()
		},
		func() {},
	)
	if _, ok := r.(*gl.Renderer); !ok {
		t.Fatalf("renderer %T, want OpenGL", r)
	}
	if renders < 2 {
		t.Errorf("%d renders, want one more after the expose", renders)
	}
	if centre != [3]byte{red.Red, red.Green, red.Blue} {
		t.Errorf("centre pixel %v, want the face colour %v", centre, red)
	}
	if vendor == "" {
		t.Error("no GL vendor")
	}
}

// Switching renderers drops the GL context and makes it again.
func TestGLWindowSwitchesRenderer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := requireGUI(t)
	w := p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	w.SetMinContentSize(200, 150)
	w.SetVisible(true)
	var kinds []string
	green := core.NewRGBA(30, 200, 40, 255)
	run(p,
		func() {
			for _, useGL := range []bool{true, false, true} {
				r := w.CreateRenderer(useGL)
				switch r.(type) {
				case *gl.Renderer:
					kinds = append(kinds, "gl")
				case *soft.Renderer:
					kinds = append(kinds, "soft")
					if w.canvas.glCtx != nil {
						t.Error("software renderer kept the GL context")
					}
				}
				drawFace(w, r, green)
				w.PresentFrame(r)
			}
		},
	)
	if len(kinds) != 3 || kinds[0] != "gl" || kinds[1] != "soft" || kinds[2] != "gl" {
		t.Errorf("renderers %v, want gl soft gl", kinds)
	}
}

// destroyRecorder is a GL context that notes, when it is destroyed,
// whether the window it draws on is still there.
type destroyRecorder struct {
	gl.WindowContext
	w         *Window
	destroyed int
	hadWindow bool
}

func (d *destroyRecorder) Destroy() {
	d.destroyed++
	// takigo clears the ID as it destroys the native window.
	d.hadWindow = d.w.canvas.Win.PlatformID != 0
	d.WindowContext.Destroy()
}

// Quitting frees each window's GL context, and does it before the
// window it draws on is destroyed.
func TestGLContextsFreedOnQuit(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := requireGUI(t)
	top := p.CreateWindow(platform.WindowToplevel, nil).(*Window)
	tool := p.CreateWindow(platform.WindowTool, top).(*Window)
	var recorders []*destroyRecorder
	for _, w := range []*Window{top, tool} {
		w.SetMinContentSize(200, 150)
		w.SetVisible(true)
	}
	run(p, func() {
		for _, w := range []*Window{top, tool} {
			r := w.CreateRenderer(true)
			if _, ok := r.(*gl.Renderer); !ok {
				t.Errorf("renderer %T, want OpenGL", r)
				continue
			}
			drawFace(w, r, core.NewRGBA(30, 200, 40, 255))
			w.PresentFrame(r)
			d := &destroyRecorder{WindowContext: w.canvas.glCtx, w: w}
			w.canvas.glCtx = d
			recorders = append(recorders, d)
		}
	})
	if len(recorders) != 2 {
		t.Fatalf("%d GL contexts, want 2", len(recorders))
	}
	for i, d := range recorders {
		if d.destroyed != 1 {
			t.Errorf("window %d: context destroyed %d times, want once", i, d.destroyed)
		} else if !d.hadWindow {
			t.Errorf("window %d: context destroyed after its window", i)
		}
	}
}

// The docked window draws with a GL context of its own beside the main
// window's, each its own frame, and leaving a place frees the one there.
func TestGLDockedWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := newDocked(t)
	colors := map[*Window]core.RGBA{d.main: core.NewRGBA(200, 30, 40, 255), d.tool: core.NewRGBA(30, 200, 40, 255)}
	renderers := map[*Window]render.ViewportCanvas{}
	for w, color := range colors {
		w.Events().OnRender = func() {
			if renderers[w] == nil {
				renderers[w] = w.CreateRenderer(true)
			}
			drawFace(w, renderers[w], color)
			w.PresentFrame(renderers[w])
		}
	}
	// What is on the screen in the middle of a window.
	shows := func(w *Window) bool {
		win := w.canvas.Win
		at := Spot{p: d.p, win: win, x: win.Width / 2, y: win.Height / 2}.Screen()
		img := d.p.ReadScreen(image.Rect(at.X, at.Y, at.X+1, at.Y+1))
		c := colors[w]
		return img != nil && [3]byte(img.Pix[:3]) == [3]byte{c.Red, c.Green, c.Blue}
	}
	both := func() bool { return shows(d.main) && shows(d.tool) }
	var rec *destroyRecorder
	runWaiting(t, d.p,
		step{d.show, func() bool { return d.fills(700) && both() }},
		step{func() {
			if _, ok := renderers[d.tool].(*gl.Renderer); !ok {
				t.Errorf("renderer %T, want OpenGL", renderers[d.tool])
				return
			}
			rec = &destroyRecorder{WindowContext: d.tool.canvas.glCtx, w: d.tool}
			d.tool.canvas.glCtx = rec
			d.main.SetDocked(d.tool, false)
			renderers[d.tool] = nil
			// Off the main window's middle.
			d.main.topWin.Display.Server.MoveWindow(d.tool.topWin.PlatformID, 850, 100)
		}, both},
		step{func() { d.main.SetDocked(d.tool, true); renderers[d.tool] = nil }, func() bool { return d.fills(700) && both() }},
	)
	if rec == nil || rec.destroyed != 1 || !rec.hadWindow {
		t.Errorf("the panel's context as it floated: %+v, want it destroyed once, before its window", rec)
	}
}
