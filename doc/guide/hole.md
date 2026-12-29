# Holes

Example: [`examples/scripts/hole`](../../examples/scripts/hole/hole.go), a plate with
counterbored, countersunk and tapped holes.

A hole group drills the solid at every point of a sketch, square to the sketch. The holes can be
plain, counterbored for a cap screw or countersunk for a flat-headed one, and go through or stop
at a depth. Name a screw, such as M6, and the sizes are filled in.

## Step by step

1. Click the face to drill and choose Features > Sketch On Face. Draw a point where each hole
   goes with Sketch > Datum Point (P), and place the points with dimensions as usual.

   ![Two points on the top of a block](images/hole-1-points.png)

2. Choose Features > Hole. The points are drilled through the solid for an M6 screw.

   ![Two holes, and the group's screen](images/hole-2-through.png)

3. In the property browser, click "counterbore". The holes get a wider bore that takes the
   screw's head.

   ![The holes with a counterbore](images/hole-3-counterbore.png)

The `hole` example makes a plate with one group for each kind of hole:

![A plate with seven holes](images/hole-4-plate.png)

These pictures are made by [`scenarios/hole.scenario`](scenarios/hole.scenario).

## The group's screen

- **for screw** takes a screw's name, and after it how close the hole is: `M6 fine`, `M6 medium`,
  `M6 coarse`, or `M6 tap` for the hole drilled before tapping a thread. It shows "none" once the
  diameter is changed by hand.
- **diameter**, **depth**, and the head's sizes can be typed too, as numbers or as expressions
  with [parameters](parameters-and-units.md).
- **depth** is that of the full diameter. Type 0 to go through the whole solid.
- **drill's point** is the angle at the bottom of a hole that stops: 118° as most drills have, or
  0 for a flat bottom. The point goes beyond the depth.
- **plain**, **counterbore**, **countersink** set the mouth.
- **to the other side** drills to the other side of the sketch. A new group goes to the side the
  solid is on.
- **change source** drills at the points of another sketch.

The holes follow the sketch: move, add or delete a point and the holes change with it. A point
made construction (Sketch > Toggle Construction, G) gets no hole, so it can place the others. Lines
and circles in the sketch are passed over. Holes that run into each other are joined.

For a thread you can see, put a [screw thread](threads.md) in the hole.

## Where the sizes come from

| Size | From |
|---|---|
| Fine, medium and coarse holes, M1.6 to M36 | ISO 273 |
| A counterbore's diameter | DIN 974-1, for a screw without a washer, M3 to M36 |
| A counterbore's depth | the head of a socket head cap screw, ISO 4762 |
| A countersink's diameter, at 90° | the head of a countersunk socket screw, ISO 10642, M3 to M20 |
| `tap` | the thread's diameter less its pitch; for pipe, trapezoidal and buttress threads, the nut's smallest diameter |

A counterbore is as deep as the head is high, which leaves the head level with the face. In a
coarse hole the screw has more play, and the counterbore may be up to 2.5 mm wider than the
standard's, so that the head has as much. Below M3 it is the head's diameter and that play, rounded up to half
a millimetre. Add to either where your shop has a rule of its own. Inch threads have a `tap` hole
only: type the diameter of a clearance hole.

## From a script

```go
doc.Features.SketchOnFace(plate.Solid().FaceAt(api.V(0, 0, 12)), "")
doc.Sketch.Point(api.V(-32, 17, 12))
doc.Sketch.Point(api.V(32, 17, 12))
bolts := doc.Features.HoleFor("M5", "medium", 0, "bolts")
bolts.AsHole().SetCounterbore(0, 0)       // for the M5 screw's head
doc.Features.Hole(4.2, 10, "")            // 4.2 mm wide, 10 mm deep
```

`AsHole()` reads and sets the rest: `SetDiameter`, `SetDepth`, `SetSize`, `SetPlain`,
`SetCounterbore`, `SetCountersink`, `SetTip` and `SetFlipped`. `SetExpr` with
`sketch.GroupCopies` gives the diameter an expression, `sketch.GroupPitch` the depth,
`sketch.GroupValC` the head's diameter and `sketch.GroupExtent` a counterbore's depth.

## What it can't do

- The holes of a group are all alike and square to its sketch. Use a sketch for each kind.
- A hole that only just touches the side of the part leaves a wall of no thickness there, and
  [Check Solid](check-solid.md) says that the solid is not sound. It doesn't always say so of a head
  that does. Move the hole or change its size.
