# Performance

How to measure TeleSAPR's speed, where the time goes, what was decided and why, and what is open.
Refreshed 2026-11-03 at `c4e18d1a`; the rolling ball's feet 2026-11-17, its mitred chains 2026-11-18, putting its blends in
and checking the result 2026-11-18, a fillet made once where it was made twice 2026-11-18. Refreshed
2026-11-18 (branch `chamfer-nondeterminism`): a map's order in the kernel (Traps); a corner hole's patches solved faster 2026-11-18.
Refreshed 2026-11-23 (branch `wrapped-cutback-speed`): a mitred group's sections at once and kept.
Refreshed 2026-12-15: the mesh check's pierced test and a lone rolling-ball fillet's grids (a pen cap's export).
Refreshed 2026-12-28 (branch `open-speed`): a drawing's solids made once when it is opened, the near-face mesher's
grids, points far from a patch, a file's own solid shown first, an assembly's meshes shared,
what a cut did on one core, the edges kept on the card, and the solid on the card in the browser too.

Two studies came before this note: the command line against solvespace-cli (branch `perf-study`,
2026-10-10, items P1 to P9) and the solver, the kernel's Booleans and the drawing of frames
(branch `perf-core-study`, 2026-10-20, recommendations 1 to 18). Most of what they proposed is
done. Their reports, with every profile and benchstat table, are in git:
`git show 39142006:doc/notes/performance-study.md`, `…:doc/notes/performance-study-2.md` and
`…:doc/notes/perf-core-study/{solver,kernel,drawing}.md`. This note's text before the refresh is
`git show c4e18d1a:doc/dev-notes/performance.md`.

## Measuring

```sh
make build                                            # bin/telesapr-cli, which the script runs
./scripts/perf-fixture-hashes.sh > before.txt         # after the change: again, and diff
go test -run '^$' -bench . -benchmem ./pkg/solver
go test -run '^$' -bench 'Regenerate' -benchmem -count 6 ./pkg/sketch
go test -run '^$' -bench 'Fillet|Shell|Loft|Sweep|Chamfer' ./pkg/sketch ./pkg/topo
go test -run '^$' -bench 'EditBack|UndoRedo' ./pkg/persist/tlspr
go test -run '^$' -bench 'Drag|Paint|Frame|Hover' ./pkg/ui
go test -run '^$' -bench Soft ./pkg/render/soft
TELESAPR_BENCH_MODEL=/path/to/model.tlspr go test -run '^$' -bench RegenerateModel ./pkg/persist/tlspr
echo '{"chordTolPct":0.05,"maxSegments":256}' > set.json    # what the window opens a file at
bin/telesapr-cli run --settings set.json --report r.json copy.tlspr script.go   # loadSeconds in r.json
cp model.tlspr /tmp/m.tlspr                           # regenerate writes the file back
bin/telesapr-cli regenerate --cpuprofile cpu.out /tmp/m.tlspr
```

- `scripts/perf-fixture-hashes.sh` regenerates a copy of every `.tlspr` under `testdata/` (312
  today, about 6 s) and prints the sha256 of each result. A change meant only to be faster leaves
  the list as it was. `TELESAPR_CLI` names another binary. The renderers' PNG and frame goldens
  hold the pixels.
- Every `telesapr-cli` command takes `--cpuprofile`, `--memprofile`, `--trace` (regions for
  loading, solving, solids and saving) and `--profile` (a JSON summary: time per model, and per
  group for solving, loops and the solid).
- `regenerate` follows curves at a tolerance in mm, the window at one from the model's size and the
  settings, so a gain in one may be little in the other: keeping the near-face mesher's grids took
  41% of the processor time off a pen cap regenerated, and about 4% off its opening at 0.05%.
  Measure an opening with `run --settings … --report`.
- `make bench` runs every benchmark once, to keep them working; the nightly workflow runs it. It
  measures nothing.
- `pkg/sketch`'s `BenchmarkRegenerate{Text,Translate,Fillet,Mesh}` run each model with
  `TELESAPR_PARALLEL` off and on, and with the solid cache off, so the kernel is what is timed.
  `BenchmarkEditBack` and `BenchmarkUndoRedo` time an edit with the cache (`made` and `kept`).
  `Sketch.NoSolidCache` and `Sketch.NoSolverCache` turn the caches off, to measure them.
- benchstat: `go install golang.org/x/perf/cmd/benchstat@latest`. It is not in `go.mod`'s tool
  block: there it pulled a day-old `x/perf` and raised `x/sys`.
- A scaled step and repeat for `TELESAPR_BENCH_MODEL`: copy
  `testdata/tlspr/golden/group/translate_nd/normal.tlspr`, set both `copies = 3` (groups 0x6 and
  0x7) to n, and delete the three `combine difference` lines, so every group is a union. For the
  mesh variant put `force-to-mesh` in their place. n = 16 regenerates in about 0.25 s.

## Where the time goes

- The slowest fixtures are the threads (`thread/face_m8` 0.24 s, `bolt_m8x30` 0.19 s,
  `triple_m12` 0.17 s from the command line) and the ring lofts (`solid/loft-ring-guide*`
  0.16 s). Most fixtures take under 0.1 s.
- In a thread, closest points (`ClosestPointToUV`) are half the profile. Most of their Newton
  steps are in `closestPointRestarts`, and nearly all those calls fail: the points a Boolean
  projects (a trim's chord points in `makeCopyTrimAgainst`, `offPatch` and `onSurface` in the
  march) lie further than `ratPolyEps` off the surface, so each tries all its starts. Since
  2026-10-30 a refinement stops when its steps repeat (`closestPointNewton`), which cut the
  steps to 27%; P10 is what is left.
- Elsewhere in the kernel: the ray tree's walk and the serial part of a Boolean (`fuseVertices`,
  merge classes, the top of the union tree). The parallel speedup on 32 threads was about 3.2x
  (2026-10-20).
- In the window: a model's solids, and the two rank tests of a solve during a drag.
- In a rolling-ball fillet or chamfer, finding the ball's feet (`footNear`, each a
  `nearestOnWithin` on a face either side) was 89% of the time on a pen barrel's 40 band top
  edges (2026-11-17), whose sides are up to 9 patches each. Since then a face whose patch's box
  lies further off than a foot already found within its patch is not projected on, the face
  last found tried first, and the foot is chosen among the rest as before, so the solid is the
  same to the bit: that chamfer 155.8 s to 22.1 s, `BenchmarkFilletWrappedArch` 14.9 s to 4.8 s.
  Since then too the groups of chains a fillet's mitres join, which share nothing but the faces
  they project on, are traced and blended at once, each group's chains in order, with the
  faces' closest-point caches off (`SShell.ProjectIndependently`) so that no projection
  depends on another group's: the barrel's four groups of six chains, 23.0 s to 12.0 s, the
  saved file the same to the byte. Left of those 12 s: the check that the solid is closed
  (`unsound`, 4 s, a mesh of the whole shell), putting the blends in (2.4 s, a linear
  `FindSurface` among them) and the four groups' blends (4 s, one goroutine each). Since
  2026-11-18 the chains of one group are blended side by side as well, every mitre fitted first
  (`blendChainsAtOnce`, `doc/dev-notes/rolling-ball-corners.md`): the four groups' blends 3.6 s
  to 1.6 s, the regeneration about 12 s to 10 s, `BenchmarkFilletWrappedArch` 5.0 s to 2.9 s,
  the same solids to the bit. Refreshed 2026-11-18 (branch `wrapped-put-speed`): what was left
  on one core is on all of them now, or less work, the same solids to the bit. Building a
  topology (`topo.Build`, five times over in a fillet: putting the blends in, the open edges they
  join, the check, the creases turned back, before and after) was three quarters the seam test
  (`smoothSeam`, three closest points on each surface of every edge between patches of one
  sheet, thousands in a fillet's result): the edges are split into groups whose surfaces no
  other group's edges touch and each group told in order on a goroutine (`Topology.seams`),
  and each surface's loops chained and projected at once (`surfaceLoops`). A projection moves
  where the surface's next one starts (`SSurface.Cached`), so every surface is projected on by
  one goroutine in the order one loop would. The check's search for naked and crossing edges
  (`SKdNode.MakeCertainEdgesInto`) runs in chunks of triangles at once (`badEdgesInto`), each
  search marking what it saw in a slice of its own, not in the triangles' tags; the check and
  the look for creases turned back run side by side (`FilletPicksMade`); the blends' patches
  find the open edge they share by its ends, filed by cell (`FaceAdder.along`), and a mitre's
  corners are looked for only on sides whose control points' box holds them
  (`splitAtPoints`). The arches' feet 13 s to 5 to 6 s, the barrel's regeneration with its
  chamfer 9.8 s to 6.2 s, `BenchmarkFilletWrappedArch` 2.9 s to 1.75 s. Left on one core, a few
  tenths of a second each per fillet there: cutting the faces back (`cutBack`, the ball's
  sections), the patches put in (`FaceAdder.Add`) and the check's kd-tree and Euler count.
  Refreshed 2026-11-18 again (branch `fillet-twice-speed`): "FilletSolid makes the fillet twice" was
  so, once per fillet or chamfer added and once per change of its edges, not per regeneration
  (a counter in `topo.FilletPicksMade`: one call adding the arch's foot's fillet, one more at
  the first read, one per regeneration). `NewFillet`, `NewChamfer`, `SetFilletEdges` and
  `SetChamferEdges` try the edit on a copy of the solid so that an edge it can't round is an
  error then (`filletTrial`, `chamferTrial`), and the regeneration that follows made the same
  solid again. The trial now keeps what it made under a key of all it was made from: every field
  of the fresh copy of the solid so far but its pace, the picks, the size, the origin and whether
  it is flat (`pkg/sketch/edit_trial.go`). It is made at the origin the group will have
  (`Sketch.nextGroupHandle`, the handle `AddGroup` gives), where it used a placeholder, and the
  group's regeneration takes it when its own key is the same, else makes it as before. A
  ShellJob's copy of the sketch shares the trials as it shares the solid cache; `NoSolidCache`
  turns both off. `TestEditTrialTaken` compares each taken solid with one made afresh; while
  the work was done each taken solid was also checked against one made again in place, over the
  fillet and chamfer tests of `pkg/sketch` and `pkg/script/api`, and each result's digest
  compared with the code before: the same to the bit. `BenchmarkFilletWrappedArchAdd`, the
  arch's foot added, 3.4 s to 1.45 s. In the kernel, the check (`unsound`) meshes one copy of
  the solid while it builds the topology of another, and finds the mesh's naked and crossing
  edges and its Euler count side by side; its topology is built from the solid's own closest-
  point guesses, not those its mesh left, which tell it nothing else. A kd-tree's two sides are
  built at once above 4096 triangles (`skdNodeFromList`, the same tree), and a fillet's chains
  are traced all at once, not each group's in order (`eachChain`: a chain is traced from its own
  edges and faces, its projections independent of order). `BenchmarkFilletWrappedArch` 1.78 s to
  1.48 s; the digests of every result of the fillet and chamfer tests of `pkg/topo` (1538),
  `pkg/sketch` and `pkg/script/api` are those before, but for `TestChamferConeAsWedges`,
  `TestChamferConeSweep` and `TestChamferCornerOracle`, whose results differ from run to run
  before as after. Left on one core, about 0.1 s of the arch's 1.5 s: cutting the faces back
  (`cutBack`) and the patches put in (`FaceAdder.Add`), which edit the shell in turn and whose
  projections each start where the one before ended (`SSurface.Cached`). The rest is the
  critical path of a group's blend: the first chain fits both its mitres in turn (0.5 s), then
  the slowest chain blends (0.4 s). The two fits of one chain share its last foot found
  (`rollingBall.lastFoot`, which only orders the search) and its faces' (u, v) loops
  (`uvLoops`, filled on first use), so they would race as they are; starting each chain's blend
  as soon as the fits it reads are done gains nothing on the arch, whose last chain reads the
  first chain's fit. Refreshed 2026-11-23 (branch `wrapped-cutback-speed`): within each chain,
  the searches that don't depend on each other run at once (a mitre's feet, middle and arc
  lengths, a fitted end's points, the scan and its seams, a blend's sections and misfits), what
  is found again is kept (every section by its arc length, a mitre's last section and its arc
  lengths), the two fits of a chain run at once (`robust` an argument, `lastFoot` atomic, the
  caches locked), a blend's patches are turned to face out at once (`FaceAdder.addAll`) and the
  curves and surfaces it looks up found by a filed place
  (`doc/dev-notes/rolling-ball-corners.md`, "A chain's sections at once"): the same solids to the
  bit, `BenchmarkFilletWrappedArch` 1.50 s to 0.74 s, 1.90 s to 1.23 s on 4 cores, the barrel's
  regeneration with the chamfer 5.9 s to 4.8 s. Left on one core: cutting the faces back
  (`cutBack`, 0.06 s of the arch, a second of the barrel), whose projections each start where
  the one before ended.
- Refreshed 2026-11-18 (branch `chamfer-apex-speed`): a corner's hole filled with quintic patches
  (`setbackPatches`, `blendPatch`) is a least-squares solve of some 340 unknowns and 1700 rows of
  a few dozen terms each (`leastSquaresDense`). The `apexsome 1.5 0.5 0 0` line of
  `testdata/topo/chamfer-corners.txt` took 1.3 s, the other lines milliseconds: its corner is
  first tried as a saddle beside a sharp edge (`saddleSideAt`), 6 splits of the hole times 3
  legs of its face curve, each laid out from every corner of its 8 sides, and every one of the 18
  is refused only once solved (12 not tangent to what is round them, 6 folding), before the
  corner is made another way. The search stays; each solve is cheaper, the same to the bit: the
  normal equations are summed over each row's own terms, in the order a sweep of the whole row
  added them; the elimination subtracts the pivot row's nonzero entries only (no entry is ever
  -0, so subtracting f times a zero changes nothing); and the thin-plate rows, alike for every
  patch, are a table computed once (`thinPlate`), not Bernstein polynomials and maps per patch.
  That line 1.30 s to 0.24 s; every line's surfaces the same to the bit, and the fixtures' hashes.
  On the same branch, a fillet's result had its topology built twice, by the check that it is
  closed (`unsound`) and by the look for creases turned back (`turnedBackPicks`), each from a
  copy of the same shell, so the same topology: the check now hands back what it built
  (`unsoundBuilt`) and builds the solid before's beside its mesh, and the look runs after it, only
  where the result is sound. Four builds where there were five; the two ran side by side, so on
  32 idle cores `BenchmarkFilletWrappedArch` is 1.49 s as before (five runs each, medians 1.490 s
  and 1.484 s, `BenchmarkFilletWrappedArchAdd` 1.482 s and 1.478 s), and the processor time
  about 8% less; on 4 cores (`-cpu 4`, three runs each) 2.04 to 2.13 s to 1.89 to 1.90 s, and
  the Add 2.04 to 2.08 s to 1.85 to 1.89 s. The fixtures' hashes are those before.
- A filleted pen cap with two wrapped patterns took 46 s to export as STL (2026-12-15). 42% of
  its processor time was the mesh check's `pierced` (`pkg/srf/triangulate_mend.go`),
  which walked every edge of every other face's mesh through the tree of each face the mender
  flagged. A crossing counts only within `LengthEps` of a triangle, so a triangle wholly outside
  the face's box, with 10 `LengthEps` of slack, is passed over (`TestMeshCheckPierced` covers a
  crossing just past a side): 46 s to 22 s. Then a rolling-ball fillet on its own
  (`filletOnCurvedEnd`, `pkg/topo/fillet_network.go`) built its topology, whose `Build` turns the
  faces' closest-point grids off on return, so the ball's feet and `dipsOn` evaluated a 20 by 20
  grid afresh for about half a million nearest points; it keeps them now: 22 s to 18 s. The
  points found are the same, and the export is byte-identical.
- Opening a file made every solid twice where the chord tolerance of the settings isn't the default
  0.1% (2026-12-28). Reading the file regenerates its entities (`UpgradeLegacyData`) before the
  settings reach the sketch, which left the default's tolerance; `passOne` made the solids at it and
  the pass after made them again. A regeneration now starts at the tolerance the model's size of the
  one before gives by the settings as they are (`Sketch.size`, `tolAt`), so a changed setting
  and the regeneration after an export make their solids once as well
  (`TestOpenMakesSolidsOnce`, `TestRegenerationOnePassAtNewSettings`).
- In the same round, by processor time: `SSurface.apart` left its copy without the grid of points a
  projection starts from, so the near-face mesher (`triangulate_near_graded.go`) evaluated the
  surface at 400 points for each; and a point outside the box of a curved patch's control points is
  no longer projected on it where the question is whether it lies on the patch (`farFrom`, in
  `onSurface`, `offPatch`, `inTrim`, `onBothSurfaces`, `vertexSeeds` and `coneHits`; P11). Planes are
  left out: the nearest point on a plane doesn't stop at its patch's edge, and holding them to their
  box changed two models. The fixtures' hashes and four pen models regenerate to the same bytes.
  Opening five pen models at 0.05%, the three together: 11.9 s to 4.2, 7.9 to 2.6, 18.0 to 8.5, 4.9
  to 2.9 and 4.3 to 2.5 s.
- A file opened in the window shows the solid it holds at once, and a `ShellJob` makes the model's own
  behind it (2026-12-28; P18; `sketch.Sketch.ShowSaved`, `pkg/ui/opened.go`). The groups are solved on
  the thread with their solids left out (`DeferShells`); the saved solid is only drawn, and no group
  holds it, so what reads a solid or changes the model waits for the job (`settleOpened`), and a
  regeneration on the thread meanwhile starts at the first group with no solid. Until the solid is
  on the screen, before and after, on a machine busy with other work: 17.0 s to 2.7 (a pen cap of
  17 groups), 5.5 to 1.5, 4.1 to 0.5, 7.1 to 1.2, and 15.4 to 7.3 for an assembly of 50 parts,
  which has the parts to read and 210,000 triangles to find the edges of. The model's own solids are in 4 to 35% later
  than they were, the drawing having been made twice. The files saved after are the same to the byte
  (`TestShowSavedThenOwn`, every fixture that holds a solid). It is not done where the active group
  comes before the last solid, which the file doesn't hold, nor for a damaged file.
- The job makes the display of its active group too (`ShellJob.Run`), which the thread made when the
  solids went in, after an edit as after opening: 0.05 to 2.4 s of a window that didn't answer, now
  0.02 to 0.17 s. Its copy is given the model's size, and so makes one pass over the groups where it
  made two.
- The solid so far of an assembly of meshes is one array, of which each part's group has the start
  (2026-12-29; P17; `srf.SMesh.MakeFromAssemblyOnto`, `pkg/srf/mesh_run.go`), where each group held a
  copy, made through three more and a fifth in the solid cache. The cache counts a group's own
  triangles alone (`OwnTriangles`), so it has room for every group of the assembly and an edit taken
  back finds them all. An assembly of 50 linked parts and 219,000 triangles, before and after: opened
  in 8.5 s and 7.6, at a peak of 4.9 GB and 1.7; a part left out and put back, 3.0 s and 0.15; 9.0 GB
  and 2.2 after three such edits. Same bytes. A mesh that shares its triangles is never written to: what
  clears or sorts it takes an array of its own first, and a part made again while its old mesh is
  still held goes into a new array (`TestAssemblyOntoAgain`, `TestAssemblyMeshEdits`).
- A group that adds nothing to a solid of triangle meshes, a sketch or a feature left out, passes it on
  as it is (2026-12-29; P19; `combineMeshes`), as a solid that is no mesh was already. It was welded
  vertex to vertex again at each (`MakeVertexToVertexOf`), which put the triangles in another order,
  split those of an assembly's parts where the parts touch, and ended the sharing above there. A
  sketch added to the assembly of 50 parts, before and after: 4 to 7 s and 0.2; one of its drive
  modules opened: 2.2 s and 0.46. The mesh a group does make is welded as it was. It
  is passed on whole, its triangles of no area too (`MakeFromPassing`): they hold their neighbours'
  sides together, and without them `TestMeshBooleansStayClosed` left 24 of 36 models open at the next
  Boolean. Over 300 others like them as many fail as before, 27; the operand welded at the Boolean
  instead, 30.
- The solid drawn is kept on the graphics card (2026-12-29; P16; `pkg/render/gl/buffers.go`). A mesh
  is given a mark when it is finished (`SMesh.Finish`), which it loses when it is changed, and the
  renderer keeps a buffer for each of the last three marks it drew: a frame sends no triangles, only
  which runs of them to draw. A mesh with no mark is sent as before. One finished anew each frame,
  as in a drag, is uploaded each time: 31 ms a frame for the rover's 29, and 37 for 71 lit Shaded;
  filling the buffer on all threads won 1 ms of it, and was left out. The rover's 219,000 triangles
  at 1080p on a Radeon RX 6600, a frame before and after: 29 ms and 16; lit Shaded, 71 and 16. A
  bolt of 5,160: 2.0 and 1.3; a part of 112: 1.1 and 1.1. The pixels are the same
  (`TestKeptMeshLooksTheSame`).
- So are the solid's edges (2026-12-29; P20; `pkg/render/gl/outlines.go`), which were picked by the
  view and sent each frame, half of what a frame then took. The card picks them, by a program that
  reads the normals of the faces on either side. The rover's 212,000 at 1080p, a frame before and
  after: 15.2 ms and 7.5; lit Shaded, 16.7 and 8.1; a pen cap of 34,000 triangles, 2.0 and 0.95.
  Edges made anew each frame, as in a drag, are sent as before, 32 ms a frame: kept at once, they
  made it 38. The pixels are the same (`TestKeptOutlinesLookTheSame`); in 12 views
  each of the rover and the cap the edges picked are the same, and up to 19 pixels of 2 million
  differ, as up to 17 do between two runs of one build. Of the 7.5 ms, the processor's part is about
  half: the entities, a call for each run of a colour, and the toolbar's icons.
- In the browser too (2026-12-29; P21; `pkg/render/webgl/kept.go`; `browser.md` says how), where
  every vertex was made in wasm and copied to JavaScript each frame. The solid with its edges at
  1080p in Chrome with the same card, a frame before and after: the rover 117 ms and 1.2, the pen cap
  13 and 0.8; made anew each frame, as in a drag, the rover 52. Lit Shaded with a material for each
  64 faces, a call for each run of one, the rover 123 and 35. With no graphics card, 71 and 74.
- What a cut did on one core is shared out, or less work (2026-12-29; P15), the same bytes. The
  mesh's check for edges with no mate and edges that cross (`edgeFinder`) marks the triangles a
  search has seen in a list of its own, not in the triangles, so that the searches run at once;
  `failCrossingTouch` and the topology's check wait less for the k-d tree, whose three axes are
  tallied at once. `refineGrazingMeets` projected a vertex on its surfaces for each two of the
  curves that leave it, and again each round: each is projected once, at once, with the
  closest-point caches off as in the Boolean's other loops. `vertexAt` and the search for grazing
  curves looked in 27 cells of their grid where a point can mostly be in one; the cuts of the trims
  in `topo.Build` are found at once; and `FindCurve` and `FindSurface` halve a shell a Boolean
  dropped curves from, which they scanned for each trim.
- Five pen models at 0.05% on 32 threads, before and after: 8.5 s and 3.5 (a cap with fillets and a
  wrapped clip), 4.2 and 2.8, 2.7 and 2.0, 2.6 and 1.8, 2.5 and 1.7; on 4 threads 10.3 and 5.9, 4.6
  and 3.4, 3.1 and 2.5, 3.0 and 2.3, 4.8 and 4.2. At most two threads still run for 1.1 to 2.2 s of
  the first, second and fourth, where it was 2.0 to 7.6: the groups come one after another, as do
  the sections of a rolling ball, each found from the one before, which are a fifth
  of the first cap's.

## Open

Numbered as before, so references stay good; P10 to P12 are new numbers for items that had none.
"Same bytes": the hash script and the goldens hold. "Goldens": fixtures regenerate otherwise,
and the goldens go in a commit of their own.

| # | Item | State |
|---|---|---|
| P5 | `.tlspr` read and written as streams, numbers parsed in place | Open. `tlspr.LoadFile` reads the whole file; decoding was 15% of a mesh model's allocations. Parked in ROADMAP: no user has waited on it |
| P6 | Sketch bookkeeping (sorts, map rebuilds, linear lookups) | In part: a regeneration sorts only what each group adds, by keys; the curve-id scan is gone. The rest is unmeasured |
| P10 | A closest-point restart only where the first refinement did not settle | Open, goldens. A point off the surface settles where `p - S(u, v)` is square to both tangents; a stall at a fold's edge does not. Most of the remaining steps |
| P12 | A text-window benchmark | Worth adding before any work on the text window, which paints a rectangle and a pixmap per character cell |

- **The CDT at fine chord tolerances** (2026-11-04): with it the default, tests at 1e-4 to
  0.00085 mm took 7 to 18 times as long and `make ci` timed out; a budget gives the faces it
  would fill with more than 24 times the ear clipper's grid back to the ear clipper. Since
  2026-11-05 the sag is measured square to the triangles and `FaceAt` keeps each loop's outline
  in its surface's parameters and passes faces whose control points lie farther than one found:
  the wrap round 70 s to 28 (21 under the ear clipper), the drafted boss's shell 15 s to 3.7
  (`doc/dev-notes/k4-cdt-spike.md`, "Fine tolerances").

## Decided against, and why

- A face's mesh kept while the face is unchanged (P14, 2026-12-29). The 14 to 72% of faces meshed
  twice were mostly the solids made twice on opening, mended since. A prototype kept each mesh on its
  surface, by a hash of what it is made from: opening five pen models at the window's settings it
  used a kept mesh for no face of four and for 6% of the fifth's, and was no faster on any. Meshing
  every face takes 0.04 to 0.13 s of the 2.5 to 8.5 s, on 32 threads.
- The Boolean's retries (`retryStrips`, `retryFused`, `retryOpen`, `retryFiner`) remembered (P13,
  2026-12-28): a retry tried first because it won before makes a solid that depends on what was drawn
  before it, not only on the drawing, and what is made from the same inputs is in the solid cache
  already. There is little to win at the window's tolerance: of six pen models at 0.05%, four spent
  nothing on retries, or under 0.1 s, one 0.2 s of 2.4 and one 0.6 s of 1.8. They cost most at a
  coarse absolute tolerance (`telesapr-cli regenerate`: 4.9 s of a cap's 18), and there the finer
  tries and the operands' checks made side by side, the first that wins in the same order taken,
  gave the same bytes in 18.1 s for 18.5, and nothing on a second cap.
- `PointAt` and `PointAndTangentsAt` written out by coordinate and degree (2026-12-28): −5% to +1%
  by model.
- A mesh's own faces left out of the near-face mesher's search for crossings (2026-12-28): 2%.
- Arenas for the mesh BSP's nodes: allocations −27%, bytes +8%, no faster. `bspScratch` keeps
  the gain within the rules; a `sync.Pool` of `bspUtil` would be package state written at run
  time.
- Closed-form closest points on cylinders: 6% of a thread, and goldens.
- A drag's solids made off the thread and drawn late: kept behind a setting, off
  (`DragSolidsLate`). Off, a drag makes its solids on the thread, so linked parts follow the
  pointer.
- The loops' curve commits in parallel (recommendation 11): `curveSink.commitTo` and its id calls
  are 0.15% of the 12x12 step and repeat's samples (2026-11-02), and an exact curve's look-up
  among those before it needs them committed first.
- GOGC in the window: 400 saved 0.1 ms a drag step for a heap up to four times the live one.
  `telesapr-cli` runs at 400 unless `GOGC` is set (`gcPercent`): a run lives for one model, and
  it is 15–20% faster for more peak memory.
- The CDT as the mesher of every curved face, the default since 2026-11-04: 1.44 times the ear
  clipper's triangles over the 87 solid and thread goldens, their regeneration 0.99 times its
  time, one model at a time (`BenchmarkMeshers`; `k4-cdt-spike.md`). A run earlier that day, under
  other load and before the changes of the switch, measured 1.43 and 1.64.
- Robust predicates in the mesh BSP: no failing case, no cost in a profile. Shewchuk's are a few
  hundred lines to port if ever needed.
- `GOAMD64=v3`: 91 of 296 fixtures regenerated otherwise (FMA, `pkg/libm` included), with the
  thread no faster. Tiled rasteriser, SIMD (`simd/archsimd` is behind `GOEXPERIMENT` in Go 1.27,
  and no profile has a wide loop over contiguous floats), a BVH for mesh Booleans: not taken.
- Skipping a plane's trims that lie nowhere near the surface it meets (SolveSpace pull request
  1859): `containsCurve` stops at the first point off the surface, and has no sample in the
  profile of 64 pins joined to a plate with 400 holes, 1604 trims to a face (2026-12-25).
- PGO from the corpus's profiles: −7% to +4% by model.
- Tried and no gain, or bits changed: clearing the factorisation's `mark` and `tval` only where
  touched (they are `memclr`s, and `tval` is touched outside the pattern); incremental edge
  functions in the rasteriser (edge pixels change); the ray tree's control nets remade from the
  root; trim edge lists pre-sized with `slices.Grow`.
- A flat tape for `Expr.Eval`: 25 → 18 µs for a whole Jacobian, kept only as a benchmark
  (`pkg/solver/tape_bench_test.go`). The rest of P2 was done as the Jacobian kept between
  solves (`solver/jacobian_memo.go`) and components solved apart.
- Libraries: none recommended. The time is in pointer-chasing geometry, symbolic bookkeeping and
  allocation, not dense arithmetic. gonum has no sparse QR, SuiteSparseQR and CHOLMOD need cgo,
  and the QR's fill was fixed by matching rows to columns (`solver/rowmatch.go`). Bézier
  clipping for ray casts would change which point is found first. Pure-Go mesh Booleans are the
  same BSP; Manifold has no Go bindings.

## Traps

- Two test binaries run one after the other differ by up to 13% from noise: run them
  interleaved, six times each, and claim only what benchstat marks significant. On a shared host,
  count instructions (`perf stat -e instructions:u`, a benchmark at two counts, the difference).
- Don't take `--memprofile` with `--cpuprofile`: its finer sampling is a third of the CPU profile.
- `telesapr-cli regenerate` writes the model back over its input. Profile a copy, never a user's
  design or a fixture in the tree.
- A solid cache key (`pkg/sketch/solid_cache.go`) must leave out what a group keeps from an
  earlier state that nothing reads (the profile's error point once good, empty slices by their
  array), or the same inputs get another key. A group with no solid passes one key down whatever
  its tolerance.
- A group with nothing left after substitution keeps no solver system: the collector scanning
  kept systems cost 23% on a drag.
- A test reading a script's sketch through `Doc.With` records an undo step and dirties the active
  group: read through the host.
- A loop over a map whose order reaches the arithmetic gives a solid that differs from run to
  run, with the parallel mode off too, since Go changes a map's order every time. The chamfer
  corner cut from its cone (`chamferConeAt`, `pkg/topo/chamfer_cone.go`) clipped each face's
  wedge and each chamfer's strip by its planes in the order of two maps: the same polygon in exact
  arithmetic, other last bits in floating point, so one or more of four builds of 9 of the 198
  lines of `testdata/topo/chamfer-corners.txt` (all `apexsome` and `pocketsome`, an apex with edges
  left sharp) came out different. They are clipped in the order of the planes' keys now
  (`clipAll`); `TestChamferConeSameEveryRun` builds five of them six times at once. A hash of
  the shell (surfaces' control points and trims, curves' points, the mesh) over every line and
  the 234 points of the cone sweep's grid, three processes with the parallel mode on and two off,
  was the same each time afterwards, and the 189 lines that had not differed kept their hashes.
  The other loops over maps in `pkg/topo`, `pkg/srf` and `pkg/geom` fill sets, write each key's
  own entry, keep a maximum or sort what they gather, and were left.
- One fixture fails in the hash script, before and after alike: `tlspr/v1/fields.tlspr`, whose
  linked file is not in `testdata/`.
