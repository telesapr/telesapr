package mcpserver

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
)

// This file is try_script: a script run on a copy of the drawing, to
// find what it costs and whether its solid comes out sound before it is
// run on the drawing itself (agent.Backend's Try).

// ToolTry is the name of the tool.
const ToolTry = "try_script"

const tryDescription = `Tries a Go script on a copy of the drawing open in TeleSAPR, regenerated with the same settings as the window (chord tolerance and the rest), and throws the copy away: the drawing, its undo and what the user sees are left as they are. It returns what run_script would (output, value, error, status of the groups), and also how long it took (loading the copy, running the script), how many times the model was regenerated, the slowest groups, and whether the solid at the active group is sound, with its volume.

Use it before a script that may be slow on a large model (many cuts, patterns, fillets) or whose Booleans may fail; if the result is what you want, send the same code to run_script.

The copy is a fresh interpreter: variables defined by earlier run_script calls are not there, so send code that defines what it uses. A whole program with "package main" runs too. timeout_s stops the try after that many seconds (300 if left out, at most 3600). With save_as, a .tlspr path, the copy is saved there after a script that ran to its end, instead of being thrown away.

The user may be asked to allow it.`

// TryInput is what try_script takes.
type TryInput struct {
	Code     string            `json:"code" jsonschema:"Go statements to try on a copy of the drawing, or a whole Go program"`
	Form     map[string]string `json:"form,omitempty" jsonschema:"values for the fields of the form the code declares, by field name, as for run_script"`
	TimeoutS float64           `json:"timeout_s,omitempty" jsonschema:"stop the try after this many seconds; 300 if left out, at most 3600"`
	SaveAs   string            `json:"save_as,omitempty" jsonschema:"a .tlspr file to save the copy to after the script, absolute or relative to the directory TeleSAPR works in; the copy is thrown away if left out"`
}

// TryOutput is the part of try_script's result a program can read
// without reading the text.
type TryOutput struct {
	Output           string              `json:"output,omitempty" jsonschema:"what the script printed, and what the program had to say while it ran"`
	Value            string              `json:"value,omitempty" jsonschema:"the value of the script's last statement, if that is an expression"`
	Error            string              `json:"error,omitempty" jsonschema:"why the script stopped, or the try; empty if it ran to its end"`
	Groups           []agent.GroupStatus `json:"groups" jsonschema:"the copy's active group, then every group in trouble"`
	ExpressionErrors []string            `json:"expressionErrors,omitempty" jsonschema:"expressions that can't be worked out"`
	LoadSeconds      float64             `json:"loadSeconds" jsonschema:"seconds taken to read the copy and regenerate it"`
	ScriptSeconds    float64             `json:"scriptSeconds" jsonschema:"seconds the script ran"`
	WallSeconds      float64             `json:"wallSeconds" jsonschema:"seconds the whole try took"`
	Regenerations    int                 `json:"regenerations" jsonschema:"how many times the script had the model regenerated"`
	Slowest          []agent.GroupTime   `json:"slowest,omitempty" jsonschema:"the groups that took longest while the script ran, slowest first"`
	Solid            *agent.Measurement  `json:"solid,omitempty" jsonschema:"the copy's solid at the active group after the script, as measure gives it"`
	SavedAs          string              `json:"savedAs,omitempty" jsonschema:"the file the copy was saved to, for save_as"`
	SaveError        string              `json:"saveError,omitempty" jsonschema:"why the copy couldn't be saved, for save_as; the script itself ran"`
	TimedOut         bool                `json:"timedOut,omitempty" jsonschema:"whether the try was stopped at its time limit"`
	DrawingChanged   bool                `json:"drawingChanged,omitempty" jsonschema:"whether the user or another program changed the drawing since the last call"`
}

// TryText is the result of a try as a model reads it.
func TryText(t agent.Tried) string {
	var b strings.Builder
	b.WriteString("Tried on a copy of the drawing; the drawing itself was not changed.\n")
	if t.Output != "" {
		b.WriteString("output:\n" + t.Output)
		if !strings.HasSuffix(t.Output, "\n") {
			b.WriteString("\n")
		}
	}
	if t.Value != "" {
		b.WriteString("value: " + t.Value + "\n")
	}
	if t.Error != "" {
		b.WriteString("error: " + t.Error + "\n")
	}
	if t.TimedOut {
		fmt.Fprintf(&b, "time: stopped after %s s; a longer timeout_s may let it end.\n", sec(t.WallSeconds))
	} else {
		fmt.Fprintf(&b, "time: %s s in all: %s s to load the copy, %s s to run the script; %d regenerations.\n",
			sec(t.WallSeconds), sec(t.LoadSeconds), sec(t.ScriptSeconds), t.Regenerations)
	}
	if len(t.Slowest) > 0 {
		b.WriteString("slowest groups:\n")
		for _, g := range t.Slowest {
			fmt.Fprintf(&b, "  %s %s s (solving %s s in %d, solid %s s in %d)\n",
				g.Group, sec(g.Seconds), sec(g.SolveSeconds), g.Solves, sec(g.SolidSeconds), g.Solids)
		}
	}
	if t.Solid != "" {
		b.WriteString("solid: " + t.Solid + "\n")
	}
	if t.Status != "" {
		b.WriteString("status of the copy:\n" + t.Status + "\n")
	}
	switch {
	case t.SavedAs != "":
		b.WriteString("The copy was saved as " + t.SavedAs + ".\n")
	case t.SaveError != "":
		b.WriteString("The copy couldn't be saved: " + t.SaveError + "\n")
	}
	return b.String()
}

// sec is a time in seconds to the hundredth, as "6.1" or "0".
func sec(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// addTry offers try_script on b; seen is the server's tracker of the
// drawing's revision.
func addTry(s *mcp.Server, b agent.Backend, seen *tracker) {
	// The drawing is left alone, but the script may write files, as
	// save_as does: not read only. Run again, it gives the same.
	closed := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        ToolTry,
		Title:       "Try a script on a copy of the drawing",
		Description: tryDescription,
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in TryInput) (*mcp.CallToolResult, TryOutput, error) {
		code, err := script.ApplyForm(in.Code, in.Form)
		if err != nil {
			out := text("error: " + err.Error() + "\nThe script was not tried.\n")
			out.IsError = true
			return out, TryOutput{Error: err.Error(), Groups: []agent.GroupStatus{}}, nil //nolint:nilerr // reported in the result
		}
		ctx, watch := agent.WatchRevision(ctx)
		t, err := b.Try(ctx, agent.Trying{Code: code, SaveAs: in.SaveAs,
			Timeout: time.Duration(in.TimeoutS * float64(time.Second))}, runReporter(ctx, req))
		if err != nil {
			return nil, TryOutput{}, err
		}
		notice := seen.notice(watch, ToolTry)
		out := noticed(text(TryText(t)), notice)
		out.IsError = t.Error != ""
		groups := t.Groups
		if groups == nil {
			groups = []agent.GroupStatus{}
		}
		return out, TryOutput{Output: t.Output, Value: t.Value, Error: t.Error, Groups: groups,
			ExpressionErrors: t.ExpressionErrors, LoadSeconds: t.LoadSeconds, ScriptSeconds: t.ScriptSeconds,
			WallSeconds: t.WallSeconds, Regenerations: t.Regenerations, Slowest: t.Slowest, Solid: t.SolidData,
			SavedAs: t.SavedAs, SaveError: t.SaveError, TimedOut: t.TimedOut, DrawingChanged: notice != ""}, nil
	})
}
