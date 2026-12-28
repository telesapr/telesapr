# Appearance and shading

Example: [`examples/scripts/appearance`](../../examples/scripts/appearance/appearance.go). A
shaft sits in a housing. The shaft is metal, the housing is plastic, and the housing's top face
is matte.

## Step by step

Make a cylinder metal and see it shaded:

1. Press C for a circle, click its centre and a point on it, then press Esc and Shift+X to
   extrude it.

   ![A cylinder extruded from a circle](images/appearance-1-shaft.png)

2. On the group's screen, click [+] beside "looks" and then **metal** on the appearance row. Here the colour row's
   [change] was also given `0.8, 0.55, 0.25`, a bronze, so that the highlight shows.

   ![The appearance row of the group's screen](images/appearance-2-metal.png)

3. Choose Edit > Preferences, click [+] beside "colours and display" and tick **shade solids by
   their appearance**.

   ![The box that turns the shading on](images/appearance-3-shade.png)

4. The cylinder is now lit as metal: less diffuse light, and a highlight in its own colour.

   ![The cylinder shaded as metal](images/appearance-4-shaded.png)

To give one face an appearance of its own, right-click it and choose one from the
**Appearance** menu.

These pictures are made by [`scenarios/appearance.scenario`](scenarios/appearance.scenario).

## What it does

Every solid has an appearance as well as a colour. The appearance says how light falls on it:

| Appearance | Light |
|---|---|
| matte | no highlight |
| plastic | a soft white highlight; the default |
| glossy | a sharp, strong white highlight |
| metal | less diffuse light, and a highlight in the face's own colour |

The window shows appearances only when **shade solids by their appearance** is ticked in
Edit > Preferences. Each face is then lit from the sky above, more weakly from the ground below,
and given a highlight toward the viewer. With the box clear, every solid is lit the same plain
way.

## In the window

- A group's screen has its looks folded into one row, which names the appearance; `[+]` opens
  it. The **appearance** row has the four choices, for the group's solid. The colour and
  opacity rows are below it.
- To give one face its own appearance, right-click it and choose from **Appearance**: one of the
  four, or **The group's own** to take it off again.
- A linked part keeps the colours of its own file. Its group's colour row, among the looks, says **the part's own**.
  Click **[set color]** to draw every face of the part in one colour; an opacity row then
  appears below it. **[part's own]** gives the part its own colours back.

A face keeps its appearance when the model changes, and it is saved with the model.

## From a script

```go
shaft.SetAppearance("metal")
doc.View.SetFaceAppearance(housing.Solid().FaceAt(api.V(15, 15, 15)), "matte")
doc.View.SetFaceAppearance(face, "") // the group's own again
```

`Group.Appearance()` and `doc.View.FaceAppearance(face)` read them back.

A linked part takes a colour the same way, over its own colours:

```go
pin.SetColor(220, 40, 40) // every face of the part red
pin.SetOpacity(0.5)       // only once the link has a colour
pin.AsLink().Colored()    // true
pin.AsLink().ClearColor() // the part's own colours again
```

## glTF

Example: [`examples/scripts/gltf`](../../examples/scripts/gltf/gltf.go), a see-through block
with a metal pin beside it, each in its own colour.

File > Export > Triangle Mesh writes binary glTF 2.0 when the file name ends in `.glb`. Blender,
a three.js viewer or a web page can open it. The file holds:

- the mesh of the solid up to the active group;
- for an assembly, one node for each part assembled (combine **assemble**), named for its group,
  so that Blender or a viewer lists the parts apart. A linked part is placed where its link puts
  it. A linked sub-assembly is a node with a node under it for each of its own parts. What the
  model makes before the parts is one more node, `model`. Here the block is `model`
  and the pin `pin`; [`examples/scripts/partcolors`](../../examples/scripts/partcolors/partcolors.go)
  has two linked parts;
- one material for each colour and appearance. Matte, plastic, glossy and metal become the
  roughness and the metal factor of the material, so that Blender renders them as such. A linked
  part takes the appearance set on its link, or else those set in its own file;
- a see-through colour (a group with opacity below 1) as a blended material;
- lengths in metres, as glTF asks.

Without a window, `telesapr-cli export-mesh --output %.glb model.tlspr` writes the same file.
From a script, call `doc.File.Export("model.glb")`. A motion study can save its frames as
`.glb` too, or the whole study as one animated `.glb` of an assembly's moving parts
([motion study](parameters-and-units.md#motion-study)).

## Not yet

- No textures, no reflections of an environment, and no appearances of your own beyond the four.
- Drawings and the other exports use the plain colours, not the appearances.
- The window doesn't show the appearances set in a linked part's own file, only the link's.
- The parts of an assembly are nodes of their own only when nothing comes after the first part
  but more parts and sketches. A part joined by a union, or a fillet or a step and repeat over the whole
  assembly, makes the file one mesh again.
