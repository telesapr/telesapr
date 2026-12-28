package ui

// The property browser's rows are written with Printf as one line each,
// as long as they come, and laid out here to the window's width: a line
// that does not fit goes on in the rows below, indented. There is no
// sideways scrolling, so what is past the edge could not be read or
// clicked.

// textCell is a character of a line and how it is shown.
type textCell struct {
	ch   rune
	meta cellMeta
}

// minWrapCols is the narrowest a line is wrapped to; a window narrower
// than that cuts it off.
const minWrapCols = 24

// cols is how many characters of a row the window shows.
func (tw *textWindow) cols() int {
	if tw.window == nil {
		return maxCols
	}
	width, _ := tw.window.ContentSize()
	if width < minWrapCols*charWidth {
		// Not laid out yet: it comes up at the size it asked for.
		width = textWindowWidth
	}
	return min((int(width)-leftMargin)/charWidth, maxCols)
}

// layOut writes line into the row given and as many more as it takes.
// The cells after its end are blank, with rest's colours. The first row
// of a screen is its header, over the icons, and has no room below it:
// it ends in an ellipsis instead.
func (tw *textWindow) layOut(row *textRow, line []textCell, rest cellMeta) {
	cols := tw.cols()
	for len(line) > 0 && line[len(line)-1].ch == ' ' && line[len(line)-1].meta.link == notALink {
		line = line[:len(line)-1]
	}
	if len(line) > cols && tw.rows == 1 {
		line = line[:cols]
		line[cols-1].ch = '…'
	}
	first := 0
	for first < len(line) && line[first].ch == ' ' {
		first++
	}
	indent := min(first+2, cols/2)

	at, start := 0, 0 // the cell the row starts with, and where it goes
	for {
		n := len(line) - at
		if n > cols-start {
			n = lineBreak(line[at:], cols-start)
		}
		row.start, row.indent = at, start
		for c := range maxCols {
			if k := c - start; k >= 0 && k < n {
				row.text[c], row.meta[c] = line[at+k].ch, line[at+k].meta
				continue
			}
			row.text[c] = ' '
			row.meta[c] = rest
		}
		at += n
		for at < len(line) && line[at].ch == ' ' && !line[at].meta.field {
			at++
		}
		if at >= len(line) || tw.rows >= maxRows-2 {
			return
		}
		top := row.top
		row = tw.addRow()
		row.top = top + 2
		row.runsOn = true
		tw.rows++
		start = indent
	}
}

// lineBreak is how many of line's cells go on a row of n: up to a wide
// gap, as between two settings, in the row's second half, or else to the
// last space. A link is broken, and a box or a button parted from its
// label, only where there is nothing else.
func lineBreak(line []textCell, n int) int {
	inLink := func(c int) bool {
		a, b := line[c-1].meta, line[c+1].meta
		return b.link != notALink && a.link == b.link && a.data == b.data && a.fID == b.fID
	}
	space, last := 0, 0
	for c := min(n, len(line)-2); c > 0; c-- {
		if line[c].ch != ' ' {
			continue
		}
		if p := line[c-1].ch; p >= 0xe000 && p <= 0xf8ff {
			continue
		}
		if last == 0 {
			last = c
		}
		if inLink(c) || line[c+1].meta.field {
			continue // a field goes with the label before it
		}
		if line[c+1].ch == ' ' && c > n/2 {
			return c
		}
		if space == 0 {
			space = c
		}
	}
	switch {
	case space > n/3:
		return space
	case last > n/3:
		return last
	}
	return n
}

// cellShown is the row and the column that show cell col of the line row
// r is part of.
func (tw *textWindow) cellShown(r, col int) (row, at int) {
	if r < 0 || r >= tw.rows {
		return r, col
	}
	for r > 0 && tw.lines[r].runsOn {
		r--
	}
	for r+1 < tw.rows && tw.lines[r+1].runsOn && tw.lines[r+1].start <= col {
		r++
	}
	l := &tw.lines[r]
	return r, l.indent + max(col-l.start, 0)
}
