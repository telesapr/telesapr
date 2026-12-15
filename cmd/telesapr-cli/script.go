package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/ui"
)

// This file is the tool's scripting: running Go scripts on a sketch.

const scriptUsage = `
Scripting commands:
    run [--lib <dir>] [--set <field>=<value>...] [<sketch.tlspr>] <script.go> [<argument>...]
        Runs a Go script on the sketch, or on a new sketch if none is given.
        The script is a program, with "package main" and a main function, or
        just statements. The arguments are the script's os.Args[1:]. Nothing
        is saved unless the script does it. --set gives a field of the form
        the script declares (api.Form) a value, as the window's dialog does. A
        length is in mm, whatever the sketch's unit is, or in the unit after
        the number (mm, cm, m, in, ft), as --set width=1.5in; an angle is in
        degrees. A value the field doesn't take is an error, and nothing runs.
    run [--settings <file.json>] [--as <original.tlspr>] [--report <file.json>
        [--save-as <file.tlspr>] [--timeout <time>]] <sketch.tlspr> <script.go>
        What the window's AI connection runs to try a script on a copy of the
        drawing (the MCP tool try_script), and a way to run a script as the
        window would. --settings gives the window's settings, as JSON: the
        chord tolerance, the most segments of a curve, the check of closed
        loops, the export settings, the script library and the guard of the
        script's files. --as reads <sketch.tlspr> as a copy of
        <original.tlspr>: its links are found from the original's folder, and
        a save over the original is refused. --report runs the script as the
        AI connection's run_script does, but keeps what a script that fails
        changed, prints how far it is as a line of JSON at a time, and writes
        what came of it to <file.json>: the script's output and status, the
        time it took to load and to run, the regenerations, the slowest
        groups and the solid. --save-as saves the copy there after a script
        that ran to its end. --timeout stops the script after so long (30s,
        5m) and reports that it was stopped.
    repl [--lib <dir>] [<sketch.tlspr>]
        Reads Go statements and expressions from standard input and runs each
        on the sketch, printing the values of the expressions. At a terminal it
        starts with help(), and lines are edited with readline's keys: Tab
        completes a name, Up and Control+R bring back what was entered, kept
        in telesapr/script_history in the user's configuration directory as
        the window's console keeps it, and Return on a statement that isn't
        finished goes on to another line.
    eval [--lib <dir>] [<sketch.tlspr>] <code> [<code>...]
        Runs each <code> as a line given to repl. It exits with status 3 if
        one of them failed.

    --lib <dir> is the script library: a script's import "gears" reads the
    package in <dir>/gears. Without it the library is
    telesapr/library in the user's configuration directory, as in the
    window.

    A script works on the sketch through the package
    github.com/telesapr/telesapr/pkg/script/api, whose Current function
    gives the sketch as a document. In repl and eval, and in a script given as
    statements, the document is "doc" and the package's names need no prefix:
        doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0)).Length()
`

// Exit statuses of the scripting commands.
const (
	exitOK = iota
	exitUsage
	exitLoad
	exitScript
)

func isScriptCommand(cmd string) bool {
	return cmd == "run" || cmd == "repl" || cmd == "eval"
}

// isSketch reports whether a command-line argument names a sketch
// file rather than a script. A SolveSpace model counts, so that loading
// it says it must be converted first.
func isSketch(arg string) bool {
	ext := filepath.Ext(arg)
	return strings.EqualFold(ext, ".tlspr") || strings.EqualFold(ext, ".slvs")
}

// scriptSession is a session for scripts, with file loaded if one is
// named: what the application says goes to stderr.
func scriptSession(file string, stderr io.Writer) (api.Host, error) {
	host, err := copySession(file, "", nil, stderr)
	if err != nil {
		return nil, err
	}
	return host, nil
}

// copySession is scriptSession with the application given set first, if
// it is not nil, so that file is regenerated with it once; and, if as
// is not "", with file read as a copy of as (run --as): its links and
// the scripts' relative paths are taken from as's folder, and a save
// over as is refused.
func copySession(file, as string, set *agent.Settings, stderr io.Writer) (*ui.ScriptHost, error) {
	s := newSession(stderr)
	host := s.ss.ScriptHost()
	host.Messages = stderr
	if set != nil {
		applySettings(host, set)
	}
	if file == "" {
		return host, nil
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		abs = file
	}
	from := abs
	if as != "" {
		if from, err = filepath.Abs(as); err != nil {
			from = as
		}
		host.Original = from
	}
	s.ss.SaveFile = from
	if err := s.ss.LoadCopy(abs, from); err != nil {
		return nil, fmt.Errorf("cannot load '%s': %w", file, err)
	}
	s.ss.AfterNewFile()
	return host, nil
}

// runScript performs the scripting command args[1], and returns the
// tool's exit status.
func runScript(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest := args[2:]
	library, libraryGiven := script.DefaultLibrary(), false
	var (
		form map[string]string
		cf   copyFlags
	)
	for len(rest) > 0 && (rest[0] == "--lib" || rest[0] == "--set" || cf.takes(rest[0])) {
		switch {
		case rest[0] == "--lib" && len(rest) < 2:
			fmt.Fprintln(stderr, "--lib needs the library's folder.")
			return exitUsage
		case rest[0] == "--lib":
			library, libraryGiven = rest[1], true
		case rest[0] != "--set" && args[1] != "run":
			fmt.Fprintf(stderr, "%s is for run: it tries a script on a copy of a drawing.\n", rest[0])
			return exitUsage
		case rest[0] == "--timeout" && len(rest) < 2:
			fmt.Fprintln(stderr, "--timeout needs a time, as 30s or 5m.")
			return exitUsage
		case rest[0] != "--set" && len(rest) < 2:
			fmt.Fprintf(stderr, "%s needs a file.\n", rest[0])
			return exitUsage
		case rest[0] != "--set":
			if err := cf.set(rest[0], rest[1]); err != nil {
				fmt.Fprintf(stderr, "%s.\n", capitalized(err.Error()))
				return exitUsage
			}
		case args[1] != "run":
			fmt.Fprintln(stderr, "--set is for run: it fills a script's form.")
			return exitUsage
		default:
			name, value, ok := "", "", false
			if len(rest) >= 2 {
				name, value, ok = strings.Cut(rest[1], "=")
			}
			if !ok || name == "" {
				fmt.Fprintln(stderr, "--set needs a field and its value, as --set teeth=30.")
				return exitUsage
			}
			if form == nil {
				form = make(map[string]string)
			}
			form[name] = value
		}
		rest = rest[2:]
	}
	sketchFile := ""
	if len(rest) > 0 && isSketch(rest[0]) {
		sketchFile, rest = rest[0], rest[1:]
	}
	switch {
	case args[1] == "run" && len(rest) == 0:
		fmt.Fprintln(stderr, "A script must be specified.")
		return exitUsage
	case args[1] == "eval" && len(rest) == 0:
		fmt.Fprintln(stderr, "Code to run must be specified.")
		return exitUsage
	case args[1] == "repl" && len(rest) != 0:
		fmt.Fprintf(stderr, "Unrecognized option '%s'.\n", rest[0])
		return exitUsage
	case cf.saveAs != "" && cf.report == "":
		fmt.Fprintln(stderr, "--save-as is for a try, with --report.")
		return exitUsage
	case cf.timeout != 0 && cf.report == "":
		fmt.Fprintln(stderr, "--timeout is for a try, with --report.")
		return exitUsage
	}

	set, err := cf.readSettings()
	if err != nil {
		fmt.Fprintf(stderr, "%s\n", capitalized(err.Error()))
		return exitUsage
	}
	if set != nil && set.Library != "" && !libraryGiven {
		library = set.Library
	}
	if cf.report != "" {
		return runTry(ctx, cf, set, sketchFile, library, rest[0], form, stdout, stderr)
	}

	host, err := copySession(sketchFile, cf.as, set, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%s\n", capitalized(err.Error()))
		return exitLoad
	}
	opts := script.Options{
		Host:    host,
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		Library: library,
		Open:    func(path string) (api.Host, error) { return scriptSession(path, stderr) },
		New: func() api.Host {
			h, _ := scriptSession("", stderr)
			return h
		},
	}
	if set != nil && set.Guarded {
		files, done, err := agent.GuardFiles(sketchFolder(host), set.Folders, library)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitScript
		}
		defer done()
		opts.Files = files
	}

	switch args[1] {
	case "run":
		opts.Args = rest
		opts.Form = form
		err = script.RunFile(ctx, opts, rest[0])
	default:
		var e *script.Engine
		if e, err = script.New(opts); err != nil {
			break
		}
		if args[1] == "eval" {
			err = e.REPL(ctx, strings.NewReader(strings.Join(rest, "\n")), stdout, false)
			switch {
			case err != nil:
			case e.Pending():
				err = errors.New("the code ends in the middle of a statement")
			case e.Failed() > 0:
				// The errors were shown where the values are; the
				// status says there were some, for a shell that runs
				// eval as a check.
				return exitScript
			}
			break
		}
		// At a terminal, an interrupt stops the script that runs, not
		// the tool.
		prompt := isTerminal(stdin)
		if prompt {
			interrupts := make(chan os.Signal, 1)
			signal.Notify(interrupts, os.Interrupt)
			defer signal.Stop(interrupts)
			go func() {
				for range interrupts {
					e.Cancel()
				}
			}()
			ctx = context.WithoutCancel(ctx)
		}
		if prompt && isTerminal(stdout) {
			err = interactive(ctx, e, stdout, script.DefaultHistory())
			break
		}
		err = e.REPL(ctx, stdin, stdout, prompt)
	}

	var exit script.Exit
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &exit):
		return int(exit)
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(stderr, "Interrupted.")
		return exitScript
	}
	fmt.Fprintln(stderr, err)
	return exitScript
}

// isTerminal reports whether stream, an input or an output, is a
// terminal, where a prompt is wanted.
func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// capitalized is s with its first letter in upper case, as a message
// on its own line starts.
func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
