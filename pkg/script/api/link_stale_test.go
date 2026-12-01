package api

import (
	"math"
	"path/filepath"
	"slices"
	"testing"
)

// An assembly links sub, a model that links the plate. The plate saved
// again, thicker, leaves sub's saved solid older than its part: the
// assembly lists it, with the plate, and reads sub's solid as saved
// until the link regenerates sub, which takes the thicker plate.
func TestLinkOutOfDate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plate := savePlateDepth(t, dir, 10)
	s := New()
	if _, err := s.Assembly.Link(plate, "plate"); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub.tlspr")
	if err := s.File.Save(sub); err != nil {
		t.Fatal(err)
	}

	d := New()
	g, err := d.Assembly.Link(sub, "sub")
	if err != nil {
		t.Fatal(err)
	}
	link := g.AsLink()
	if got := d.Assembly.OutOfDateParts(); got != nil || link.OutOfDate() != nil || link.Regenerates() {
		t.Fatalf("fresh: out of date %v %v, regenerates %v", got, link.OutOfDate(), link.Regenerates())
	}
	savePlateDepth(t, dir, 20)
	d.Assembly.ReloadChanged()
	if got := d.Assembly.OutOfDateParts(); len(got) != 1 || got[0].H != g.H {
		t.Fatalf("out of date %v, want sub", got)
	}
	if got := link.OutOfDate(); !slices.Equal(got, []string{plate}) {
		t.Fatalf("out of date by %q", got)
	}
	if p := d.Assembly.Parts(); len(p) != 1 || !p[0].OutOfDate {
		t.Fatalf("parts %+v", p)
	}
	if v := partVolumes(d); len(v) != 1 || math.Abs(v[0]-12000) > 1 {
		t.Fatalf("as saved, volume %v", v)
	}

	link.SetRegenerate(true)
	if !link.Regenerates() || link.OutOfDate() != nil || d.Assembly.OutOfDateParts() != nil {
		t.Fatalf("regenerated: regenerates %v, out of date %v", link.Regenerates(), link.OutOfDate())
	}
	if v := partVolumes(d); len(v) != 1 || math.Abs(v[0]-24000) > 1 {
		t.Fatalf("regenerated, volume %v", v)
	}
	link.SetRegenerate(false)
	if link.Regenerates() || link.OutOfDate() == nil {
		t.Fatal("read as saved again, not out of date")
	}
}
