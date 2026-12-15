package agent

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A try's child is the first the out-of-memory killer takes.
func TestGoFirst(t *testing.T) {
	t.Parallel()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), asChild+"=oom")
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "1000" {
		t.Errorf("the child's oom_score_adj is %q, %v; want 1000", out, err)
	}
}
