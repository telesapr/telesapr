package ui

import (
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/libm"
	"github.com/telesapr/telesapr/pkg/render"
	"github.com/telesapr/telesapr/pkg/res"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// constraintDrawAs is how a constraint is drawn.
type constraintDrawAs int

const (
	constraintDrawDefault constraintDrawAs = iota
	constraintDrawHovered
	constraintDrawSelected
)

// constraintStyle is the style a constraint is drawn in.
func constraintStyle(c *core.Constraint) core.HStyle { return c.StyleOrDefault() }

// constraintLabel is Constraint::Label.
func (ss *Application) constraintLabel(c *core.Constraint) string {
	var result string
	switch c.Type {
	case core.ConstraintAngle, core.ConstraintAxisAngle:
		result = ss.DegreeToString(c.ValA) + "°"
	case core.ConstraintLengthRatio, core.ConstraintArcArcLenRatio, core.ConstraintArcLineLenRatio:
		result = fmt.Sprintf("%.3f:1", c.ValA)
	case core.ConstraintGear:
		result = fmt.Sprintf("gear %.3f:1", c.ValA)
	case core.ConstraintRack:
		result = "rack " + ss.MmToStringSI(c.ValA, 0) + " a turn"
	case core.ConstraintComment:
		result = c.Comment
	case core.ConstraintDiameter:
		if !c.Other {
			result = "⌀" + ss.MmToStringSI(c.ValA, 0)
		} else {
			result = "R" + ss.MmToStringSI(c.ValA/2, 0)
		}
	default:
		// valA has units of distance
		result = ss.MmToStringSI(math.Abs(c.ValA), 0)
	}
	// A bound says which: the vector font has no ≥ or ≤.
	if c.Limit != core.LimitNone {
		result = c.Limit.String() + " " + result
	}
	if c.Reference {
		result += " REF"
	}
	// A dimension expressions read by name shows it (roadmap 16.1).
	if c.Name != "" && c.Type != core.ConstraintComment {
		result = c.Name + " = " + result
	}
	return result
}

// constraintIsVisible is Constraint::IsVisible.
func (gw *graphicsWindow) constraintIsVisible(c *core.Constraint) bool {
	if gw.showConstraints == sCMNoShow {
		return false
	}
	if c.Reference && !gw.show.References || c.Type == core.ConstraintComment && !gw.show.Comments {
		return false
	}
	isDim := false
	if gw.showConstraints == sCMShowDim {
		switch c.Type {
		case core.ConstraintAngle, core.ConstraintDiameter, core.ConstraintPtPtDistance,
			core.ConstraintPtFaceDistance, core.ConstraintPtLineDistance, core.ConstraintPtPlaneDistance:
			isDim = true
		}
	}
	if gw.showConstraints == sCMShowAll || isDim {
		sk := gw.sk()
		g := sk.Group(c.Group)
		// If the group is hidden, then the constraints are hidden and not
		// able to be selected; so are those of a part hidden from the
		// view (Sketch.HidePart).
		if !g.Visible || sk.PartHidden(g.H) {
			return false
		}
		// A thread's helix holds its length by a dimension the thread
		// sets, not one to read or drag: the thread's screen says it.
		if g.Type == sketch.GroupHelix && gw.inThread(g) {
			return false
		}
		// And likewise if the group is not the active group; except for
		// comments with an assigned style.
		if g.H != gw.activeGroupH() && (c.Type != core.ConstraintComment || c.Disp.Style.V == 0) {
			return false
		}
		if c.Disp.Style.V != 0 {
			if s := sk.StyleGet(c.Disp.Style); !s.Visible {
				return false
			}
		}
		return true
	}
	return false
}

// inThread reports whether helix group g is one of a thread's: the
// helix that keeps it, or that of a further start.
func (gw *graphicsWindow) inThread(g *sketch.Group) bool {
	if g.Thread.IsThread() {
		return true
	}
	_, ok := gw.sk().ThreadOfGroup(g.H)
	return ok
}

func (gw *graphicsWindow) constraintShouldDrawExploded(c *core.Constraint) bool {
	return gw.groupShouldDrawExploded(gw.sk().Group(c.Group))
}

// constraintDrawer lays out and draws one constraint.
type constraintDrawer struct {
	gw     *graphicsWindow
	c      *core.Constraint
	canvas render.Canvas
	camera *render.Camera

	// The state of one layout (doLayout): how the constraint is drawn,
	// where its label corner, its reference points and the places it
	// holds (addMark) go when asked for, the stroke and fill it draws
	// with, the view's unit vectors (one pixel long) and the height of
	// its text.
	how        constraintDrawAs
	labelPos   *geom.Vector
	refs       *[]geom.Vector
	holds      *[]geom.Vector
	stroke     render.Stroke
	fill       render.Fill
	hcs        render.HStroke
	hcf        render.HFill
	gr, gu, gn geom.Vector
	textHeight float64
}

// addRef records a reference point of the constraint, when asked for: a
// place in the model, or a label's at its offset from one, which is the
// same at every scale of the view. A mark drawn some pixels off the
// model goes through addMark.
func (d *constraintDrawer) addRef(p geom.Vector) { d.addMark(p, p) }

// addMark records a reference point where a mark is drawn a number of
// pixels off the place at in the model, as a parallel constraint's is
// off its line. Where the mark is depends on the scale of the view, so
// Zoom To Fit, which is to choose that scale, takes at.
func (d *constraintDrawer) addMark(mark, at geom.Vector) {
	if d.refs != nil {
		*d.refs = append(*d.refs, mark)
	}
	if d.holds != nil {
		*d.holds = append(*d.holds, at)
	}
}

// pointNum is the position of point h.
func (d *constraintDrawer) pointNum(h core.HEntity) geom.Vector {
	sk := d.gw.sk()
	return sk.Entity(h).PointGetNum(sk)
}

// drawNum is where point h is drawn, exploded if the sketch is.
func (d *constraintDrawer) drawNum(h core.HEntity) geom.Vector {
	return d.gw.pointGetDrawNum(d.gw.sk().Entity(h))
}

// explodeOffset is how far entity h is moved by exploding the sketch.
func (d *constraintDrawer) explodeOffset(h core.HEntity) geom.Vector {
	return d.gw.entityExplodeOffset(d.gw.sk().Entity(h))
}

func (d *constraintDrawer) projectInto(v geom.Vector, wrkpl core.HEntity) geom.Vector {
	sk := d.gw.sk()
	w := sk.Entity(wrkpl)
	p0 := w.WorkplaneGetOffset(sk)
	f := v.Minus(p0)
	return p0.Plus(core.ProjectVectorInto(sk, f, wrkpl))
}

func (d *constraintDrawer) doLine(hcs render.HStroke, a, b geom.Vector) {
	a = d.camera.AlignToPixelGrid(a)
	b = d.camera.AlignToPixelGrid(b)
	d.canvas.DrawLine(a, b, hcs)
}

func (d *constraintDrawer) doStippledLine(hcs render.HStroke, a, b geom.Vector) {
	strokeStippled := *d.canvas.Stroke(hcs)
	strokeStippled.StipplePattern = core.StippleShortDash
	strokeStippled.StippleScale = 4.0
	d.doLine(d.canvas.InternStroke(strokeStippled), a, b)
}

// doLabel draws the label centred at ref; labelPos gets its corner.
func (d *constraintDrawer) doLabel(hcs render.HStroke, ref geom.Vector, labelPos *geom.Vector, gr, gu geom.Vector) {
	ss := d.gw.ss
	c := d.c
	s := ss.constraintLabel(c)
	textHeight := ss.styleTextHeight(constraintStyle(c)) / d.camera.Scale
	vf := res.BuiltinVectorFont()
	swidth := vf.Width(textHeight, s)
	sheight := vf.GetCapHeight(textHeight)

	// By default, the reference is from the center; but the style could
	// specify otherwise if one is present, and it could also specify a
	// rotation.
	if c.Type == core.ConstraintComment && c.Disp.Style.V != 0 {
		st := ss.SK.StyleGet(c.Disp.Style)
		// rotation first
		rads := st.TextAngle * math.Pi / 180
		cs, sn := libm.Cos(rads), libm.Sin(rads)
		pr, pu := gr, gu
		gr = pr.ScaledBy(cs).Plus(pu.ScaledBy(sn))
		gu = pr.ScaledBy(-sn).Plus(pu.ScaledBy(cs))
		// then origin
		o := st.TextOrigin
		if o&core.TextOriginLeft != 0 {
			ref = ref.Plus(gr.WithMagnitude(swidth / 2))
		}
		if o&core.TextOriginRight != 0 {
			ref = ref.Minus(gr.WithMagnitude(swidth / 2))
		}
		if o&core.TextOriginBot != 0 {
			ref = ref.Plus(gu.WithMagnitude(sheight / 2))
		}
		if o&core.TextOriginTop != 0 {
			ref = ref.Minus(gu.WithMagnitude(sheight / 2))
		}
	}

	o := ref.Minus(gr.WithMagnitude(swidth / 2)).Minus(gu.WithMagnitude(sheight / 2))
	hcs = d.canvas.InternStroke(ss.labelStroke(*d.canvas.Stroke(hcs), constraintStyle(c)))
	d.canvas.DrawVectorText(s, textHeight, o, gr.WithMagnitude(1), gu.WithMagnitude(1), hcs)
	if labelPos != nil {
		*labelPos = o
	}
}

// doProjectedPointToPlane projects r into the plane through o with
// normal n, with a stippled line from where it was.
func (d *constraintDrawer) doProjectedPointToPlane(hcs render.HStroke, r *geom.Vector, n, o geom.Vector) {
	dist := r.DistanceToPlane(n, o)
	p := r.Minus(n.ScaledBy(dist))
	d.doStippledLine(hcs, p, *r)
	*r = p
}

// doProjectedPoint projects r into the constraint's workplane.
func (d *constraintDrawer) doProjectedPoint(hcs render.HStroke, r *geom.Vector) {
	p := d.projectInto(*r, d.c.Workplane)
	d.doStippledLine(hcs, p, *r)
	*r = p
}

// doLineTrimmedAgainstBox draws a line from a to b around the label box
// at ref: if the line would cross the label, it is trimmed to leave a
// gap, returning 0; if not, it is extended to almost meet the box,
// returning positive or negative as that extension was from a or from
// b.
func (d *constraintDrawer) doLineTrimmedAgainstBox(hcs render.HStroke, ref, a, b geom.Vector, extend bool) int {
	ss := d.gw.ss
	th := ss.styleTextHeight(constraintStyle(d.c)) / d.camera.Scale
	pixels := 1.0 / d.camera.Scale
	vf := res.BuiltinVectorFont()
	swidth := vf.Width(th, ss.constraintLabel(d.c)) + 8*pixels
	sheight := vf.GetCapHeight(th) + 8*pixels
	gu := d.camera.ProjUp.WithMagnitude(1)
	gr := d.camera.ProjRight.WithMagnitude(1)
	return d.doLineTrimmedAgainstBoxWith(hcs, ref, a, b, extend, gr, gu, swidth, sheight)
}

func (d *constraintDrawer) doLineTrimmedAgainstBoxWith(hcs render.HStroke, ref, a, b geom.Vector, extend bool,
	gr, gu geom.Vector, swidth, sheight float64) int {
	type plane struct {
		n geom.Vector
		d float64
	}
	// Reference pos is the center of box occupied by text; build a
	// rectangle around that, aligned to axes gr and gu, from four planes
	// with all four normals pointing inward.
	planes := [4]plane{
		{gu.ScaledBy(-1), -(gu.Dot(ref) + sheight/2)},
		{gu, gu.Dot(ref) - sheight/2},
		{gr, gr.Dot(ref) - swidth/2},
		{gr.ScaledBy(-1), -(gr.Dot(ref) + swidth/2)},
	}

	tmin, tmax := core.VeryPositive, core.VeryNegative
	dl := b.Minus(a)

	for i := range 4 {
		p, parallel := geom.AtIntersectionOfPlaneAndLineParallel(planes[i].n, planes[i].d, a, b)
		if parallel {
			continue
		}
		j := 0
		for ; j < 4; j++ {
			dist := planes[j].n.Dot(p) - planes[j].d
			if dist < -geom.LengthEps {
				break
			}
		}
		if j < 4 {
			continue
		}
		t := p.Minus(a).DivProjected(dl)
		tmin = geom.Min(t, tmin)
		tmax = geom.Max(t, tmax)
	}

	// Both in range; so there's pieces of the line on both sides of the
	// label box.
	if tmin >= 0.0 && tmin <= 1.0 && tmax >= 0.0 && tmax <= 1.0 {
		d.doLine(hcs, a, a.Plus(dl.ScaledBy(tmin)))
		d.doLine(hcs, a.Plus(dl.ScaledBy(tmax)), b)
		return 0
	}
	// Only one intersection in range; so the box is right on top of the
	// endpoint
	if tmin >= 0.0 && tmin <= 1.0 {
		d.doLine(hcs, a, a.Plus(dl.ScaledBy(tmin)))
		return 0
	}
	// Likewise.
	if tmax >= 0.0 && tmax <= 1.0 {
		d.doLine(hcs, a.Plus(dl.ScaledBy(tmax)), b)
		return 0
	}
	// The line does not intersect the label; so the line should get
	// extended to just barely meet the label.
	if tmax < 0.0 {
		if extend {
			a = a.Plus(dl.ScaledBy(tmax))
		}
		d.doLine(hcs, a, b)
		return 1
	}
	if tmin > 1.0 {
		if extend {
			b = a.Plus(dl.ScaledBy(tmin))
		}
		d.doLine(hcs, a, b)
		return -1
	}
	// This will happen if the entire line lies within the box.
	return 0
}

// arrowAngle is the half-angle of an arrowhead.
const arrowAngle = 18 * math.Pi / 180

func (d *constraintDrawer) doArrow(hcs render.HStroke, p, dir, n geom.Vector, width, da float64) {
	dir = dir.WithMagnitude(width / libm.Cos(arrowAngle))
	dir = dir.RotatedAroundAxis(n, da)
	d.doLine(hcs, p, p.Plus(dir.RotatedAroundAxis(n, arrowAngle)))
	d.doLine(hcs, p, p.Plus(dir.RotatedAroundAxis(n, -arrowAngle)))
}

// doLineWithArrows draws a dimension line: the length from a to b,
// with extension lines out to where the line crosses ref.
func (d *constraintDrawer) doLineWithArrows(hcs render.HStroke, ref, a, b geom.Vector, onlyOneExt bool) {
	pixels := 1.0 / d.camera.Scale

	ab := a.Minus(b)
	ar := a.Minus(ref)
	// Normal to a plane containing the line and the label origin.
	n := ab.Cross(ar)
	// Within that plane, and normal to the line AB; so that's our
	// extension line.
	out := ab.Cross(n).WithMagnitude(1)
	out = out.ScaledBy(-out.Dot(ar))

	ae, be := a.Plus(out), b.Plus(out)

	// Extension lines extend 10 pixels beyond where the arrows get drawn
	// (which is at the same offset perpendicular from AB as the label).
	d.doLine(hcs, a, ae.Plus(out.WithMagnitude(10*pixels)))
	if !onlyOneExt {
		d.doLine(hcs, b, be.Plus(out.WithMagnitude(10*pixels)))
	}

	within := d.doLineTrimmedAgainstBox(hcs, ref, ae, be, true)

	// Arrow heads are 13 pixels long.
	arrow := be.Minus(ae).WithMagnitude(13 * pixels)

	if within != 0 {
		arrow = arrow.ScaledBy(-1)
		seg := be.Minus(ae).WithMagnitude(18 * pixels)
		if within < 0 {
			d.doLine(hcs, ae, ae.Minus(seg))
		}
		if within > 0 {
			d.doLine(hcs, be, be.Plus(seg))
		}
	}

	d.doArrow(hcs, ae, arrow, n, 13.0*pixels, 0.0)
	d.doArrow(hcs, be, arrow.Negated(), n, 13.0*pixels, 0.0)
}

func (d *constraintDrawer) doEqualLenTicks(hcs render.HStroke, a, b, gn geom.Vector, refp *geom.Vector) {
	m := a.ScaledBy(1.0 / 3).Plus(b.ScaledBy(2.0 / 3))
	if refp != nil {
		*refp = m
	}
	ab := a.Minus(b)
	n := gn.Cross(ab).WithMagnitude(10 / d.camera.Scale)
	d.doLine(hcs, m.Minus(n), m.Plus(n))
}

func (d *constraintDrawer) doEqualRadiusTicks(hcs render.HStroke, he core.HEntity, refp *geom.Vector) {
	gw := d.gw
	sk := gw.sk()
	circ := sk.Entity(he)

	center := gw.pointGetDrawNum(sk.Entity(circ.Point[0]))
	r := circ.CircleGetRadiusNum(sk)
	q := circ.NormalEntity(sk).NormalGetNum(sk)
	u, v := q.RotationU(), q.RotationV()

	var theta float64
	switch circ.Type {
	case core.EntityCircle:
		theta = math.Pi / 2
	case core.EntityArcOfCircle:
		thetaa, _, dtheta := circ.ArcGetAngles(sk)
		theta = thetaa + dtheta/2
	default:
		panic("ui: unexpected entity type")
	}

	dv := u.ScaledBy(libm.Cos(theta)).Plus(v.ScaledBy(libm.Sin(theta)))
	dv = dv.ScaledBy(r)
	p := center.Plus(dv)
	if refp != nil {
		*refp = p
	}
	tick := dv.WithMagnitude(10 / d.camera.Scale)
	d.doLine(hcs, p.Plus(tick), p.Minus(tick))
}

// doLineExtend draws the projection of pt onto the line p0-p1, and the
// line's extension to it if pt is beyond the line's ends.
func (d *constraintDrawer) doLineExtend(hcs render.HStroke, p0, p1, pt geom.Vector, salient float64) {
	dir := p1.Minus(p0)
	k := dir.Dot(pt.Minus(p0)) / dir.Dot(dir)
	ptOnLine := p0.Plus(dir.ScaledBy(k))

	// Draw projection line.
	d.doLine(hcs, pt, ptOnLine)

	// Calculate salient direction.
	sd := dir.WithMagnitude(1.0).ScaledBy(salient)

	var from, to geom.Vector
	switch {
	case k < 0.0:
		from, to = p0, ptOnLine.Minus(sd)
	case k > 1.0:
		from, to = p1, ptOnLine.Plus(sd)
	default:
		return
	}
	// Draw extension line.
	d.doLine(hcs, from, to)
}

// doArcForAngle draws the arc of an angle dimension between the lines
// a0+t*da and b0+t*db. ref gets the label's place, at offset from
// where the lines meet but no nearer it than some pixels; the place
// itself, whatever the scale, is returned.
func (d *constraintDrawer) doArcForAngle(hcs render.HStroke, a0, da, b0, db, offset geom.Vector,
	ref *geom.Vector, trim bool, explodeOffset geom.Vector) (vertex geom.Vector) {
	gw := d.gw
	ss := gw.ss
	sk := gw.sk()
	c := d.c
	camera := d.camera
	pixels := 1.0 / camera.Scale
	gr := camera.ProjRight.ScaledBy(1.0)
	gu := camera.ProjUp.ScaledBy(1.0)

	if !core.IsFreeIn3D(c.Workplane) {
		a0 = d.projectInto(a0, c.Workplane)
		b0 = d.projectInto(b0, c.Workplane)
		da = core.ProjectVectorInto(sk, da, c.Workplane)
		db = core.ProjectVectorInto(sk, db, c.Workplane)
	}

	a0 = a0.Plus(explodeOffset)
	b0 = b0.Plus(explodeOffset)

	a1 := a0.Plus(da)
	b1 := b0.Plus(db)

	pi, skew := geom.AtIntersectionOfLinesSkew(a0, a0.Plus(da), b0, b0.Plus(db))

	if !skew {
		*ref = pi.Plus(offset)
		// We draw in a coordinate system centered at the intersection
		// point. One basis vector is da, and the other is normal to da and
		// in the plane that contains our lines (so normal to its normal).
		da = da.WithMagnitude(1)
		db = db.WithMagnitude(1)

		norm := da.Cross(db)

		dna := norm.Cross(da).WithMagnitude(1.0)
		dnb := norm.Cross(db).WithMagnitude(1.0)

		// da and db magnitudes are 1.0
		thetaf := libm.Acos(da.Dot(db))

		// Calculate median
		m := da.ScaledBy(libm.Cos(thetaf / 2)).Plus(dna.ScaledBy(libm.Sin(thetaf / 2)))
		rm := ref.Minus(pi)

		// Test which side we have to place an arc
		if m.Dot(rm) < 0 {
			da = da.ScaledBy(-1)
			dna = dna.ScaledBy(-1)
			db = db.ScaledBy(-1)
			dnb = dnb.ScaledBy(-1)
		}

		rda, rdna := rm.Dot(da), rm.Dot(dna)

		// Introduce minimal arc radius in pixels
		r := geom.Max(math.Sqrt(rda*rda+rdna*rdna), 15.0*pixels)

		th := ss.styleTextHeight(constraintStyle(c)) / camera.Scale
		vf := res.BuiltinVectorFont()
		swidth := vf.Width(th, ss.constraintLabel(c)) + 8*pixels
		sheight := vf.GetCapHeight(th) + 6*pixels
		textR := math.Sqrt(swidth*swidth+sheight*sheight) / 2.0
		*ref = pi.Plus(rm.WithMagnitude(geom.Max(rm.Magnitude(), 15*pixels+textR)))

		// Arrow points
		apa := da.ScaledBy(r).Plus(pi)
		apb := da.ScaledBy(r * libm.Cos(thetaf)).Plus(dna.ScaledBy(r * libm.Sin(thetaf))).Plus(pi)

		arrowW := 13 * pixels
		arrowVisible := apb.Minus(apa).Magnitude() > 2.5*arrowW
		// Arrow reversing indicator
		arrowRev := false

		// The minimal extension length in angular representation
		extAngle := 18 * pixels / r

		// Arc additional angle
		addAngle := 0.0
		// Arc start angle
		startAngle := 0.0

		// Arc extension to db. We have just enlarge angle value.
		if c.HasLabel() && rm.Dot(dnb) > 0.0 {
			// rm direction projected to plane with u = da, v = dna
			rmp := da.ScaledBy(rda).Plus(dna.ScaledBy(rdna)).WithMagnitude(1.0)
			// rmp and db magnitudes are 1.0
			addAngle = geom.Max(libm.Acos(rmp.Dot(db)), extAngle)

			if arrowVisible {
				startAngle = -extAngle
				addAngle += extAngle
				arrowRev = true
			}
		}

		// Arc extension to da. We are enlarge angle value and rewrite
		// basis to align along rm projection.
		if c.HasLabel() && rm.Dot(dna) < 0.0 {
			// rm direction projected to plane with u = da, v = dna
			rmp := da.ScaledBy(rda).Plus(dna.ScaledBy(rdna)).WithMagnitude(1.0)
			// rmp and da magnitudes are 1.0
			startAngle = -geom.Max(libm.Acos(rmp.Dot(da)), extAngle)
			addAngle = -startAngle

			if arrowVisible {
				addAngle += extAngle
				arrowRev = true
			}
		}

		var prev geom.Vector
		const n = 30
		for i := 0; i <= n; i++ {
			theta := startAngle + (float64(i)*(thetaf+addAngle))/n
			p := da.ScaledBy(r * libm.Cos(theta)).Plus(dna.ScaledBy(r * libm.Sin(theta))).Plus(pi)
			if i > 0 {
				if trim {
					d.doLineTrimmedAgainstBoxWith(hcs, *ref, prev, p, false, gr, gu, swidth, sheight+2*pixels)
				} else {
					d.doLine(hcs, prev, p)
				}
			}
			prev = p
		}

		d.doLineExtend(hcs, a0, a1, apa, 5.0*pixels)
		d.doLineExtend(hcs, b0, b1, apb, 5.0*pixels)

		// Draw arrows only when we have enough space.
		if arrowVisible {
			angleCorr := arrowW / (2.0 * r)
			if arrowRev {
				dna = dna.ScaledBy(-1.0)
				angleCorr = -angleCorr
			}
			d.doArrow(hcs, apa, dna, norm, arrowW, angleCorr)
			d.doArrow(hcs, apb, dna, norm, arrowW, thetaf+math.Pi-angleCorr)
		}
	} else {
		// The lines are skew; no wonderful way to illustrate that.
		pi = a0.Plus(b0).ScaledBy(0.5)
		*ref = pi.Plus(c.Disp.Offset)
		gu = gu.WithMagnitude(1)
		textHeight := ss.styleTextHeight(constraintStyle(c)) / camera.Scale
		trans := ref.Plus(gu.ScaledBy(-1.5 * res.BuiltinVectorFont().GetCapHeight(textHeight)))
		d.canvas.DrawVectorText("angle between skew lines", textHeight,
			trans, gr.WithMagnitude(1), gu.WithMagnitude(1), hcs)
	}
	return pi
}

// doLayout is Constraint::DoLayout: it draws the constraint, and gives
// its label's corner and its reference points.
func (d *constraintDrawer) doLayout(how constraintDrawAs, labelPos *geom.Vector, refs *[]geom.Vector) {
	gw := d.gw
	ss := gw.ss
	c := d.c
	if (how != constraintDrawHovered && how != constraintDrawSelected) && !gw.constraintIsVisible(c) {
		return
	}
	d.how, d.labelPos, d.refs = how, labelPos, refs

	// Unit vectors that describe our current view of the scene. One pixel
	// long, not one actual unit.
	camera := d.camera
	d.gr = camera.ProjRight.ScaledBy(1 / camera.Scale)
	d.gu = camera.ProjUp.ScaledBy(1 / camera.Scale)
	d.gn = d.gr.Cross(d.gu).WithMagnitude(1 / camera.Scale)

	d.textHeight = ss.styleTextHeight(constraintStyle(c)) / camera.Scale

	var color core.RGBA
	switch how {
	case constraintDrawDefault:
		color = ss.styleColor(constraintStyle(c))
		if ss.isConflicting(c) {
			color = d.gw.canvasColors().conflict
		}
	case constraintDrawHovered:
		color = ss.styleColor(hstyle(core.StyleHovered))
	case constraintDrawSelected:
		color = ss.styleColor(hstyle(core.StyleSelected))
	}
	d.stroke = ss.styleStroke(constraintStyle(c))
	d.stroke.Layer = render.LayerFront
	d.stroke.Color = color
	d.stroke.ZIndex = 4
	d.hcs = d.canvas.InternStroke(d.stroke)

	d.fill = render.Fill{Layer: render.LayerFront, Color: color, ZIndex: d.stroke.ZIndex}
	d.hcf = d.canvas.InternFill(d.fill)
	d.layout()
}

// layout lays the constraint out by its type.
func (d *constraintDrawer) layout() {
	switch d.c.Type {
	case core.ConstraintPtPtDistance:
		d.layoutPtPtDistance()
		return

	case core.ConstraintProjPtDistance:
		d.layoutProjPtDistance()
		return

	case core.ConstraintPtFaceDistance, core.ConstraintPtPlaneDistance:
		d.layoutPtPlaneDistance()
		return

	case core.ConstraintPtLineDistance:
		d.layoutPtLineDistance()
		return

	case core.ConstraintDiameter:
		d.layoutDiameter()
		return

	case core.ConstraintPointsCoincident:
		d.layoutPointsCoincident()
		return

	case core.ConstraintPtOnCircle, core.ConstraintPtOnLine, core.ConstraintPtOnCubic, core.ConstraintPtOnFace, core.ConstraintPtInPlane:
		d.layoutPtOnEntity()
		return

	case core.ConstraintPtOnSegment:
		d.layoutPtOnSegment()
		return

	case core.ConstraintWhereDragged:
		d.layoutWhereDragged()
		return

	case core.ConstraintSameOrientation:
		d.layoutSameOrientation()
		return

	case core.ConstraintEqualAngle:
		d.layoutEqualAngle()
		return

	case core.ConstraintAngle:
		d.layoutAngle()
		return

	case core.ConstraintAxisAngle:
		d.layoutAxisAngle()
		return

	case core.ConstraintGear, core.ConstraintRack:
		d.layoutMesh()
		return

	case core.ConstraintPerpendicular:
		d.layoutPerpendicular()
		return

	case core.ConstraintCurveCurveTangent, core.ConstraintCubicLineTangent, core.ConstraintArcLineTangent:
		d.layoutTangent()
		return

	case core.ConstraintParallel:
		d.layoutParallel()
		return

	case core.ConstraintEqualRadius:
		d.layoutEqualRadius()
		return

	case core.ConstraintEqualLineArcLen:
		d.layoutEqualLineArcLen()
		return

	case core.ConstraintLengthRatio, core.ConstraintLengthDifference, core.ConstraintEqualLengthLines:
		d.layoutEqualLength()
		return

	case core.ConstraintArcArcLenRatio, core.ConstraintArcArcDifference:
		d.layoutArcArcLength()
		return

	case core.ConstraintArcLineLenRatio, core.ConstraintArcLineDifference:
		d.layoutArcLineLength()
		return

	case core.ConstraintEqLenPtLineD:
		d.layoutEqLenPtLineD()
		return

	case core.ConstraintEqPtLnDistances:
		d.layoutEqPtLnDistances()
		return

	case core.ConstraintSymmetric, core.ConstraintSymmetricHoriz, core.ConstraintSymmetricVert,
		core.ConstraintSymmetricLine:
		d.layoutSymmetric()
		return

	case core.ConstraintAtMidpoint, core.ConstraintHorizontal, core.ConstraintVertical:
		d.layoutMidpointOrAxis()
		return

	case core.ConstraintComment:
		d.layoutComment()
		return
	}
	panic("ui: unexpected constraint type")
}

// layoutPtPtDistance lays out a core.ConstraintPtPtDistance constraint.
func (d *constraintDrawer) layoutPtPtDistance() {
	gw := d.gw
	c := d.c
	ap := d.pointNum(c.PtA)
	bp := d.pointNum(c.PtB)

	if !core.IsFreeIn3D(c.Workplane) {
		d.doProjectedPoint(d.hcs, &ap)
		d.doProjectedPoint(d.hcs, &bp)
	}

	if gw.constraintShouldDrawExploded(c) {
		// Offset A and B by the same offset so the constraint is drawn
		// in the plane of one of the exploded points (rather than at an
		// angle)
		offset := d.explodeOffset(c.PtA)
		ap = ap.Plus(offset)
		bp = bp.Plus(offset)
	}

	ref := ap.Plus(bp).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)

	d.doLineWithArrows(d.hcs, ref, ap, bp, false)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutProjPtDistance lays out a core.ConstraintProjPtDistance constraint.
func (d *constraintDrawer) layoutProjPtDistance() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	ap := d.pointNum(c.PtA)
	bp := d.pointNum(c.PtB)
	dp := bp.Minus(ap)
	pp := sk.Entity(c.EntityA).VectorGetNum(sk)

	if gw.constraintShouldDrawExploded(c) {
		// explode for whichever point is in the workplane (or the first
		// if both are)
		pt := sk.Entity(c.PtA)
		if pt.Group != c.Group {
			pt = sk.Entity(c.PtB)
		}
		if pt.Group == c.Group {
			offset := gw.entityExplodeOffset(pt)
			ap = ap.Plus(offset)
			bp = bp.Plus(offset)
		}
	}

	ref := ap.Plus(bp).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)

	pp = pp.WithMagnitude(1)
	dist := dp.Dot(pp)
	bpp := ap.Plus(pp.ScaledBy(dist))
	d.doStippledLine(d.hcs, ap, bpp)
	d.doStippledLine(d.hcs, bp, bpp)

	d.doLineWithArrows(d.hcs, ref, ap, bpp, false)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutPtPlaneDistance lays out a core.ConstraintPtFaceDistance, core.ConstraintPtPlaneDistance constraint.
func (d *constraintDrawer) layoutPtPlaneDistance() {
	sk := d.gw.sk()
	c := d.c
	pt := d.drawNum(c.PtA)
	enta := sk.Entity(c.EntityA)
	var n, p geom.Vector
	if c.Type == core.ConstraintPtPlaneDistance {
		n = enta.NormalEntity(sk).NormalN(sk)
		p = enta.WorkplaneGetOffset(sk)
	} else {
		n = enta.FaceGetNormalNum(sk)
		p = enta.FaceGetPointNum(sk)
	}

	dist := p.Minus(pt).Dot(n)
	closest := pt.Plus(n.WithMagnitude(dist))

	ref := closest.Plus(pt).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)

	if !pt.Equals(closest) {
		d.doLineWithArrows(d.hcs, ref, pt, closest, true)
	}
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutPtLineDistance lays out a core.ConstraintPtLineDistance constraint.
func (d *constraintDrawer) layoutPtLineDistance() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	ptEntity := sk.Entity(c.PtA)
	pt := ptEntity.PointGetNum(sk)
	line := sk.Entity(c.EntityA)
	lA := d.pointNum(line.Point[0])
	lB := d.pointNum(line.Point[1])
	dl := lB.Minus(lA)

	if !core.IsFreeIn3D(c.Workplane) {
		lA = d.projectInto(lA, c.Workplane)
		lB = d.projectInto(lB, c.Workplane)
		d.doProjectedPoint(d.hcs, &pt)
	}

	// Only explode if the point and line are in the same group (and
	// that group is a sketch with explode enabled) otherwise it's too
	// visually confusing to figure out what the correct projections
	// should be.
	shouldExplode := gw.constraintShouldDrawExploded(c) &&
		ptEntity.Group == c.Group && line.Group == c.Group
	if shouldExplode {
		offset := gw.entityExplodeOffset(ptEntity)
		pt = pt.Plus(offset)
		lA = lA.Plus(offset)
		lB = lB.Plus(offset)
	}

	// Find the closest point on the line
	closest := pt.ClosestPointOnLine(lA, dl)

	ref := closest.Plus(pt).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)

	if !pt.Equals(closest) {
		d.doLineWithArrows(d.hcs, ref, pt, closest, true)

		// Draw projected point
		a := pt
		b := closest
		ab := a.Minus(b)
		ar := a.Minus(ref)
		n := ab.Cross(ar)
		out := ab.Cross(n).WithMagnitude(1)
		out = out.ScaledBy(-out.Dot(ar))
		be := b.Plus(out)
		np := lA.Minus(pt).Cross(lB.Minus(pt)).WithMagnitude(1.0)
		d.doProjectedPointToPlane(d.hcs, &be, np, pt)

		// Extensions to line
		pixels := 1.0 / d.camera.Scale
		refClosest := ref.ClosestPointOnLine(lA, dl)
		ddl := dl.Dot(dl)
		if math.Abs(ddl) > geom.LengthEps*geom.LengthEps {
			t := refClosest.Minus(lA).Dot(dl) / ddl
			if t < 0.0 {
				d.doLine(d.hcs, refClosest.Minus(dl.WithMagnitude(10.0*pixels)), lA)
			} else if t > 1.0 {
				d.doLine(d.hcs, refClosest.Plus(dl.WithMagnitude(10.0*pixels)), lB)
			}
		}
	}

	if !core.IsFreeIn3D(c.Workplane) {
		// Draw the projection marker from the closest point on the
		// projected line to the projected point on the real line.
		lAB := lA.Minus(lB)
		t := lA.Minus(closest).DivProjected(lAB)

		lA := d.pointNum(line.Point[0])
		lB := d.pointNum(line.Point[1])

		c2 := lA.ScaledBy(1 - t).Plus(lB.ScaledBy(t))
		d.doProjectedPoint(d.hcs, &c2)
	}
}

// layoutDiameter lays out a core.ConstraintDiameter constraint.
func (d *constraintDrawer) layoutDiameter() {
	sk := d.gw.sk()
	c := d.c
	circle := sk.Entity(c.EntityA)
	center := d.drawNum(circle.Point[0])
	q := sk.Entity(circle.Normal).NormalGetNum(sk)
	n := q.RotationN().WithMagnitude(1)
	r := circle.CircleGetRadiusNum(sk)

	ref := center.Plus(c.Disp.Offset)
	// Force the label into the same plane as the circle.
	ref = ref.Minus(n.ScaledBy(n.Dot(ref) - n.Dot(center)))
	d.addRef(ref)

	mark := ref.Minus(center)
	mark = mark.WithMagnitude(mark.Magnitude() - r)
	d.doLineTrimmedAgainstBox(d.hcs, ref, ref, ref.Minus(mark), true)

	var topLeft geom.Vector
	d.doLabel(d.hcs, ref, &topLeft, d.gr, d.gu)
	if d.labelPos != nil {
		*d.labelPos = topLeft
	}
}

// layoutPointsCoincident lays out a core.ConstraintPointsCoincident constraint.
func (d *constraintDrawer) layoutPointsCoincident() {
	ss := d.gw.ss
	c := d.c
	if d.how == constraintDrawDefault {
		// Let's adjust the color of this constraint to have the same
		// rough luma as the point color, so that the constraint does
		// not stand out in an ugly way.
		cd := ss.styleColor(hstyle(core.StyleDatum))
		cc := ss.styleColor(hstyle(core.StyleConstraint))
		// convert from 8-bit color to a vector
		vd := geom.Vector{X: float64(cd.RedF()), Y: float64(cd.GreenF()), Z: float64(cd.BlueF())}
		vc := geom.Vector{X: float64(cc.RedF()), Y: float64(cc.GreenF()), Z: float64(cc.BlueF())}
		// and scale the constraint color to have the same magnitude as
		// the datum color, maybe a bit dimmer
		vc = vc.WithMagnitude(vd.Magnitude() * 0.9)
		// and set the color to that.
		d.fill.Color = core.RGBAFromFloat(float32(vc.X), float32(vc.Y), float32(vc.Z), 1.0)
		d.hcf = d.canvas.InternFill(d.fill)
	}

	for a := range 2 {
		r := d.camera.ProjRight.ScaledBy(float64(a+1) / d.camera.Scale)
		dd := d.camera.ProjUp.ScaledBy(float64(2-a) / d.camera.Scale)
		for i := range 2 {
			h := c.PtA
			if i != 0 {
				h = c.PtB
			}
			p := d.drawNum(h)
			d.addRef(p)
			d.canvas.DrawQuad(p.Plus(r).Plus(dd), p.Plus(r).Minus(dd),
				p.Minus(r).Minus(dd), p.Minus(r).Plus(dd), d.hcf)
		}
	}
}

// layoutPtOnEntity lays out a core.ConstraintPtOnCircle, core.ConstraintPtOnLine, core.ConstraintPtOnFace, core.ConstraintPtInPlane constraint.
func (d *constraintDrawer) layoutPtOnEntity() {
	sk := d.gw.sk()
	c := d.c
	s := 8 / d.camera.Scale
	p := d.drawNum(c.PtA)
	d.addRef(p)
	var r, dd geom.Vector
	switch c.Type {
	case core.ConstraintPtOnFace:
		n := sk.Entity(c.EntityA).FaceGetNormalNum(sk)
		r = n.NormalDir(0)
		dd = n.NormalDir(1)
	case core.ConstraintPtInPlane:
		n := sk.Entity(c.EntityA).NormalEntity(sk)
		r = n.NormalU(sk)
		dd = n.NormalV(sk)
	default:
		r = d.gr
		dd = d.gu
		s *= 6.0 / 8 // draw these a little smaller
	}
	r = r.WithMagnitude(s)
	dd = dd.WithMagnitude(s)
	d.doLine(d.hcs, p.Plus(r).Plus(dd), p.Plus(r).Minus(dd))
	d.doLine(d.hcs, p.Plus(r).Minus(dd), p.Minus(r).Minus(dd))
	d.doLine(d.hcs, p.Minus(r).Minus(dd), p.Minus(r).Plus(dd))
	d.doLine(d.hcs, p.Minus(r).Plus(dd), p.Plus(r).Plus(dd))
}

// layoutPtOnSegment lays out a core.ConstraintPtOnSegment constraint: a
// diamond, where a point on the line has a square.
func (d *constraintDrawer) layoutPtOnSegment() {
	p := d.drawNum(d.c.PtA)
	d.addRef(p)
	s := 6 / d.camera.Scale
	r := d.gr.WithMagnitude(s)
	u := d.gu.WithMagnitude(s)
	d.doLine(d.hcs, p.Plus(r), p.Plus(u))
	d.doLine(d.hcs, p.Plus(u), p.Minus(r))
	d.doLine(d.hcs, p.Minus(r), p.Minus(u))
	d.doLine(d.hcs, p.Minus(u), p.Plus(r))
}

// layoutWhereDragged lays out a core.ConstraintWhereDragged constraint.
func (d *constraintDrawer) layoutWhereDragged() {
	c := d.c
	p := d.drawNum(c.PtA)
	d.addRef(p)
	u := p.Plus(d.gu.WithMagnitude(8 / d.camera.Scale)).Plus(d.gr.WithMagnitude(8 / d.camera.Scale))
	uu := u.Minus(d.gu.WithMagnitude(5 / d.camera.Scale))
	ur := u.Minus(d.gr.WithMagnitude(5 / d.camera.Scale))
	// Draw four little crop marks, uniformly spaced (by ninety degree
	// rotations) around the point.
	for range 4 {
		d.doLine(d.hcs, u, uu)
		d.doLine(d.hcs, u, ur)
		u = u.RotatedAbout(p, d.gn, math.Pi/2)
		ur = ur.RotatedAbout(p, d.gn, math.Pi/2)
		uu = uu.RotatedAbout(p, d.gn, math.Pi/2)
	}
}

// layoutAxisAngle lays out a core.ConstraintAxisAngle constraint: a
// stippled line from the axis along the normal's u, where the angle is
// counted from, another to the point, and the label between them.
func (d *constraintDrawer) layoutAxisAngle() {
	sk := d.gw.sk()
	c := d.c
	foot, r := c.AxisAngleOffset(sk)
	_, u, _ := c.AxisFrameNum(sk)
	p := d.pointNum(c.PtB)
	zero := foot.Plus(u.ScaledBy(r))
	d.doStippledLine(d.hcs, foot, zero)
	d.doStippledLine(d.hcs, foot, p)
	ref := zero.Plus(p).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutMesh lays out a core.ConstraintGear or core.ConstraintRack
// constraint: a stippled line between the two centres, or from the
// pinion's to the rack's line, and the label on it.
func (d *constraintDrawer) layoutMesh() {
	c := d.c
	a, b, ok := d.gw.sk().MeshLabelEnds(c)
	if !ok {
		return
	}
	d.doStippledLine(d.hcs, a, b)
	ref := a.Plus(b).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.addRef(ref)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutSameOrientation lays out a core.ConstraintSameOrientation constraint.
func (d *constraintDrawer) layoutSameOrientation() {
	sk := d.gw.sk()
	c := d.c
	for i := range 2 {
		h := c.EntityA
		if i != 0 {
			h = c.EntityB
		}
		e := sk.Entity(h)
		q := e.NormalGetNum(sk)
		n := q.RotationN().WithMagnitude(25 / d.camera.Scale)
		u := q.RotationU().WithMagnitude(6 / d.camera.Scale)
		at := d.pointNum(e.Point[0])
		p := at.Plus(n.WithMagnitude(10 / d.camera.Scale))
		d.addMark(p, at)

		d.doLine(d.hcs, p.Plus(u), p.Minus(u).Plus(n))
		d.doLine(d.hcs, p.Minus(u), p.Plus(u).Plus(n))
	}
}

// layoutEqualAngle lays out a core.ConstraintEqualAngle constraint.
func (d *constraintDrawer) layoutEqualAngle() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	var ref geom.Vector
	a := sk.Entity(c.EntityA)
	b := sk.Entity(c.EntityB)
	cc := sk.Entity(c.EntityC)
	dd := sk.Entity(c.EntityD)

	a0 := a.VectorGetStartPoint(sk)
	b0 := b.VectorGetStartPoint(sk)
	c0 := cc.VectorGetStartPoint(sk)
	d0 := dd.VectorGetStartPoint(sk)
	da := a.VectorGetNum(sk)
	db := b.VectorGetNum(sk)
	dc := cc.VectorGetNum(sk)
	ddv := dd.VectorGetNum(sk)

	if c.Other {
		a0 = a0.Plus(da)
		da = da.ScaledBy(-1)
	}

	vertex := d.doArcForAngle(d.hcs, a0, da, b0, db, da.WithMagnitude(40/d.camera.Scale), &ref, false, gw.entityExplodeOffset(a))
	d.addMark(ref, vertex)
	vertex = d.doArcForAngle(d.hcs, c0, dc, d0, ddv, dc.WithMagnitude(40/d.camera.Scale), &ref, false, gw.entityExplodeOffset(cc))
	d.addMark(ref, vertex)
}

// layoutAngle lays out a core.ConstraintAngle constraint.
func (d *constraintDrawer) layoutAngle() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	a := sk.Entity(c.EntityA)
	b := sk.Entity(c.EntityB)

	a0 := a.VectorGetStartPoint(sk)
	b0 := b.VectorGetStartPoint(sk)
	da := a.VectorGetNum(sk)
	db := b.VectorGetNum(sk)
	if c.Other {
		a0 = a0.Plus(da)
		da = da.ScaledBy(-1)
	}

	var ref geom.Vector
	vertex := d.doArcForAngle(d.hcs, a0, da, b0, db, c.Disp.Offset, &ref, true, gw.entityExplodeOffset(a))
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
	d.addMark(ref, vertex.Plus(c.Disp.Offset))
}

// layoutPerpendicular lays out a core.ConstraintPerpendicular constraint.
func (d *constraintDrawer) layoutPerpendicular() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	var u, v geom.Vector
	var rn, ru geom.Vector
	if core.IsFreeIn3D(c.Workplane) {
		rn = d.gn
		ru = d.gu
	} else {
		normal := sk.Entity(c.Workplane).NormalEntity(sk)
		rn = normal.NormalN(sk)
		ru = normal.NormalV(sk) // ru meaning r_up, not u/v
	}

	for i := range 2 {
		h := c.EntityA
		if i != 0 {
			h = c.EntityB
		}
		e := sk.Entity(h)

		if i == 0 {
			// Calculate orientation of perpendicular sign only once, so
			// that it's the same both times it's drawn
			u = e.VectorGetNum(sk)
			u = u.WithMagnitude(16 / d.camera.Scale)
			v = rn.Cross(u).WithMagnitude(16 / d.camera.Scale)
			// a bit of bias to stop it from flickering between the two
			// possibilities
			if math.Abs(u.Dot(ru)) < math.Abs(v.Dot(ru))+geom.LengthEps {
				u, v = v, u
			}
			if u.Dot(ru) < 0 {
				u = u.ScaledBy(-1)
			}
		}

		p := e.VectorGetRefPoint(sk).Plus(gw.entityExplodeOffset(e))
		s := p.Plus(u).Plus(v)
		d.doLine(d.hcs, s, s.Plus(v))
		m := s.Plus(v.ScaledBy(0.5))
		d.doLine(d.hcs, m, m.Plus(u))
		d.addMark(m, p)
	}
}

// layoutTangent lays out a core.ConstraintCurveCurveTangent, core.ConstraintCubicLineTangent, core.ConstraintArcLineTangent constraint.
func (d *constraintDrawer) layoutTangent() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	// Where the letter goes, pixels off the place the curves touch at.
	var textAt, at, u, v geom.Vector

	switch {
	case sk.TangentToCircle(c):
		wn := sk.Entity(c.Workplane).NormalEntity(sk)
		u, v = wn.NormalU(sk), wn.NormalV(sk)
		var out geom.Vector
		at, out = d.circleTouch()
		textAt = at.Plus(out.WithMagnitude(14 / d.camera.Scale))
	case c.Type == core.ConstraintArcLineTangent:
		arc := sk.Entity(c.EntityA)
		norm := sk.Entity(arc.Normal)
		ctr := d.drawNum(arc.Point[0])
		pi := 1
		if c.Other {
			pi = 2
		}
		p := d.drawNum(arc.Point[pi])
		r := p.Minus(ctr)
		at = p
		textAt = p.Plus(r.WithMagnitude(14 / d.camera.Scale))
		u = norm.NormalU(sk)
		v = norm.NormalV(sk)
	case c.Type == core.ConstraintCubicLineTangent:
		var n geom.Vector
		if core.IsFreeIn3D(c.Workplane) {
			u, v, n = d.gr, d.gu, d.gn
		} else {
			wn := sk.Entity(c.Workplane).NormalEntity(sk)
			u, v, n = wn.NormalU(sk), wn.NormalV(sk), wn.NormalN(sk)
		}

		cubic := sk.Entity(c.EntityA)
		var p geom.Vector
		if c.Other {
			p = cubic.CubicGetFinishNum(sk)
		} else {
			p = cubic.CubicGetStartNum(sk)
		}
		p = p.Plus(gw.entityExplodeOffset(cubic))
		dir := sk.Entity(c.EntityB).VectorGetNum(sk)
		out := n.Cross(dir)
		at = p
		textAt = p.Plus(out.WithMagnitude(14 / d.camera.Scale))
	default:
		wn := sk.Entity(c.Workplane).NormalEntity(sk)
		u, v = wn.NormalU(sk), wn.NormalV(sk)
		n := wn.NormalN(sk)
		eA := sk.Entity(c.EntityA)
		// Big pain; we have to get a vector tangent to the curve at
		// the shared point, which could be from either a cubic or an
		// arc.
		var dir geom.Vector
		if c.Other {
			at = eA.EndpointFinish(sk).Plus(gw.entityExplodeOffset(eA))
			if eA.Type == core.EntityCubic {
				dir = eA.CubicGetFinishTangentNum(sk)
			} else {
				dir = d.pointNum(eA.Point[0]).Minus(d.pointNum(eA.Point[2]))
				dir = n.Cross(dir)
			}
		} else {
			at = eA.EndpointStart(sk).Plus(gw.entityExplodeOffset(eA))
			if eA.Type == core.EntityCubic {
				dir = eA.CubicGetStartTangentNum(sk)
			} else {
				dir = d.pointNum(eA.Point[0]).Minus(d.pointNum(eA.Point[1]))
				dir = n.Cross(dir)
			}
		}
		dir = n.Cross(dir)
		textAt = at.Plus(dir.WithMagnitude(14 / d.camera.Scale))
	}

	ex := res.BuiltinVectorFont().Extents(d.textHeight, "T")
	d.canvas.DrawVectorText("T", d.textHeight, textAt.Minus(ex.ScaledBy(0.5)),
		u.WithMagnitude(1), v.WithMagnitude(1), d.hcs)
	d.addMark(textAt, at)
}

// circleTouch is where the two of a tangent constraint of a circle touch,
// and the direction there out of the circle.
func (d *constraintDrawer) circleTouch() (at, out geom.Vector) {
	sk := d.gw.sk()
	c := d.c
	ea, eb := sk.Entity(c.EntityA), sk.Entity(c.EntityB)
	a := d.drawNum(ea.Point[0])
	if eb.Type == core.EntityLineSegment {
		p, q := d.drawNum(eb.Point[0]), d.drawNum(eb.Point[1])
		at = a.ClosestPointOnLine(p, q.Minus(p))
		return at, at.Minus(a)
	}
	b := d.drawNum(eb.Point[0])
	if c.Other && c.Other2 {
		out = a.Minus(b)
		return b.Plus(out.WithMagnitude(eb.CircleGetRadiusNum(sk))), out
	}
	out = b.Minus(a)
	return a.Plus(out.WithMagnitude(ea.CircleGetRadiusNum(sk))), out
}

// layoutParallel lays out a core.ConstraintParallel constraint.
func (d *constraintDrawer) layoutParallel() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	for i := range 2 {
		h := c.EntityA
		if i != 0 {
			h = c.EntityB
		}
		e := sk.Entity(h)
		n := e.VectorGetNum(sk)
		n = n.WithMagnitude(25 / d.camera.Scale)
		u := d.gn.Cross(n).WithMagnitude(4 / d.camera.Scale)
		p := e.VectorGetRefPoint(sk)

		if gw.constraintShouldDrawExploded(c) {
			p = p.Plus(gw.entityExplodeOffset(e))
		}

		d.doLine(d.hcs, p.Plus(u), p.Plus(u).Plus(n))
		d.doLine(d.hcs, p.Minus(u), p.Minus(u).Plus(n))
		d.addMark(p.Plus(n.ScaledBy(0.5)), p)
	}
}

// layoutEqualRadius lays out a core.ConstraintEqualRadius constraint.
func (d *constraintDrawer) layoutEqualRadius() {
	c := d.c
	for i := range 2 {
		var ref geom.Vector
		h := c.EntityA
		if i != 0 {
			h = c.EntityB
		}
		d.doEqualRadiusTicks(d.hcs, h, &ref)
		d.addRef(ref)
	}
}

// layoutEqualLineArcLen lays out a core.ConstraintEqualLineArcLen constraint.
func (d *constraintDrawer) layoutEqualLineArcLen() {
	sk := d.gw.sk()
	c := d.c
	line := sk.Entity(c.EntityA)
	var ref geom.Vector
	d.doEqualLenTicks(d.hcs, d.drawNum(line.Point[0]), d.drawNum(line.Point[1]), d.gn, &ref)
	d.addRef(ref)
	d.doEqualRadiusTicks(d.hcs, c.EntityB, &ref)
	d.addRef(ref)
}

// layoutEqualLength lays out a core.ConstraintLengthRatio, core.ConstraintLengthDifference, core.ConstraintEqualLengthLines constraint.
func (d *constraintDrawer) layoutEqualLength() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	var a, b geom.Vector
	for i := range 2 {
		h := c.EntityA
		if i != 0 {
			h = c.EntityB
		}
		e := sk.Entity(h)
		a = d.pointNum(e.Point[0])
		b = d.pointNum(e.Point[1])

		if !core.IsFreeIn3D(c.Workplane) {
			d.doProjectedPoint(d.hcs, &a)
			d.doProjectedPoint(d.hcs, &b)
		}

		if gw.constraintShouldDrawExploded(c) {
			offset := gw.entityExplodeOffset(e)
			a = a.Plus(offset)
			b = b.Plus(offset)
		}

		var ref geom.Vector
		d.doEqualLenTicks(d.hcs, a, b, d.gn, &ref)
		d.addRef(ref)
	}
	if c.Type == core.ConstraintLengthRatio || c.Type == core.ConstraintLengthDifference {
		ref := a.Plus(b).ScaledBy(0.5).Plus(c.Disp.Offset)
		d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
	}
}

// layoutArcArcLength lays out a core.ConstraintArcArcLenRatio, core.ConstraintArcArcDifference constraint.
func (d *constraintDrawer) layoutArcArcLength() {
	sk := d.gw.sk()
	c := d.c
	circle := sk.Entity(c.EntityA)
	center := d.pointNum(circle.Point[0])
	q := sk.Entity(circle.Normal).NormalGetNum(sk)
	n := q.RotationN().WithMagnitude(1)

	var ref2 geom.Vector
	d.doEqualRadiusTicks(d.hcs, c.EntityA, &ref2)
	d.doEqualRadiusTicks(d.hcs, c.EntityB, &ref2)

	ref := center.Plus(c.Disp.Offset)
	// Force the label into the same plane as the circle.
	ref = ref.Minus(n.ScaledBy(n.Dot(ref) - n.Dot(center)))
	d.addRef(ref)
	var topLeft geom.Vector
	d.doLabel(d.hcs, ref, &topLeft, d.gr, d.gu)
	if d.labelPos != nil {
		*d.labelPos = topLeft
	}
}

// layoutArcLineLength lays out a core.ConstraintArcLineLenRatio, core.ConstraintArcLineDifference constraint.
func (d *constraintDrawer) layoutArcLineLength() {
	sk := d.gw.sk()
	c := d.c
	e := sk.Entity(c.EntityA)
	a := d.pointNum(e.Point[0])
	b := d.pointNum(e.Point[1])
	var ref geom.Vector
	d.doEqualLenTicks(d.hcs, a, b, d.gn, &ref)
	d.addRef(ref)
	d.doEqualRadiusTicks(d.hcs, c.EntityB, &ref)
	d.addRef(ref)
	ref = a.Plus(b).ScaledBy(0.5).Plus(c.Disp.Offset)
	d.doLabel(d.hcs, ref, d.labelPos, d.gr, d.gu)
}

// layoutEqLenPtLineD lays out a core.ConstraintEqLenPtLineD constraint.
func (d *constraintDrawer) layoutEqLenPtLineD() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	forLen := sk.Entity(c.EntityA)
	a := d.pointNum(forLen.Point[0])
	b := d.pointNum(forLen.Point[1])
	if !core.IsFreeIn3D(c.Workplane) {
		d.doProjectedPoint(d.hcs, &a)
		d.doProjectedPoint(d.hcs, &b)
	}
	if gw.constraintShouldDrawExploded(c) {
		offset := gw.entityExplodeOffset(forLen)
		a = a.Plus(offset)
		b = b.Plus(offset)
	}
	var refa geom.Vector
	d.doEqualLenTicks(d.hcs, a, b, d.gn, &refa)
	d.addRef(refa)

	ln := sk.Entity(c.EntityB)
	la := d.pointNum(ln.Point[0])
	lb := d.pointNum(ln.Point[1])
	pt := d.pointNum(c.PtA)
	if !core.IsFreeIn3D(c.Workplane) {
		d.doProjectedPoint(d.hcs, &pt)
		la = d.projectInto(la, c.Workplane)
		lb = d.projectInto(lb, c.Workplane)
	}

	closest := pt.ClosestPointOnLine(la, lb.Minus(la))
	if gw.constraintShouldDrawExploded(c) {
		offset := d.explodeOffset(c.PtA)
		pt = pt.Plus(offset)
		closest = closest.Plus(offset)
	}
	d.doLine(d.hcs, pt, closest)
	var refb geom.Vector
	d.doEqualLenTicks(d.hcs, pt, closest, d.gn, &refb)
	d.addRef(refb)
}

// layoutEqPtLnDistances lays out a core.ConstraintEqPtLnDistances constraint.
func (d *constraintDrawer) layoutEqPtLnDistances() {
	gw := d.gw
	sk := d.gw.sk()
	c := d.c
	for i := range 2 {
		hl, hp := c.EntityA, c.PtA
		if i != 0 {
			hl, hp = c.EntityB, c.PtB
		}
		ln := sk.Entity(hl)
		la := d.pointNum(ln.Point[0])
		lb := d.pointNum(ln.Point[1])
		pte := sk.Entity(hp)
		pt := pte.PointGetNum(sk)

		if !core.IsFreeIn3D(c.Workplane) {
			d.doProjectedPoint(d.hcs, &pt)
			la = d.projectInto(la, c.Workplane)
			lb = d.projectInto(lb, c.Workplane)
		}

		closest := pt.ClosestPointOnLine(la, lb.Minus(la))
		if gw.constraintShouldDrawExploded(c) {
			offset := gw.entityExplodeOffset(pte)
			pt = pt.Plus(offset)
			closest = closest.Plus(offset)
		}
		d.doLine(d.hcs, pt, closest)

		var ref geom.Vector
		d.doEqualLenTicks(d.hcs, pt, closest, d.gn, &ref)
		d.addRef(ref)
	}
}

// layoutSymmetric lays out a core.ConstraintSymmetric, core.ConstraintSymmetricHoriz, core.ConstraintSymmetricVert, core.ConstraintSymmetricLine constraint.
func (d *constraintDrawer) layoutSymmetric() {
	sk := d.gw.sk()
	c := d.c
	var n geom.Vector
	switch c.Type {
	case core.ConstraintSymmetric:
		n = sk.Entity(c.EntityA).NormalEntity(sk).NormalN(sk)
	case core.ConstraintSymmetricHoriz:
		n = sk.Entity(c.Workplane).NormalEntity(sk).NormalU(sk)
	case core.ConstraintSymmetricVert:
		n = sk.Entity(c.Workplane).NormalEntity(sk).NormalV(sk)
	default:
		ln := sk.Entity(c.EntityA)
		la := d.pointNum(ln.Point[0])
		lb := d.pointNum(ln.Point[1])
		la = d.projectInto(la, c.Workplane)
		lb = d.projectInto(lb, c.Workplane)
		n = lb.Minus(la)
		nw := sk.Entity(c.Workplane).NormalEntity(sk).NormalN(sk)
		n = n.RotatedAroundAxis(nw, math.Pi/2)
	}
	a := d.drawNum(c.PtA)
	b := d.drawNum(c.PtB)

	for i := range 2 {
		tail, dd := a, b
		if i != 0 {
			tail, dd = b, a
		}
		dd = dd.Minus(tail)
		// Project the direction in which the arrow is drawn normal to
		// the symmetry plane; for projected symmetry constraints, they
		// might not be in the same direction, even when the constraint
		// is fully solved.
		dd = n.ScaledBy(dd.Dot(n))
		dd = dd.WithMagnitude(20 / d.camera.Scale)
		tip := tail.Plus(dd)

		d.doLine(d.hcs, tail, tip)
		dd = dd.WithMagnitude(9 / d.camera.Scale)
		d.doLine(d.hcs, tip, tip.Minus(dd.RotatedAroundAxis(d.gn, 0.6)))
		d.doLine(d.hcs, tip, tip.Minus(dd.RotatedAroundAxis(d.gn, -0.6)))
		d.addMark(tip, tail)
	}
}

// layoutMidpointOrAxis lays out a core.ConstraintAtMidpoint, core.ConstraintHorizontal, core.ConstraintVertical constraint.
func (d *constraintDrawer) layoutMidpointOrAxis() {
	sk := d.gw.sk()
	c := d.c
	if c.EntityA.V != 0 {
		var r, u, n geom.Vector
		if core.IsFreeIn3D(c.Workplane) {
			r, u, n = d.gr, d.gu, d.gn
		} else {
			wn := sk.Entity(c.Workplane).NormalEntity(sk)
			r = wn.NormalU(sk)
			u = wn.NormalV(sk)
			n = r.Cross(u)
		}
		// For "at midpoint", this branch is always taken.
		e := sk.Entity(c.EntityA)
		a := d.drawNum(e.Point[0])
		b := d.drawNum(e.Point[1])
		m := a.ScaledBy(0.5).Plus(b.ScaledBy(0.5))
		offset := a.Minus(b).Cross(n)
		if e.Type == core.EntityArcOfCircle {
			// Its points are the centre and the two ends, and its middle a
			// radius off, to the right of the way between those.
			an := e.NormalEntity(sk).NormalN(sk)
			offset = an.Cross(d.drawNum(e.Point[2]).Minus(b))
			m = a.Minus(offset.WithMagnitude(e.CircleGetRadiusNum(sk)))
		}
		offset = offset.WithMagnitude(d.textHeight)
		// Draw midpoint constraint on other side of line, so that a
		// line can be midpoint and horizontal at same time.
		if c.Type == core.ConstraintAtMidpoint {
			offset = offset.ScaledBy(-1)
		}

		var s string
		switch c.Type {
		case core.ConstraintHorizontal:
			s = "H"
		case core.ConstraintVertical:
			s = "V"
		case core.ConstraintAtMidpoint:
			s = "M"
		}
		o := m.Plus(offset).Plus(u.WithMagnitude(d.textHeight / 5))
		ex := res.BuiltinVectorFont().Extents(d.textHeight, s)
		shift := r.WithMagnitude(ex.X).Plus(u.WithMagnitude(ex.Y))

		d.canvas.DrawVectorText(s, d.textHeight, o.Minus(shift.ScaledBy(0.5)),
			r.WithMagnitude(1), u.WithMagnitude(1), d.hcs)
		d.addMark(o, m)
	} else {
		a := d.drawNum(c.PtA)
		b := d.drawNum(c.PtB)

		w := sk.Entity(c.Workplane).NormalEntity(sk)
		cu, cv, cn := w.NormalU(sk), w.NormalV(sk), w.NormalN(sk)

		for i := range 2 {
			o, oo := a, a.Minus(b)
			if i != 0 {
				o, oo = b, b.Minus(a)
			}
			dd := cv
			if c.Type == core.ConstraintHorizontal {
				dd = cu
			}
			if oo.Dot(dd) < 0 {
				dd = dd.ScaledBy(-1)
			}

			dp := cn.Cross(dd)
			dd = dd.WithMagnitude(14 / d.camera.Scale)
			cc := o.Minus(dd)
			d.doLine(d.hcs, o, cc)
			dd = dd.WithMagnitude(3 / d.camera.Scale)
			dp = dp.WithMagnitude(2 / d.camera.Scale)
			d.canvas.DrawQuad(cc.Plus(dd).Plus(dp), cc.Minus(dd).Plus(dp),
				cc.Minus(dd).Minus(dp), cc.Plus(dd).Minus(dp), d.hcf)
			d.addMark(cc, o)
		}
	}
}

// layoutComment lays out a core.ConstraintComment constraint.
func (d *constraintDrawer) layoutComment() {
	ss := d.gw.ss
	sk := d.gw.sk()
	c := d.c
	var u, v geom.Vector
	if core.IsFreeIn3D(c.Workplane) {
		u, v = d.gr, d.gu
	} else {
		norm := sk.Entity(c.Workplane).NormalEntity(sk)
		u, v = norm.NormalU(sk), norm.NormalV(sk)
	}

	if c.Disp.Style.V != 0 {
		color := d.stroke.Color
		d.stroke = ss.styleStroke(c.Disp.Style)
		d.stroke.Layer = render.LayerFront
		if d.how != constraintDrawDefault {
			d.stroke.Color = color
		}
		d.hcs = d.canvas.InternStroke(d.stroke)
	}
	ref := c.Disp.Offset
	if c.PtA.V != 0 {
		ref = d.pointNum(c.PtA).Plus(c.Disp.Offset)
	}
	d.doLabel(d.hcs, ref, d.labelPos, u, v)
	d.addRef(ref)
}

// drawConstraint is Constraint::Draw.
func (gw *graphicsWindow) drawConstraint(c *core.Constraint, how constraintDrawAs, canvas render.Canvas) {
	d := &constraintDrawer{gw: gw, c: c, canvas: canvas, camera: canvas.Camera()}
	d.doLayout(how, nil, nil)
}

// constraintLabelPos is Constraint::GetLabelPos.
func (gw *graphicsWindow) constraintLabelPos(c *core.Constraint, camera *render.Camera) geom.Vector {
	var p geom.Vector
	op := &render.ObjectPicker{Cam: *camera}
	d := &constraintDrawer{gw: gw, c: c, canvas: op, camera: op.Camera()}
	d.doLayout(constraintDrawDefault, &p, nil)
	return p
}

// constraintReferencePoints is Constraint::GetReferencePoints.
func (gw *graphicsWindow) constraintReferencePoints(c *core.Constraint, camera *render.Camera) []geom.Vector {
	var refs []geom.Vector
	op := &render.ObjectPicker{Cam: *camera}
	d := &constraintDrawer{gw: gw, c: c, canvas: op, camera: op.Camera()}
	d.doLayout(constraintDrawDefault, nil, &refs)
	return refs
}

// constraintHeldPoints are where constraint c is in the model: its
// reference points, but for a mark drawn some pixels off the model the
// place it marks. They are the same whatever camera's scale and offset.
func (gw *graphicsWindow) constraintHeldPoints(c *core.Constraint, camera *render.Camera) []geom.Vector {
	var holds []geom.Vector
	op := &render.ObjectPicker{Cam: *camera}
	d := &constraintDrawer{gw: gw, c: c, canvas: op, camera: op.Camera(), holds: &holds}
	d.doLayout(constraintDrawDefault, nil, nil)
	return holds
}
