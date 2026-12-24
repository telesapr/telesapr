package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestFillLeavesHoles writes a square with a square hole in it. In one
// filled style both are one path, filled between them, as in the window;
// the hole in a style of its own isn't one of the square, and each is a
// path, as is every loop of a style without a fill.
func TestFillLeavesHoles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const plain, filled, other = core.StyleFirstCustom, core.StyleFirstCustom + 1, core.StyleFirstCustom + 2
	for _, c := range []struct {
		name         string
		outer, inner uint32
		// want is, for each format, how often each text is in the file.
		want map[string]map[string]int
	}{
		{"one style", filled, filled, map[string]map[string]int{
			"svg": {"<path": 1, "fill-rule='evenodd'": 1, "Z": 2},
			"pdf": {"b*\r\n": 1, "h\r\n": 1, "b\r\n": 0, "S\r\n": 0},
			"eps": {"newpath": 1, "eofill": 1, "stroke grestore": 1},
		}},
		{"own style", filled, other, map[string]map[string]int{
			"svg": {"<path": 2, "evenodd": 0, "Z": 2, "fill='": 1},
			"pdf": {"b\r\n": 1, "h\r\n": 0, "S\r\n": 1},
			"eps": {"newpath": 2, "eofill": 0, "fill": 1},
		}},
		{"no fill", plain, plain, map[string]map[string]int{
			"svg": {"<path": 2, "evenodd": 0, "Z": 2, "fill='": 0},
			"pdf": {"b\r\n": 0, "S\r\n": 2},
			"eps": {"newpath": 2, "fill": 0},
		}},
	} {
		for ext, want := range c.want {
			sk := sketch.NewSketch()
			for v, fill := range map[uint32]bool{plain: false, filled: true, other: false} {
				s := sk.StyleGet(core.HStyle{V: v})
				s.Filled, s.FillColor = fill, core.NewRGBA(200, 200, 0, 255)
				s.Color = core.NewRGBA(uint8(80*(v-plain)), 0, 100, 255)
			}
			var warnings []string
			path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "-")+"."+ext)
			out, err := NewWriter(path, sk, options(&warnings))
			if err != nil {
				t.Fatal(err)
			}
			var edges srf.SEdgeList
			square := func(lo, hi float64, style uint32) {
				p := []geom.Vector{{X: lo, Y: lo}, {X: hi, Y: lo}, {X: hi, Y: hi}, {X: lo, Y: hi}}
				for i := range p {
					edges.AddEdge(p[i], p[(i+1)%4], int(style), 0, 0)
				}
			}
			square(0, 30, c.outer)
			square(10, 20, c.inner)
			u, v := geom.Vector{X: 1}, geom.Vector{Y: 1}
			out.SetModelviewProjection(u, v, u.Cross(v), geom.Vector{}, 0, 1)
			if err := WriteCurves(&edges, &srf.SBezierList{}, &srf.SMesh{}, srf.Tol(0.1, 64), out); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for text, n := range want {
				if got := strings.Count(string(data), text); got != n {
					t.Errorf("%s, %s: %q %d times, want %d", c.name, ext, text, got, n)
				}
			}
		}
	}
}
