package api

import "github.com/telesapr/telesapr/pkg/sketch"

// OutOfDateParts is the link groups, in the group order, that read a
// model whose saved solid is older than the parts it links: a part the
// model links was saved again after the model was. Open and save such a
// model, or have the link regenerate it (LinkGroup.SetRegenerate). A
// model saved before files recorded their parts is never listed.
func (m AssemblyMenu) OutOfDateParts() (groups []Group) {
	d := m.d
	d.read(func(sk *sketch.Sketch) {
		for _, c := range sk.LinksOutOfDate() {
			groups = append(groups, Group{d: d, H: c.Group})
		}
	})
	return groups
}

// OutOfDate is the files, as absolute paths, that the linked model's
// saved solid was made from and that changed since it was saved; nil
// when the solid the link read is as its parts are now, or the link
// regenerates the model.
func (v LinkGroup) OutOfDate() (files []string) {
	g := v.g
	g.d.read(func(sk *sketch.Sketch) {
		files = append(files, v.placed(sk, "OutOfDate").LinkOutOfDate...)
	})
	return files
}

// Regenerates reports whether the link regenerates the model it links
// (SetRegenerate), or passes it values, which regenerates it too.
func (v LinkGroup) Regenerates() (on bool) {
	g := v.g
	g.d.read(func(sk *sketch.Sketch) {
		on = v.placed(sk, "Regenerates").LinkOverridesKey() != ""
	})
	return on
}

// SetRegenerate has the link regenerate the model it links, with the
// model's own links read as their files are now, rather than read the
// solid the model was saved with: a model whose parts changed since it
// was saved is then as they are. With false the saved solid is read
// again. The file must be a model.
func (v LinkGroup) SetRegenerate(on bool) {
	g := v.g
	g.d.change(func(sk *sketch.Sketch) {
		v.placed(sk, "SetRegenerate")
		if err := sk.SetLinkRegenerate(g.H, on); err != nil {
			fail("%v", err)
		}
	})
}
