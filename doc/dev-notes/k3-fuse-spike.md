# K3 spike: fuse first (2026-11-04)

Refreshed 2026-12-25 (left3-twofaces): a round moved to touch a plane is left as drawn where that
makes a wall of no thickness, and faces that nearly touch along a line are meshed by the gap at each
point. See "A cutter nearly touching two faces" and the two sections after it, at the end.

Refreshed 2026-12-25 (left3-nearmiss): faces that cross within a tolerance of each other, their sides
told by their tangent planes, and the lenses between them. See "Near misses" at the end.

Refreshed 2026-12-25 (left3-bars): the four rounded bars the sweep had left, one of them wrong without a
word, and what a sweep a hair off flush found beside them. See "Rounded bars a hair off flush" at the end.

Refreshed 2026-12-25 (ssleft-mesh): a helix about a side of its own profile, and what the mesh
Boolean leaves open. See "A helix about its own side" and "What a mesh Boolean leaves open" at the end.

Refreshed 2026-12-25 (solvespace-left): a loop inside a patch of each solid is marched round at a
coarse chord tolerance too (`marchLoop`), and any Boolean that fails is made again at a finer one
(`retryOpen`): "A loop lost at a coarse tolerance" and "Every failed Boolean is made again finer".

Refreshed 2026-12-25 (ssleft-bolts): curves that cross a face within one chord, and the side of a
face told from its chord's middle. See "Bolts and their heads".

Refreshed 2026-12-25 (ssleft-seam): a march along a line two faces only touch along is no curve of
theirs ("A loop along a line of touch"), and a marched curve along an operand's marched edge takes its
points ("Two cuts to one depth"), and a seam beside where two equal cylinders touch is turned onto the
point ("A seam beside a touch"). All at the end.

Refreshed 2026-12-25 (solvespace-left): a curve from an ordinary crossing to a vertex is marched, and a
curved edge is split where a straight one runs through it ("A ridged roller, notched").

Refreshed 2026-12-25 (ssleft-rounds): vertices and edges nearer each other than any chord keeps apart.
See "Nearer than a chord keeps apart" at the end.

Refreshed 2026-12-24 (near-mesh-warning): a mesh kept off its faces is told of ("Where it is given
up" under `nearMesh`).

Refreshed 2026-12-23 (arm64-engaged-threads): the engaged threads' "wrong volume" on arm64 was the
right volume of a cap placed elsewhere ("Threads screwed into each other", "The plane").

Refreshed 2026-12-14: threads beside a chamfer's cone, a fine ridge beside the cone it comes out of,
threads nearer than the chord tolerance (`trimsOpen`, `retryFiner`), and the meshes of faces nearer
than their chords sag (`nearMesh`). See the last four sections.

Refreshed 2026-12-12 (k3-thread-flanks): threads that overlap thinly or lie on each other are
intersected. See "Threads screwed into each other".

Refreshed 2026-12-10 (review-helix-kernel): a helix whose own turns meet unites its half turns
as a balanced tree, a level's unions at once (`joinPairwise`); forty turns in 11 s where they
took 35. See "Half turns united as a tree" under "Loops turned onto each other".

Refreshed 2026-12-08 (k3-cone-less-block): a patch's outline is classified by an edge with a
length on the surface whether or not a line was mended to its pole (`middleOffPoles`); the lathed
cone less a block whose side runs down its axis is sound at every turn. See "A cone less a block
over the lathe's start" at the end.

Refreshed 2026-12-08 (helix-leftovers): the chord tolerance's flip on the mirrored helices was the
thinning, which left one side of an edge points the other had dropped; with it and two more causes
fixed, the helices are made at every pitch and turn tried, and a helix whose own turns overlap is
the union of its half turns where no point lies in three. See "Helices, the leftovers" under
"Loops turned onto each other".

Refreshed 2026-12-08 (k3-tangent-cutter): a curve that crosses a surface at a grazing angle has
the crossing bisected along the curve where refining its chord's hit ran off to the mirror-image
crossing (`crossingAlongTrim`, `bisectCrossing`); the bored rod's cutters crossing the bore at
1.25° to 2.5° are made, and under about a degree at 0.1 mm they are refused, by test. See "A
cutter crossing a bore at a grazing angle" at the end.

Refreshed 2026-12-06 (k3-circle-across-edge): a curve whose chord crosses another face's side
just off its curved edge is split where the curve itself meets the edge (`splitByTrimCurve`);
the pen cap's slotted gullies are sound at 0.02 mm. See "A circle across an earlier cut's edge"
at the end.

Refreshed 2026-12-06 (k3-helical-unused-curves): the helix rules keep to the other operand's
patches of a helix, so a multi-start thread's blank is left to the march and its seams; see rules
3 and 7 under "Helical patches, the rules built".

Refreshed 2026-12-06 (k3-helical-patches): loops either side of a helix's axis whose turns run
into each other or touch are united for whole turns at a pitch of 10 and 12 (rectangles 6 high),
by rules that hold only in a Boolean whose operands share a screw (`srf.markHelixMates`); other
pitches and turns stay refused. See "Helical patches, the rules built" under "Loops turned onto
each other".

Refreshed 2026-12-06 (k3-loft-near-edge): a cut whose side runs beside a curved edge, inside the
face by less than the chord's sag, keeps its curve on the face (`sideByTrimCurve`), and a march
started in the middle of its curve goes on the other way (`intersectByMarching`); the pen cap's
gully lofts are sound at 0.1 mm. See "A cut beside a curved edge" at the end.

Refreshed 2026-11-29 (k3-turned-overlap-spike): loops on opposite sides of a revolve's axis
revolved past half a turn are united (three causes in `pkg/srf`); the overlapping helices stay
refused, diagnosed. See "Revolves past half a turn, helices diagnosed" under "Loops turned onto
each other".

Refreshed 2026-11-29 (helix-self-overlap): a helix whose own turns overlap or lie on each other is
refused (`ErrHelixTurnsOverlap`); see "A helix meeting its own turns" under "Loops turned onto
each other".

Refreshed 2026-11-29 (solid-silent-wrong): loops on opposite sides of a lathe's axis whose turned
shapes overlap or touch are united, not appended; where the union fails (a revolve past half a
turn, helices) they are refused by name; a fitted sweep whose profile reaches past the centre of
its path's bend is refused as a straddle. See "Loops turned onto each other" and "Fitted sweeps
straddling" at the end.

Refreshed 2026-11-27 (k3-exact-touch): two circles touching exactly are sound by every Boolean,
the touching point found where an exact curve touches the other surface tangent
(`srf.exactTouch`, `TestBooleanTouchingRingExact`); the chamfer beside the ledge at 0.500 still
needs `footClearSize`, its mesh open at the sliver beside the point. See "Touching exactly, the
point found".

Refreshed 2026-11-23 (sweep-cubic-corner-joins): the sweep corner beside a cubic's failing joins
were found to be the path coming back over itself, not the corner: runs cut again where they come
back, a twist held off them, and the topology's Euler count of a hole touching its face's rim. See
"Runs cut again where the path comes back" at the end.

Refreshed 2026-11-19 (ledge-touch-finechord): where a chord of an exact curve crosses a surface
the curve misses by more than the chord tolerance, the split is dropped and the chord halved
(`srf.missesCurve`, `srf.halveMissed`); two circles in one plane, one just inside the other, are
sound by every Boolean (`TestBooleanTouchingRingSweep`). See "The ring below a ledge's foot".

Refreshed 2026-11-23 (fillet-runoff-cuts-cross): the circles touching exactly, spiked and not
kept; see "Touching exactly" at the end.

Refreshed 2026-11-19 (ledge-cutback-35): a ray's hit near a curved trim whose chords sag past
the chord tolerance (a long arc cut into the most chords a curve may have) is not trusted within
the sag (`srf.curvedClearance`); a cut whose circle touches a curved side's foot circle on a
ledge's top from inside is made where the circles cross. See "The ring below a ledge's foot".

Refreshed 2026-11-19 (ledge-cut-past-side): a disc united with one of its radius standing on its
top or bottom, sharing the plane and the side, is sound (`onEdgeCurve`); putting back a ledge's
ring below a fillet past a disc's rim was made sound by three more changes and not kept. See "The
ring below a ledge's foot" at the end.

Refreshed 2026-11-19 (fillet-curved-side-cut): the fillet past a curved side carried on above its
face is made, the cutter less what stands above the face cut back at the tangent edge by three
changes in the marcher and the classification; a hole's rim chamfered into the ledge within the
side is made by comparing only what lies past the side. See "The fillet past a curved side
carried on" at the end.

Refreshed 2026-11-18 (k3-coincident-curved): a face on a cylinder or cone lying on one of the other
operand's, the two cut into patches at other angles round the axis, is joined by every Boolean;
the fillet past a curved side carried on above its face still is not. See "Coincident curved faces
cut at other angles" at the end.

Refreshed 2026-11-18 (k3-turned-copies-left): the six turned-copies cases left are sound, an
outline's corner on an equal-cylinder ellipse now cutting it; see "The last six" at the end.

Refreshed 2026-11-18 (k3-turned-copies): the union of a Rotate's copies of a cut drawn in a plane
through the axis with a corner on it, the decorative tube's triquetra, is sound and taken at once;
see "Turned copies meeting face to face" at the end.

Refreshed 2026-11-09 (rd13-sweep-cubic-paths): the sweep corner beside a cubic is made on
twisted, held, rounded and closed paths too; see "Twisted, held, rounded and closed paths" at the
end. Before that, 2026-11-09 (rd12-k3-graze): the sweep corner's last 4 circles are made, and what
made them fail was not the corner's fill; one of the two open fitted-tube Booleans is sound, the
other is the mesher's. See "The path coming back across itself".

The roadmap's rule for a kernel item: a spike on its hardest fixture before it is sized. This is
the spike for what was left of K3, "fuse first, then classify by identity" (BRL-CAD libnmg), run on
2026-11-04 from devel `3b4c15d6` on branch `rd7-k3-fuse-spike`.

## The fixture

Every contact sweep in `pkg/srf` passed before the spike, with no failures allowed, so none of
them was the hardest case. The spike built one instead: the regime fuse-first exists for. Two
solids touch, stand off by a hair, or sink in by a hair, at 17 offsets from 3e-7 to 3e-2 mm on each
side and at 0, turned off every axis (0° and 35°), at chord tolerances of 0.1 and 0.01 mm, by
union, difference and intersection: 816 Booleans. The fixtures are in
`pkg/srf/contact_near_test.go`:

| Fixture | Contact |
|---|---|
| `stack` | A block standing on another, partly over its edge: face on face |
| `side` | A block beside another: face on face, sideways |
| `flushtop` | A block inside another, its top at the other's top: coplanar faces, with walls touching |
| `cylinder` | A lathed cylinder standing on a block: a circle's disc on a face |

A result counts as right if it is made, its mesh is closed where it has volume, and its volume is
the exact one. Where the offset is within the chord tolerance, a volume off by up to the contact's
area times the offset is also right: that is the result of taking the offset for none.

## What the probe found on devel

150 of the 816 were wrong:

| Outcome | Count | What a user sees |
|---|---|---|
| Boolean failed | 114 | A problem on the group |
| Mesh not closed | 33 | A problem on the group (naked edges) |
| Volume off, mesh closed | 3 | Nothing: silently wrong |

Every wrong case was at an offset under the chord tolerance and above zero: from 3e-7 up to 1e-3
at the 0.1 mm tolerance, and in the band 1e-6 to 1e-4 a block's thin protrusion (`flushtop`)
failed every time. Exact contact (offset 0) was right in all 48 cases, as K3's earlier work made
it. At offsets of 3e-3 and more, nothing failed.

The probe also found a defect that has nothing to do with contact: a turned lathed cylinder and a
block 4 mm apart failed to unite at 35° and 90° (`TestDisjointTurnedCylinder`). The plane of the
block's top crosses the cylinder's surface where it extends past the patch, so the circle there is
an intersection of the two surfaces but on neither solid. `addExactIntersectionCurve` keeps a curve
if one of its points has its closest point within each patch's parameters, and the closest point
of a point off the patch's end came back within them. The cylinder's side then took the circle as
an edge along its own end, the two cancelled, and its trim did not close.

## What was built

These and the curved work below are on the branch and pass every test in the repository but one
golden that fails on devel without them (below).

1. **On-patch check** (`pkg/srf/surfinter.go`): a point of an exact intersection curve counts as
   within a patch only if the patch's point at its closest parameters is within twice the chord
   tolerance of it. `TestDisjointTurnedCylinder` fails without it at 35°.
2. **Fuse planes first** (`pkg/srf/boolean_snap.go`, `snapToPlanes`, called first in
   `MakeFromBoolean`): where a planar patch of the second operand is parallel to one of the
   first's, their boxes overlap, and it lies more than 1e-9 and less than a tenth of the chord
   tolerance off it, every point of the second operand on that patch's plane (patch control points,
   curves' control and pwl points, trims' ends) moves onto the first's. Until 2026-12-25 it was every
   point within twice the distance ("Rounded bars a hair off flush"). The
   second operand is copied first; nothing moves if no plane is near. The first operand never
   moves, so the model before a feature keeps its geometry.

With both, the probe has 0 of 816 wrong (`TestNearContactSweep`, all 816 under `TELESAPR_SWEEP=1`,
120 sampled otherwise). Without the fuse it has 150 wrong. The fuse distance was chosen from the
probe:

| Snap within | Wrong of 528 (first probe, offsets to 1e-3) |
|---|---|
| none | 150 |
| chord / 100 | 18 |
| chord / 10, any point near a plane | 12 |
| chord / 10, matched planes only, points within 2 × that | 0 |
| chord | 0 |

A tenth of the chord tolerance keeps a gap a user drew if it is wider than a tenth of what the
mesh can show, and closes one the mesh could not show anyway. Moving single points near any plane
of the first operand, as the first prototype did, bent a plane of the second where only part of
it was near (a block partly over the edge): the second operand's planes are matched whole, and all
their points follow, the turned ones a little off by rounding.

**Golden movement:** none. The floor of 1e-9 keeps points that lie on a plane but for rounding
where they are, so every exactly coincident model regenerates to the same bits. `make test-fast`
and `make test` on the branch fail only at `TestSolidGoldens/shell-step`, which fails the same way
on devel `3b4c15d6` without the spike: `rd7-shell-inside-corner` wrote that golden before
`rd7-k3-flush-trims` moved the trims of flush cutters, and the two were merged in that order. It
needs a regeneration of its own on devel.

**Cost:** one pass over both operands' planar patches, pairs pruned by their boxes, and one over
the second's points if a plane matched. It is not measurable in `pkg/srf`'s tests.

## Curved contact

`TestCurvedContactSweep` (`TestCurvedContactProbe` until 2026-11-05, behind `TELESAPR_K3_PROBE=1`) takes what the planes leave, 108 Booleans each
(offsets from -1e-2 to 1e-2, two tolerances, two turns, three Booleans), counting those that fail
or leave the mesh open:

| Fixture | devel 2026-11-03 | With the on-patch check | With coaxial fuse and identity |
|---|---|---|---|
| `pin`: a lathed rod in a lathed tube of its bore | 84 | 77 (all 12 at offset 0) | 0 |
| `ball`: a ball resting on a plate | 14 | 12 | 12 |
| `lying`: a cylinder lying on a plate | 30 | 30 | 30 |

An extruded pin in a bore drilled through a block, the way a model is drawn, failed every Boolean
at offset 0 and at every offset under the chord tolerance; `TestPinInBoreSweep` holds it and the
lathed pair, 216 Booleans, none failing now.

Two causes, two changes, both on the branch:

1. **Classify by identity** (`classifyEdgeOn` in `pkg/srf/raycast.go`): the bore's side was
   classified at a point on the pin's seam, where two of the pin's patches meet. The edge's normal
   in the bore's surface is taken along a chord in the patch's parameters, and on a cylinder it
   dips off the surface by its curvature (a direction cosine of -0.017 with the pin's normal, past
   `DotProductTol`), so the pin's two faces read as both on one side, and the bore's side was kept
   inside the pin. Now, where the classified patch is known (`makeCopyTrimAgainst` passes it), the
   two faces at the edge are smooth across it, and the one that runs on into the classified patch
   lies on it (a probe a quarter of the edge into it, within a tenth of the chord tolerance), both
   sides are coincident, same or opposite by the normals. This is the "on-shared and on-anti by
   identity" of the roadmap, for curved faces, done at the one place the probe needed it.
2. **Fuse coaxial cylinders** (`snapToCylinders` in `pkg/srf/boolean_snap.go`, after
   `snapToPlanes`): a circular side of the second operand coaxial with one of the first's within a
   tenth of the chord tolerance, its radius off by more than 1e-9 and less than that, is scaled
   about the axis onto the first's radius, with every point of the operand about that axis from a
   little inside its radius to a little past its arcs' middle control points. The points move by
   the exact difference: `Equals` takes a move of 1e-6 for none.

Not done: tangent contact, and it is less than it looks. At exact touching, the 6 cases that "fail"
are unions with the right volume (the ball's and the plate's, to 1e-9) whose mesh `meshIsSound`
refuses: a ball touching a plate at a point, or a cylinder along a line, unite into a solid that is
not a manifold there, so the open mesh is the truth, not a defect. Sunk a hair (1e-6 to 1e-3, the
other 36), they meet in a disc or a strip of width 2·√(2rε): 0.08 mm wide for a ball of radius 3
sunk 1e-3, under the chord tolerance of 0.1 mm, so the mesh cannot show it. Fusing them to touch
would give the non-manifold union instead. Neither is the Boolean's to mend: the first is a
question of what to report (a problem on the group saying the parts touch at a point or a line),
the second the mesher's (K4).

## Sizing and plan

Done on the branch, mergeable: the planar fuse, the coaxial fuse, classification by identity at a
smooth edge, and the on-patch check (sizes S each, together about a day of this spike). What is left
of K3 is **S to M**:

1. Tangent contact (`ball`, `lying`): report a union that touches at a point or along a line as such,
   a problem on the group, instead of "naked edges". A sliver under the chord tolerance where they
   sink a hair is K4's.
2. Coaxial cones and spheres on spheres, by the same pattern as the cylinders, each with a probe
   like `TestPinInBoreSweep` before code.
3. Offsets past a tenth of the chord tolerance and under it (`TestPinInBoreSweep` leaves them out):
   two sides that close cross within their chords. That is a mesher's problem (K4: a mesh shared
   along the meeting curve), not the Boolean's.
4. Fuse the first operand onto the second's planes too, only if a case turns up where the feature
   is the exact one and the model before it is off by a hair.

Since the spike (merged in `a68c4c8b`):

- Item 1's report is built: Check Solid, and `Analyze().Check()`, say where a group's part and the
  solid before it touch only at a point or along a line (`touchAt`, `pkg/check/touch.go`;
  `Report.Touches`, `Report.TouchAt`; `TestCheckPartsTouching`).
- Item 2 is built: `snapToCones` and `snapToSpheres` (`pkg/srf/boolean_snap_revolved.go`), after
  `snapToCylinders`. A cone in a countersink of its angle is right in all 96 cases within the fuse
  (`TestCoaxialContactSweep`). A ball in a seat of its radius was not: 50 of 96 within the fuse
  left the mesh open at the seat's rim, where the seat's marched curve and the ball's did not
  meet.
- The ball in its seat is right in all 96 since 2026-11-04 (rd8; `TestCoaxialSeatSweep`, the probe
  made a test). Three changes, each needed:
  1. A plane meets a patch on a sphere in an exact circle (`intersectPlaneAndSphere`,
     `pkg/srf/surfinter_sphere.go`, tried before marching): the circle is cut where it crosses the
     patch's four sides and its face's outline (found by bisection along them; a face trimmed by
     a curve that isn't exact is left to the marcher) and kept where it lies on the face, in
     rational quadratic arcs of a quarter turn or less. The seat's rim and the ball's crossing of
     the block's top are then the same exact curve, and the second Boolean follows the first's
     points (`findExact`). Alone, this made it worse (96 of 108): the classification then saw
     the rim edge on both shells and misread it.
  2. Edge on edge (`classifyEdgeOn`): where one of the two faces at the other shell's edge is
     curved and lies on the classified surface, and the faces aren't smooth across it (the seat's
     sphere and the block's top), the side that runs onto that face is coincident and the other is
     classified against the other face. Taken as the tangent case, the edge's normal, along a
     chord, dips off a sphere by its curvature (a direction cosine of about chord/2r, against
     `DotProductTol` of 1e-5) and both sides read as outside.
  3. Edge on surface: the true rim lies a sag outside the seat's chorded trim, so
     `classifyOnCoincident` takes a curved face whose trim misses the point by less than the
     chord tolerance; and where the classified surface and the face it lies on are both curved, a
     side that runs onto the face within its trim is coincident although `ClassifyRegion`'s
     normals, dipped the same way, said inside or outside (both sides of a seat's rim at chord
     0.1).
  Changes 2 and 3 are taken for patches on spheres only (`isSpherePatch`): for every curved face
  they moved results that were right, threads, text wrapped on cylinders and cones, and a chamfer
  running off a curved end (`make test-fast` on the branch). The chord's dip is the same on any
  curved face, so the narrowing is a limit of these rules, not of the cause.
  No golden moved (`make test` and `make test-heavy` on the branch). A first version cut the
  circle only at the patch's sides and broke a hemisphere read from STEP cut by a block
  (`TestSolidBooleans`, `sphere_dome`): its patches are trimmed along a meridian inside them.
- Sunk a hair under the CDT (`TestCurvedContactProbe`, now `TestCurvedContactSweep`): ball 3 of 108 (12 under the ear clipper, 4
  on devel with the CDT before the changes above), cylinder lying on a plate 30, as before. Those
  are slivers under the chord tolerance, the mesher's.
- `shell-step` was regenerated on devel with the rest of the round.
- A shell's inside leaving a revolve's edge at an inside corner beside a cone, sphere or torus
  (rd8, `pkg/topo/shellrevolve_step.go`, `cornerOut`) does not lie on the face beside, so needs
  no coincident curved contact: it leaves the corner at an eighth of a turn from that face into
  the empty wedge, and touches the solid only along the corner's circle. The Boolean then keeps
  two edges there, each with one kept face: the solid's face with the face taken away, the
  inside's wall end with the part of the inside outside the solid. Both are exact circles, but
  their points can differ (a cove's torus edge takes one more near its seam), and the mesh was
  open along the corner. `joinOrphans` (`pkg/srf/boolean_orphan_join.go`, after
  `moveOrphanTrims`) joins two such curves, running between the same ends along one exact curve,
  into one between the two kept faces along the points of both.

## Resting on a plane (rd9, 2026-11-05)

What the probe still had wrong, measured again after the CDT's sag change: ball 3 of 108, cylinder
lying on a plate 30. Broken down, nearly all were failed Booleans, not slivers in a sound mesh:
sunk 1e-5 below the plate, its plane cuts the cylinder in two lines 0.0126 mm apart, along both
sides of the patch seam at its lowest line, and the strips of side and cap between them trim to
nothing that closes (`AssemblePolygon` fails on edges of 0.003 in u). The cure is the fuse's, for
the case the coaxial snaps leave: `snapTangent` (`pkg/srf/boolean_snap_tangent.go`) moves the
second operand whole, rigidly, along a plane's normal, where a cylinder's side parallel to that
plane, or a ball, is off touching it by more than `snapPlaneFloor` and less than a tenth of the
chord tolerance, either operand's round on the other's plane; every match must ask the same move.
After it the probe, now `TestCurvedContactSweep`, has every Boolean of the pin and the ball sound,
and of the cylinder all but the unions within the snap's reach: two solids touching along a line,
their volumes added, no manifold there, as the true union is (Check Solid's `Touches`). Standing a
hair off, within the reach, now unions to the same touching pair where it gave two apart: as a
block a hair off another's top stands on it. (Since 2026-12-25 one sunk a hair is united as drawn, and
a hole a hair from a face is cut as drawn: "A cutter nearly touching two faces", at the end.)

The seat's coincident rules (changes 2 and 3 above) were not widened past spheres: the sweep has no
case left they would change, and on every curved face they moved threads and wrapped text.

The libnmg plan's other parts were not needed by any probe case: vertex-to-vertex fusing past
`fuseVertices`, splitting edges at vertices on them, and point-in-solid by several rays with explicit
grazing results (`raycastClass` already tries 16 directions).

## Touching tangent at a point (rd9, 2026-11-05, tried, not kept)

Two exact tubes of one radius whose axes cross square meet in two ellipses that cross at the two
points where the tubes touch tangent. Every Boolean of them fails, whatever the lengths past the
crossing; tubes of radii 1 and 0.999 are sound. The march along a branch reaches a point where
the normals' cross product, its direction, shrinks to nothing and turns over, and followed on it
goes back the way it came; the loop finder (`marchLoop`) took such a there-and-back for a loop,
its step growing near the point (the surfaces lie so close there that a long step projects
anywhere along them) until it jumped back to its start.

Tried, on a branch:
- `marchFrom` ended a curve where the sine between the normals would fall to nothing within the
  next step and the surfaces lay within a tenth of the chord tolerance with parallel normals there,
  every branch ending on the same point; a curve ending so takes one seed, so a seed left alone
  was still marched. `marchLoop` refused a loop through such a point, and steps projected more than
  60° off their way. The Boolean was marked, and its difference (two pieces meeting at the point)
  refused.
- Union and intersection came out sound for 32 of 32 pairs with the patches' seams away from the
  points (more than about a tenth of a radian), the intersection the Steinmetz solid's 16/3 r³
  within the chords' bound. A seam through a point still fails: the seeds there are both
  patches' corners.
- Not kept: the rule also ended curves on thread models (`TestOpenDamaged/thread/face_m8`,
  `screw_bsw`), at points on the rod where a ridge's surface comes tangent to it, and the
  regeneration hung (over 30 minutes; 10 s without the rule). Requiring the normals to part past
  the point at the rate they came together did not stop it.

Next: take the touch only between surfaces known to be quadrics (circles extruded or lathed),
or find the point by Newton on both surfaces with parallel normals rather than by extrapolating
the march; then look at the sweep's case, where a lead's flat end lies a grazing distance from the
point and a fitted tube's skin is off an exact one by more than the touch allows.

## Equal pipes crossing, exact (rd9, 2026-11-05)

On two cylinders of one radius r whose axes a and b cross at o, a point's distance from either axis
is r, so (p−o)·a = ±(p−o)·b: the intersection lies in the two planes through o with normals a ± b,
and on each it is the first cylinder's circle moved along a onto the plane, an affine image of a
circle, exact as rational quadratic arcs (the map moves control points and keeps weights). Both
ellipses pass through o ± r (a×b)/|a×b|, where the cylinders touch tangent. `intersectEqualCylinders`
(`pkg/srf/surfinter_tee.go`) takes that case before the marcher, for patches `IsExtrusion` of a
circle (`IsCircle`) of radii within `lengthEps` and axes within `lengthEps` of crossing: it cuts
each ellipse at the touching points, at the crossings of both patches' sides and their faces'
outlines (a side lies on its cylinder, and a cylinder meets the plane in the same ellipse, so the
plane's sign along the side finds them), and keeps the spans whose middle lies on both patches.
An operand's own exact edge passing through a touching point is split there in
`MakeCopySplitAgainst` (`touchesOn`): a tee's branch ending at the main pipe's axis has its end's
rim through both points, and without a vertex there its chords crossed the pipe's mesh beside them.

`TestBooleanEqualCylindersCrossing`: 48 pairs (crosses and tees, 90° to 45°, the circles' seams on
the touching points and off), every Boolean sound and within the chords' bound of the Steinmetz
16 r³ / (3 sin θ), but 3 of the 12 tee differences at 45°: the branch's end rim lies inside the pipe
but nearer it than the pipe's chords within a chord tolerance's reach of the touching point, and
the two meshes cross there (faces closer than the chord tolerance, the mesher's). Regeneration
checks no mesh, so `failCrossingTouch` meshes the result of any Boolean of equal crossing tubes and
fails it if the mesh crosses itself or opens: the group says the Boolean failed, as before the
change, instead of showing a solid that isn't sound. It costs one more triangulation of such a
Boolean. Threads are not
touched: the rule asks for two cylinders of one radius, which a thread's ridges and rod are not
(`TestOpenDamaged` and `pkg/sketch`'s thread tests keep their times).


## Between a tenth and the tolerance (rd10, 2026-11-05)

What the fuses left: faces off each other by more than a tenth of the chord tolerance and less
than it. `TestBetweenContactSweep` (`pkg/srf/contact_between_test.go`) takes the curved fixtures
of the sweeps above (a lathed pin in a tube, a pin in a drilled bore, a cone in a countersink, a
ball in a seat, a ball on a plate, a cylinder lying on one) at 0.15, 0.3, 0.6 and 0.9 of the
tolerance either way, two tolerances, two turns, three Booleans: 576. A probe over the planar
fixtures of `TestNearContactSweep` (stack, side, flushtop, a cylinder's end on a block) at the
same offsets had all 384 right, so planes are left as they are.

Before: 143 failed and 31 left the mesh open (pin 32, drilled 32, cone 53, seat 51, ball 6), all
coaxial pairs within 0.6 of the tolerance and balls sunk into the plate. Regeneration meshes no
group, so the open ones showed as solids.

The fuse can't simply reach further: a gap a user drew wider than a tenth of the tolerance was to
stay. So it reaches further only where the result as drawn is bad. `snapBetween`
(`pkg/srf/boolean_snap_between.go`) runs the coaxial and tangent fuses with their radius or gap
window widened to the chord tolerance (the axes still within the tenth); if that moves nothing,
nothing more is done and no mesh is made. If it moves something, the Boolean is made as drawn
first, and if it failed or its mesh has naked or self-intersecting edges, made again from the
fused operand (`retryFused`). Kept if sound, with `SShell.Fused` the largest move of a grid over
b's curved patches (control points move further: an arc's middle one by √2; a flat cap's
corners, outside its trim, likewise); `Group.noteFused` puts it on the group's note. Where neither
is sound and both operands are, the Boolean fails rather than show an open mesh.

After: 0 of 576 wrong. A pin over its bore is made to fill it, and its volume is the two's taken
as touching, off by at most the contact's area times the offset. A ball sunk 0.9 of the tolerance
into a plate moves up to touch it: the union then touches at a point, which meshes closed.

In the repository's tests (`make test-fast`, with a log of each trigger) the widened fuse moved
something in one Boolean: `TestThreadOnHoleAtRoot`, an M10 nut thread in a hole of 10, whose
thread's bore is 0.029 mm off the hole's at that model's tolerance. Its first Boolean as drawn
failed, and the group came out sound before too, by the thread's later tries; now that Boolean
is made, fused, and the group carries the note. No
golden moved.

## A fitted tube touching an exact one (rd11, 2026-11-05)

What the equal pipes left: a tube the kernel fitted (a sweep along a cubic, B-spline patches
fitted to the circle) against an exact one of the same radius, as at a sweep's sharp corner beside
a cubic, where the cubic's run meets the line's. They touch tangent at two points, where the
curves they meet in cross, and every Boolean failed as the exact pair's did: no fuse recognises
the fitted surface, and `intersectEqualCylinders` takes only exact circles extruded.

The marcher is not taught to find such points (rd9's rule found touches on threads and hung
them). The feature that builds the operands knows them: at a corner beside a cubic, the two runs'
sections at the corner are one profile turned about the corner's axis, so they share the points
where the outline crosses that axis, and the skins' tangent planes agree there. It hands them to
the Booleans as `SShell.Touch` (a Boolean's result takes both operands'; the sweep clears them
from its solid, so that a later Boolean with another solid ends no curve there).
`intersectByMarching` takes the points lying on both patches as sinks: a march whose step passes
within twice the chord tolerance of one ends there, a seed at one (an edge through the point) is
dropped, and a single seed left is marched too, since its branch ends at the sink, not at a second
seed. Nothing changes for operands with no touching points: no golden moved, no thread test slowed.

`TestFittedTubeTouchingExact` (`pkg/topo`): a fitted tube along z against an exact one along x,
crossing, a tee, and the corner's L, each ending in the plane through the other's axis, five pairs
of seams on the points and off: 43 of 45 Booleans sound, the intersections the Steinmetz solid's
share within 2%. The cross's intersection with seams at 0.3 and 0 and its difference with seams at
0.3 and 1.1 are left: their curves are complete, all four branches at each point, but a trim
doesn't assemble. Without the points 2 of the 45 are sound.

Tried, not kept: the runs carried a little past the corner, as they were (a lead of 0.05 of the
reach). Each run's end cap then lies a lead past the touching points, and its rim crosses the
other tube at a grazing angle a lead from the point, outside it by lead²/2r between the crossings:
the chords miss the crossings, and the rim's piece between them, within the chord tolerance of the
other tube, is classified as inside it and dropped, so the trims stay open. Splitting the exact
rim at its true crossings near a sink, seeding the march there and classifying such edges by their
distance found the curves but not a sound result in most seams; leads of 0.2 and more cleared the
grazing but left the fill too short to make at shallow corners (30°) and failed it at steep ones.
With no leads (each run ends at the corner, its cap on the corner's section through the points)
the joins close: the rectangles' and diamonds' leads were never needed either.

The sweep (`pkg/sketch/sweep_cubic_corner.go`, `sweep_cubic_corner_touch.go`): of the 60 corners
of `TestSweepSharpCornerBesideCubicSweep`'s grid at lead 10 (both orders, ±30° to ±150°, bends
−90° to 90°), circles 56 (0 before), a diamond 60 (12 before), bars both ways 60 as before. The
4 circles refused turn 150° with the cubic bent 90° the same way; there the corner's fill, two
exact equal tubes carried past the corner and intersected, fails, its caps' rims grazing the other
tube near the touching points as above.

## The path coming back across itself (rd12, 2026-11-09)

The roadmap had the 4 circles refused at 150° beside a cubic bent 90° the same way down to the
corner's fill, two exact equal tubes carried past the corner, whose caps' rims graze the other
tube. Instrumented, the fill was made every time (and is the same at a bend of −90°, which was
made: the cubic leaves the corner with the same tangent whatever its bend). What failed was the
join of the runs: at that corner and bend the cubic comes back across the line before the corner
(at z = 2.2 of a lead of 10, line first), so the cubic's fitted tube and the line's exact one, of
one radius with axes crossing, touch tangent at two more points, which no one had told the
Booleans. Every order of the joins failed, or joined with a topology whose Euler number the mesh
didn't share. The refusal, "the pieces either side, swept and joined, don't make a closed solid",
was by name, so the sweep test passed it.

Three changes, each needed:

1. The sweep finds where the runs' path pieces cross (`crossingTouches`,
   `pkg/sketch/sweep_cubic_corner_touch.go`, by `SBezier.AllIntersectionsWith` between pieces of
   different runs, a shared end aside) and gives the Booleans the points of the profile lying, in
   both runs' sections there, on the line through the crossing square to both tangents, as
   `cornerTouches` does at the corner: for a circle, the crossing ± r along that line. With the
   points, two of the six orders joined, but the mesh's Euler number was 4 against the
   topology's 2.
2. At each of those points the mesh had a second vertex 2.2e-4 along from it: the fitted tube's
   seam runs through the point (the profile's quarter points are on the line square to both
   tangents), meets the exact tube there at a grazing angle, both being tangent, and its crossing,
   refined, lands a little along it; the marched branches end at the sink, the seam's split
   doesn't, and the mesh is split between them. `MakeCopySplitAgainst` now splits a segment
   passing within the chord tolerance of a known touching point (`SShell.Touch`) at the point, in
   place of the splits within that reach of it (`snapToKnownTouches`, `pkg/srf/surfinter_touch.go`).
   Nothing changes for shells with no touching points, which every one but the sweep's runs is.
   Widening `dropSeedsAt`'s reach instead (chord/100 to twice the chord tolerance) changed
   nothing: the stray vertex was the seam's split, not a seed.
3. One case, cubic first, then joined with an edge through a triangle that `joinFlush` doesn't
   look for and Check Solid does: the line's end cap, lying inside the cubic's tube near where the
   cubic starts, overlapping itself flat. `topologySound` now also meshes the solid as the group
   holds it (united with nothing) and refuses an edge through a triangle counting faces lying
   flat on each other, as Check Solid does; the next order joined sound.

Of the 60 corners at lead 10 (both orders, ±30° to ±150°, bends −90° to 90°): circles 60 (56
before), rectangles either way and the diamond 60 as before. The four made are within 0.9% of a
sampled volume (the union of the two tubes, flat-ended, and the fill; the mesh is short of it by
its chords, 1%), where the runs counted twice where they overlap would be 29% over
(`TestSweepSharpCornerBesideCubicComesBack`). `TestSweepSharpCornerBesideCubicSweep` over its
whole grid (leads 5 and 20) holds.

`TestFittedTubeTouchingExact`: 44 of 45 (43 before). The cross's intersection with the seams at 0.3
and 0 failed by change 2's cause (34 naked edges before, sound after). The cross's difference with
the seams at 0.3 and 1.1 is not a trim: its trims assemble (two loops of the exact tube's patch
touching at the point, both outer, as `splitAtJunctions` and `FixContourDirections` make them),
both meshers mesh each face without a fold, and the edges flagged pass through the other
sheet's triangles. Near the touching point the difference has two sheets, the fitted tube kept
outside the exact one and the exact one kept inside the fitted, a gap (z² − x²)/2 apart, under
the chord tolerance (0.01) within about 0.15 of the point: the meshes cross there, as the exact
tees' at 45°. That is K4's, the mesher's.

Threads: no change can reach them (no shell of theirs has touching points, and the sweep's
changes are on its cubic-corner runs only). `pkg/sketch`'s thread tests took 955 and 975
processor-seconds before, 958 and 964 after; `TestOpenDamaged` 26 and 29 before, 26 and 26 after.
No golden moved.

Not done: touching points the marcher finds itself (target 3 of the round); the crossing touches
are found only where the feature's own path pieces cross exactly, as a path drawn in one
workplane does.

## Twisted, held, rounded and closed paths (rd13, 2026-11-09)

The corner's fill and the touching points are made from the two runs' sections at the corner
being one section turned about the corner's axis. Each run's fitted path moves the profile
relative to its own first frame, and the next run takes the profile from where the last left it,
turned by the corner (`sweepRuns.starts`), so that holds for any frames as long as the runs agree
at the corner (`pkg/sketch/sweep_cubic_corner_frames.go`):

- Held to a direction: each run's frame at the corner is the held one, so the corner is made only
  where the held frame before it, turned by the corner, is the one after it (`heldAgree`): the
  direction along the corner's axis. Held otherwise the sections differ and are refused by name,
  as the kernel refuses a corner between two lines (`topo.ErrPathCornerHeld`). Runs of lines and
  of arcs about the held direction stay exact. The runs' own corners between lines are now
  mitred exactly too (`rigidSteps`, where the line is longer than its mitres reach), which a
  fitted line beside a straight cubic needed: two fitted runs' coplanar flattened patches failed
  to join at a corner of 90° (held, bend 0; a closed loop of a straight cubic).
- Twisted: the runs twisted up to the corner, the twist spread over them by length, never joined
  (every twisted case of the table refused): the twisted skins overlapping inside the turn, beside
  an exact prism (the cubic alone twisted) as beside a fitted one. A hold at the runs' ends through
  topo's twist law (a `HoldEnds` option, reverted) slowed the twist there but left each skin in
  some 55 patches, with the same failure. Kept: the path is cut smoothly where the hold ends
  (`heldCuts`, `cutSmooth`), the stretches at the corner swept untwisted, and the twist spread over
  the rest at full rate from the cut, the runs meeting flush there. The hold is as far as a mitre
  would reach (the kernel's `holdReach`); where the cubic bends beside the corner, its tube
  overlaps the line's further, and the runs are tried again held twice as far (`holdScales`):
  bars 2×4 twisted, 36 of 60 made held twice as far alone (which left 150° nowhere to twist), 58
  held once and then twice. A path held whole is refused by name.
- A corner radius rounds the path's other corners and leaves the corner beside the cubic sharp
  (`roundCorners` skips a corner beside a free piece). A closed path rounded before this treated
  the cubic as a line beside such a corner and replaced it by one. The profile is checked clear of
  each arc's axis (`clearOfArcs`), as a rigid sweep's path is: a bar 4 wide at a radius of 2 made
  a shell of ten faces along one edge.
- Closed: the runs fitted untwisted come back turned about the tangent by the loop's holonomy,
  which is taken out as a twist on top of the user's whole turns (`closingTwist`), held still
  beside the corners as a twist is; the runs must then bring the profile back within `sweepTol`
  (`closes`). The last run ends flush on the first's start where the profile is, with no caps. A
  plane loop comes back unturned and its runs stay exact.

`TestSweepSharpCornerBesideCubicFramesSweep` and `TestSweepSharpCornerBesideCubicLoopSweep`, the
whole grids: 60 corners each (both orders, ±30° to ±150°, bends −90° to 90°, lead 10), bars 2×4,
a circle, bars 4×2, a diamond: held to the corner's axis 60, 60, 60, 60; twisted 90° 58, 43, 59,
56; rounded (radius 3 at a corner between lines after the cubic) 60, 51, 60, 59. Of 26 loops (a
line up through the profile, the cubic, two lines back): 26, 26, 20, 24; twisted a whole turn 20,
12, 16, 24. Every other one refused by name; none unsound. What is left are joins that fail, the
most of them round: twisted circles at 150° and with the cubic bent 90° against the line, circles
at a corner rounded after a cubic first, twisted loops. No change in `pkg/srf` or `pkg/topo`.

## Turned copies meeting face to face (k3-turned-copies, 2026-11-18)

The fixture is the decorative tube's triquetra (`TestRotateOverlappingCopies`, `pkg/script/api`):
six arcs of radius 3 about the corners of a triangle of side 3, one corner on the tube's axis,
drawn in the plane through the axis turned 30° and extruded 10 along its normal, turned 6 × 60°.
The copies' union failed from three copies, and `combineStepsInTurn` cut the copies from the tube
one at a time. Reproduced in `pkg/srf` alone (`TestTurnedCopiesUnionSweep`): the union of copies
0 and 1 is sound, and of those two with copy 2 it fails, at every chord tolerance.

The cause is not the axis or the corner on it. The triquetra's three-fold symmetry and the 60°
turns make curves of different Booleans lie exactly along one another:

- Two copies' cylinders (arcs of radius 3 extruded along normals 60° apart) are tangent to one
  circle about the axis, so their axes cross, and equal cylinders whose axes cross meet in two
  ellipses (`intersectEqualCylinders`). One of them lies in the plane through the axis halfway
  between the two copies' planes, which is a third copy's cap. The third copy's cap then meets
  each cylinder in that whole ellipse (`intersectPlaneAndExtrusion`), where the union of the two
  has it as an edge cut into two arcs at the touching point. The new curve was chorded afresh,
  its chords parting from the edge's by up to the chord tolerance, and neither the cylinder's
  trim nor the cap's assembled.
- The other way round: a copy's cylinder meets a cylinder of the union along an edge of the union
  (where a cap and that cylinder meet) over part of its length.
- Copies half a turn apart have their caps face to face, and each cap is trimmed by the copies
  beside it: the two caps are the same lens each side of the axis, each made in its own Boolean,
  their outlines the same ellipses chorded at other points.

What was built (`pkg/srf`; no golden moved):

1. A new exact intersection curve that runs along an operand's own curved exact edge bounding
   one of its two faces follows that edge's points there (`piecesAlongEdges`,
   `surfinter_along.go`): cut where the edge starts and ends, a piece the edge covers end to end
   is the edge's curve (followed by `findExact`, as an identical one always was), and a piece
   along part of an edge takes the edge's points between the piece's ends, not split again (the
   edge was split against the other operand already). Where both operands, or two curves of one,
   have an edge along a stretch, the first operand's first is followed (`oneAlongEach`). Only
   conics and higher: a line along an edge is split at the same points already.
2. Before the Boolean, the second operand's curved exact edges that run along the first's take
   the first's points over that stretch, in a copy of b (`fuseCoincidentEdges`,
   `boolean_fuse_edges.go`), keeping every point of b's where a trim or another curve of b ends
   (the first operand's curve is split there by `findVertsOnCurve`) and leaving a curve whose
   points are already the same within LengthEps as it is, to the bit: a loft drawn from a post's
   top shares the post's circle chorded alike, and taking the post's last bits moved the
   `loft-sides` goldens and lost the loft's side (`TestLoftAlongSides`).
3. `intersectEqualCylinders` cut its ellipses where a face's outline crossed the ellipse's plane;
   an outline lying in that plane (a third copy's cap holding the ellipse) gave cuts anywhere
   along the curve from the sign of rounding. Such an outline is skipped (`inPlane`).
4. The ring-seam rule of the trim (a curve along a dropped edge of the patch kept as the outline in
   its place) now asks first whether the curve, taken as an edge of the patch, would be kept
   (`keptAsEdge`): not where the patch beside it lies on a face of the other shell (two caps face
   to face, the curve where a third copy's side crosses their outline), nor where the patch is
   inside the other shell on both sides (the edge lying along the other's edge). Both were kept,
   and the trim held a dangling chain.
5. The raycast fallback of the edge classification skips a hit at the point itself on a face's
   surface just outside its curved trim (`raycastClass`, `SInter.outsideTrim`): an edge of the
   second operand lay in the plane of a cap of the first, 0.03 mm past the cap's arc, and the
   hit's normal against the ray was any way round, so the side read as inside.

Tried on the way: following only an edge a new curve covers end to end (three copies still failed at two
of three tolerances: the third copy's cylinders meet the union along part of an edge); preferring the
first operand's edge where both have one, without fusing b's (four copies in pairs then failed at
0.1, where they had passed, the two operands' coincident outlines chorded at other points).

Results. `TestTurnedCopiesUnionSweep` (`pkg/srf`, the whole grid under `TELESAPR_SWEEP=1`: 2 to 6
copies, 60° and 45° apart, planes at 30°, 0° and 13°, sides 3 and 2, chord tolerances 0.1 and
0.03, united a pair at a time as a step and repeat does and one after another; sound, and the
volume within the chords' bound of the union integrated along rays): 72 of 240 sound before, 234
now. The 6 left: six copies 45° apart of the triquetra of side 2 in the plane at 0°, and five, a
pair at a time, at both tolerances; six 60° apart of side 3 at 30° united one after another (in
pairs, as the step and repeat does, they are sound), which fails or not on the last bits of the
plane's angle (30·π/180 computed at run time fails, the constant does not). The failing trims are
on cylinders where several copies' equal-cylinder ellipses and their touching points meet at the
axis's corner: not followed further. `TestRotatedTriquetraSweep` (`pkg/script/api`): the copies
as a solid of their own, 3, 4 and 6 copies, 60° and 45°, planes at 30° and 13°, the corner at x
42.4 and 20: 22 of 24 united at once, sound, and every ray of `pkg/check`'s oracle agreeing with
the mesh; the two left are six copies 45° apart, combined one at a time.

The tube: `TestRotateOverlappingCopies` takes the union at once at 2 to 6 copies
(`Group.StepsInTurn` false). The tube with the six windows and six triquetras, regenerated with
its oracle: 1.13 s with the copies cut one at a time, 0.61 s now, both meshes within the chords of
the ray-cast oracle (1556.43 mm³; meshes 1558.84 and 1559.22, no ray disagreeing). The model of
2026-11-14 itself (6.2 → 8.0 s) is not in the repository and was not measured.
`combineStepsInTurn` stays as the fallback for the cases above.

### The last six (2026-11-18, k3-turned-copies-left)

All six failed in the same way. Five copies 45° apart of side 2 at 0°: the pairs 01, 23 and their
union were sound, and the union with copy 4 (half a turn from copy 0, its cap face to face with
copy 0's) failed on two cylinder patches, copy 4's arc about its corner b and the union's patch of
copy 1's arc about cc. Both lie on equal cylinders whose axes cross in the plane x = b.x, and they
meet in two ellipses crossing at the touching point P at x = b.x − side. Three of the four branches
leaving P were made; the fourth, the half of the ellipse in the plane through the axis at 202.5°
running from P towards copy 4's corner g, was dropped whole: its middle lay outside the union's
patch. The patch's outline leaves it at a corner V where two of its curves meet, one lying in
copy 1's cap plane (225°), the other an ellipse of an earlier Boolean ending on the 202.5° plane.
Neither crosses that plane, so `intersectEqualCylinders` made no cut at V, and the piece from P to
the far cut was judged by a middle past V. Each end of a face's outline lying on the ellipse now
cuts it there (within LengthEps of the plane and of the ellipse); the piece from P to V is kept
and the trims close. Six copies 45° apart in pairs, and six 60° apart of side 3 at 30° one after
another (whose fail depended on the last bits of the plane's angle, the sign at such a corner
being rounding), are fixed by the same cut.

`TestTurnedCopiesUnionSweep` 240 of 240 sound, `TestRotatedTriquetraSweep` 24 of 24 united at once
and agreeing with the ray-cast oracle; both allowances are now 0. No golden moved.
`combineStepsInTurn` stays as the fallback for a union of turned copies that still fails.

## Coincident curved faces cut at other angles (k3-coincident-curved, 2026-11-18)

rd13 found that the fillet past a curved side could not cut the widened solid back by the cutter
less the solid before it, as `beyondCutter` does past a flat side: the cutter's curved face then
lies on the side, and the Boolean lost that face's loops. The pin in a bore (`TestPinInBoreSweep`)
and the cone in a countersink were sound because both operands were lathed in quarters: their
patches had the same seams. The cutter is swept through `arcBreaks`, other angles.

The fixture, `TestCoincidentRoundSweep` (`pkg/srf/contact_curved_coincident_test.go`): a ring
with a bore of radius 8, upright or widening at 10°, lathed in quarters, with or without a rod
beside it running into the cutter; the bore's cylinder or cone filled from below the ring to above
it (the cutter), swept in quarters, in tenths, or in uneven pieces off every seam of the ring;
turned 0° and 35°; the cutter less the ring, the ring less the cutter, union and intersection: 96
Booleans. Before: the 32 in quarters right, all 64 others failed or lost loops. After: 96 of 96.
Four causes, each needed:

1. **Classification across the other face.** A seam of one face runs across the inside of the
   other's patch: `classifyEdgeOn` reaches the edge-on-surface case, where `ClassifyRegion` takes
   the edge's normals along chords of the patch, which dip off the surface by its curvature (a
   direction cosine of chord/2r, 2e-4 at r 8 and chord 0.003, against `DotProductTol` 1e-5), and
   the region beside it read as inside or outside, not as lying on the face. The seat's rules
   (the side running onto a face lying on the classified one is coincident; across a non-smooth
   edge, the side running onto the curved face is) now hold where both patches lie on one
   cylinder or cone too (`sameRoundSurface`, `pkg/srf/raycast_round.go`), not only on spheres.
2. **The edge along the bore split at the cutter's seams.** Where the ring's flat end meets its
   bore, the edge lies on the cutter's surface and crosses its seams nowhere a ray cast along its
   chords sees (they dip inside the surface). The curve where the flat end meets each of the
   cutter's patches then ran along part of the edge from a seam to a seam, with a point of its own
   at each seam that the edge lacked, and neither trim closed. An operand's own exact arc about
   the axis of a cylinder or cone that the other has patches on is now split where it crosses
   their straight trims (`roundSeamsUnder`, `roundSeamCrossings`, `pkg/srf/boolean_round_seam.go`,
   called from `MakeCopySplitAgainst` after every other split). Taken for any exact curve on such
   a face, it split threads' helices where they cross their blank's seams and moved the last bits
   of nine thread goldens (`TestThreadGoldens`), so it takes arcs whose control points lie in a
   plane square to the axis (`roundAbout`).
3. **The curve following the next patch's edge.** A flat end in quarters meets a cutter patch
   that spans two of them; the curve where it meets the first quarter is found first and the
   second follows its points (`findExact`), so the curve has to follow both quarters' edges.
   `piecesAlongEdges` followed only edges of the two surfaces being intersected; it now follows an
   operand's edge on a face lying on the same cylinder or cone as either (`roundOf`).
4. **On a cone, the plane's outline cut to the patch.** A plane meeting a cone in its own outline
   (the flat end's rim on the cutter) took the outline whole, a quarter of the ring, though the
   cutter's patch is a tenth; and the outline's points past the patch failed `containsCurve`,
   whose closest point did not converge there, so the circle was marched instead. The outline is
   now taken where it lies on the cone (`RoundFace.holdsCurve`) and cut where it crosses the
   patch's straight sides, a piece beside the patch dropped (`piecesOnRoundPatch`). A cylinder
   meets a plane by its own projection and needed neither. Turned 35°, two patches of one cone
   were also marched against each other and gave a curve along a seam both share, a hair off it:
   patches on one cone are no longer intersected (`intersectAgainst`).

Why it does not move threads and wrapped text, which the seat's rules broke when tried on every
curved face (2026-11-04): those rules then took any curved face lying within a tenth of the chord
tolerance of the classified one, and threads' and wrapped letters' faces are fitted surfaces lying
near their cylinder or cone, not on it. `sameRoundSurface` asks that both patches be found by
`RoundFaceOf` (straight one way, every sample within 1e-7 of their size of one cylinder or cone)
and have the same axis and radius, or apex and half angle, within LengthEps (1e-9 for the angle).
The seam split takes only exact arcs about the axis, the edge following only exact curves on such
faces, and a crossing only where the refined point lies on both curves within LengthEps away from
the segment's ends: where
the faces are cut at the same angles, as every lathed pair before, the crossings are the curves'
ends and nothing moves. `make test-fast` and `make test` pass with no golden moved; every sweep of
`pkg/srf` in full (`TELESAPR_SWEEP=1`) passes.

**The fillet, tried and still refused.** With the change, the cutter less the solid round the
rod beside a bore widening at 10° (`TestFilletPastConeSideRefused`) is sound and of the right
volume (2104.55: the cutter's 2105.23 less the lens of the rod in it). Cutting the widened,
filleted solid back by it then fails: the face's plane meets the cutter's cone where the foot
crosses the rim and the marched circle there leaves the plane's trim open; with the cone line split
in the face's plane the cut gets further but loses the fillet's faces round its seam through the
nearest point of the rod, where the cone, the rod and the fillet's tangent edge on the rod meet.
That is a marching case of three surfaces at a tangent edge, not coincident contact. A hole's rim
chamfered into the ledge: the half space below the foot is compared whole, which counts the
chamfer's own cut under the disc; putting back what of the solid lies in the ring past the side
below the foot needs the solid and the ring, which touch along the foot's circle on one cylinder
or cone, intersected, and those Booleans failed or came out unsound with the ring cut at the
cutter's angles and with it cut at the side's own seams. Both cases stay refused by name.

## The fillet past a curved side carried on (fillet-curved-side-cut, 2026-11-19)

The cutter of the fillet past a curved side is now cut by what of the solid stands in it above
the face, not by the whole solid (`curvedSide.lessAbove`, `pkg/topo/fillet_past_side_curved.go`):
cut by the whole solid, as `beyondCutter` does past a flat side, the cutter's cone lies on the
bore from the block's bottom to its top and is split at both rims there, and the cut back of the
filleted solid then left the cone's patch open at the block's bottom and top (its arcs lying on
the widened solid's bottom and top planes, no curve of the Boolean's own there). The solid above
the face is the solid in a box whose bottom lies on the face; the cutter less it has its cone cut
only round the rod (the lens where the cone carried on runs into the rod). What failed then, the
fixture taken down to its Booleans with the trims' open ends printed, was three things at the
point where the fillet's tangent edge on the rod crosses the cone, which is also on the cutter's
trim round the rod: three surfaces and a fourth's trim through one point.

1. **No seed there.** The fillet's patch against the cone's had one seed (the foot crossing the
   rim) and the curve was not marched. The tangent edge crosses the cone exactly on the cone's
   trim round the rod: the trimmed hit is lost, the trim's chords putting the point outside the
   patch; and the cone's trim, lying on the rod, touches the fillet tangent there, so its hit is
   dropped as tangent. A hit outside the trim but within the chord tolerance of a curved trim of
   it is now refined, and taken as a seed where it lies on the edge's two faces, on the patch and
   on the neighbour across that trim, which must lie on the same cylinder or cone as the edge's
   other face (`trimMeetSeed`, `onNeighbour`, `pkg/srf/surfinter.go`).
2. **The trim round the rod not split there.** The marched curve ends at that point, which the
   cone's trim round the rod passes between its vertices: its chords dip inside the rod's
   cylinder, and the fillet they would cross lies tangent to it. A curve marched from such a
   seed, or from any seed lying on a neighbour of the other patch on the same cylinder or cone as
   the edge's other face, records the point, and after the intersection curves the operands'
   curves passing it (on both their surfaces, within the chord tolerance or a quarter of the
   segment) take it as a vertex (`SShell.meets`, `splitAtMeets`). Taken for every seed on a
   neighbour, without the same-cylinder test, it failed one case of
   `TestBoreToLathedTipSweep`.
3. **The cutter's face on the rod not cut along the tangent edge.** The cutter's face round the
   rod lies on the rod's cylinder (`sameRoundSurface`), above the tangent edge on the rod's face,
   below it inside the fillet. Nothing cut it along the edge: patches of one cylinder are not
   intersected, and the fillet touches it tangent there, which the march can't follow. Where an
   operand's patch has an edge whose face across lies on the other patch's cylinder or cone, the
   edge's pieces inside the other patch (its split points, the segments' middles carried onto
   the surface and classified inside the trim) are the curve where the two meet, and the pair is
   not marched (`alongRoundEdges`, `pkg/srf/surfinter_round_edge.go`), as a plane takes the
   other's exact outline lying in it. The chamfer, meeting the rod across its edge, is the same
   case: marched, its curve along the edge had points of its own and the faces did not meet.
   Then the classification of that edge on the cutter's face read both sides as coincident: the
   rod's face lies on it on one side, and the fillet, tangent, lies within the tolerance of it
   beside the edge on the other (`classifyEdgeOn`'s smooth case, which takes the face that does
   not lie on the classified patch to run past its edge). Where one of the two faces lies on the
   classified patch's very cylinder or cone and the other does not, the other side is classified
   by a raycast from the patch's point a chord's length past the edge (`classifyPastTangent`,
   `pkg/srf/raycast.go`).

`TestFilletPastConeSide` adds the rod 9 from the axis of the bore widening at 10°, fillets and
chamfers of 2.2 to 3.5: 8 of 8 sound, within 1.2e-5 of the ring's integral; with the rod at 12.5
too, 32 of 32 (tried, not kept). No golden moved; every `pkg/srf` sweep passes in full.

**A hole's rim chamfered into the ledge.** It was refused by the check that the solid below the
side's foot is what it was, which compared the whole half space below the foot and so counted the
chamfer's own cut into the ledge under the disc, inside the side. Only what lies past the side is
compared now (`curvedSide.volumePastBelow`, `pkg/topo/fillet_past_side_beyond.go`): the flux,
through the mesh clipped below the foot, of the radial field (ρ/2 - R(h)²/2ρ) ρ̂ past the side's
radius R(h) and 0 inside it, continuous, square to the axis and of divergence 1 past the side
(on a cone too, R varying along the axis), each triangle taken in pieces of 0.1. The ledge's hole
chamfered and filleted 3 and 3.5, upright and drafted 5°: 8 of 8 sound, within 1.3e-4 of the
integral. A hole 0.3 from the side, its chamfer's cut into the ledge reaching past the side, stays
refused; it fails before that check is reached (in the widening or the cut back, not looked
into), and were it made, putting back what lies past the side below the foot would need the
solid and the ring there intersected, which touch along the foot's circle (not tried again).

## The ring below a ledge's foot (ledge-cut-past-side, 2026-11-19)

The hole 0.3 from the disc's side, chamfered 3.5 on the disc standing on a ledge, failed first in
the widening (the slab's wall filled the hole's sliver, `doc/dev-notes/fillet-past-sides.md`);
with that mended, the fillet and the cut back are sound and the solid past the side below the
foot is 0.041 mm³ short, the chamfer's cut into the ledge past r = 8. It is refused by name.
Putting it back was tried as the solid before the fillet intersected with the cutter's ring below
(`kept`), united with the filleted solid before or after the cut back. What failed, in order:

1. **The ring to the side's foot.** Its inner face meets the side's along the foot's circle, and
   the intersection came out the whole ledge, 314 mm³ for 113. Taken halfway up the side
   instead, where its inner face lies on the side's (the coincident faces the k3-coincident-curved
   work joins), it is right, 113.09.
2. **A disc's plane and side shared** (kept). `kept` lies in the ledge and shares its top or
   bottom and its outer cylinder: united, the shared plane lost its whole outline. The curve where
   that plane meets the other operand's cylinder runs back along the plane's own circle, and the
   rule for a curve off a patch's edge by less than the chord tolerance (`offChord`, a ring's seam
   beside a pot) took it for such a sliver and cancelled the two: on a plane `offChord` holds of any
   curved edge, the uv segment's middle lying on the chord. The two are now one curve when the
   edge's own point lies on it (`onEdgeCurve`, `pkg/srf/boolean_trim.go`);
   `TestUnionDiscSharingTopAndSide`, a disc of radius 10 and 1 high with one on its top, bottom or
   both, either order, chords 0.1 and 0.005: 12 of 12 sound (all but the identical pair failed
   before). No golden moved.
3. **A side past a coincident patch's edge** (not kept). In the cut back after the union, the
   edge of `kept`'s inner face at the foot, lying on the cutter's face's bottom edge, read as
   coincident both ways: the point a step past the cutter's patch projects back onto its edge,
   which its trim takes for on it (`classifyOnCoincident`); the side is past the patch where that
   projection lies off the stepped point. And `coincidesWith` held of a cylinder square to a plane
   at their shared edge, the step along the plane projecting back onto the edge; it now needs the
   projection to have moved.
4. **A side past a plane's curved edge** (not kept). The cutter's bottom, coplanar with the
   ledge's top piece inside the chamfer, read as coincident both ways at that piece's circle
   (step 3 of `classifyEdgeOn`, which takes the plane's normal for both sides): p, on the true
   circle, lies inside the plane's chorded trim by the sag. A side whose probe a few steps out
   runs off the plane's trim, near its edge, was classified by raycast (`classifyOffEdge`): it
   made the fixture sound but failed `TestTurnedCopiesUnionSweep` twice in eight.
5. **The chamfer's arc on the ledge's top** (not kept). The cutter's bottom plane meets the
   chamfer's cone exactly along the cone's own (marched) edge with the ledge's top past the side;
   the march never gave that piece, and the cutter's bottom did not close. A plane square to a
   cone's axis meeting it in the exact arc over the patch's turn (`intersectPlaneAndRoundAxial`)
   made the fixture sound, 570.64 for 570.598 + 0.041, and 58 of the sweep's 64 (57 without it);
   taken for every such cone it moved `TestSolidGoldens` and, through the drafted disc's own cone
   on the ledge, made a drafted chamfer of 3.5 fail; taken only for a cone with a marched edge in
   the plane, the exact arc and the marched edge met the ledge's two coplanar pieces with
   different points and the mesh did not close.

Union after the cut back instead: the ring's inner face below the foot and the cut back side's
above it meet along the foot's circle, opposite ways round, and the chamfer's cone there ends at
the four-face point where its piece below the foot was cut away; no curve was found where `kept`'s
inner face meets the cone below the foot (no seed but that point). Not followed further.

A way on: carry the marched edge's points into the exact arc where it runs along one
(`piecesAlongEdges` follows only exact edges), so that steps 3 to 5 can be kept for the case
alone; or make the chamfer's cone exact against the ledge's top in the union, so the cut back's
plane finds an exact edge.

Two more of that family (ledge-cutback-35, 2026-11-19). A cutter's far arc of 156°, cut into the
most chords a curve may have, sagged thirty times the chord tolerance, and a ray's hit on the
cutter's cap between the chords and the arc read outside the cap; the slab's outer wall was kept
in the cut back. Hits within a chord's sag are now not trusted, as within the tolerance
(`curvedClearance` in `allPointsIntersecting` and `raycastClass`). And two circles on a
ledge's top tangent from inside, the chamfer's cone's and the side's foot's, broke the cut back
for gaps of 0 to 0.004 between them while crossing ones were made; where in the Boolean it
breaks was not found (the band, eight tolerances wide at 0.0005, is no chord's sag; compare
"Touching tangent at a point"). The feature moves its size to where they cross
(`doc/dev-notes/fillet-past-sides.md`).

Found (ledge-touch-finechord, 2026-11-19): the band is the sag of the cutter's foot circle, one
arc of 143° in 32 chords, 0.005, not the tolerance. Its chords crossed the chamfer's cone where
the circle stays outside it; the crossing, refined onto the cone with no root to find, stopped
where the two come closest, 0.0013 off the circle, and the circle was split there and the
marcher seeded there (a second branch along the cone and the cutter's wall, and pieces of the
cone's circle on the ledge between the chords and the arc). A split or seed off its exact curve
by more than the chord tolerance is dropped, and the chord halved until it crosses no more, so
that the mesh keeps to its side too (`missesCurve`, `halveMissed`; within the tolerance a near
miss is the fuse's, `TestBetweenFusedSaysHowFar`). `TestBooleanTouchingRingSweep`, a conical
hole's circle 1 to 20 tolerances inside a ring's bottom circle, every Boolean: 42 of 168 failed
before, 0 after; no golden moved. Touching exactly the Booleans still fail: the circles lie
within `LengthEps` of each other for 0.009 along them and seeds land anywhere there; the point
handed over as a touch (`SShell.Touch`, `touchSinks`) did not help.

### Touching exactly (fillet-runoff-cuts-cross, 2026-11-23)

`touchRingPair` at a gap of 0, the hole's circle on the ring's bottom touching the ring's inner
circle at (8, 0, 1): all 24 of chords 0.0005 and 0.002, the hole turned 0 or 30°, the ring 0 or
40°, three Booleans, failed in the trim of the hole's cone or the ring's cylinder. What the
Boolean saw, at the hole and ring unturned: the cone meets the ring's cylinder in a curve that
touches the plane of the ring's bottom at the touch point, along it; the ring's bottom circle,
tangent to the cone there, hits it twice a hair either side (±0.0004 at a chord of 0.002), and
each hit is a seed. The march from the true seed at the touch, where the cone's seam crosses the
cylinder, stops at the hit beside it at once (a curve of two points), and the curve's far seed is
left alone, so the cone and the cylinder lose that curve. And the hole's circle, in the ring's
bottom plane, lies between the ring's chorded inner circle and its arc for about a chord either
side of the touch, so its pieces there are classified inside the ring's bottom face and kept,
dangling from the touch point.

Tried, on branch `k3-touch-exact-spike` (not merged; env-gated, `MERGE`, `PAIR`, `PRUNE`,
`PRUNEL`), each in `intersectByMarching` or `makeCopyTrimAgainst`:

1. A seed from an edge grazing the other surface (the edge's direction within 0.05 of square to
   its normal) snapped to a vertex of either surface's edges within the chord tolerance that lies
   on both, and merged with a steeper seed within the tolerance. Merging every seed within the
   tolerance broke threads (`TestThreadLengthDimension`, `TestWrapTextConeSweep`): their seeds
   lie that near legitimately. 6 of 24 sound, then 12 with 3 (the hole turned 30°: no vertex at
   the touch).
2. Two grazing seeds within the tolerance with no steeper one beside them dropped, the curve
   marched through the touch: 18 of 24.
3. Where a surface's trim doesn't assemble, chains dangling from a point where three or more
   edges meet, shorter than 1 mm, dropped: the hole's circle's pieces within the sag.

With all three, every `-short` test passed and no golden moved, but the fillet beside the ledge
at 0.500 (`ledgeHoleAt(0, 0.5)`, chamfer 3.5) still came out unsound at its own size: the
Booleans close, the mesh does not, 30 naked edges at the touch point, where the ledge's top is
pinched between the chamfer's cut and the side's foot. `footClearSize` still moves it (by 1.7e-4
at a chord tolerance of 0.003). Left: the hole turned 30° with the ring turned 40° (the touch
inside every patch, no vertex there) and the mesh of a face pinched at a point that two curves
touch tangent.

### Touching exactly, the point found (k3-exact-touch, 2026-11-27)

Measured first on devel `97f62b67`: `touchRingPair` at a gap of 0, the 24 Booleans of the spike
(chords 0.0005 and 0.002, hole turned 0 or 30°, ring 0 or 40°, three ops), 0 of 24 sound; with the
touching point handed over as `SShell.Touch`, still 0. Taken apart at chord 0.002, unturned: the
ring's inner circle (an exact curve of the ring's bottom and its cylinder) is split against the
hole's cone at (8, ±0.0004, 1), where its chord crosses the cone; the seed there on the cone's
curve with the cylinder stops the march from the true seed at the touch at once, and the curve
from the cone's top to the touch is never marched. With the point given as a sink the seeds within
a hundredth of the tolerance of it are dropped, these are not, and the marches end at them, not at
the point.

Now (`pkg/srf/boolean_touch_find.go`, `boolean_touch_trim.go`):

1. **The point found.** Where an operand's exact curve (not a line) is split against the other's
   surface at a grazing angle (the cosine between the curve and the surface's normal under 0.05,
   `grazingTouch`), the split is moved to the root, between the segment's ends, of that cosine
   along the curve, found by Newton's method on the exact curve, if the curve there lies within
   LengthEps of the surface and on its patch (`exactTouch`). The distance is flat there, the
   cosine's root is not: the crossings anywhere in the 0.009 the circles share within LengthEps
   converge on the one point. A crossing elsewhere has no root within LengthEps of the surface
   and is left as it was. Such points are the Boolean's own (`SShell.touchFound`, not carried
   into the result's `Touch`): the original curves are split first, so the intersection curves
   are split at them as at known touches (`copySplitAgainst`, `snapToKnownTouches`).
2. **Marched to.** In `intersectByMarching` a found point on both patches is a sink, and the
   seeds within the tolerance of it, or whose edge's chord runs past it within the tolerance or an
   eighth of the chord's length and are no further from it than the chord is long, are dropped
   (`foundSinks`, `dropGrazingSeeds`). The chord rule is for the fine tolerances: past
   MaxSegments the chords sag more than the tolerance, and at 9.2e-5 the grazing seeds lay 0.0002
   either side of a ledge's foot.
3. **The side from the exact trim.** The hole's circle in the ring's bottom, from the touch, lies
   between the ring's chords and its arc for a long way whatever the chords' length (the chord
   from the point sags y(L-y)/2R below the arc, the circle y²/2R', and over the first part of each
   chord the chord is the deeper), so its segments beside the point were taken inside the ring's
   face by the trim BSP and kept, dangling. Where the Boolean found a point near the other face,
   a segment the BSP puts inside, within a chord's sag of a curved trim whose curve is exact, is
   dropped if its middle (on both surfaces) lies outside that exact curve by more than LengthEps,
   the face's side of the chord taken from the BSP just off the chord's middle
   (`outsideExactTrim`).

`TestBooleanTouchingRingExact`: 24 of 24 sound, within 0.023% of the integrated volumes (the
sweep allows 0.2%). The steps alone: the point found and the seeds within the tolerance dropped,
18 of 24 (the hole turned 30° with the ring unturned left the dangling pieces); with the exact
side, 22 (two differences meshed open where a grazing split at the end of the ring's quarter, the
root a hair outside the segment's span, was kept: the span is allowed 1e-9 of parameter either
side); then 24. No golden moved; `TestBooleanTouchingRingSweep` (gaps of 1 to 20 tolerances)
unchanged, 0 of its sample failing.

The chamfer beside the ledge at 0.500 (`ledgeHoleAt(0, 0.5)`, 3.5, `footClearSize` switched off
to see it) is not made at its own size yet. At a chord setting of 0.003 the touch is found at
(8, 0, 1), the cut back closes, and its mesh has 30 naked edges: the disc's side below the cut is
a sliver between the foot's circle and the cut's curve, as wide as the distance from the point
squared, too thin for the mesher to put a point in, and its triangles fan from the far end of the
foot's chord, 0.72 long (the foot, a long arc, is cut into the most chords a curve may have), and
sag 0.007 inside the cylinder through the chamfer's cone. Tried and not kept: cutting the foot's
chords at the point into pieces of the tolerance's sag (12 naked edges left), and halving them
towards the point as well (to 300 tolerances: 4 left; to 1 to 100 tolerances the Boolean failed,
the foot's points within LengthEps of the cone). At 0.0005 the cut back fails in the ledge top's
trim, the cone's circle on it kept from its seams at (3.5, ±4.5, 1) to the touch (not followed
further). `footClearSize` makes both, at a size within the chord tolerance, as before. The fillet
of 3.5 (not a chamfer) at 0.500 is made at its own size with `footClearSize` switched off.

Left: the chamfer at 0.500 (the mesh of a face pinched to a sliver beside a tangent touch, K4's,
and the fine tolerance's ledge trim); touches between two surfaces that no exact curve of either
crosses (tubes touching tangent), still given only by the feature (`SShell.Touch`).

## Runs cut again where the path comes back (sweep-cubic-corner-joins, 2026-11-23)

Measured first on devel `d519a709`, the whole grids of `TestSweepSharpCornerBesideCubicFramesSweep`
and `TestSweepSharpCornerBesideCubicLoopSweep` no longer gave rd13's counts: the K3 work since had
made most round profiles. Bars 2×4, a circle, bars 4×2, a diamond: twisted 90° 58, 60, 59, 56;
rounded 60, 58, 60, 59; loops 26, 26, 20, 24; twisted loops 20, 24, 16, 24. Each refused point was
taken apart, the runs and every Boolean of the join in order (which part, naked edges, the final
union's crossing edges, the topology's Euler against the mesh's):

- **A run passing through itself.** A loop's run from the profile down, across, up and along the
  cubic, where the cubic comes back past the profile (a diamond, corner 150°, bend 30°): the run's
  own fitted skin crossed itself, 37 naked edges before any Boolean. Fixed by cutting such a run
  smoothly in two, in the middle of the longest piece between the two places it comes back near
  itself (`selfSplits`), so that the two halves are joined by a Boolean told the crossing's
  touches. A point comes back near another when the path, walked on from it, goes further than
  twice the profile's reach and comes within it again: a sharp corner's two legs, which only part,
  are not counted.
- **A twisted run crossing another's tube.** Twisted bars and diamonds where the cubic is bent back
  over the line (150°, bend 90°) and twisted loops: the run the twist is spread over (the cubic's
  far part, or a loop's foot) crosses an untwisted run's tube, and the union of the twisted fitted
  skin with it leaves 16 to 27 edges open along the crossing; the untwisted runs always joined.
  Holding the twist still where the path comes back too (`comeBackCuts`) leaves nowhere to twist on
  these paths: every point of them is within reach of another. Those stay refused.
- **The kernel's holds beside a run's own corners.** A twisted loop of bars 2×4 whose run of lines
  holds the twist beside its corners between lines, by the kernel's hold, where the foot between
  two of them is too short for both (the untwisted run takes both mitres): refused as "too short"
  by `topo.MakePathSweep`, reported as the corner's join failing. Held untwisted beside them as
  well (`comeBackCuts` without the coming back), two more loops are made; four more are too short
  untwisted too, the bar turned by the twist where it reaches the foot. The error is now the path's
  ("too short for the mitres"), as are the six untwisted loops of bars 4×2, whose foot is too short
  for any bar so wide.
- **A hole touching its face's rim.** A circle rounded after the cubic first: the last line's tube
  crosses the cubic's, equal tubes touching tangent at points on the cubic patches' seams, and each
  patch kept the lens between the curves as a hole touching its outer loop at the seam's vertex.
  The union was closed, its mesh with no naked or crossing edge, but `topologySound` refused it: the topology's
  Euler counted the hole (−2 against the mesh's 0). A hole touching its outer loop at a vertex
  leaves the face a disc, its boundary passing the vertex twice; `Topology.Euler` now counts such a
  hole none (`faceHoles`); one touching it at two vertices or another hole still counts, as a shell's inside touching another along a line must stay refused (`TestShellBlockAndFlushPost`). A diamond the same way too.
- **Holds three times a mitre's reach.** A diamond twisted at a corner of 30° beside a cubic bent a
  quarter turn: the held line beside the corner failed to join, held once or twice as far, and
  joins held three times (`holdScales`).
- A round profile centred on the path (`turnsIntoItself`) twisted is the same solid untwisted, and
  is swept so: no held stretches and no twisted skins, round a closed path by any turn.

The tries are made in order only once the one before failed (`holdsToTry`, an iterator), and the
problem a user sees is the first cut's. After, the whole grids: twisted 58, 60, 59, 58; rounded
60, 59, 60, 60; loops 26, 26, 20, 26; twisted loops 22, 26, 22, 26; none unsound. Left: the twisted
paths coming back over the line everywhere within reach (five points), and a circle rounded, line
first, at 150° and bend 90°, whose cubic's tube passes through the sweep's start cap by its rim:
the union leaves an edge of the cap through the tube there (not followed further). Tried and not
kept: holding the twist only where the path comes back (nowhere left to twist), holds four times
a mitre's reach (nothing more made). No golden moved; `pkg/srf` untouched.

## Loops turned onto each other (solid-silent-wrong, 2026-11-29)

A lathe, revolve or helix turned each of its source's loop sets into the group's shell, appended
(`MakeFromRevolutionOf`, `MakeFromHelicalRevolutionOf`). Loops on one side of the axis, apart in
their plane, stay apart: every point of the side turns through a circle no other point of it does.
Loops on opposite sides do not: half a turn carries one onto the other's half-plane, so a lathe of
a rectangle and its mirror image made two coincident rings. Measured first, with the ray-cast
oracle (a union of the loops' solids, so right by construction), rectangles 6 high about y:

| Case | Before (mesh, oracle) | Check Solid before | Now |
|---|---|---|---|
| lathe x 2..4 and -4..-2 | 452, 227 | fails | 226, sound, rays agree |
| lathe 2..4 and -6..-4 (touch on r = 4) | 603, 604 | fails | 603, sound |
| lathe 2..4 and -5..-3 | 528, 396 | fails | 396, sound |
| lathe 2..4 (y 1..5) and -5..-1 (y 0..6) | 603, 453 | **passes** | 452, sound |
| lathe circles r 1.5 at x ±3 | 266, 133 | fails | 133, sound |
| lathe, plane x = 5, z 1..3 and -3..-1 | 301, 154 | fails | 151, sound |
| lathe 2..4 and -8..-6 (apart) | 754, 753 | passes | as before |
| revolve 90° | 113, 114 | passes | as before |
| revolve 180° (halves meet at their ends) | 226, 227 | fails (topology) | 226, sound |
| revolve 200°, 270° | 251, 339; oracle 227 | fails | refused |
| helix 360°, pitch 20 (apart) | 452, 455 | passes | as before |
| helix 360°, pitch 10; 720°, pitch 10 | 452, 416; 904, 512 | fails | refused |
| helix 720°, pitch 12 (turns touching) | 905, 909 | fails | refused |
| leaning pair revolved 30°, 90°, 200°; helix | all too large | fails | refused |
| leaning pair revolved 10°, 20° (apart) | right | passes | as before |

Uniting is preferred to refusing, and the Boolean does it for every lathe tried, coincident rings
included (K3's turned copies made that work), and for the revolve of exactly half a turn. It fails
for every revolve past half a turn and every overlapping helix: the overlap there is surfaces of
revolution, or helical patches, lying on each other over part of their extent, cut where the
other's end caps cross them; those are refused. Folding the loops onto one side and uniting them
in the plane was the other way: exact for a lathe, but there is no Boolean of Bézier loops in the
plane, and a revolve or a helix carries the halves apart anyway.

`turnedMeeting` decides which way: each set's extent along and out from the axis (its curves
sampled at 64 points, widened by a thousandth of the reach, so a meeting pair is never taken for
apart), its side of the line where the motion runs along its plane, and whether that plane holds
the axis. Sets on opposite sides meet where their extents meet after the turn that carries one onto
the other: half a turn and whole turns more within the motion's turn for a plane through the axis,
any turn for one leaning to it (conservative), moved along the axis by the helix's advance over
that turn. Only then is each set turned alone and the solids united with `joinStretches`, the
check a sweep's stretches get (coincident surfaces merged, passed through a union with nothing,
no edge through a triangle). Otherwise the sets are appended as before, so no golden moved. A pair
whose extents meet but whose loops don't (an L beside a notch) costs a union and comes out the
same. Touching is united where it works (the lathe) and refused where it doesn't (the helices,
whose union takes 25 s to fail).

### A helix meeting its own turns (helix-self-overlap, 2026-11-29)

A helix whose turns overlap one another is refused (`ErrHelixTurnsOverlap`,
`pkg/sketch/helix_self_overlap.go`), checked after `refuseTurned` and before the sweep. Extents
alone would refuse threads, whose ridges span exactly a pitch at their feet, and a profile on a
plane leaning to the axis, whose extent along it is more than its turns' sections are tall; so
the loops are compared. Each set is folded into the half-plane at its own reference direction: a
point goes to its distance from the axis and its height less the advance its turn from that
direction carries it (z − kθ). Every section of the helix is then the folded sets moved along the
axis, a copy for each whole turn past them, the lead apart. Copies a whole turn apart within the
helix's turn (one set against itself, two sets on one side of the axis either way; opposite sides
are `turnedMeeting`'s) are compared: between heights where a chord of either ends, every section's
spans move linearly, so their overlap is sought at a quarter, half and three quarters of each such
slab and refused past the pad `turnedMeeting` uses. Turns lying on each other over a face (a
rectangle exactly a pitch high) leave faces on faces that Check Solid fails, so boundaries lying
on each other over more than the pad are refused too (`boundariesLie`); a thread's ridges touch
only at a point of each section, along a curve, and are made.

Two turns about y, pitch 4, rectangles x 2 to 4 (mesh before, oracle's measure at 1e-3):

| Case | Before (mesh, oracle) | Check Solid before | Now |
|---|---|---|---|
| 6 high | 452, 379 (true 377) | fails | refused |
| 4 high (turns lie on each other) | 302, 303 | fails | refused |
| two 2 high, 0.5 apart | 302, 284 | fails | refused |
| 4.2 high, leaning plane x = 5, z 1..3 | 211, 210 | fails | refused |
| 3.9 high | 294, 296 | passes | as before, rays agree |
| 3.9 high leaning (extent along the axis 4.12) | 196, 199 | passes | as before, rays agree |
| trapezoid, foot exactly the pitch, on a tube | | | made, sound, rays agree |

Uniting turn by turn was not tried: the copies' overlap is helical patches lying on each other,
which the Boolean refuses for the mirrored helices above. The fold takes the turn as right-handed
about the axis (`RotatedAbout`); a leaning profile's folded shape is the same either way for the
rectangles here, so a sign mistake there would show only on profiles not parallel in the fold.

### Revolves past half a turn, helices diagnosed (k3-turned-overlap-spike, 2026-11-29)

A two-day spike on the refused rows. Reproduced in `pkg/srf` alone first: two rectangles x 2..4
and -4..-2, z 0..6, each revolved about z by the same angle (`MakeFromHelicalRevolutionOf` with no
rise), united. Half a turn is sound; 200° and 270° failed, the volume right but the trims of
four patches open. Each revolve is cut into wedges of less than a quarter turn from its own start,
so A's patches end at 0°, 66.7°, ... and B's at 180°, 246.7°, ...: the two lie on one cylinder,
plane or torus with seams at other angles, and each one's end cap stands inside the other.

Three causes, each needed, none moving a golden:

1. **The other's end cap across a patch's middle.** B's end cap at 20° meets A's inner cylinder
   patch (0° to 66.7°) in a line, an intersection curve, which bounds the part of A's patch lying
   on B's (dropped, B keeping it) from the part outside B. The line lies on B's edge where its cap
   meets its cylinder, a corner, so `classifyEdgeOn` takes the edge-on-edge case with one face on
   A's very cylinder (`sameRoundSurface`); but `coincidesWith` probed that face a quarter of the
   edge along (1.5 mm on a cylinder of radius 2), past A's patch, whose closest point is held at
   its side, and the face was taken for one only touching it: both sides read outside, the line
   was dropped and the trim stayed open. A face on own's very surface is now not probed: it lies on
   it however far it runs.
2. **A torus's patches.** Circles revolved make torus patches; `sameRoundSurface` knows only
   cylinders and cones, so the same edges fell to the chord-dip trap the cylinders had before
   2026-11-18. `sameRevolvedSurface` (`raycast_revolved.go`) finds a patch's axis where every row
   across n is a circular arc square to one axis, as `FromRevolutionOf` makes it with no rise
   (`revolvedOf`), and takes two patches for one surface where their axes are one line and the
   profile (the curve at v = 0, in the half plane) of one lies along the other's within LengthEps;
   two quarters of one torus's tube are not taken for it. `sameExactSurface` (either) replaces
   `sameRoundSurface` in the three rules of `classifyEdgeOn` that use it.
3. **A chord on the other's cylinder split a hair from its end.** Revolved 350°, B's outer bottom
   arc runs along A's outer cylinder; fused, it took A's chord point 0.0026 from its own end at
   180°, and the chord between, shorter than its sag can tell from the cylinder, was hit by the ray
   cast against A's cylinder halfway, and split there. A's arc was not, and the trims did not meet.
   A hit on a cylinder or cone an exact curve's stretch lies on (both ends and its middle, by
   `RoundFace.offset`, not a projection: a projection reads and writes the patch's guess, shared
   by the splits made at once), its chord's sag under LengthEps, is no crossing (`lyingOn`,
   `boolean_csg.go`). Curved curves only: lines along a thread's blank, their hits skipped, ended
   their trims a few bits off and moved nine thread goldens.

Through the sketch (axis y, `pkg/check` oracle, chord 0.01): rectangles mirrored, overlapping in
part, touching, and circles r 1.5 at x ±3, revolved 190°, 200°, 270°, 300°, 350°, 355°: 24 of
24 made, sound, every ray agreeing with the oracle (were all refused); the leaning pair (plane
x = 5) revolved 200° and 270° made, 30° and 90° still refused (their flat ends' trims open where
the leaning caps cross; not followed). `TestRevolvedPastHalfTurnSweep` (`pkg/srf`, 18 Booleans),
`TestRevolvedSurfaceOf`, and four cases added to `TestOracleMirroredLoopsUnited`.

Left in `pkg/srf`: the rectangles revolved 355° about z (not the sketch's, which is cut at other
angles) still fail. A's and B's arcs along the outer cylinder are fused to the same points, but
each is thinned (`RemoveShortSegments`) on its own two faces, whose parameters run otherwise
along it, and A's dropped a point B's kept. Marking the points two operands' curves share as
vertices for the thinning made it; kept as vertices it moved seven solid goldens (the saved
points read `vertex`) and the thread interference test; unmarked after the thinning, the same
fixtures came out otherwise with one goroutine than with several. Not kept, not followed.

**The helices, diagnosed.** Two rectangles 6 high either side of z swept a turn at a pitch of 10
(B half a turn on, so 5 below A): A's outer cylinder patch keeps only two of its edges. The band of
it lying on B's cylinder (1 high) is dropped rightly, but its far side, where B's top helicoid
meets A's cylinder, has no curve: the helicoid meets the coaxial cylinder along its own edge, a
helix, and marching does not seed on a patch's side; the two caps' lines are the only curves A's
patch gets. At a pitch of 12 the turns touch: B's top helicoid lies on A's bottom one, face to
face, and they are marched against each other: of the Boolean's 42 s of processor, 19 s are
`intersectByMarching` (closest points with restarts) and 14 s the thinning of what it made, and
the union fails. Making them needs (a) the exact curve where a helical patch meets a coaxial
cylinder patch, the patch's own row at that radius, an edge of it where the radius is its side's
(about a day), and (b) a rule for two patches of one helicoid lying on each other, as
`sameRevolvedSurface` with a rise (one to two days), then the same classification as here. A
helix whose own turns overlap is the same pair of problems turn by turn, and stays refused.

### Helical patches, the rules built (k3-helical-patches, 2026-12-06)

The fixture as above, in `pkg/srf` alone and through the sketch (`TestBooleanMirroredHelices`,
`TestOracleMirroredLoopsUnited`). A helix's patches are degree 5 along the turn with a fitted rise
(`withHelicalRise`): their ends lie on the true helix, their middles stray from it by up to about
3e-6 of the patch's rise, and the same helix cut at other angles differs from itself by up to
4e-6 mm, past LengthEps. Most of what failed was that stray.

What was built, all in `pkg/srf`:

1. **The screw of a patch** (`fitHelical`, `raycast_helical.go`): the axis, the rise a radian and
   a frame, read from three rows and checked on a grid of the patch folded into the half plane.
   It is set on a patch only for a Boolean whose other operand has a patch of the same screw
   (`markHelixMates`, in `MakeFromBoolean` round the edge fusing and in `makeBoolean`), and
   cleared after. Every rule below asks for it (`helicalOf`) or for `SShell.helixMates`; a
   thread's ridges on a plain rod have no mate and take none of them. Tried first ungated: a
   multi-start thread (its starts share the screw, `level_m12` of `TestThreadRunOut`) broke, and
   with the starts mated too, it broke on rule 3 until that rule kept to the cylinder's patch
   along the axis as well as round it.
2. **Two patches of one helicoid face to face** (`sameHelicalSurface`): one axis, one rise, and
   the profile of one folded onto the other's within the stray, whole leads apart allowed; added
   to `sameExactSurface` and to the pairs `intersectAgainst` does not march (as
   `sameRoundSurface`).
3. **A helicoid and a coaxial cylinder** (`intersectHelicalAndCylinder`): the helicoid's rows at
   the cylinder's radius, cut to the cylinder's patch (`piecesWhere`, its parameters within the
   square), less any along the patch's trims. The pair is never marched. The cylinder must be a
   helix's patch itself (degree 5 one way): a thread's three starts share a screw, and against
   the plain blank under their flanks the rows left some 300 curves no trim used and moved the
   triple start's trims in their last bits (`ext_thread_runout`'s golden, found by `make ci`
   after the merge); the blank's pairs are marched as before.
4. **A helicoid and a plane holding the axis** (`intersectHelicalAndAxialPlane`): the patch's
   profiles at the plane's angles (`columnAt`), cut to the plane's patch. Marched, the curve where
   one loop's end cap stands across the other's helicoid ran past the cap at a chord of 0.003 mm
   and its trim did not close. The search for the angles missed a zero lying on a sample
   (`zerosOn`), the middle of a patch turned evenly about the plane, and found none at first.
5. **The stray allowed** where edges and points are matched: `alongTol` (runsAlong, the other
   operand's vertices on a helix, `findVertsOnCurve`), `lyingTol` (edge on edge in
   `classifyEdgeOn`, `containsCurve`), `lyingOnHelical` (a helicoid's own edge on the other's
   patch of it is no crossing, as `lyingOn`; it was split back and forth there), and
   `snapToHelixVertices` (a vertex a few millionths from a chord point is that point).
6. **The trims' ends put back on their curves** (`snapTrimEndsToCurves`, after `trimFromEdgeList`):
   an end taken back from the patch's parameters lies off the curve by the stray and the trim ran
   on to the curve's end. This one is not gated: every later Boolean on the solid rebuilds the
   trims (the sketch's union with an empty shell, `joinStretches`, failed the touching helices
   until it did), so it fits the screw itself, only on a patch of degree 5 along n and only where
   an end is missing from its curve's points.
7. **Seams under a helix** (`roundSeamsUnder`): an operand's helix lying on the other's cylinder
   is split at the cylinder's seams as a circle is, and a chord point lying on a seam is made a
   vertex (`onRoundSeam`), so that `runsInside` finds runs ending there: without, A's cylinder
   patch got no curve where B's helicoid meets it, the first failure diagnosed above. Only the
   seams of the other's patches of a helix: the starts' crests lying on the blank's cylinder were
   split at its quarter seams, the same golden's other change. Skipping a row along the
   helicoid's own trims instead was tried and broke the pitch of 10, whose B edge row is needed.
8. **Classification**: a side of an edge running off the patch past its edge, where the patch's
   closest point is held at the edge, runs onto no face there (one helix's cylinder above the
   other's, the turns touching); and a face counts as lying on own only where their tangent
   planes are one (`facesAlong`): a helicoid meets the cylinder its edge lies on square, and a
   step down the cylinder projected on the helicoid comes back to the edge, on the cylinder, so
   `coincidesWith` took the helicoid for lying on it and the cylinder's patch was dropped whole
   at a chord of 0.003 mm.

Made (sound, every ray agreeing with the oracle, the volume of the two helices less their
overlap): whole turns at a pitch of 10 (1 and 2 turns, each turn 1 into the other's) and of 12
(touching), at chords of 0.01 and 0.003 mm; half a turn at 12. Refused still, not followed: a
pitch of 11 (the loops half into each other), 12 over a turn and a half and three turns (the
Boolean's trims fail), 10 over three turns at 0.003 (sound at 0.01) and over a turn and a half at
0.01 (sound at 0.003). Runtimes: a turn at a pitch of 10, 0.3 s; two turns at 12, under a second
(was 42 s of processor, failing). No golden moved. A helix meeting its own turns
(`ErrHelixTurnsOverlap`) was not tried: the same rules would apply to its turns cut apart.

### Helices, the leftovers (helix-leftovers, 2026-12-08)

Same fixture (`TestBooleanMirroredHelices`, `TestOracleMirroredLoopsUnited`). Three causes, each
diagnosed from the naked edges of the mesh and the trims near them, all in `pkg/srf`:

1. **The chord tolerance's flip was the thinning.** At a pitch of 10, three turns at 0.003 mm, the
   holes were triangles of three points on one helix: B's top edge (an operand's curve, on B's
   cylinder) and the curve where A's cylinder meets B's top helicoid (taken along that edge's
   points, `piecesAlongEdges`) left the intersection stage with the same points, then
   `RemoveShortSegments` thinned each against its own pair of patches, A's cylinder cut at other
   angles than B's, and they dropped different points (29.2° kept on one, gone from the other).
   Whether a point goes turns on the chord tolerance, hence the flip. Skipping the thinning of
   degree-5 curves between helix mates made every case sound and confirmed it; what was kept: a
   curve that took another's points in a Boolean of helix mates records it (`SCurve.follows`,
   the edge piecesAlongEdges followed, or the identical curve findExact gave, if in the shell),
   is not thinned, and takes the thinned points of what it follows between its own ends after
   (`followThinned`). A curve following one the deferred sink has yet to add has no handle and is
   thinned as before; none of the cases needed it.
2. **Pitch 11: a curve's points past the trim in `trimPointsOff`.** The holes were on A's
   cylinder by B's end cap at 180°: the mesh of A's patch had a vertex at z = 17, the cap's far
   corner, nowhere on the patch. `trimPointsOff` took every point of a trim's curve, the line
   along B's cap edge from z 11 to 17, though the trim used 11 to 11.5; the point 17, off the
   patch, came back clamped to the parameters of the trim's own point at 11.5, and as a point the
   surface misses it replaced that vertex in the mesh. Now only the points the trim walks
   (`trimRangeOf`, as `makeTrimEdgesInto`). Not gated: it moved no golden.
3. **Pitch 12, a turn and a half and three turns: an edge on a helicoid a millionth and a half
   off.** The end caps' trims did not close. (a) At a turn and a half the cap's edge where it
   stands on the other's helicoid was classified by rays (inside both ways) for the part of it
   whose middle lay 1.01e-6 from the patch, past LengthEps, in `classifyEdgeOn`'s edge-on-surface
   step; the patch's stray is allowed there now (`lyingTol` of the other's patch, only between
   helix mates). (b) At three turns the edge, taken back from the helicoid's own parameters,
   lay 1.4e-6 off the flat cap's plane, outside the cap's box, so neither the cap nor the
   helicoid was among the surfaces near it; `surfacesNearWithin` grows the boxes by the own
   patch's `lyingTol` (LengthEps, and the index, for everything but a mated helix's patch).

Measured after (`pkg/srf`, union of the two helices, sound and the closed-form volume within
2.2e-3, all chord-loss): pitches 7, 8, 9, 10, 10.5, 11, 11.5 and 12, turns 0.5, 1, 1.25, 1.5, 2,
2.5 and 3, chords 0.01 and 0.003: 112 of 112. Through the sketch at 0.01 with the oracle: the
pitch of 11 a turn, 10 and 12 a turn and a half added to `TestOracleMirroredLoopsUnited`.

**A helix meeting its own turns, united by half turns.** `uniteHelixTurns` (`pkg/sketch`) cuts a
helix whose turns meet (`helixTurnsMeet`) into pieces of at most half a turn, none meeting
itself, and unites them in order (`joinPairwise`, which refuses a union not sound; until
2026-12-10 `joinStretches`, one piece at a time into the shell so far, see below). The pieces
a turn apart share the screw and the Boolean takes them as it takes the mirrored loops; no new
rule was needed. Measured in `pkg/srf` (rectangle x 2 to 4, 6 high, turns 1, 1.5, 2 and 3, chords
0.01 and 0.003): pitches 3, 4, 5 and 5.5 all sound with the covered volume (32 of 32); pitch 2
sound at a turn and a half or less, not at 2 and 3 turns; 2.5 and 1.5 not at 2 turns. Where it
fails, three turns lie over one another: the line where two half turns meet on the cylinder,
at 0° from z 5 to 8.5, kept a vertex at 6, the corner of the first piece's start cap, on one
side and not the other. Pieces of 0.4 turn, so that no seam lies at the start's angle, failed
at more pitches (4 still sound). So a profile more than twice the pitch along the axis is
refused before any Boolean (`helixTurnsDeep`); up to twice (each turn's top on the foot of the
turn after next, pitch 3) it is made. Through the sketch with the oracle:
`TestOracleHelixTurnsUnited` (the four cases `TestOracleHelixTurnsRefused` had, and pitch 3);
`TestOracleHelixTurnsRefused` keeps 2.5 and 2. One goroutine and eight give the same meshes for
the half turns at a pitch of 4 and the mirrored pitch of 11 (`TestBooleanMirroredHelicesSameAsSerial`).

**Half turns united as a tree (2026-12-10).** Each half turn was united into the shell so far, one
Boolean after another, so none could run beside another. `joinPairwise` (`pkg/sketch/sweep_cross.go`) unites neighbours with neighbours, level by
level and in order, a level's unions at once through `pkg/internal/par`, each into its own slot,
then makes the same soundness check as `joinStretches` (`soundJoin`). Each union still joins
pieces that are neighbours along the helix, and the pieces a whole turn apart meet inside the
same unions as before, a level later. Measured, rectangle 6 high at a pitch of 4, chord 0.01,
`GenerateAll` wall time on 32 processors: twenty turns 16 to 20 s before, 7 s after; forty
turns 35 s before, 11 to 12 s after. On one processor the two are the same within the noise
(forty turns 1 min 54 s and 2 min 7 s side by side): the cost is not the operands' size but the
Booleans between the patches of pieces a whole turn apart on one screw
(`intersectHelicalAndCylinder`, half of the processor time), as many in the tree as in turn;
the levels of two and four half turns, where those first meet, take most of it, and the levels
above, with shells of a hundred and two hundred surfaces, a few seconds. So the gain is the
processors, and a faster helicoid-cylinder intersection is what would cut the work. `TestHelixTurnsUnitedSameAsSerial` checks one goroutine and
eight give the same mesh and curves at three turns, `TestOracleHelixManyTurnsUnited` (`HEAVY`)
twenty turns sound with the oracle and the covered volume. Sweeps in stretches keep
`joinStretches`: their stretches are few.

## Fitted sweeps straddling (solid-silent-wrong, 2026-11-29)

Since 2026-11-27 a lathe, revolve, helix or a rigid sweep's arc refuses a profile that moves forward
through its own plane in one part and back in another (`ErrProfileStraddles`, `straddle.go`). A
fitted sweep (along a cubic, twisted, held to a direction, or in runs joined at a corner beside a
cubic) was not checked. Its arcs were, before fitting: the path refuses a profile reaching an arc's
axis as a bend too tight, and so refused every bend tried, twisted or held, with the profile past the
arc's centre. Along a cubic nothing did. The S-shaped cubic (0,0,0), (0,0,20), (30,0,20),
(30,0,45), its tightest bend of radius 16.27 near the start, centre on +x, a rectangle on XY with
y from -3 to 3, measured with the oracle (a union of the profile placed along the path, so right by
construction):

| Profile x | Before | Now |
|---|---|---|
| -3..3 | 2036 mm³, oracle 2034, sound | as before |
| 5..15 (short of the centre) | made, sound, rays agree | as before |
| 5..25 | 6787, oracle 6893, 64 rays disagree, fails Check Solid, no problem | refused, straddles |
| -20..20 | 13575, oracle 13590, fails Check Solid (edges through triangles), no problem | refused, straddles |
| -25..-5 | refused, passes through itself | refused, straddles (checked first) |

So it is the same fault as the arc's, not a bend too tight in the fitting's sense (the sections stay
within the tolerance; `topo.SweepPath` only refuses for more than its most sections). The check,
`fittedStraddle`: at 128 places inside each piece of the path (inside, so a mitred corner between
pieces, which turns the profile at once, is the corner's joint to judge), the motion `Motion(s)` is
rigid, so the velocity of the profile's points, taken between `Motion(s ± h)` for a quarter of the
places' spacing, is affine over the profile's plane, and so is its part along the moved normal.
Scaled by its gradient in the plane it is a signed distance from the line where the motion runs
along the plane, and `loopSetReaches` seeks it past `straddleEps` both ways over the profile's
curves, as `turnStraddle` does. A twist turns the profile about its path, a velocity square to the
normal for a profile square to the path, so it barely moves the line; held frames likewise. Joined
runs are checked run by run, the profile moved to each run's start (`sweepRuns.starts`). The oracle
builds no runs; the refused run case is the same cubic followed by a line at 30°.

## A cut beside a curved edge (k3-loft-near-edge, 2026-12-06)

The pen cap (a user's model of about 330 groups, too large for `testdata`) is a lathed body with
fifteen gullies cut by lofts of triangles. At a chord tolerance of 0.1 mm the cut `split-02` and
every one after it failed; at 0.05 all were sound. Two faults, both where a cut's side runs beside
an edge an earlier cut left.

**The side of a curved trim, told by its chords.** `split-02`'s loft side crosses a face of
`gully-04`'s side (a ruled cubic patch) 0.03 mm inside the patch's edge with the cap. That edge
is a curve of chords (three points over 3.7 mm at 0.1), and so is the new curve (four points);
their chords bend at different places and cross. The trim BSP is built of the edge's chords, so
the new curve's 2.5 mm chord between 19.87 and 17.38 had its middle outside it, and was dropped
both from the loft side (`ss.Bsp`) and from the cap's face (step 7, `origBsp`): two outlines open.
Within the band about a curved trim's chords where the BSP can't be trusted (`curvedClearance`:
the tolerance, or the chord's sag where that is more), the side is now told by the trim's curve
(`pkg/srf/boolean_near_trim.go`): the chord's middle is taken onto both surfaces (p), the trim's
curve at its nearest (q: the exact curve, or for a curve of chords the point on both of its
surfaces), and p lies inside where p - q points the way the BSP puts inside. That way is told
in uv, a little off the middle of the trim chord's uv segment, which is what the BSP is made of.
`outsideExactTrim` (2026-11-27) told it in xyz, off the chord's middle; on a curved surface the
chord's middle projects inside the face by more than the probe's step (0.0015 in u against
0.0001), and the first try that way put every chord of a gully on the wrong side of the face's
end arc: `gully-02` failed. `outsideExactTrim` now runs only where the new test decides nothing.

**A march that went one way from the middle.** In the slotted gullies (`*-thru`, the newest
file) at 0.1, `split-01-thru`'s loft side meets the cap's body along a curve with three seeds:
its two ends and, at 21.37 mm, a crossing of the body face's trim inside both patches. The march
started from that crossing, went to the near end, and left the far end's seed alone, which
starts no march: 4 mm of curve lost, both outlines open. As `passesThrough` revives the seed a
march stops at, the start is now revived where an odd seed is left and the start lies inside
both patches, marched away from the way the first march went.

**The fixture.** `TestCutterBesideEdgeSweep` (`pkg/srf/contact_near_edge_test.go`): a rod of
radius 5 bored across by radius 3 (the bore's curve with the rod is marched, in chords), cut by a
cylinder of radius 1 to 4.5 whose top lies -0.6 to 0.9 of the tolerance from the bore's, at 0.1
and 0.05, turned 0 and 35°; volume against a quadrature of the drawn solid. Of 132 cuts, 28
failed before, 8 with the side fix alone, 20 with the march fix alone, none with both
(`TestMarchGoesOnPastItsStart` keeps one of the march's). A cutter inside the bore that crosses
it at under 2.5° is nearly tangent, not beside an edge, and is left out: at 1.8° it fails.

Two existing tests moved, for the better: a pin 0.03 mm over a bore at 0.1 (`TestBetweenFusedSaysHowFar`)
and a pin 0.6 of the tolerance over a plate's bore (`TestPinOverBore`) are now united as
drawn, sound and of the drawn volume, rather than failing as drawn and being fused; the first
test fuses a pin 0.03 mm under instead. No golden moved.

**Left.** The slotted gullies at 0.02 fail from `split-02-thru` on, as before: the slot's end
plane meets the cap's cylinder in an exact circle that crosses an earlier gully's edge (curve 530
in that Boolean, between the cylinder and the gully's side) and is not split there, so its chord
across the edge is classified whole by its middle, outside, and the end plane's outline stays
0.04 mm open. Fixed the same day: see "A circle across an earlier cut's edge" below.

**The cap, after.** `telesapr-cli run` of a script that sets the tolerance and checks each gully
group, on copies: the gully lofts (`cap_origin_triangle_gully`) all 15 sound at 0.1, 0.05 and
0.02 (at 0.1 before: 5); the removed volumes at 0.1 within the mesh's error of those at 0.05
(`split-02` takes 10.0 mm³ at 0.1, 10.7 at 0.05, 11.4 at 0.02, every gully alike). The slotted
gullies (`cap_with_hollow_gullies`) all 15 sound at 0.1 (3 before) and 0.05; at 0.02 five, as
before. At 0.05 and 0.02 every group's volume is as before to the last digit printed, and the
times are the same (4.9, 7.2, 8.9 s for the lofts at 0.1, 0.05, 0.02; 6.7, 9.5, 12.1 s for the
slots).

## A circle across an earlier cut's edge (k3-circle-across-edge, 2026-12-06)

The slotted gullies at 0.02 (the cap's tolerance there is 0.0117 mm), left above. In
`split-02-thru`'s Boolean the slot's end plane (surface 32 of the slot) meets the cap's inner
cylinder (surface 23; the cap is hollow and the material lies outside it) in an exact circle.
The circle crosses the edge an earlier gully's side (surface 187) left on the cylinder, a curve
of chords. `copySplitAgainst` did find the circle's chord's hit on the gully's side: the ray
cast is of the untrimmed surface. It dropped it as outside the side's face, 0.017 mm from the
BSP's edge against a slop of the tolerance. It was right that the hit is outside: the chord lies
inside the cylinder by its sag (0.0096 mm there), in the bore's air, and the gully's side runs
from the cylinder outward into the material. The hit is that much off the face beside its edge;
the true circle meets the side exactly on the edge. So the circle was not split at the edge, its
chord across it was kept or dropped whole, and the end plane's outline stayed 0.04 mm short.

**What failed first.** The previous lane's reading, that the hit lay inside the face and the
BSP of the edge's chords put it outside, led to deciding the raw hit by the trim's curve
(`sideByTrimCurve` on the hit, as the trim pass does since the morning): it said outside, by
0.0096 mm, and nothing changed. The point to judge is not the hit but where the split would go:
the hit refined onto the circle, which lies on the trim's curve.

**What was built** (`splitByTrimCurve`, `pkg/srf/boolean_near_trim.go`). Where the BSP puts a
hit outside by more than the tolerance, and the hit lies within a curved trim's band of its
chords plus the chord's own sag off its curve (an exact curve's chord: the distance from its
middle to the curve), the hit is refined onto the curve being split as a kept one is, and kept
when the refined point lies on the trim's curve (within LengthEps of the point on both of its
surfaces) or inside it by that curve (`trimCurveSide`, which `sideByTrimCurve` now wraps). The
refined point is looked for a tolerance further off the trim's chords than their sag estimate
(`chordSag`, from the turn at their ends): where the hole's side meets the bore at a grazing
angle the chords sag more than it says, and the point on the curve was missed by 0.0016 mm. A
split at a point on another face's edge costs nothing if no trim needs it.

**The fixture.** `TestEndCircleAcrossEdgeSweep` (`pkg/srf/contact_near_edge_test.go`): a tube of
radius 8 bored to 5, with a hole of radius 1.5, 3 or 4.5 across it along z, cut off by a plane
at 14 places across the hole, at 0.1, 0.05, 0.02 and 0.01, turned 0 and 35°; volume against a
quadrature of the drawn solid. The plane's circles on the bore and on the tube cross the hole's
edges. Of the 336 cuts 28 failed before, at every tolerance (all four at radius 4.5, 0.9 mm past
the hole's middle: `TestEndCircleSplitAtCurvedEdge`); 2 with the band without the further
tolerance; none now. No golden moved.

**Still left.** The nearly tangent cutter of `TestCutterBesideEdgeSweep` (under 2.5°) fails as
before: its fault is elsewhere, the rod's side quarters losing pieces at the cutter's ends
(ROADMAP K3).

**The cap, after.** As above, on copies: the slotted gullies all 15 sound at 0.1, 0.05 and now
0.02 (five before); at 0.1 and 0.05 every group's volume is as before to the last digit printed,
and at 0.02 within the mesh's error of those at 0.05 (the solid after the last, `gully-03-thru`,
2852.585 mm³ at 0.02 against 2852.814 at 0.05). The gully lofts are as before at all three, to
the last digit. The times are the same within the noise of a loaded machine: run before and
after one by one under a load of about 60, 18.7/21.1, 35.1/35.9 and 48.4/49.7 s for the slots
at 0.1, 0.05, 0.02 (at 0.02 the earlier run stopped being sound at `split-02-thru`), and
16.2/16.4, 24.6/22.3, 27.3/26.8 s for the lofts.

## A cone less a block over the lathe's start (k3-cone-less-block, 2026-12-08)

`TestPlaneThroughConeAxis` (`pkg/srf/surfinter_cone_axis_test.go`): a lathed cone (radius 10,
height 12, four quarter patches, the apex a folded side of each) less a block above z = 4 whose
side runs down the axis, turned in 5° steps. Since the exact lines of `intersectPlaneThroughConeAxis`
(2026-11-29) it was sound at 54 of 71 turns; at 275° to 355° every Boolean failed, the mesh open
and 985 mm³ against 1070.47.

**The cause.** At those turns the block covers the whole quarter from 0° to 90° above z = 4. The
patch's outline is its base, its two seam lines split at z = 4, and its folded side at the apex;
the only curve across it is the circle at z = 4. The outline's chain above the circle runs from
one seam's cut up to the apex, along the folded side, and down the other seam: three edges, and
step 6 of `makeCopyTrimAgainst` classified it by its middle edge, the folded side, which on the
surface is the apex alone. The apex lies on the block's side plane, so the edge is on neither
side of the block: its side came from normals taken at a point where the patch has no tangent
along the side, and at these turns they said outside. The chain was kept with the circle, the
outline had a point of three edges, and the trim did not assemble. At the other turns the same
guess happened to come out right. `middleOffPoles`, which picks the nearest edge to the middle
with a length on the surface, was used only where a line up a generator had been mended to the
pole (`poleSides.mend`), and here none had: the circle is not a line.

**What was built.** Step 6 classifies every chain by `middleOffPoles`. On a patch with no
folded side it is the middle edge, as before, at the cost of two evaluations of the surface per
chain. All 72 turns are sound, volumes 1066.6 to 1066.8 mm³ at a chord of 0.05 (the mesh's
deficit against 1070.47, as at the other turns); the test takes 275°, 300°, 315°, 330° and 355°
besides its earlier six. The ray-cast oracle of `pkg/check` cannot be used there (it imports
`pkg/sketch`, which imports `pkg/srf`); the volume is checked against the closed form.

**What failed first.** Nothing was tried before this: the debug dump of the failing patch's
edges (orig, inter, final) showed the whole outline kept, and the chain's middle at the apex.

## A cutter crossing a bore at a grazing angle (k3-tangent-cutter, 2026-12-08)

`TestCutterBesideEdgeSweep` left out the 8 cuts whose cutter, inside the bore, crosses the bore's
circle at under 2.5° (1.25° to 2.2°); 2 failed: radius 3.5, top 0.01 mm under the bore's, at 0.1,
crossing at 1.8°, turned 0° and 35°. The cutter's circle meets the bore's at y = ±0.64, either
side of the top, the cutter inside the bore between and a hair outside it beyond.

**What failed first.** Three places, one fault: a crossing found from a chord's hit and refined
onto the point on three surfaces (`PointOnSurfaces`, a Newton step on their tangent planes) went
to the crossing's mirror image, on the far side of the top. At 0.1 the rod's trim along the
bore (the curve where the rod's side meets the bore, thinned by `RemoveShortSegments`) has one
chord from the top, y = 0, to y = 1.09, sagging 0.05 mm; it hits the cutter at y = 0.056, near
its end, and the step from there, the surfaces nearly tangent, lands at y = -0.64, off the patch.
So (1) `intersectByMarching` dropped the seed there: the curve where the cutter's upper quarter
meets the rod's side had one seed, at its other end, and was never marched; (2)
`copySplitAgainst` dropped the split of that trim at the cutter; (3) in
`intersectCoaxialExtrusions` the bore's profile chord hit the cutter at y = 0.03 and the line
along the shared axis was refined to y = -0.64 too, or at smaller angles not moved at all (the
step not converging, the hit left off the bore), and the line where the cutter meets the bore
was not made. The rod's side quarters and the cutter's upper quarters were left open. The first
reading, that the rod's quarters lost pieces at the cutter's ends, was the march's missing curve.

**What was built** (`pkg/srf/surfinter_graze_seed.go`). Where the refined point runs off (off
the patch or a surface of the curve, in the seeds and splits; off the chord's span by more than
the tolerance or off the profile's surface, in the coaxial lines), the crossing is bisected
along the curve between the chord's ends by its side of the surface along the normal, the side
taken off the whole surface past the patch (`bisectCrossing`); for a curve where two surfaces
meet, each chord point is taken onto the curve (`crossingAlongTrim`), and for a profile the
point of its exact curve; the result is refined onto the surfaces from there, kept as bisected
if that runs off again. The profile's check is made with the point carried along the axis into
the stretch both extrusions share: in the plane through the origin, where the hits are refined,
an extrusion that doesn't reach the origin would have every hit bisected. Nothing changes where
the refinement lands on the patch, so no golden moved. Each of the three is needed: with all,
the 8 cuts are made, sound and of their volume as drawn; without the seed, the split or the
coaxial line, 33, 36 and 24 of a wider probe of 378 near-tangent cuts failed, against 36 before
and 18 with all three (radius 3.2, crossing under 0.85°).

**Tried, not kept: the sides by the tangent.** The 18 left fail where the line where cutter and
bore meet is classified: `edgeNormalsWithinSurface` takes each side's direction as a chord a
tolerance long, which turns off a curved face by the tolerance over its diameter (1° for the
bore at 0.1), and crossed at less, both sides read as the same side of the other face and the
line is dropped. Laying those chords in the face's tangent plane, where the edge-on-surface test
found the two sides alike but the tangent plane told them apart, made all 378. But a cutter of
2.8 poking 0.0002 to 0.001 mm out of the bore's top, a lens thinner than the tolerance, went
from refused to made with meshes that cross (the two faces nearer than their chords' sag): a
refusal turned into a wrong solid, so it was taken out. Those crossings stay refused:
`TestCutterNearlyTangentRefused` kept two (0.83°, 0.56° at 0.1). Both are made since 2026-12-25, at a
finer tolerance ("Every failed Boolean is made again finer", at the end), and the tangent planes tell the
sides now that a mesh that crosses is looked for and made again ("Near misses").

**Found, not fixed.** A cutter wider than the bore with its top a hair over the bore's (0.0002 to
0.001 mm at 0.02 to 0.1), meeting no crossing at all, gives an open or self-crossing mesh with no
refusal, before and after this work (in ROADMAP K3). The sweep keeps its tops a tenth of the
tolerance or more off the bore's.

**The cap.** On copies, with the old and new `telesapr-cli`, a script setting the tolerance and
checking every gully, split and join group: both caps sound in every such group at 0.1, 0.05 and
0.02 (504 groups of the slotted cap, 323 of the lofted), no group with a problem, every volume as
before to the last digit printed (the slotted cap's last, `gully-03-thru`, 2857.254, 2852.805 and
2852.585 mm³). The times could not be compared: the machine ran at a load of 90 to 145, and the
two runs' times differ either way by more than the whole regeneration takes unloaded.

## Threads screwed into each other (k3-thread-flanks, 2026-12-12)

A cap and a barrel with triple-start threads, M12xPh4.5P1.5 with level starts, linked and joined
by a screw mate, the cap turned by 180° to 360° (`pkg/script/api/thread_engaged_test.go`).

**Overlapping by 0.05 mm, refused at 0.1 %.** At a chord tolerance of 0.0625 mm the intersection
failed at 225° to 360°; at 0.0137 mm it was sound. Its trims are right at either. The two threads
share a ring between the cap's bore (5.2) and the barrel's root (5.238): two cylinders 0.038 mm
apart, less than the tolerance, so their chords sag past each other, and the mesh crossed itself
along 27 to 104 edges. `snapBetween`'s retry, for faces nearer than the tolerance that should have
been one, fused the two and lost the ring.

Built: `retryFiner` (`boolean_finer.go`). Where the Boolean as drawn and the fused one both fail
and `snapBetween` found faces that close, it is made again at half their distance, then at half
that. The operands' curves get points at the finer tolerance between those they have
(`followedAt`), since the sag of the old chords is what crossed. The result keeps that tolerance
(`SShell.finer`), and so does what is made of it: meshed at the old one it would cross again. It
is not saved in the file: a linked model is followed at the tolerance of the drawing that links it,
as before. All five turns are sound, at 0.1 % within 2 to 3 % of the volumes at 0.02 %, and so are
the union and both differences.

**Lying on each other (clearance 0).** The flanks lie on one helicoid, the crests on the roots.
Where the time went, 5 to 11 s a check:

- `sameHelicalSurface` asked that one profile lie along the whole of the other. A nut's flank runs
  5.188 to 6.0, its screw's 5.188 to 6.08 the other way about: neither does, so coincident flanks
  were marched along each other, every closest point restarted from a dozen places. It now asks
  for a shared stretch whose ends are ends of a profile (`sharesProfile`).
- The fused retry turned the flanks 0.008 mm off each other and marched them again, 8 s, and
  failed; the finer ones ran past two minutes. None is tried where helicoids of the two meet
  (`helicoidsMeet`).
- A third of the rest was `closestPointRestarts` sorting a whole grid for its nearest dozen.

Those brought it to 1 to 2 s, still refused. What then made the intersection sound
(`SShell.helixFaces`, set for an intersection of such operands alone):

- A thread's own edges where flanks meet the blank's cylinder are marched, points with no curve,
  on the same helix as the other's exact crest edge but with other points. They get the flank's
  row as their exact curve (`exactHelixRows`), and a flank's meeting with a plain cylinder about
  its axis is its row too, not marched.
- Two patches of one helix cut at other angles stray by a few millionths of a millimetre, above
  `LengthEps`. Points that near are one point in `piecesAlongEdges` and `pointsBetween`, stretches
  that short are dropped, and trim points that near a patch's side are put on it (`toOutline`):
  edges along the side were classified as inside it.
- Three or four curves run along one helix, each on its own patches; none is thinned
  (`RemoveShortSegments`), as each was thinned its own way.
- The circle where a crest meets an end face runs on past the crest, and its closest points there
  run along the crest's side: segments wholly off the patch are dropped (`holds`).
- A linked part keeps the points it was saved with. In a drawing with a finer tolerance its chords
  sag by twice that, and a seed sought within the tolerance of a chord was not found: the operands
  are brought to their own tolerance first (`engagedOperand`).

Eight of ten cases are sound (five turns, two tolerances). The volumes, 0.07, 2.94, 9.5 and
16.3 mm³, are where those of overlaps of 0.02 and 0.01 mm tend to (225°: 7.40, 4.96; 315°: 20.05,
17.89). Estimates by the meshes came out up to 1 mm³ larger: the chords of two faces lying on each
other cross. Clearances of 0.005, refused before after 26 to 32 s, are now sound in 11 to 12 s on
the same loaded machine.

**Left.**

- At 360° a seam of one's crest lies 0.003 mm from one of the other's, and the strip between is
  classified as neither. Refused at both tolerances.
- The union and the differences. The gap between bore (5.2) and root (5.188) would stay as a
  helical void 0.012 mm thick, closed where crest meets root along edges both parts share; with
  the rules above 17 faces lose their outlines at 180°. The rules were also tried for every Boolean:
  they broke the union of two loops touching turn on turn (`TestOracleMirroredLoopsUnited`,
  `helix_touches_1.5`), which is why only an intersection has them.
- A nut on a screw at a phase that no mate gives, crests on roots but flanks crossing, is still
  refused: no helicoid is shared, so none of this applies.

**The plane (2026-12-23).** On arm64 the intersection at 225° came out 7.2 for 2.94 mm³ (19.4 for
15.9 overlapping), and was taken for a Boolean wrong at some planes of the ridges. It is right at
all of them. `Assembly.Screw` moves the cap by up to half a pitch to where its ridges fit, and the
planes the ridges start in decide how far, so the barrel's end runs into the cap by another depth.
Over eleven pairs of planes the volume follows the cap's height alone, to 0.001 mm³, and rays cast
through the two parts' meshes, with no Boolean, give the same: 0.43, 2.94, 4.98, 7.20 and 11.69 mm³
with the cap at -6.250, -6.625, -6.812, -7.000 and -7.375 (one of the eleven was refused). The rays
read about 0.1 mm³ more where the flanks lie on each other, their chords crossing.

What was wrong is that the plane was a tie of three, settled by the last bit
(`startsClearOfJoins`): it is now the first of planes as good as each other, the same on every
processor. The volumes above this paragraph and in "Left" are of the planes from before. At the
planes now, the intersection is made at every turn tried at 0.1 % (90° and 180° to 360° by 45°).

**Lesson.** A volume that a test expects from a screw mate holds for one place of the part. Before a
Boolean is blamed for another volume, compare where the operands are, and cast rays through them.

## A thread beside a chamfer's cone (thread-solids, 2026-12-14)

M30x0.75 chamfered over 10 mm was unsound at every one of the 32 ways of starting it. The lead
angle is under half a degree, so the crest and the foot of the ridge run beside the circles of the
chamfer's cones for tens of degrees, nearer than their chords sag: 0.004 mm where a chord sags
0.013.

**Cause.** `copySplitAgainst` and the marcher's seeds both take the points where an edge's *chords*
cross the other operand's face and refine them onto the edge. A chord that sags through the cone
crosses it where its curve does not, or twice near the one place where the curve does. Refined,
such a hit lands off the curve, or on the true crossing from the wrong chord, 0.0025 mm from where
the right chord finds it. Exact curves were let off within the chord tolerance, marched ones were
not asked at all. Two seeds where the cone's cut has one stop the march at the wrong one; a seed
where it has none starts a march to nowhere.

**Built.** `crossingOnChord` holds each hit to the curve: kept where it lies on the curve and
between the chord's ends, else bisected along the curve where the ends lie on either side of the
face, else none. Where there is none the chord is halved (`halveMissed`, now for marched curves
too), so that the trims keep to the side the curve is on. Not where the hit lies a hair past the
chord's end: that crossing is the next chord's, and halving brought a ring's seam that leaves the
pot's side at a tangent so near it that its side could not be told (2 of the 144 of
`TestHandleOnPotSweep`).

One fault was left, the chamfer's cut open with no failure said: a vertex `fuseVertices` had moved
0.0001 mm was no longer where a trim of the cone ended, and the trim ran on to the curve's end.
`snapTrimEndsToCurves`, made for helices' patches, now does every surface's.

Tried and left out: skipping a split that grazes the face near a chord's end (it moved the
mismatch to the next face), and a shorter probe beside an edge when classifying (no effect: the
points themselves were wrong).

**M30x0.5** is a second thing: its helix group's mesh crosses itself at every start, though its
trims are right and the chamfer then cuts the place away. All starts were refused and the last was
left, which was open. `redrawThread` now takes the first start whose last solid is sound where none
has every one sound. What crosses, and the cure that leaves nothing to search, is the next section.

**Meshes that leave their surface.** With more near Booleans made as drawn, a cone 0.003 mm off
its countersink came out closed and 3 % short: where the two cones' meshes crossed, the mender
meshed them by the ear clipper, whose chords went across the whole patch. `meshUnsound` now takes
such a mesh for unsound (`partsBy`), and the pair is fused as before. The mesh drawn is refined
there since (the last section).

**Result.** 624 threads, rods and nuts of M20 to M40 x0.75 and M30x0.5, x1 and x1.5, 5 to 20 mm
long, chamfered or not, to the end of the part or short of it, at 0.05 %, 0.3 % and the default
tolerance: 59 were unsound, all chamfered, and none is now. The volumes of the 565 others moved by
0.05 % at most. The 59 took 86 s each to be refused on a loaded machine and take 15 s
(`TestFineThreadsOfWideRods` keeps twelve of the 624). Pins 0.03 mm over or under a bore's size at a
chord tolerance of 0.1 mm, fused before, are now made as drawn (`TestBetweenFusedSaysHowFar`).

## A fine ridge beside the cone it comes out of (fine-thread-first-start, 2026-12-14)

A chamfered M30x0.5 was drawn all 32 ways (`redrawThread`) before one was taken, M40x0.5 and M60x0.75
too, or up to a dozen ways where one had every solid sound.

**What crosses.** The ridge comes out of the cone the turning ends in foot first. Between the circle
where the cone has the foot's radius (14.679 mm) and the foot's own edge, a sliver of the foot's face
shows, 0 to 0.013 mm wide over the 5° of one chord. Both edges are chorded at 0.025 mm and sag up to
0.016, but at different places: where the foot's chord is furthest in, the circle has a point. So the
flank on the one chord passes through the cone on the other. At a coarser lead the sliver is wider
than the sag within a chord of where the two edges meet.

**Built.** `SShell.MatchEdgesBeside` gives the two edges points at the same places: for each point of
an edge of a face within twice the chord tolerance of another of its edges, the nearest point of that
other's curve. The chords then sag alike and the faces keep their sides. It only adds points, on the
curves, and only where the solid's mesh crosses itself without them and does not with them; the solid
is else left to the bit. The pipeline asks it of the solids of a modelled thread alone
(`Sketch.makesThread`). A thread with no edges that near costs the search of its trims, 2 to 10 ms of
the 0.4 to 1.7 s of processor a thread golden's regeneration takes; one with them, a mesh (0.1 to 0.3 s,
two of the 21 goldens). No golden moves.

The crossing is looked for in the mesh at the solid's own tolerance (`meshCrosses`): refined where
faces lie near (`nearMesh`, below) it would be clear, and refined anew each time it is drawn.

**Why not the others.**

- *Stopping the search early* at a start whose last solid is sound leaves the helix group crossing
  itself: whoever shows, checks or exports that group, or suppresses the chamfer, has an unsound
  solid. And a thread that has a wholly sound start, the 12th of a blind M30x0.5, would have lost it
  or have been searched for as long as before.
- *A tolerance bounded by the lead* (a chord sags less than it climbs at 0.2 P²/R) is 0.003 mm for
  M30x0.5 in place of 0.025: some three times the points on every curve of every thread that fine,
  the sound ones too, and all that is made from them.

**Result.** 504 chamfered threads of fourteen sizes from M12x0.35 and M16x0.25 to M80x1 and M100x1, rods and
nuts, 5 to 20 mm long, to the part's end or short of it, at 0.05 %, 0.3 % and the default tolerance:
each has every solid sound at the first start, and so have 180 without a chamfer. Of 136 of them also
made without the points, 56 were sound at the first start and 26 were tried every way; none was
unsound in the end. The volumes at the first start and at the one found by the search agree to
0.002 % (12 threads). An M30x0.5 stud 5 mm long took 33 drawings and 15 s on a quiet machine, 110 s
of processor on a loaded one, and takes one drawing, 5 s of processor loaded; over the 136 the mean
went from 52 s of processor to 9.

The order of `redrawThread` stands for whatever is left: every solid sound first, then the last alone.
A thread saved at a later start keeps it, its solids to the bit; only a thread made or edited anew
takes the first. Opening a file searches nothing: the start is in the drawing, and regeneration never
calls `redrawThread` (`TestFineThreadFirstDrawn` reads one back and compares the bytes).

## Threads nearer than the chord tolerance (thread-solids, 2026-12-14)

An M9x0.75 screw 6g and its nut 6H, 10 mm long, linked by a screw mate, at chord tolerances of 0.1
to 0.5 % and turns of -200°, 37° and 100°. The union and the difference did what the intersection
was known to: at 0.2 % and 100° each of the three left 19 naked edges, at 0.3 % and -200° 78, at 0.5
% 290, and `BooleanFailed` was not set.

**Telling it.** In a closed solid every stretch of an edge bounds one face each way, so the trims of
each curve, as arrows, add to nothing. `trimsOpen` sums them: under 0.2 ms where meshing the solid
takes as long as half the Boolean or more, so every Boolean is asked. It agreed with the mesh on
every case above. Where it says open, the mesh is asked too (`meshUnsound`), and the operands',
since an assembly whose parts stand in each other is open before the Boolean.

**Making it right.** `retryFiner`, at half the chord tolerance and then a quarter, made every open
or failed one of the pair sound, in 0.9 to 1.3 s at 0.2 % where one made as drawn takes 0.25 to 0.4.
It is tried for two threads alone: the other open Booleans found by the tests (an inside touching a
shell's wall along a line, a sweep's corner fill) are open at any tolerance, and two more Booleans
would be spent on saying so. They now set `BooleanFailed`; their callers had looked at the mesh
themselves and refuse as before. An M8 screw and nut of clearance 0, in phase, whose intersection
failed and was estimated by the meshes, is exact now.

## The meshes of faces nearer than their chords (near-face-meshes, 2026-12-14)

Two faces nearer each other than their chords sag have Delaunay meshes that cross. The ear clipper's,
taken there, crossed too (a pin 0.003 mm off its bore at a chord tolerance of 0.1, 144 edges) or
fanned across the patch (a cone as near its countersink: nothing crosses, 4.1 tolerances off the
surface, 3.0 % of the volume).

**What is done** (`nearMesh`, `triangulate_near.go`). The ear clipper is asked first, and its meshes
kept where they cross nothing and stay within two tolerances of the surface, or twice what the
Delaunay ones stray: the meshes of every drawing that was sound are what they were. Otherwise the
Delaunay meshes are taken back and refined: the two faces get the tolerance the gap at the crossings
asks for (the middle one of them, as beside an edge the two share the gap is nothing), the curves that
trim them get points enough for it (`SCurve.followed`), and every face on those curves is meshed
again, so the mesh stays closed. Most need one round. The shell itself is not changed: the points are
the mesh's alone.

**Lofts twisted a third of a turn** crossed however fine the faces were. Their sides share straight
edges, which sag from nothing and so had one chord: one long flat triangle of each face on it, turned
as the face is at neither end. A straight edge between two faces that cross is cut in four each round
(`straightBetween`); one round cures them (`TestLoftTwistedSidesMesh`). The second loft there was
0.3 % out by the ear clipper, sound and silent.

**Where it is given up.** Surfaces that cross or touch have no gap. `cutThrough` tells the first by the
crossing edges' ends, which lie either side of the other surface; a second finer mesh with no fewer
crossings than the first tells the rest. Without the two, 260000 triangles were made for nothing. The
mesh is then as before, unless the ear clipper's strays more than four tolerances: the Delaunay one is
kept, which crosses and is found by a check. An ear clipper's mesh that is kept and lies more than two
tolerances off says so since 2026-12-24: `SMesh.Stray` holds the worst place, a Boolean of meshes
passes it on (`StraysAs`), and Check Solid, `Report.Notes`, the AI programs' `measure` and the mesh
exports tell of it. It is a note and no fault: the faces are right. Of the 352 drawings in `testdata`
none has one; helices whose profile starts on the line it turns along do (a quarter turn 20 long,
at 0.04 %: 3.1 tolerances). Whether the kept mesh crosses turns on the last bits: that one crosses
nothing on amd64 and in three edges on arm64, and others the other way round. The tests take one 24
long of a profile 8 high, clear on both.

**Booleans ask as before.** `meshUnsound` asks the mesh at the solid's own tolerance, nothing refined:
taking a refined mesh for an answer would leave pairs as drawn that are fused now, and move them.

**Tried and left out.** The tolerance cut by 16 at most a round and by the least gap: 62000 triangles
where 11000 do.

**Result.** Pins, cones, drilled tips and ball seats 0.003 to 0.03 mm off or into their seats, made as
drawn: all sound, unions within 1.5 % of a fine mesh's volume; a ball 0.03 mm into a plate is
left crossing, as the two surfaces do. The cross's difference in `TestFittedTubeTouchingExact`, open
before, is sound. An M30x0.5 chamfered over 5 mm is sound at an earlier start, since its helix
group's mesh no longer crosses: 17.7 s before, 1.2 s now.

**Screws in their nuts.** 288 Booleans of M9x0.75 (6g/6H, 4h/5H), M6 (6g/6H, 4h/4H), M12xPh4.5P1.5 and
M30x0.75 at 0.1 to 0.5 % and turns of -200°, 37°, 155° and 290°: 24 had meshes that crossed, at 8 to
2688 edges, with nothing said, and 8 unions of the close classes at 0.5 % were refused. All are sound
now, and the volumes of the three Booleans agree to 0.8 % of the screw's. The 256 others have the
triangles they had. The refused ones had right trims at every tolerance `retryFiner` tried and crossed
at each: where none is sound at its own tolerance, the first that is once refined is taken
(`soundRefined`), and `retryFused` no longer refuses a solid that is. Drawing a union refined takes 0.3
to 1 s where it took 0.1 to 0.5.

## Ordinary shapes that failed (srf-booleans, 2026-12-25)

SolveSpace's test models and the models of its issue reports, regenerated here and compared with the
ray cast: a dozen failed that its later versions close, all of plain extrudes and lathes with arcs in
their profiles. The tests are in `pkg/script/api/boolean_arcs_test.go`, each at several tolerances and
against the ray cast.

**A march past a sharp bend.** A plane 0.7 mm off a cone's axis cuts it along a hyperbola, nearly
straight but for a bend beside the axis. The march's step had grown along the straight, and 20 tries, a
tenth shorter each, bring it down only eightfold: it was taken as it was, cutting off the bend by more
than the tolerance, so whether the Boolean closed changed with the tolerance (open at 0.2 and 0.1 %, not at
0.15). `marchStep` tries up to 40 while the step is still out of tolerance.

**A curve from vertex to vertex.** A march's seeds are where one operand's edges cross the other's faces, and a
chord's hits are taken between its ends. Two rounded corners of a block that share a vertex meet along a
curve whose one end is that vertex and whose other end is where the two are tangent, from which nothing can be
marched: the curve was not made. The vertices that lie on the other face are seeds (`vertexSeeds`) where a
pair of faces has no crossing, or one that is a tangent point. The first trials took them always, and then
wherever there was at most one crossing; `TestFilletPastConeSide` and `TestShellFilletedSweep` failed, by
vertices of an edge that itself runs along the other face, which is then the curve they meet in; those begin
none. What stays out is a curve from an ordinary crossing to a vertex: with those seeds too, a
ridged roller notched along its valleys (issue 738 of SolveSpace's tracker) closes at 1, 0.2 and 0.05 %, but
at 0.5 and 0.1 % some of its ridges are lost and nothing says so, where the Boolean is refused now. (Since
found why, and taken: "A ridged roller, notched", at the end.)

**Outlines crossing in one plane.** Two leaning cylinders that stand on one plane start the curves their sides meet
in where their outlines cross. Each outline lies in the plane of the other's base, so where they cross both are
at right angles to its normal, and `exactTouch` took that for the solids touching there; `dropGrazingSeeds`
then took all four seeds away. A curve at right angles to the surface's normal at both ends of the chord lies
in the surface (`lyingAlong`) and touches it nowhere.

**A plane through a ball's poles.** A ball turned about a line in a flat face has its poles in that face, and the
face cuts it along the sides of its patches. The arcs reach the pole along a patch's side, and in the patch's
parameters a point there may lie anywhere on the folded side: the arc's end was put elsewhere on it than the
corner where the outline has the same piece, and the pieces didn't join. Such a piece's end is
put at the corner (`alongSeam`), as a straight one's was.

**Sides of an edge where faces are tangent.** Where an edge of the other shell lies on the face being classified, and a
face at that edge is tangent to it, `classifyEdgeOn` asks which side the tangent face leaves to. Three things
misled it. The direction out of the edge was a chord in the patch's parameters, which dips off a round patch by more
than the tangency test allows (1e-5), so a tangent face was taken for one crossing; it is laid in the tangent
plane now. The face was measured against the tangent plane of the patch and not the patch: a flat top beside a
cutter's quarter round is flat in that plane and was taken for lying on the round (`tangentDeviation` measures from
the patch itself). And a flat patch was asked whether a curved face lies on it, a quarter of a short edge along,
where a round is still nearer than the tolerance. The difference of a prism with a quarter round came out as the
whole prism, 614,585 mm³ where the ray cast gives 51,149; four shapes of SolveSpace's tests and tracker (1204, 1205,
1806 and the two bars whose rounds meet) had the same fault. The directions are not laid in the
tangent plane anywhere else: the trial of 2026-12-08 above did that for faces nearly tangent and made wrong solids.

**A seed on a straight edge beside a touch.** Where an edge touches the other operand's face, `dropGrazingSeeds` takes
away the seeds that are that touch found a little off, as far as an eighth of the edge's chord, for its sag. A
straight edge has one chord however long, and no sag: a real crossing 0.66 mm from a touch, on a seam of 34, was
dropped and its curve not made. Only curved edges give that allowance now. A sweep of 450 bars with rounded
corners cut, joined and intersected with rounded, leaning cutters, half of them flush with a side, found it: 62 were
refused, and 42 are with this. By the ray cast none of the others is off by more than 0.02 mm; three of the first
150 lose a wall of 0.001 to 0.02 mm, near enough to be closed on purpose.

## A loop lost at a coarse tolerance (2026-12-25)

SolveSpace's issue 1845, two solids lathed from splines that run into each other in one loop, 80 mm
long and inside one patch of each, was sound at 0.5% and finer, and at 1% was the two standing in each
other, their meshes crossing. `intersectClosedLoops` found seeds on the loop at every tolerance;
`marchLoop` gave each of them up. At a chord tolerance of 4 mm its steps are up to 36 mm, and
`ClosestPointOnThisAndSurface` ends after ten rounds: the point was 0.000001 to 0.000005 mm off both
surfaces, or, where the loop bends sharply, on neither, and `inTrim` took either for the loop leaving
the patch.

- The point is projected again from where it got to, then found a half, a quarter and so on of the step
  on (`loopHalvings`), until it is on both surfaces.
- Helped so, false loops closed too: a curve that ends at a patch's edge, marched out and back, and
  faces lying along each other. In each of those a step lands behind where it set out, in no true loop
  of the tests, so such a march is given up.
- The same test stops a step to NaN, which counted as inside both trims and as back at the start. Two
  goldens (`loft-sides`, `loft-sides-guides`) held a loop closed so, that no face used.

`TestLoopFoundAtCoarseTolerance` has six pairs of lathed drops, all lost before. Of 1500 drawn at
random with a chord tolerance of 2 to 4% of their size about 90 are refused or cross, before and
after; the loops now found are then refused in some, where they were lost with nothing said.

## Every failed Boolean is made again finer (2026-12-25)

`retryFiner`, half the chord tolerance and then a quarter, was for threads and for round faces nearer
than the tolerance. Several of SolveSpace's models fail at one tolerance and are sound at another: the
M3 bolt of issue 330 below 1%, the grip of issue 1281 at 0.1 and 0.2%, the trim across a lathe's seam at
0.05%. Now `retryOpen` lets any two solids' Boolean that failed, or is open, try it, the operands
being sound.

- Those three are sound at 1, 0.5, 0.2, 0.1 and 0.05%. No golden moved: nothing that was made is
  made again.
- Of 864 cuts of the bored rod by a cylinder within 0.02 mm of the bore's top, 172 were refused and 16
  are; every one of the others is sound and has its volume as drawn. None went from refused to wrong,
  which is what kept telling the sides by the tangent out. (Now in: "Near misses".)
- The result keeps the finer tolerance (`SShell.finer`), so the groups after it are followed at that too.
- It costs only where the Boolean failed: up to three times that Boolean. The M12 bolt of issue 330,
  still refused then, went from 4 to 12 s at 0.5%.
- It mends what the tolerance causes. A vertex 0.00002 mm off an edge (issue 1608) is as far off at
  a quarter of it.

## Bolts and their heads (ssleft-bolts, 2026-12-25)

Two bolts of SolveSpace's tracker (issue 330), threads of two arcs and two cubics turned both ways from the
sketch, with hexagonal heads, were sound at 0.1 and 0.05 % and open at 1 and 0.5 %. The two had different causes.

**A side told from the chord's middle.** The M12 bolt's head stands on the thread's end. The direction of an
intersection curve's piece in the head's face comes from the flank's normal, which was taken at the projection of
the middle of the piece's chord. The chord lies off the flank by its sag, and the flank is nearly level there, so the projection
goes far along it, to where the normal faces the other way: one piece ran backwards, was dropped, and the hole in
the head's face stayed open. The normals are taken at the point of the curve nearest the chord's middle
(`midpointOn`) where the middle is off either surface. `TestHeadOnThreadEnd` sweeps four pitches, three lengths, both hands and
four tolerances: 81 of the 96 failed.

**A curve out and in within one chord.** The bevel's circle on the M3 bolt's head is 0.017 mm wider than half the flats, so it
passes out through each flat and in again between two of its points. Curves were split where their chords cross
a face, and those chords crossed none; the cone's curve down the flat had no seed. A thread has no part in it: a bare
hexagonal prism fails too. `bulgeOut` looks, for each chord of an exact curve, at the planes, cylinders and cones of
the other operand near it, and puts the curve's furthest point past one in between the chord's ends. Four things
came with it:

- A circle that only touches the flat, as wide as the flats are apart, is split at the point where it touches, and so are
  the other operand's curves through that point (`touchFound`, `splitAtMeets`). Where a face of the curve is tangent to
  the flat too, the solids touch along a line and nothing is split: a disc's side in a square pocket was sound,
  and splitting it there opened it.
- The points between two crossings of one face were thinned to the straight line between them, on which lies the other
  face's edge as well. `keepLens` keeps one point well off that line.
- That point is the curve's own furthest one where the curve's points all lie less than half as far off: with
  one a fifth as far, two of the then 540 discs of `TestDiscThroughBlockSides` read as four faces on one edge
  (a fault of Check's topology, since mended: "Near misses").
- Beside such a stretch the curve's faces lie nearer the other face than their chords sag, and the meshes can cross
  where the trims are right. One pot and ring of the 144 of `TestHandleOnPotSweep` did so, without a word, and was seen
  only when the sweeps were run in full: a Boolean with such a point is looked at now (`pastChord`, `retryOpen`), and
  made at a finer tolerance where its mesh crosses (`TestHandleOnPotCorner`).

Heads bevelled at 16 radii from 0.96 to 1.15 of half the flats, turned three ways, at six tolerances: 81 of 288
failed, 17 do. Discs from 0.999 to 1.04 of a block's half width: 90 of 576, now 44, most of them 0.0001 wider
or a disc exactly as wide, whose difference leaves walls of no thickness. One that was sound is refused now: 0.0001 wider,
turned, united at 2 %, where its bulge of 0.0005 mm used to be missed; it was refused at 1 % and finer. What is left
is refused, or is a lens thinner than Check tells from an edge. The two causes looked at: two crossings nearer to each other than the
tolerance, whose march joins the wrong seeds; and a bevel so shallow that its cone is taken for flat by the ray cast, which
then gives a line one of its two hits. Both are mended since ("Near misses", at the end).

## A loop along a line of touch (ssleft-seam, 2026-12-25)

SolveSpace's `boolean_trim_across_seam` was sound at every tolerance tried from 1 to 0.01 % but 0.05 and
0.045 %, where 37 edges were open. A revolved shoulder is cut from a cone, and the shoulder's round is tangent
to the cone's side along the circle it ends in. `intersectClosedLoops` had found a loop between the round
and the cone: three points on that circle, up to 0.0028 mm off the chord between the outer two, and back to the
first. As three curves they cut the circle and the faces beside it where there is nothing to cut.

**Why there is a loop.** Beside a line two faces touch along each lies within LengthEps of the other for
√(2·LengthEps·R) to either side, 0.004 mm for a round of 8 mm. `ClosestPointOnThisAndSurface` meets there a
double root: it halves its distance from the line at each of its ten steps, and stops anywhere in the
strip or a little outside. The march's way on is the normals' cross product, which vanishes on the line and
points back on its other side. Where a step ended across the line the march turned about, passed its start,
and was a loop. `marchLoop` did refuse a point where the faces are tangent, but only within LengthEps in the
normals' angle, a hundred times less than the 1e-4 found in the strip. Marches from seeds follow the line
too, where a side of one's patch crosses it, and gave a second curve a few microns off the exact one.

**What was built** (`marchCrosses`, `crossesAt`, `surfinter_touch_line.go`). Two faces that meet at an angle a
and bend apart by k cross again a little further on, and one stands a²/2k past the other between. A point where that is
less than LengthEps, or less than ten times how far the two are apart at the point itself (which on a line of touch
is about the same number, wherever the point was left), is no crossing. A march with no crossing at its points or
half way between them is dropped. The line needs no curve: where it is an edge of the result, it is an edge
of an operand already. A cap that stands 0.000003 mm out of a face is found as before (`TestCrossesAtDepth`).

**Result.** Shoulders of five tapers, four rounds, two heights and three turns, as difference, union and intersection
at seven tolerances from 1 to 0.02 %: 295 of 2520 failed, now none (`TestRoundRunningIntoConeSweep`), with volumes
within the chords' of the closed form. No golden moved.

Two kinds of point say nothing of a crossing and are not asked: one on one of the faces alone, as half way along a
chord past the end of the round, and one where the two are parallel but for rounding, as on a seam of both. Taken for
crossings they kept such a loop at some tolerances in 4 of the sweep's 360 shoulders, all of 1.5 mm rounds into a
cylinder (`TestRoundRunningIntoCylinder`).

**Left.** A shoulder whose wall comes out of the cone's top 0.027 mm inside its rim is refused at most
tolerances from 0.05 % up: two circles in one plane nearer than their chords' sag, another fault.

## Two cuts to one depth (ssleft-seam, 2026-12-25)

Found while redrawing the model above by hand: a cone with a flat milled into it, and a second flat across the
first to the same depth, was open at every tolerance but the coarsest. In a cylinder the same cuts are made.

**Chords of their own.** Both floors lie in one plane and meet the cone in one curve where they overlap. A plane
across a cylinder meets it in an exact arc, and `piecesAlongEdges` gives an exact curve along an operand's edge
the edge's points. Across a cone, and any other lathed side but a ball's, the curve is marched, and the second floor's was
marched afresh, from another seed: the cone kept the first floor's edge, the second floor its own curve, and their
chords parted by up to the tolerance. `marchedAlongEdges` cuts a marched curve where it runs between two
vertices of an operand's marched edge, points of the edge all on both faces, and gives that piece the
edge's points; it keeps them through the thinning as helix mates' curves do (`follows`).

**Ends that were not found.** With the first wall past the part's axis, the curve on a quarter of the cone starts on the
quarter's side, an ordinary crossing, and ends at a vertex on the floor, which no chord's inside crosses.
`vertexSeeds` is asked only where a pair of faces has no crossing or a tangent one, since a curve from a crossing to any
vertex was tried and lost a roller's ridges without a word (above; the cause is in the last section). Two kinds of vertex are now taken
beside a single crossing as well (`onward`): one the outline runs straight on through, as the seam does where the wall
stands on it, a crossing like any other but for lying at two chords' ends; and one where an edge
along the other face ends and the curve goes on into the face (`runsOnInto`), as the second floor's does past the
first one's wall.

**Result.** Cones and barrels cut twice, their walls 20 and 7 mm off the axis, through it and past it, at 1 to 0.05 %:
62 of 128 failed, now none, with the volumes of their sections (`TestCutsToOneDepthSweep`). No golden moved.

**Left.** A leaning wall whose foot stands exactly on the part's seam ends the curve at a real corner of the
outline, and is refused as before. So is a second wall that comes within the chord tolerance of the cut's corner on the rim.

## A seam beside a touch (ssleft-seam, 2026-12-25)

SolveSpace's `boolean_near_tangent_cylinders`: two cylinders of radius 46.26 crossing square, one turned 0.01° about its own
axis, so that its seams pass 0.0085 mm from the two points where the cylinders touch.

**What was thought.** An earlier try cut the seams where the ellipses end and told the sides by the distance to the other's
axis. The trims then close with the right volume (237,322 mm³ at 0.1 %, closed form 237,268), and what is
left was put down to two meshes that cross beside the touch, to be meshed finer than the gap.

**What it is.** The same try, made again on today's tree, meshes with 18 naked edges and nothing crossing. They are the outlines of two
faces, one at each touch, 0.017 mm wide, which the seam cuts off between itself and the ellipses. The Delaunay
mesher refused the patch, as the point where its two contours touch differs by 1e-11 between them; given one point it makes
the faces, and its mesh does cross the other cylinder's, in 44 places. The ear clipper, asked next, leaves the small contour out,
crosses nothing, and so `nearMesh` is never asked. It would not help: over the whole face the two cylinders are within
8e-7 mm of each other, less than `LengthEps`, and chords clear of that are a hundredth of a millimetre long.

**What was done.** The face is none of the shape's: it is there for where the circle was drawn from. A cylinder turned about its axis is
the same cylinder, and with the seam on the point the pair was always made. So where the Boolean failed and a seam passes beside
such a point, within √(2·r·tolerance) of it, where the two are still within the chord tolerance of each other, a cylinder
whose side is whole is turned to take it there (`retryTurned`, `turnToTouches`). Nothing of the earlier try is needed.
Turned before the first Boolean instead, two tees' differences at 45° with a seam 1.5 mm off, made as drawn, fell among
those the mesher refuses (`failCrossingTouch`).

**Result.** The model is sound from 1 to 0.02 % (237,338 mm³ at 0.1 and 0.05 %, 237,252 at 0.02 %). Of crosses at 90, 60 and 45° at two
tolerances, the seams of one or both off, every one failed with a seam 0.001 to 0.03 mm off, 54 of 72 at 0.1 mm
and 27 of 72 at 0.4; now none (`TestEqualCylindersSeamBesideTouch`). No golden moved.

**Left.** A cylinder with a hole, a flat or another curve on its side or rim is another solid when turned, and a lathed one's
flat ends are quarters whose sides end on its rim: both are refused as before.

## A ridged roller, notched (solvespace-left, 2026-12-25)

Issue 738 of SolveSpace's tracker: a roller of twenty ridges turned about its axis, and v-shaped notches cut along it
to the depth of the valleys. A notch's bottom runs through the circle of every valley, and its walls meet each ridge's two cones
in curves from there, a vertex, to the ridge, an ordinary crossing. With vertices as seeds beside one crossing it had been
right at some tolerances, and at 0.5 and 0.1 % seemed to lose ridges.

**What it is.** No ridge was lost. At 0.1 % a valley's circle had a vertex where five of the eleven notches run through it, and
none at the other six. The straight bottom is split there by its own crossing of the cones. The circle's chords pass inside
the point, by up to the tolerance, and whether one was cut on the way was luck. The curves of the two cones then ended at a
point that the circle between them did not have: 76 edges open at 0.1 %, and at 0.5 % a closed mesh of 768 faces and not 882,
which Check told by the shell's Euler characteristic alone.

**What was done.** `splitWhereEdgesCross` puts the crossings of one operand's straight edges into the curved exact edges
of the other that they lie on, where the line goes through both faces the curve bounds, not along either. And every vertex is a
seed beside a single crossing (`vertexSeeds`' first list as well as `onward`).

**Tried.** Crossings of every edge and not only the straight ones: engaged threads were refused at four of eight turns, their helices split
where another thread's edges graze them. One of those failed solids, cut again, ended the program: a marched curve in it had
lost a face, and `copySplitAgainst` refined a split on it. It leaves such a point where it is now.

**Result.** The model is sound at the eight tolerances from 2 to 0.05 %, 6,792 mm³ at the finest against 6,799 by integral. Of 72 rollers
redrawn with three ridges and five notches, 57 failed, 23 with the seeds alone, and now none, with the volume by integral
(`TestNotchedRollerSweep`). No golden moved.

## Nearer than a chord keeps apart (ssleft-rounds, 2026-12-25)

Faults the comparison with SolveSpace's tracker left, all where two vertices or edges lie nearer than any chord
tolerance tells apart and further than `LengthEps`, where two points are one. No tolerance was widened for any.
The tests are in `pkg/script/api/boolean_rounds_test.go`, shapes redrawn to have the fault, over a few sizes
and tolerances and against the ray cast or the integral.

**A line's end moved to a vertex near by.** Issue 1608 cuts a cylinder of radius 5 by a profile across it whose
ends stand 2e-6 mm inside the round. The line the end plane meets the cylinder in ends 2.2e-5 mm from the
cutter's corner, and `fuseVertices` makes the two one, rightly. The line's chord then leans, and its middle is
1.1e-6 mm off the cylinder, just past `LengthEps`: `classifyEdgeOn` no longer saw it on the cylinder, cast a
ray, and took both its sides as inside. `edgeNormalsWithinSurface` moves the middle of a curved edge's
chord onto the curve before it asks, and does so for a line too now, when it is off it. Eight open edges at every
tolerance; sound from 1 to 0.02 %, 561.35 mm³ at 0.1 % where the ray cast gives 562.70, no ray off.

**An edge between a rim and the rim's chord.** The first model of issue 1281 turns a cylinder of radius 7.5 in a
slot in a bar with a round end of radius 7. The cylinder's rims lie on the slot's sides and cross their rims at
about 5°. Beside the crossing, the middle of a chord of the cylinder's rim lay between the side's rim and
its chord. The side's BSP is of chords and said outside, so the edge was taken as off the slot's side, and
kept or dropped wrongly. `sideByTrimCurve` answers by the curve for a point within a chord's sag, and was asked for
the faces' own trims; `classifyEdgeOn` asks it for the other shell's too now (`trimCurves` carries the shells the
curves are in). Refused from 0.25 to 0.08 %; sound at twelve tolerances from 1 to 0.02 %. At 1 and 0.5 %
the volume rises by 12.95 mm³, to 5557.36 and 5513.50: the old solid was closed, and had lost the crescents of the
round end outside the cylinder. The ray cast gives 5521.22, no ray off.

One existing test moved, for the better: a pin 0.105 to 0.3 of the tolerance over a plate's bore is united as drawn
(`TestPinOverBore`), nearer the drawn volume than when it was moved to fill the bore, no ray off. A ball under its seat's
size is still moved, and is what the group's note is tested with (`TestBallUnderSeatFused`).

**A line that ends where the next face is nearly tangent.** The second model of issue 1281 has a cutter whose flat side
goes over into rounds 1.8e-5 radians off tangent. The plane of the side meets a cylinder in a line as long
as the cylinder, which is split where it crosses into the rounds; at that angle no crossing was found. None of
its points then lay on the side, and `addExactIntersectionPiece` dropped it as a line off the face. The side's own edge
has the vertex: it crosses the cylinder squarely there. `splitAtEdges` puts it into the curve before that question.
Drawn apart from the model the fault is every such cut from 1e-7 to 3e-4 radians off, one way, at every
tolerance.

It does so only where the curve leaves its face for one within 1e-3 of tangent to it (`grazingCross`). The first
trial took every vertex of the faces' edges that lies on a curve, and two boxes with faces in one plane
(`boolean_coplanar_union`) failed, with four solids' goldens changed: a curve along an edge got points the edge hasn't.

A fillet whose foot runs just past a side is cut back by the side's plane, nearly tangent to it at the foot, and had the
same fault. The fillets of 2.0002 to 2.003 round a rod through a plate, made at 2 before (`nearSize`), are made as asked,
3.0e-5 under the integral as those of 2 and 2.1 are (`TestFilletRodJustPastSidesAsAsked`). The group's note about a
size near by is tested on a trough's pocket now, whose fillet of 2 is made at 2.006 (`TestFilletNoteSaysSize`).

**A chord two curves share.** The model's next cut is a prism with two corners on a cylinder of radius 23.5, its side
a chord of the circle with 0.085 mm between. Where the rim has no point between the corners, side and rim
have one chord with the same two ends, and nothing in the polygons tells the two edges apart: each was classified as the
other, and a face with both in its outline had the chord twice. `partTwins` gives the one that bulges its own middle
point, four times at most. `TestChordBesideItsArc` makes the Boolean once, at the tolerance asked for:
`retryFiner` had hidden the fault in simple shapes by making them finer. The part a disc and such a prism share was
2.6 % short at 1 and 0.5 %, and the difference lost the sliver between rim and side at 0.5 % and coarser, as
if it were nothing; it has it at every tolerance now.

With both the model closes at every tolerance from 1 to 0.02 %, 215,271.5 mm³ at 0.1 % where the ray cast gives 215,289.2, no
ray of 1728 off there or at 0.5 %. Check still calls it unsound, and rightly: the sliver touches the rest along the
prism's corners with no thickness, so the shell is no manifold (Euler characteristic -22, its mesh's -20; Check names the two lines, `topo.MeshTouches`). At 1
and 0.5 % two triangles also cross beside that touch.

A disc and a prism turned 0.4 radians, united at exactly 1 %, are told that four faces meet along the shared chord by
`pkg/topo`, and were before; at the other tolerances tried they are sound.

**Two rounds tangent to one plane.** A bar's rounded corner and the round of a cutter flush with the bar's side are both
tangent to the side, and touch where the lines they leave it along cross. Their curve runs from an ordinary crossing
to that point. An edge that lies in the plane only touches the other round, so nothing found the point, and one
seed starts no march. `cornerTouches` finds where an edge of each cross and the faces are tangent, and
`loneMarch` marches from the one seed to it, or, where the curve's other end is a vertex known as a touch, from that. A
march that doesn't reach the point is dropped. Of the sweep's 450 bars 42 were refused and 3 are; by
the ray cast none is off by more than 0.02 mm.

**Any vertex on both faces as the other end.** It makes those three, whose curves end at a corner of the cutter's end face. Alone it
made the roller of issue 738 come out short of faces at some tolerances; with the curves split where edges cross them it is taken
("A ridged roller, notched", above). All 450 are made, and 546 of 550 more; the four are older than this, and made since
("Rounded bars a hair off flush", below).

**With the march along a line of touch.** `cornerTouches` finds points all along the circle where a shoulder's round runs smoothly into a
cone, and `loneMarch` marched along it: one of the 360 shoulders of `TestRoundRunningIntoConeSweep` was refused at
0.02 %. A lone march must cross too (`marchCrosses`), as any other.

## A helix about its own side (ssleft-mesh, 2026-12-25)

A triangle with a side of 2.98 on the axis, wound 24 turns at a pitch of 5 (a hook of issue 738 of
SolveSpace's tracker), swept a helicoid along that side too: a surface of no width, whose trims are
the axis there and back. Its mesh alone had 4267 naked and 11,376 crossing edges and 5053 degenerate
triangles, and `mendCrossings` took most of the regeneration trying to mend it.

`MakeFromHelicalRevolutionOf` left such a side out only for a revolve, which doesn't climb
(`isOnAxisLine`, `dist == 0`). Left out of a helix too, it leaves the surfaces beside it to be
trimmed along the axis. The curve before the side ends on the axis and sweeps it from the side's
start, the one after from its end, so the two bound each other the side's length apart, and what is
over at the ends bounds the caps. `trimAlongAxis` lists these stretches with their directions, cuts
the axis wherever a section starts, and trims each stretch between the two surfaces that run along
it.

Measured over triangles, rectangles and a side in two pieces, pitches 3.2 to 12 and -4, turns 0.2 to
2.3, chords 0.1 and 0.02 mm: 120 of 120 sound, of Pappus's volume and agreeing with the oracle's
rays (`TestOracleHelixAboutItsSide`); before, none of the 30 looked at. Still not sound: a pitch
equal to the side's length, where each turn ends on the axis where the next starts (closed, 22
crossing edges), and a profile with two separate sides on the axis, where four faces meet along a
line.

## What a mesh Boolean leaves open (ssleft-mesh, 2026-12-25)

The same hook goes on as a triangle mesh, through four Booleans: the thread on its rod, two lathes,
and the rod again, which is all inside or on what is there. It had 8 naked edges after the first and
838 after the last. Three causes, the first the helix above, whose fault all four carried on.

**Pieces claimed by a triangle beside them.** `InsertInPlane` keeps or drops a piece that lies in
the plane of the other mesh's triangles by which of them holds its middle
(`STriangle.ContainsPoint`). The tolerance was `LengthEps` over the length of the side, not a
distance: a triangle a thousandth of a millimetre across held all within a thousandth. In the last
union 64 pieces inside the other mesh were kept so. The tolerance is now a distance
(`containsPointProjdWithin`), and none is; of the edges bad after the last Boolean 603 became 210.

**Needles crossed past their point.** Not a fault of the mesh but of its check. `edgeCrossesWithin`
allows an edge `LengthEps` outside each side's line. Where two sides meet at a ten-thousandth of a
radian that goes on for a hundredth of a millimetre past the point, and edges passing there, 0.0004
to 0.007 mm from the triangle, were counted as crossing it. A point past a corner must now be within
`LengthEps` of the triangle too (`pastCorner`).

**Corners a hair further apart than LengthEps: open.** With the three above, the hook has 3 naked
edges after the first Boolean, none after the two lathes and 167 after the last; its volume is right
to 0.0001 mm³ at each, and its regeneration takes 5 s of processor time where it took 94.
`SnapToMesh` splits triangles one at a time at one corner after another. It leaves an edge open
where two corners are just over `LengthEps` apart, one near a side and the other not, and where a
triangle it made is degenerate and so passed over. Every Boolean after cuts such slivers smaller,
which is how a few edges become hundreds.

What closes it (`SMesh.MakeVertexToVertexOf`, `pkg/srf/mesh_weld.go`): weld all corners within 2 `LengthEps`, bend each
side through the corners within `LengthEps` of it, once per side, so that both its triangles bend
alike, and fill the gaps left that are under 10 `LengthEps` wide; if the mesh is open still, make
the Boolean again with each piece placed by its distance to the other mesh and a ray, not by the
last plane of the BSP, and weld that. Done only where `SnapToMesh` leaves the mesh open, it leaves
the hook with no naked and no crossing edge at any group. Of 36 rods with threads, united again with
the rod and slotted (radii 1 and 1.7, pitches 4, 5 and 7.3, upright and leaning, chords 0.2 to 0.05
mm), none is open, where 9 of 10 looked at are without it. An edge that passes a corner under
`LengthEps` away is still counted as crossing in some (`TestMeshBooleansStayClosed`). The goldens of
`group/force_to_mesh/fillet` held 7 naked edges in 127 triangles; it has 124 and none open, the volume the
same to 1e-13.

**Only for closed operands** (weld-open-operand, 2026-12-26). The rover's drive modules hold a mesh that
is open and crosses itself from an early group on, and some 65 groups after it. Each welded it, made
the Boolean again, welded that and searched the mesh for faults six times, and of 133 Booleans of one
module two came out better: 21 s to regenerate, where 0.7.6 took 3.6. The retries are left out now where
an operand is open, and where the Boolean made again gives the same triangles; `SMesh.closed` compares
only the sides that have no mate corner for corner, with each other, and builds no tree
(`TestMeshClosedAsSearched`). The module takes 4.3 s, and the six come out the same triangle for
triangle.

Tried without gain: inserting slivers last in the BSP, wider welds without the bending, and
`Simplify` at 1e-10 or left out.

## A cutter nearly touching two faces (left3-twofaces, 2026-12-25)

The rod of `TestCutterNearlyTangentSweep`, 5 in radius and 10 long, with a bore of 3 across it, cut by
a cylinder of radius 4 whose top lies within 0.02 mm of the bore's top. Its foot then lies as near the
rod's flat end. Of 72 such cuts (12 distances, chord tolerances 0.1, 0.05 and 0.02, 2 turns) 48 had a
mesh that crossed itself, each in 8 edges: every one with the distance up to a tenth of the tolerance.
Only Check Solid said so. (The ROADMAP counted 53.)

**What it was thought to be.** Two pairs of round faces too near each other to be meshed clear, as in
"Where it is given up" under `nearMesh`.

**What it is.** No round face's mesh crosses another's. All 8 edges are the flat end's, and cross the
line in it where the cutter touches it. The cutter had been moved there: `snapTangent` takes a round
within a tenth of the tolerance of a plane to touch it. Here the round comes near the plane from inside
the solid it cuts, so the move takes away the last of the wall, or closes the slit where the cutter
comes out. The solid then touches itself along a line, and the end's mesh has no edge along it. The
bore has no part in it: a blind hole beside a side of a block does the same. Beside a hole right
through, the line runs from side to side of the face, the mesh follows it and crosses nothing, but four
triangles meet along it, and Check Solid finds the topology's Euler characteristic wrong.

**What is done** (`retryClear`, `pkg/srf/boolean_snap_clear.go`). Where the move leaves a Boolean that
failed, or a mesh that crosses itself or uses an edge for more than two triangles (`touchAlongEdge`),
it is made without the move, and if that isn't sound, at half the tolerance and a quarter. A rod sunk a
hair into a plate it is united with comes out as drawn too, as one solid. Two solids that stand a hair
apart are still united touching: made as drawn they would be two closed pieces, with nothing to say
that they don't meet. The mesh is asked for only where something was moved.

**Result.** All 72 are sound, their volumes off the integral by what the chords leave (up to 3.7 mm³
at 0.1 mm, 0.7 at 0.02). So are 216 with radii of 3.999, 4 and 4.002 and distances from 0.0001 to
0.05 mm either way (`TestCutterNearTwoFaces`, 120 of them unsound before), and 252 holes beside a side
of a block (`TestHoleBesideFace`, 203 before). Of 48 models at 4 tolerances none changed.

## A fan over a hole (left3-twofaces, 2026-12-25)

Found on the way: a hole along a rod, a wall about as thick as the tolerance between its side and the
rod's. The ear clipper takes a run of a flat face's rim as a fan about the middle of the run. It asked
that each of the points be an ear and no other lie among them, which a run passes that turns by more
than half a turn about its first point, where that one is the bridge to a hole beside the rim. The
middle is then outside of what the run bounds, and the triangles lie over the hole. `fansFrom` asks
that each triangle of the fan turn as an ear does. It was so in 10 of 1350 rods, and in 7 of 1728 discs
with a hole beside the rim (`TestFanBesideHole`).

## Round faces near along a line (left3-twofaces, 2026-12-25)

What the cutter near two faces was thought to be does exist: a hole along a rod of 5, a wall of 0.0001
to 0.05 mm between its side and the rod's. Of 1350 (five radii, five angles, through and blind, chord
tolerances 0.1, 0.05 and 0.02) 128 had a mesh that crossed itself: 10 by the fan above, and 118 where
`nearMesh.refine` gave up.

**Why it gave up.** It meshes both faces all over for the least gap: thousands of triangles, 0.8 s on
average before it stops, and the mesh crosses still. But the two are so near only along a line. The gap
grows with the square of the distance from it, and a chord's sag with the square of its length, so
chords that keep within a share of the gap get longer in proportion to the distance.

**What is done** (`nearMesh.grade`, `pkg/srf/triangulate_near_graded.go`), where refining fails. The
mesher asks for the tolerance at a point (`SSurface.near`): 0.4 of the gap to the other face there. The
curves get their points by it too. The faces that are near are looked for among those beside the ones
that cross, since most crossings are of a flat end's outline with a side. The two meshes share no
points: that idea, the ROADMAP's, is needed only for faces that touch.

| | all over (`refine`) | by the gap (`grade`) |
|---|---|---|
| hole along a rod, wall 0.0001, tolerance 0.05 | 8460 triangles, 0.27 s | 930, 0.03 s |
| hole in a tube's wall, the same | 9276, 0.29 s | 1168, 0.06 s |
| ball's hollow in a ball, the same | 137,248, 5.8 s | 1872, 0.08 s |
| pin 0.003 over its bore, tolerance 0.1 | 3780, 0.25 s | 29,882, 1.5 s |

The last row is one reason why it is asked second: faces near all over are better meshed alike all
over. The other is that every mesh made clear before stays what it was. It would be five times lighter
asked first, for faces near along a line. It gives up past a number of looks at the gap
(`gradedLooks`), and where points of one face are found on both sides of the other, which then cut
through each other.

**Result.** 1 of the 1350 is left, a hole of 4.6 whose seam lies on the rod's, at the thinnest wall:
`fuseVertices` makes the rims' vertices there one, and the cut comes out with the wrong volume, by all
of the hole, which only Check Solid says. `TestHoleBesideRodSide` takes 720 of the others, volumes
against the closed form. No golden moved.

**Left.** At 0.00002 mm and under a flat end isn't meshed: its outlines are nearer than the plane's
parameters tell points apart. Faces that touch exactly cross as before. So do round faces that cut
through each other by about 0.001 mm or less, where the loop they meet in was not found, and a pin that
comes out of its rod's side by as little, whose rim crosses the rod's at a very small angle.

## Near misses (left3-nearmiss, 2026-12-25)

Solids that pass each other's faces by 0.00001 to 0.1 mm and were refused: a bevel's circle a hair wider than a
head's flats, a disc a hair wider than a block, a cylinder that breaks out of a slotted bar's side. Five
causes, each found on its own; the tables count models over tolerances from 2 to 0.05 %.

| | cases | failed before | fail now |
|---|---|---|---|
| Bevelled heads, circle 1.000003 to 1.1545 of half the flats | 450 | 65 | 4 |
| Discs 1.000003 to 1.01 of a block's half width | 756 | 116 | 0 |
| Slotted bars, radius 7.5001 to 7.7, none flush with the bar | 1075 | 124 | 8 |
| Bored rod and cylinder, top within 0.02 mm of the bore's | 864 | 81 | 53 |

None that was made is refused or unsound now, and none that was refused is unsound.

**Sides by the tangent planes** (`tangentSides`). The sides of the line two faces meet in are told by a chord a
tolerance long across it on each. Where the faces cross at less than the tolerance over their diameter, or cross
again nearer than the tolerance, both chords end on one side of the other face, and the line was dropped. Where the
chords don't tell the two sides apart and the faces do cross there (`crossesNear`: one stands past the other
by at least twice LengthEps between the two crossings), the directions are laid in the one face's tangent plane
and compared with the other's. This was tried on 2026-12-08 and taken out, because lenses thinner than the
tolerance got meshes that cross. It holds now because the Boolean remembers that it did so (`SShell.grazes`), and
`retryOpen` looks at the mesh of such a one: it is made again at half the tolerance and a quarter, and refused if
the mesh crosses still. Of the 864 bored rods 30 were refused and 2 are, a cylinder of 3.1 whose top is 0.0001 mm
over the bore's at 0.1 mm; the 51 unsound ones are those of a radius of 4, which nearly touches two faces.

**A crossing past the chord** (`crossingsPastChord`). A cylinder of 7.52 in a bar 15 high stands out of the
bar's flat sides by 0.02 mm, and goes back in through the round beside the flat, a tenth of a millimetre past where
flat and round meet. Its rim's chord there lies below the rim by its sag: it crossed the flat's plane, and the
round's cylinder only off the round's face. The rim was split on the flat and not on the round, where the marched
curve of cylinder and round ends, and the outline stayed open. For each chord of an exact curve whose ends lie on
different sides of a face near it, the crossing is now found on the curve itself, and taken if it lies on the
trimmed face. The face is asked strictly: a crossing within the tolerance of its edge, but past it, split the
rim off the patch. The faces beside such a crossing are nearer than their chords sag, so the mesh is looked at here too
(`grazes`). SolveSpace's model of issue 738 changes its volume at 0.5 % by it, from 6744.05 to 6744.08 (6791.51 at
0.05 %): a point more on its curves.

Left, all as before: with the cylinder's centre 0.1 mm inside the round's, a radius of 7.501 to 7.507 is refused at
2 %, and 0.42 mm inside, one of 7.65 at 2 and 1 %. 0.6 mm inside, the cylinder stands out of the bar's *end* too,
by 0.02 to 0.05 mm at radii of 7.62 to 7.65: its mesh crosses at 2 %, that of 7.62 at 1 % and that of 7.61 at 0.5 %,
and only Check Solid says it. A radius of 7.5, flush with the flats, leaves walls of
no thickness and is rightly not sound.

**One hit of two on a flat cone** (`coneHits`). The ray cast cuts a patch into pieces and takes one that is flat
within a fifth of the tolerance for one hit at most. A bevel 0.02 mm deep is such a piece whole, and gave the head's top
edge one of the two points it crosses the cone at. For a cone both roots of the line are now worked out and those
the pieces missed are added. A line that comes no further into the cone than LengthEps touches it and gets none.

**A line that touches a cone** (`exactTouch`). A bevel's circle wider than the flats by less than LengthEps touches
them, and was split there as one exactly as wide is. The head's top edge, a line, touches the cone at the same point
and was not split: only curves were asked, since a line touches no plane. A line is now asked against a cone.

**A seed behind the start** (`seedBehind`). A cone 0.00005 mm out of a flat at the flat's top edge crosses that edge
twice, 0.045 mm apart. From each a curve runs down the flat, away from the other. A march's step ends at a seed within
twice the tolerance of it, whichever way that lies: the first march ended at the other crossing, with no curve made, and
used it up. A seed behind the start is now passed over, if the curve between the two is off one of the patches. That
last was learnt from SolveSpace's model of issue 738, sound before: without it every tolerance refused it. There a
curve shorter than the tolerance has its end behind a march that set out the wrong way, on both patches all
along, and ending there is right.

**Two edges taken for one** (`ownEdge`, `offLine`, `pkg/topo`). Two trims between the same two vertices are one edge
where they lie within a hundredth of its length of each other. A disc 0.0005 mm wider than a block, turned so that no
seam lies in the lens and united inside its height, has a lens whose circle and whose line across the side are two edges
within that: Check counted one edge with four faces in a solid that was right. They are two where each curve trims two
faces there and the exact curves part by more than LengthEps. And a vertex within 10 LengthEps of a line cut it, the
seam at the top of a lens 0.000005 mm deep among them; a straight edge now asks for LengthEps, of the line and of the
trim's own points both: fused vertices bend a line's trims off it, by 0.00003 mm beside a strip of a round 0.02 mm
wide, and asked of the line alone such a vertex was passed over (`TestCutterBesideRoundsEnd`). Only a straight one:
asked of all exact curves, two helices that touch along their turns lost vertices that were their own
(`TestOracleMirroredLoopsUnited`).

**Lenses of about LengthEps: left as they are.** A disc or a bevel's circle past the face by 0.000001 to 0.0000075 mm
(1.0000002 to 1.0000015 of 5 mm), or short of it by 0.000001 mm, is refused at many tolerances or all: 135 of 1404
discs and 60 of 234 heads, where 305 and 136 were. 22 of the discs have an open or crossing mesh, as before. (62 more
are differences of discs within LengthEps of the block's width, which leave walls of no thickness.) Closer than LengthEps the
two are taken to touch, which is right to a millionth of a millimetre. Just past it no test of a point against a face, which allows LengthEps, tells the lens's sides apart. Taking such a lens for a
touch would be right in volume too, but every curve and trim of the two solids would have to agree on it, which one
test at one point can't see to: with `crossesNear` asking for one LengthEps, not two, one of a lens's two lines was
told by the tangent planes and the other not, and discs of 1.0000002 that had been made were refused.

## Rounded bars a hair off flush (left3-bars, 2026-12-25)

The random sweep of rounded bars, cut, joined or intersected by a rounded cutter whose side is flush with the bar's
or nearly, had four bad seeds in 1000: two refused at every tolerance, one with a loop that does not close, and one wrong at 0.1 and
0.05 % with nothing but the ray cast to tell. A second sweep draws the same bars with the side 0.0001 to 0.01 mm off.
Volumes are checked against an integral of the two outlines over the bar's width.

**A march that starts where the faces are tangent.** The silent one. The cutter's side stands 0.001 mm inside
the bar's and `snapToPlanes` moves it there, so the two rounds are tangent to one plane and touch at a point, as in "Two rounds
tangent to one plane". Here the curve's other end is a crossing found as usual, and the touch is a seed too, the
first. At a touch the normals have no cross product but rounding's, and the march went the way that gave. The step it
tried has no closest point on both faces: it came back as NaN. `marchStep` compared the error with `>`, so NaN was a good step to lengthen;
`Vector.OnLineSegment` compared the distance with `>` too, so the far seed "lay on" the segment from the touch to NaN, and the march ended
there. One chord stood for the whole curve, 0.36 mm off it. Both faces had that chord, so trims, topology and mesh all closed.
At 0.5 % the volume was short as well, 5265.51 mm³ where it is 5269.16 now, and no ray was off by more than chords may be.

Three changes. The march starts from a seed where the faces are not tangent, if there is one (`intersectByMarching`), and
comes to the touch from the other end. A step to NaN is shortened. A segment to NaN, or of no length, has no point on it.
The first alone makes the bar right at all four tolerances. The second alone leaves it unsound at 0.1 %, the third alone refused at 1
and 0.5 %; they are kept for a march with no other seed to start from, and for what else may meet a NaN.
Besides, `marchStrays` measures each chord of a finished march at its middle against the two faces, and fails the Boolean
where one is off by more than three chord tolerances. That is the net for the same fault from another cause: put into the code as
it was, it catches the chord at 0.1 and 0.05 %, and the Boolean made again finer is right. With the changes, 250 bars and the
short tests of `srf` and `topo` never meet it. A chord within three tolerances, as this one is at 0.5 %, it lets by.

**Off a plane's patch** (`offPatch`). The net refused a cut that was made before, one of the 128 of `TestCutsToOneDepthSweep`
(a barrel, walls at 20 and -5, at 0.5 %), and rightly. From the foot of the second wall the march went down, in the wall's plane but below the
wall, over the end of the barrel's side and along that surface's extension, where after 230 steps it broke up. `marchOnBothPatches` is
there to drop such a march, and `offPatch` told it that all of it was on the wall: the nearest point of a curved patch stops at the
patch's edge, a plane's does not. The curve lay outside both solids and was trimmed away, until the net saw it. `offPatch` stops at
the edge of a plane's patch too now, the curve is not made, and at 0.2 % too the Boolean needs no finer try (`TestCutPastFootOfWall`,
`TestOffPatchPastPlanesEdge`). No march of the full sweeps in `pkg/script/api` meets the net now.

**Three vertices in a row.** The loop that does not close. `fuseVertices` left a vertex alone where a fixed one was within `LengthEps`. Of
three vertices, each within that of the middle one and the outer two not of each other, the mesh made one point and the
topology two. They are made equal now unless they are within a tenth of it (`fuseSame`).

**A strip of a round on the cutter's end.** The two refused. The cutter is as long as the bar, so its end lies in the
plane of the bar's, and its side stands 0.001 mm past the line where that plane runs into the bar's rounded corner. The strip of the round between
the two is 0.001 mm wide and at most 1e-7 mm off the cutter's end. An edge's sides are told by the angle the faces meet at: at
the cutter's side the round comes out through the end, at its own side it falls away behind it. The strip was kept at one edge and dropped at
the other. When a Boolean has failed, it is made again with a region of a face that reaches from its edge to the next one within `LengthEps` of
one face of the other shell taken as lying on that face (`retryStrips`, `stripClass`). Only then: nothing that was made is made another way.

A strip further off than `LengthEps` is a strip, and the angles are right about it; what fails there is something else. A round's
strip w wide on a radius r is w²/2r off. Refused still are those from about 1e-6 to 4e-6 mm off, 0.002 to 0.004 mm wide on a round of 2.
Taking `splitEndTol` for `LengthEps` in `stripClass` changed none of them, and was not kept. In the one looked at (a round of 4, 0.003 mm wide),
the line the cutter's side meets the round in runs 1.1e-6 mm inside the cutter's end, and has a vertex on the end itself where the
cutter's edge crosses it: its points are on the end at one place and off it at the others.

**Found by the second sweep.** *A touch past a segment's end.* Where the two rounds are equal, the point where they touch lies up to a
chord tolerance beyond the end of the curve, and it was put into the curve all the same, which ran back on itself: refused.
A touch must lie between the segment's ends (`passesBeside`). *Points beside a plane that is moved.* `snapToPlanes` moved every point within
twice a tenth of the chord tolerance of the plane, with the reason that turned points are a little off. At 1 % that took a point of the
round's own arc, 0.09 mm off, down onto the plane with the side, and the faces there folded over. Only points on the plane that moves,
within `splitEndTol`, go with it now.

The counts, each seed at one chord tolerance:

| Seeds | | made | refused | unsound | wrong |
|---|---|---|---|---|---|
| 1 to 1000 | before | 996 | 2 | 1 | 1 |
| | now | 1000 | 0 | 0 | 0 |
| 1001 to 2000, not looked at before | before | 996 | 3 | 0 | 1 |
| | now | 1000 | 0 | 0 | 0 |
| 1 to 1000, 0.0001 to 0.01 mm off flush | before | 985 | 10 | 3 | 2 |
| | now | 999 | 1 | 0 | 0 |

The one refused is a strip of the cutter's round 1.1e-6 mm off the bar's bottom, as above.

The tests are `TestRoundsMeetBesideFlushSide`, `TestEqualRoundsBesideFlushSide` and `TestCutterBesideRoundsEnd` in
`pkg/script/api/boolean_rounds_test.go`, `TestMarchToTouch`, `TestFuseVerticesChained` and `TestSnapToPlanesKeepsRound` in `pkg/srf`.
