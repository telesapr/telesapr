package main

import (
	"os/exec"
	"testing"
)

// TestMemfs runs the page's in-memory file system (web/memfs.js) in node,
// as several tabs on one store: what each sees of the others' files, the
// locks of the autosaves, and a browser that refuses to store.
func TestMemfs(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run it")
	}
	out, err := exec.Command(node, "testdata/memfs.mjs").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Errorf("%v\n%s", err, out)
	}
}
