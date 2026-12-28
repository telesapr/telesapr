# Exploded view

Example: [`examples/scripts/explode`](../../examples/scripts/explode/explode.go), a plate with
two posts and a pin assembled on it.

The exploded view draws the parts of an assembly apart, so that you can see each one and how
they go together. View > Explode Parts (Ctrl+Shift+B) turns it on and off. The parts are those
of the active group's solid: linked parts, linked triangle meshes (an STL file, or a link
forced to a mesh) among them, and groups set to **assemble** on their screen
([Assemblies](bill-of-materials.md)). A link unioned with the parts assembled before it is
a part of its own too: what is left of it, outside the parts it is joined to, moves away. A
link cut from them leaves no part: the faces of the hole it cuts move with the part they are
cut in. The first part stays where it is. Every other part moves
away from it, along the line from the first part's centre to its own centre, by the factor
times their distance. A factor of 1 doubles each part's distance from the first part. A part
centred on the first part, as a shaft through a hub, moves up the Z axis by its size times the
factor.

A part's lines and points move with it: those of the sketch it is extruded or turned from, and
the points a link brings in, where these are shown. So do the turns drawn on a cosmetic
thread. A sketch made after the assembly, as one a hole is cut from, stays where it is; the
hole's faces move with the part they are cut in.

Only the picture changes. The model does not move: nothing is saved, undo does not change the
view, and measuring and exporting use the parts where they are.

## Step by step

Draw an assembly apart:

1. Run the example (Script > Run File). It leaves the view on: choose View > Explode Parts to
   see the parts together first. The plate is the first part; the two posts and the pin are
   assembled on it.

   ![The plate, the posts and the pin together](images/exploded-view-1-together.png)

2. Choose View > Explode Parts. The posts and the pin move away from the plate, and the
   property browser shows the exploded view's screen.

   ![The parts drawn apart](images/exploded-view-2-apart.png)

3. Click **more** to move the parts further, or **less** to bring them closer. Each click
   multiplies or divides the factor by 1.5.

   ![The exploded view's screen](images/exploded-view-3-screen.png)

These pictures are made by [`scenarios/exploded-view.scenario`](scenarios/exploded-view.scenario).

## In the window

The exploded view's screen in the property browser has:

- **factor**: how far the parts move, a number or an expression of the parameters, from 0
  to 20. Click it to type another; **more** and **less** multiply or divide it by 1.5;
- each part, with how far it is drawn moved;
- **turn the exploded view off**, as does choosing View > Explode Parts again.

Turned on again, the view takes the factor it had before. When the active group's solid is one
part, View > Explode Parts says there is nothing to explode.
A part hidden from the view on the [list of parts](bill-of-materials.md#the-list-of-parts) stays
hidden while the others are drawn apart.

While the parts are drawn apart, the faces and edges of the solid are not picked: a face picked
where it is drawn would not be where the model has it. Lines and points of sketches are picked
where they are drawn, a part's moved with it, and dragging one moves it in the model by as much
as the mouse moves. Turn the view off to pick faces and edges again.

## From a script

```go
doc.View.SetExplode("1.5") // the factor, "" for 1
e := doc.View.Explode()
for _, p := range e.Parts {
	fmt.Println(p.Name, p.Move) // the move in mm
}
doc.View.ClearExplode()
```

`doc.File.Render` draws the parts apart while the view is on. The `render` tool of the AI
assistants takes `explode`, a factor, for one picture ([AI assistants](ai.md)).

## Not yet

- The view is part of the view, not of the model: it is not saved in the file, and undo does
  not change it.
- Every part moves straight away from the first part. You cannot move a part by hand, choose
  the direction of each part, or draw the lines a part travels along.
- Only a link is taken out of the assembly it is unioned with. A group of this drawing
  unioned with the assembly, as an extrude, is no part of its own: its faces move with the
  part they touch.
- File > Export > Image draws the parts apart, as the window shows them, but the 2d views and
  sections, the meshes and the drawing sheet have them together, where the model has them.
