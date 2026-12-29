# Arcs, and constraints while drawing

Example: [`examples/scripts/autoconstrain`](../../examples/scripts/autoconstrain/autoconstrain.go),
which draws a slot of two lines and two arcs, and a ring of circles, roughly, and lets the
constraints the window would add square them up. For arcs,
[`examples/scripts/arcs`](../../examples/scripts/arcs/arcs.go).

## Step by step

Draw two lines square to each other, a third parallel to the first, and an arc tangent to a
line:

1. Press S for a line segment. Click its start, then click its end a little off horizontal.
   Move the mouse to where the second line should end, nearly square to the first. Both lines
   show the perpendicular sign: the constraint that will be added. Click to place the point,
   then press Esc.

   ![A second line offered perpendicular to the first](images/drawing-1-perpendicular.png)

2. Press S again and draw a line at nearly the same angle as the first. The two lines show the
   parallel sign, and the line is made parallel when you click its end.

   ![A third line offered parallel to the first](images/drawing-2-parallel.png)

3. Draw a line, press Esc, then press A for an arc. Click the line's end, and move the mouse to
   where the arc should end. The arc goes on from the line, to either side of it. It shows the
   tangent sign, and is made tangent when you click.

   ![An arc offered tangent to the line it starts on](images/drawing-3-tangent-arc.png)

These pictures are made by [`scenarios/drawing.scenario`](scenarios/drawing.scenario).

## What is offered

SolveSpace makes a line horizontal or vertical when you draw it nearly so. TeleSAPR offers more
constraints while you draw in a workplane. It tries them in this order and offers the first
that fits:

| Drawing | Offered | When |
|---|---|---|
| a line segment | tangent to the arc it starts on | it leaves along the arc's tangent |
| | perpendicular to the line it starts on | it is nearly square to that line |
| | parallel to the nearest line of the sketch | it is nearly parallel to it |
| | equal length to another line | its length is within one percent of that line's |
| an arc | tangent, at either end, to a line or an arc that ends there | it leaves along it |
| | the same radius as the nearest-sized arc or circle | its radius is within one percent |
| a circle | the same radius as an arc or a circle | as for an arc |

- The constraint on offer is drawn on the entity as it follows the mouse. It is added when you
  place the point, unless it would be redundant.
- "Nearly" means within about one degree, as for horizontal and vertical.
- Hold Ctrl while drawing to get no offers.
- The setting "enable automatic line constraints" on the preferences screen (Edit >
  Preferences) turns them all off.

## Three ways to draw an arc

All are in the Sketch menu, and need a workplane. The top left corner of the graphics window says
what each click does.

- **Arc of a Circle** (A): click its start, then its end. Started at the end of one line or arc,
  it goes on along that curve and is made tangent to it. Hold Ctrl for a half circle instead.
  Started anywhere else it is a half circle, anti-clockwise from start to end; seen from behind the
  workplane that is clockwise, and the hint says so.
- **Arc Through Three Points** (Shift+C): click its two ends, then a point it passes through. If
  you click a point of the drawing, the arc is constrained to pass through it.

  ![An arc being bent through a third point](images/drawing-4-three-points.png)

- **Arc From Center**: click the center, the start, then the end. The arc goes the way the mouse
  goes round, so go back over the start to turn it round.

Esc cancels the arc. A right click finishes it as it is shown, once it has two ends.

## Rounding a corner

Select the point where two lines or arcs meet and choose **Sketch > Tangent Arc at Point**
(Shift+A). Select several such points to round their corners in one step, with one radius for all.
If one of them can't be rounded, none is. With nothing selected, the same command shows its
settings:

- **choose radius automatically**, or type a radius.
- **dimension the radius** holds the radius you typed with a dimension. Without it, the radius
  changes when you drag what the arc rounds.
- **modify original entities** trims the two lines. Without it they are kept, as construction, and
  trimmed copies are added.

![The settings of Tangent Arc at Point](images/drawing-5-settings.png)

![A corner rounded with these settings](images/drawing-6-rounded.png)

Dimensions and points at the corner stay there: when the lines are trimmed, a point is left at the
corner to hold them, so a 50 x 30 plate is still 50 x 30. A line that is held to the length of
another is kept whole, as construction.

## Splitting curves

Select two lines, circles, arcs or splines that cross, or one of them and a point on it, and choose
**Sketch > Split Curves at Intersection** (I). Each is cut in two there, and the pieces stay joined.
Of several crossings it takes the one nearest the pointer.

The pieces take the place of what was split. To keep the original too, make it construction first
(**Sketch > Toggle Construction**, G): the pieces are then drawn over it, and it stays as a
construction curve. The dimensions and points at its ends go to the pieces, so the original is free
to move.

## Copy and paste

Select curves and points in the active workplane and choose **Edit > Copy** (Ctrl+C). **Edit >
Paste** (Ctrl+V) adds them to the active sketch with the constraints and dimensions among them, and
their line styles. **Edit > Paste Transformed** moves, turns, scales or mirrors them, several times
over if you like.

What you copy in one TeleSAPR window you can paste in another, on the same computer. A window pastes
what was copied last, in whichever window that was.

In the browser version, all its tabs in one browser are such windows. Another browser gets what you
copied through the system's clipboard, as text, with Ctrl+V. Edit > Paste reads that clipboard only
where nothing was copied in this browser, and the browser may ask you to allow it; Chrome and Edge
read it always once you have. A page not served over https has no system clipboard. Text copied from another
program is never pasted.

## Dragging arcs

- Drag the **curve** to change the radius, as for a circle. The center stays where it is. An end
  that the constraints hold stays too: the arc grows from it, or bends between two of them. An arc
  whose radius has a dimension is moved instead.
- Drag the **center** to move the whole arc.
- Drag an **end** to change the arc's length and radius.

What is joined to the arc follows. In a figure that isn't fully constrained the program changes as
little as it can, and that often means the radii: drag the side of a rounded rectangle, and its
corners grow. Give the radius a dimension, and make the other corners equal to it, to keep them.

An arc whose center you put on a point with **On Point / Curve / Plane** goes there whole, and what
is joined to it goes too.

## A point on a curve

Select a point and a line, a circle, an arc or a cubic spline, and choose Constrain > On Point /
Curve / Plane (O). The point then slides along the curve, or the curve bends to a point that is
held. While you draw, clicking on a curve does the same.

On a cubic spline the point stays between the ends: drag it past one and it stops there. A closed
spline has no ends, so the point goes round and round. On a line it may leave the ends; use
Constrain > On Segment to keep it between them ([limits](limits.md)).

## From a script

```go
line := doc.Sketch.Line(V(0, 0, 0), V(40, 0, 0))
bend := doc.Sketch.ArcFrom(line.End(), V(40, 24, 0))                     // on from the line
arch := doc.Sketch.ArcThrough(V(0, 40, 0), V(20, 48, 0), V(40, 40, 0))   // start, through, end
doc.Sketch.Arc(V(80, 0, 0), V(90, 0, 0), V(80, 10, 0))                   // center, start, end
arch.BendTo(V(20, 50, 0))                                                // as dragging its curve
doc.Constrain.Radius(bend, 12)
```

`Sketch.TangentArc(point, radius, trim)` rounds a corner, and `Sketch.TangentArcs(points, radius,
trim)` several in one step; add `Constrain.Radius` to hold the
radius.

`Constrain.On(point, curve)` puts a point on a line, a circle, an arc or a spline.

`Constrain.Auto` adds to a line, an arc or a circle of the active group what the
window would add when it is placed. It says whether it added one:

```go
c := doc.Sketch.Circle(V(30, 0, 0), 8.03)
if con, ok := doc.Constrain.Auto(c); ok {
	fmt.Println(con) // c004-eq-radius
}
```

## Not yet

- Cubic splines, points and text get no offers.
- A line or an arc that ends on the middle of another entity is not made tangent or
  perpendicular there.
- A circle is not offered tangent to a line. Make it so with Constrain > Parallel / Tangent.
- An arc drawn on from a corner, where two curves end, is a half circle.
