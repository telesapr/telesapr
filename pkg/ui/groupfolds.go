package ui

import (
	"strings"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// A group's screen starts with what most users change: how its solid is
// put with the ones before it, and its size. How it looks and the
// switches few need are folded into a row each, which says what is set in
// it, so that nothing set is out of sight.

// groupFold is one of those rows.
type groupFold uint32

const (
	foldLooks groupFold = iota
	foldAdvanced
	numGroupFolds
)

// ScreenToggleGroupFold opens fold v of the groups' screens, or closes
// it.
func (tw *textWindow) ScreenToggleGroupFold(link int, v uint32) {
	if v < uint32(numGroupFolds) {
		tw.foldOpen[v] = !tw.foldOpen[v]
	}
}

// showFold shows the row of fold f and reports whether it is open;
// folded, it says what is set in it.
func (tw *textWindow) showFold(f groupFold, title string, set []string) bool {
	open := tw.foldOpen[f]
	mark, summary := "[+]", strings.Join(set, ", ")
	if open {
		mark, summary = "[−]", ""
	}
	if summary != "" {
		summary += " "
	}
	tw.Printf(false, " %Ft%s%E  %s%Fl%Ll%D%f"+mark+"%E", title, summary, uint32(f), lf(tw.ScreenToggleGroupFold))
	return open
}

// combineFirst reports whether group g's screen starts with how its solid
// is put with the ones before it: the groups made from a sketch, or as
// copies, whose own settings follow it. The others show it after theirs.
func combineFirst(g *sketch.Group) bool {
	switch g.Type {
	case sketch.GroupExtrude, sketch.GroupLathe, sketch.GroupRevolve, sketch.GroupHelix,
		sketch.GroupTranslate, sketch.GroupRotate:
		return true
	}
	return false
}

// showCombine shows how a group's solid is put with the ones before it,
// for a group that has the choice (Group.HasCombine) and does not show it
// in lines of its own, as a wrap's raised or sunk.
func (tw *textWindow) showCombine(g *sketch.Group) {
	if !g.HasAppearance() || !g.HasCombine() || g.Type == sketch.GroupWrap {
		return
	}
	choice := func(c sketch.CombineAs) []any {
		return []any{lf(tw.ScreenChangeGroupOption), c, radioMark(g.MeshCombine == c)}
	}
	tw.Printf(false, "%Ba   %f%D%Lc%Fd%s add material%E  %f%D%Lc%Fd%s cut into the solid%E",
		append(choice(sketch.CombineUnion), choice(sketch.CombineDifference)...)...)
	tw.Printf(false, "%Ba   %f%D%Lc%Fd%s intersect%E     %f%D%Lc%Fd%s assemble%E",
		append(choice(sketch.CombineIntersection), choice(sketch.CombineAssemble)...)...)
}

// advancedSet are the switches of the advanced fold that are on.
func advancedSet(g *sketch.Group) []string {
	var out []string
	for _, s := range []struct {
		on   bool
		name string
	}{
		{g.ForceToMesh, "forced to a mesh"},
		{g.RelaxConstraints, "constraints relaxed"},
		{g.AllowRedundant, "redundant allowed"},
		{g.SuppressDofCalculation, "no dof calculation"},
		{g.AllDimsReference, "dimensions as reference"},
	} {
		if s.on {
			out = append(out, s.name)
		}
	}
	return out
}
