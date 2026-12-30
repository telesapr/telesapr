package res

import (
	"math"
	"sync"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
)

// flatCamera looks straight at the plane of the text and fits nothing to
// pixels.
type flatCamera struct{}

func (flatCamera) IsGridFit() bool                            { return false }
func (flatCamera) ProjVectors() (right, up geom.Vector)       { return geom.Vector{X: 1}, geom.Vector{Y: 1} }
func (flatCamera) AlignToPixelGrid(v geom.Vector) geom.Vector { return v }

// A dot is traced as long as the stroke is wide, about its middle, so that
// a bold number keeps its decimal point; the short pieces of a curve and a
// dot that is long enough are left as they are.
func TestVectorFontDots(t *testing.T) {
	t.Parallel()
	f := BuiltinVectorFont()
	trace := func(text string, dot float64) (edges [][2]geom.Vector) {
		f.TraceAligned(f.CapHeight, geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1}, text, dot,
			func(a, b geom.Vector) { edges = append(edges, [2]geom.Vector{a, b}) }, flatCamera{})
		return edges
	}
	for text, dots := range map[string]int{".": 1, ":": 2, "i": 1, "6": 0, "-": 0, "2.50": 1} {
		thin, bold := trace(text, 0), trace(text, 1.25)
		if len(thin) != len(bold) {
			t.Fatalf("%q has %d strokes, and %d bold", text, len(thin), len(bold))
		}
		longer := 0
		for i := range thin {
			a, b := thin[i], bold[i]
			if a == b {
				continue
			}
			longer++
			if got := b[1].Minus(b[0]).Magnitude(); math.Abs(got-1.25) > 1e-9 {
				t.Errorf("%q: a dot is %g long, not the stroke's 1.25", text, got)
			}
			if !a[0].Plus(a[1]).Equals(b[0].Plus(b[1])) {
				t.Errorf("%q: a dot is moved from %v to %v", text, a, b)
			}
		}
		if longer != dots {
			t.Errorf("%q: %d strokes are made longer, want its %d dots", text, longer, dots)
		}
		for i, e := range trace(text, 0.1) {
			if e != thin[i] {
				t.Errorf("%q: a thin stroke changes %v to %v", text, thin[i], e)
			}
		}
	}
}

// The builtin vector font is the process's: glyphs asked for on several
// goroutines at once, as text drawn side by side asks for them, are
// parsed once and the same for each.
func TestVectorFontConcurrentGlyphs(t *testing.T) {
	t.Parallel()
	f := VectorFontFrom(LoadStringFromGzip("fonts/unicode.lff.gz"))
	text := []rune("TeleSAPR Ø∅±°µ")
	var wg sync.WaitGroup
	got := make([][]*VectorGlyph, 8)
	for i := range got {
		wg.Go(func() {
			for _, r := range text {
				got[i] = append(got[i], f.Glyph(r))
			}
		})
	}
	wg.Wait()
	for i := range got {
		for j, g := range got[i] {
			if g != got[0][j] {
				t.Fatalf("goroutine %d: glyph %q parsed apart", i, text[j])
			}
		}
	}
}
