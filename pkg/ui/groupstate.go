package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// groupState is what the list of groups says of a group, in words that
// fit its column (groupStateWidth), and in a colour of the text window.
type groupState struct {
	text  string
	color byte
	// attention is set on a group with something to put right.
	attention bool
}

// groupStateWidth is the width of the list's state column, in
// characters: that of its longest word, "open outline".
const groupStateWidth = 12

// groupState says how group g came out of the last regeneration: what
// is wrong with it, or how much of it is still free.
func (ss *Application) groupState(g *sketch.Group) groupState {
	sk := ss.SK
	// A group after the active one that a change before it left as it
	// was says so, not what it said then.
	if sk.LeftAsBefore(g.H) {
		return groupState{text: "old", color: 'd'}
	}
	if !g.IsSolvedOkay() {
		if g.Solved.How == core.SolveRedundantOkay {
			return groupState{text: "redundant", color: 'x', attention: true}
		}
		return groupState{text: "can't solve", color: 'x', attention: true}
	}
	st := groupState{text: "held", color: 's'}
	if dof := g.Solved.Dof; dof > 999 {
		st = groupState{text: "999+ free", color: 'i'}
	} else if dof > 0 {
		st = groupState{text: fmt.Sprintf("%d free", dof), color: 'i'}
	}
	if what := ss.groupWarning(g); what != "" {
		st.color = 'm'
		// With the check of outlines off, the colour alone tells.
		if ss.CheckClosedContour {
			st.text, st.attention = what, true
		}
	}
	return st
}

// groupWarning names what is wrong with a group that solved; "" for
// nothing.
func (ss *Application) groupWarning(g *sketch.Group) string {
	sk := ss.SK
	// A sketch whose contour is not good says so in its Problem, which
	// it has only when a solid is made from it: a sweep's path or a
	// drawing's sketch is open by design.
	if g.Type == sketch.GroupExtrude || g.Type == sketch.GroupLathe {
		if how := outlineWarning(sk.Group(g.OpA)); how != "" {
			return how
		}
	}
	switch {
	case g.Problem.Msg != "":
		if g.Type == sketch.GroupDrawingWorkplane || g.Type == sketch.GroupDrawing3D {
			if how := outlineWarning(g); how != "" {
				return how
			}
			return "problem"
		}
		return "no solid"
	case g.LinkProblem != "":
		return "link problem"
	case len(sk.LeftOutEdgeNames(g.H)) > 0:
		return "edges lost"
	}
	return ""
}

// outlineWarning names what is wrong with a sketch's outline; "" for a
// good one.
func outlineWarning(g *sketch.Group) string {
	switch core.PolyError(g.PolyError.How) {
	case core.PolyGood:
		return ""
	case core.PolyNotClosed:
		return "open outline"
	}
	return "bad outline"
}

// threadState is the state of a screw thread's groups as one: the first
// that failed, else the first with a warning, and the group it is of.
func (ss *Application) threadState(members []core.HGroup) (groupState, core.HGroup) {
	last := members[len(members)-1]
	at := last
	st := groupState{text: "held", color: 's'}
	for _, h := range members {
		g := ss.SK.Group(h)
		s := ss.groupState(g)
		if s.color != 'x' && s.text != "old" && g.BooleanFailed {
			s = groupState{text: "broken solid", color: 'm', attention: true}
		}
		switch {
		case s.text == "old":
			return s, h
		case s.color == 'x' && st.color != 'x', s.color == 'm' && st.color == 's':
			st, at = s, h
		}
	}
	return st, at
}

// ScreenGroupState opens the screen that says more of the state of
// group v: how it failed to solve, or else its own screen, where a
// problem is written.
func (tw *textWindow) ScreenGroupState(link int, v uint32) {
	if g := tw.ss.SK.Group(core.HGroup{V: v}); !g.IsSolvedOkay() {
		tw.ScreenHowGroupSolved(link, v)
		return
	}
	tw.ScreenSelectGroup(link, v)
}

// showGroupsAttention says how many of the list's rows have something
// to put right, with a link to the first: what the others say is often
// for want of it.
func (tw *textWindow) showGroupsAttention(hs []core.HGroup) {
	switch len(hs) {
	case 0:
		return
	case 1:
		tw.Printf(true, "  %Fx1 group needs attention:%E %Fl%Ll%D%fshow it%E", hs[0].V, lf(tw.ScreenGroupState))
		return
	}
	tw.Printf(true, "  %Fx%d groups need attention:%E %Fl%Ll%D%fshow the first%E", len(hs), hs[0].V, lf(tw.ScreenGroupState))
}

// padTo is the spaces that fill s to n characters.
func padTo(s string, n int) string {
	return strings.Repeat(" ", max(0, n-utf8.RuneCountInString(s)))
}
