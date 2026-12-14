package sketch

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestFlatPartsBefore checks which groups' Booleans are looked at: those
// of a link with flat triangles in its solid and after it, unless the
// link is suppressed.
func TestFlatPartsBefore(t *testing.T) {
	t.Parallel()
	sk := &Sketch{}
	for i, ty := range []GroupType{GroupExtrude, GroupLinked, GroupExtrude} {
		h := core.HGroup{V: uint32(i + 1)}
		sk.Groups = append(sk.Groups, Group{H: h, Type: ty})
		sk.GroupOrder = append(sk.GroupOrder, h)
	}
	check := func(what string, want ...bool) {
		t.Helper()
		for i, w := range want {
			if got := sk.flatPartsBefore(&sk.Groups[i]); got != w {
				t.Errorf("%s: group %d: %v, want %v", what, i, got, w)
			}
		}
	}
	check("exact", false, false, false)
	sk.Groups[1].LinkFlat = 4
	check("flat", false, true, true)
	if n := sk.FlatTriangles(); n != 4 {
		t.Errorf("%d flat triangles, want 4", n)
	}
	sk.Groups[1].Suppress = true
	check("suppressed", false, false, false)
	if n := sk.FlatTriangles(); n != 0 {
		t.Errorf("suppressed: %d flat triangles, want none", n)
	}
}

// TestShellCloses tells a block from one with a side left off.
func TestShellCloses(t *testing.T) {
	t.Parallel()
	sh := srf.SShell{Tol: srf.Tol(0.1, 0)}
	sh.MakePrism([]geom.Vector{{}, {X: 2}, {X: 2, Y: 3}, {Y: 3}}, geom.Vector{}, geom.Vector{Z: 4}, core.NewRGBA(1, 2, 3, 255))
	if !shellCloses(&sh) {
		t.Error("a block does not close")
	}
	sh.Surface = sh.Surface[:len(sh.Surface)-1]
	if shellCloses(&sh) {
		t.Error("a block with a side left off closes")
	}
}
