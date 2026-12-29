# The property browser and what the canvas says

Refreshed 2026-12-28.

How the text screens are laid out and what was decided when they were gone over in December 2026.
The screens themselves are described in `doc/guide/interface.md`.

- **Rows wrap where they are printed.** `textWindow.Printf` collects a line's characters and
  `layOut` (`pkg/ui/textwrap.go`) breaks it to the window's width: at a wide gap first, else at a
  space, never in a link that fits on a row, nor between a box and its label. What runs on is
  indented by two. The header is one row, since the icons are painted under it, and ends in an
  ellipsis. A screen therefore prints whole lines and wraps nothing itself. An edit box is
  placed by the column the value was printed at; `cellShown` says where that is shown.
- **Scripts read lines as printed.** `click-tw` joins the rows a line runs on into, so the
  scenarios do not depend on the width (`pkg/ui/uiscript_click_test.go`).
- **Fields** (`pkg/ui/fields.go`). A value that can be typed is printed `%{value%}` with its link
  after it and `%;` where the link ends, so the arguments stand in the order they are read. The
  editor opens over the field's own cells, not at the column a screen passes to
  `ShowEditControl`, which is only for editors that no field opened. A field is known from one
  drawing to the next by what its link calls (`fieldRef`), since its row moves when a value adds
  rows. `TestEveryFieldOpensTheEditor` clicks each one on every fixture's screens.
- **Tab** goes through the fields and commits only a text that was changed: committing a depth
  holds it, and passing one must not. Enter commits always, as before.
- **Buttons** are links whose text is in square brackets. The box is painted and the brackets are
  not; the row keeps them, so scripts and goldens read `[duplicate]`. "[change]" is left where a
  click takes the selection, not a text.
- **One list of actions for a selection** (`pkg/ui/selectionactions.go`), which the context menu
  and the selection's screen both show. An entry added there is in both, and
  `TestEveryWindowActionHasAScriptCall` reads it from there.
- **Docked or floating** (`pkg/ui/dock.go`, `pkg/platform/tkgui/dock.go`, 2026-12-28). Docked is the
  default, also for a configuration from before there was a choice: its main window is widened once
  to have room for both. The platform's part is one call, `platform.Docker.SetDocked`, on the main
  window. takigo can't move a widget to another parent, so the drawing area, the scrollbar and the
  editor are made anew in their new place, and the application makes the renderer anew; what is
  shown, an edit begun and the scroll position stay. Each place keeps its own size in the settings
  (`TextWindow_DockedWidth` beside `TextWindow_Left` to `_Height`).
  - The panel is packed before the drawing in the main window, with a frame as divider. takigo's
    `panedwindow` was not used: it does not unmap a pane it lets go, asks for the panes' own sizes
    again when one changes, and its panes must be its children, so the drawing would have to be
    made anew too.
  - The packer resizes a toplevel to its content until the user gives it a size, so the main
    window's size is pinned before the panel is shown or hidden (`Window.keepSize`).
  - Each half draws with its own renderer: with OpenGL, two contexts on two child windows of one
    toplevel. A context is freed before its window is destroyed (`TestGLDockedWindows`).
  - The width the user dragged to is kept while a narrow window shows less of it. The least widths
    are 360 pixels for the drawing and 240 for the panel, and below both they share.
  - Keys go to the half last clicked, and both hand them to the same handler. A key it takes is
    marked handled, or takigo's Tab would move on to the other half.
  - A docked property browser has no title, so "(making the solid; Esc stops)" is in the main
    window's, without "Esc stops" for a file just opened.
  - The browser's page has one place for it, a side column, so `pkg/platform/web` is no `Docker` and
    the menu has no such entry there.
- **Folds** (`pkg/ui/groupfolds.go`) are how the window is looked at, not part of the model or the
  settings. A folded row names what is set in it, so nothing set is out of sight.
- **The state of a group** is one function, `groupState` (`pkg/ui/groupstate.go`), in words.
  "old" stays as short as it is because the guide, `Group.Old` and the agent's status use it.
- **The preferences** (`pkg/ui/preferences.go`) are a table of rows with a section and the words
  each is found by. A new setting goes in the section it belongs to, and is found by itself.
- **Features that wait** (`pkg/ui/waiting.go`) are a table of the check each one's selection has to
  pass, which is the one its `New…` function makes in `pkg/sketch`. A suitable selection makes the
  feature at once, as before, so scripts and habits hold. Where no selection would do, as with no
  solid, the message box stays. The state is not a `pending` operation, since those stop edges and
  faces from being hovered.
- **Searches list as they are typed.** The platforms report the editor's text through
  `WindowEvents.OnEditing`, and Enter through `OnEditingDone`. A command runs only from a list that
  was seen: Enter on a text that was not listed lists it.
- **The canvas** says what a tool waits for and how an empty drawing begins
  (`status_message.go`, `starthint.go`), in the top left corner, where status messages go. An
  exported picture has neither.
- **The handle of the active group's measure** (`pkg/ui/handle.go`, `handle_drag.go`,
  `handle_draw.go`). `Sketch.MeasurePlaces` says where on the solid a value of the measure is, as
  a function of the value; the window draws an arrow there and turns the pointer's place back into
  a value (`measureNear`). `Sketch.DragMeasure` sets it.
  - It is painted in `Paint`, after the screenshot is taken, and not in `Draw`, so pictures,
    exports, thumbnails and `testdata/draw` don't have it.
  - The arrow's head wins over what is under it. The value's box gives way to a point, an edge or
    a dimension within 3 pixels, but not to a face, or over a solid it could never be clicked. The
    shaft gives way to anything.
  - A drag never drops an expression, and leaves a free depth free and a held one held. Typing
    goes through `setGroupText`, as the value's field does.
  - A value the kernel refuses is put back to the last that made a solid (`judgeHandle`), also
    where the solids are made off the thread; the job of a refused value is thrown away.
  - A threads group has no handle.
