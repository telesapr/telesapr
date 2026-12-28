package ui

import (
	"testing"
	"unicode/utf8"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestGroupStateWords checks what the list of groups says of each way a
// group can come out, and that it fits the column.
func TestGroupStateWords(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	g := ss.SK.Group(ss.GW.activeGroupH())
	clean := *g
	for _, c := range []struct {
		name      string
		set       func()
		want      string
		attention bool
	}{
		{"nothing free", func() {}, "held", false},
		{"some free", func() { g.Solved.Dof = 4 }, "4 free", false},
		{"many free", func() { g.Solved.Dof = 1500 }, "999+ free", false},
		{"unsolvable", func() { g.Solved.How = core.SolveDidntConverge }, "can't solve", true},
		{"redundant", func() { g.Solved.How = core.SolveRedundantOkay }, "redundant", true},
		{"open", func() {
			g.Problem.Msg = "x"
			g.PolyError.How = int(core.PolyNotClosed)
		}, "open outline", true},
		{"crossing itself", func() {
			g.Problem.Msg = "x"
			g.PolyError.How = int(core.PolySelfIntersecting)
		}, "bad outline", true},
		{"an open sketch no solid is made from", func() { g.PolyError.How = int(core.PolyNotClosed) }, "held", false},
		{"no solid", func() { g.Type, g.Problem.Msg = sketch.GroupFillet, "x" }, "no solid", true},
		{"a link", func() { g.Type, g.LinkProblem = sketch.GroupLinked, "x" }, "link problem", true},
	} {
		*g = clean
		g.Solved.Dof = 0
		c.set()
		st := ss.groupState(g)
		if st.text != c.want || st.attention != c.attention {
			t.Errorf("%s: %q, attention %v; want %q, %v", c.name, st.text, st.attention, c.want, c.attention)
		}
		if n := utf8.RuneCountInString(st.text); n > groupStateWidth {
			t.Errorf("%q is %d characters, wider than the column's %d", st.text, n, groupStateWidth)
		}
	}

	// With the check of outlines off the words are of the solve alone.
	*g = clean
	g.Problem.Msg, g.PolyError.How = "x", int(core.PolyNotClosed)
	ss.CheckClosedContour = false
	if st := ss.groupState(g); st.attention || st.text == "open outline" || st.color != 'm' {
		t.Errorf("with the check off: %+v", st)
	}
}

// TestGroupsAttentionLink checks the line that counts the groups with a
// problem, and that its link opens the first of them.
func TestGroupsAttentionLink(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	tw := ss.TW
	tw.GoToScreen(screenListOfGroups)
	tw.Show()
	if shows(ss, "attention") {
		t.Fatal("a new drawing needs attention")
	}
	g := ss.SK.Group(ss.GW.activeGroupH())
	g.Problem.Msg, g.PolyError.How = "not closed", int(core.PolyNotClosed)
	tw.Show()
	if !shows(ss, "1 group needs attention:") {
		t.Fatal("the group with a problem is not counted")
	}
	clickText(t, ss, "show it")
	if tw.shown.screen != screenGroupInfo || tw.shown.group != g.H {
		t.Errorf("the link opened screen %d, group %v", tw.shown.screen, tw.shown.group)
	}
}
