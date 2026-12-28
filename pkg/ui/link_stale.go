package ui

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// A linked model whose saved solid is older than the parts it links:
// the window's side of Sketch.LinksOutOfDate and SetLinkRegenerate.

// showLinksOutOfDate is the home screen's row that says how many links
// read a model older than its parts, with a link to the list of parts;
// none when no link did.
func (tw *textWindow) showLinksOutOfDate() {
	n := len(tw.ss.SK.LinksOutOfDate())
	if n == 0 {
		return
	}
	what := "linked model is"
	if n > 1 {
		what = "linked models are"
	}
	tw.Printf(false, "  %Fx%d %s older than its parts%E %Fl%Lt%f[parts]%E", n, what, lf(tw.ScreenShowParts))
}

// showLinkOutOfDate is the link group screen's rows that say the model
// it read is older than its parts, which they name, with a link to
// regenerate it here.
func (tw *textWindow) showLinkOutOfDate(g *sketch.Group) {
	if len(g.LinkOutOfDate) == 0 {
		return
	}
	tw.Printf(false, "   %Fxits parts changed since it was saved:%E")
	for _, f := range g.LinkOutOfDate {
		for _, line := range wrapPath("'"+sketch.RelativePath(tw.ss.SaveFile, f)+"'", tw.cols()-7) {
			tw.Printf(false, "     %Fd%s%E", line)
		}
	}
	tw.Printf(false, "   %Fxopen and save it, or%E %Fl%Lr%f%D[regenerate it here]%E",
		lf(tw.ScreenChangeLinkRegenerate), g.H.V)
}

// showLinkRegenerate is the link screen's row that chooses whether a
// model is read as saved or regenerated; none for a model the link
// passes values, which always regenerate it.
func (tw *textWindow) showLinkRegenerate(g *sketch.Group) {
	if !g.LinkModelRead || g.IsParametricLink() {
		return
	}
	tw.Printf(false, "%Bd   %Ftmodel%E %f%D%Ls%Fd%s as saved%E  %f%D%Lr%Fd%s regenerated%E",
		lf(tw.ScreenChangeLinkRegenerate), g.H.V, radioMark(!g.LinkRegenerate),
		lf(tw.ScreenChangeLinkRegenerate), g.H.V, radioMark(g.LinkRegenerate))
}

// ScreenChangeLinkRegenerate has link group v regenerate its model
// ('r') or read it as saved ('s').
func (tw *textWindow) ScreenChangeLinkRegenerate(link int, v uint32) {
	ss := tw.ss
	g := ss.SK.Group(core.HGroup{V: v})
	if g == nil || g.Type != sketch.GroupLinked {
		return
	}
	on := link == 'r'
	if on == g.LinkRegenerate {
		return
	}
	ss.changeLink(func(sk *sketch.Sketch) error { return sk.SetLinkRegenerate(g.H, on) })
}
