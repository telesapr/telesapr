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
