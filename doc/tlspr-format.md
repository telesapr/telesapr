# The `.tlspr` file format, version 2

`.tlspr` is the file format TeleSAPR opens and saves. It replaces SolveSpace's `.slvs`, which
TeleSAPR only imports (File, Import) and never writes. The format is text, line oriented, and
written in a stable order, so two saves of the same model give the same bytes and a change to the
model gives a small diff.

The reader and writer are `pkg/persist/tlspr`. The syntax layer (`lex.go`, `parse.go`, `print.go`)
knows nothing about sketches. The model layer (`encode.go`, `decode.go`) maps the syntax tree to
`sketch.Sketch`.

A save writes the whole file beside the one it replaces and renames it over it
(`pkg/internal/atomicfile`), so a save that fails leaves the file that was there. Nothing in the
file marks its end: one cut short by something else, a copy that broke off say, opens as far as it
goes when it is cut between two statements.

## Example

Two datum points ten millimetres apart, as TeleSAPR saves them
(`testdata/tlspr/v1/sketch.tlspr`, whose header, that of a version 1 file, reads `telesapr 1`),
shortened where `...` stands:

```
telesapr 2

units mm

group 0x1 sketch-3d "#references" {
  color 0 0 0 0
  visible
}

group 0x2 sketch-in-plane "sketch-in-plane" {
  order 1
  subtype point-ortho
  workplane 0x80020000
  color 0 0 0 0
  predef {
    q 1 0 0 0
    origin 0x10001
  }
  visible
}

request 0x1 workplane {
  group 0x1
}
...
request 0x4 datum-point {
  group 0x2
  workplane 0x80020000
}

request 0x5 datum-point {
  group 0x2
  workplane 0x80020000
}

constraint 0x1 pt-pt-distance {
  group 0x2
  workplane 0x80020000
  value = 10
  pt-a 0x40000
  pt-b 0x50000
  label-offset 0 2.5 0
}

value 0x10010 0
...
value 0x40010 -5
value 0x40011 5
value 0x50010 5
value 0x50011 5

entity 0x10000 workplane {
  group 0x1
  workplane 0xffffffff
  points 0x10001
  normal 0x10020
  act-visible
}
...
```

Generated entities, and for a solid its mesh or shell, follow the hand-made records. They are
described under "Generated data".

## Lexical structure

- The file is UTF-8. Lines end with LF. A CR before the LF is accepted on reading and never written.
- `#` starts a comment that runs to the end of the line, except inside a string.
- Spaces and tabs separate tokens. Line ends matter: a field ends at the end of its line.
- A **word** is a run of characters other than space, tab, line end, `{`, `}`, `"`, `=` and `#`.
  Names, numbers and handles are all words, and the model layer decides how to read one.
- A **string** is a double-quoted Go string literal, with the escapes `\\`, `\"`, `\n`, `\t`,
  `\r`, `\xHH`, `\uHHHH` and the others Go accepts. It may not span lines. The writer escapes
  every control character and leaves other printable Unicode as it is.
- `{` and `}` open and close a block. `=` introduces an expression.

## Grammar

```ebnf
file       = header , { statement } ;
header     = "telesapr" , integer , eol ;
statement  = field | block | blank ;
field      = name , { value } , eol
           | name , { value } , "=" , expression , eol ;
block      = name , { value } , "{" , eol , { statement } , "}" , eol ;
value      = word | string ;
name       = word ;
expression = ? the rest of the line up to a comment, trimmed; not empty ? ;
blank      = eol ;
```

The header must be the first statement; comments and blank lines may precede it. Nothing may
follow `{` on its line except a comment, and `}` stands on a line of its own.

A field with no values is a flag: present means true, absent means false.

### Expressions

A field written with `=` holds what a user typed for a value: a plain number, such as
`value = 30`, or the text of an expression, such as `value = 1/4` or `value = wall*4`. A reader
keeps the whole text and evaluates it at each regeneration.

**Lengths are in the document's unit**, the one the `units` line names: in a file with
`units inch`, `value = 1/4` on a distance is a quarter inch. Angles are in degrees, and
trigonometric functions take and give degrees. Ratios, counts and scales have no unit. A
parameter is a plain number, which takes the unit of the value it drives: in an inch document
`param wall = 2.5` makes `value = wall` 2.5 inches. Feet and inches (`ft-in`) count in inches.

Everything else the file holds is in millimetres whatever `units` says: solved values (`value
<handle> <real>`), entities, meshes and shells, label offsets and style sizes. The exceptions
are a thread's `clearance` and `run-out`, lengths the user typed that are written as plain
numbers in the document's unit.

The expression syntax is that of the dimension editor: numbers, parameter names, `+ - * / ^`,
brackets, the constants `pi` and `e`, and the functions `sqrt`, `sq`, `sin`, `cos`, `tan`,
`asin`, `acos`, `atan`, `atan2`, `hypot`, `exp`, `ln`, `log`, `abs`, `floor`, `ceil`,
`round`, `min` and `max`. An expression the syntax refuses is an error in the file.

### Parameters

```
param <name> = <expression>
```

A named value that expressions use. The name is a letter or underscore followed by letters,
digits and underscores, and is none of the constant and function names above. A parameter's
expression may name other parameters, in any order in the file; the writer keeps the order the
user made them in. A second parameter of the same name is an error.

A configuration lists expressions for parameters by name; the one `active-configuration` names
is the one the parameter lines hold, written again inside it. A configuration may name a
parameter the table no longer has.

A constraint's `name` is read the same way: the value its label shows, in the document's unit,
without the sign of a side, and a diameter shown as a radius as the radius. Parameters and
named constraints share the names.

What cannot be evaluated is not an error of the file: a cycle, a name that is no parameter, a
value that is no number, or a group value out of its range (fewer than 1 or more than 999
copies, a scale of 0). The reader keeps the text, so a save writes it back, and reports it with
its place. The value it drives keeps its default, 1 for copies and 0 otherwise.

## Values

| Kind | How it is written |
|---|---|
| Integer | Decimal, with an optional `-`. |
| Real | The shortest decimal form that reads back to the same 64-bit value. Plain notation for magnitudes from 1e-6 up to 1e21, exponent notation such as `1.5e-09` outside, and `nan`, `inf`, `-inf` when they occur. Zero is `0`, and negative zero is `-0`. |
| Handle | `0x` and lowercase hexadecimal with no leading zeros, such as `0x40010`. The handle 0 means "none" and the field is left out. `0x0` is written only where a position must be held: inside a list, or in a line of several values, such as a mesh `triangle`'s face or a curve's `surfaces`. |
| Colour | Four integers 0 to 255: red, green, blue, alpha. Alpha 255 is opaque. |
| Flag | The field name alone. |
| Enumeration | A lowercase name with hyphens, from the tables below. |
| String | A Go string literal, as above. |

## Statements at the top level

| Statement | Content |
|---|---|
| `telesapr <major>` | The header. |
| `units <unit>` | `mm`, `inch`, `m` or `ft-in`: the document's unit, which typed lengths are in. A file without it is in `mm`. |
| `active <handle>` | The group that was active, written only when it is not the last. What is shown, and so each entity's `act-visible`, follows it. A file without it opens with the last group active. |
| `param <name> = <expression>` | A named parameter, see "Parameters". |
| `configuration <string> { param <name> = <expression> ... }` | A configuration: a named set of the parameters' expressions, see "Parameters". |
| `active-configuration <string>` | The configuration the table holds, if one does. |
| `datum <name> <handle> [<kind>]` | A datum: a name, letters, digits and underscores, for the entity of that handle, a point, workplane, normal, face, line, circle or arc that the model offers a model linking it, which finds it as `group.name`. One line each, in the order they were named. A datum on a face or an edge of the solid (a workplane of subtype `datum`) has its kind, as its workplane was last found: `plane`, `axis`, `line`, `face-point` or `edge-point`, so that a model linking it knows which mates take it. |
| `drawing { ... }` | The model's drawing: `sheet <name>`, `portrait`, `scale <real>` (0 or left out to fit), `first-angle`, `hidden`, `modelled-threads` (screw threads drawn turn by turn rather than by the drafting convention), a `view <kind> <x> <y>` for each placed view (none for the standard ones), a `section <view> <offset> <x> <y>` for each section view and a `detail <view> <cx> <cy> <r> <scale> <x> <y>` for each detail view (`x`, `y` 0 to place it), a `dimension <view> <kind> <offset> { solid-edge ... solid-face ... }` block for each dimension, `view` a view kind or a section's or detail's letter, `kind` length, distance, diameter or radius, its edges by name as a chamfer's are, then its faces by identity, `solid-face <handle>`, and `title`, `author`, `number`, `revision`, `material`, `company` strings. |
| `group <handle> <type> <name> { ... }` | A group. |
| `request <handle> <type> { ... }` | A request, what the user drew. |
| `constraint <handle> <type> { ... }` | A constraint. |
| `style <handle> <name> { ... }` | A custom style. The built-in styles are not written. |
| `value <handle> <real>` | A solver parameter's last solved value. It is the solver's starting guess and picks the solution branch, so it is part of the model. |
| `entity <handle> <type> { ... }` | A generated entity, see "Generated data". |
| `mesh { ... }` | The last group's triangle mesh, see "Generated data". |
| `shell { ... }` | The last group's exact shell, see "Generated data". |
| `flat-triangles <count>` | How many of the shell's flat triangles stand for parts of linked STEP files that could not be read exactly, see "Shell"; left out for none. |
| `mass { ... }` | What the model weighs by for a file that links it, see "Mass". |

### Order

The writer puts statements in this order: header, `units`, `active`, parameters in the user's
order, configurations, `active-configuration`, datums in the order they were named, `drawing`,
groups in their `order`, ties by handle, then requests, constraints, styles, values and
entities, each by handle, then `mesh`, `shell`, `flat-triangles` and `mass`. A reader accepts any order of the top-level statements after the header.

The printer separates top-level statements with a blank line before every block and wherever
the statement name changes, so runs of `value` lines stay together. Blocks are indented by two
spaces per level.

### Group

```
group <handle> <type> <name> {
  order <integer>
  subtype <subtype>
  workplane <handle>        # the group's active workplane
  op-a <handle>
  op-b <handle>
  sweep-up <x> <y> <z>      # sweep: the direction its frames are held to, rather than turning least; left out when none
  loft-through <handle> ... # loft: the profiles between op-a and op-b a smooth loft goes through, in order
  through-tangency <real> ... # loft: how square it passes each of those, in order, 0 for free; left out when all are
  closed-loft               # loft: goes from op-b back to op-a, a ring with no caps
  copies = <expression>     # step and repeat, pattern along a path: the number of copies
  turn = <expression>       # loft: how many curves the second profile is turned by when matched to the first (the field copies under another name)
  pitch = <expression>      # helix: the fixed pitch, a length; 0 when free
  distance = <expression>   # chamfer: the distance from each edge, a length (the field pitch under another name)
  radius = <expression>     # fillet: the radius of its edges, a length (the field pitch)
  thickness = <expression>  # shell: the walls' thickness, a length (the field pitch)
  hole-diameter = <expression>  # hole: a length (the field copies)
  hole-depth = <expression>  # hole: the depth of the full diameter, a length; 0 or left out through the solid (the field pitch)
  height = <expression>     # wrap: how far it raises or sinks its loops, a length (the field pitch)
  corner-radius = <expression>  # sweep: the radius its path's sharp corners are rounded to, a length; left out for none (the field pitch)
  draft-neutral = <expression>  # extrusion: where along it, from the sketch's plane, the draft's neutral plane lies, a length (the field pitch)
  start-tangency = <expression>  # loft: how square it leaves its first profile, a number; 0 or left out for free (the field pitch)
  second-distance = <expression>  # chamfer: the distance on each edge's second face (the one of the higher identity), a length; left out for the same as distance (the field val-c under another name)
  draft = <expression>      # extrude: the sides' lean into the solid, in degrees (the field val-c)
  twist = <expression>      # sweep: the profile's turn about the path over its whole length, in degrees (the field val-c)
  end-tangency = <expression>    # loft: how square it reaches its last profile (the field val-c)
  depth = <expression>      # extrude: the depth held along its sketch's normal, a length; left out when free, to be dragged or dimensioned (the field extent)
  angle = <expression>      # revolve, helix: the angle held end to end, in degrees; left out when free (the field extent)
  head-diameter = <expression>  # hole: the diameter of its counterbore or countersink, a length (the field val-c)
  head-depth = <expression>  # hole: the depth of its counterbore, a length (the field extent)
  color <colour>
  skip-first
  start-along-sides         # loft: leaves its first profile along the solid's sides, not square to it
  end-along-sides           # loft: reaches its last profile along the solid's sides
  mirror-solid              # mirror: the whole solid so far, not op-a's own
  combine <combine>
  force-to-mesh
  edges <handle> ...        # chamfer, fillet: the edges cut; sweep, pattern along a path: the path, in the order given; loft: its guide curves
  draft-faces <handle> ...  # extrusion: the curves of its sketch whose sides the draft leans; left out for all
  solid-edge <face> <face> <n> of <m>  # chamfer, fillet: an edge of the solid cut; sweep: an edge of its path; datum: its edge; by name, one line each
  appearance <name>         # matte, plastic, glossy or metal; left out for plastic
  face-appearance <face> <name>  # a face's own appearance, by its identity; one line each
  density <real>            # the solid's density in g/cm³, for its mass; left out when none is set, and for a link to weigh by its file's
  hole { ... }              # hole: what is no length; see below
  thread { ... }            # helix: what made a screw thread, for editing it as one; see below
  solid-face <face>         # shell: a face taken away; wrap, sketch on a face, datum: its face; by identity, one line each
  datum-at <u> [<v>]        # datum: where its face or edge was picked, as fractions of the face's outer loop's bounds in its surface's parameters, or one of the edge's length from its start; left out for the middle
  edge-radius <n> = <expression>  # fillet: edge n's own radius, a length, counting edges and then solid-edge lines from 1; one line each
  edge-distance <n> = <expression>  # chamfer: edge n's own distance, counted as edge-radius counts; one line each
  edge-second-distance <n> = <expression>  # chamfer: edge n's own second distance; one line each (both added within version 2 on 2026-10-29)
  predef { ... }
  visible
  suppress                  # the solid is left out; not read for a sketch, fillet, chamfer or shell, which have none of their own
  suppress-all              # the whole group is left out, and the groups that use it
  relax-constraints
  allow-redundant
  suppress-dof
  all-dims-reference
  scale <real>              # left out when 1, or 0, which is no scale; "scale = <expression>" for an expression
  link <string>             # linked file, relative to this file, with / separators
  link-as-solid             # a linked STEP file read as a solid, not a reference mesh
  link-moves                # the linked part moves in a mechanism: solved with the flagged links beside it in the group order (added within version 2 on 2026-11-06)
  part-colored              # link: every face of the part drawn and exported in the group's color, opacity and all; left out for the part's own colours (added within version 2 on 2026-12-01)
  link-configuration <string>    # a linked model regenerated in its configuration of this name; left out for the one it was saved in
  link-param <name> = <expression>  # a value passed to the linked model's parameter name, an expression in this file's parameters; one line each
  link-regenerate           # the linked model regenerated, its own links read as they are now, rather than read as saved (added within version 2 on 2026-12-01)
  link-source <hash> [<string>]  # a file what the link read was made from, with a hash of its contents then; the linked file itself without a name; one line each (added within version 2 on 2026-12-01)
  remap { ... }
}
```

`predef` holds the values a group was created with:

```
predef {
  q <w> <x> <y> <z>         # a quaternion; left out when all four are 0
  origin <handle>
  at <x> <y> <z>            # a sketch on a face: its origin as last found; left out when 0
  entity-b <handle>
  entity-c <handle>
  swap-uv
  negate-u
  negate-v
}
```

`remap` holds the map from entities of earlier groups to the entities a group makes of them,
one line per entry, in order of the new index:

```
remap {
  map <new index> <input entity handle> <copy number>
}
```

A copy number of 16777216 (2^24) or more marks an entry of a source the group had before its source
was changed, its own copy number with 2^24 added, once or more. The entry keeps its index from being
used again; it is no reference to the old source, and counts again if the group goes back to it.

| Group type | Name |
|---|---|
| 3D sketch | `sketch-3d` |
| Sketch in a workplane | `sketch-in-plane` |
| Extrude | `extrude` |
| Lathe | `lathe` |
| Revolve | `revolve` |
| Helix | `helix` |
| Rotate, step and repeat | `rotate` |
| Translate, step and repeat | `translate` |
| Link | `link` |
| Mirror | `mirror` |
| Chamfer | `chamfer` |
| Sweep along a path | `sweep` |
| Fillet | `fillet` |
| Shell | `shell` |
| Loft | `loft` |
| Pattern along a path | `pattern-path` |
| Wrap onto a cylinder or a cone | `wrap` |
| Hole | `hole` |

A mirror reflects its `op-a` in the plane `entity-b` of its `predef`, a workplane or a planar
face; `skip-first` leaves the original out of its solid, and `mirror-solid` has it reflect the
whole solid so far, up to its `op-a`, in place of `op-a`'s own. A chamfer cuts its `edges` at its
`distance` from the solid so far, so its `combine` is always `difference`; and its
`solid-edge`s, edges of the solid so far named by the identities of the two faces they lie
between, lower first, their place among the edges between those faces in geometric order, and
how many edges those faces met along when it was named (`pkg/topo`, `Name`): where they now meet
along another number, the name does not resolve. A `solid-edge` without `of <m>` goes by its
place alone. A face's identity is the handle of the entity that made it, or, for a
surface no entity names, bit 30 set with the handle of the group that made it and the surface's
place among that group's surfaces. A sweep moves the
loops of its `op-a`, a sketch in a workplane, along its `edges` and `solid-edge`s, line
segments, arcs and cubics that meet end to end and tangent, or at sharp corners its
`corner-radius` rounds; a path that closes is swept round with no caps.

A fillet rounds its `edges` and `solid-edge`s of the solid so far at its `radius`, or at an
edge's own `edge-radius`. A chamfer cuts them at its `distance` and `second-distance`, or at an
edge's own `edge-distance` and `edge-second-distance`; each an edge has none of is the group's.
A shell hollows the solid so far to walls `thickness` thick, open where
its `solid-face`s are taken away. A loft without `loft-through` joins `op-a` to `op-b` by ruled
patches, the second profile's curves matched to the first's turned by `turn`; with it, one smooth
surface goes through every profile.

A value with an expression is left out when it is 0 and has no expression. A group of a type the
comments above don't name writes the field under its plain name: `copies`, `pitch`, `val-c` or
`extent`; a reader takes each name of a field for the field, whatever the group's type.

A wrap lays the closed loops of its `op-a`, a sketch in a workplane parallel to the face's axis,
onto the cylinder or cone of the solid so far named by its one `solid-face`, by identity as a
shell's faces are. It raises them its `height` above the face when its `combine` is `union`, and
sinks them that far into it when it is `difference`.

A hole takes from the solid so far a drilled hole at every `datum-point` of its `op-a`, a sketch in a
workplane, that is not `construction`; its `combine` is always `difference`. The holes go against
the workplane's normal. Its block holds what is no length:

```
hole {
  kind <kind>               # plain, counterbore or countersink
  sink <real>               # the countersink's angle, in degrees
  tip <real>                # the angle of the drill's point at the bottom of a blind hole, in degrees; left out for a flat bottom
  flip                      # along the workplane's normal instead
  size <string>             # the screw thread it was sized for, as "M6"; left out for none
  fit <fit>                 # with size: fine, medium, coarse or tap
}
```

A sketch in a workplane of subtype `face` lies in the flat face of the solid so far named by its
one `solid-face`, by identity as a shell's faces are, and is placed in it again at every
regeneration; its `predef`'s `q` and `at` are the orientation and origin it was last found at,
which hold the workplane while the face can't be found, as on loading, before the solids are made.

A workplane of subtype `datum` is a datum on the solid so far: it follows the face named by its
one `solid-face`, or the edge named by its one `solid-edge`, as `face` does, and the model's
`datum` line names its workplane. In a flat face it lies as `face` would; on a face round about
an axis, and on a circular edge, its normal runs along the axis and its origin is on it; on a
straight edge its normal runs along the edge from its start. On any other face it touches the
face at the middle of its outer loop in the surface's parameters, or the point of the face
nearest that, its normal out of the solid; on any other edge its normal runs along the edge at
the point half way along it. With two `solid-face` lines, the first a cylindrical face and the
second the face across one of its ends, it lies at that end, its origin on the axis and its normal
along the axis into the cylinder: the datum a thread made on a face is drawn from.

| Subtype | Name |
|---|---|
| Workplane by a point, orthogonal | `point-ortho` |
| Workplane by two line segments | `line-segments` |
| Workplane by a point and a normal | `point-normal` |
| Workplane in a face of the solid | `face` |
| Workplane following a face or edge of the solid, as a datum | `datum` |
| One sided | `one-sided` |
| Two sided | `two-sided` |
| One sided, skewed | `one-skewed` |
| Two sided, skewed | `two-skewed` |

| Combine | Name |
|---|---|
| Union, the default | `union` |
| Difference | `difference` |
| Assemble | `assemble` |
| Intersection | `intersection` |

A screw thread's first helix group, the fourth of the groups a thread is made of (a sketch and a
helix follow it for each further start when its starts are level, then a sketch and a lathe when
it is chamfered), keeps what made the thread, which drawing the thread again from new options
starts from. A cosmetic thread keeps it on its sketch, the first of its groups (a lathe that turns
or bores the part may follow):

```
thread {
  circle <handle>           # the circle or arc the thread is on
  form <form>               # metric, unified, trapezoidal, whitworth, acme, buttress or buttress-inch
  diameter <real>           # the nominal diameter, in millimetres
  pitch <real>              # in millimetres
  starts <integer>          # left out for one
  left-hand
  internal                  # a nut's thread: the circle bored out
  length = <expression>     # from the circle's plane, a length
  reverse                   # against the circle's normal
  through                   # past the far end
  clearance <real>          # away from the mate, a length in the document's unit; left out for none
  crest <crest>             # truncated or rounded; left out for the standard crest
  run-out <real>            # how far the root tapers to the crest before the shoulder, a length in the document's unit; left out for none
  level-starts              # every start from the circle's plane, a ridge and a helix each
  load-flank-back           # a buttress thread's load flank faces back, to where a screw's thread starts
  round-root                # a B1.9 buttress thread's roots rounded as the standard draws them
  full-length               # made on a face: as long as the face, measured again at each regeneration
  length-dimension <handle> # a dimension that carries the length of a full-length thread, one line each
  class "<class>"           # the tolerance class, as "6g", which sets the clearance in place of clearance
  phase <real>              # turned about its axis, in degrees: the ridges moved along by that part of the lead
  cosmetic                  # recorded on the part, not modelled: on the thread's sketch
  chamfer                   # the free end cut at 45°, both ends of a through thread
}
```

### Request

```
request <handle> <type> {
  group <handle>
  workplane <handle>        # left out for a request free in 3D (0xffffffff)
  construction
  style <handle>
  extra-points <integer>
  text <string>
  font <string>
  file <string>             # an image, relative to this file
  aspect-ratio <real>
}
```

| Request type | Name |
|---|---|
| Workplane | `workplane` |
| Datum point | `datum-point` |
| Line segment | `line-segment` |
| Cubic spline | `cubic` |
| Periodic cubic spline | `cubic-periodic` |
| Circle | `circle` |
| Arc of a circle | `arc-of-circle` |
| TrueType text | `ttf-text` |
| Image | `image` |

### Constraint

```
constraint <handle> <type> {
  group <handle>
  workplane <handle>
  value = <expression>      # a length in the document's unit, degrees for an angle, or a ratio
  name <string>             # what expressions read the value by, as a parameter's name
  param <handle>            # the solver parameter of a constraint that has one
  pt-a <handle>
  pt-b <handle>
  entity-a <handle>
  entity-b <handle>
  entity-c <handle>
  entity-d <handle>
  other
  other2
  reference
  phase-a <real>            # gear, rack: where the parts are at turn 0, see below; left out when 0
  phase-b <real>
  limit min|max             # a bound: the least or the most the dimension may be
  comment <string>
  label-offset <x> <y> <z>  # left out when all three are 0
  label-style <handle>
}
```

The constraint type names are those the text window shows:

`pts-coincident`, `pt-pt-distance`, `pt-plane-distance`, `pt-line-distance`,
`pt-face-distance`, `proj-pt-pt-distance`, `pt-in-plane`, `pt-on-line`, `pt-on-face`,
`eq-length`, `length-ratio`, `eq-length-and-pt-ln-dist`, `eq-pt-line-distances`, `eq-angle`,
`eq-line-len-arc-len`, `length-difference`, `symmetric`, `symmetric-h`, `symmetric-v`,
`symmetric-line`, `at-midpoint`, `horizontal`, `vertical`, `diameter`, `pt-on-circle`,
`same-orientation`, `angle`, `parallel`, `perpendicular`, `arc-line-tangent`,
`cubic-line-tangent`, `curve-curve-tangent`, `eq-radius`, `lock-where-dragged`,
`arc-arc-length-ratio`, `arc-line-length-ratio`, `arc-arc-len-difference`,
`arc-line-len-difference`, `comment`, `pt-on-segment` (added within version 2 on 2026-10-10),
`axis-angle` (added within version 2 on 2026-10-22), `pt-on-cubic`, `gear`, `rack` (added within
version 2 on 2026-12-25).

`axis-angle` holds a turn about an axis, as a screw mate does: the axis through `pt-a` along the
normal `entity-a`, and `pt-b` on the half-plane through it at `value` degrees from the normal's u
towards its v. Angles a whole turn apart are different values.

`gear` ties the turns of two parts, `rack` a turn to a travel. `entity-a` is a circle or an arc on the
first part's axis, or the pinion's; `entity-b` a circle or an arc of the second, or a line segment of the
rack along its travel. `value` is how many turns the second makes for one of the first, or the travel in
a turn. `param` is the first part's turn since the mate was made, in radians, and goes on past a whole
turn. `phase-a` is the angle in degrees, from the normal's u towards its v, of the line from the first
centre to the second (for a rack, of the rack's line) as the first circle has it at turn 0; `phase-b`
that in the second circle, or how far the pinion's centre is along the rack's line from its start. The
second part is at `phase-b` and the turn times `value` from there. `other2` says how the two lie, the
normals of gears facing opposite ways or a pinion on the other side of its rack, and `other` turns the way
about (a gear in a ring, a rack reversed): a gear's angle goes down with neither or both set, a rack's
travel with one of them.

A dimension with `limit min` or `limit max` (added within version 2 on 2026-10-10) is a bound: its
`value` is the least or the most what it measures may be. `pt-on-segment` keeps `pt-a` on the
line segment `entity-a` between its ends; its `param` is the point's place along the segment, 0
at its start and 1 at its end. `pt-on-cubic` keeps `pt-a` on the cubic or closed cubic `entity-a`;
its `param` counts the curve's segments, so 1.5 is half way along the second. Whether a bound holds at its value is worked out at each solve
and isn't saved. Files of 2026-10-10 that wrote `min-distance` and `max-distance` as types of
their own read as `pt-pt-distance` with `limit min` and `limit max`.

`arc-line-tangent` with a circle for `entity-a`, and `curve-curve-tangent` with a circle for
either entity (added within version 2 on 2026-12-24), hold wherever the two touch, not at an end.
For a line, `other` is the side of it the circle is on. For two circles or a circle and an arc,
neither flag is a touch from outside, `other` alone the second inside the first, and `other` with
`other2` the first inside the second. `at-midpoint` with an arc for `entity-a` (added the same day)
is half way along the arc.

### Style

Fields that are left out are zero. Unlike `.slvs`, they do not take the default style's values.
The exception is `z-index`: a style without it was saved before the level was kept (2026-10-17)
and takes the level a new custom style is made with.

```
style <handle> <name> {
  width <real>
  width-as <pixels|mm>
  text-height <real>
  text-height-as <pixels|mm>
  text-angle <real>
  text-origin <left|right|bot|top>...   # one or two of them; left out for none
  color <colour>
  fill-color <colour>
  filled
  visible
  exportable
  stipple <pattern>
  stipple-scale <real>
  z-index <integer>         # the level it is drawn at; always written, since 0 is a level
}
```

| Stipple | Name |
|---|---|
| Continuous, the default | `continuous` |
| Short dash | `short-dash` |
| Dash | `dash` |
| Long dash | `long-dash` |
| Dash dot | `dash-dot` |
| Dash dot dot | `dash-dot-dot` |
| Dot | `dot` |
| Freehand | `freehand` |
| Zigzag | `zigzag` |

### Value

`value <handle> <real>`. The parameter is known or free by its handle, as in `.slvs`: a
handle with bit 30 set is free.

## Generated data

A file that is linked into another needs its entities, mesh and shell, since the linking file
does not regenerate it, unless the link passes it a configuration or parameter values. The writer therefore saves them. A reader that opens the file as a
document regenerates them from the hand-made records and keeps nothing of the saved ones. The
window draws the saved mesh and shell until the model's own solids are made
(`Sketch.ShowSaved`). This may change in a later version, behind the version number.

### Entity

```
entity <handle> <type> {
  group <handle>
  workplane <handle>        # 0xffffffff for free in 3D; left out when 0
  construction
  style <handle>
  text <string>
  font <string>
  file <string>
  points <handle>...        # trailing empty points left out; 0x0 holds a place
  extra-points <integer>
  normal <handle>
  distance <handle>
  act-point <x> <y> <z>     # left out when all are 0
  act-normal <w> <x> <y> <z>
  act-distance <real>
  act-visible
}
```

| Entity type | Name |
|---|---|
| Point in 3D | `point-in-3d` |
| Point in a workplane | `point-in-2d` |
| Translated point | `point-n-trans` |
| Rotated and translated point | `point-n-rot-trans` |
| Copied point | `point-n-copy` |
| Point rotated about an axis | `point-n-rot-aa` |
| Point rotated about an axis and translated | `point-n-rot-axis-trans` |
| Normal in 3D | `normal-in-3d` |
| Normal in a workplane | `normal-in-2d` |
| Copied normal | `normal-n-copy` |
| Rotated normal | `normal-n-rot` |
| Normal rotated about an axis | `normal-n-rot-aa` |
| Distance | `distance` |
| Copied distance | `distance-n-copy` |
| Face by normal and point | `face-normal-pt` |
| Face by cross product | `face-xprod` |
| Rotated and translated face | `face-n-rot-trans` |
| Translated face | `face-n-trans` |
| Face rotated about an axis | `face-n-rot-aa` |
| Rotated face by normal and point | `face-rot-normal-pt` |
| Face rotated about an axis and translated | `face-n-rot-axis-trans` |
| Workplane | `workplane` |
| Line segment | `line-segment` |
| Cubic spline | `cubic` |
| Periodic cubic spline | `cubic-periodic` |
| Circle | `circle` |
| Arc of a circle | `arc-of-circle` |
| TrueType text | `ttf-text` |
| Image | `image` |
| Extruded surface | `surface-extruded` |
| Lathed surface | `surface-lathed` |
| Revolved surface | `surface-revolved` |

### Mesh

```
mesh {
  triangle <face> <colour> <ax> <ay> <az> <bx> <by> <bz> <cx> <cy> <cz>
}
```

`<face>` is the face identifier as a handle, `0x0` when the triangle has none.

### Shell

```
shell {
  surface <handle> {
    color <colour>
    face <handle>
    sheet <handle>          # the curve entity the patch was swept from; patches of one sheet meeting smoothly are one face
    degree <m> <n>
    ctrl <i> <j> <x> <y> <z> <weight>
    trim <curve handle> <forward|backward> <sx> <sy> <sz> <fx> <fy> <fz>
  }
  curve <handle> {
    exact                   # the curve is the rational Bezier of its ctrl lines
    degree <n>
    surfaces <handle> <handle>
    ctrl <i> <x> <y> <z> <weight>
    point <x> <y> <z>
    vertex <x> <y> <z>
  }
}
```

`point` and `vertex` are the curve's piecewise-linear points in order; a `vertex` is one that
was a vertex of the original curve. Degrees and control point indices run from 0 to 5
(`srf.MaxDegree`); readers before step 11 took them up to 3 and refuse a higher one.

`flat-triangles`, a statement of its own after the shell, is the count of the faces that are
triangles in place of a part's own surfaces, where the model links a STEP file read as a solid with
such a part, itself or through the models it links. A Boolean through them can leave gaps without
failing, so a model that links this one checks the solids of its own Booleans when the count is
above none. A link that regenerates the model counts them anew.

## Versions

The header names the major version. A reader refuses a file with a newer major version, with
a message that names both versions. The writing program's version is not recorded, so a save
does not change when the program is upgraded.

Within a major version a newer writer may add statements and fields. A reader reports each
statement, field or enumeration name it does not know, with its line and column, skips it,
and loads the rest. The interface shows those reports, as it shows unrecognised lines of a
`.slvs` file.

Version 2 (2026-10-02) made `units` the document's unit: values with `=` that are lengths are
in it. Version 1 stored them in millimetres whatever `units` said. A version 2 reader reads a
version 1 file's plain lengths as millimetres, rewrites a length expression to give the same
length in the file's unit (`wall*4` in an inch file becomes `(wall*4)/25.4`), and writes the
file back as version 2.

Version 2 gained the group field `suppress-all` on 2026-10-02. A reader from before skips it
with a report, and so generates the group.

Version 2 gained the group types `mirror`, `chamfer` and `sweep`, with the fields `edges` and
`distance`, on 2026-10-03. A reader from before reports the unknown type.

Version 2 gained the chamfer field `solid-edge` on 2026-10-03. A reader from before skips it
with a report.

Version 2 gained the group type `pattern-path` on 2026-10-03 (roadmap 15.6): it repeats the
solid of its `op-a` `copies` times along its `edges`, a path as a sweep's. A reader from before
reports the unknown type.

Version 2 gained the mirror field `mirror-solid` on 2026-10-03 (roadmap 15.5). A reader from
before skips it with a report, and mirrors the source group alone.

Version 2's `solid-edge` gained `of <m>`, the count of edges between its faces, on 2026-10-03
(roadmap 14.2). A reader from before refuses such a line; a reader since reads lines without
it as before.

Version 2's drawing `dimension` gained `solid-face <handle>` lines, and views named by a
section's or detail's letter or `iso`, on 2026-10-04 (roadmap 29.2). A reader from before
refuses such a dimension.

Version 2 gained the chamfer field `second-distance` on 2026-10-04 (roadmap 28.1). A reader
from before skips it with a report, and cuts at `distance` on both faces.

Version 2 gained the extrusion fields `draft-faces` and `draft-neutral` on 2026-10-04 (roadmap
28.2). A reader from before skips them with a report, and drafts every side from the sketch's
plane.

Version 2 gained the loft fields `start-tangency` and `end-tangency` on 2026-10-04 (roadmap
28.3), plain numbers. A reader from before skips them with a report, and leaves the ends free.

A loft's `edges` are its guide curves since 2026-10-04 (roadmap 28.3): line segments, arcs and
cubics drawn before it, each chain of them that joins end to end one guide from the first
profile through every profile to the last, two at most. A reader from before reads the field
and ignores it, so the loft is made without its guides.

Version 2 gained the loft fields `through-tangency` and `closed-loft` on 2026-10-22. A reader
from before skips them with a report, and makes the loft free through its profiles, open.

Version 2 gained the workplane subtype `face`, with the `predef` field `at`, on 2026-10-10
(roadmap F1). A reader from before reports the unknown subtype and keeps the default one.

Version 2 gained the group type `wrap`, with the field `height`, on 2026-10-22 (WP-C2). A
reader from before reports the unknown type.

Version 2 gained the group type `hole`, with its block and the fields `hole-diameter`, `hole-depth`,
`head-diameter` and `head-depth`, on 2026-12-25. A reader from before reports the unknown type.

Version 2 gained the workplane subtype `datum`, and the kind on a `datum` line, on 2026-10-22. A
reader from before reports the unknown subtype and keeps the default one, and refuses a `datum`
line with three values.

Version 2 gained these on 2026-10-22 as well; a reader from before skips each with a report:
the group fields `density` (no mass), `depth` and `angle` (the extrusion or revolve left free),
`thread` (the thread's groups kept, but not editable as one), `start-along-sides` and
`end-along-sides` (the loft square to its end profiles), `link-configuration` and `link-param`
(the linked model read as saved, see "Links"); the thread fields `run-out` and `level-starts`;
and the drawing field `modelled-threads`. The top-level `datum` line, a name for an entity that a
linking model finds as `group.name`, is of the same day; a reader from before skips it. The
constraint type `axis-angle` is too; a reader from before reports the unknown type.

Version 2 gained the thread fields `class` and `phase` on 2026-10-23. A reader from before skips
each with a report: it makes the thread with the clearance written beside the class, which is the
class's, and its ridges where a thread without a phase starts them.

Version 2 gained the thread field `cosmetic`, on a sketch group, on 2026-10-23. A reader from
before skips it with a report; the thread's sketch is then a group that keeps a thread it cannot
edit as one, and its drawings show the thread by the convention all the same.

Version 2 gained the thread field `chamfer` on 2026-10-23; a reader from before skips it with a
report, and reads a chamfered thread as one without, whose chamfer's two groups follow it.

Version 2 gained the thread field `round-root` on 2026-10-29. A reader from before skips it with a
report; the thread's groups, drawn with the rounded roots, are read as saved, and its roots are drawn
flat when the thread is edited.

Version 2 gained the thread field `length-dimension` on 2026-10-27, the dimensions a full-length
thread follows its face by. A reader from before skips each with a report, and the thread keeps
its length until it is edited, as before; a file written before has none, and a thread read from
it follows its face once it has been edited.

Version 2 gained the thread forms `buttress` and `buttress-inch` and the thread field
`load-flank-back` on 2026-10-28. A reader from before reports the unknown form and reads the thread as
metric, its groups as saved until it is edited; it skips `load-flank-back` with a report, and
draws the ridge again with its load flank ahead when the thread is edited.

Version 2 gained the style field `z-index` on 2026-10-17. A reader from before skips it with a
report, and draws the style at its default level.

Version 2 gained the group fields `link-source` and `link-regenerate` on 2026-12-01 (see "Links").
A reader from before skips each with a report: it reads the linked model as saved, and cannot
tell when that model is older than its parts.

Version 2 gained the statement `mass` on 2026-12-12 (see "Mass"). A reader from before skips it
with a report, and weighs a link by its own density alone.

Version 2 gained the statement `flat-triangles` on 2026-12-14 (see "Shell"). A reader from before
skips it with a report, and does not check a Boolean through those triangles.

`testdata/tlspr/v1` and `testdata/tlspr/v2` hold files that every later reader must load.

## Mass

A model's groups say its density where one `density` is set, or several that are the same. Where
they don't, the model's solids being of several densities or weighing by the files it links, the
writer adds what a file linking this one needs:

```
mass {
  volume 11156.57445        # mm³
  mass 31.93617208          # g
  center 0 0 15             # its centre of mass
  inertia <xx> <yy> <zz> <xy> <yz> <zx>  # g·mm², the tensor about the centre
  density-unset             # some of the model has no density, and is taken at 1 g/cm³
  approximate               # what some of it is made of isn't known
}
```

It holds `density <real>` alone where the whole model has one density that its own groups don't
say: that of the files it links. The numbers are rounded to ten digits. The statement is derived
from the groups and the links, so it is written afresh by every save and not read into the model;
it is read where a link reads the file as it was saved. A link that regenerates the model measures it instead. A `mass` whose
volume, mass or density is negative or not a finite number, or whose centre or inertia isn't
finite, is skipped with a report.

A file whose groups have several densities and that has no `mass`, as one saved before 2026-12-12,
gives a link none, and the link's group says to open it and save it.

## Damaged files

A file may refer to things it doesn't hold: a group, request or constraint that uses a group,
entity or workplane that no statement makes, or a chamfer's, fillet's, sweep's or loft's
`edges` naming an edge that isn't there. The reader loads it all; the model then puts back the reference
workplanes if they are missing, and leaves out of the model each group, request and constraint
that uses something still missing, with the `value`s of their parameters, and drops from a
group's `edges` the edges the file lacks (`pkg/sketch/upgrade.go`, `pkg/sketch/leftout.go`).

What is left out is kept, not deleted. The writer writes it back among the rest as the file held
it, groups in their `order` and the rest by handle, so the next reader leaves it out again; once
the file holds what it lacked, by hand or from Features > Broken References, it is read whole. A
group whose `edges` lost some is written with them back in their places, each with its own
distance or radius, so long as the group's edges have not been edited since. There are no
statements or fields of their own for this. A group, request or constraint added to such a
model takes a handle past those left out, so a save never writes a handle twice. Discarding what
was left out (`Features.DiscardLeftOut`) stops the writer writing it.

## Links

A link group's `link` names a `.tlspr`, `.emn`, `.stl`, `.obj`, `.step` or `.stp` file relative
to the file that holds the group. A link to a `.slvs` file is not followed: importing a SolveSpace assembly converts
every linked `.slvs` file to a `.tlspr` file beside it and rewrites the links
(`pkg/persist/convert`, File > Import, `telesapr-cli convert`, `api.Import`).

A link to a `.tlspr` file with a `link-configuration` or `link-param` lines reads the linked
model's records instead of its saved entities, mesh and shell: it activates that configuration,
gives each named parameter the value of its expression (evaluated in the linking file's
parameters, a plain number to the model), and regenerates the model, its own links read the same
way. A name the model has no parameter or configuration of is reported on the group and left
out. Older readers skip both lines and read the model as it was saved.

A link with `link-regenerate` reads the linked model's records and regenerates it as a link with
`link-configuration` or `link-param` does, with nothing passed. Older readers skip the line and
read the model as it was saved.

A link group records, as `link-source` lines, the files what it read was made from as they were
when it read them, so that a model linking this file can tell when the solid saved here is out of
date. The first line, with no name, is the linked file itself. The others are the files the
linked model's solid was made from in turn, as that model's own `link-source` lines name them (or
as its regeneration read them, for a link that regenerates it), each named relative to the folder
of the linked file, with `/` separators, or absolute where it can't be named so. The hash is the
first 16 bytes of the SHA-256 of the file's contents, in lower-case hexadecimal, so the same files
give the same lines on every machine. A reader of a file that links this one compares each line,
past the first, of each of its links with the file now at that path, and calls the link out of
date when one differs; a file that is not there is not counted. A link whose file could not be
read has no lines. Older readers skip them with a report.

## Autosave

The autosave of `name.tlspr` is `name.tlspr~`, in the same format.

## Packed models

A packed model, `.tlsprz`, is a zip: the model as `model.tlspr`; the files it links, and those they
link, in `parts/`, their links rewritten to name each other there (`parts/name` from the model,
`name` from a part); its pictures in `images/`; and in `cache/step/` the tessellations of its STEP
files, named by a hash of the file's contents, the chord tolerance and a version, which a reader
may take into its cache; an entry of another version than the reader's is never used, and the
model opens without it. A name that repeats gets `-2`, `-3` before its extension. The entries'
dates are fixed, so the same model packs to the same bytes. A reader refuses an entry that would
be written outside the folder it unpacks into.

