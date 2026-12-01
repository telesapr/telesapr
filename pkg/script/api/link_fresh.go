package api

import (
	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// ChangedParts is the link groups whose files changed on disk since the
// links were read, in the group order: a part saved again, or one that
// was missing and is there now. A link that passes values into a model
// counts the files that model links as its own. It only looks at the
// files' sizes and times, reading none.
func (m AssemblyMenu) ChangedParts() (groups []Group) {
	d := m.d
	d.h.Run(func() {
		for _, c := range d.h.Sketch().LinksChangedOnDisk() {
			groups = append(groups, Group{d: d, H: c.Group})
		}
	})
	return groups
}

// ReloadChanged reads again the links whose files changed on disk
// (ChangedParts) and returns their groups. It is no step of undo: the
// model is as it was, and the next read regenerates it with what the
// files hold now.
func (m AssemblyMenu) ReloadChanged() (groups []Group) {
	d := m.d
	d.h.Run(func() {
		hgs, err := d.h.Sketch().ReloadLinksChangedOnDisk()
		if err != nil {
			fail("%v", err)
		}
		for _, hg := range hgs {
			groups = append(groups, Group{d: d, H: hg})
		}
	})
	return groups
}

// ChangedOnDisk is the files the link read that changed on disk since,
// as absolute paths: its own file, and for a link that passes values
// into a model the files that model links; nil when none did.
func (v LinkGroup) ChangedOnDisk() (files []string) {
	g := v.g
	g.d.h.Run(func() {
		sk := g.d.h.Sketch()
		g.mustBe(g.get(sk), sketch.GroupLinked, "ChangedOnDisk")
		for _, c := range sk.LinksChangedOnDisk() {
			if c.Group == g.H {
				files = c.Files
			}
		}
	})
	return files
}

// Reload reads the linked file again, changed on disk or not, as
// ReloadChanged does for the changed ones; it is no step of undo.
func (v LinkGroup) Reload() {
	g := v.g
	g.d.h.Run(func() {
		sk := g.d.h.Sketch()
		g.mustBe(g.get(sk), sketch.GroupLinked, "Reload")
		if err := sk.ReloadLinks([]core.HGroup{g.H}); err != nil {
			fail("%v", err)
		}
	})
}
