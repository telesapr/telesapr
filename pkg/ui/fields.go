package ui

import (
	"slices"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/render"
)

// A value that can be changed is a field: a box round the value itself,
// which a click opens the editor over. Tab goes to the screen's next field
// and Shift+Tab to the one before. A row prints one as %{ the value %} and
// gives it its link after, with %; (Printf). A link in square brackets is
// painted as a button, without them (paintBoxes).

// fieldCols is the least width of a field in characters, with the blank at
// either end, so that a value of one digit is still easy to hit.
const fieldCols = 9

// fieldEditCols is the least width of the editor over a field: an
// expression is longer than the value it gives.
const fieldEditCols = 24

// fieldRef names a field from one drawing of the screen to the next: what
// its link calls.
type fieldRef struct {
	fID  uintptr
	link int
	data uint32
}

// fieldSpot is where a field is shown: the cells c0 up to c1 of a row, its
// first where it is broken over several.
type fieldSpot struct {
	ref         fieldRef
	row, c0, c1 int
}

func (m *cellMeta) ref() fieldRef { return fieldRef{m.fID, m.link, m.data} }

// fields are the fields of the screen, in the order they are read.
func (tw *textWindow) fields() []fieldSpot {
	var all []fieldSpot
	for r := range tw.rows {
		l := &tw.lines[r]
		for c := 0; c < maxCols; {
			m := &l.meta[c]
			if !m.field {
				c++
				continue
			}
			s := fieldSpot{ref: m.ref(), row: r, c0: c}
			for c < maxCols && l.meta[c].field && l.meta[c].ref() == s.ref {
				c++
			}
			s.c1 = c
			if n := len(all); n > 0 && l.runsOn && all[n-1].ref == s.ref && all[n-1].row == r-1 {
				continue // the rest of one broken over two rows
			}
			all = append(all, s)
		}
	}
	return all
}

// clickLink does what clicking the link at a cell does. The editor a field
// opens stands over it.
func (tw *textWindow) clickLink(r, c int) {
	m := tw.lines[r].meta[c]
	if m.link == notALink || m.f == nil {
		return
	}
	if !linksBeforeSolids[m.fID] {
		tw.ss.settleOpened()
	}
	tw.edit.field = nil
	if m.field {
		for _, s := range tw.fields() {
			if s.ref == m.ref() {
				tw.edit.field = &s
			}
		}
	}
	m.f(m.link, m.data)
	tw.Show()
	tw.ss.GW.Invalidate(false)
}

// EditControlTab is Tab, or with back Shift+Tab, in the editor: what was
// typed is taken, and the next field opened. A text left as it was is not
// taken: going past a depth must not hold it.
func (tw *textWindow) EditControlTab(text string, back bool) {
	if tw.edit.field == nil {
		return
	}
	here := tw.edit.field.ref
	before := tw.fields()
	if text != tw.edit.shown {
		tw.EditControlDone(text)
		if tw.edit.showAgain {
			return // it asks for another value first
		}
	} else {
		tw.HideEditControl()
		tw.edit.meaning = editNothing
	}
	tw.Show()

	// What was typed may have added fields, or taken this one away: then
	// the one that stood next to it is looked for.
	all := tw.fields()
	next := beside(all, here, back)
	if next < 0 {
		if i := beside(before, here, back); i >= 0 {
			ref := before[i].ref
			next = slices.IndexFunc(all, func(s fieldSpot) bool { return s.ref == ref })
		}
	}
	if next < 0 {
		return
	}
	s := all[next]
	tw.scrollTo(s.row)
	tw.hoveredRow, tw.hoveredCol = s.row, s.c0
	tw.clickLink(s.row, s.c0)
}

// beside is the field after ref in all, or before it, going round at the
// end; -1 when ref is not there.
func beside(all []fieldSpot, ref fieldRef, back bool) int {
	at := slices.IndexFunc(all, func(s fieldSpot) bool { return s.ref == ref })
	switch {
	case at < 0:
		return -1
	case back:
		return (at + len(all) - 1) % len(all)
	}
	return (at + 1) % len(all)
}

// scrollTo brings a row into view.
func (tw *textWindow) scrollTo(row int) {
	top := tw.lineTop(row)
	switch {
	case top < tw.scrollPos:
		tw.ScrollbarEvent(float64(top - 2))
	case top+2 > tw.scrollPos+tw.halfRows:
		tw.ScrollbarEvent(float64(top + 4 - tw.halfRows))
	}
}

// rowBox is a field or a button on a row: its cells c0 up to c1.
type rowBox struct {
	c0, c1 int
	button bool
}

// boxes are the fields and buttons of a row. A button is a link whose text
// is in square brackets.
func (l *textRow) boxes(cols int) []rowBox {
	var all []rowBox
	for c := 0; c < cols; {
		m := &l.meta[c]
		if m.link == notALink {
			c++
			continue
		}
		b := rowBox{c0: c, button: !m.field}
		for c < maxCols && l.meta[c].link != notALink && l.meta[c].field == m.field && l.meta[c].ref() == m.ref() {
			c++
		}
		b.c1 = c
		if b.button && (l.text[b.c0] != '[' || l.text[b.c1-1] != ']') {
			continue
		}
		all = append(all, b)
	}
	return all
}

// paintBoxes draws the boxes of row r, whose characters start at y, under
// its text. The one under the pointer is lit.
func (tw *textWindow) paintBoxes(uiCanvas *render.UICanvas, r, y, cols int) {
	p := tw.ss.palette()
	for _, b := range tw.lines[r].boxes(cols) {
		fill, edge := byte('e'), byte('h')
		if b.button {
			fill = 'k'
		}
		if r == tw.hoveredRow && tw.hoveredCol >= b.c0 && tw.hoveredCol < b.c1 {
			edge = 'l'
		}
		x0, x1 := leftMargin+b.c0*charWidth, leftMargin+b.c1*charWidth-1
		if b.button {
			// Half of each bracket's cell is the button's own edge.
			x0, x1 = x0+charWidth/2-1, x1-charWidth/2+1
		}
		uiCanvas.DrawRect(x0, x1, y+1, y+lineHeight-1,
			p.field.of(fill), core.RGBA{}, 0)
		tw.paintFrame(uiCanvas, x0, x1, y+1, y+lineHeight-1, p.text.of(edge))
	}
}

// paintFrame draws the outline of a box.
func (tw *textWindow) paintFrame(uiCanvas *render.UICanvas, x0, x1, y0, y1 int, color core.RGBA) {
	uiCanvas.DrawLine(x0, y0, x1, y0, color, 1, 0)
	uiCanvas.DrawLine(x0, y1, x1, y1, color, 1, 0)
	uiCanvas.DrawLine(x0, y0, x0, y1, color, 1, 0)
	uiCanvas.DrawLine(x1, y0, x1, y1, color, 1, 0)
}

// bracketOfButton reports whether cell c of row l is the bracket at an end
// of a button, which is painted as its edge.
func (l *textRow) bracketOfButton(c int) bool {
	ch := l.text[c]
	if ch != '[' && ch != ']' {
		return false
	}
	return slices.ContainsFunc(l.boxes(maxCols), func(b rowBox) bool {
		return b.button && (c == b.c0 || c == b.c1-1)
	})
}
