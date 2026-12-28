# Density and mass

Example: [`examples/scripts/mass`](../../examples/scripts/mass/mass.go), a steel shaft in an
aluminium housing. The script prints the mass, centre of mass and inertia of each part and of
the whole.

## Step by step

Give two parts a density and weigh the model. The model is the one of
[`examples/scripts/clearance`](../../examples/scripts/clearance/clearance.go): a hollowed box,
a plate with a bore and a pin in it. The plate and the pin are assembled, so each is a part.

1. On the home screen, click the plate's group, g006-plate.

   ![The groups of the model](images/mass-1-groups.png)

2. Click **+** beside "looks", which opens the rows folded into it, and click the density,
   which reads "not set".

   ![The density on the group's screen](images/mass-2-density.png)

3. Type the density in g/cm³, here 2.7 for aluminium. The row now reads "density 2.7 g/cm³".
   Do the same for the pin's group, g00a-pin, with 7.85 for steel.

   ![The density set](images/mass-3-set.png)

4. Choose Analyze > Measure Volume (Ctrl+Shift+V). The message gives the mass of the model,
   28.43 g, centred at (1.79, 0.00005, 4.94). Then it lists each part: g004-walls (the box)
   1.274 g at 1 g/cm³, g006-plate 22.19 g at 2.7 g/cm³, and g00a-pin 4.964 g at 7.85 g/cm³. It
   ends: "Where no density is set, 1 g/cm³ is taken: set it in the group's screen."

These pictures are made by [`scenarios/mass.scenario`](scenarios/mass.scenario). The property
browser is wider than usual in them, so that the whole appearance row shows.

## What it does

Each solid weighs at the density of its group. The parts are the ones Show Interfering Parts
takes:

- each group set to **assemble** is a part;
- the solid made before the first of them is one part;
- a model that assembles nothing is one part.

A group that cuts the assembly after the parts cuts each part it reaches before it is weighed.

### A part of several materials

Example: [`examples/scripts/materials`](../../examples/scripts/materials/materials.go), a pen
barrel of resin with a brass liner, linked into a pen.

Solids joined by **union** can have a density each, and the part weighs each at its own:

- **What two solids share belongs to the one joined last.** A brass rod joined through a resin
  block is a whole rod, in a block with a hole. The colour follows the same rule: where two
  solids' faces lie on each other, the union shows the later one's.
- A group with no density is of the material last set before it in the same part. Groups before
  the first one set take that first one. So with one density set, the whole part has it.
- A cut, or an intersection, takes from each material what it reaches. Its own density counts
  only where the part has no other.
- A step and repeat, a pattern and a mirror copy the materials of what they copy.
- A chamfer, a fillet or a shell takes from each material what it takes away. What it adds, as
  a fillet does in an inside corner, is nobody's: it is weighed as the part's first material,
  and the mass is said to be approximate.

The volumes of the materials always add up to the part's.

Where a later feature leaves it open what a piece is made of, Measure Volume says "The mass is
approximate", names the group and gives the volume in question, and how it was weighed.
If a Boolean that splits the materials fails, the part is taken at its mean density from that
group on, and this is said too.

### A linked part

A linked part weighs what its own file says. An assembly linked into an assembly weighs each of
its parts at the density in that part's file, however deep they are linked. A density set on the
link goes before the file's, for the whole of what it links.

Linked with a configuration or parameter values, the part weighs what it then is. When the file
changes on disk and is read again, so does its density.

## In the window

A group's screen sets the density among its looks, which **+** opens: click the field
beside **density**. Folded, the row of looks names a density that is set. The unit is g/cm³:
steel is about 7.85, aluminium 2.7, PLA 1.24. An empty field clears it.

Only a group that adds a solid of its own has a density: an extrusion, lathe, revolve, helix,
sweep, loft or link. A fillet or a shell changes a solid that has one already, and a step and
repeat copies it. Setting a density changes no geometry, so nothing regenerates. It is one step
of undo, and it is saved with the model.

Where a linked file gives a density, the link's screen has a row for it under the appearance:

- `density 7.85 g/cm³, its file's`, with **set its own**: the part weighs what its file says;
- `density 2.863 g/cm³, the mean of its file's`, with **set its own**: the file has parts or materials of
  several densities, each weighed at its own;
- `density 2.7 g/cm³, this link's own`, a field, with **use its file's**: the link's density goes first.
  **use its file's** takes it off again, as an empty field does.

Analyze > Measure Volume (Ctrl+Shift+V) then gives:

- the mass of the model up to the active group, and its centre of mass;
- the mass of each part, where there are several;
- the volume and mass of each material, where a part has several;
- what of the mass is approximate, and why.

A part with no density is taken at 1 g/cm³, water's, and the message says so. With no density
set anywhere, Measure Volume gives the volume alone.

Analyze > Show Center of Mass marks the centre the densities give, and the mark moves when one is
changed.

## From a script

```go
housing.SetDensity(2.7) // aluminium, g/cm³; 0 clears it
shaft.SetDensity(7.85)  // steel
r := shaft.Analyze().MassProperties()
for _, p := range r.Parts {
	fmt.Println(p.Group, p.Volume, p.Density, p.DensitySet, p.Mass, p.CenterOfMass)
}
fmt.Println(r.Mass, r.CenterOfMass, r.Inertia[2][2], r.DensityUnset())
```

A part of several materials lists them, and a link tells what its file gives:

```go
for _, m := range r.Parts[0].Materials {
	fmt.Println(m.Group, m.Volume, m.Density, m.Mass)
}
if r.Approximate() {
	fmt.Println(r.Parts[0].Uncertain, "mm³:", r.Parts[0].Notes)
}
d, several := link.AsLink().FileDensity() // the mean, where the file has several
link.SetDensity(0)                        // off with the link's own: its file's again
```

`Density` reads a group's own back, 0 where it has none. `Analyze().CenterOfMass()` is the centre
of `MassProperties`, and with no density set anywhere that of the solid. Masses are in g, lengths in mm. `Inertia` is the inertia tensor in g·mm²
about the centre of mass: the moments about the x, y and z axes through it on the diagonal, the
products of inertia, negated, off it. Each part's tensor is about its own centre of mass, the
whole's about the whole's.

The [bill of materials](bill-of-materials.md#bill-of-materials) gives each linked part's mass, at
its link's density or its file's.

## Not yet

- Masses come from the solid's triangles, so a curved part is a little short of its true volume.
  For the last fractions of a percent, set the chord tolerance smaller in Edit > Preferences.
  Analyze > [Ray-Cast Check](check-solid.md#ray-cast-check) measures volume and inertia without
  the mesh, at a density of one, for the models it can rebuild.
- A linked model of several densities comes with its mass, centre and inertia, not with which
  piece is of what. A group that cuts it, or is joined over it, takes the piece at the model's
  mean density, and the mass is said to be approximate.
- A model of several densities saved before 2026-12-12 has to be opened and saved once before a
  model that links it has its mass. Until then the link says so, and weighs as with no density.
  So has an assembly whose linked parts have a density in their files, but nothing in its file
  tells, and its link can't say so.
- A linked STEP, STL or OBJ file has no density: set it on the link.
- What a fillet or chamfer adds in a corner between two materials can't be given to one of them.
- A solid wrapped on a face and joined has only what stands out of the face; what it runs into
  stays the face's material.
