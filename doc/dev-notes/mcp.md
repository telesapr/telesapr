# The MCP server

Refreshed 2026-12-15: a try's child goes first to the out-of-memory killer, Stop stops a try all
the while, a stuck report doesn't hold the try. 2026-12-06: trying a script on a copy (built, `try_script`, protocol 9). 2026-12-04:
the same, designed. 2026-11-20: prompts, resources, export's link; the drawing changed behind
the model's back; what the evaluation found.

`telesapr-cli mcp` lets an AI model's program draw in TeleSAPR. The user's page is
`doc/guide/ai.md`; this is how it is made.

## The pieces

- `cmd/telesapr-cli/mcp.go`: the command. It speaks MCP on stdin and stdout and parses its flags
  by hand (`--socket`, `--headless`, `--lib`, `--allow`, `--unguarded`, `--record`).
- `pkg/mcpserver`: the tools (`api_help`, `get_drawing`, `run_script`, `try_script`, `measure`,
  `render`, `list_files`, `export`, `open`), the prompts (`prompts.go`) and the resources (`resources.go`)
  on the official Go SDK. It
  knows only an `agent.Backend`.
- `pkg/script/agent`: the backends. `Remote` sends each call over the socket to the window;
  `Session` runs it on an engine of its own. Also the primer (`api_help` with no name), the
  guard on files, and the socket protocol.
- `pkg/ui/agent.go`: the window's end of the socket.

`render` takes `explode`, a factor, as it takes `section`: `Session.Render` turns the exploded
view (View > Explode Parts, `View.SetExplode`) on for the one picture and puts the user's own
back after; the `Picture` that carries it is `agent.Protocol` 8 (refreshed 2026-12-01).

## The example scripts

`api_help` with `examples` lists the scripts of `examples/scripts`, a line each with the first
sentence of its comment, and with `example <name>` returns one's source and its `lib` files, after
a line on how a whole program differs from run_script's statements. The files are built into the
binary by package `examples` (`examples/embed.go`, an `embed.FS`; embed reaches only below its
package, so it sits there and not under `pkg/`), a leaf that imports nothing of the program.
`script.Help` answers both names, so the console's `help()` and `telesapr-cli repl` have them as
well; `Remote.Help` answers locally, and the socket protocol did not change. "example" and
"examples" are no package, type or menu (`TestHelpExampleNamesAreFree`), and a name with a space
is no name of Go. An unknown name gets the nearest by spelling, then by a word of the titles
(`examples.Nearest`). The list is alphabetical: the titles carry the words a model looks for
(thread, drawing, assembly), and a hand-kept grouping would rot. A script without a title line
fails `TestListHasEveryExample`.

The embedded text costs about 330 KB in each binary (`telesapr-cli` 46.13 to 46.47 MB, the
window 42.93 to 43.27 MB) and 350 KB in the browser's `.wasm`, about 90 KB gzipped. It stays in
the browser too, where the console's `help()` and the page's agent connection reach it.

## The socket protocol

The window listens on a Unix socket in a folder of the user's (`agent.SocketDir`), turned on by
Script > Allow AI Connections or `--agent`. A client sends one JSON object per line (a call: its
name, its arguments) and reads one JSON line back (the text, the images, whether it failed). Each answer carries the
drawing's revision (see above). The protocol has a version, 10 since measure's notes (9 since the try, 8 since the
revision), and the command and the window must have the same one. The messages are
in `pkg/script/agent/wire.go` (`socket_js.go` is the browser's listener, over postMessage).

## The drawing changed behind the model's back

The window is shared with the user, and with any other program connected to it: between two
calls the drawing may be drawn on, undone, re-dimensioned or replaced by another file. A tool
that reads or changes the drawing (`run_script`, `get_drawing`, `render`, `measure`, `export`,
`open`) then starts its result with a line that says so ("The drawing was changed in TeleSAPR
since your last call, by the user or another program: get_drawing shows it as it is now.", or
"Another drawing was opened ..."); `get_drawing`'s says the same without sending the model to
get_drawing. `run_script`'s structured result has `drawingChanged`. `api_help` and `list_files`
don't read the drawing and are not compared. The first call has nothing to compare with.

What was found of the candidates for "the drawing changed":

- `Sketch.Generation` counts regenerations. An activation regenerates (`groupActivate`,
  `MarkGroupDirty`), and so does a read of a group past the active one (`MakeThrough`) and a
  render with `group`: it would cry wolf at the model's own reads.
- `Sketch.Unsaved` is set by `MarkGroupDirty`, so by any activation (the file keeps which
  group is active), and a save clears it without a change. The model's `render` with `group`
  activates the group and puts the old one back; `Session.Render` then leaves a saved drawing
  saved, so that an `open` after the picture is not refused (`TestAgentReadsKeepSaved`).
- The undo stack moves at every remembered step, undo and redo, but its count stops at
  `MaxUndo`, a refused edit drops its step, and a new file or a load clears it.

So `pkg/sketch/revision.go` keeps a counter of its own, `Sketch.Revision`: `Change` moves where
a state is remembered for undo (`UndoRemember`, `UndoRememberFor` when the edit is kept), at
undo and redo, at a drag's end (`NoteChange`, since a drag remembers its state as it begins) and
at each change of a script after the first of its step (`Changing`); `Drawing` and `Change`
move where the sketch is cleared (`ClearExisting`) or replaced by one read from a file or a new
one, which takes its predecessor's revision (`Follow`, in `Application.setSketch` and
`SketchHost.adopt`). Folding steps into a script's one (`UndoDropNewest`) doesn't move it. The
revision is not saved.

Whose change it was: a call of the model's own changes the drawing too (a script, one rolled
back, `open`). Each host counts the change made inside its `Run` calls, the outermost only
(`RunChanges`, `SketchHost` and the window's `ScriptHost`); a script runs every access to the
sketch through `Run`, and the user's edits in the window come between them, on the event loop.
`agent.Session` reads the revision and that count at the start and end of a call (`track`, in
`revision.go`), and says what it found as an `agent.Seen`: the revision at the end, and `Own`,
the changes made in `Run` during a call that runs a script or opens a file (0 for a read, so a
console script of the user's running beside a read is the user's). The server remembers the
last `Seen` and compares (`Seen.Since`): someone else changed the drawing when
`Change - Own` is not the last `Change`. So a change the user makes while a long script runs is
told on that script's result, not lost in it: "before" is the revision the model last saw, and
the call's own changes are what is taken off. Several `telesapr-cli mcp` processes on one window
each keep their own last `Seen`, and each is told of the others' changes.

`Seen` rides on the call's context (`agent.WatchRevision`; the window's run, which starts on a
job's context, takes the watch with `KeepWatch`), so the eight methods of `agent.Backend` kept
their signatures and a caller that doesn't ask, as the prompts, costs nothing. Over the socket
it is the `revision` of each answer (`agent.Protocol` 8): no request of its own. The browser's
page answers through the same `Serve`, so `agent-client.js`'s `call` has it on each answer too.

Not done: a window started again in the middle of a conversation starts its revision from zero,
and one that happens to land on the last revision seen is not told apart (the drawing is then a
new one, or the file opened at start). A menu entry made of script calls (`ScriptHost.onLoop`)
used while the model's script runs is counted as the script's. Activating a group is no change,
though the model's next script then works in the group the user made active; `get_drawing` and
the status of each run name the active group.

## A load over unsaved changes

In the window `ScriptHost.Load` refuses to replace a drawing with unsaved changes for a script of
the model's, and stops the script (`refusedLoad`). yaegi runs what was deferred even so, as
`defer doc.File.Save(path)`. So
the refusal is kept in the document (`pkg/script/api/refused_load.go`): every call of package api
that writes, and `Edit.RunCommand`, asks it first. The engine gives the interpreter that replaces
a stopped one a document of its own, so the next script writes as ever.

A load can come from a goroutine of the script just as its last statement ends. The engine tells
the host of the end of every script (`ScriptHost.ScriptEnded`), off the event loop and before
`EndEval`, and `agentRun` keeps that and a stop apart under one lock: either the script is stopped
before its end, and has failed, or it has ended and the load is refused alone, at once
(`TestRefusedLoadAsScriptEnds`). Before 2026-12-22 the window waited 5 s then for an interpreter
that was done, and what the script had defined was lost.

A load refused to a goroutine that a script left running stops nothing, and nothing is kept of it:
the goroutine can still save. Telling its calls from those of later scripts, which share the
document, was tried and dropped: a call in `doc.Batch` runs on the event loop, and a refusal kept by mistake blocks the user's own
scripts. A script whose files aren't guarded can also save with `doc.Host()`, which is the host
itself (`TestGoroutineHost`) and knows of no refusal.

`ForgetChanges` in a script that fails is taken back too: the drawing has its unsaved changes
again.

What a script deferred may run after the rollback, so since 2026-12-23 it changes nothing either:
every call of package api that changes the drawing, and Undo and Redo, panics (`Doc.mustChange`),
as such a call has no error to return. The panic ends with the stopped script, whose error stays
the load's (`TestRefusedLoadChangesNothing`). Settings, the view, the selection and the active
group are left out on purpose: they are no part of the drawing, and
`defer doc.Edit.SetChordTolerance(old)` is how a script puts the user's own back. Reading a changed
link again (`ReloadChanged`, `Reload`) isn't asked about either: it takes what the files hold.

## Prompts

`pkg/mcpserver/prompts.go` offers five prompts (`draw`, `check`, `explain`, `parametrize`,
`sheet`). A prompt is got through the same `agent.Backend` as the tools, so it needs nothing of
the socket and no change of `agent.Protocol`. Its messages are all the user's: the instruction
first, then one message of text for each thing it carries, said to be what a tool gives
("The drawing, as get_drawing gives it:"), so the model's first turn holds the state and the
model needs no opening calls. `draw` carries the primer and the description, `check` the
description (and the group's, with `group`) and the measurement, `explain` the drawing as a
script, `parametrize` the description and the measurement (the volume before), `sheet` the
description and the solid's faces and edges.

What was decided:

- Carried content is plain text, not an embedded resource: every client shows text, and
  Claude Code documents nothing else in a prompt. For the same reason `explain` carries no
  picture; its text asks the model to call `render`.
- A back end that fails (no window running) does not fail the prompt: the message it would
  have filled says what could not be got and the error's sentence, and the same error again is
  said once ("could not be got either, for the same reason"). Only a cancelled request is the
  protocol's error.
- Each prompt has at most one argument, and none is required. Claude Code splits what is typed
  after the command at spaces, one word an argument, so `draw`'s `what` may come cut short or
  not at all: its text then has the model take what to draw from the user's next message, or
  ask.
- Completion (`ServerOptions.CompletionHandler`, `complete`) offers `check`'s `group` from the
  description's groups, by the start of the name or of the part after its number ("pl" finds
  `g003-plate`), and `sheet`'s `paper` from the sheets. A client that never asks loses nothing;
  no drawing to read is no completion, not an error.

Tests: `TestPromptsListed`, `TestPromptsCarryTheDrawing`, `TestPromptsWithoutTheDrawing` and
`TestPromptArgumentsComplete` (`pkg/mcpserver/prompts_test.go`) through `connect`;
`TestDescriptionsNameRealCalls` checks the calls the prompt texts name with
`agent.UnknownCalls`, which also reads `doc.Constraint("c00a").SetExpr` (a method of what a
method of `Doc` returns). `TestMCPPrompts` (`cmd/telesapr-cli`) replays
`testdata/mcp/prompts.jsonl` headless: prompts/list, prompts/get `check`, a completion; and
`TestMCPThroughSocket` gets `explain` with nothing listening.

## Resources

`pkg/mcpserver/resources.go` offers what a user attaches to a message (Claude Code's `@`
menu): `telesapr://drawing` (text/plain, `Describe`), `telesapr://drawing/script` (text/x-go,
`Describe` with `Script`), `telesapr://drawing/picture` (image/png as a blob, `Render` at its
defaults), `telesapr://help/primer` (text/markdown, `Help("")`), the template
`telesapr://drawing/group/{name}` (`Describe` with `Group`), and `telesapr://examples/<name>`
for each example script. Like the prompts, they use only the `agent.Backend` methods there are,
so the socket protocol did not change.

What was decided:

- The examples are listed resources, one each (about a hundred), not a template. Claude Code lists
  resources in its `@` menu and searches them by a word of the name or title, as
  `@telesapr:telesapr://examples/bolt`; what it does with templates and completion is not
  documented. So many entries are a lot, but the menu is searched, not read down, and each carries
  the example's title as its description. An example's contents are its script at its own
  address, then each file of its `lib` at `telesapr://examples/<name>/<path>`; those addresses
  are not resources of their own.
- A resource that can't be read is the protocol's error, carrying the back end's sentence
  ("reading telesapr://drawing: TeleSAPR isn't running, ..."); unlike a prompt, a read has no
  message to put it in. An address there isn't, an example there isn't and an empty group name
  are the SDK's resource-not-found; a group there isn't is the back end's "no group is called".
- Completion of the group template's `name` goes through the prompts' `complete`, with the
  same groups as `check`'s `group`.
- No subscriptions and no `resources/updated`: few clients act on them, and the window would
  need to send events on the socket, which it does not (ROADMAP "Parked").

## Export's link

`export` returns, after its text, a `resource_link` to the `file://` address of the file
written, with its name, MIME type (a table by extension, not the system's, which differs by
machine) and size, and as structured content `path`, `bytes` and `notWritten`. Both back ends
answer with `Session.Export`'s sentence, "wrote <absolute path>, <n> bytes" first, the path made
absolute by the program with the drawing from the directory it works in, so the window's
answer over the socket has its own directory, not the command's. `exportResult` reads the path
from that sentence (the last ", " before " bytes", so a path with a comma reads too); a sentence
not of that shape gives the text alone and no link (`TestExportResultReadsTheSentence`). The
sentence is the contract: a change to it in `pkg/script/agent` breaks `TestExportLinksTheFile`.

Tests: `TestResourcesListed`, `TestResourcesRead`, `TestResourcesNotFound`,
`TestResourcesWithoutTheDrawing`, `TestResourceTemplateCompletes` (`resources_test.go`),
`TestExportLinksTheFile` through `connect`; `TestMCPResources` (`cmd/telesapr-cli`) replays
`testdata/mcp/resources.jsonl` headless in a folder of its own, ending with an export to a
relative path linked by its absolute one.

## Headless

`mcp --headless` builds a `script.Engine` over a sketch of its own (the file named, or a new one)
and wraps it in `agent.NewSession`. What the scripts print is returned to the client, because
standard output is the protocol's. Files are guarded unless `--unguarded`.

## Trying a script on a copy

Designed 2026-12-04, built 2026-12-06, after a script cutting 15 slots through the pen cap ran for
320 s in the window. A model had no way to find out what a large edit costs, or whether its
Booleans hold, without doing it to the user's drawing. Trying it first with `telesapr-cli run` on
a saved file gave false failures, because the CLI's chord tolerance (0.1) is not the window's
(0.02 there), and it misses the changes the user has not saved.

**The tool.** `try_script {code, form, timeout_s, save_as}` (`pkg/mcpserver/try.go`) runs code on
a copy of the drawing as it is in memory, with the window's settings, and throws the copy away.
The drawing, its undo history and its revision are left alone, so the changed notice of the next
call is unaffected (`TestMCPTry`, `TestAgentTry`). It returns what `run_script` returns (output,
value, error, status, groups), and also, as `agent.Tried`:
- the wall time, the child's load (reading the copy and regenerating it) and the script's run;
- how many regenerations the script made (`Sketch.Generation`), and the five slowest groups with
  their summed times (`sketch.Timings`, as `--profile` reports them);
- soundness and volume of the solid at the active group, as `measure` gives it.

With `save_as` the copy is saved there after a script that ran to its end. The model then runs
the same code with `run_script` if the result is what it wanted. There is no "apply": replaying
the code is simpler and keeps one step of undo.

**Where it runs: a child process.** `agent.Session.Try` (`pkg/script/agent/try.go`) takes a
snapshot on the sketch's own goroutine (`Host.Run`): `tlspr.Encode` of the sketch, the file name,
the chord tolerance, `MaxSegments`, `CheckClosedContour` and the export options, and from the
engine the script library and the guard's folders. It writes the copy, `settings.json` and the
code to a temporary folder and starts
`telesapr-cli run --settings <s> --report <r> --timeout <t> [--as <file>] [--save-as <p>] copy.tlspr try.go`
with `exec.CommandContext` on a context with the time limit and a grace (`TryGrace`). Reasons, as designed:
- A script runs its changes through the window's loop (`ScriptHost.Run`), so a copy in the
  window would either queue behind the user or need a second host and engine beside the first.
- A run that loops or exhausts memory takes down only the child: on Linux the child sets its
  `oom_score_adj` to 1000 (`agent.GoFirst`), so the out-of-memory killer takes it before the
  window; elsewhere it is only likely to, being the largest process. The time limit kills the
  process: a call into the kernel can't be stopped in its middle (`Engine.stale`).
- The cost is the reload. For the cap, loading takes about 1.5 s of a 10 s run (on
  2026-12-04: 10.0 s wall in all, 8.5 s in the script). The result reports the split.

The window and `mcp --headless` run the same `Session.Try`; `consoleBackend.Try` (`pkg/ui/agent.go`)
adds the user's confirmation, refuses while a script runs in the console (the copy would be of a
drawing half changed), and shows the code after `ai try>` and a line with the time. The check is
made in one turn of the loop and the copy taken in a later one, so the console is held busy from
the check until the copy is taken (`Session.TryCopied` says when), and no console script starts
between them; Script > Stop stops the try then and after, while the console is free again
(`ScriptConsole.tries`, `TestTryCopied`, `TestAgentTryStopped`). A try that can't be made (no
`telesapr-cli` found, or in a browser) is refused before the user is asked (`Session.CanTry`). The child's
side is `Session.TryHere` (`try_child.go`), called by `run --report` (`cmd/telesapr-cli/try.go`).

**Settings the copy carries.** A `.tlspr` file does not hold the application's settings. The
snapshot writes them as `agent.Settings` JSON, and `run --settings` gives them to the application
before the file is loaded (`applySettings`), so the copy is regenerated once, at the window's
tolerance: chord tolerance, `MaxSegments`, `CheckClosedContour`, the export options, the script
library (unless `--lib` is given) and the guard (`Guarded`, `Folders`). `TELESAPR_PARALLEL` and
the rest of the environment pass through. The flag works without `--report` too, so a person can
reproduce a window run by hand.

**Links.** `run --as <original>` reads the copy with `tlspr.LoadFileAs` and `Application.LoadCopy`,
links relative to the original's folder, and sets `SaveFile` to it, so links reloaded later and
the guard's folder are the original's. `ScriptHost.Original` makes `Save` refuse that path
(`ErrSaveOverOriginal`, `TestRunAsCopy`). A new drawing has no file and the child gets no `--as`.

What was decided where the design was silent or was changed:
- The copy is `tlspr.Encode` of the sketch, not `SaveToFile`: that one rebases the links to the
  file written and regenerates first, which would change the user's sketch. Links stay relative
  to the original's folder, which is what `--as` reads them from.
- Progress comes from the child's standard output, a JSON `agent.Progress` a line
  (`agent.ProgressWriter`, read back by `progressLines`), not from standard error as designed:
  standard error keeps the command's own errors (a file that won't load), which the parent quotes
  when there is no report. What the script prints is in the report; the progress lines' output
  is kept too, so a try stopped at its time limit still says what it printed.
  The reports are passed on by a `pacer` on a goroutine of its own: one that is stuck, as on a
  socket whose other end stopped reading, is left behind `tryPatience` after the child ended
  (`TestTryReportStuck`); `exec.Cmd.Wait` waits for the copying of the output past `WaitDelay`,
  so the copying must not wait for a report.
- The time limit is 300 s by default and 3600 s at most (`DefaultTryTimeout`, `MaxTryTimeout`).
  A try stopped at it, or by the client, is a result with `timedOut` or "the try was stopped", not
  an error; a child that couldn't run or left no report is the tool's error, with its standard
  error.
- The child keeps the time limit too (`run --timeout`, a context deadline in `runTry`), so a
  window closed or killed during a try leaves no script looping: at the limit the script stops
  at its next statement and the child reports `timedOut` with what it printed
  (`TestRunReportTimeout`); a statement that runs on, or a load, is ended by the child itself
  `TryGrace` (a tenth of the limit, 1 s to 5 s) after it, and the parent kills it at twice
  that. On Linux the child also gets `SIGKILL` when the thread that started it ends
  (`Pdeathsig`, `try_process_linux.go`, the thread held until the child ends). The try's
  folder is the parent's, removed when the try returns, at its limit too; a parent killed
  outright leaves it in the temporary directory.
- The child's temporary folders (`TMPDIR`, `TMP`, `TEMP`) are inside the try's, so what it
  leaves, its guard's folder among it, is removed with the copy even when it is killed.
- The guard's folders are taken at the snapshot, the drawing's folder (`Files.Folder()`) among
  them: the copy's own folder is the temporary one, and a new drawing's is the working directory.
- A script that fails is not taken back in the child (`Session.run` without rollback): the copy
  is thrown away, so the status and groups tell of what the script left, its group in trouble
  among them, and the undo's regeneration is not counted as the script's
  (`TestRunReportFailureKept`).
- The copy is a fresh interpreter: the variables of earlier `run_script` calls are not there. The
  tool's description says so. Giving the child the session's variables would need the history of
  the session's scripts, and a script that drew something would draw it twice.
- The program is `telesapr-cli` beside the running program, or on the `PATH` (`Child`); `mcp
  --headless` gives its own executable. In a browser a try fails at once.
- `try_script` is not read-only (a script or `save_as` may write files) and is idempotent. It
  is in the instructions a client reads first, which stay under 2000 bytes.
- One try runs at a time per session (`Session.tries`); a second waits, and one whose client gives
  up while it waits is "stopped before it began". A try copies the drawing before it waits, as it
  is when the try is asked for, so that the console isn't held for the length of another try.

Tests: `TestTryRunsTheChild`, `TestTryCopied`, `TestTryStops`, `TestTryOneAtATime`, `TestTryHere`
(`pkg/script/agent`, the test binary standing in for the child), `TestRemoteTry`,
`TestTryScript`, `TestTryScriptNoCode` (`pkg/mcpserver`), `TestAgentTry` (`pkg/ui`, the window's
snapshot through the socket), `TestRunAsCopy`, `TestRunReport`, `TestRunReportLoadMessages`, `TestRunReportFailureKept`, `TestRunReportTimeout` and `TestMCPTry`
(`cmd/telesapr-cli`, which replays `testdata/mcp/try.jsonl` headless with the test binary as a
real child).

Tried by hand through a real window on 2026-12-06 (under Xvfb, `telesapr --agent`, a client on
`telesapr-cli mcp`): a pen cap of 331 groups whose chord tolerance was changed by `run_script`
and not saved, tried in 3.9 s (1.3 s loading the copy), the child seeing the new tolerance, the
copy's volume the window's (3006.01 mm³) and the file unchanged; and a model opened from a
`.tlsprz` with links two deep, whose copy found every part: opening a packed model makes its
links absolute, so `--as` needn't find them. The release packages put `telesapr-cli` beside
`telesapr` (the macOS bundle's `Contents/MacOS`, the Windows zip and installer, `make install`).
`telesapr-cli` itself does not open a `.tlsprz` (`isSketch`).

Reloading is the larger part of a try on a model of many groups (1.3 s of 1.6 s with a script
that changes nothing on the cap).

**Not done:**
- A copy made in the window's process (`Sketch.Clone` into a second `SketchHost`) would skip the
  reload. It is worth building only if the reload dominates on real models.
- Whether `run_script` should say "this took N s, try_script first next time" past some time.
- Whether the five slowest groups are enough, or the whole table belongs in a resource.

## Recorded sessions

`--record <file>` puts a reader (`recorder` in `mcp.go`) between stdin and the SDK. Each complete
line the client sends is appended to the file as it arrives, so a real session with a model is
a replay fixture of the shape of `testdata/mcp/bracket.jsonl`. It works in both modes.

`TestMCPRecorded` (`cmd/telesapr-cli/mcp_recorded_test.go`) replays every
`testdata/mcp/recorded/<name>.jsonl` headless in a temporary folder, with the files of
`<name>.files/` copied in if there is such a folder, and checks:

- every `tools/call` answer is not an error, except the ids listed in `<name>.errors` (one per
  line; a deliberate mistake of the model's);
- after the replay, `get_drawing` and `measure` give what `<name>.want` holds: the groups, and
  the measure's soundness, `Volume:` and `Extent:` lines. `TELESAPR_REGEN_GOLDEN=1` writes it.

To keep a session: record it, remove calls that save or export to an absolute path (a fixture
must not hold one; a relative path lands in the temporary folder), list the ids of the calls that
fail in `.errors`, and generate `.want` and read it before committing.

Besides `plate`, the sessions there are the six tasks of the evaluation of 2026-11-20, each done
by a model that knew only what the server told it, kept with their failed calls: `plate-holes`,
`hex-bolt` (a thread by `ThreadOnFace`), `l-bracket` (fillet and holes on a face),
`lengthen-angle` (a converted example, one dimension made 20 % longer), `plate-drawing` (a sheet
with two views and dimensions, exported as SVG) and `mend-broken` (a rectangle with a conflicting
and a redundant dimension, mended to 0 DOF). Refreshed 2026-11-20.

## What the evaluation of 2026-11-20 found and what was changed

Over the six tasks all ended right, but 9 `run_script` calls and 3 `api_help` calls failed, nearly
all from faults in the texts the server gives. By class, for the next evaluation to compare:

- A call of two results shown as one value (5 scripts, one in every task that made a solid): the
  primer showed `a.Bounds()` alone on a line, and models wrote `fmt.Println("...", a.Bounds())`.
  The primer shows `lo, hi := a.Bounds()` and `src, notes := doc.Script()`; `TestPrimerChecks`
  prints each line of the checks as a value, so a call of several results shown so fails it.
- Help without a struct's fields (3 help calls, in the thread task): `ThreadOptions` listed bare
  field names, `ThreadOptions.Length` found nothing. gendoc writes the fields of package api's
  and check's structs with their comments into `docs.json.gz` (`-fields`; 827 to 863 KB, where every
  package's would have added a sixth); help lists them with their types and first sentences, and
  `Type.Field` gives the whole comment, then a method of another package's type of that name.
- Stale or internal words in doc comments (2 models puzzled, no call failed by itself):
  `SetDrawing`, `AddDrawingDimension`, roadmap numbers, `Drawing.Export` "needs the
  application", `Features.Extrude`'s depth. Mended, and `TestAPICommentsNameRealCalls`
  (`pkg/script`) checks that every CamelCase and `Type.Name` in package api's comments exists;
  it found `LinkInfo`, `LinkProblem`, `SetParameter`, `ShowAsRadius` and `PointOfRayCasting` too.
  A listing ends "Help for "X.Method" says more", right for the console and for api_help.
- What the interpreter lacked (1 script): `min`. It has it since yaegi v2.
- An edge name without its ordinal (1 script): `Solid.Edge` now names the edges between the
  name's faces, or of either face, and points at `get_drawing` with solid and `EdgeAt(point)`.
- Of the rest, the recorded sessions hold two `run_script` calls sent with no code at all
  (`hex-bolt` 23 and 24), a slip of the client's, which no text can mend. From the models'
  remarks: render's and the
  primer's texts say which way each view looks and the workplanes' normals, how to see the sheet
  (`doc.Drawing.Show(true)`, view "window"), that export's .svg is the model's view and not the
  sheet, that the script of `get_drawing` names its variables its own way; and the description
  of a sketch that doesn't solve names the constraints at odds (`Group.Conflicts`, read from the
  last solve) and whether redundant ones are allowed.

The recorded `hex-bolt` session's three help calls on fields now succeed and left its `.errors`.

This is the model-free half of the parked `make ai-eval` (ROADMAP "Parked"): it checks that what
a model once did still works, not what a model does now.
