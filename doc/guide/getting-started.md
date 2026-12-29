# Getting started

This page makes a first part from start to end: a plate 40 × 25 × 10 mm with a hole of 10 mm
through it and its top edges rounded. On the way you hold a sketch with dimensions, turn it into
a solid, change the solid, check it and save it. The [tour of the window](interface.md) says more
about each part of the window.

## Step by step

The video shows steps 2 to 5, from the rectangle to the plate:

<video controls muted loop playsinline style="width:100%">
<source src="videos/getting-started-plate.webm" type="video/webm">
<source src="videos/getting-started-plate.mp4" type="video/mp4">
</video>

([getting-started-plate.webm](videos/getting-started-plate.webm), [getting-started-plate.mp4](videos/getting-started-plate.mp4), where the page shows no video.)

1. Start TeleSAPR, or choose File > New (Ctrl+N). The left part of the window is the
   graphics window, where you draw. The toolbar runs down its left side. The right part is the
   property browser. It lists the groups of the model, which are the steps of its history. A new model
   has two. `g001-#references` holds the three planes and the origin. `g002-sketch-in-plane` is
   a sketch in the XY plane. The dot in the "active" column marks the group you are drawing in. The top line says "in
   plane": what you draw now lies in that plane. The lines at the top of the graphics window name
   the first keys to press. They go once something is drawn; a click on **hide these lines** hides
   them for good.

   ![A new model](images/getting-started-1-window.png)

2. Press R for a rectangle. Click the origin, where the two dashed axes cross, then click the
   opposite corner up and to the right. The first click lands on the origin point, so that corner
   is held there. Press Esc to stop drawing.

   The colours say how free each thing is: white is held (black in the light
   theme), blue can still move in some ways, orange can move every way. Here the corner on the origin is held, the opposite corner is free, and the sides are partly
   free. The rectangle comes with its own constraints, shown as H (horizontal) and V (vertical).
   The "state" column of the property browser says "2 free": two degrees of freedom are left, the
   width and the height.

   ![The rectangle, partly free](images/getting-started-2-rectangle.png)

3. Click the top side to select it, and press D (Constrain > Distance / Diameter). A box opens
   over the new dimension with the side's length in it. Type 40 and press Enter. The width is
   now held.

   ![The width held at 40](images/getting-started-3-width.png)

4. Click the right-hand side, press D, type 25 and press Enter. Everything is white now, and the
   "state" column says "held": the sketch is fully held. A sketch need not be fully held to make a
   solid, but a fully held one can't change shape by accident.

   A dimension's value can be changed later: double-click it and type a new one. Drag its label
   to move it out of the way.

   ![The sketch fully held](images/getting-started-4-held.png)

5. Press Shift+X (Features > Extrude). A new group, `g003-extrude`, turns the sketch into a solid,
   and the property browser shows that group's screen. To see the solid from the side, turn the
   view: drag with the middle mouse button.

   The depth starts at 20 mm, near the sketch's shorter side. Set it on the group's screen (the
   marked row): click the depth, type 10 and press Enter. Or click the value
   beside the arrow on the model, or drag the arrow
   ([The arrow at a group's size](interface.md#the-arrow-at-a-groups-size)).
   View > Zoom To Fit (F) fits the solid in the window.

   ![The plate extruded 10 mm](images/getting-started-5-extruded.png)

6. Click the top face of the plate to select it. A face is drawn with a dotted pattern when it is
   selected.

   ![The top face selected](images/getting-started-6-face.png)

7. Choose Features > Sketch On Face (Shift+B). A new sketch group starts in the plane of that
   face, and the view turns to look straight at it. Press F (View > Zoom To Fit) if the face is
   off the window, and - (View > Zoom Out) for room round it. The face's outline is drawn, so you
   can constrain against it. The group's screen says the sketch lies in the top face of
   `g003-extrude`.

   ![A sketch on the top face](images/getting-started-7-on-face.png)

8. Press C for a circle. Click its centre, then a point on its rim, and press Esc. Then hold it
   with three dimensions:

   - Click the circle, press D, and type 10. That is its diameter.
   - Click the circle's centre, then the face's edge at the top, press D, and type 20. A point and
     a line give the distance between them.
   - Click the centre again, then the face's edge at the left, press D, and type 12.5.

   The "state" column says "held" again.

   ![The hole's circle, held](images/getting-started-8-hole-sketch.png)

9. Press Shift+X to extrude the circle. On the group's screen, click "cut into the solid". The
   extrusion now takes material away, and its depth turns into the plate: it reads -10.00, so
   the hole goes through. (A negative depth goes against the face's normal, into the plate.) To
   keep it there, click the depth and type -10.

   ![The hole cut through the plate](images/getting-started-9-cut.png)

10. Click the four top edges of the plate. Selected edges are drawn in red. Clicking another
    thing adds it to the selection; clicking empty space, or pressing Esc, clears it.

    ![The four top edges selected](images/getting-started-10-edges.png)

11. Press Shift+F (Features > Fillet Edges). The edges are rounded at 1 mm. Click
    the radius on the fillet's screen, type 3 and press Enter. The screen lists the four
    edges by name, such as "top edge of g003-extrude from r004-line-segment".

    ![The top edges rounded at 3 mm](images/getting-started-11-fillet.png)

12. Check the part. Analyze > Check Solid (Ctrl+Shift+O) says whether the solid is sound. For
    this plate it says "The solid is sound." and lists 11 faces, a volume of 8.97 cm³, the
    centre of mass and the extent, 40.00 × 25.00 × 10.00. Analyze > Measure Volume
    (Ctrl+Shift+V) gives the volume alone.

    To measure one thing, choose Analyze > Measure Selection (Ctrl+Shift+E), or the ruler near
    the bottom of the toolbar, then click the thing. The value is drawn beside it: here the
    hole's rim reads "radius 5.00". Choose the entry again to stop measuring.

    ![The hole's rim measured](images/getting-started-12-measure.png)

13. Save the model with File > Save (Ctrl+S), as a `.tlspr` file. To print the part, choose
    File > Export > Triangle Mesh and give the file a `.stl` name. A dialog first asks how fine
    the mesh is to be ([Export and import](export-import.md) explains the options).

Ctrl+Z undoes each step, and Ctrl+Y (or Ctrl+Shift+Z) redoes it.

These pictures are made by [`scenarios/getting-started.scenario`](scenarios/getting-started.scenario),
which replays the same clicks on the program (`scripts/regen-doc-images.sh`).

## What to try next

- Click a group's name in the property browser to open its screen. Change a value there, or a
  dimension in the first sketch, and every later group follows.
- Edit > Find Command (Ctrl+K) finds any menu entry by words of its name, or by another
  word for it, as "round" for Fillet Edges.
- The [tour of the window](interface.md) lists the toolbar, the menus and the mouse keys.
- [Parameters and units](parameters-and-units.md) names values that drive dimensions.
- [Fillet](fillet.md) and [Chamfer](chamfer.md) say what edges can be rounded or cut.
- [Scripts](scripts.md) builds the same kind of part from Go code.
