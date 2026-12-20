package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
)

// ScriptConsole is the application's console for scripts: the window
// where Go is typed a line at a time and run on the sketch, and where
// script files show what they print. Each line, or file, runs on a
// goroutine of its own and reaches the sketch through the event loop,
// so the windows stay alive under a script that takes long; one runs
// at a time.
type ScriptConsole struct {
	ss     *Application
	window platform.Console
	poster platform.LoopPoster
	engine *script.Engine

	// busy is whether something runs, and cancel stops it.
	busy   bool
	cancel context.CancelFunc
	// tries stop the tries of a program's scripts on copies of the
	// drawing that run, by the order they began in; once a try has its
	// copy, the console is not busy.
	tries   map[int]context.CancelFunc
	lastTry int

	// session runs the scripts of a program that draws by writing
	// them, in the console's engine; capture keeps what such a script
	// writes, to return it to the program.
	session *agent.Session
	capture *agent.Capture

	// history is what was typed in the console, kept in the file
	// ScriptHistory names; greeted is whether the console has shown
	// help(), which it does when first shown.
	history *script.History
	greeted bool

	// guarded is the session an AI program's scripts run in while
	// their files are guarded (AgentGuarded), made when first needed;
	// guardDone removes its temporary folder.
	guarded   *agent.Session
	guardDone func()
}

const (
	consolePrompt     = ">>> "
	consoleContPrompt = "... "
)

// Console is the application's console for scripts, made when first
// asked for. Its window is nil on a platform without consoles.
func (ss *Application) Console() *ScriptConsole {
	if ss.console != nil {
		return ss.console
	}
	c := &ScriptConsole{ss: ss, capture: &agent.Capture{}}
	ss.console = c
	c.poster, _ = ss.Platform.(platform.LoopPoster)
	if host, ok := ss.Platform.(platform.ConsoleHost); ok {
		c.window = host.CreateConsole(ss.GW.window)
		ev := c.window.Events()
		ev.OnSubmit = c.entered
		ev.OnInterrupt = c.Stop
		ev.OnClose = func() { c.SetVisible(false) }
		ev.IsUnfinished = c.unfinished
		ev.OnComplete = c.complete
		c.window.ThawPosition(ss.Settings, "ScriptConsole")
		c.window.SetPrompt(consolePrompt)
		var err error
		if c.history, err = script.LoadHistory(ss.ScriptHistory); err != nil {
			c.print(platform.ConsoleError, err.Error()+"\n")
		}
		c.window.SetHistory(c.history.Entries())
	}
	return c
}

// entered takes what the user entered in the console's window: it is
// kept in the history, and run.
func (c *ScriptConsole) entered(text string) {
	if err := c.history.Add(text); err != nil {
		c.print(platform.ConsoleError, err.Error()+"\n")
	}
	c.Submit(text)
}

// unfinished reports whether what is typed in the console stops in the
// middle of a statement, after what was entered before it.
func (c *ScriptConsole) unfinished(text string) bool {
	if c.busy || c.ensureEngine() != nil {
		return false
	}
	return c.engine.Unfinished(text)
}

// complete is what the name before the cursor can be completed to.
func (c *ScriptConsole) complete(text string, cursor int) (int, []string) {
	if c.busy || c.ensureEngine() != nil {
		return 0, nil
	}
	return c.engine.Complete(text, cursor)
}

// greet runs help() when the console is first shown, as if it had
// been typed, so that it starts by saying what can be done in it. A
// console shown to run a file, or while a script runs, keeps to what
// that prints, and greets when next shown.
func (c *ScriptConsole) greet() {
	if c.greeted || c.busy {
		return
	}
	c.greeted = true
	c.print(platform.ConsoleInput, consolePrompt+"help()\n")
	c.Submit("help()")
}

// consoleWriter shows what is written to it in the console; a script
// writes from its own goroutine.
type consoleWriter struct {
	c    *ScriptConsole
	kind platform.ConsoleKind
}

func (w consoleWriter) Write(p []byte) (int, error) {
	_, _ = w.c.capture.Write(p)
	text := string(p)
	w.c.onLoop(func() { w.c.print(w.kind, text) })
	return len(p), nil
}

// onLoop runs fn on the event loop's goroutine, later if there is a
// loop and now if not.
func (c *ScriptConsole) onLoop(fn func()) {
	if c.poster != nil {
		c.poster.PostToLoop(fn)
		return
	}
	fn()
}

func (c *ScriptConsole) print(kind platform.ConsoleKind, text string) {
	if c.window != nil {
		c.window.Print(kind, text)
	}
}

// options are what scripts of the console run with; args is a script
// file's os.Args.
func (c *ScriptConsole) options(args []string) script.Options {
	host := c.ss.ScriptHost()
	host.Messages = consoleWriter{c, platform.ConsoleInfo}
	return script.Options{
		Host:    host,
		Stdout:  consoleWriter{c, platform.ConsoleOutput},
		Stderr:  consoleWriter{c, platform.ConsoleError},
		Notices: consoleWriter{c, platform.ConsoleInfo},
		Args:    args,
		Library: c.ss.scriptLibrary(),
	}
}

// scriptLibrary is the folder scripts import packages of their own
// from: the setting's, or the default one.
func (ss *Application) scriptLibrary() string {
	if ss.ScriptLibrary != "" {
		return ss.ScriptLibrary
	}
	return script.DefaultLibrary()
}

// SetScriptLibrary sets the folder scripts import packages of their
// own from, "" for the default one. The console's interpreter reads a
// package it imports or uses next from there.
func (ss *Application) SetScriptLibrary(dir string) {
	ss.ScriptLibrary = dir
	if c := ss.console; c != nil {
		if c.engine != nil {
			c.engine.SetLibrary(ss.scriptLibrary())
		}
		// The guarded session reads the library it was made with.
		c.dropAgentSession()
	}
}

// SetAgentFiles sets whether an AI program's scripts are kept to the
// document's folder and folders, and what those are. A script of
// theirs that is defined goes with the session it was in.
func (ss *Application) SetAgentFiles(guarded bool, folders []string) {
	ss.AgentGuarded, ss.AgentFolders = guarded, folders
	if c := ss.console; c != nil && !c.busy {
		c.dropAgentSession()
	}
}

// Visible reports whether the console's window is shown.
func (c *ScriptConsole) Visible() bool {
	return c.window != nil && c.window.IsVisible()
}

// SetVisible shows or hides the console's window; shown for the first
// time, it runs help().
func (c *ScriptConsole) SetVisible(visible bool) {
	c.show(visible)
	if visible {
		c.greet()
	}
}

// show shows or hides the console's window.
func (c *ScriptConsole) show(visible bool) {
	if c.window == nil {
		if visible {
			c.ss.Error("There is no script console on this platform.")
		}
		return
	}
	c.window.SetVisible(visible)
	if visible {
		c.window.Focus()
	}
	if item := c.ss.GW.scriptConsoleMenuItem; item != nil {
		item.SetActive(visible)
	}
}

// Busy reports whether a script is running.
func (c *ScriptConsole) Busy() bool { return c.busy }

// setBusy has the console busy with what cancel stops, or with nothing
// for nil, its window and the menus told.
func (c *ScriptConsole) setBusy(cancel context.CancelFunc) {
	c.busy, c.cancel = cancel != nil, cancel
	if c.window != nil {
		c.window.SetBusy(c.busy)
	}
	c.ss.GW.refreshEnabled()
}

// Trying reports whether a program's script is being tried on a copy
// of the drawing, which Stop stops.
func (c *ScriptConsole) Trying() bool { return len(c.tries) > 0 }

// addTry keeps the stop of a try that begins, and returns its key.
func (c *ScriptConsole) addTry(cancel context.CancelFunc) int {
	if c.tries == nil {
		c.tries = map[int]context.CancelFunc{}
	}
	c.lastTry++
	c.tries[c.lastTry] = cancel
	c.ss.GW.refreshEnabled()
	return c.lastTry
}

// endTry forgets the try of key k, which is over.
func (c *ScriptConsole) endTry(k int) {
	delete(c.tries, k)
	c.ss.GW.refreshEnabled()
}

// start runs job as the console's script, on its own goroutine if
// there is an event loop to keep alive; job returns what is to be
// done on the loop when it is over, such as showing its result. It
// refuses if a script already runs.
func (c *ScriptConsole) start(job func(ctx context.Context) (done func())) {
	if c.busy {
		c.print(platform.ConsoleInfo, "A script is running; stop it first.\n")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.setBusy(cancel)
	run := func() {
		done := job(ctx)
		c.onLoop(func() {
			if done != nil {
				done()
			}
			cancel()
			c.setBusy(nil)
		})
	}
	if c.poster != nil {
		go run()
	} else {
		run()
	}
}

// showError shows the error of a script, if it is one to show.
func (c *ScriptConsole) showError(err error) {
	var exit script.Exit
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		c.print(platform.ConsoleInfo, "Stopped.\n")
	case errors.As(err, &exit):
		// A script that exits has ended; the application goes on.
		c.print(platform.ConsoleInfo, exit.Error()+"\n")
	default:
		c.print(platform.ConsoleError, "error: "+err.Error()+"\n")
	}
}

// ensureEngine makes the console's interpreter when it is first
// needed.
func (c *ScriptConsole) ensureEngine() error {
	if c.engine != nil {
		return nil
	}
	e, err := script.New(c.options(nil))
	if err != nil {
		return err
	}
	c.engine = e
	c.session = agent.NewSession(e, c.capture)
	return nil
}

// agentSession is the session an AI program's scripts run in: while
// their files are guarded, one of their own, whose engine is guarded,
// and otherwise the console's. Either prints in the console.
func (c *ScriptConsole) agentSession() (*agent.Session, error) {
	ss := c.ss
	if !ss.AgentGuarded {
		if err := c.ensureEngine(); err != nil {
			return nil, err
		}
		return c.session, nil
	}
	if c.guarded != nil {
		return c.guarded, nil
	}
	files, done, err := agent.GuardFiles(ss.ScriptHost().Folder, ss.AgentFolders, ss.scriptLibrary())
	if err != nil {
		return nil, err
	}
	opts := c.options(nil)
	opts.Host = agentHost{ss.ScriptHost()}
	opts.Files = files
	e, err := script.New(opts)
	if err != nil {
		done()
		return nil, err
	}
	c.guarded, c.guardDone = agent.NewSession(e, c.capture), done
	return c.guarded, nil
}

// dropAgentSession forgets the guarded session, so that the next is
// made with the settings as they are now.
func (c *ScriptConsole) dropAgentSession() {
	if c.guardDone != nil {
		c.guardDone()
	}
	c.guarded, c.guardDone = nil, nil
}

// Submit takes what was entered in the console, one line or several:
// each line is run once it, with the lines before it, makes something
// complete, and the first error stops the rest.
func (c *ScriptConsole) Submit(text string) {
	if err := c.ensureEngine(); err != nil {
		c.showError(err)
		return
	}
	c.start(func(ctx context.Context) func() {
		more := false
		for line := range strings.SplitSeq(text, "\n") {
			shown, m, err := c.engine.Feed(ctx, line)
			more = m
			// Shown now, in its place among what the script prints.
			c.onLoop(func() {
				if shown != "" {
					c.print(platform.ConsoleValue, shown+"\n")
				}
				c.showError(err)
			})
			if err != nil {
				break
			}
		}
		return func() {
			if c.window == nil {
				return
			}
			if more {
				c.window.SetPrompt(consoleContPrompt)
			} else {
				c.window.SetPrompt(consolePrompt)
			}
		}
	})
}

// RunFile runs a script file with arguments; what it prints shows in
// the console, which it shows. A file is a program of its own: it doesn't see what
// was typed in the console, nor the console what it defines. A script
// that declares a form (api.Form) asks for its values first, and
// doesn't run if that is cancelled.
func (c *ScriptConsole) RunFile(path string, args ...string) {
	if c.busy {
		c.print(platform.ConsoleInfo, "A script is running; stop it first.\n")
		return
	}
	form, ok := c.ss.askScriptForm(path)
	if !ok {
		return
	}
	c.show(true)
	c.print(platform.ConsoleInput, "run "+strings.Join(append([]string{path}, args...), " ")+"\n")
	opts := c.options(append([]string{path}, args...))
	opts.Form = form
	c.start(func(ctx context.Context) func() {
		err := script.RunFile(ctx, opts, path)
		return func() {
			c.showError(err)
			if err == nil {
				c.print(platform.ConsoleInfo, filepath.Base(path)+" done.\n")
			}
		}
	})
}

// Stop stops the script that runs, at its next statement, or else the
// tries of a program's scripts on copies of the drawing; with none
// running it drops the statement that is half typed.
func (c *ScriptConsole) Stop() {
	switch {
	case c.busy:
		c.cancel()
	case c.Trying():
		for _, cancel := range c.tries {
			cancel()
		}
	case c.engine != nil && c.engine.Pending():
		c.engine.Reset()
		c.print(platform.ConsoleInfo, "Dropped.\n")
		if c.window != nil {
			c.window.SetPrompt(consolePrompt)
		}
	}
}

// MenuScript runs a command of the Script menu.
func (ss *Application) MenuScript(id Command) {
	c := ss.Console()
	switch id {
	case cmdScriptConsole:
		c.SetVisible(!c.Visible())

	case cmdScriptRun:
		dialog := ss.Platform.CreateOpenFileDialog(ss.GW.window)
		dialog.AddFilters(platform.ScriptFileFilters)
		dialog.ThawChoices(ss.Settings, "Script")
		if !dialog.RunModal() {
			break
		}
		dialog.FreezeChoices(ss.Settings, "Script")
		c.RunFile(dialog.Filename())

	case cmdScriptStop:
		c.Stop()

	case cmdScriptAgent:
		allow := !ss.AgentListening()
		if err := ss.AllowAgent(allow); err != nil {
			ss.Error("AI connections can't be allowed: %v", err)
			break
		}
		ss.AgentAllowed = allow
		core.FreezeBool(ss.Settings, "AgentAllowed", allow)

	default:
		panic("ui: unexpected menu ID")
	}
}
