# Roadmap

What is left to build, as of 2026-12-21. Only open work is listed. What is built is described in
`doc/guide`, `doc/guide/ai.md` and `doc/dev-notes/done-audit.md`; `doc/dev-notes/done-audit.md` also
holds the definition of done. The history of each item, what was made and what was tried, is in
the dev-notes it names and in the roadmaps before: `git show 08f4d702:ROADMAP.md` (to 2026-12-05)
and `git show af848717:ROADMAP.md` (to 2026-10-30). Read an item's history there before taking it
up, so as not to try again what failed. Code comments that cite "ROADMAP-JUMP.md", "package 5.1"
or "roadmap 24.2" refer to `git show e0004fc:ROADMAP-JUMP.md`; "ROADMAP F1" and "ROADMAP F7" name
features since built.

Sizes are focused weeks for one developer who knows the code, the definition of done included:
**S** under a week, **M** one to three, **L** three to eight, **XL** more, **?** not sized. A kernel
item is sized only after a two-day spike on its hardest fixture.

## Order of work

| # | Item | Kind | Size | Why here |
|---|---|---|---|---|
| 1 | [Fillet leftovers](#fillet-leftovers) | kernel | ? | Every case left refuses with a message |
| 2 | [Solid feature leftovers](#solid-feature-leftovers) | kernel | ? | Refused cases of sweeps, shells, turns and helices |
| 3 | [K3 contact](#k3-coincident-and-tangent-contact) | kernel foundation | ? | Tangent touches no exact curve gives, a cutter a hair outside a bore |
| 4 | [K5 STEP repair](#k5-step-repair-and-accounting-rules) | kernel foundation | ? | The corpus reads sound; shapes not read exactly still come in as triangles |
| 5 | [OpenGL leftovers](#opengl-leftovers) | defects | ? | Windows only, and needs a Windows machine; software drawing works there |
| 6 | [Refused load leftovers](#refused-load-leftovers) | defects | S | Rare |
| 7 | [Constraint leftovers](#constraint-leftovers) | defects | S each | Rare, with a way round |
| 8 | [STEP to AP242](#step-to-ap242) | feature | S each | PCURVE, PMI and the rest only if asked |
| 9 | [F9 Mechanisms](#f9-mechanisms) | feature | S | Only if asked |
| 10 | [F5 small conveniences](#f5-small-ui-and-cli-conveniences) | feature | S each | Usability, not capability |
| 11 | [F8 TeleSAPR in a browser](#f8-telesapr-in-a-browser) | feature | S each | Built; module size only |
| 12 | [F6 IGES](#f6-iges-import-and-export) | feature | L | Only if asked for |

## Open defects

### Fillet leftovers

Code: `pkg/topo/rolling*.go`, `fillet_*.go`, `chamfer_*.go`; notes in
`doc/dev-notes/fillet-past-sides.md`, `rolling-ball-corners.md`, `k3-fuse-spike.md`. Measures:
`TestFilletOnOtherSolids` and `TestChamferOnOtherSolids`, 59 of 59 sound. Each case below is
refused with a message.

| Item | State | Approach |
|---|---|---|
| A foot running past a side: a circular fillet's foot running into a side leaning more than 53° off square to the face, or whose plane runs on above the face into the solid (a rod beside a side leaning out 45°); a solid standing in a curved side's cutter below the face; a hole's rim whose cut into a ledge below a curved side's foot reaches past the side; the cut touching the foot exactly | refused (`contactsClear`, `filletPastSides`, `curvedSide.blocked`, `curvedSide.cutsBelow`); the exact touch at 0.500 is made at the nearest size that closes (`footClearSize`): the Boolean finds the point (`srf.exactTouch`) but the disc's side below the cut is a sliver that meshes open (the mesher's, `doc/dev-notes/k4-cdt-spike.md`). `TestFilletPastConeSide`, family of 64 makes 62 | Carry a marched edge's points into the plane's exact arc on a cone, so a ledge's top doesn't split in two (`k3-fuse-spike.md`, "The ring below a ledge's foot"). Five chamfers and fillets of 3.5 failing in the cut back (holes 0.5 and 0.8 from a drafted disc's rim, 0.5 from an upright one's) not looked into |
| Run-offs: an end running off both its faces taking material away at either (`bothRunOffs`), and two cuts crossing where a next face or the end face is curved (`crossedRunOffs`) | refused by name; no fixture reaches either. `slantConePlate`: four chamfers of 4 open where the flat leaves the cone | Taking material away at one of two: close that side as `closeRunOff` closes an away end (`splitAway`), the other with `closeNext`. Curved crossings: m where the shared line meets a curved end face, the edge from x to m as `sharedCurve` follows one |
| A foot running below its face's edge with the next face all along onto a face other than a flat one both ends run onto, or with the other side's foot past it too (`wholeRunOff`, `rollingrunoff_whole.go`); the trough's rim from 7, whose top's foot reaches the block's side | refused by name, or as not closed | A curved floor: `wholeRunOff` with the next face's surface, grown as `closeDips` grows it, once a fixture reaches it |
| A raised band's foot on a cylinder, wrapped arches (`BenchmarkFilletWrappedArch` 0.74 s, the barrel's regeneration with the chamfer 4.8 s) | slow | Left on one core: the faces cut back (`cutBack`, mostly `dipsOn`'s heights), which edit the shell in turn and project from cached starts (`SSurface.Cached`; found at once they would differ in their last bits), and the halvings that end a mitre's searches |
| Saddle corner with an edge left sharp: two opposite fillets or chamfers whose ends cross in the plane of the two sharp edges (only where the corner is not symmetric about it) | refused; no test reaches it | A blend in place of the flat step (`creaseStep`), as OpenCASCADE's, would smooth the corner; a flatter chamfer corner would be planes cut where the chamfers' planes meet. Nothing needs either yet |

Traps: OpenCASCADE is not the truth everywhere (a hole of 5 in a pipe of 10, r 2: its face lies up
to 0.093 mm inside the balls' envelope); its Volume of our STEP files is off by up to 5% of a
fillet, and of its own large curved solids too: integrate slices instead
(`scripts/fillet-step-volumes.py`). A volume taken as a mesh before less a mesh after is off by the
change in the chords' sag where a face is trimmed anew: carry the meshes to their surfaces
(`surfaceVolume`). `srf.ProjectFrom` is not for the rolling ball's probes: four times slower, no
fillet gained.

### Solid feature leftovers

| Item | State | Approach |
|---|---|---|
| Sharp sweep corner next to a cubic (`pkg/sketch/sweep_cubic_corner*.go`) | Made by Booleans for most; refused by name where no order joins: twisted bars and diamonds at ±150° with the cubic bent 90° against the line, bars 4×2 at −150° with the cubic bent back (the cubic crosses back over the line within the profile's reach, nowhere to twist); a rounded circle at 150° whose tube passes through the start cap's rim; loops whose foot line is too short for its two mitres | Tried and failed: holding the twist where the path comes back alone, holds of four mitre reaches, twisting up to the corner, slowing the twist at the runs' ends, mitring to the mitre plane, runs carried past the corner |
| Corner beside an arc whose pieces' outer sides never meet past it (the arc turning against a corner of 150° or more) | refused, names the corner radius (`errCornerFillOpen`) | No finite joint closes it; only a corner radius makes a solid |
| A sweep whose path comes back within the profile's reach of itself (`pkg/sketch/sweep_cross*.go`) | made in stretches joined by a Boolean where they can be cut clear; otherwise `ErrSweepCrossesItself` | Refused still: fitted skins that meet and fail to unite, a rigid run beside a corner at an arc (`topo.ErrSpanRigid`), stretches that can't be cut clear, or that joined touch along a line, the path coming back beside itself with less than the chord tolerance between. Fitted skins lying on or crossing each other are K3's |
| A twisted sweep with nowhere to twist (a twist arriving turned at a joint it no longer fits, arcs a joint takes whole) | refused (`ErrPathCornerTwisted`), naming the corner radius | A corner radius |
| A sweep twisted by 1° along a line of 12 mm and an arc of 90° about a sharp corner of 120° (`TestPathSweepTwistedRunSweep`, seen 2026-12-25 in the whole sweep, as in 0.7.6) | sound, and its volume 0.7% off the untwisted one's, where 0.42% is allowed: 4 of 2160, so `make test-sweeps` fails on it | Not looked into |
| Shell: a revolve's curved face opened where the solid comes back within an eighth of the thickness outside it | refused by name | Drafted corners stop short of the corner (`shelldraft_corner.go`); exact walls to it would need each section stepped and lofted |
| Shell of an extruded profile with a curve that is no line or arc, as a spline (seen 2026-12-29) | wrong and not said: `offsetLoop` (`pkg/topo/shellprism.go`) takes any curved edge as the arc through its ends and middle. A 40 by 20 plate with one cubic side, asked for 2 mm walls, has none in one place, and Check Solid calls it sound | Refuse by name an edge whose other points are not on that circle; take the warning out of `doc/guide/shell.md` |
| A counterbore that only touches the block's side (seen 2026-12-29) | Check Solid calls a wall of no thickness sound: a 10 mm head 5 and 6 mm deep; at 12 mm it finds it, as it does beside a plain hole | Not looked into |
| Shells of lofted solids with curved faces | refused | Patch offsets (22.1) size faces whose offsets don't cross themselves; the general shell is E12, parked |
| Shells of filleted solids (`topo.ShellFilleted`): a bottom rounded wider than the uprights; a fillet along part of a circle at some sizes; a curved face taken away whose edge is rounded by more than the thickness; a hole after the parts | refused by name | The first needs the corner's setback patch offset; the second is a fillet ending on a slanted face, refused on any solid |
| Shells of chamfered solids (`pkg/topo/shellchamfer.go`): 156 of the 2580 solids of `TestShellChamferedSweep`; an edge whose faces' angle changes (a post out of a turned side); a curved face taken away beside a surviving chamfer | refused by name; 206 more are thicker than asked at a corner, by no more than the thickness, with a note | At a corner the kernel fills with a twisted patch the inside is cut by planes under it (`facePlanes`), which takes more than the patch moved in would. Tried and failed: cutting by that patch itself, carried past its sides (the Boolean fails, its sides lying almost in the chamfers' planes) |
| A lathe, revolve, helix or sweep of a profile moving forward through its own plane in one part and back in another (`ErrProfileStraddles`, `pkg/sketch/straddle*.go`) | refused | Sweep the two sides of that line apart and unite them, the line sweeping a face of its own |
| Copies (step and repeat, pattern, mirror) with a group between their source and them that changes the solid (`lostByCopies`, `pkg/sketch/feature_source.go`) | refused by name when the source is changed; when the group is moved or added there, the copies are not made and say so, and the solid goes on without them (2026-12-22) | Copies are joined to the solid before their source. Joined to the solid before themselves they can't take the source away, which a start with copy #1, a two-sided repeat and a reflection only do: those would stay refused |
| The axis of a lathe, revolve or helix, and a step and repeat's, changed after it is made | not possible: delete the group and make it again | A setter beside `SetMirrorPlane`, trying the turn as `tryTurn` does |
| A lathe, revolve or helix of a profile that crosses the axis (`ErrProfileCrossesAxis`) | refused | Fold the profile's two sides onto one and unite them for a lathe; a partial turn or a helix sweeps them apart |
| Loops either side of a turn's axis meeting (`ErrTurnedProfilesOverlap`, `pkg/sketch/turned_overlap.go`): the leaning pair revolved 30° and 90° | refused by name; lathes, revolves and helices are united (helices since 2026-12-06 and 2026-12-08: rectangles 6 high at pitches 7 to 12, half a turn to three turns, chords 0.01 and 0.003 mm, all sound; `srf.markHelixMates`, `k3-fuse-spike.md`) | The leaning pair's failures (trims of the flat ends where the leaning caps cross) not followed |
| A chamfer's wedge, which cuts where the edit of the faces can't (`chamferWedge`, `pkg/sketch/chamfer_wedge.go`) | since 2026-12-23 it reaches no other part of the solid, past an end or across a gap, and refuses a rounded corner of a mesh made here. Left: a rounded corner of an imported mesh, whose triangles name no faces, isn't known for one, and only the picked side is cut; two edges meeting at an inside corner of a mesh are refused; so is an edge with another part nearer to it, across a gap, than a tenth of the distance, and one whose hollow end has another part within twice the distance | Not followed: mitre two wedges at an inside corner |
| The mesh of two curved faces that touch, or lie nearer than about 0.00005 mm, or nearer than about a thousandth of the chord tolerance all over, as a pin in its bore (`nearMesh`, `pkg/srf/triangulate_near.go`) | finer meshes are tried and given up. The ear clipper's is drawn where it crosses nothing, mostly up to four chord tolerances off its surface, which Check Solid and the exports say since 2026-12-24 (`SMesh.Stray`); one further off is not, and the mesh is left crossing, which Check Solid and the export's warning say. Faces further from each other are meshed clear since 2026-12-14, and those that near only along a line, as a hole beside a rod's side, since 2026-12-25 (`nearMesh.grade`) | Faces that touch have no gap to mesh for: the two meshes would have to share points along the contact. Under 0.00005 mm a flat end's outlines are nearer than its parameters tell points apart |
| Round faces that cut through each other by about 0.001 mm or less, or whose rims cross at a very small angle there (seen 2026-12-25): a ball's hollow that just breaks out of a larger ball, a pin that just comes out of its rod's side | the mesh crosses itself, which only Check Solid says; a hollow in a ball a little deeper is refused. So is left 1 of 1350 holes along a rod, where the hole's seam lies on the rod's 0.0001 mm away | Balls: the loop they meet in is not found. Rod and hole: the rims' vertices at the seams are made one (`fuseVertices`), and the cut comes out without the hole. Not followed |
| A lathe with a chamfer, saved and opened (seen 2026-12-13) | changes in its last digits at the first regeneration, then stays | Not looked into; no wrong solid seen |
| A helix whose turns lie three deep (`ErrHelixTurnsOverlap`, `pkg/sketch/helix_self_overlap.go`): a profile more than twice the pitch along the axis | refused by name before any Boolean (`helixTurnsDeep`); up to twice the pitch the helix is the union of its half turns since 2026-12-08 | The union of half turns at pitches 2.5, 2 and 1.5 (rectangle 6 high) leaves a cap's edge open where another cap's corner lies on the seam between two half turns, a vertex one side of the line keeps and the other has not; pieces of other sizes (0.4 turn) failed more. Not followed |
| Letters whose outlines meet in a way no profile can have (`pkg/srf/textunion.go`, 2026-12-25) | refused as crossing itself: 152 of 45,223 overlapping pairs in 170 fonts | Most touch at a point, where a solid of them would be pinched. Some 18 cross only by their chords, at 0.01 mm and coarser for a capital 10 mm high. 4 have a corner so sharp that `SEdge.EdgeCrosses` takes its two sides for one line; it is the kernel's too, so it was left |

### OpenGL leftovers

Code: `pkg/render/gl/{wgl,cgl}`, `pkg/platform/tkgui/gl.go`; `doc/dev-notes/opengl-backends.md`.

| Item | State |
|---|---|
| Windows start size | With OpenGL the window started small on one Windows machine and was right after a resize; software was right. Cause not found (a startup geometry race in `pkg/platform/tkgui/window.go` is the guess); not seen on Linux or macOS |
| Windows arm64 | The release builds it without cgo, so it draws in software |
| `wgl` offscreen context | Written; no test uses it yet (`glx` and `cgl` pass the GL tests on Linux and macOS) |
| Windows high-DPI | `wgl` has no `gl.Scaled`: the viewport is in the window's pixels, right on the machine tried; unchecked at other scales |

### Refused load leftovers

A script whose `doc.File.Load` is refused, as the drawing in the window has unsaved changes. Code:
`pkg/ui/scripthost.go` (`refuseUnsaved`), `pkg/script/api/refused_load.go`, `pkg/script/engine.go`
(`step`); `doc/dev-notes/mcp.md`, "A load over unsaved changes".

| Item | State | Approach |
|---|---|---|
| A goroutine that a script left running, and `doc.Host()` with the file guard off | can still save the drawing over the file whose load was refused; the guide says so (`doc/guide/ai.md`) | Tried and dropped: keeping the refusal by goroutine or by the script's step. A call in `doc.Batch` runs on the event loop, and a refusal kept by mistake blocked the user's own scripts |

### Constraint leftovers

Found on 2026-12-25 (`doc/dev-notes/solver-literature.md`, "Where a gradient is zero"). It solves,
with lines of another length than they were drawn, where nothing holds it.

- Perpendicular or an angle between free lines more than 15° apart leaves them longer: 3 times from 16°, 2.2 from
  20°, 1.6 from 30° to square. Parallel from 4° to 30° off square leaves them shorter: a tenth from 5°, half from
  30°. Nearer than that they are turned first (`pkg/sketch/turn_lines.go`). Taking these in too is `closeLines` or
  `turnFirstPast` moved, and changes what a script that draws so gets. **S**
- Horizontal and Vertical on one line are both met by a line of no length only, and it is called solved. **S**
- The first solve after a constraint is made leaves two equal coordinates up to a last bit apart, where every solve
  after sets them to one number (`SolveBySubstitution`, left out where the dof check is forced). So redo, which solves again,
  can differ in the last bit: 56 of 75 slanted lines made Horizontal. Doing the same in the first solve would move goldens.

## Kernel foundations

From the BRL-CAD survey of 2026-10-07 (ideas re-implemented in Go, no cgo). Each starts as a two-day
spike with a fixed budget.

### K3 Coincident and tangent contact

Taken case by case, each a fixture with a sweep (`pkg/srf/contact_test.go`, `contact_flush_test.go`,
`latheseam_test.go`, `pkg/topo/loop_pinch_test.go`, `contact_near_test.go`); every case of those
sweeps is sound. How each was made is in `doc/dev-notes/k3-fuse-spike.md`. Left:

- **Touches no exact curve gives:** two tubes touching tangent, found only where a feature says so
  (`SShell.Touch`; a sweep only where its own path's pieces cross exactly). A face pinched to a
  sliver beside an exact touch meshes open (the chamfer at 0.500 beside a ledge).
- **A cutter a thousandth of the tolerance over a bore (2026-12-25):** a cylinder across a bore, a little larger
  than it, whose top stands 0.0001 mm over the bore's, is refused at 0.1 mm: the two faces' meshes cross at a
  quarter of the tolerance too. 2 of 864 cuts (`TestCutterNearlyTangentRefused`); the others are made, those whose
  circles cross the bore's at a fraction of a degree among them (`TestCutterNearlyTangentSweep`), and sound.
- **Threads engaged at no clearance (2026-12-12):** their intersection is made (the flanks lie
  on one helicoid, the crests on the roots; `TestThreadsEngagedFaceToFace`), but not their union
  or difference, which would keep the 0.012 mm gap between the nut's bore and the screw's root,
  closed turn by turn along edges both share: refused, in about a second. Their intersection is
  refused too at some places of the seams of one's crest beside the other's (the M12xPh4.5P1.5
  pair with its ridges started 60° apart, at a turn of 225°), and where the crests lie on the
  roots but the flanks cross (a nut at a phase no screw mate gives).
- **Shapes of SolveSpace's tests and tracker still refused (2026-12-25)**, each with "the Boolean failed" and
  not a wrong solid. Those now made are in `TestBoxPastTurnedBend` and the tests after it.
  - A prism two of whose corners lie on a cylinder it cuts (issue 1281, the second model) is made, and leaves a
    sliver that touches the rest along both corners. Such a solid is no manifold, and Check says so and where.
  - A cylinder in a slot that breaks out of the bar's side (`TestCutterBreaksOutOfSlotSide`): refused still by 0.001 to
    0.007 mm at 2%, its centre 0.1 mm inside the round's, and by 0.15 mm at 1 and 2%, 0.42 mm inside. One that breaks out
    of the bar's rounded end by 0.01 to 0.05 mm can have a mesh that crosses itself, at 2% and here and there down to
    0.5%: only Check Solid says it.
  - A cutter as long as a bar whose side stands a hair inside the line the bar's rounded corner ends in: made where the strip
    of the round between the two is within `LengthEps` of the cutter's end (`TestCutterBesideRoundsEnd`), and where it is
    more than 4 times that off. Between the two, 0.002 to 0.004 mm wide on a round of 2 and 0.0035 to 0.006 mm on one of 6,
    it is refused, mostly at 0.2% and finer. An intersection with a strip of 0.005 mm is refused for rounds of 2, 5 and 6.
- **Curves a hair past a face (2026-12-25):** a bevel's circle 0.000001 to 0.0000075 mm wider than a hexagonal head,
  or 0.000001 mm narrower, is refused at many tolerances or all, and so is a disc wider than a block by 0.000001 or
  0.0000015 mm, or narrower by 0.000001: between LengthEps, under which they are taken to touch, and about ten times
  that. A bevel within 0.004 mm of the head's corners (1.154 of half the flats) is refused at 1 or 2%, 4 of 450
  heads. `TestBevelledHexHead` and `TestDiscThroughBlockSides` hold the rest.
- **Two equal cylinders crossing, a seam beside the point where they touch (2026-12-25):** made where the cylinder's
  side is whole (`turnToTouches`, `TestEqualCylindersSeamBesideTouch`, SolveSpace's `boolean_near_tangent_cylinders`).
  One with a hole or a flat in its side, or lathed, whose flat ends are quarters, can't be turned about its axis, and is refused
  where its seam passes 0.001 mm to a few tenths of a millimetre beside the point. So are a few tees' differences at 45°, as ever.
- **Two cuts to one depth in a tapering part, where the second one's wall ends on a corner (2026-12-25):** those of
  `TestCutsToOneDepthSweep` are made; refused still are a leaning wall whose foot stands on the part's seam, and a
  wall that comes within the chord tolerance of the first cut's corner on the rim. So is a turned shoulder whose wall
  comes out of the cone's top 0.027 mm inside its rim, at most tolerances from 0.05% up.
- **A helix about its own side (2026-12-25)** is not sound where the pitch is the side's length, the turns touching
  along the axis, nor with two separate sides on the axis.
- Not recommended: a mesh Boolean with perturbation (only as an explicit "approximate" mode).

### K5 STEP repair and accounting rules

Closed: the STEP corpus reads 9 of 9 as sound. For the next file that fails (BRL-CAD `conv/step`):
accept in model space by the file's tolerance, a ladder of faithful construction, safe repair,
tagged inference, one accounted result per entity; `repair_missing_singular_trims` for poles.
STEP's `newtonOnSurface` keeps its own steps (`srf.ProjectFrom` grew NIST_MBE_PMI_6's slivers).

Open: a STEP file read as a solid is checked only as the mesh it would have been, so a solid that
comes out unsound where the mesh is sound says nothing. The one case known, a blind nut's thin
shoulder, reads sound since 2026-12-13; two rims that near with their vertices at different angles
would still cross.

Open: a shape that can't be read exactly goes into the solid as its triangles, and the others keep
their faces (2026-12-14). The whole file is still a mesh where such a shape is an open shell, its
triangles don't close or cross, or they are more than 20000, and where a placement mirrors its
shape. A group with both a shell and a mesh would lift that, which every feature would have to take.
A Boolean through the triangles of a thread fails for one cut in seven or more, and is said to.

## Features

### STEP to AP242

Code: `pkg/export/step*.go`, `pkg/persist/step`; `doc/dev-notes/step.md` holds the rules of AP242
edition 4, where we stand on each, and the exchange check (`scripts/step-exchange.sh`,
`TestExchangeFixtures`), run before and after each change.

| Item | State |
|---|---|
| PCURVE, PMI, layers, ed. 4's tessellated B-rep and UUIDs | Not read or written; PCURVE only if a receiver is seen to rebuild our trims badly |

### F5 Small UI and CLI conveniences

| Item | State |
|---|---|
| Constraints offered while a line is drawn | Worked out before the point follows the mouse (`dragNewPoint`, `pkg/ui/mouse.go`), so one fast move to a place shows the offer of the place before; an arc's are worked out after |
| An arc tangent somewhere along it | Tangent at its ends only (`doc/dev-notes/arcs.md`); a circle touches anywhere |
| Find Command puts an entry that can't run before ones that can (seen 2026-12-29) | "cut" with nothing selected lists the grey Edit > Cut first, and Enter does nothing (`runFound`, `pkg/ui/commands.go`) |
| Constraints and the section view take only a flat face an entity makes | A chamfer's face is not taken, and the message still asks for "a face" (`MenuSectionView`, `pkg/ui/section.go`) |
| Messages that no longer say what is so | `ErrChamferTooFine` says a thread is too fine where it is too coarse (Tr12x3); Shell Solid's error lists only prisms and one lathe; Check Solid's overlap says "union" where the screens say "add material"; Fillet's says an edge's own radius works only where it meets no other rounded edge |
| A theme that follows the desktop while the program runs | "As the desktop" is read at the start and when it is chosen (`doc/dev-notes/themes.md`); takigo has no notice of a change. The browser version follows it |
| Stopping a long check | Show Interfering Parts, Clearance and Walls and their script calls (`Assembly.InterferencesContext`, `ClearancesContext`, `WallThicknessContext`) can be stopped (`doc/dev-notes/progress-window.md`); the browser, with one thread, runs them to their end |

### F6 IGES import and export

Neosolve reads and writes IGES. STEP covers the exchange; take it when a user asks.

### F9 Mechanisms

Built; `doc/guide/mechanisms.md`, design in `doc/dev-notes/f9-mechanism-plan.md`. Left, until asked
for:

| Item | Size |
|---|---|
| A 3D sketch as a member | not planned |
| A gear mate of two parts on one shaft (`MeshRunsOut` refuses it): the turns counted from a third part, the carrier, picked with them | S |
| A sketch between parts that both reads a part and holds one (split it: mates lent, the rest after) | S |

### F8 TeleSAPR in a browser

Built: `cmd/telesapr-web`, `make wasm` (`doc/dev-notes/browser.md`). Left:

| Item | Size |
|---|---|
| Module size: 44.8 MB after `wasm-opt`, 12.96 MB gzipped on 2026-12-14; 39.0 and 11.47 on 2026-11-04 (`doc/dev-notes/browser.md` Size) | open; nothing cheap was left in November, what came in since is not looked into |

## Waiting for the user

| Item | State |
|---|---|
| What to take back from "Parked" | Every row there is a proposal |
| What the review took in without being asked | B3 (16.11), G4 (17.4) and S3 (17.5) are built; the user may still disown them |

## Parked

Each stays out until its reason stops holding.

| Item | Reason |
|---|---|
| E12 general shell | Open-ended; patch offsets size faces whose offsets don't cross themselves |
| Topology made by the kernel (9.2) | Derived topology costs 7 ms for 270 faces; no feature needs identities kept through a Boolean |
| The section view saved in files | View state; goes with saved views, which nothing plans |
| Open thread ends in STEP | Closing them would invent geometry |
| CSG and swept solids in STEP | No vendor file in the corpus has them; the export half is cheap once the group tree is walkable |
| The ray-cast oracle (K2) for lofts | Refused by name (`check.ErrUnsupported`): a loft's surfaces are the kernel's own construction, so rebuilding them would repeat it, not check it |
| A chat window, an HTTP transport | "An MCP server, and nothing else" until a user needs more (`doc/guide/ai.md`) |
| MCP resource subscriptions (`resources/updated` when the drawing changes) | Few clients act on them, and they need an event stream from the window, which the socket protocol does not have; a resource is read again when it is attached (`doc/dev-notes/mcp.md`) |
| `make ai-eval` | Needs a model and an account, outside CI; sessions recorded with `mcp --record` replay in the tests without one (`doc/dev-notes/mcp.md`) |
| Tolerances per edge and vertex | Healing within a file's tolerance suffices so far |
| Generated entities left out of `.tlspr` | Possible behind the version number; no need yet |
| Threads: tapered (NPT, BSPT), variable pitch, a fastener library, a thread attribute in STEP | Never asked for |
| Scripting: a startup script, `--watch`, menu items made by scripts, zoom to fit | Never asked for |
| The bit-exact scaffolding: `pkg/libm`, `CxxSort`, the FMA build rules | Replacing it moves every golden for nothing |
| A mesh Boolean fallback with perturbation | Conflicts with "never silently wrong geometry" |
| Sheet metal, direct modelling, tolerancing, CAM, simulation (forces, contact, dynamics) | Each an XL product of its own; [F9 Mechanisms](#f9-mechanisms) is constraint kinematics of rigid parts, not simulation |
| Dual contouring | A mesher for sampled fields, not an exact B-rep (`git show 39142006:doc/notes/dual-contouring-fit.md`) |
| `.tlspr` read and written as streams | P5 of `doc/dev-notes/performance.md`; no user has waited on it |
| A wasm build in CI (F8) | Postponed by the user 2026-11-04. Nothing builds or tests the js/wasm target, so a change can break it unseen until `make wasm` is run by hand |
