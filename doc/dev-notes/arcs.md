# Arcs in a sketch

Refreshed 2026-12-24: drawn three ways, bent and carried by dragging, circles tangent.

An arc is stored as its centre and two ends, anticlockwise about its normal. People think of
other things: the points it passes through, the line it goes on from, the way round it goes.
`pkg/sketch/arc.go` turns those into the centre and the ends, for the window
(`pkg/ui/arcdraw.go`) and scripts alike.

## Decisions

- **Clockwise arcs.** The ends change places when the arc goes the other way (`ShapeArc`), and the
  constraints on them with them. So the end a user clicked first may be the arc's second point.
- **On from a line.** The arc sets off along the one line or arc that ends where it starts
  (`LeavingAt`); at a corner, where two end, there is no telling which, and it is a half circle. An
  arc nearly straight on is drawn at a least flatness (`maxArcFlatness`), its radius being without
  bound.
- **Two clicks for the plain arc.** The third click, for the bulge, is a command of its own (Arc
  Through Three Points), so that the quick arc stays quick.
- **Dragging the curve** changes the radius about the centre (`BendArc`), or grows the arc from the
  end that is held, or bends it between two held ends. Where a dimension holds the radius, on the
  arc or on one equal to it (`ArcRadiusHeld`), the drag moves the arc whole.
- **Dragging the centre** carries the ends too (`CarriedByCenter`). Alone, the centre changes the
  shape: the solver takes up the drag in the radius and the sweep.
- **A centre constrained to a point** elsewhere is the same case with no drag: the figure the arc is
  part of is moved there before the solve, where nothing holds it (`pkg/sketch/carry.go`).
- **Rounding a corner** leaves a point at the corner for what is constrained there. Moved onto the
  trimmed end, a dimension measures the shorter line, and pulls the sketch out of size.
- **Tangency.** At an arc's end it is one equation on directions, as the end is on both curves. A
  circle has no ends: its centre is a radius from the line, or the sum or difference of the radii
  from the other centre. The side is chosen when the constraint is made. An arc that touches
  between its ends would need that equation and a limit to its sweep, which isn't made.
- **The middle of an arc** is a radius from its centre, square to the chord, on the side the arc
  goes. Without a side it would jump across when the sweep passes half a circle.

## What a drag does

Measured 2026-12-24 with drags of ten moves in the headless window. Every solve converged, tangents
held, and nothing turned over. A slot is two lines 30 long and two arcs of radius 8; the U two lines
of 25 and an arc of 10; the rectangle 40 x 30 over all, rounded at 5.

| Drag | Result |
|---|---|
| Slot, one centre out by 10 | 10 longer, radii 8. The centre alone gave radii 10.4 and 5.7, and lines leaning 7° |
| U, tangent, its centre aside by 8 | moves whole. The centre alone leaned the lines 13° and 18° |
| U, one line locked, its centre aside by 8 | radius 14.8, lines parallel |
| U, one line locked, radius dimensioned, the other line aside by 12 | that line leans 20°: nothing else can give |
| U joined without tangents, a line lengthwise by 12 | the arc goes from 180° to 129° |
| Rectangle, a side out by 10 | its corners go to 10 and 11: the radii take up the drag |
| The same, radii equal and one dimensioned | 10 longer, radii 5 |

The solve is the least change in all coordinates, so a radius that nothing holds changes when
that moves less than the lines would. That is why Tangent Arc at Point dimensions a typed radius.
