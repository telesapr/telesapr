# Assemblies

An assembly is a model made of parts. A part is a file linked into the model (Assembly > Link /
Assemble), or a group whose solid is set to **assemble**. This page is about linking parts,
putting them together, checking them against each other, and counting them.

## Step by step

Count the parts of the [`bom`](../../examples/scripts/bom/bom.go) example's model:

1. Choose Script > Run File... and pick `bom.go`. It saves a plate and a bolt as part files,
   links them into a bracket with the bolt repeated four times, and links the bracket into the
   model, repeated once more. Each part comes in by Assembly > Link / Assemble... (Shift+I), as
   in the window. Save the model with File > Save As, beside the `parts` folder.

   ![Two brackets, each a plate with four bolts](images/bill-of-materials-1-linked.png)

2. Choose Assembly > Bill of Materials. It lists 2 brackets, 2 plates and 8 bolts, each with
   its file and the groups that place it. The file is named relative to the saved model, here
   `parts/bracket.tlspr`. A group inside the bracket's own file reads as
   `g003-bracket > g004-bolt`.

   ![The bill of materials](images/bill-of-materials-2-bill.png)

3. The bill gives a part's mass where the part's own file sets a [density](mass.md). This
   bracket's doesn't, so set one on the link: open a link group's screen from the home screen, here
   g003-bracket. Click **+** beside "looks", then the density, and set it, here
   to 2.7 g/cm³.

   ![The density row of a link group](images/bill-of-materials-3-link.png)

4. The bill now gives the bracket's mass: "30.46 g each". **export to a CSV file...** writes the
   list to a file.

   ![The bill with the bracket's mass](images/bill-of-materials-4-mass.png)

These pictures are made by
[`scenarios/bill-of-materials.scenario`](scenarios/bill-of-materials.scenario).

## Linked parts

Example: [`examples/scripts/partsizes`](../../examples/scripts/partsizes/partsizes.go), one
plate file linked three times in three sizes, and a fourth link pointed at another file.

Which files can be linked, and what each gives, is on the [STEP links](step-links.md) page.
To turn a linked part a quarter turn, choose Edit > Rotate Imported 90° (9).

### Where a part lands

- Assembly > Link / Assemble... (Shift+I) brings a model (`.tlspr`) in beside what is drawn,
  moved off the middle of the view, so that it does not cover the model. A STEP file or a mesh
  comes in where it was drawn.
- Assembly > Link at Origin... brings the part in where its file drew it: no move and no turn,
  so its coordinates are the assembly's. Draw each part in the assembly's coordinates, link it
  at its origin, and it sits where it belongs with no mate. It stays there when the model is
  regenerated, saved and opened again, until it is moved.

A link group's screen shows where the part is: `placed at (x, y, z)`, its move from where its
file drew it. **place** types a new place as `x, y, z`; **at origin** puts the part back where
its file drew it, with no turn.

### Fixing a part where it is

A linked part is free: dragging it, or a constraint, moves it. Assembly > Fix Part Where It Is
holds it where it is now. It locks the part's origin (Lock Point Where Dragged) and gives the
part's XY normal the same orientation as the reference plane it lies along (Same Orientation),
two constraints of the link group, in one step of undo. The part then has no degrees of freedom.
Assembly > Free Part takes away every lock on the part's origin and every same orientation of its
normal, also those added by hand. Both act on the link group of the selected entity, or on the
active group.

The link group's screen says `held where it is`, with **free**, or `not held`, with **fix where it is**. A part
held and then placed with **place** is held at its new place.

A part turned by other than quarter turns about the axes can't be fixed so: a same orientation
with a reference plane holds only such turns. Hold it by Same Orientation with a workplane
turned as it is.

Example: [`examples/scripts/placeparts`](../../examples/scripts/placeparts/placeparts.go), a
plate and two posts drawn where they sit, linked at their origins and fixed.

```go
base, err := doc.Assembly.LinkAt("parts/base.tlspr", "")   // where its file drew it
post, err := doc.Assembly.Link("parts/post.tlspr", "")     // off the view's middle
post.AsLink().SetOffset(api.V(80, 0, 0)) // placed 80 mm along x from its file's origin
post.AsLink().Fix()                     // locked where it is; Free() lets it go
fmt.Println(base.AsLink().Fixed(), post.AsLink().Offset())
base.AsLink().PlaceAtOrigin()
```

A script's `Link` names the file relative to the model's file when the model has one, as a
saved file does, and in full before.

A link group's screen names the file it links, with **relink** beside it. Pick another file
there, and the link reads it in place of the old one. The part keeps its place, its scale and
the values passed into it. Use this for a newer revision of a part, or for a STEP file in place
of a model. Later groups that used something the new file lacks are removed with it, as when a
linked file is missing.

A link to a model can pass it a configuration and parameter values (see
[configurations](parameters-and-units.md#configurations)). The model is then regenerated with
those values. So one part file can come in at two sizes. The link's screen lists:

- **configuration**: `as saved`, or one of the model's configurations;
- each of the model's **parameters**. While the model's own value stands, the row says
  `in the model`, with **pass a value**. A passed value is a field, and **model's** gives the
  model's own value back.

A passed value can be a number or an expression in this model's parameters, such as `W*2`.
When those change, the linked model is regenerated. So an assembly can drive its parts from its
own parameter table. Each change is one step of undo.

From a script:

```go
long, err := doc.Assembly.Link("parts/plate.tlspr", "long")
long.AsLink().SetConfiguration("long") // "" reads it as saved
driven, err := doc.Assembly.Link("parts/plate.tlspr", "driven")
driven.AsLink().SetParam("L", "W*2")   // "" lets the model's own stand
swapped, err := doc.Assembly.Link("parts/plate.tlspr", "swapped")
swapped.AsLink().SetFile("parts/block.tlspr") // relink
fmt.Println(driven.AsLink().ModelParams(), driven.AsLink().ModelConfigurations())
```

`File`, `Configuration` and `Param` read back what the link has. `Move`, `SetOffset`, `Rotate`, `Rotate90`
and `SetOrientation` place the part.

### Parts changed on disk

Example: [`examples/scripts/reload`](../../examples/scripts/reload/reload.go), a block saved
again taller after it was linked, found changed and read again.

A link reads its file when the model is opened, when you choose Edit > Regenerate All (Space),
undo, or change the link. A part saved again from another window is not read by itself. Every
few seconds the window looks at the size and time of each file a link read, and reads none of
them:

- The home screen then says `1 linked part changed on disk`. **reload** beside it reads again
  every link whose file changed.
- The link's own screen says `changed on disk since it was read`, with **reload**, under the file's
  name. This **reload** reads that link only.

A link that passes values into a model also watches the files that model links. A part that was
missing when the model was opened counts as changed once it is there.

Reading a part again is not a step of undo: the model's own records do not change, and undo
reads every link from the disk anyway. Save the model to keep the new part in its file.

```go
for _, g := range doc.Assembly.ChangedParts() {
	fmt.Println(g, g.AsLink().ChangedOnDisk()) // the files that changed
}
doc.Assembly.ReloadChanged() // or g.AsLink().Reload() for one link
```

### A linked model older than its parts

Example: [`examples/scripts/outofdate`](../../examples/scripts/outofdate/outofdate.go), a
sub-assembly that links a block, the block saved again taller, and the sub-assembly
regenerated by its link.

A link to a model reads the solid the model was saved with. That solid was made from the parts
the model links, as they were when it was saved. When one of those parts is saved again later,
the model's file does not change, but its solid is out of date.

A model records, for each of its links, the files its solid was made from, with a check of
their contents. The model that links it compares that record with the files as they are now,
whenever it reads the link:

- The link's screen says `its parts changed since it was saved:`, names the parts, and
  offers `open and save it, or`, with **regenerate it here**.
- The home screen says `1 linked model is older than its parts`, with **parts**, and the list of
  parts says `older than its parts`, with **regenerate**, on its row.

To bring the model up to date, open it, regenerate and save it; the assembly then reads it
again by itself. Or have the link regenerate the model: the link's `model` row chooses
`as saved` or `regenerated`, and **regenerate it here** picks `regenerated`. A link that
regenerates reads the model's own records and its parts as they are now, as a link passing
values does. It costs a regeneration each time the assembly reads its links. It is one step of
undo and is saved with the assembly.

A model saved by an older version has no record, and is never said to be out of date.

```go
for _, g := range doc.Assembly.OutOfDateParts() {
	fmt.Println(g, g.AsLink().OutOfDate()) // the parts that changed
	g.AsLink().SetRegenerate(true)
}
```

### A part's colour

Example: [`examples/scripts/partcolors`](../../examples/scripts/partcolors/partcolors.go), a
plate in its own blue and a pin given red by its link.

A linked part keeps the colours its file gives it. To tell parts apart, give a link a colour of
its own: on the link's screen, among its looks (**+**), the **color** row says `the part's own`; click **set color**. Every
face of the part is then drawn in that colour, and exported in it to glTF and STEP. An
**opacity** row appears under it. **part's own** gives the part its own colours back. The colour
is saved with the model, and each change is one step of undo. Two links of one file can have two
colours.

```go
pin.SetColor(220, 40, 40)  // the whole part red
pin.SetOpacity(0.5)        // see-through; only once the link has a colour
pin.AsLink().Colored()     // true
pin.AsLink().ClearColor()  // the part's own colours again
```

### Duplicating a part

Example: [`examples/scripts/duplicate`](../../examples/scripts/duplicate/duplicate.go), one
plate in its long configuration made a row of three.

Assembly > Duplicate Part adds a second link of the same file, with the same settings: the
configuration and values the link passes into the model, the scale, whether a STEP file is read
as a solid, whether the part moves in a mechanism, the colour, the density and the appearances.
It is turned as the part is, and put beside it along the screen's right by one part width. Select
a point or another entity of the part, or make its link group the active group. The **duplicate**
link on a link group's screen does the same for the group shown. It is one step of undo.

- The copy goes in the list of groups right after the part it was made from, and becomes the
  active group. The run of moving links that a [mechanism](mechanisms.md) is stays one run: a
  copy of a part in it is in it too. The copy is free in it until it is mated.
- The mates and constraints that name the part are not copied. The copy is a new part to mate.
- Both have the file's name, so a datum on the copy is named by its group's handle and name,
  `g004-plate.top`, as for any file linked twice.
- The bill of materials counts the two as one line of two.

From a script, `LinkGroup.Duplicate(offset)` takes the offset in mm, and `LinkGroup.Extent(dir)`
gives the width of the part along a direction, which the window uses:

```go
part := link.AsLink()
copy := part.Duplicate(api.V(part.Extent(api.V(1, 0, 0)), 0, 0)) // beside it along x
```

### Editing a part

A window holds one model. To change a linked part, open it in a window of its own:

- On the link's screen, click **open part** after the file's name.
- Or right-click the part and choose Group > Open Part.
- Or activate the link's group, or select something of the part, and choose
  Assembly > Open Part.

A second TeleSAPR window opens on the part's file. Change the part there and save it. Within a
few seconds the assembly reads the part again by itself, with no **reload** to click: you opened
the part from here to change it. A part saved by any other window is only reported, as above.

Only a TeleSAPR model opens this way. For a STEP or mesh part, Group > Open Part is greyed, and
Assembly > Open Part says why instead of opening a window. When the part's file is missing they do
the same, and the link's screen says `(file missing)` in place of **open part**. In the browser no
second window can be opened: Assembly > Open Part is greyed, and the right-click menu has no such
entry.

A script can't open a window. `g.AsLink().Path()` gives the part's file as an absolute path,
which `g.AsLink().File()` gives relative to the model's file.

### The list of parts

Example: [`examples/scripts/placeparts`](../../examples/scripts/placeparts/placeparts.go)
lists its three parts, isolates one and shows them all again.

Assembly > Parts lists every linked part, in the order of the list of groups. The home screen
has a `parts (N)` link to it when the model links any. Each part has three rows:

- its name, which goes to its link group's screen and lights the part up in the view while the
  pointer is on it, and how it is held:
  - `fixed`: held where it is (Fix Part Where It Is);
  - `moves in a mechanism, 1 DOF (hinge)`: a part of a [mechanism](mechanisms.md), with the
    ways it can move and the joint they make;
  - `mated, 2 DOF left`: held by constraints of its own group, its mates to the parts before
    it; `mated, held` when they leave it no freedom;
  - `free, 6 DOF`: nothing holds it.

  `(hidden)` follows a hidden part, `changed on disk` a part whose file was saved
  again since it was read, and `older than its parts` a linked model whose own
  parts changed since it was saved.
- its file, relative to the model's file;
- its links: **hide** or **show**, **isolate**, **fix** or **free**, **open** (as **open part**, when a
  window can be started on it) and **duplicate** (as Duplicate Part; the list stays shown).

![The list of parts, the first post isolated](images/bill-of-materials-5-parts.png)

**isolate** shows that part and hides every other. On the isolated part the link reads
**show all**, which shows the others again; **show all parts** under the list does the same.

Hiding a part changes the view only, as the [section view](section-view.md) does: the part's
solid, points and lines are not drawn, and a click does not pick them. It is not a step of undo,
and the model is saved with every part shown. The part stays in the solid: exports, the volume,
the mass, the bill of materials and the interference check still count it. Only a part that
stands apart has its solid hidden: one linked as an assembly part, or the first solid of the
model. A part united with the solid before it is one solid with it; its points and lines are
hidden, its solid stays drawn.

This is not the **shown** box of the list of groups. That box hides a group's points and lines
only, and is saved with the model: a model is often saved with every box cleared, to show its
solids alone.

```go
for _, p := range doc.Assembly.Parts() {
	fmt.Println(p.Label, p.File, p.State, p.DOF, p.Shown, p.Changed) // State: fixed, moves, mated, free
}
post.AsLink().Isolate()          // every other part hidden from the view
doc.Assembly.ShowAllParts()      // all shown again
post.AsLink().SetShown(false)    // one part hidden; Shown() reads it back
```

## Mates

Example: [`examples/scripts/mates`](../../examples/scripts/mates/mates.go), a plate stacked
on a copy of itself, flush and with the holes on one axis.

A mate is a shortcut for the constraints that put two parts together. Select something on the
part that stays first, then something on the part the active group places (a link group places
the part it links). Then choose from the Assembly menu:

| Mate | Select | What it does | The part can still |
|---|---|---|---|
| Mate Concentric | two circles, arcs or datum axes | puts the second circle's centre on the first's axis, axes parallel; in a workplane, centre on centre | turn about the axis and slide along it |
| Mate Flush | two faces or datum planes | makes the faces parallel and puts a point of the first on the second | slide and turn on the face |
| Mate Hinge | two line segments | puts the starts together and the second's end on the first's line | turn about the line |
| Mate Screw | two circles or arcs | as Concentric, and ties the turn to the travel along the axis, like a nut on a screw | turn, by the parameter `turn` |
| Mate Ball | two points, or circles or arcs for their centres | puts the second point on the first | turn every way about the point |
| Mate Cylindrical | two line segments, circles, arcs or datum axes | makes the axes parallel and puts a point of one on the other | turn about the axis and slide along it |
| Mate Planar | two faces or datum planes | as Flush | slide and turn on the face |
| Mate Slot | a line segment and a point, or a circle or arc for its centre | puts the point on the line | slide along the line, turn every way |
| Mate Gear | two circles or arcs, one of each part | ties the turns by a ratio, whole turns counted | turn, and the other with it |
| Mate Rack | a circle or arc of the pinion, a line of the rack | ties the rack's travel to the pinion's turn | turn or slide, and the other with it |

Mate Ball, Cylindrical, Slot, Gear and Rack are made in 3d. [Mechanisms](mechanisms.md#joints) says
what each mate is made of. Mate Gear and Mate Rack are for parts that move in a mechanism
([gears and racks](mechanisms.md#gears-and-racks)).

Each mate makes ordinary constraints, in one step of undo. They are listed, edited and deleted
like any other. A constraint that would repeat what is already there is left out. Where what
holds the part already keeps it from the mate, the mate is refused and the message says which two
things can't be brought together.

A mate moves the part the active group places, so make it before you link the next part. Made
later, with a group active that places neither part, it is refused and the drawing stays as it
was: "Can't make the screw mate: the active group moves neither part". The message names the
group to make it in. Make that group active (its radio button in the list of groups, or
`doc.Activate`) and choose the mate again. For parts that [move in a
mechanism](mechanisms.md#parts-that-move-together), any part's group will do. A mate of parts
that already lie as it asks is made in any group. So is one of a part that is fixed where it is,
if it lies so already; otherwise free the part first.

### Screw mates

Mate Screw makes two parameters:

- `turn`: the turn in degrees from where the part was, starting at 0;
- `lead`: how far one whole turn moves the part along the first circle's normal. A negative
  lead is a left-hand screw.

A second screw mate gets `turn2` and `lead2`, and so on. Edit `lead` in Edit > Parameters.
Assembly > Motion Study on `turn` screws the part in
([motion study](parameters-and-units.md#motion-study)). The mate is made in 3d, and the second
part needs a point off the axis.

Where the circles carry no screw threads, the lead starts as the coarse metric pitch for the
first circle's diameter, or 1 where there is none. Where both carry threads, a bolt's and its
nut's, the lead is the threads' own, and the part is first moved to where the threads fit
([fitting a nut to its bolt](threads.md#fitting-a-nut-to-its-bolt)). From a script, a lead of 0
means the threads' lead. Example: [`examples/scripts/screw`](../../examples/scripts/screw/screw.go),
a nut run two turns up another's thread.

```go
doc.Assembly.Flush(top, bottom)
doc.Assembly.Concentric(holeA, holeB)
doc.Assembly.Hinge(edgeA, edgeB)
mate := doc.Assembly.Screw(holeA, holeB, 1.25) // lead in mm
frames, err := doc.Assembly.MotionStudy(mate.Turn, 0, 720, 8, "")
```

## Mechanisms

Parts that move together, such as a lid on its hinge or an engine's crank and piston, pulled in
the window or driven by a parameter: see [mechanisms](mechanisms.md), an experimental feature.

## Bill of materials

Example: [`examples/scripts/bom`](../../examples/scripts/bom/bom.go). It saves a plate and a
bolt as part files, links them into a bracket with the bolt repeated, links the bracket twice
into the model, and writes the bill.

Assembly > Bill of Materials lists the parts the model places by linking files, one line per
file: how many, the part's name (the file's name without folder and extension), the file, and
the groups that place them. The file is named relative to the model's folder once the model is
saved, and in full before. A long name wraps onto the next line. One file reached by two paths,
as through a symbolic link or by `sub/../parts/bolt.tlspr`, is one part, named by the path of
the first link that places it.

One file linked at different sizes is a line for each size: a link at another scale, one passed
a configuration, and one passed parameter values. Under the part's name the line says what sets
it apart, such as `scale 2`, `configuration long` or `L = 60`. Two links that pass the same
values are one line.

How parts are counted:

- Each link group places one part.
- A step and repeat, a mirror or a pattern along a path of a link group places its copies too.
  A copy in the same place as the part it copies does not count. A repeat of a repeat counts
  every copy.
- Groups left out of the model (suppressed) place none.
- A linked model is a sub-assembly. The parts it links count too, once for each place the model
  is, at any depth. Their groups read as `g003-bracket > g004-bolt`: the group here, then the
  group in the linked file.
- A file that links itself, through other files, is followed once.
- A linked model at a scale places its parts at that scale too.
- A step and repeat, or a pattern, of a group that isn't a link copies that group's own solid,
  which holds no linked part. It adds none to the bill.

Where a part's file has a [density](mass.md), the bill gives one part's mass ("12.4 g each"). A
density set on a link group placing the part goes before the file's. An assembly weighs what its
parts do; it has no mass in the bill while some part of it has no density. Each size of a part
has its own mass. A part placed only inside a linked model takes the density set on its link in
that model, or its file's.

**export to a CSV file...** writes the list with the columns `part`, `count`, `file`, `groups`,
`mass_g` and `variant`. `mass_g` is empty where the part, or some of it, has no density, and `variant`, what sets the
line apart, is empty for a file linked as it is.

From a script:

```go
for _, it := range doc.Assembly.BillOfMaterials() {
	fmt.Println(it.Count, it.Part, it.File, it.Mass, it.Variant())
}
must(doc.Assembly.ExportBOM("bom.csv"))
```

## Interfering parts

Assembly > Show Interfering Parts (Ctrl+Shift+I) checks the parts of an assembly against each
other. The parts are each group set to **assemble**, and the solid made before the first of
them. A linked model of parts is checked solid by solid.

Two parts interfere where they share volume; parts that only touch don't. The message lists each
pair with the volume they share ("Two parts interfere, bad: ... share 455 mm³"), and the shared
solid is outlined on the model.

- A group that cuts the assembly after a part cuts that part too. So a screw through a hole cut
  after the bracket doesn't interfere with the bracket.
- Where the exact check of two parts fails, as for a screw's flanks on its nut's, their meshes
  are compared instead, and the parts' surfaces say whether what the meshes share is a real
  overlap or only a touch. The volume is then marked "about". An overlap thicker than about
  0.002 mm is found at any chord tolerance; a finer tolerance gives a better volume.
- A screw and its nut that are free of each other are not listed, even where the chord tolerance
  is wider than the gap between their threads.
- A volume summed over several solids of one part is marked "about" too.
- A pair that can't be checked either way is listed as failed.
- A part linked from a mesh or a STEP file read as a mesh has no exact surfaces. With such a part
  in the model, the whole model's triangles are checked instead.
- A check of many parts or of fine threads can take minutes. **Stop** in its window ends it. The
  message then says how many pairs of parts were compared and lists the pairs found to interfere
  so far. It doesn't say that the rest are free of each other.

```go
found, meshOnly := doc.Assembly.Interferences()
for _, f := range found {
	fmt.Println(f.A, f.B, f.Volume, f.Approximate, f.Failed)
}
```

`InterferencesContext` is the same check for a script that will not wait for ever. It stops soon
after its context is done, in the middle of two parts too, and returns an error with what it had
found:

```go
ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
defer cancel()
found, meshOnly, err := doc.Assembly.InterferencesContext(ctx)
if err != nil {
	fmt.Println("not all parts were checked:", err)
}
```

## STEP export of an assembly

File > Export > Surfaces (.step)... writes a model with parts as a STEP assembly. Each part is written
once, in its own coordinates and colours, and placed by a rotation and offset at each place it
goes. A file linked twice is one part used twice. The parts are the ones the interference check
takes. A model with no assembled parts is written as one solid.

## glTF export of an assembly

File > Export > Triangle Mesh to a `.glb` file writes each assembled part as a node of its own,
named for its group, as `box` or `lid`. A linked part's node holds the part's mesh in its own
coordinates and is placed by the link's rotation and offset. What the model makes before the
parts is one more node, `model`. Blender or a viewer then lists the parts by name, each in its
colour.

A linked model that is an assembly itself, a sub-assembly, is a node placed where its link puts
it, with a node under it for each of its own parts, named for their groups in that model, and so
on down. Its parts are read from the sub-assembly's file and its own links as they are on disk.
A colour given to the sub-assembly's link colours every part under it. See [glTF](appearance.md#gltf) for the rest of what the file holds.

## Not yet

- The parts a linked model places are counted as that model was saved, not in the configuration
  or with the values the link passes it.
- A group set to **assemble** is a part to the interference check, but not a line of the bill:
  the bill counts linked files only.
- A model's record of its parts has the files at the paths they had. In a packed model
  (`.tlsprz`) the parts of a linked sub-assembly are moved beside it, so the record names files
  that are not there, and nothing is said to be out of date.
- A changed picture of an image request is read again only by Edit > Regenerate All.
- A linked part takes one colour over all its faces, not a colour for one face of it.
- A part united with the solid before it, rather than assembled, keeps its solid drawn when
  hidden.
- Which parts are hidden is not saved with the model.
