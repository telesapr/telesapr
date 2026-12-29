# OpenGL contexts on each system

Refreshed 2026-12-29: finished meshes and their edges are kept on the card; the clip plane after a perspective view. 2026-11-23: `cgl` has an offscreen context.

`pkg/render/gl` draws with fixed-function GL 2.1 into a context it is given. The context comes
from `gl.NewWindowContext(id)`, which makes one on the toolkit window with the platform handle
`id` (`window.Window.PlatformID`: an X Window, an HWND, and on macOS takigo's own view ID, which cgl looks up among the application's views by their `windowID` property). It returns a
`gl.WindowContext`; any error, or a build without the backend, sends the window to the software
renderer (`pkg/render/soft`) with one log line.

| System | Package | Built with | Notes |
|---|---|---|---|
| Linux | `glx` | cgo, Xlib, libGL | second Xlib connection; has an offscreen context for tests |
| Windows | `wgl` | cgo and a C compiler (amd64 only in the release) | pixel format on the window's DC; a GDI generic format is refused, so a machine with no GL driver draws in software |
| macOS | `cgl` | cgo (takigo needs it there anyway) | `NSOpenGLContext`, legacy profile, in a view over the canvas view; a Retina-resolution surface, viewport scaled by `PixelRatio` |

A window's context is freed when its drawing area is destroyed, before the native window goes (`newCanvas`, `pkg/platform/tkgui/canvas.go`), and when the window changes to the software renderer. `TestGLContextsFreedOnQuit` checks the order on quit. Until 2026-12-19 a quit left the contexts to the end of the process; issue 1 reports a desktop that froze on every quit (Plasma 6.6 on Wayland, Intel i915), not reproduced here, so whether the order was the cause is not known.

Every backend has a stub for builds without cgo or with `-tags nogl`.

Open work is in ROADMAP "OpenGL leftovers". Neither window backend runs in CI: both were tried by hand on a real machine.

## Meshes and edges kept on the card

A mesh that is finished (`srf.SMesh.Finish`: a group's display, that with parts hidden or moved apart, the light theme's copy) is uploaded once to a vertex buffer (`buffers.go`), and drawn from it by runs of one colour, material or face. Whoever writes into such a mesh's triangles in place must finish it again, or the window goes on showing the old ones; emptying it, adding to it and the methods that sort or clean it take the mark away by themselves. Everything else goes through client-side arrays (`arrays.go`). Three meshes are kept, the last drawn; they go with the context.

The solid's edges (`srf.SOutlineList.Finish`, under the same rule) are kept likewise (`outlines.go`), from the second frame that draws them: a drag makes them anew each frame, and filling a buffer for one frame took longer than sending them. Which edges show depends on the view, so each has its two normals and its tag in the buffer, and a small program puts those that do not show out of the view, as `srf.SOutline.IsVisible` picks them. They keep their order, which the blending of smooth lines shows. Dashed and waved lines, and those over 3 pixels wide, are still picked and sent each frame, as are all of them where the program does not compile.

## The section view's clip plane

`SetClipPlane` is GL's `CLIP_PLANE0`, in the model's space. A shader program that draws what it cuts writes `gl_ClipVertex`, without which GL leaves open what is cut. Mesa (26.3, on a Radeon and in llvmpipe) puts the plane into the screen's space by the inverse of the projection, and seems to keep the last row of a perspective view's inverse for the parallel views after it, which were then cut in the wrong place until the program ended; `updateProjection` loads the identity before the matrix, which resets it (`TestClipPlaneAfterPerspective`, 2026-12-29).

## Offscreen contexts, and the GL tests

The renderer tests (`pkg/render/gl/renderer_test.go`) make their context through `offscreen`, which each system has in a file of its own (`offscreen_linux_test.go`, `offscreen_darwin_test.go`, `offscreen_other_test.go`) and which skips the test where no context can be made.

- Linux: `glx.NewOffscreen`, a pixel buffer on the X server (Xvfb in CI).
- macOS: `cgl.NewOffscreen`, plain CGL with no AppKit, no window and no main thread. It tries a legacy-profile pixel format with `kCGLPFAAccelerated` (offline GPUs allowed, since nothing is shown), then one with `kCGLPFARendererID` `kCGLRendererGenericFloatID`, Apple's software renderer, which is what a GitHub macOS runner without a GPU would give; `Context.Software` says which served. A context with no drawable has no default framebuffer, so the context makes a framebuffer object (RGBA8 colour, packed depth and stencil, EXT_framebuffer_object, which the legacy profile has) that stays bound. `ReadFrame` reads its colour attachment instead of the front or back buffer (`gl.Framebuffered`).
- Windows: `wgl.NewOffscreen` exists; no test uses it yet.

The macOS part was written on Linux and has never run: the nightly and Release workflows run `scripts/test-os.sh` on `macos-latest`, which includes `pkg/render/gl`, and the first run there shows whether the tests pass or skip.

