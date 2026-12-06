package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/telesapr/telesapr/pkg/mcpserver"
	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/version"
)

// This file is the tool as a Model Context Protocol server: what an
// AI model's program starts to draw in TeleSAPR. The protocol is
// spoken here, on standard input and output; the drawing is the one
// open in the application, reached through its socket, or with
// --headless one of this process's own.

const mcpUsage = `
AI commands:
    mcp [--socket <path>] [--record <file>]
        Serves the drawing that is open in TeleSAPR to a Model Context
        Protocol client, such as an AI model's program, on standard input
        and output: the client runs scripts on the drawing, reads what is
        in it, and looks at pictures of it. TeleSAPR must have
        Script > Allow AI Connections turned on, or be started with
        --agent; it may be started after this command. <path> is the
        socket of the TeleSAPR to talk to, if not the last one started.
        --record appends every message the client sends to <file>, one per
        line, as it arrives (also with --headless): a session with a model
        kept to send to the developers or to replay as a test.
        A client is told to start this command, for example:
            claude mcp add telesapr -- telesapr-cli mcp
    mcp --headless [--record <file>] [--lib <dir>] [--allow <dir>...] [--unguarded] [<sketch.tlspr>]
        Serves a drawing of its own instead, with no window: the sketch
        file, or a new sketch. Nothing is saved unless a script does it.
        <dir> is the script library, as for run; the window's is the one
        set in its configuration. The scripts read and write files only
        in the sketch's folder (the working directory for a new sketch),
        in each folder --allow names, and in a temporary folder of their
        own; they read the library. --unguarded lets them use any file
        you may. The window has the same in its configuration.
`

// recorder is a reader that writes each complete line it passes on to
// a file as well, so that what a client sent can be replayed. A line
// is written when its newline has arrived, and the file is written
// through with it.
type recorder struct {
	r       io.Reader
	w       io.Writer
	pending []byte
}

// Read implements io.Reader.
func (c *recorder) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.pending = append(c.pending, p[:n]...)
	for {
		i := bytes.IndexByte(c.pending, '\n')
		if i < 0 {
			break
		}
		if line := bytes.TrimSpace(c.pending[:i]); len(line) > 0 {
			if _, werr := c.w.Write(append(line, '\n')); werr != nil && err == nil {
				err = werr
			}
		}
		c.pending = c.pending[i+1:]
	}
	return n, err
}

// nopWriteCloser is a writer that isn't closed with the transport.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// sketchFolder is the folder of the sketch host has open: its file's,
// or the working directory while it has none, where a script's
// relative paths go.
func sketchFolder(host api.Host) func() string {
	return func() string {
		if f, ok := host.(interface{ Folder() string }); ok {
			if dir := f.Folder(); dir != "" {
				return dir
			}
		}
		dir, _ := os.Getwd()
		return dir
	}
}

// runMCP performs the mcp command, and returns the tool's exit
// status. It returns when the client closes its end.
func runMCP(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	headless, sketchFile, socket, library, record := false, "", "", "", ""
	unguarded, folders := false, []string(nil)
	rest := args[2:]
	for i := 0; i < len(rest); i++ {
		switch arg := rest[i]; {
		case arg == "--headless":
			headless = true
		case arg == "--socket":
			if i+1 >= len(rest) {
				_, _ = fmt.Fprintln(stderr, "--socket needs the socket's path.")
				return exitUsage
			}
			i++
			socket = rest[i]
		case arg == "--record":
			if i+1 >= len(rest) {
				_, _ = fmt.Fprintln(stderr, "--record needs a file.")
				return exitUsage
			}
			i++
			record = rest[i]
		case arg == "--lib":
			if i+1 >= len(rest) {
				_, _ = fmt.Fprintln(stderr, "--lib needs the library's folder.")
				return exitUsage
			}
			i++
			library = rest[i]
		case arg == "--allow":
			if i+1 >= len(rest) {
				_, _ = fmt.Fprintln(stderr, "--allow needs a folder.")
				return exitUsage
			}
			i++
			folders = append(folders, rest[i])
		case arg == "--unguarded":
			unguarded = true
		case headless && sketchFile == "" && isSketch(arg):
			sketchFile = arg
		default:
			_, _ = fmt.Fprintf(stderr, "Unrecognized option '%s'.\n", arg)
			return exitUsage
		}
	}
	if headless && socket != "" {
		_, _ = fmt.Fprintln(stderr, "--socket is of a TeleSAPR that is running; with --headless there is none.")
		return exitUsage
	}
	if !headless && (library != "" || folders != nil || unguarded) {
		_, _ = fmt.Fprintln(stderr, "--lib, --allow and --unguarded are for --headless; the window has them in its configuration.")
		return exitUsage
	}
	if library == "" {
		library = script.DefaultLibrary()
	}

	if record != "" {
		f, err := os.OpenFile(record, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Cannot record to '%s': %v\n", record, err)
			return exitLoad
		}
		defer func() { _ = f.Close() }()
		stdin = &recorder{r: stdin, w: f}
	}

	var backend agent.Backend
	if headless {
		// What the scripts print, and what the program has to say, is
		// returned to the client: standard output is the protocol's.
		out := &agent.Capture{}
		host, err := scriptSession(sketchFile, out)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s\n", capitalized(err.Error()))
			return exitLoad
		}
		opts := script.Options{
			Host:    host,
			Stdout:  out,
			Stderr:  out,
			Library: library,
			Open:    func(path string) (api.Host, error) { return scriptSession(path, out) },
			New: func() api.Host {
				h, _ := scriptSession("", out)
				return h
			},
		}
		if !unguarded {
			files, done, err := agent.GuardFiles(sketchFolder(host), folders, library)
			if err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				return exitScript
			}
			defer done()
			opts.Files = files
		}
		engine, err := script.New(opts)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return exitScript
		}
		session := agent.NewSession(engine, out)
		// A try runs this program again on a copy of the drawing.
		if self, err := os.Executable(); err == nil {
			session.SetChild(agent.Child{Path: self})
		}
		backend = session
	} else {
		remote := &agent.Remote{Connect: func() (net.Conn, error) {
			if socket != "" {
				return agent.ConnectTo(socket)
			}
			dir, err := agent.SocketDir()
			if err != nil {
				return nil, err
			}
			return agent.Connect(dir)
		}}
		defer remote.Close()
		backend = remote
	}

	server := mcpserver.New(backend, version.Version)
	transport := &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}}
	if err := server.Run(ctx, transport); err != nil && ctx.Err() == nil {
		_, _ = fmt.Fprintln(stderr, err)
		return exitScript
	}
	return exitOK
}
