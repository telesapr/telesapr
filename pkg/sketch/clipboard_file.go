package sketch

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
)

// clipboardFormat numbers what Encode writes. The kinds of requests and
// constraints are in it by number, so it goes up when those change too.
const clipboardFormat = 1

// clipboardFile is the clipboard as another window reads it.
type clipboardFile struct {
	Format int
	Clipboard
}

// Encode writes the clipboard for another window of the program to paste
// (DecodeClipboard).
func (c *Clipboard) Encode() ([]byte, error) {
	return json.Marshal(clipboardFile{clipboardFormat, *c})
}

// DecodeClipboard reads what Encode wrote. What another version of the
// program wrote, or what this one couldn't paste, is an error.
func DecodeClipboard(data []byte) (Clipboard, error) {
	var f clipboardFile
	if err := json.Unmarshal(data, &f); err != nil {
		return Clipboard{}, fmt.Errorf("reading the clipboard: %w", err)
	}
	if f.Format != clipboardFormat {
		return Clipboard{}, fmt.Errorf("the clipboard is of format %d, not %d", f.Format, clipboardFormat)
	}
	c := f.Clipboard
	c.Foreign = true
	for i := range c.Requests {
		r := &c.Requests[i]
		if r.ExtraPoints < 0 || r.ExtraPoints > core.MaxPointsInEntity-4 {
			return Clipboard{}, fmt.Errorf("a copied request has %d points more", r.ExtraPoints)
		}
		if _, _, _, _, ok := getRequestInfo(r.Type, r.ExtraPoints); !ok || r.Type == RequestWorkplane {
			return Clipboard{}, fmt.Errorf("a copied request is of kind %d", r.Type)
		}
	}
	for i := range c.Constraints {
		k := &c.Constraints[i]
		for _, he := range []core.HEntity{k.PtA, k.PtB, k.EntityA, k.EntityB, k.EntityC, k.EntityD} {
			if !c.ContainsEntity(he) {
				return Clipboard{}, errors.New("a copied constraint is on something that was not copied")
			}
		}
		if err := c.checkNeeded(k); err != nil {
			return Clipboard{}, err
		}
	}
	return c, nil
}

// checkNeeded refuses a constraint whose equations take for granted what
// it is on, and which is on something else; the others make do with what
// they are given. A copied selection has none, but the text may be from
// anywhere.
func (c *Clipboard) checkNeeded(k *core.Constraint) error {
	switch k.Type {
	case core.ConstraintPtOnLine, core.ConstraintPtOnSegment, core.ConstraintPtOnCubic:
		if k.PtA == core.NoEntity {
			return fmt.Errorf("a copied constraint of kind %d has no point", k.Type)
		}
	case core.ConstraintGear, core.ConstraintRack:
	default:
		return nil
	}
	for i, role := range constraintRoles(k.Type) {
		he := [...]core.HEntity{k.EntityA, k.EntityB, k.EntityC, k.EntityD}[i]
		at := slices.IndexFunc(c.Requests, func(r ClipboardRequest) bool { return r.OldEnt == he })
		if role == mendAny {
			continue
		}
		if at >= 0 {
			typ, _, _, _, _ := getRequestInfo(c.Requests[at].Type, 0)
			if role.fits(&core.Entity{Type: typ}) {
				continue
			}
		}
		return fmt.Errorf("a copied constraint of kind %d is not on %s", k.Type, role)
	}
	return nil
}

// copyStyles puts on the clipboard the styles of the user's own that what
// was copied has, for a drawing that has them not.
func (sk *Sketch) copyStyles() {
	cb := &sk.Clipboard
	seen := map[core.HStyle]bool{}
	add := func(h core.HStyle) {
		if h.V < core.StyleFirstCustom || seen[h] {
			return
		}
		seen[h] = true
		cb.Styles = append(cb.Styles, *sk.StyleGet(h))
	}
	for i := range cb.Requests {
		add(cb.Requests[i].Style)
	}
	for i := range cb.Constraints {
		add(cb.Constraints[i].Disp.Style)
	}
}

// pastedStyles is the style here for each on the clipboard: the one it was
// copied with, if that was here and still is, whatever it looks like now;
// else one that looks and is named the same, or a new one.
func (sk *Sketch) pastedStyles() map[core.HStyle]core.HStyle {
	out := map[core.HStyle]core.HStyle{}
	cb := &sk.Clipboard
	for _, s := range cb.Styles {
		same := func(t *core.Style) bool {
			u := *t
			u.Tag, u.H = s.Tag, s.H
			return u == s
		}
		var to core.HStyle
		for i := range sk.Styles {
			t := &sk.Styles[i]
			if t.H.V < core.StyleFirstCustom || !same(t) && (cb.Foreign || t.H != s.H) {
				continue
			}
			to = t.H
			break
		}
		if to.V == 0 {
			to = sk.NewCustomStyle()
			t := sk.StyleGet(to)
			*t = s
			t.H = to
		}
		out[s.H] = to
	}
	return out
}
