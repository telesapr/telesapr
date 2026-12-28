package ui

import (
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform/headless"
)

// wrapApp is an application whose property browser shows cols
// characters.
func wrapApp(t *testing.T, cols int) *textWindow {
	t.Helper()
	ss, _ := newTestApp(t)
	ss.TW.window.(*headless.Window).Width = float64(leftMargin + cols*charWidth)
	ss.TW.ClearScreen()
	ss.TW.Printf(false, "header")
	return ss.TW
}

// rowTexts are the rows below the header, without the blanks at their
// ends.
func rowTexts(tw *textWindow) []string {
	var out []string
	for r := 1; r < tw.rows; r++ {
		out = append(out, strings.TrimRight(string(tw.lines[r].text[:]), " "))
	}
	return out
}

func TestLinesWrap(t *testing.T) {
	t.Parallel()
	nop := lf(func(int, uint32) {})
	for _, c := range []struct {
		name   string
		cols   int
		format string
		args   []any
		want   []string
	}{
		{"fits", 30, "   radius 8.00 %Ll%f[change]%E", []any{nop}, []string{"   radius 8.00 [change]"}},
		{"at a space, indented", 30, "  the edge between two faces of the block", nil,
			[]string{"  the edge between two faces", "    of the block"}},
		{"at a wide gap before a nearer space", 30, "  one two three four  five six seven", nil,
			[]string{"  one two three four", "    five six seven"}},
		{"not in a link", 30, "   the name of an edge %Ll%f[own radius]%E", []any{nop},
			[]string{"   the name of an edge", "     [own radius]"}},
		{"a box stays by its label", 30, "  something of some width " + checkTrue + " label", nil,
			[]string{"  something of some width", "    " + checkTrue + " label"}},
		{"a word too long", 30, "  " + strings.Repeat("x", 40), nil,
			[]string{"  " + strings.Repeat("x", 28), "    " + strings.Repeat("x", 12)}},
	} {
		tw := wrapApp(t, c.cols)
		tw.Printf(false, c.format, c.args...)
		got := rowTexts(tw)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
		for _, l := range got {
			if n := len([]rune(l)); n > c.cols {
				t.Errorf("%s: a row of %d characters in %d", c.name, n, c.cols)
			}
		}
	}
}

// TestHeaderCutNotWrapped checks that the header, over the icons, stays
// one row.
func TestHeaderCutNotWrapped(t *testing.T) {
	t.Parallel()
	tw := wrapApp(t, 30)
	tw.ClearScreen()
	tw.Printf(false, " home > a group with a long name, in a plane")
	if tw.rows != 1 || !strings.HasSuffix(strings.TrimRight(string(tw.lines[0].text[:]), " "), "…") {
		t.Errorf("%d rows, the first %q", tw.rows, string(tw.lines[0].text[:]))
	}
}

// TestNothingPastTheEdge shows a group's screen in a narrow window and
// checks that every link is where it can be clicked, that the rows are
// laid out again when the window is resized, and that cellShown finds a
// cell of a line that is broken over two rows.
func TestNothingPastTheEdge(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	for _, line := range []string{"key r", "move 200 200", "down L 200 200", "up L 200 200", "move 380 330",
		"down L 380 330", "up L 380 330", "key esc", "key x shift"} {
		r.step(line)
		r.settle()
	}
	r.step("click-tw [+] @ looks")
	r.settle()
	tw := r.ss.TW
	rows := tw.rows
	r.tw().Width = 370
	tw.Paint()
	r.settle()
	if tw.rows <= rows {
		t.Fatalf("%d rows at 370 pixels, %d at 600: not laid out again", tw.rows, rows)
	}
	for row := 1; row < tw.rows; row++ {
		for c := tw.cols(); c < maxCols; c++ {
			if tw.lines[row].text[c] != ' ' {
				t.Fatalf("row %d goes past the edge: %q", row, string(tw.lines[row].text[:]))
			}
		}
	}
	at := -1
	for i := range tw.rows {
		if runesIndex(tw.lines[i].text[:], []rune("metal")) >= 0 {
			at = i
		}
	}
	if at < 0 || !tw.lines[at].runsOn {
		t.Fatalf("the last appearance is not on a row that runs on (row %d)", at)
	}
	row, col := tw.cellShown(at, tw.lines[at].start+3)
	if row != at || col != tw.lines[at].indent+3 {
		t.Errorf("a cell of the wrapped row is shown at row %d col %d; the row is %d", row, col, at)
	}
}
