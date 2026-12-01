package tlspr_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// addLink links file into sk after its active group.
func addLink(sk *sketch.Sketch, name, file string, params []sketch.LinkParam) core.HGroup {
	sk.Active = sk.AddGroupAfterActive(sketch.Group{
		Type: sketch.GroupLinked, Name: name, LinkFile: file, Scale: 1, MeshCombine: sketch.CombineAssemble,
		LinkParams: params,
	})
	sk.GenerateAll()
	return sk.Active
}

// touch makes file look written a minute later than it was.
func touch(t *testing.T, file string, by time.Duration) {
	t.Helper()
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	later := info.ModTime().Add(by)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
}

// changedGroups are the groups LinksChangedOnDisk lists.
func changedGroups(sk *sketch.Sketch) []core.HGroup {
	var out []core.HGroup
	for _, c := range sk.LinksChangedOnDisk() {
		out = append(out, c.Group)
	}
	return out
}

// An assembly links a part as saved and, with a value passed, a model
// that links the part in turn. Rewriting the part on disk is seen by
// both links, the second through the model's own link; reading one
// again leaves the other changed, and reading the changed ones again
// leaves none. A part that was missing counts as changed once it is
// there.
func TestLinksChangedOnDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	partPath := filepath.Join(dir, "part.tlspr")
	if err := tlspr.SaveFile(newPart(t), "", partPath, tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
	mid := newPart(t)
	if err := mid.AddParameter("L", "10"); err != nil {
		t.Fatal(err)
	}
	addLink(mid, "part", partPath, nil)
	mid.ReloadAllLinked = nil
	if err := tlspr.SaveFile(mid, "", filepath.Join(dir, "mid.tlspr"), tlspr.Options{}); err != nil {
		t.Fatal(err)
	}

	asm := newPart(t)
	plain := addLink(asm, "part", partPath, nil)
	passed := addLink(asm, "mid", filepath.Join(dir, "mid.tlspr"), []sketch.LinkParam{{Name: "L", Expr: "20", Value: 20}})
	missing := addLink(asm, "later", filepath.Join(dir, "later.tlspr"), nil)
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
	if got := changedGroups(sk); got != nil {
		t.Fatalf("changed on loading: %v", got)
	}
	if g := sk.Group(passed); !slices.ContainsFunc(g.LinkStamps, func(s sketch.LinkStamp) bool { return s.Path == partPath }) {
		t.Fatalf("the model's link to the part is not watched: %v", g.LinkStamps)
	}

	touch(t, partPath, time.Minute)
	if got := changedGroups(sk); !slices.Equal(got, []core.HGroup{plain, passed}) {
		t.Fatalf("changed %v, want %v and %v", got, plain, passed)
	}
	if c := sk.LinksChangedOnDisk()[0]; !slices.Equal(c.Files, []string{partPath}) {
		t.Errorf("changed files %q", c.Files)
	}
	if err := sk.ReloadLinks([]core.HGroup{plain}); err != nil {
		t.Fatal(err)
	}
	if got := changedGroups(sk); !slices.Equal(got, []core.HGroup{passed}) {
		t.Fatalf("after reading one again, changed %v", got)
	}
	if !sk.RegenerationPending() {
		t.Error("reading again regenerates nothing")
	}
	if hgs, err := sk.ReloadLinksChangedOnDisk(); err != nil || !slices.Equal(hgs, []core.HGroup{passed}) {
		t.Fatalf("read again %v, %v", hgs, err)
	}
	if got := changedGroups(sk); got != nil {
		t.Fatalf("after reading again, changed %v", got)
	}

	// The missing part, written: changed, and read.
	if g := sk.Group(missing); len(g.ImpEntity) != 0 {
		t.Fatal("the missing part was read")
	}
	if err := tlspr.SaveFile(newPart(t), "", filepath.Join(dir, "later.tlspr"), tlspr.Options{}); err != nil {
		t.Fatal(err)
	}
	if got := changedGroups(sk); !slices.Equal(got, []core.HGroup{missing}) {
		t.Fatalf("written, changed %v", got)
	}
	if _, err := sk.ReloadLinksChangedOnDisk(); err != nil {
		t.Fatal(err)
	}
	if g := sk.Group(missing); len(g.ImpEntity) == 0 {
		t.Error("the written part was not read")
	}

	// Misuse: a group that is no link, and a sketch with no reader.
	if err := sk.ReloadLinks([]core.HGroup{sk.GroupOrder[0]}); err == nil {
		t.Error("read again a group that is no link")
	}
	sk.ReloadLinked, sk.ReloadAllLinked = nil, nil
	if err := sk.ReloadLinks([]core.HGroup{plain}); err == nil {
		t.Error("read again without a reader")
	}
}
