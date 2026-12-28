package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
)

// The scenario commands that click what they name, not a pixel: a
// script that clicks by name keeps working when the layout, the view or
// the text window's rows move. They send the same events a move, down
// and up at the found point would, so a golden made with coordinates
// stays the same when the point found is the one the coordinates hit.
//
//	click-entity NAME [shift] [ctrl] [right]   the entity, by handle (hex) or name
//	move-entity NAME                   the pointer over it, no click
//	click-tw [#N] TEXT [@ LABEL]       the text window's link showing TEXT
//	move-tw [#N] TEXT [@ LABEL]        the pointer over that link, no click
//	click-box [#N] LABEL               the box or button with no text of its own, the Nth before LABEL on its line
//
// With a LABEL the links are counted from the first place the window
// shows it, so "<field> @ radius" stays the radius's when a row with a
// field of its own is added above.

// anyField stands for a value's field where a command names a link:
// "click-tw <field> @ radius" clicks the radius, whatever it reads.
const anyField = "<field>"

// clickStep runs a click-by-name command; false when t is not one.
func (r *uiScriptRunner) clickStep(t []string, rest string) bool {
	switch t[0] {
	case "click-entity", "move-entity":
		// The name is the rest of the line, as a name may hold spaces,
		// less the modifiers at its end.
		name, mods, button := nameAndMods(t[1:])
		if name == "" {
			r.t.Fatalf("%s: no entity named", t[0])
		}
		xs, ys, ok := r.entityPickPoint(name)
		if !ok {
			return true
		}
		r.replay(false, append([]string{"move", xs, ys}, mods...))
		if t[0] == "click-entity" {
			r.replay(false, append([]string{"down", button, xs, ys}, mods...))
			r.replay(false, append([]string{"up", button, xs, ys}, mods...))
		}
	case "click-tw", "move-tw":
		nth, text := 1, strings.TrimSpace(rest)
		if strings.HasPrefix(text, "#") {
			n, after, _ := strings.Cut(text[1:], " ")
			if v, err := strconv.Atoi(n); err == nil && v > 0 {
				nth, text = v, strings.TrimSpace(after)
			}
		}
		text, label, _ := strings.Cut(text, " @ ")
		x, y, ok := r.twLinkPoint(text, nth, label)
		if !ok {
			fmt.Fprintf(&r.b, "%s missing %s\n", t[0], rest)
			return true
		}
		xs, ys := strconv.FormatFloat(x, 'f', 2, 64), strconv.FormatFloat(y, 'f', 2, 64)
		r.replay(true, []string{"twmove", xs, ys})
		if t[0] == "move-tw" {
			return true
		}
		r.replay(true, []string{"twdown", "L", xs, ys})
		r.replay(true, []string{"twup", "L", xs, ys})
	case "click-box":
		nth, label := 1, strings.TrimSpace(rest)
		if n, after, ok := strings.Cut(label, " "); ok && strings.HasPrefix(n, "#") {
			if v, err := strconv.Atoi(n[1:]); err == nil && v > 0 {
				nth, label = v, strings.TrimSpace(after)
			}
		}
		x, y, ok := r.twBoxPoint(label, nth)
		if !ok {
			fmt.Fprintf(&r.b, "click-tw missing box %s\n", rest)
			return true
		}
		xs, ys := fmtXY(x, y)
		r.replay(true, []string{"twmove", xs, ys})
		r.replay(true, []string{"twdown", "L", xs, ys})
		r.replay(true, []string{"twup", "L", xs, ys})
	default:
		return r.solidClickStep(t) || r.handleStep(t)
	}
	return true
}

// replay sends a mouse line as the script would have written it.
func (r *uiScriptRunner) replay(inTW bool, t []string) {
	r.noteMouse(t, inTW)
	if inTW {
		r.mouse(r.tw(), t)
	} else {
		r.mouse(r.gw(), t)
	}
}

// findEntity is the entity a script names: its handle in hex, as dump
// prints it, or its name as the interface shows it.
func (r *uiScriptRunner) findEntity(name string) *core.Entity {
	sk := r.ss.SK
	if v, err := strconv.ParseUint(name, 16, 32); err == nil {
		for i := range sk.Entities {
			if sk.Entities[i].H.V == uint32(v) {
				return &sk.Entities[i]
			}
		}
	}
	for i := range sk.Entities {
		if sk.EntityName(sk.Entities[i].H) == name {
			return &sk.Entities[i]
		}
	}
	return nil
}

// clickAlong is how far along a line, a circle or an arc click-entity
// tries to click it, in turn: the first place where the pointer picks
// the entity, not a point or a label lying on it.
var clickAlong = []float64{0.4, 0.3, 0.6, 0.2, 0.7, 0.1, 0.9, 0.5}

// entityModelPoint is a point on what the entity draws at fraction f of
// its length: a point itself; a line's, a circle's, an arc's or a
// cubic's point f along (a spline of several pieces, along its control
// points, near enough for the search beside it); another entity's
// reference point.
func (r *uiScriptRunner) entityModelPoint(e *core.Entity, f float64) (geom.Vector, bool) {
	gw, sk := r.ss.GW, r.ss.SK
	pt := func(i int) geom.Vector { return gw.pointGetDrawNum(sk.Entity(e.Point[i])) }
	switch {
	case e.IsPoint():
		return gw.pointGetDrawNum(e), true
	case e.Type == core.EntityLineSegment:
		a, b := pt(0), pt(1)
		return a.Plus(b.Minus(a).ScaledBy(f)), true
	case e.Type == core.EntityCircle || e.Type == core.EntityArcOfCircle:
		q := e.NormalEntity(sk).NormalGetNum(sk)
		c := pt(0)
		radius := e.CircleGetRadiusNum(sk)
		theta := 2 * math.Pi * f
		if e.Type == core.EntityArcOfCircle {
			ta, _, dt := e.ArcGetAngles(sk)
			theta = ta + dt*f
		}
		dir := q.RotationU().ScaledBy(math.Cos(theta)).Plus(q.RotationV().ScaledBy(math.Sin(theta)))
		return c.Plus(dir.ScaledBy(radius)), true
	case e.Type == core.EntityCubic && e.ExtraPoints == 0:
		p0, p1, p2, p3 := pt(0), pt(1), pt(2), pt(3)
		g := 1 - f
		return p0.ScaledBy(g * g * g).Plus(p1.ScaledBy(3 * g * g * f)).Plus(p2.ScaledBy(3 * g * f * f)).
			Plus(p3.ScaledBy(f * f * f)), true
	case e.Type == core.EntityCubic || e.Type == core.EntityCubicPeriodic:
		n := 4 + e.ExtraPoints
		if e.Type == core.EntityCubicPeriodic {
			n = 3 + e.ExtraPoints
		}
		at := f * float64(n-1)
		i := min(int(at), n-2)
		a, b := pt(i), pt(i+1)
		return a.Plus(b.Minus(a).ScaledBy(at - float64(i))), true
	}
	if pts := gw.entityReferencePoints(e); len(pts) > 0 {
		return pts[0], true
	}
	return geom.Vector{}, false
}

// screenXY is p in the graphics window's pixels from its top left.
func (r *uiScriptRunner) screenXY(p geom.Vector) (x, y float64) {
	s := r.ss.GW.ProjectPoint(p)
	width, height := r.ss.GW.window.ContentSize()
	return s.U + width/2, height/2 - s.V
}

// fmtXY is a point as a script writes it.
func fmtXY(x, y float64) (xs, ys string) {
	return strconv.FormatFloat(x, 'f', 2, 64), strconv.FormatFloat(y, 'f', 2, 64)
}

// pickAside is how far to either side of a curve, in pixels, the
// search for a place that picks it goes when no place on it does: an
// entity drawn under a point or another line is still picked beside it.
var pickAside = []float64{3, -3, 6, -6, 9, -9, 12, -12}

// entityPickPoint is where to click the named entity: the first of the
// clickAlong places where the pointer, moved there, hovers it, or else
// the first place beside it that does. With a command pending the
// pointer is not moved to look, and the first place is taken. A name
// that finds nothing, or no place that picks it, is written to the
// output, so the golden shows it.
func (r *uiScriptRunner) entityPickPoint(name string) (xs, ys string, ok bool) {
	e := r.findEntity(name)
	if e == nil {
		fmt.Fprintf(&r.b, "entity missing %s\n", name)
		return "", "", false
	}
	p, ok := r.entityModelPoint(e, clickAlong[0])
	if !ok {
		fmt.Fprintf(&r.b, "entity unpicked %s\n", name)
		return "", "", false
	}
	x0, y0 := r.screenXY(p)
	if r.ss.GW.pending.operation != 0 {
		xs, ys = fmtXY(x0, y0)
		return xs, ys, true
	}
	picks := func(x, y float64) bool {
		xs, ys = fmtXY(x, y)
		r.mouse(r.gw(), []string{"move", xs, ys})
		return r.ss.GW.hover.Entity == e.H
	}
	if e.IsPoint() {
		if picks(x0, y0) {
			return xs, ys, true
		}
	} else {
		for _, f := range clickAlong {
			p, _ := r.entityModelPoint(e, f)
			if picks(r.screenXY(p)) {
				return xs, ys, true
			}
		}
		const steps = 20
		for _, d := range pickAside {
			for i := 1; i < steps; i++ {
				pa, _ := r.entityModelPoint(e, float64(i-1)/steps)
				pb, _ := r.entityModelPoint(e, float64(i+1)/steps)
				pm, _ := r.entityModelPoint(e, float64(i)/steps)
				ax, ay := r.screenXY(pa)
				bx, by := r.screenXY(pb)
				mx, my := r.screenXY(pm)
				tx, ty := bx-ax, by-ay
				l := math.Hypot(tx, ty)
				if l == 0 {
					continue
				}
				if picks(mx-ty/l*d, my+tx/l*d) {
					return xs, ys, true
				}
			}
		}
	}
	fmt.Fprintf(&r.b, "entity unpicked %s\n", name)
	xs, ys = fmtXY(x0, y0)
	return xs, ys, true
}

// twLinkPoint is the middle of the nth link the text window shows whose
// text is text: a run of cells with the same link, its spaces and the
// glyphs of a radio button or a check box (the private use area) left
// out. With a label only the links after the first place that shows it
// count. In the window's pixels.
func (r *uiScriptRunner) twLinkPoint(text string, nth int, label string) (x, y float64, ok bool) {
	row, c0, c1, ok := r.twLink(text, nth, label)
	if !ok {
		return 0, 0, false
	}
	tw := r.ss.TW
	hh := float64(lineHeight / 2)
	x = leftMargin + float64(c0+c1)/2*charWidth
	y = (float64(tw.lineTop(row))+1)*hh - float64(tw.scrollPos)*hh
	return x, y, true
}

// twBoxPoint is the middle of the nth link without text, as a box or a
// button of the list of groups, that stands before label on the first
// line that shows both.
func (r *uiScriptRunner) twBoxPoint(label string, nth int) (x, y float64, ok bool) {
	tw := r.ss.TW
	for _, line := range unwrappedLines(tw) {
		end, found := runesIndex(line.text, []rune(label)), 0
		for i := 0; i < end; {
			j := i + 1
			for j < end && line.meta[j].link == line.meta[i].link && line.meta[j].data == line.meta[i].data &&
				line.meta[j].fID == line.meta[i].fID {
				j++
			}
			if line.meta[i].link != 0 && linkText(line.text[i:j]) == "" {
				if found++; found == nth {
					hh := float64(lineHeight / 2)
					return leftMargin + float64(line.col[i]+line.col[j-1]+1)/2*charWidth,
						(float64(tw.lineTop(line.row[i]))+1)*hh - float64(tw.scrollPos)*hh, true
				}
			}
			i = j
		}
	}
	return 0, 0, false
}

// twLink is the row and the cells, c0 up to c1, of the link twLinkPoint
// names: of its first row, for a link that runs on into the next. The
// names and the labels are read as if no line were wrapped, so that a
// script does not depend on the window's width.
func (r *uiScriptRunner) twLink(text string, nth int, label string) (row, c0, c1 int, ok bool) {
	found, from := 0, []rune(label)
	for _, line := range unwrappedLines(r.ss.TW) {
		i := 0
		if len(from) > 0 {
			if i = runesIndex(line.text, from); i < 0 {
				continue
			}
			i, from = i+len(from), nil
		}
		for i < len(line.text) {
			j := i + 1
			for j < len(line.text) && line.meta[j].link == line.meta[i].link && line.meta[j].data == line.meta[i].data {
				j++
			}
			if line.meta[i].link != 0 && (linkText(line.text[i:j]) == text || text == anyField && line.meta[i].field) {
				found++
				if found == nth {
					end := i + 1
					for end < j && line.row[end] == line.row[i] {
						end++
					}
					return line.row[i], line.col[i], line.col[end-1] + 1, true
				}
			}
			i = j
		}
	}
	return 0, 0, 0, false
}

// unwrappedLine is a line of the text window as it was printed: its
// characters, and the row and the column each is shown at.
type unwrappedLine struct {
	text     []rune
	meta     []cellMeta
	row, col []int
}

// unwrappedLines are the text window's lines, the rows a line runs on
// into joined to it with a space.
func unwrappedLines(tw *textWindow) []unwrappedLine {
	var out []unwrappedLine
	for row := range tw.rows {
		l := &tw.lines[row]
		from := 0
		if l.runsOn {
			from = l.indent
			last := &out[len(out)-1]
			n := len(last.text)
			for n > 0 && last.text[n-1] == ' ' && last.meta[n-1].link == notALink {
				n--
			}
			last.text, last.meta = last.text[:n], last.meta[:n]
			last.row, last.col = last.row[:n], last.col[:n]
			if n > 0 {
				gap := cellMeta{link: notALink}
				if a, b := last.meta[n-1], l.meta[from]; a.link == b.link && a.data == b.data {
					gap = a
				}
				last.text, last.meta = append(last.text, ' '), append(last.meta, gap)
				last.row, last.col = append(last.row, last.row[n-1]), append(last.col, last.col[n-1])
			}
		} else {
			out = append(out, unwrappedLine{})
		}
		last := &out[len(out)-1]
		for c := from; c < maxCols; c++ {
			last.text, last.meta = append(last.text, l.text[c]), append(last.meta, l.meta[c])
			last.row, last.col = append(last.row, row), append(last.col, c)
		}
	}
	return out
}

// runesIndex is where sub first stands in line, or -1.
func runesIndex(line, sub []rune) int {
	for i := 0; i+len(sub) <= len(line); i++ {
		if slices.Equal(line[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

// linkText is a link's text as click-tw names it.
func linkText(cells []rune) string {
	return strings.TrimFunc(string(cells), func(c rune) bool {
		return c == ' ' || (c >= 0xe000 && c <= 0xf8ff)
	})
}
