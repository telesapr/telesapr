package sketch

import (
	"math"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// boxPart is a part of the boxes from lo to hi, assembled.
func boxPart(boxes ...[2]geom.Vector) *part {
	var sh srf.SShell
	for _, b := range boxes {
		lo, hi := b[0], b[1]
		var one, both srf.SShell
		one.MakePrism([]geom.Vector{{X: lo.X, Y: lo.Y}, {X: hi.X, Y: lo.Y}, {X: hi.X, Y: hi.Y}, {X: lo.X, Y: hi.Y}},
			geom.Vector{Z: lo.Z}, geom.Vector{Z: hi.Z}, core.RGBA{})
		both.MakeFromAssemblyOf(&sh, &one)
		sh = both
	}
	p := &part{shell: &sh, whole: newPiece(&sh)}
	p.lo, p.hi = shellBox(&sh)
	return p
}

// A part of several pieces is checked piece by piece: a block reaching both blocks of an assembly that stand in each
// other shares the sum of what it shares with each, which counts their
// common part twice and is approximate; one reaching one block alone
// shares what it shares with that, exactly.
func TestOverlapByPieces(t *testing.T) {
	t.Parallel()
	asm := boxPart([2]geom.Vector{{}, {X: 10, Y: 10, Z: 10}}, [2]geom.Vector{{X: 5}, {X: 15, Y: 10, Z: 10}})
	if n := len(asm.piecesOf()); n != 2 {
		t.Fatalf("%d pieces", n)
	}
	for _, c := range []struct {
		x0, x1, want float64
		approximate  bool
	}{
		{2, 6, 300, true},
		{12, 14, 120, false},
	} {
		b := boxPart([2]geom.Vector{{X: c.x0, Y: 2}, {X: c.x1, Y: 8, Z: 10}})
		f := asm.overlapByPieces(b, Interference{})
		if f.Failed || f.Approximate != c.approximate || math.Abs(f.Volume-c.want) > 1e-6 {
			t.Errorf("a block from x %g to %g: %g mm³, approximate %v, failed %v; want %g", c.x0, c.x1,
				f.Volume, f.Approximate, f.Failed, c.want)
		}
	}
}

// An empty Boolean is doubted only where the solids may share volume:
// two bars crossing with their tops and bottoms flush do, and so does a
// block with one at its place; blocks side by side, one on the other,
// or a notch's filler don't, though their boxes may.
func TestMayShare(t *testing.T) {
	t.Parallel()
	box := func(x0, y0, z0, x1, y1, z1 float64) [2]geom.Vector {
		return [2]geom.Vector{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z1}}
	}
	var notched, filler part
	{
		var l, f srf.SShell
		l.MakePrism([]geom.Vector{{}, {X: 10}, {X: 10, Y: 5}, {X: 5, Y: 5}, {X: 5, Y: 10}, {Y: 10}},
			geom.Vector{}, geom.Vector{Z: 10}, core.RGBA{})
		f.MakePrism([]geom.Vector{{X: 10, Y: 5}, {X: 10, Y: 10}, {X: 5, Y: 10}, {X: 5, Y: 5}},
			geom.Vector{}, geom.Vector{Z: 10}, core.RGBA{})
		notched.whole, filler.whole = newPiece(&l), newPiece(&f)
	}
	for _, c := range []struct {
		name string
		a, b *part
		want bool
	}{
		{"crossing bars", boxPart(box(0, 0, 0, 100, 1, 1)), boxPart(box(40, -50, 0, 41, 50, 1)), true},
		{"one place", boxPart(box(0, 0, 0, 10, 10, 10)), boxPart(box(0, 0, 0, 10, 10, 10)), true},
		{"side by side", boxPart(box(0, 0, 0, 10, 10, 10)), boxPart(box(10, 0, 0, 20, 10, 10)), false},
		{"on top", boxPart(box(0, 0, 0, 10, 10, 10)), boxPart(box(2, 2, 10, 8, 8, 20)), false},
		{"a notch filled", &notched, &filler, false},
	} {
		if got := mayShare(c.a.whole, c.b.whole); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A piece's surfaces, made where a Boolean fails, answer the stop of its
// shell past its meshing too: in the tree of the mesh and the measuring
// of its stray, which takes seconds for a thread.
func TestPieceSurfacesStopped(t *testing.T) {
	t.Parallel()
	// Called from the goroutines of the meshing's loops.
	var calls atomic.Int64
	sh := stoppable(box(geom.Vector{}, geom.Vector{X: 10, Y: 10, Z: 10}), func() { calls.Add(1) })
	sh.TriangulateBySurface()
	meshing := calls.Swap(0)
	(&piece{shell: sh}).surfaces()
	if got := calls.Load(); got <= meshing {
		t.Errorf("the stop was called %d times making the surfaces, %d of them meshing", got, meshing)
	}
}
