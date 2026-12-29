# Running in the browser

Refreshed 2026-12-29: the solid kept on the graphics card. Refreshed 2026-12-25: autosave of a drawing without a file, files shared by tabs, and copy and paste between them. Refreshed 2026-12-14: the module's size measured again ("Size"). Refreshed 2026-11-03 at c4e18d1a; regeneration progress, keys, save and Exit 2026-11-04. This note took in `browser-wasm-spike.md`, the spike's results
and plan (2026-10-21 to 10-29); the old text is `git show c4e18d1a:doc/dev-notes/browser-wasm-spike.md`.

The editor builds for `GOOS=js GOARCH=wasm` (`cmd/telesapr-web`, landed 7907a288) on its own
platform, `pkg/platform/web`, drawing with `pkg/render/webgl`. The site's "Try in browser" page
(`site/try.html`) runs it from `site/app`, which `scripts/deploy-site.sh` fills from `bin/web`.

## Build and run

    make wasm                                  # scripts/wasm-build.sh bin/web
    scripts/wasm-serve.py bin/web 8080         # then open http://localhost:8080/

`?model=<url>` opens a model once the editor is up. The program is about 45 MB after `wasm-opt`
(binaryen, used when on PATH or in `$WASM_OPT`). No compressed copy is written: SourceForge's
project web ignores `.htaccess` and could not send one, and the Cloudflare in front of it
compresses the `.wasm` with brotli, to about 11 MB. `scripts/wasm-serve.py` sends it uncompressed.

Everything but `cmd/telesapr` and `pkg/platform/tkgui` (through takigo) builds for js/wasm with no
build tag; `pkg/render/gl` keeps out by its `cgo && !nogl` tag. Output (saves, exports,
thumbnails) is byte-identical to the native build's: wasm has IEEE doubles, and `math.FMA` is
software there with the same results.

## How it is put together

- `pkg/platform/web` is a `platform.Platform`. A Go function called from JavaScript that blocks
  deadlocks the page, so JavaScript events only enqueue work, and one goroutine (`Platform.Run`)
  runs `pkg/ui`. A modal dialog or popup menu (`runModal`) runs the same queue in a nested loop
  until the page answers, so `RunModal` keeps its synchronous shape. Timers are `time.AfterFunc`
  posting to the queue; `PostToLoop` is the queue's `post`.
- The DOM is `web.js` and `web.css`, embedded in the package. Pure logic (`queue.go`, `keys.go`,
  `mouse.go`, `scroll.go`, `settings.go`, `filters.go`) builds natively and is tested there; the
  rest is `js && wasm`.
- Drawing: WebGL 2 where the page has it, else the software renderer (also when `UseOpenGL` is
  off). Without GPU access WebGL runs in the browser's software rasteriser and is slow.
- The solid drawn stays on the card (`pkg/render/webgl/kept.go`, 2026-12-29), by the marks the
  desktop's renderer keeps it by (`opengl-backends.md`, "Meshes and edges kept on the card"): the
  mesh in a vertex buffer, 28 bytes a corner; the edges in a texture, four texels each, from which a
  program of their own picks those that show and makes each a line of the stroke's width, since
  WebGL has no wide lines. An instance for each edge did the same, but took Chrome with no graphics
  card 372 ms a frame of a pen cap, where sending everything took 76; from the texture it is 74.
  Both are uploaded in the first frame that draws them, as that is less than sending them once.
  Dashed and waved lines, and those over 3 pixels wide, are sent.
- Compared in headless Chrome with a Radeon (`--use-angle=gl --enable-gpu`) and in SwiftShader: the
  same solid drawn finished and not finished, straight and turned, Shaded, cut, with hidden edges and
  contours and in perspective, on a pen cap and the rover. With the card at most 9 pixels of 2
  million differ, in Firefox on the pen cap at most 4; the editor's own page, a bolt opened, turned, hovered and selected, shows the same
  pixels before and after.
- Files: `memfs.js` is the file system Go's `os` sees (Go's js port calls `globalThis.fs` in the
  shape of node's callback API), so loading, links, exports and autosave need no browser code.
  What is under `/home/` is kept in IndexedDB. Each tab has the files in a memory of its own; what
  one stores it tells the others over a `BroadcastChannel`, with the time it was written. Open takes a file (`<input type=file>` or a drop)
  into `/home/user`; a save dialog writes there and offers the file as a download; Ctrl+S writes
  `/home/user` only. The **Files** button lists, downloads and deletes what is stored.
- Autosave is `pkg/ui`'s own (`Application.AutosaveDir`, `pkg/internal/leftover`), in
  `/home/user/.config/telesapr/autosave`. Whether the tab that made one still runs is told by the
  browser's locks (`navigator.locks`, `leftover/lock_js.go`, `hold` and `claim` in `memfs.js`), which
  go with the tab however it ends, as `flock` does with a process.
- Copy and paste between tabs is the desktop's: `Application.ClipboardFile`, a file that the
  `BroadcastChannel` brings to the other tabs. Another browser, or a private window, gets it as text
  on the system's clipboard (`platform.TextClipboard`, `clipboard_js.go`), below.
- Settings are in `localStorage`, or in memory where the browser refuses it (`pageStore`). Fonts: the embedded ones, plus any in
  `/home/user/.local/share/fonts`; `platform.SystemFontFiles` finds no system folders and returns
  none.
- WOFF2 fonts are left out (`pkg/ttf/woff2_nobrotli_js.go`): the Brotli decoder imports
  `net/http`, which cost 2 MB.
- Page functions for tests and scripts: `telesaprOpen(path)`, `telesaprRun(src)` (promises) and
  `telesaprStats()`; see `cmd/telesapr-web/main.go`.

## Decisions

- Regeneration runs on the event goroutine (`BackgroundShells = false`). Tried off it: js/wasm runs
  every goroutine on one thread without preemption, so the page froze just the same.
- The page is given its thread back between a regeneration's groups instead (2026-11-04). The
  sketch asks its hooks `Cancel` between groups; the application's then calls the platform's
  `Yield` when the platform is a `platform.Yielder`, which only this one is. Every 100 ms
  (`busy.go`) `Yield` waits for a frame (`nextFrame` in `web.js`: `requestAnimationFrame`, or
  50 ms where a background tab draws none); the goroutine waiting leaves the thread to the
  browser. After 300 ms a box over the page says how long the work has taken, and takes the
  clicks and keys meanwhile; the event queue's `after` hook takes it away once the function
  that started the work returns. Every regeneration on the loop goes through it: an edit, Open,
  a script's. Measured (headless Chrome, CDP, machine loaded): opening `bolt_m8x30` took 15 s
  and drew 6 frames with the box counting, where before it drew none.
- The property browser is always in the page's side column, past a splitter: the page has no other
  place for it, so the platform's windows are no `platform.Docker` and View > Dock Property Browser
  is left out of the menu (2026-12-28).
- Opening, saving and exporting a file show a progress box (2026-11-15; saving 2026-11-17): `platform.ProgressShower`,
  which this platform implements in `progress_js.go` with the busy box, a bar added under its
  text. It shows at once, not after 300 ms, and its text is the group being regenerated; each
  update that shows waits for a frame, every 100 ms like `Yield`, and `Yield` leaves the box's
  text alone while one is up. The window's side is in `progress-window.md`.
- Inside a group too (2026-11-04): a Boolean made into a shell given a pace
  (`srf.SShell.PaceBy`) calls it between the pairs of surfaces it intersects, the curves and
  surfaces it splits and trims, a surface's intersection curves and chains, and its stages. The
  sketch gives the group's Boolean the pace its hooks have (`sketch.KernelPacer`); the
  application's is the platform's `Yield` where the platform is a `platform.Yielder`, and nil
  elsewhere, where the loops run at once as before. Paced, the loops run in order on the
  regenerating goroutine, which gives what they give at once (js/wasm has one thread anyway).
  The pace is given, not global: a shell job on another goroutine has none. Measured with
  `bolt_m8x30` regenerated under node (`go_js_wasm_exec`, machine loaded): the longest stretch
  without a yield was 8 to 50 s, the thread's union, and is 0.16 to 0.46 s, in 7362 paces;
  the whole took as long (8.5 to 14 s, noisy). Natively unpaced, nothing changed.
- Inside a feature too (2026-11-05): the pace goes with the shell. A copy of a paced shell
  (`MakeFromCopyOf`, `Clone`) and a Boolean of it with another take it, and keep it until
  `PaceBy(nil)`; its triangulation and the mender pace per face; `topo.Build` per surface and
  per edge (`findSheets`); the rolling ball per section and foot (`section`, `onEdge`); a rigid
  sweep per step. The sketch gives the pace to what a fillet, a chamfer and a shell work on
  (`lendPace`, which writes nothing where there is no pace, as natively, so a solid other
  goroutines read is never written), and to the group's own shell, and takes it back once the
  group's solid is made (`dropPace`), before the cache of solids keeps it. Measured over every
  fixture of `testdata/solid` and `testdata/thread` under node (`go_js_wasm_exec`, machine
  loaded 70 to 130): before, 13 held the page more than 0.2 s at a time (the most, a guided
  closed loft, 1.27 s; a closed sweep 1.04 s; fillets 0.37 s); now only the two guided closed
  lofts, 0.56 and 0.65 s, whose skins `pkg/topo` builds and joins from nothing. Natively no
  golden moved.
- What `pkg/topo` builds from nothing too (2026-11-05): a closed or guided loft's builder and a
  fitted sweep's path are given the pace (`MakeClosedLoftHeld`, `MakeClosedGuidedLoftHeld`,
  `MakeGuidedLoftThrough`, `MakeSmoothLoftThrough` take it last; `topo.SweepPath.PaceBy`, lent
  by the sketch as a shell's is), which their skins' topology (`joinSkins`, `closeSkins`, so
  `Build`) and a fitted sweep's rounds of sections call. The display mesh paces too: the running
  shell is lent the pace while it is triangulated, the mender's check paces every 1024 triangles,
  and the outlines and the k-d trees under them every 2048 (`MakeOutlinesPacedInto`,
  `SKdNodeFromPaced`), the trees as SKdNodeFrom builds them. Measured over the 88 fixtures of
  `testdata/solid` and `testdata/thread` under node (`go_js_wasm_exec`, load 12), the solid made
  and then its display mesh and outlines: before, 32 held the page over 0.2 s at a time (the
  most, 0.85 to 3.6 s, in the display mesh); now none over 0.1 s (the most, a ring swept, 0.099
  s). Natively no golden moved.
- The keys a browser keeps (Ctrl+N, Ctrl+T, Ctrl+W, with Shift too) are taken as Ctrl+Alt and the
  key (`browserCtrlKey`, `keys.go`); full screen, `navigator.keyboard.lock` gives the page the
  Ctrl keys themselves where the browser has it (Chromium). Alt alone still opens the menus by
  their mnemonics (`keyMenu`, `web.js`).
- A save to a name already stored asks first (`runSave`, `filedialog_js.go`); Exit offers Start
  Again, a reload: the program can't run twice in one page.
- A tab that is closed or loaded again can't ask whether to save, so `beforeunload` autosaves
  (`OnLeave`, 2026-12-25). The event queue runs as soon as the page's event posts to it, so all of
  the autosave is done before the browser goes on, as long as nothing in it waits: `waitFrame`
  doesn't while leaving, and `leftover`'s `hold` doesn't wait for the lock, whose name is new. The
  IndexedDB transaction is committed by hand, since an open one is lost with the page.
- What the browser refuses to store is told once (`onRefused`, `Application.StoreRefused`) and tried
  again with every later write, each file in a transaction of its own, so that one that is too large
  doesn't keep the others out. Tried in headless Chrome with the quota overridden, and with site
  data blocked, where the program did not start before (`localStorage` throws).
- A file is claimed by its lock and then read again from the store: a tab that closed told nobody
  what it wrote last. The lock is given back only once the removal is stored. A page not served over
  https (or from localhost) has no locks: a drawing without a file is not autosaved there, and a
  message says so.
- The system's clipboard is second to the file (2026-12-25): reading it takes a permission the
  browser asks about, which two tabs need not. The paste key needs none: `onKey` leaves Ctrl+V to
  the browser, whose `paste` event brings the text, and hands Go the key with it, or without after
  200 ms. The menu's Paste reads the clipboard if the user has allowed it before
  (`navigator.permissions`; Firefox has no such answer), or asks when there is nothing else to paste,
  so Paste isn't greyed out in the browser. So the two differ in one case: something copied in another
  browser after something in this one, which Ctrl+V pastes, and the menu only once reading is allowed, in Firefox never.
  Text that `sketch.DecodeClipboard` doesn't take is left alone. It is checked for constraints whose
  equations would fail on what they are on, as anything can be on a clipboard; found with some 5000
  clipboards changed at random. Tried in headless Chrome: tab to tab by menu and key, and text from
  another Chrome, put on the clipboard by the test since each headless one has its own, by key with
  reading denied and by menu with it allowed. The question itself can't be answered headless. In
  headless Firefox 162: autosave after a reload and a closed tab, and copy and paste between tabs.
- WebGL from the start, not later: in the spike the software renderer drew 1280×800 at 6 to 18 fps
  in wasm, under the 15 fps gate.
- No threads in the browser: wasm threads need SharedArrayBuffer and cross-origin isolation, and
  Go's js port does not use them. `TELESAPR_PARALLEL` changes nothing there.

## Speed (spike, 2026-10-29)

Load plus regeneration, one machine (x86-64, node v26.8.1, headless Chrome without GPU):

| Model | native, one thread | wasm (node / Chrome) |
|---|---|---|
| fillet-tee | 0.15 s | 0.77 s / 1.5 s |
| loft-ring-guide | 1.24 s | 3.2 s / 3.3 s |
| bolt_m8x30 | 1.91 s | 5.0 s / 5.0 s |

So wasm is 2.5 to 5 times slower than one native thread, and loses the parallel speed-up on top.
Chrome compiles the module in 0.2 to 0.6 s with `instantiateStreaming`.

## Size (2026-11-04)

What makes up the module, from the function bodies' sizes in an unstripped build (Go's `nm` does not
read wasm; the code section's bodies were summed by the package in their names): code 26 MB, data
17.5 MB (go1.27.3, before `wasm-opt`). The code by package, largest first: yaegi's interpreter 2.3,
`pkg/ui` 2.1, `pkg/topo` 2.0, `pkg/sketch` 2.0, `pkg/srf` 1.5, `pkg/script/api` 1.3, the runtime 1.2,
`pkg/ttf` 0.9, `pkg/script/symbols` 0.9 MB. The data is Go's tables (function and line tables, type
descriptors) but for 3.3 MB of embedded files: `pkg/res/data` 2.2 MB (the fonts, already gzipped;
the icons are 0.24 MB of PNG, not the large part the roadmap thought), `docs.json` 0.8 MB, the DXF
code pages 0.2 MB.

With yaegi v2 (2026-12-23) the module is 55.7 MB raw and 15.6 MB with `gzip -9`, after
`wasm-opt -Oz`; the figures here are from before it.

| Build | Raw | gzip -9 | brotli -q 5 |
|---|---|---|---|
| Before, `go build -ldflags=-s` | 43.62 MB | 11.76 MB | |
| Package `net` left out (below) | 42.26 MB | 11.51 MB | |
| Before, after `wasm-opt -Oz` (what `make wasm` ships) | 40.21 MB | 11.71 MB | 10.44 MB |
| After, after `wasm-opt -Oz` | 38.99 MB | 11.45 MB | 10.23 MB |
| Before the cache's format (ab4c11a4, 2026-11-04), `go build -ldflags=-s` | 42.72 MB | 11.62 MB | |
| The STEP cache without `encoding/gob`, `go build -ldflags=-s` | 42.18 MB | 11.53 MB | |
| Before the cache's format, after `wasm-opt -Oz` | 39.42 MB | 11.57 MB | 10.33 MB |
| The STEP cache without `encoding/gob`, after `wasm-opt -Oz` | 38.96 MB | 11.47 MB | 10.22 MB |
| 2026-12-14 (a4228289, go1.27.4), `go build -ldflags=-s` | 48.45 MB | 13.02 MB | |
| 2026-12-14, after `wasm-opt -Oz` (version 130) | 44.76 MB | 12.96 MB | 11.47 MB |

Brotli at its highest quality takes the first row to 8.92 MB; a host that compresses on the way
uses a faster level, which is nearer the column's.

The 5.8 MB that came in between 2026-11-04 and 2026-12-14 are not broken down by package. The user's
guide is not among them: its pages and pictures (`doc/guide/embed.go`) are not in the browser's build.

- `net` came in only for the agent's Unix socket (`pkg/script/agent`, `pkg/ui/agent.go`), which a
  browser can't have: Go's js port answers it from an in-process stand-in that nothing outside the
  page can reach. The socket code is now `!js` (`socket_net.go`); the browser's `Listen` takes
  connections through the page's postMessage instead (`socket_js.go`, see Open).
- Tried, left: `testing` (imported by `pkg/persist/link` for `testing.Testing`) is 5 kB, `flag`
  being in already. `-ldflags=-w` changes nothing (no DWARF in wasm). `GOEXPERIMENT=nojsonv2`
  (encoding/json's old, smaller implementation; v2's packages are 0.8 MB of code) doesn't build:
  the scripts' symbol tables name v2's options.
- `encoding/gob` came in only for the STEP tessellation cache, which the browser keeps in
  IndexedDB. The cache is now written in a format of its own (`pkg/persist/link/stepdisk_format.go`,
  since version 2 of `stepDiskVersion`, files `.mesh`): a cache, not a user's file, so one of another
  version is simply made again. 0.46 MB after `wasm-opt`, 93 kB gzipped, 110 kB brotli.
- `docs.json.gz` is embedded gzipped since 2026-12-23 for the native programs, 0.7 MB smaller; it
  changes nothing on the wire, whose compression took the JSON to the same size.
- What else is large is the browser's own features, by function bodies summed per package in an
  unstripped build (2026-11-04): yaegi's interpreter 2.0 MB with `go/parser`, `go/build`, `go/doc`
  and `math/big` (0.4) behind it, and the symbol tables (0.8), are the scripting console;
  `encoding/json/v2` with `jsontext` 0.75 is the files' and the agent's JSON; `compress/flate`,
  `archive/zip` and `image/png` (0.4 together) are the fonts, packed models and pictures. No other
  package a browser can't use is left in (`os/exec` 55 kB comes with `go/build`).

## The spike probe

The spike's timing probe (`cmd/telesapr-wasm`, `scripts/wasm-spike.sh`: the application on the
headless platform, timed under node) was removed on 2026-11-03; it is in `git show c4e18d1a`.

## Traps

- `go_js_wasm_exec` refuses an environment over 12 KB ("total length of command line and
  environment variables exceeds limit"): run it under `env -i`.
- Headless Chrome: not `--virtual-time-budget`, which stops the clock so every time reads 0.
  Drive it with `--remote-debugging-port` and plain CDP; `DOM.setFileInputFiles` fills the open
  dialog, `Browser.setDownloadBehavior` catches downloads.
- Package tests under js/wasm through `go_js_wasm_exec`: `pkg/geom`, `pkg/render/soft` and
  `pkg/srf` pass in `-short` (srf takes 213 s), and so does `pkg/script` (185 s, with yaegi v2,
  2026-12-23).
- A script has the page's one thread, and the page's events come only once every goroutine waits.
  So the interpreter sleeps a millisecond every 100 ms, as does `ScriptHost.Run` between a
  script's calls, and Escape and Script > Stop reach a loop (within 0.1 s, headless Chrome,
  2026-12-23). A function of the script on the loop's goroutine (`doc.Batch`) shows the busy box
  with a Stop button (`pkg/ui/scriptwait.go`, `ShowStoppableProgress`). The checks that natively
  have a Stop button (`withStop`) have none here: their work doesn't leave the thread. A script
  that fills the memory is stopped at 2 GB, before the 4 GB that wasm has.

## Open

- The agent's connection comes through postMessage (`pkg/script/agent/socket_js.go`,
  `msgconn.go`, `web/agent-client.js`), carrying the agent's own protocol, not MCP (with the
  drawing's revision on each answer since protocol 8, which `agent-client.js`'s `call` passes
  on). An MCP client outside the browser has no way in: the MCP server in the page would bring `net/http` back, and a
  relay through a browser extension (`telesapr-cli browser-relay`, built 2026-11-04) was removed
  on 2026-11-05 as needing a local `telesapr-cli` that can as well drive the window. A site other
  than the page's is asked about in a dialog, which a headless browser can't answer, so only the
  page's own site was tried end to end.
- `memfs.js` is tested in node as several tabs, on stand-ins for the browser's store, locks and
  channel (`TestMemfs`, `cmd/telesapr-web`), and the rest by hand.
- `testdata/ui/scripts` are not run against this platform (they use the headless platform's
  recorded dialogs). CI neither builds nor tests the js/wasm target, so a
  change can break it unseen; `make wasm` is the check.
- Module size: see Size; what is left to cut costs a feature or a format.
