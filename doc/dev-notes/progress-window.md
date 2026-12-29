# The progress window

Refreshed 2026-12-28: a file opened shows its own solid while the model's are made.

Opening a file, saving one and exporting one show a window with a line of text and a bar, from
when the dialogs that chose the file have closed until the work ends. `pkg/ui/progress.go` starts
it (`withProgress`, around `Application.Load`, `SaveToChosenFile`, the File > Export entries,
Import and the drawing's export) and feeds it: a phase ("Reading", "Writing") with no fraction, and the group a
regeneration begins (`appHooks.Regenerating`) with its fraction. The platforms show it through
`platform.ProgressShower`; headless records it (`headless.Progress`), the browser shows it in
its busy box (`browser.md`).

## The desktop window (`pkg/platform/tkgui/progress.go`)

The work keeps the loop's goroutine, so the window only repaints when the work lets the loop run.
`Update` does so every 100 ms, for 5 ms, in takigo's nested loop, as a modal dialog does; showing
the window runs it until the window is mapped (300 ms at most) and 30 ms more.

- A nested loop runs everything that is queued, and the model is half made: the application's
  timers (the refresh, the autosave), the work posted to the loop (`PostToLoop`, scripts from AI
  programs), a window's close and its renders are held (`Platform.runOrHold`) and run in order
  once the window closes. A held timer that is started again fires once (`Timer.gen`).
- Input: a local grab on the window and the focus, as a dialog takes; a busy cover over every
  toplevel of the program on screen (the main window, the property browser, the console) and the
  window's own cursor give the watch. The window manager's close button does nothing.
- Its size is fixed, so that it doesn't jump with its text, and made from the label's font (56
  characters by two lines, the text wrapped): a size in pixels cut the text off on a desktop
  with a large font (2026-11-16).
- A dialog the work asks (a missing linked file, a warning) hides the window while it runs
  (`progressAside`, called by every `RunModal`) and shows it again.
- Renders are held only from when `ShowProgress` returns: before, the model is still whole, and
  the GL windows render once so that a copy of their frame is kept (`canvas.presentGL`). A GL
  window has no frame to copy back on an exposure; without the copy, what a closed dialog
  covered stayed white for the whole of the work. The software renderer keeps its frame anyway.
- Closing runs the loop once more before releasing what was held: the held refresh regenerates
  and took 1.2 s before the uncovered part of the main window was painted.
- A window raised while it is up, as the main window is when it is first mapped during an open
  from the command line, puts the progress window back over it (`Window.present`).

## Work that can be stopped

Show Interfering Parts and the gap and wall checks of Clearance and Walls (`withStop`, `pkg/ui/progress.go`). The window has a Stop
button (`platform.StoppableProgressShower`), and the work runs on a goroutine of its own, so that
the loop's is free to take the press: it waits for the work and updates the window every 20 ms.
The work only reads the model, and the window holds everything else that would come into it, as
above. The window goes up before the work starts, so that the last GL render is over by then.

Stop ends the context of `Sketch.InterferencesContext` (`pkg/sketch/interference_stop.go`). Looking
at it between two pairs of parts is not enough, since one Boolean of two threads takes most of the
time: the parts' shells carry a stop (`srf.SShell.StopBy`), called in the loops of the Booleans and
the meshes. Unlike a pace (`PaceBy`) it leaves them running on all the processors. It ends them by
panicking, recovered in `untilDone`: the loops are many calls deep and have no result to say it
in. On an M9x0.75 screw in its nut (0.5 to 0.7 s at chord tolerances of 0.02 to 0.3 %) the check
ended at most 0.13 s after its time was up, over 40 moments spread through it. The witness that
measures a piece's surfaces after the meshes (`piece.surfaces`, `interference_witness.go`) takes
its part from the piece's shell with that shell's stop (`srf.SShell.Stop`), or measuring a
thread's mesh stray ran on after Stop (`TestPieceSurfacesStopped`).

The clearance and wall checks (`pkg/sketch/clearance_stop.go`) follow the same pattern. Their parts
carry the stop too: the shell's, for the triangulation, and a `clearancePart.stop` that the search
for the nearest points of two meshes (`srf.NewMeshTreeBy`, looked at every 64 pairs of leaves and
while a tree is built), the following of points onto surfaces (`follow`), the solids' separation
and the wall rays call. Measured on a screw with two nuts, the stop costs nothing beyond the noise of a shared machine (a
context that is never done sets none); a time limit ended each check 1 to 4 ms after it, in the middle of the
check. A stopped wall check keeps the points it had measured, as measured on the mesh; the window
shows none of them, since the thinnest of them is not the model's.

The browser has one thread, which can't take a click meanwhile: the check there runs to its end.

## Not done

- Nothing repaints while a single step runs long: reading the links of a large assembly (about
  2 s for 50 linked parts), one group's Boolean, writing the file. `sketch.KernelPacer` would
  pace inside a Boolean, but paced loops run in order, so the desktop does not use it.
- A regeneration that makes two passes over the groups fills the bar twice.
- No Stop button on these: the work has no way to stop between its steps except a regeneration's
  `Cancel`, and stopping an open half way leaves no model.
- The autosave shows no window: it comes from a timer while the user works, and a window that
  took their input every few minutes would be worse than the pause. A script's `File.Save` shows
  none either.
- A file whose own solid can be shown (`pkg/ui/opened.go`) has the window up only while it is read and
  its groups solved; it comes back, with no fraction, for a command that has to wait for the solids.
- Linking a part and the bill of materials and trace CSVs show no window.
