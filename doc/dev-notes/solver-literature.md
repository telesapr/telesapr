# The constraint-solver literature against TeleSAPR's solver (read 2026-11-08)

Refreshed 2026-12-25: an edit that fails or turns over is followed again in steps cut to what solves
("Edits that failed with following", after item 2), a linked part held by one constraint solves
("A free part and one constraint", after that), and an angle made where its gradient is zero is no
longer taken for redundant ("Where a gradient is zero", after that); the same day, lines near such a
place are turned to what is asked of them before the solve ("Lines turned before the solve", there),
and a line made horizontal or vertical from near the other axis ("Lines turned to an axis", after that).
Refreshed 2026-11-17: a Newton solve that starts satisfied takes no step ("The solver as it
stands"). Refreshed 2026-11-09: the work this note suggested is finished. Items 1 and 2 are built, as the
two paragraphs below describe, and item 3 will not be done ("The work, and what came of it", at
the end). The sections between keep the reading as it was on 2026-11-08, each closed by what came
of it.

Item 1 is built. `System.DependentConstraints` (`pkg/solver/dependent.go`) writes the group's equations whole,
without substituting `a = b` or setting aside the equations solved alone, at the configuration
the solve reached (a witness), and reduces the Jacobian's transpose a connected component at a
time; the free columns give the reduced basis of the left null space, made sparser by taking one
vector from another wherever that shortens it. Each vector's support is one group; groups that
share an equation stay apart, so Zou and Feng's example gives {E4, E5} and {E1, E3, E5}. The
groups are on `Group.Solved.Groups`, in the text window (a heading per set when there are
several), in `Group.Redundancies` and the description. `FindWhichToRemoveToFixJacobian` stays as
the fallback when the reduction finds no dependency the rank test did, with its timeout.
`TryConstrain` decides on the rank before the solve, but a parallel between two lines at an
angle is kept (`TestTryConstrainParallelAtAnAngle`): the new constraint's gradient there is
generic. An angle between two directions along one line has none there, and is judged a little off that
place ("Where a gradient is zero").

Item 2 is built too (`pkg/sketch/continuation.go`,
`flip.go`). A dimension the user edits (`Sketch.SetConstraintText`, `EditConstraintValue`) or a
point the user drags (`Sketch.MovePointTo`; a point being drawn is placed, `PlacePointTo`, and
not followed) is remembered until its group's next solve. Where the block has an orientation to
keep and the change is more than a quarter of the dimension's value, or of the block's size for
a drag, the solve steps there: a dimension in proportion (a step multiplies it by at most 1.25),
a point along a line, at most 32 steps (`pullSteps`), each solved with the block's own solve but
for finding free params; during a drag the factorisation `drag_step.go` keeps serves the steps
as it serves the frames. After each step, and after the last solve, the order type is compared with the last: the
sine of each corner between two held lengths (pt-pt distance, equal length, ratio, difference,
angle, perpendicular; points joined by coincidence taken as one; corners within 3° of straight
keep their last side) and each arc's sweep (a jump of more than half a turn is a wrap). A corner
turned over is reflected across the line of its two neighbours, fewest edges first, never a
moved or locked point; a wrapped arc's end, or start, is turned about the centre to its last
sweep; then the step is solved again and kept if nothing is turned over. Otherwise the first
solution is kept and `Group.SolveNote` names what turned ("(note)" in the list of groups,
`Group.Note` in a script). Regeneration follows nothing (`TestRegenerateNeverFollows` over every
fixture), and no golden moved. A drag reads the order shape at every frame, so the shape last built is kept while what it is built from is the same to the bit (`flip_shape_cache.go`): with it, and `Sketch.Param` no longer building its index again for an empty param slot, a drag of 150 dimensioned segments solves in 1.89 ms a frame against 1.77 ms before following (2.05 ms without the two), and the undimensioned drags as before (`BenchmarkDragDimensioned150`). Counts over the grids of `TestFollowCounts` (`make test-sweeps`),
one step against followed: the fan-triangulated 12-gon, every dimension at 0.5 to 2.5×, 0 of
315 turned over either way (169 and 168 edits past what the triangles allow did not solve),
since undamped Newton from the current sketch does not mirror these triangles as SolidCraft's
Levenberg–Marquardt did; the two-link arm dragged in one move, 109 of 288 elbows flipped, then
0; the arc end dragged past its start, 30 of 30 wrapped, then 15 (each with the start locked,
and noted), the other 15 taking their free start along.

**Edits that failed with following** (2026-12-25, `pkg/sketch/continuation_finer.go`). The steps above
are cut by the dimension's change, a quarter of it at most, which is no measure of the sketch's. A
right triangle on a base of 100 is h = 100·tan α high, and near upright its angle's equation is
about 100/h = cos α: from more than twice the height it is to find, Newton's step h·(2 − h·cos α/100)
goes past zero. From 80° to 70° the height halves, more than halves in fact (567 to 275), in a change
that `followFraction` takes in one step. Of 56 edits of that angle, from 45, 60, 70, 75, 80, 85 and
88° to 70, 60, 50, 40, 30, 20, 10 and 5°, 19 did not solve and 7 came out turned half round: the triangle had turned over, and the
reflection that puts a corner back (`reflectTurned`) moved the corner across its opposite side. After
a failure the next edit was followed from the value that had failed, where the sketch was not.

So an edit that did not solve, or that turned anything over, reflected back or not, is followed once
more, from where the sketch stood before it: a step that solves and turns nothing over lets the next
be twice as long, and one that doesn't is halved, to 1/4096 of the edit, in at most 64 solves. Every
dimension the sketch does not hold is stepped, from what it measures, so that an edit after a failed one
starts right. All 56 edits solve the right way up, in 3 to 15 solves more, and the 56 the other way,
which did already. With the angle taken to a line apart from the triangle, which makes no corner for
the order type, 44 of 112 failed or came out below the base, unnoted; the side of each angle and
perpendicular is compared too now, and all are right. An edit that nothing satisfies (the fan's 168)
costs 13 to 33 solves more and is left as it was. Ordinary edits take the path they took, to the bit;
no golden moved, and the counts below are the same. A drag is not followed so (see "Drags thrown far
off"). A dimension that a parameter gives is
still solved in one step, and followed in these where that fails or turns over. No line search was
needed; it would have changed the solves that work.

**Drags thrown far off** (2026-12-31, `pkg/sketch/continuation_near.go`, `pkg/solver/damped.go`). An arc
of radius 25 across a line of 50 has its centre on that line at every solution, and there the arc's,
the radius's and the length's equations lose a freedom. A drag of its end by a few millimetres left
two of them nearly the same, Newton's step was of any length, and the figure landed mirrored, turned
half round or unsolved. The order type sees no half turn, since that turns no corner. So a step of a
drag that fails, turns something over, or moves a param more than three times as far as the point
(`farRatio`) is solved again with Levenberg-Marquardt steps (`System.Damped`), each kept only if it
leaves less of the equations. That solution is taken where Newton's failed or turned over, or is
twice as far away. Where neither will do the step is taken in quarters, since `blockSize` counts the
origin and cuts a small figure's steps too long. Where nothing solves, the sketch stays at the
solution before. Every other solve is Newton's as it was, to the bit, and no golden moved. Of the 192
drags of `TestDragHalfRoundFollows` none goes wrong. The figure has to stand askew for the test to say
anything: square to the axes the freedom is lost to the bit, the rank test drops an equation, and 2 of
the 192 failed before. The line search measured earlier and left out was for edits; this one never
runs outside a drag.

**A free part and one constraint** (2026-12-25, `seenEndOn` in `pkg/sketch/constraint_build.go`,
`pkg/sketch/link_solve.go`). Two causes made one constraint on a linked part, with its six
freedoms, fail; neither is the quaternion's normalisation.

- *Redundant.* A constraint made with a workplane active holds what the plane sees. Of an edge along
  its normal it sees a point: the parallel's equation, a cross product with a projection of zero, is
  0 = 0 wherever the part is, so its rank is 0, and the group was called redundant with 6 freedoms
  left. The rank test was right. The same parallel in 3D takes two freedoms. So a parallel or a
  perpendicular (whose cosine divided by zero) is made in 3D where either direction lies along the
  normal. One already in a file is left as it is, and the message says why it holds nothing.
- *At odds.* Newton's least step weighs a quaternion's component, a number near 1, like a millimetre,
  so it brings a part to a mate mostly by turning it, and diverges with the distance: of 15 places a
  part was put in, a distance of 7 mm to its corner failed in 6 from 10 mm and in 14 from 50 mm on, a
  point on a point in 12 from 500 mm and 14 from 2 m, a point in a plane in 4 to 6 from 50 mm. A
  parallel failed from square, and a perpendicular from parallel, where the gradient is zero. Now a
  group with links that did not solve is solved once more, with a turn weighed a thousandth
  (`System.Scale`) and from where each direction held in 3D is turned to its angle: all 315 solve, from
  10 mm to 10 m, and the parallels from all 54 turns tried. Of 180 mates (hinge, flush, ball, slot,
  cylindrical) from 36 places each, none fails;
  Hinge failed in 3, Slot and Ball in 9 each before, and Cylindrical was refused.

The weight is not used in the first solve: it would move the last bits of every assembly. The second
costs a group that nothing satisfies two solves more, and is not made during a drag.

**Where a gradient is zero** (2026-12-25, `pkg/sketch/standstill.go`, `link_solve.go`). An angle's
equation is of its cosine, which between two directions along one line is at its greatest or least.
There the gradient is zero, the rank test counts nothing for the equation, and Newton takes no step.
It is the place that is singular, not the constraint. These faults came of it, or were found beside it:

- *Directions in a workplane.* `turnToAngles` passed over a parallel, a perpendicular or an angle in a
  workplane. A parallel from square or within a degree of it failed, and so did a perpendicular from
  parallel: 8 of 16 starting places in each of XY, YZ and ZX. Now the part is turned about the plane's
  normal by the angle the plane sees, and all solve.
- *Faces in a workplane*, which has nothing to do with gradients. A parallel of two faces in a workplane
  read their normals in the drawing's axes, whatever the plane (`VectorGetExprsInWorkplane`): right in
  XY only. Of 32 starting places in YZ and ZX, 28 ended solved with the faces not parallel, some of them
  square; now none. A drawing that holds such a parallel is brought to it when its group is next solved.
- *Mate Hinge with its second constraint gone.* The point on the line was not redundant: the group did
  not solve with it. With one end pinned to the line and the other square to it, no turn brings the end
  nearer to first order, and from a few degrees off square the first step goes far past. `turnToAngles`
  now turns such a part about its pin onto the line (`turnOntoLine`) before the second solve. Of 288
  hinges (three axes, every 15°, two places, either edge first) 8 were left with one constraint, now
  none. A mate's constraint that the group doesn't solve with was deleted with nothing said, whatever
  the reason; now only one that holds already is, and else the mate is refused.
- *An angle made a reference.* `SettleConstraint` asks the rank where the sketch stands. For an angle
  whose directions lie along one line (sine under 1e-7) it now asks a little off (`canOpen`): the
  directions are opened by 0.05 rad along the gradient of the turn between them, the other constraints
  are solved again from there without the angle, and what is left of the turn is read. None is left
  (sine under 2e-5; the solver's tolerance leaves 3e-6 or so) only where the others fix the angle, since
  what is left goes with the square of the part of that gradient they leave free. The solve matters: the
  sides of a parallelogram held by equal lengths are parallel on the parallelogram only, and a rank taken
  just off it, without solving, says that they aren't. In 3D both ways across the line are tried. The
  params and constraints are put back to the bit. A lock holds its point wherever it is when a solve
  starts, so for these solves it is told the place (`lockPlaces`); without that, lines locked at both
  ends seemed free to turn.
- *The solve after it.* The first solve of the group starts from the opened place and turns the angle
  from there to its value (below); one that fails goes back. Of 250 angles, between lines and between
  parts, from 0 and 180° to 1, 30, 90, 150 and 179°, all hold and solve. Before, 4 did: 110 were made references, and 136, where rounding leaves a little gradient, were
  kept and did not solve.
- *An angle at 0 or 180° itself.* Where the value is what the angle measures it holds nothing to first
  order, and the group with it would be redundant, so it is a reference as before. The window makes
  every angle so and then asks for its value: given one, it holds (`AwaitsValue`), for as long as the
  drawing stays open and nothing is undone. An angle the user made a reference stays one.

**Lines turned before the solve** (2026-12-25, `pkg/sketch/turn_lines.go`). Near such a place the
gradient is not zero but small, and Newton's step is what is left of the equation over it: from lines θ
apart to square it is cot θ radians, 57 from 1°. The step is taken along the tangent, so that a free line
ends up as many times longer; a line of a given length has no solution there. Measured with a
line of 20 and one of 14, from 0, 1e-6, 1e-4, 0.001, 0.01, 0.1 and 1° off the line (or off 180°, or
off square for a parallel):

| Asked for | Before | Now |
|---|---|---|
| perpendicular, free lines or a shared corner | unsolved to 0.01°, or 0.1° where one starts on the other; 7.9 million times as long from 0.1°, 750 from 1° | square, lengths kept |
| the same, both lengths given | unsolved to 7° but at 1e-6° | square |
| the same, one line locked | 570 000 times as long from 1e-4°, 57 from 1° | square, lengths kept |
| angle of 5, 60, 90, 120, 175 | as the perpendicular; from the line itself solved, up to 980 times as long | met, lengths kept |
| minimum 30 or 90, maximum 150 or 90 from 180° | unsolved from the line, else as the angle; between linked parts unsolved to 2° | met, lengths kept |
| equal to a held angle of 40 | unsolved to 0.001° or 0.01°, then as the angle | met, lengths kept |
| parallel from square | in a workplane a line shrunk to nothing, and called solved; unsolved to 2° with lengths given | parallel, lengths kept |

"Lengths kept" is to 0.03%, and from 1° to a value near it (5°), where Newton needs no help, to 3%. A
constraint on the angle between two directions that was just made, or given another value or bound, is
noted (`noteTurn`). The group's next solve works out how many times what is left to turn the first step
would turn (`turning.past`). Over 10 times, which for square is up to 3.8° from the line, the directions
are turned first: opened by 0.05 rad where they are nearly on the line, toward the side they are on
already, then turned in steps of at most 0.25 rad, each a solve of the group with an angle standing for
the constraint. Meanwhile equations of no constraint hold the two lines' lengths; where the others don't
allow that, the turn is made again without them. The solve itself then starts where it is met. From
2 to 10 times it is left to Newton, as before, and turned only if that fails: so an ordinary solve is the
same to the last bit, and costs the same. Two directions within 15° of one line are turned first too, but for a
parallel, where the step goes over 1.1 times (`goesFirst`; the user's decision, later the same day): left to
Newton, free lines came out 13 times as long from 5° to square, 4.6 from 10°, 3 from 15°, 5 from 3° to
45°, and up to 46 times where one starts on the other. Under 1.1 times is a small change of an angle's value, as
from 14° to 16°, and an angle that closes. Of 7800 angles made, from 0.5 to 15° to 1 to 176°, all solve, the lengths
within 0.3% where the angle opens and 2% where it closes. At 1.5 times 15° to 30° left a line 8% longer. Nothing of the tests' goldens moved. A sketch in which the constraint conflicts costs a few solves
more. A perpendicular at odds in a chain of 300 lines of given lengths takes 0.6 s, as before.

- A linked part off the line is still turned by `turnToAngles`, after the solve that fails, and now to a
  bound it has crossed too.
- An equal angle whose other two lines are free is still met by those closing onto the line, the least
  motion there is. Whether they are free is asked by a solve with them turned by 0.02 rad.
- What the others keep the lines from stays unsolved, with the lines where they were.
- Tangents have the same zero but solve: the line or the arc gets shorter by up to half and turns.
  They are left alone.

Left as they are (ROADMAP, "Constraint leftovers"): lines further off than 15°, and a parallel from 4° off square,
which solve with other lengths.

**Lines turned to an axis** (2026-12-25, `pkg/sketch/turn_axis.go`). Horizontal is a.v − b.v = 0, linear:
no gradient is zero, and the least change moves both ends straight to the height midway. A line θ off
upright keeps sin θ of its length: 20 long, 0 from 0°, 0.35 from 1°, 5.2 from 15°, 10 from 30°, all solved. A
rectangle on its end, its sides made level and upright, went to a point. So a line within 15° of the
wrong axis is turned first, by the same steps, with an equation of no constraint holding it at each
step's angle to the workplane's u axis; that equation is linear too, so nothing has to be opened.

- It goes the way it leans. Right on the wrong axis (1e-12 of its length) it turns counter-clockwise,
  whichever end is its first. Turning to a given end of the axis instead would send two opposite sides
  of a rectangle opposite ways round.
- A line that closes an outline takes the outline round, whole, about its middle, if the figure is
  free (`figureOf`) and the solve then moves nothing. Turned alone, the sides of a 10 by 6 rectangle one
  after the other left it 5 by 1.
- Otherwise the lines noted for one solve turn together, the rest of the sketch following, or each alone
  where they can't together.
- From 15° on nothing is different: 8640 sketches (free, joined, locked, dimensioned, in a chain; four
  planes; every 0.7° to 90°) save the same to the byte. At 15° a line jumps from its whole length to a
  quarter of it. A lower limit leaves more lines shrunk to little, a higher one turns those that lean
  clearly to their own axis.
- Two points no line joins are left to the solve, though they meet the same way: they have no length to
  keep, and lining points up is to move them straight. Two points that are the ends of a line are taken
  as the line.
- Horizontal and Vertical on one line still leave it no length: nothing else meets both.

A check of what the research on geometric constraint solving offers this program: what the
field has settled, what it calls open, and which of it maps onto a weakness of `pkg/solver` or
`pkg/sketch` as they stand. The last section is the work this suggests, in the order that pays.

## How the search was made

Google Scholar sits behind a bot check and Semantic Scholar's open API rate-limits an anonymous
sweep, so the survey went to the primary sources directly: arXiv (the 2022 review and the papers
it cites), ACM and Elsevier abstracts, Hoffmann's Purdue pages, the CAD'24 proceedings, and two
engineering threads from 2026 that report measurements of a shipping sketch solver: the FreeCAD
Project Association grant proposal on planegcs's redundancy diagnosis and SolidCraft's issue on
constructive solving. The reading list is at the end.

What the field published in 2023 to 2026 is learning-based constraint *generation* for sketches
and reviews. Nothing in that span changes the numerical core; the results that matter here are
from 1991 to 2019, plus the two engineering threads.

## The solver as it stands

`pkg/solver` is a port of SolveSpace's `system.cpp`. The pipeline of `System.Solve`
(`system.go`): write the block's equations; substitute away every `a - b = 0` between two
unknowns, keeping a dragged parameter (`SolveBySubstitution`); solve each one-unknown equation
on its own; build the Jacobian symbolically (`WriteJacobian`, memoised, `jacobian_memo.go`);
test the rank with the rank-revealing sparse QR (`qr.go`, Eigen 3.4's SparseQR with COLAMD and
row matching, pivot threshold `20·(m+n)·max‖col‖·eps`); run Newton on each connected component
of the Jacobian's pattern (`components.go`); test the rank again after the solve, and if it is
deficient call the result `SolveRedundantOkay` and name the constraints to blame.

The Newton step (`NewtonSolve`) is the minimum-norm least-squares solution of `J·dx = F`, with
dragged parameters scaled 1/20 so the step moves them more. There is no line search and no
damping, only an abort on NaN or a value past 1e11; 50 iterations; convergence when every
residual is under `LengthEps/100`. During a drag the factorisation is reused while each step
halves the residual (`drag_step.go`). Since 2026-11-17 values that already meet that test take
no step: a step from a solved configuration moved the last bits, so every regeneration solved
the sketch to other values than the last, which the solid cache, keyed by their bits, took for
a change, and the solids made again from them differed (the rotated cut on a tube flipped
between two volumes). A dimension edited by less than `LengthEps/100` moves nothing.

Redundant constraints are found by `FindWhichToRemoveToFixJacobian` (`system.go`): for each
constraint in turn the system is written without it and the rank re-tested; point-coincident
constraints are tried last; the search has a 1 s timeout (`pkg/sketch/generate_all.go`,
`timeoutRedundantConstr`) and names one constraint. Since 2026-11-09 it is only the fallback of
`DependentConstraints`, which names every group at once. `TryConstrain` (`pkg/sketch/constraint.go`)
drops a new constraint when the rank test says it made the group redundant; `SettleConstraint`
turns a redundant dimension into a reference. Degrees of freedom are `unknowns - rank` at the
current position (`TestRank`); which parameters are free comes from `FreeParams`
(`freedom.go`, union-find on `a = b` rows, propagation, then dense RREF); the mechanism pull
uses an orthonormal null space (`nullspace.go`). All of it is first order at the current
configuration.

Mechanisms (F9) are the same Newton on a block of flagged linked groups
(`pkg/sketch/mechanism.go`); the pull (`mechanism_pull.go`) takes up to 32 null-space steps and
re-solves after each. `f9-mechanism-plan.md` ("Degrees of freedom analysis") proposes Kramer's
counting for mechanisms and names its weakness, the hand-written plan-fragment table.

The performance study of 2026-10-20 (`performance.md`) found the sparse QR, not the Jacobian, to
be the solver's cost, and row matching plus early exit from the rank-only factorisation brought a
400-segment chain's Newton-step factorisation from 28.5 ms to 0.33 ms.

## What the literature says, against the code

### Redundancy: name the group, not one constraint

Zou and Feng, *On limitations of the witness configuration method* (arXiv 1904.00526, 2019),
section 3.3, and their review (arXiv 2202.13795, 2022), section 6.4: every published detector
of over-constrained parts is greedy. It finds a maximal independent set of equations from a
seed and then declares each remaining equation dependent on that set. The result depends on the
seed and can miss the smaller group. Their example, five linear equations in three unknowns:

    E1: x + y + z = 0      E4: x + 2y + 3z = 1
    E2: 2x + y + z = 1     E5: 2x + 4y + 6z = 2
    E3: 3x + 2y + z = 1

The greedy methods seeded at E1 report {E1, E2, E3, E4} and {E1, E2, E3, E5}; the minimal group
is {E4, E5}. Hu, Kleiner and Pernot (CAD 90, 2017) combine structural decomposition with
numerical rank analysis for the same problem and separate redundant from conflicting. The
FreeCAD proposal (FPA-grant-proposals #106, closed September 2026) reaches the same conclusion
for planegcs: a rank-deficient system is a *group* of constraints that jointly over-determine a
freedom, so report the QR null-space group rather than one arbitrary "redundant" constraint, and
keep three notions apart: the structural count, the positional Jacobian rank, and feasibility.

Here: `FindWhichToRemoveToFixJacobian` is the greedy one-at-a-time method, implemented as O(n)
refactorisations with a timeout, and it names one constraint. The left null space of `J` (the
null space of `Jᵀ`, or the trailing rows of `Q` from the rank-revealing QR already computed)
gives every dependency group in one factorisation and no timeout. The user-facing text then
names the group: the user sees which constraints over-determine each other and chooses which to
drop, instead of being told one that the search order happened to pick.

Done 2026-11-09 (`pkg/solver/dependent.go`, at the top). Zou and Feng's example gives {E4, E5}
(`TestDependentRowsZouFeng`). On a chain of 400 redundant segments the groups are named in
129 ms, where the one-at-a-time search ran out of its 1 s with nothing named.

### The witness configuration: where the rank is taken matters

Michelucci and Foufou (CAD 38, 2006), Thierry et al. (CAD 43, 2011), Foufou and Michelucci
(Information and Computation 216, 2012): the Jacobian's rank is only generic at a *witness*, a
configuration that already satisfies the degenerate constraints (incidence, parallelism,
perpendicularity, tangency). At an arbitrary configuration a bilinear constraint's rows can look
independent or dependent wrongly. Zou and Feng's 2019 paper shows the method itself is not
complete (the degree-of-rigidity patch depends on how an entity is represented, their Table 1),
but the witness requirement is the point that applies to any Jacobian-rank test.

Here: the rank test *after* the solve is at a witness, since the solve satisfied the constraints.
The test *before* the solve runs at the previous configuration, and a constraint just added
(parallel between two lines not yet parallel, point-on-line with the point off the line) is not
yet satisfied there. `TryConstrain` does decide on that pre-solve rank, so a false "redundant" was
possible. Checked 2026-11-09: two lines at an angle keep a Parallel added between them
(`TestTryConstrainParallelAtAnAngle`), since the new constraint's gradient there is generic.
Nothing was changed; only a constraint whose gradient vanishes where it is not yet satisfied
is misjudged, as an angle between two directions along one line in 3D.

The rank tolerance is already scale-relative, which is what the FreeCAD proposal asks for; no
action there.

### Root selection: the flips

Hoffmann, *Summary of basic 2D constraint solving* (J. PLM 1, 2004): of a subproblem's up to
four roots a solver takes the one with the same *order type* as the sketch (the orientation of
each triple of points), on the hypothesis that the sketch is the intent; the rule is invariant
under decomposition order; it fails when a dimension edit needs a different order type, and no
automatic rule of general use exists (a non-self-intersecting polygon is NP-hard). Bettig and
Hoffmann's survey (JCISE 11, 2011), section 4.3, lists root identification among the open
problems. Fudos and Stamati (CAD'24, pp. 288-294) propose a neural network to recommend the root
of each construction step; a proposal, no results.

SolidCraft issue #203 (closed 2026-10-14) measured a Levenberg–Marquardt sketch solver that
starts from the current geometry: a fan-triangulated 12-gon with dimensions edited by 0.5 to
2.5× mirrored a triangle in 407 of 500 cases; a two-link arm dragged in one step flipped its
elbow in 356 of 1000; an arc end dragged past its start went from a 15° to a 345° sweep. Two
measures took every count to zero: construction of what two constraints determine, and
*continuation*, stepping an edited dimension from its old to its new value and splitting a long
drag into steps, each solved from the previous positions; arc sweeps never wrap. Edits that would
still fold are refused with the constraints named.

Here: Newton takes whichever root it reaches, in sketches and in mechanisms; the Kramer note's
gain 5 asks for the nearest root. The mechanism pull already steps; dimension edits and 2D drags
do not. Continuation and an order-type check are numerical, cheap, and need no constructive
solver. The order-type check compares the sign of the oriented area of each constrained triple
(and each arc's sweep) with the previous solution; on a flip the solve is retried from the seed
reflected across the constraint's line, and if it still flips the result is kept with a
diagnostic on the group, never refused.

Done 2026-11-09 (`pkg/sketch/continuation.go`, `flip.go`, at the top). Over SolidCraft's three
cases: no 12-gon triangle turned over, with or without following; elbows flipped 109 of 288 →
0; arcs wrapped 30 of 30 → 15, each with its start locked and noted on the group.

### Constructive solving

Owen (Solid Modeling 1991, triconnected decomposition), Bouma, Fudos, Hoffmann, Cai, Paige
(CAD 27, 1995), Fudos and Hoffmann (ACM TOG 16, 1997, triangle decomposition with a correctness
proof), Hoffmann, Lomonosov and Sitharam (J. Symbolic Computation 31, 2001, decomposition plans
and the frontier algorithm that finds every solvable subgraph). Graph-constructive solving is
what the commercial 2D solvers do: decompose into clusters solvable in closed form, merge three
clusters sharing elements pairwise, and the equations are univariate quadratics. Fudos, Hoffmann
and Joan-Arinyo's handbook chapter (arXiv 1608.05205) is the current statement. Zou and Feng's
review, section 1: the whole solve's cost is the largest subsystem's.

Here: will not be done. It is a second solver with its own competence limits (variable-radius circles and
tangency need extra patterns, Hoffmann 2004; 3D has no complete pattern set). The reason the
literature gives for decomposition, speed, does not bite: the sparse QR with row matching
already makes a 400-segment chain's step 0.33 ms. Its other gift, order-type-preserving roots,
is what continuation and the order-type check approximate, and no flip survives those unnoted
(`TestFollowCounts`, 2026-11-09). The one case left, an arc's end dragged past its locked start,
wraps because the drag asks for it, which a constructive solver would not change. It would be
taken up only if a sketch that flips is found.

### Damping and line search

planegcs offers DogLeg, Levenberg–Marquardt, BFGS and SQP; the neoscad solver runs
Levenberg–Marquardt with a fixed damping schedule then polishes with Gauss–Newton; the review,
section 3.2, calls optimisation methods less sensitive to the start than Newton.

Here: undamped Newton with a NaN guard. A backtracking line search on ‖F‖, engaged only when the
full step raises it, would help large edits and change nothing where Newton already converges
monotonically. It may still move goldens (the last bits of a solved sketch are what the
fixtures record), so it is measured before it is adopted, and last.

Measured 2026-11-09 and not done. The step was halved, up to ten times, while it raised ‖F‖.
Every fan edit of `TestFollowCounts` that does not solve with following breaks a triangle's
inequality (168 of 315), so no solver can satisfy it. Without following, the line search solved
the one possible edit that one step misses (seed 3, dimension 1, 2.5×), which following solves
already; it turned 111 elbows of 288 against 109, and changed no arc. With following it changed
no count. It moved seven goldens by their last bits (`tangent_modify`, `sketch-on-face`,
`ext_mechanism`, `ext_move_group` and others): near convergence ‖F‖ is round-off, and a step
that "raises" it is noise. Nothing gained, and a regeneration of goldens to pay.

### Degrees of freedom of a mechanism without a hand-written table

Haller, Lee-St.John, Sitharam, Streinu and White, *Body-and-cad geometric constraint systems*
(arXiv 1006.1126; Computational Geometry: Theory and Applications 45, 2012): rigid bodies in 3D
joined by pairwise coincidence, angular and distance constraints, 21 constraint types in all,
with the infinitesimal rigidity theory, a counting condition (*nested sparsity*, necessary but
not sufficient) and a pebble-game algorithm for it. Lee-St.John and Sidman, *Combinatorics and
the rigidity of CAD systems* (arXiv 1210.0451; CAD 45, 2013): a combinatorial characterisation
of generic minimal rigidity for 20 of the 21 types (all but point–point coincidence), stated as
a partition into edge-disjoint spanning trees, with deterministic algorithms that use no
numerics. Lee-St.John, *Kinematic joint recognition in CAD constraint systems* (CCCG 2012):
recognising the revolute and prismatic joints that pairwise constraints between two bodies
imply.

Here: this is the alternative to Kramer's plan-fragment table for the F9 note's gains 1 and 2,
an exact freedom count with a meaning ("turns about this axis") and a consistent redundancy
accepted (the closing hinge of a planar four-bar). The count is generic and combinatorial, so it
is right at full stretch where the Jacobian rank is not; positions still come from Newton and
roots from continuation. Point–point coincidence, the one type left out, is not a mate here.
Not done with the solver: it belongs to mechanisms (F9), and is recorded in `f9-mechanism-plan.md`
and in ROADMAP's F9 row on degrees of freedom analysis, not planned while F9 is experimental.

### What the field calls open, and that this program lives with

No complete combinatorial characterisation of rigidity in 3D exists (the double banana; Fudos
and Stamati's CAD'24 Conjecture 1 is unproved); valid parameter ranges of a dimensioned sketch
are a high-dimensional, disconnected set that only small subproblems map (Bettig and Hoffmann
4.2.4); the witness method has no proof (Zou and Feng). So the numerical rank test at the solved
configuration stays the final word on redundancy, with the combinatorial count, if ever built,
as the first word.

### Not relevant to the solver

Under-constrained sketches and dragging: the minimum-norm step with scaled dragged parameters is
the standard numerical answer (planegcs's "temporary constraints" are the same idea); van der
Meiden's non-rigid cluster rewriting and the handbook chapter add nothing a numerical solver
needs. Variable-radius circles by Laguerre maps, GPU subproblem solving: constructive-solver
concerns. Learning-based work (Vitruvion, ICLR 2022; Autodesk's *Aligning constraint generation
with design intent*, arXiv 2504.13178, 2025, which uses Fusion's solver as the reward; CAD-
Assistant, arXiv 2412.13810) generates constraints for a sketch; it belongs with the MCP side,
which already reports solve status, and asks nothing of `pkg/solver`.

## The work, and what came of it

1. **Dependency groups from the null space.** Built 2026-11-09: `System.DependentConstraints`
   (`pkg/solver/dependent.go`); the groups on `Group.Solved.Groups`, in the text window, in
   `Group.Redundancies` and the description. `FindWhichToRemoveToFixJacobian` stays as the
   fallback, with its timeout, for a dependency the rank test finds and the reduction does not.
   `TryConstrain` was read for the witness point and left as it is.
2. **Continuity on dimension edits and drags.** Built 2026-11-09: `pkg/sketch/continuation.go`
   (a quarter of the value or of the block's size, at most 32 steps), `continuation_finer.go` (an edit that
   failed, in steps cut to what solves), `flip.go` (the order-type
   check and the reflection), `flip_shape_cache.go` (the order shape kept through a drag);
   `TestFollowKeepsOrientation`, `TestFollowCounts`, `TestRegenerateNeverFollows`; no golden
   moved. A flip that no reflection undoes is kept and noted (`Group.SolveNote`), never refused.
3. **Will not be done.**
   - The line search in `NewtonSolve`: measured, no edit solved that following does not, and it
     moves goldens ("Damping and line search").
   - The constructive pre-pass: a second solver, for flips that no longer occur ("Constructive
     solving").
   - Body-and-cad counting and joint recognition: F9's, in `f9-mechanism-plan.md` and ROADMAP's
     F9 rows. The freedom per part was built on 2026-11-09 from the Jacobian's null space instead
     (`f9-mechanism-plan.md`, "Built 2026-11-09").

These are out of `ROADMAP.md` since 2026-11-09. A sketch found to flip unnoted, or an edit that
can be solved and fails with following, is the reason to read this note again.

## Reading list

- Zou, Feng. A review on geometric constraint solving. arXiv 2202.13795 (2022).
  https://arxiv.org/abs/2202.13795
- Zou, Feng. On limitations of the witness configuration method for geometric constraint solving
  in CAD modeling. arXiv 1904.00526 (2019). https://arxiv.org/abs/1904.00526
- Michelucci, Foufou. Geometric constraint solving: the witness configuration method. CAD 38(4),
  2006. Thierry, Schreck, Michelucci, Fünfzig, Génevaux. Extensions of the witness method. CAD 43,
  2011. Foufou, Michelucci. Interrogating witnesses. Information and Computation 216, 2012.
- Hu, Kleiner, Pernot. Over-constraints detection and resolution in geometric equation systems.
  CAD 90, 2017. https://doi.org/10.1016/j.cad.2017.05.007
- Hoffmann. Summary of basic 2D constraint solving. J. Product Lifecycle Management 1, 2004.
  https://www.cs.purdue.edu/cgvlab/www/resources/papers/Hoffmann-IJPLM-2006-Summary_of_Basis_2D_Constaint_Solving.pdf
- Bettig, Hoffmann. Geometric constraint solving in parametric computer-aided design. JCISE 11,
  2011, section 4.3 "Open problems".
  https://www.cs.purdue.edu/cgvlab/www/resources/papers/Bettig-Comp_and_Info_Sci_in_Eng-2011-Geometric_Constraint_Solving_In_Parametric_CAD.pdf
- Owen. Algebraic solution for geometry from dimensional constraints. Solid Modeling 1991.
  Fudos, Hoffmann. A graph-constructive approach to solving systems of geometric constraints.
  ACM TOG 16(2), 1997. Hoffmann, Lomonosov, Sitharam. Decomposition plans for geometric
  constraint systems, parts I and II. J. Symbolic Computation 31, 2001.
- Fudos, Hoffmann, Joan-Arinyo. Tree-decomposable and underconstrained geometric constraint
  problems. Handbook of Geometric Constraint Systems Principles, 2017. https://arxiv.org/abs/1608.05205
- Haller, Lee-St.John, Sitharam, Streinu, White. Body-and-cad geometric constraint systems.
  CGTA 45, 2012. https://arxiv.org/abs/1006.1126
- Lee-St.John, Sidman. Combinatorics and the rigidity of CAD systems. CAD 45, 2013.
  https://arxiv.org/abs/1210.0451
- Lee-St.John. Kinematic joint recognition in CAD constraint systems. CCCG 2012.
  https://2012.cccg.ca/papers/paper61.pdf
- Kramer. Solving Geometric Constraint Systems: A Case Study in Kinematics. MIT Press, 1992
  (in `f9-mechanism-plan.md`).
- Fudos, Stamati. Graph constructive geometric constraint solving: challenges and machine
  learning. CAD'24, 288-294. https://www.cad-conference.net/files/CAD24/CAD24_288-294.pdf
- Casey et al. (Autodesk Research). Aligning constraint generation with design intent in
  parametric CAD. arXiv 2504.13178 (2025).
- FreeCAD FPA grant proposal #106, Make Sketcher constraint redundancy diagnosis reliable (2026).
  https://github.com/FreeCAD/FPA-grant-proposals/issues/106
- SolidCraft issue #203, Sketch solver: constructive solving so edits and drags keep their
  solution (2026). https://github.com/bherbruck/solidcraft/issues/203
