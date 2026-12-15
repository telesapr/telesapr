package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/script/agent"
)

// trier is a session whose tries are made up here, as asked: a session
// on a sketch with no program around it has no telesapr-cli to run.
type trier struct {
	*painter
	asked agent.Trying
}

func (tr *trier) Try(_ context.Context, t agent.Trying, report func(agent.Progress)) (agent.Tried, error) {
	tr.asked = t
	if report != nil {
		report(agent.Progress{Message: "regenerating g002, 1 of 1", Done: 1, Total: 1})
	}
	if t.Timeout == time.Second {
		return agent.Tried{Result: agent.Result{Output: "started\n", Error: "the try was stopped at its time limit of 1s"},
			WallSeconds: 1, TimedOut: true}, nil
	}
	if t.SaveAs == "full.tlspr" {
		return agent.Tried{SaveError: "the disk is full"}, nil
	}
	return agent.Tried{Result: agent.Result{Output: "made", Status: "active group g003-plate: solved",
		Groups: []agent.GroupStatus{{Name: "g003-plate", Kind: "extrude", Active: true, Solved: true}}},
		LoadSeconds: 1.5, ScriptSeconds: 8.5, WallSeconds: 10, Regenerations: 4,
		Slowest:   []agent.GroupTime{{Group: "g003-plate", Seconds: 6.1, SolveSeconds: 0.1, SolidSeconds: 6, Solves: 2, Solids: 2}},
		Solid:     "the model up to g003-plate:\nsound; volume 1000 mm³",
		SolidData: &agent.Measurement{Group: "g003-plate", Sound: true, Volume: 1000, Triangles: 12},
		SavedAs:   t.SaveAs}, nil
}

// try_script passes the code, the form, the time limit and save_as on,
// and says what the try found as text and as data.
func TestTryScript(t *testing.T) {
	t.Parallel()
	_, p := connect(t)
	backend := &trier{painter: p}
	cs := connectTo(t, backend)
	code := "var form = Form{Fields: []Field{{Name: \"r\", Value: 5.0}}}\nform.Float(\"r\")"
	res, text := call(t, cs, ToolTry, map[string]any{"code": code,
		"form": map[string]any{"r": "7.5"}, "timeout_s": 90, "save_as": "copy.tlspr"})
	if res.IsError {
		t.Fatalf("the try failed: %s", text)
	}
	if backend.asked.Timeout != 90*time.Second || backend.asked.SaveAs != "copy.tlspr" || !strings.Contains(backend.asked.Code, "7.5") {
		t.Errorf("the try was asked %+v", backend.asked)
	}
	for _, want := range []string{"the drawing itself was not changed", "output:\nmade\n",
		"10 s in all: 1.5 s to load the copy, 8.5 s to run the script; 4 regenerations",
		"g003-plate 6.1 s (solving 0.1 s in 2, solid 6 s in 2)", "solid: the model up to g003-plate", "status of the copy:",
		"saved as copy.tlspr"} {
		if !strings.Contains(text, want) {
			t.Errorf("the result %q has no %q", text, want)
		}
	}
	var out TryOutput
	structured(t, res, &out)
	if out.Regenerations != 4 || out.WallSeconds != 10 || out.Solid == nil || !out.Solid.Sound || len(out.Slowest) != 1 || len(out.Groups) != 1 {
		t.Errorf("the data is %+v", out)
	}

	res, text = call(t, cs, ToolTry, map[string]any{"code": "for {}", "timeout_s": 1})
	if !res.IsError || !strings.Contains(text, "stopped after 1 s") || !strings.Contains(text, "started") {
		t.Errorf("a try past its time reads %q", text)
	}
	out = TryOutput{}
	structured(t, res, &out)
	if !out.TimedOut {
		t.Errorf("a try past its time has %+v", out)
	}

	// The script ran, so the try didn't fail; the data says the copy
	// isn't there.
	res, text = call(t, cs, ToolTry, map[string]any{"code": code, "save_as": "full.tlspr"})
	out = TryOutput{}
	structured(t, res, &out)
	if res.IsError || !strings.Contains(text, "couldn't be saved") || out.SaveError != "the disk is full" || out.SavedAs != "" {
		t.Errorf("a copy that couldn't be saved reads %q, %+v", text, out)
	}

	res, text = call(t, cs, ToolTry, map[string]any{"code": code, "form": map[string]any{"r": "big"}})
	if !res.IsError || !strings.Contains(text, "was not tried") {
		t.Errorf("a form that doesn't fit reads %q", text)
	}
}

// A try of no code is the tool's error, with why.
func TestTryScriptNoCode(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	if res, text := call(t, cs, ToolTry, map[string]any{"code": " "}); !res.IsError || !strings.Contains(text, "no code to try") {
		t.Errorf("a try of no code reads %q", text)
	}
}
