package tlspr_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// saveLinking saves at path a model that links file, read as a file
// opened in the window reads it, so that its links record what they
// read.
func saveLinking(t *testing.T, path, file string) {
	t.Helper()
	sk := newPart(t)
	addLink(sk, "link", file, nil)
	if err := tlspr.SaveFile(sk, "", path, tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
	resave(t, path)
}

// resave opens the model at path, regenerates it and saves it again.
func resave(t *testing.T, path string) {
	t.Helper()
	doc, err := tlspr.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc.Sketch.GenerateAll()
	if err := tlspr.SaveFile(doc.Sketch, path, path, tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
}

// savePart saves a part at path, with a parameter of value v so that
// two revisions differ.
func savePart(t *testing.T, path, v string) {
	t.Helper()
	sk := newPart(t)
	if err := sk.AddParameter("size", v); err != nil {
		t.Fatal(err)
	}
	if err := tlspr.SaveFile(sk, "", path, tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
}

// outOfDate is the groups LinksOutOfDate lists.
func outOfDate(sk *sketch.Sketch) []core.HGroup {
	var out []core.HGroup
	for _, c := range sk.LinksOutOfDate() {
		out = append(out, c.Group)
	}
	return out
}

// An assembly links sub, which links part, and top, which links sub:
// each records what its link read was made from. Saving the part again
// leaves both sub and top older than their parts, which the assembly
// says on opening, and while open once it reads the changed files
// again; regenerating sub through its link, or saving sub again, makes
// it current. A model saved without the record is never out of date.
func TestLinksOutOfDate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	part := filepath.Join(dir, "part.tlspr")
	sub := filepath.Join(dir, "sub.tlspr")
	top := filepath.Join(dir, "top.tlspr")
	savePart(t, part, "1")
	saveLinking(t, sub, part)
	saveLinking(t, top, sub)

	data, err := os.ReadFile(top)
	if err != nil {
		t.Fatal(err)
	}
	sources := regexp.MustCompile(`(?m)^  link-source .*$`).FindAllString(string(data), -1)
	if len(sources) != 2 || strings.Contains(sources[0], `"`) || !strings.HasSuffix(sources[1], ` "part.tlspr"`) {
		t.Fatalf("top records %q", sources)
	}

	asm := newPart(t)
	hgSub := addLink(asm, "sub", sub, nil)
	hgTop := addLink(asm, "top", top, nil)
	asmPath := filepath.Join(dir, "asm.tlspr")
	if err := tlspr.SaveFile(asm, "", asmPath, tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
	doc, err := tlspr.LoadFile(asmPath)
	if err != nil {
		t.Fatal(err)
	}
	sk := doc.Sketch
	sk.GenerateAll()
	if got := outOfDate(sk); got != nil {
		t.Fatalf("out of date on loading: %v", got)
	}

	savePart(t, part, "20")
	if got := changedGroups(sk); !slices.Equal(got, []core.HGroup{hgSub, hgTop}) {
		t.Fatalf("changed on disk %v, want the links to sub and top", got)
	}
	if _, err := sk.ReloadLinksChangedOnDisk(); err != nil {
		t.Fatal(err)
	}
	if got := outOfDate(sk); !slices.Equal(got, []core.HGroup{hgSub, hgTop}) {
		t.Fatalf("out of date %v, want sub and top", got)
	}
	if c := sk.LinksOutOfDate()[0]; !slices.Equal(c.Files, []string{part}) {
		t.Errorf("out of date by %q", c.Files)
	}
	if again, err := tlspr.LoadFile(asmPath); err != nil {
		t.Fatal(err)
	} else if got := outOfDate(again.Sketch); !slices.Equal(got, []core.HGroup{hgSub, hgTop}) {
		t.Fatalf("on opening, out of date %v", got)
	}

	// Regenerated through the link: current, and the file says so.
	if err := sk.UndoRememberFor(func() error { return sk.SetLinkRegenerate(hgSub, true) }); err != nil {
		t.Fatal(err)
	}
	sk.GenerateAll()
	if got := outOfDate(sk); !slices.Equal(got, []core.HGroup{hgTop}) {
		t.Fatalf("regenerating sub, out of date %v", got)
	}
	if g := sk.Group(hgSub); !g.LinkRegenerate || g.LinkLoaded != "regenerate" {
		t.Fatalf("sub regenerates %v, read %q", g.LinkRegenerate, g.LinkLoaded)
	}
	if !strings.Contains(string(tlspr.Encode(sk, tlspr.Options{})), "\n  link-regenerate\n") {
		t.Error("the file does not say the link regenerates")
	}
	sk.UndoUndo()
	sk.GenerateAll()
	if g := sk.Group(hgSub); g.LinkRegenerate || len(g.LinkOutOfDate) == 0 {
		t.Fatalf("undone, regenerates %v, out of date by %v", g.LinkRegenerate, g.LinkOutOfDate)
	}

	// Saved again: sub is current, top still older than its parts.
	resave(t, sub)
	if _, err := sk.ReloadLinksChangedOnDisk(); err != nil {
		t.Fatal(err)
	}
	if got := outOfDate(sk); !slices.Equal(got, []core.HGroup{hgTop}) {
		t.Fatalf("sub saved again, out of date %v", got)
	}

	// A model saved without the record: never out of date.
	data, err = os.ReadFile(top)
	if err != nil {
		t.Fatal(err)
	}
	bare := regexp.MustCompile(`(?m)^  link-source .*\n`).ReplaceAll(data, nil)
	if err := os.WriteFile(top, bare, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := sk.ReloadLinksChangedOnDisk(); err != nil {
		t.Fatal(err)
	}
	if got := outOfDate(sk); got != nil {
		t.Fatalf("a file without the record, out of date %v", got)
	}

	// Misuse: a link that read no model can't regenerate it.
	stl := addLink(sk, "missing", filepath.Join(dir, "none.tlspr"), nil)
	if err := sk.SetLinkRegenerate(stl, true); err == nil {
		t.Error("a link that read nothing regenerates")
	}
	if err := sk.SetLinkRegenerate(sk.GroupOrder[0], true); err == nil {
		t.Error("a group that is no link regenerates")
	}
}
