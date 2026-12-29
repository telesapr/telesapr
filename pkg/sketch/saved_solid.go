package sketch

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A file holds the solid of its last group, for the files that link it.
// The window draws that solid as soon as the file is read, and has the
// solids of every group made behind it by a ShellJob: a model of many
// Booleans is seen in a fraction of the time it takes to make. The saved
// solid is only drawn. No group holds it as its own, since it says
// nothing of the groups before the last, so what reads a group's solid
// finds none until the job has ended, and the window waits for the job
// before it does anything that reads one (Application.settleOpened).

// savedSolid is the solid a file held, drawn until the model's own is
// made.
type savedSolid struct {
	// from is the group that made the solid, the last that makes one: it
	// is the solid of that group and of those after it.
	from  core.HGroup
	mesh  srf.SMesh
	shell srf.SShell
}

// ShowSaved has the solid a file held, its mesh and shell, drawn for the
// model just read from it until the model's own solids are made, and
// reports whether it will be. It will not where the file holds none, where
// the active group comes before the group that made it, nor where the
// file was damaged, when the model may no longer be the one it is of.
func (sk *Sketch) ShowSaved(mesh srf.SMesh, shell srf.SShell) bool {
	sk.saved = nil
	if len(mesh.Triangles) == 0 && len(shell.Surface) == 0 ||
		len(sk.Mended) > 0 || len(sk.BrokenReferences) > 0 {
		return false
	}
	sk.orderGroups()
	sk.markSuppressed()
	var from *Group
	for _, h := range sk.GroupOrder {
		g := sk.Group(h)
		if g.SuppressedBy.V == 0 && !g.Suppress && (g.IsMeshGroup() || g.IsCopyGroup() || g.Type == GroupLinked) {
			from = g
		}
	}
	if from == nil {
		return false
	}
	if active := sk.Group(sk.ActiveGroup()); active == nil || active.Order < from.Order {
		return false
	}
	sk.saved = &savedSolid{from: from.H, mesh: mesh, shell: shell}
	for i := range sk.Groups {
		if g := &sk.Groups[i]; g.H.V != HGroupReferences {
			g.ShellsStale, g.DisplayDirty = true, true
		}
	}
	return true
}

// ShowsSaved reports whether the solid of the file is drawn, the model's
// own not being made yet.
func (sk *Sketch) ShowsSaved() bool { return sk.saved != nil }

// savedFor is the saved solid where it is what group g shows, or nil.
func (sk *Sketch) savedFor(g *Group) *savedSolid {
	s := sk.saved
	if s == nil || !g.ShellsStale {
		return nil
	}
	if from := sk.Group(s.from); from == nil || g.Order < from.Order {
		return nil
	}
	return s
}

// forgetSaved lets the saved solid go once the group that made it, and so
// each before it, has its own.
func (sk *Sketch) forgetSaved() {
	if sk.saved == nil {
		return
	}
	if from := sk.Group(sk.saved.from); from != nil && from.ShellsStale || from == nil && sk.AnyShellsStale() {
		return
	}
	sk.saved = nil
	for i := range sk.Groups {
		sk.Groups[i].DisplayDirty = true
	}
}
