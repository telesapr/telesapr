package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/agent"
)

// tryChildEnv makes the test binary a try's telesapr-cli (TestMain).
const tryChildEnv = "TELESAPR_TEST_UI_TRY_CHILD"

// fakeTryChild is telesapr-cli run --report as far as the window sees
// it: it says in its report what it was given, the settings as they
// came and how many groups the copy has.
func fakeTryChild(args []string) int {
	flags := map[string]string{}
	var files []string
	for i := 1; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			flags[args[i]] = args[i+1]
			i++
			continue
		}
		files = append(files, args[i])
	}
	settings, err := os.ReadFile(flags["--settings"])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	doc, err := tlspr.LoadFile(files[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	data, _ := json.Marshal(agent.Tried{Result: agent.Result{
		Output: fmt.Sprintf("%s\ngroups %d requests %d\n", settings, len(doc.Sketch.GroupOrder), len(doc.Sketch.Requests))},
		WallSeconds: 0.5})
	if err := os.WriteFile(flags["--report"], data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// A program's try copies the drawing as the window holds it, unsaved
// changes and the window's settings with it, to the child, shows the
// script in the console, and leaves the drawing alone; the user may
// refuse it.
func TestAgentTry(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	ctx := context.Background()
	if _, err := a.r.Run(ctx, "doc.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))"); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var (
		requests int
		revision uint64
		n        int
	)
	a.on(func() {
		a.ss.ChordTol = 0.03
		a.ss.applyEngineSettings()
		s, err := a.ss.Console().agentSession()
		if err != nil {
			t.Error(err)
			return
		}
		s.SetChild(agent.Child{Path: self, Env: []string{tryChildEnv + "=1"}})
		requests, revision, n = len(a.ss.SK.Requests), a.ss.SK.Revision().Change, len(a.w.Texts)
	})
	tr, err := a.r.Try(ctx, agent.Trying{Code: "doc.Sketch.Circle(V(0, 0, 0), 5)"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"chordTolPct":0.03`, `"guarded":true`, fmt.Sprintf("requests %d", requests)} {
		if !strings.Contains(tr.Output, want) {
			t.Errorf("the child was given %q, want %q in it", tr.Output, want)
		}
	}
	var unsaved bool
	a.on(func() {
		if got := len(a.ss.SK.Requests); got != requests || a.ss.SK.Revision().Change != revision {
			t.Errorf("the try changed the drawing: %d requests, revision %d; were %d, %d",
				got, a.ss.SK.Revision().Change, requests, revision)
		}
		unsaved = a.ss.SK.Unsaved
		// Held busy till the copy was taken, the console is let go.
		if a.ss.Console().Busy() {
			t.Error("the console is busy after a try")
		}
	})
	if !unsaved {
		t.Error("the try saved the drawing")
	}
	if got := a.shown(n); !strings.HasPrefix(got, "ai try> doc.Sketch.Circle(V(0, 0, 0), 5)\n") ||
		!strings.Contains(got, "Tried on a copy of the drawing in ") {
		t.Errorf("the console showed %q", got)
	}

	a.on(func() {
		a.ss.AgentConfirm = true
		a.p.DialogResponses = []platform.Response{platform.ResponseNo}
	})
	if _, err := a.r.Try(ctx, agent.Trying{Code: "1", SaveAs: "tried.tlspr"}, nil); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a refused try: %v", err)
	}
	// The user was asked of a try on a copy, and where it is saved.
	abs, _ := filepath.Abs("tried.tlspr")
	a.on(func() {
		shown := a.p.DialogsShown
		if len(shown) == 0 {
			t.Error("the user wasn't asked")
			return
		}
		d := shown[len(shown)-1]
		if !strings.Contains(d.Message, "try this script on a copy of the drawing") ||
			!strings.Contains(d.Description, "The copy is then saved as "+abs+".") ||
			!slices.Contains(d.Labels, "&Try") {
			t.Errorf("the user was asked %q, %q, %q", d.Message, d.Description, d.Labels)
		}
		if a.ss.Console().Busy() {
			t.Error("the console is busy after a refused try")
		}
	})
}
