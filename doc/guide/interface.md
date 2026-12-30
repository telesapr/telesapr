# A tour of the window

The window has two parts:

- the **graphics window**, on the left, shows the model. You draw and pick there.
- the **property browser**, on the right, shows text screens: the list of groups, a group's
  settings, what is selected. Its links are clicked like a web page's. View > Show Property
  Browser (Tab) hides and shows it.

Drag the line between them to make the property browser wider or narrower. Its rows wrap to its
width. When the window grows, the drawing gets the new room. When the window gets too narrow for
both, the property browser gives way first.

To have the property browser in a window of its own, on a second screen for example, turn off
View > Dock Property Browser. Turn it on again to put it back. The program remembers your choice
and the size each place had. In a web browser the property browser is always beside the drawing,
and the entry is not there.

![The window with the fillet example](images/interface-1-window.png)

The model in these pictures is made by
[`examples/scripts/fillet`](../../examples/scripts/fillet/fillet.go): a block with its upright
edges rounded. [Getting started](getting-started.md) makes a part step by step.

The menu bar along the top holds every command, with its key where it has one. Alt and a menu's
underlined letter opens it; F10 opens the first.

![The File menu](images/interface-7-file-menu.png)

## Opening a file

File > Open (Ctrl+O) shows the solid saved in the file at once, and makes the features again behind
it. Until that is done the title says "(making the solid)". Meanwhile you can turn and zoom the
view and look through the groups. Most other commands, a value you type, the context menu and
scripts first wait for the solid. If that takes long, a window shows how far it is. In the browser
version the drawing shows once its solid is made
([Export and import](export-import.md#while-a-file-opens-or-is-written) says more).

## The toolbar

The toolbar runs down the left side of the graphics window. Hover a button to see what it does
and its key. It has five blocks, from the top:

![The toolbar's five blocks](images/interface-2-toolbar.png)

1. **Sketch**: line segment, rectangle, circle, arc, text in a TrueType font, image, tangent arc
   at a point, cubic Bezier spline, datum point, toggle construction, split curves where they
   cross, and sketch on the selected face.
2. **Constrain**: distance, diameter or length; angle; horizontal; vertical; parallel or
   tangent; perpendicular; point on a line, curve, plane or point; symmetric; equal length,
   radius or angle; same orientation; other supplementary angle; and toggle reference dimension.
3. **New groups**: extrude, lathe, helix and revolve the active sketch; step and repeat rotating
   and translating; a sketch in a new workplane; a sketch in 3d; and link or assemble a file.
4. **Features that take a selection**: fillet and chamfer edges, shell open at faces, sweep along
   a path, loft to profiles, mirror in a plane, pattern along a path, screw thread, and hole.
5. **View and measure**: nearest isometric view, align the view to the active workplane, measure
   the selection, and section view. The measure and section buttons stay lit while they are on.

When the window is too short for two columns, the toolbar takes three. View > Show Toolbar
(Ctrl+Tab) hides and shows it.

## The property browser

### The home screen

![The home screen of the property browser](images/interface-3-home.png)

The first line (marked at the top) says where you are. "home" is a link back to this screen from
any other. After it comes the screen's place, as "home › g003-block", then the mode: "in plane:"
and the workplane's name while you draw in a workplane, or "drawing / constraining in 3d".

The icons below it show and hide things in the graphics window. A red cross on an icon means
that thing is hidden. The same switches are under View > Show. From the left:

- workplanes of inactive groups, normals, points, construction entities;
- constraints and dimensions, which cycles through all of them, dimensions only, and none;
- whether faces can be picked with the mouse;
- then the solid: shaded, its edges, its outline, its triangle mesh;
- last, how hidden lines are drawn: not at all, stippled, or as visible lines.

The home screen lists the groups in the order they are made:

- **active**: click the circle to make a group active. You draw in the active group, and the
  groups after it are left out of the model until you go back.
  Page Up and Page Down (View > Previous Group and Next Group) go through the groups one by one,
  over those left out of the model.
- **shown**: the box hides or shows the group. A "-" marks a group after the active one.
- **state**: how the group came out (the table below). Click it to see more.
- **group-name**: click it to open the group's screen. Hold the mouse over it, and the group's lines
  light up in the drawing. The arrows move the group earlier or later in the history.

The **state** column says:

| Value | Means |
|---|---|
| held | nothing in the group can move |
| 4 free | the degrees of freedom left ("999+ free" for more than 999) |
| open outline, bad outline | the sketch a solid is made from is not closed, or crosses itself. A sketch no solid is made from, as a sweep's path, may be open. The message is written in the top left of the graphics window, with a cross on the model where the problem is |
| no solid | the group's solid could not be made; its screen says why |
| broken solid | a group of a [thread](threads.md) could not be joined to the solid or cut from it |
| problem | something else is wrong with a sketch; its screen says what |
| edges lost, link problem | an edge the group works on, or something of a linked file, could not be found or read |
| redundant | two constraints say the same thing |
| can't solve | the constraints contradict each other |
| old | a group after the active one, not made again since the last change ([History](history.md#inserting-a-group)) |

When groups need attention, a line below the list counts them, with a link to the first: often the
others fail only because of it.

Below that, "show all" and "hide all" show or hide every group at once, and "only
unconstrained" shows only the groups with degrees of freedom left. The links "line styles",
"view", "preferences" and "parameters" open those screens. [The preferences](#the-preferences)
are also at Edit > Preferences.

### A group's screen

![The screen of an extrude group](images/interface-4-group.png)

A group's screen holds its settings. An extrusion's begins with what it does to the solid
before it:

- **add material** joins it on;
- **cut into the solid** takes it away;
- **intersect** keeps only what both have;
- **assemble** sets it beside the solid as a part of its own, not joined to it.

Its depth and sides follow. Two rows are folded, and **+** opens them: **looks** (appearance,
density, colour, opacity) and **advanced** (switches few drawings need). Folded, a row names what
is set in it.

**A value in a box is a field.** Click it, type a number or an expression, and press Enter. Esc
leaves it as it was. Tab takes what you typed and goes on to the next field, Shift+Tab to the one
before; a value you only pass is left alone, so a depth that is free stays free. A name in a grey
box is a button.

The first line reads "home › g003-block". The buttons on the
"GROUP" line rename or delete the group, and make it active, hide it, or move it earlier (↑)
or later (↓).

## Picking things

**Hover.** Whatever is under the pointer is drawn in yellow before you click it, or in violet in the
[light theme](#dark-and-light). A face is drawn with a dotted pattern.

![The top face hovered](images/interface-5-hover.png)

A line, a point or a dimension within 10 pixels of the pointer is hovered before the face under
it, so that thin things are easy to hit. A line or a point hidden behind the solid is not: the
face in front of it is hovered instead. To pick something behind the solid, turn the view, or
show hidden lines as visible lines (the last switch above).

Where several points lie at one place, the property browser lists them under ALSO HERE, with
the curves through that place, so that you can pick one a click can't reach
([Constraints](constraints.md#what-lies-at-a-point)).

**Click** selects what is hovered. Selected things are drawn in red, and the property browser
describes them: here a flat face, by the name a script knows it by, its normal and a point on it,
and its group. Above that it lists what can be made of an edge or a face, with the keys, as the
[context menu](#the-context-menu) does: Shell Solid Open Here, Sketch On Face, Fillet Edges. Click
an entry to do it. Each further click adds to the selection. Ctrl+click takes a thing out of it. A click on empty space, or Esc (Edit >
Unselect All), clears it, and so does "home".

![The top face selected](images/interface-6-selected.png)

**A feature that waits.** Fillet Edges, Chamfer Edges, Shell Solid, Sketch On Face, Lathe, Revolve
and Helix can be chosen before anything is selected. The graphics window then says what to click,
and the property browser lists what is picked, or why it won't do. Enter makes the feature. Those
that take one thing, such as Sketch On Face, are made by the click itself. Esc cancels.

![Fillet Edges waiting, with one edge picked](images/fillet-7-waiting.png)

**A box (marquee).** Drag from empty space to draw a box. It selects only in the active group.

- Dragged from left to right, the box is drawn in the hover colour and selects what lies
  wholly inside it. Here: the rectangle's left side and its two ends.

  ![A box dragged from left to right](images/interface-7-window-drag.png)

  ![What it selects](images/interface-8-window-result.png)

- Dragged from right to left, the box is drawn in the selection colour and selects whatever it
  crosses. The same box now takes the top and bottom sides too.

  ![The same box dragged from right to left](images/interface-9-cross-drag.png)

  ![What it selects](images/interface-10-cross-result.png)

Edit > Select All (Ctrl+A) selects everything shown in the active group. Edit > Select Edge
Chain (Ctrl+E) adds the lines and curves of the active group joined end to end with those
selected.

**Dragging.**

- Drag a point or a line to move it. What is not held follows.
- Drag a circle or the curve of an arc to change its radius, and the center to move it
  ([Arcs](drawing.md#dragging-arcs)).
- A long drag keeps the sketch the way it was drawn: an arm's elbow stays bent the same way, and
  a triangle does not turn over. Where that can't be done, the drag still moves it, and the
  group is marked "(note)" ([Constraints](constraints.md#large-edits-and-drags)).
- Drag a dimension's label to move the label.
- In an assembly, a part that moves in a mechanism is pulled along its hinges, and the parts
  joined to it move with it ([Mechanisms](mechanisms.md), experimental). Dragging a point of a
  linked part with Shift or Ctrl turns the part; a mechanism's part turns only as its hinges let
  it.
- The arrow keys move what is selected by one pixel of the view, ten with Shift, as a drag does
  (`Entity.MoveBy` in a script).
- Delete removes what is selected.

## The arrow at a group's size

The active group shows an arrow on the model with its value beside it: the depth of an extrusion,
the angle of a revolve or a helix, the radius of a fillet, the distance of a chamfer, the thickness
of a shell.

![The arrow at a fillet's radius](images/interface-10-arrow.png)

- Drag the arrow's head to change the value. The value goes in round steps, finer the closer you
  zoom in. One undo takes the whole drag back, and Esc during it puts the value back.
- Click the value to type one, or an expression. A typed value is held, as in the field on the
  group's screen.
- A drag stops where the solid can't be made, as with a radius wider than the face. The arrow turns
  red and the top left corner says why.
- A grey arrow is a value that an expression gives. It can't be dragged, which would lose the
  expression. Click the value to type another.
- When you look straight along the arrow, only a dot and the value are left. Turn the view to drag
  it.

An extruded depth that you drag stays free, and one that is held stays held at the new value. A
depth that a dimension holds has no arrow: edit the dimension.

The arrow is there while nothing else is going on. It is away while something is selected, while a
tool or a feature waits for a click, in the exploded view, and while the property browser shows
another screen. It is never in an exported picture or on a drawing sheet. To turn it off, untick
"show an arrow to drag at a group's depth, angle or size" in the preferences, under "mouse and
view".

## The context menu

A right click (without dragging) selects what is under the pointer and opens a menu of what
applies to it:

| Under the pointer | Offers, among others |
|---|---|
| an edge of the solid | Fillet Edges, Chamfer Edges, Sweep Along Edges |
| a face of the solid | Shell Solid Open Here, Select Face Edges, Sketch On Face, an Appearance submenu, Measure Selection |
| a flat face an entity makes | Mirror in This Plane too |
| a face, while a drafted extrusion is active | Draft Selected Sides |
| a face, while a sketch is active | Wrap Sketch Onto This Face |
| a cylindrical face or a circular edge | Screw Thread... |
| a dimension | Edit Value... |
| anything of a group | a Group submenu: Activate, Hide, Suppress with What Uses It, Delete Group |
| empty space | Select All |

The menu leaves out Fillet Edges and Chamfer Edges where they would refuse what is selected.

![The context menu of an edge](images/interface-8-context-menu.png)

The video right-clicks an edge of a block and chooses Fillet Edges. The edge is rounded, and
with it the edges it runs on into:

<video controls muted loop playsinline style="width:100%">
<source src="videos/context-menu.webm" type="video/webm">
<source src="videos/context-menu.mp4" type="video/mp4">
</video>

([context-menu.webm](videos/context-menu.webm), [context-menu.mp4](videos/context-menu.mp4), where the page shows no video.)

Where a line of a sketch or an extrusion lies along an edge of the solid, a click takes the
line. To pick the edge, hide the line's group: on the group's screen, clear "show entities from
this group". The block in the picture and the video has these lines hidden.

A line can lie along only part of an edge, or run on past its end, as an extrusion's line does
past a rounded corner. Its menu has no Fillet Edges, which needs a whole edge. Chamfer Edges
stays where it can cut along the line.

While you draw lines, a right click stops drawing, as Esc does. While you draw an arc or a circle, a
right click finishes it as it is shown, and Esc cancels it.

## Moving the view

| To | Do |
|---|---|
| Turn the view | Drag with the middle button, or with Shift and the right button |
| Move (pan) the view | Drag with the right button, or with Shift and the middle button |
| Turn about the line of sight | Drag with Ctrl and the middle button |
| Zoom about the pointer | Scroll the wheel; with Shift, in finer steps |
| Zoom in or out about the middle of the window | + or - (View > Zoom In, Zoom Out) |
| Fit the model in the window, beside the toolbar | F (View > Zoom To Fit) |
| Look straight at the active workplane | W (View > Align View to Workplane) |
| Snap to the nearest view along an axis | F2 (View > Nearest Ortho View) |
| Snap to the nearest isometric view | F3 (View > Nearest Isometric View) |
| Center the view at a point | Select the point, F4 (View > Center View At Point) |

The preferences have switches for the mouse, under "mouse and view":

- "use turntable mouse navigation" keeps the Z axis upright while turning. With "turntable
  navigation keeps Y upright, not Z" it is the Y axis.
- "use camera mouse navigation" turns the view the other way, as if you moved the camera instead
  of the model.
- "the wheel zooms about the middle of the window" has the wheel zoom as + and - do, wherever
  the pointer is.
- "show an arrow to drag at a group's depth, angle or size" shows
  [the arrow](#the-arrow-at-a-groups-size) on the model.

Under "drawing and dimensions", "keep the drawing tool after a shape, until Esc" is for drawing
many of one kind: when a line, a rectangle, a circle, an arc, a spline or a point is done, the next
click begins another.

"Size of all labels", under "colours and display", makes the dimensions and other labels larger or
smaller together, from 25% to 1000% of the height their styles give. So it does what the window
writes over the drawing: what a tool waits for, messages, the value at the arrow, measurements. A
text whose style gives its
height in mm is part of the drawing and keeps its size. Exported files are not changed.

Zoom To Fit fits the solid, the visible sketches and their dimensions, or only what is selected. It
gives the same view wherever the window was before. The small marks of the other constraints,
such as the two short lines of a parallel constraint, are drawn at a fixed size beside the model
and don't count. `File.Render` fits a picture from a named direction in the same way.

## The View menu

Besides the view moves above, the View menu has:

- **Show**: the switches of the property browser's icons, and reference dimensions and comments
  apart from the other constraints.
- **Show Snap Grid** (>), **Darken Inactive Solids**, **Use Perspective Projection** (`` ` ``),
  and **Show Exploded View** (\\).
- **Section View** (Ctrl+Shift+X): cut the model open ([Section view](section-view.md)).
- **Explode Parts** (Ctrl+Shift+B): draw the parts of an assembly apart
  ([Exploded view](exploded-view.md)). Show Exploded View, above, draws the active sketch's
  lines apart instead.
- **Show Drawing Sheet** and **Drawing Sheet...** ([Drawings](drawings.md)).
- **Dimension Units**: millimetres, metres, inches, or feet and inches.
- **Theme**: dark, light, or as the desktop ([below](#dark-and-light)).
- **Show Toolbar** (Ctrl+Tab), **Show Property Browser** (Tab), **Dock Property Browser**, and
  **Full Screen** (Ctrl+F11).

## The preferences

Edit > Preferences shows the program's settings in the property browser, in sections: drawing and
dimensions, mouse and view, colours and display, export, g-code, scripts and AI programs, files.
**+** beside a section opens it.

To find a setting, click **find a setting**, type a word of its name, such as "tolerance".
The settings that have it are listed under their sections. **show all** goes back.

## Dark and light

View > Theme sets the look of the whole window: the drawing, the toolbar, the property browser, the
menus, the dialogs, the script console and this guide. The choice is also in the preferences, under
"colours and display". It applies at once and is kept for the next start.

- **Dark** is the look the program starts with.
- **Light** has dark lines on a light background.

  ![The window in the light theme](images/interface-11-light.png)

- **As the Desktop** takes the look your desktop asks for, when the program starts and when you
  choose this entry. In a browser it follows the browser's setting, and changes with it.

A theme changes only what you see. A drawing saves the same file in every theme, and exported files
and pictures look the same.

In the light theme:

- The line styles, the background and the grey of a new solid are shown in colours made for a light
  background, for as long as they have the colours they came with. The Line Styles screen shows the
  colours they came with.
- A colour you set yourself, for a style, the background or a solid, is shown as you set it. If your
  background is dark, the lines are drawn as in the dark theme.
- Black is the background the program comes with, so you can't choose black for the light theme.
  Take a very dark grey instead.
- Lines can be hard to see on a solid you gave a dark colour.

## Finding a command

Edit > Find Command (Ctrl+K) opens a search in the property browser. Type words of a menu
entry's name: the entries that match are listed as you type, with their keys. Enter runs the
first one, marked "(Enter)", or click any of them. An entry that can't run now is grey, with the
reason, below those that can, and can't be chosen.

Commands also answer to other words for them: "round" finds Fillet Edges, "pocket" finds Extrude
and Hole, "array" finds the step and repeat groups.

![The search after typing "zoom"](images/interface-11-find.png)

## Undo

Edit > Undo (Ctrl+Z) takes back the last step: a line drawn, a constraint, a group made, a value
changed. Edit > Redo (Ctrl+Y or Ctrl+Shift+Z) puts it back. Edit > Regenerate All (Space) solves
and rebuilds the whole model again.

## Autosave

Every five minutes, a drawing with unsaved changes is written to a backup beside its file, with a
`~` after the name. Open the file after a crash and TeleSAPR asks whether to load the backup
instead. A drawing you have not saved yet has no file, so its backup goes to a folder of the
program's own. The next time you start TeleSAPR without naming a file, it asks what to do with it:

- **Open** opens it as a new drawing. Save it to give it a file.
- **Delete** throws it away.
- **Later** leaves it, and asks again at the next start.

Saving the drawing, or answering Don't Save, removes the backup. "autosave interval (in minutes)"
on the preferences screen changes how often it is written.

The browser version does the same, and also writes the backup when you close or reload the tab. The
backup of a tab that is still open is not offered in another. If the browser has no room for it, or
gives the page no storage, a message says so.

These pictures are made by [`scenarios/interface.scenario`](scenarios/interface.scenario), which
replays the same clicks on the program (`scripts/regen-doc-images.sh`).
