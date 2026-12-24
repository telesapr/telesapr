package srf_test

import (
	"math"
	"math/rand/v2"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/ttf"
)

// outlinePwl is the curves as fine straight pieces.
func outlinePwl(curves []srf.SBezier) [][2]geom.Vector {
	var out [][2]geom.Vector
	for i := range curves {
		n := 1
		if curves[i].Degree > 1 {
			n = 40
		}
		for k := range n {
			out = append(out, [2]geom.Vector{curves[i].PointAt(float64(k) / float64(n)), curves[i].PointAt(float64(k+1) / float64(n))})
		}
	}
	return out
}

// windingOf is how often the pieces go around p.
func windingOf(pwl [][2]geom.Vector, p geom.Vector) int {
	n := 0
	for _, e := range pwl {
		a, b := e[0], e[1]
		if (a.Y <= p.Y) == (b.Y <= p.Y) || a.X+(b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y) < p.X {
			continue
		}
		if b.Y > a.Y {
			n++
		} else {
			n--
		}
	}
	return n
}

// checkUnion compares a united text with the text at a grid of points:
// around each the outline goes once where the text's own go at all, and
// it crosses itself nowhere.
func checkUnion(t *testing.T, name string, before, after []srf.SBezier, rnd *rand.Rand) bool {
	t.Helper()
	was, is := outlinePwl(before), outlinePwl(after)
	lo, hi := geom.Vector{X: 1e9, Y: 1e9}, geom.Vector{X: -1e9, Y: -1e9}
	for _, e := range was {
		lo.X, lo.Y = min(lo.X, e[0].X), min(lo.Y, e[0].Y)
		hi.X, hi.Y = max(hi.X, e[0].X), max(hi.Y, e[0].Y)
	}
	bad := 0
	for range 150 {
		p := geom.Vector{X: lo.X + rnd.Float64()*(hi.X-lo.X), Y: lo.Y + rnd.Float64()*(hi.Y-lo.Y)}
		w := windingOf(is, p)
		if (windingOf(was, p) != 0) != (w != 0) || w < -1 || w > 1 {
			bad++
		}
	}
	// A point nearer to a curve than its pieces are may be told wrong.
	if bad > 1 {
		t.Errorf("%s: %d of 150 points are not as in the text", name, bad)
		return false
	}
	return true
}

// box is a letter: a rectangle, or a hole in one if it runs the other way.
func box(x0, y0, x1, y1 float64, hole bool) []srf.SBezier {
	p := []geom.Vector{{X: x0, Y: y0}, {X: x0, Y: y1}, {X: x1, Y: y1}, {X: x1, Y: y0}}
	var out []srf.SBezier
	for i := range p {
		a, b := i, (i+1)%4
		if hole {
			a, b = (4-i)%4, 3-i
		}
		out = append(out, srf.SBezierFrom2(p[a], p[b]))
	}
	return out
}

// TestUniteOutlinesBoxes unites letters made of rectangles in the ways
// two can lie: crossing, sharing a side whole or in part, a hole covered
// by a neighbour in part or whole, and the same letter twice.
func TestUniteOutlinesBoxes(t *testing.T) {
	t.Parallel()
	frame := append(box(0, 0, 10, 10, false), box(3, 3, 7, 7, true)...)
	for _, c := range []struct {
		name   string
		letter []srf.SBezier
		curves int
		area   float64
	}{
		{"apart", append(box(0, 0, 4, 10, false), box(5, 0, 9, 10, false)...), 8, 80},
		{"crossing", append(box(0, 0, 4, 10, false), box(3, 5, 9, 12, false)...), 8, 40 + 42 - 5},
		{"a side in part", append(box(0, 0, 4, 10, false), box(4, 2, 9, 8, false)...), 8, 40 + 30},
		{"a side whole", append(box(0, 0, 4, 10, false), box(4, 0, 9, 10, false)...), 6, 90},
		{"overlap in line", append(box(0, 0, 4, 10, false), box(3, 0, 9, 10, false)...), 6, 90},
		{"twice", append(box(0, 0, 4, 10, false), box(0, 0, 4, 10, false)...), 4, 40},
		{"over a hole", append(frame[:8:8], box(5, 4, 15, 6, false)...), 16, 100 - 16 + 4 + 10},
		{"a hole covered", append(frame[:8:8], box(2, 2, 12, 8, false)...), 8, 112},
	} {
		got := srf.UniteOutlines(c.letter, geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10})
		area := 0.0
		for i := range got {
			a, b := got[i].Start(), got[i].Finish()
			area -= (a.X*b.Y - a.Y*b.X) / 2
		}
		if len(got) != c.curves || math.Abs(area-c.area) > 1e-9 {
			t.Errorf("%s: %d curves around %.6f, want %d around %.6f", c.name, len(got), area, c.curves, c.area)
		}
	}
	// A stroke font's letters go out and back: there's nothing to unite.
	stroke := []srf.SBezier{srf.SBezierFrom2(geom.Vector{}, geom.Vector{Y: 10}), srf.SBezierFrom2(geom.Vector{Y: 10}, geom.Vector{})}
	bar := []srf.SBezier{srf.SBezierFrom2(geom.Vector{X: -3, Y: 5}, geom.Vector{X: 3, Y: 5}), srf.SBezierFrom2(geom.Vector{X: 3, Y: 5}, geom.Vector{X: -3, Y: 5})}
	if got := srf.UniteOutlines(append(stroke, bar...), geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10}); len(got) != 4 {
		t.Errorf("a stroke font's letter came back as %d curves", len(got))
	}
}

// TestUniteOutlinesSweep sets letters of a font so that each runs into the
// one before, at random, and compares each union with the letters at
// random points. A text given back as it was must have no overlap.
func TestUniteOutlinesSweep(t *testing.T) {
	t.Parallel()
	const font = "Gentium-R.ttf"
	fl := ttf.NewFontList([]string{filepath.Join("..", "..", "testdata", font)})
	if fl.LoadFont(font) == nil {
		t.Fatal("no font")
	}
	const letters = "ABCDEFGHKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789&@$%"
	rnd := rand.New(rand.NewPCG(1, 2))
	cases, left, wrong := 1500, 0, 0
	if testing.Short() {
		cases = 200
	}
	for range cases {
		var list srf.SBezierList
		x, text := 0.0, ""
		for range 2 + rnd.IntN(4) {
			s := string(letters[rnd.IntN(len(letters))])
			text += s
			fl.PlotString(font, s, srf.OutlineInto{List: &list}, false, geom.Vector{X: x}, geom.Vector{X: 10}, geom.Vector{Y: 10})
			x += fl.AspectRatio(font, s, false) * 10 * (0.3 + 0.6*rnd.Float64())
		}
		got := srf.UniteOutlines(list.Curves, geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10})
		if len(got) == len(list.Curves) && &got[0] == &list.Curves[0] {
			left++
		}
		if !checkUnion(t, text, list.Curves, got, rnd) {
			wrong++
		}
	}
	t.Logf("%d texts: %d left as they were, %d wrong", cases, left, wrong)
	if left > cases/4 {
		t.Errorf("%d of %d texts were left as they were: the sweep tries nothing", left, cases)
	}
}
