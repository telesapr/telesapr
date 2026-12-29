# Mirror

Example: [`examples/scripts/mirror`](../../examples/scripts/mirror/mirror.go), a symmetric
bracket: one half drawn and extruded, the other half made by a mirror.

A mirror reflects the active group in a plane and joins the reflection to the solid.

## Step by step

Reflect a block in one of its faces:

1. Press R for a rectangle and click two corners. Press Esc, then Shift+X to extrude it. Turn
   the view and click the face to reflect in. It is drawn hatched when selected.

   ![A side face of the block selected](images/mirror-1-face.png)

2. Choose Features > Mirror. The block is reflected in the face and joined to its reflection.
   The property browser names the plane.

   ![The block and its reflection](images/mirror-2-mirrored.png)

3. Click "reflection only" to leave the block out. Only the reflection is left; the block's
   outline is still drawn.

   ![The reflection alone](images/mirror-3-reflection-only.png)

The `mirror` example reflects a bracket's half in the YZ workplane, with the box "the whole
solid so far" checked. The half is made by two groups: an extrusion, and a bore cut down its
upright. The mirror was made with the bore's group active, so with the box checked the whole
half is reflected, bore and all:

![The mirror example: the bracket's two halves](images/mirror-4-bracket.png)

With the box clear, the mirror reflects only its own group, the bore, and the other half is
gone:

![The box cleared: the other half is gone](images/mirror-5-source-only.png)

These pictures are made by [`scenarios/mirror.scenario`](scenarios/mirror.scenario), which
replays the same clicks on the program (`scripts/regen-doc-images.sh`).

## In the window

1. Make the group to reflect active.
2. Select the plane: a workplane, or a flat face that an entity makes, such as an extrusion's.
3. Choose Features > Mirror (Shift+Y). Right-clicking a flat face offers the same as **Mirror in
   This Plane**.

With anything else selected, the mirror is refused: "Bad selection for a new mirror group",
followed by what to select.

The reflection follows its group: change the half, and the other half changes with it. The
sketch's entities are reflected too, so a circle's copy can be constrained and measured.

The group's screen names the plane, with **change** to reflect in the selected workplane or face
instead. Its first line names the group it reflects, with **change source** to
[reflect another](history.md#making-a-feature-from-another-group). It has:

- **solid**: "with original" or "reflection only";
- **the whole solid so far**. A mirror reflects its source group, the one active when the mirror
  was made. With this box checked, it reflects the whole solid up to it instead. Use it for a
  body made of several groups, so that a hole cut by a later group is reflected too.

A mirror combines as its source does: the reflection of an assembled part is another part.

## From a script

```go
half := doc.Features.Extrude(8, "half")
m := doc.Features.Mirror(doc.Workplane("YZ"), "bracket")
m.AsMirror().SetKeepOriginal(false) // only the reflection
m.AsMirror().SetMirrorSolid(true)   // the whole solid so far
m.SetSource(doc.Group("rib"))       // reflect another group
```

`KeepOriginal` and `MirrorSolid` read them back.

## Not yet

- A flat face that no entity makes, such as a chamfer's, can't be the plane. Name it as a
  [datum](datums.md#naming-things) and reflect in the datum's workplane, with **the whole solid so
  far** checked.
- A part that partly coincides with its own reflection (a face here and there on the plane) can
  fail as a Boolean. A part wholly symmetric about the plane is kept as it is.
