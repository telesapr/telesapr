package srf_test

import (
	"math"
	"math/rand/v2"
	"path/filepath"
	"slices"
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

// closedPath is a contour of straight sides through pts and back.
func closedPath(pts ...geom.Vector) []srf.SBezier {
	var out []srf.SBezier
	for i := range pts {
		out = append(out, srf.SBezierFrom2(pts[i], pts[(i+1)%len(pts)]))
	}
	return out
}

// TestUniteOutlinesOddFonts unites outlines as some fonts have them, at
// several sizes: contours that overlap but cross only where both have a
// corner, or not at all, one that runs against the others, and with curves
// that no profile can have, of no length or out and back along a line.
func TestUniteOutlinesOddFonts(t *testing.T) {
	t.Parallel()
	at := func(x, y float64) geom.Vector { return geom.Vector{X: x, Y: y} }
	square := box(0, 0, 10, 10, false)
	point := []srf.SBezier{srf.SBezierFrom3(at(10, 10), at(10, 10), at(10, 10))}
	back := []srf.SBezier{srf.SBezierFrom3(at(0, 0), at(0, 14), at(0, 10))}
	for _, c := range []struct {
		name   string
		letter []srf.SBezier
		curves int
		area   float64
	}{
		// By the winding number a contour inside another is a hole only
		// if it runs the other way.
		{"inside", append(square[:4:4], box(3, 3, 7, 7, false)...), 4, 100},
		{"crossing at corners", append(square[:4:4], closedPath(at(0, 0), at(-2, 12), at(10, 10), at(6, 4))...), 4, 120},
		{"a stem turned", append(square[:4:4], box(3, -8, 5, 0, true)...), 8, 116},
		{"no length", append(slices.Concat(square[:2], point, square[2:]), box(5, 5, 15, 15, false)...), 8, 175},
		{"a point alone", slices.Concat(square, point, box(5, 5, 15, 15, false)), 8, 175},
		{"out and back", slices.Concat(back, square[1:], box(5, 5, 15, 15, false)), 8, 175},
	} {
		for _, size := range []float64{0.5, 10, 300} {
			letter := make([]srf.SBezier, len(c.letter))
			for i, sb := range c.letter {
				for k := range sb.Ctrl {
					sb.Ctrl[k] = sb.Ctrl[k].ScaledBy(size / 10)
				}
				letter[i] = sb
			}
			got := srf.UniteOutlines(letter, geom.Vector{}, geom.Vector{X: size}, geom.Vector{Y: size})
			area := 0.0
			for i := range got {
				a, b := got[i].Start(), got[i].Finish()
				area -= (a.X*b.Y - a.Y*b.X) / 2 * (10 / size) * (10 / size)
			}
			if len(got) != c.curves || math.Abs(area-c.area) > 1e-9 {
				t.Errorf("%s, %g high: %d curves around %.6f, want %d around %.6f", c.name, size, len(got), area, c.curves, c.area)
			}
		}
	}
}

// TestUniteOutlinesLeavesPoints gives a letter that overlaps nothing back
// as the font has it, a curve of no length with it.
func TestUniteOutlinesLeavesPoints(t *testing.T) {
	t.Parallel()
	at := geom.Vector{X: 10, Y: 10}
	letter := append(box(0, 0, 10, 10, false), srf.SBezierFrom2(at, at))
	if got := srf.UniteOutlines(letter, geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10}); len(got) != 5 {
		t.Errorf("%d curves, want the letter's 5", len(got))
	}
	back := srf.SBezierFrom3(geom.Vector{}, geom.Vector{Y: 14}, geom.Vector{Y: 10})
	got := srf.ProfileOutline(append([]srf.SBezier{back}, letter[1:]...))
	if len(got) != 4 || got[0].Degree != 1 {
		t.Errorf("%d curves for a profile, the first of degree %d, want 4 lines", len(got), got[0].Degree)
	}
}

// TestUniteOutlinesNeighboursCross unites a letter one of whose curves
// comes back across the side before it, as far as it does.
func TestUniteOutlinesNeighboursCross(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(3, 4))
	for _, out := range []float64{-1, -4, -8} {
		letter := []srf.SBezier{
			srf.SBezierFrom2(geom.Vector{}, geom.Vector{Y: 10}),
			srf.SBezierFrom3(geom.Vector{Y: 10}, geom.Vector{X: out, Y: 10}, geom.Vector{X: 10, Y: 6}),
			srf.SBezierFrom2(geom.Vector{X: 10, Y: 6}, geom.Vector{X: 10}),
			srf.SBezierFrom2(geom.Vector{X: 10}, geom.Vector{}),
		}
		got := srf.UniteOutlines(letter, geom.Vector{}, geom.Vector{X: 10}, geom.Vector{Y: 10})
		if len(got) != 6 {
			t.Errorf("%g out: %d curves, want each of the two that cross in two", out, len(got))
		}
		checkUnion(t, "out", letter, got, rnd)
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
