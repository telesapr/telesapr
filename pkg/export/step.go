package export

// Export a STEP file describing our ratpoly shell.

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/cfmt"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// fp is the coordinate precision: LENGTH_EPS is 1e-6, so five decimal
// places round out errors like 0.999999mm.
const stepCartesianPointFormat = "#%d=CARTESIAN_POINT('',(%.5f,%.5f,%.5f));\n"

const stepPrecision = 2 * core.LengthEps

type stepAlias struct {
	reference int
	aliases   []int
}

type stepPointAlias struct {
	alias       stepAlias
	vertexAlias stepAlias
	v           geom.Vector
}

type stepCurveAlias struct {
	alias        stepAlias
	memberPoints []int
	color        core.RGBA
}

type stepEdgeCurveAlias struct {
	alias      stepAlias
	prevFinish int
	thisFinish int
	curveID    int
	color      core.RGBA
}

type stepOrientedEdgeAlias struct {
	alias       stepAlias
	edgeCurveID int
	flip        bool
}

// stepFileWriter writes STEP.
type stepFileWriter struct {
	sk *sketch.Sketch
	o  Options

	curves        []int
	advancedFaces []int
	f             *bytes.Buffer
	id            int

	pointAliases        []stepPointAlias
	edgeCurveAliases    []stepEdgeCurveAlias
	curveAliases        []stepCurveAlias
	orientedEdgeAliases []stepOrientedEdgeAlias
	// Indexes of the lists above (step_alias_index.go).
	pointByNumber        aliasIndex
	vertexByNumber       aliasIndex
	orientedEdgeByNumber aliasIndex
	pointCells           pointCells
	exportParts          bool
	currentColor         core.RGBA
	// turned is set while a cavity is written as the closed shell its
	// void refers to: every face turned to face out of the cavity, the
	// ORIENTED_CLOSED_SHELL of the void turning them back
	// (step_bodies.go).
	turned bool
	// freeCurves is set for a wireframe's curves, which no edge bounds:
	// written as B-splines, as a LINE or CIRCLE is unbounded.
	freeCurves bool
	// areaUnit and volumeUnit are the units the validation properties
	// are in, once written (step_validation.go).
	areaUnit, volumeUnit int
	// products are the PRODUCTs written, which the file's end puts in
	// the category of parts.
	products []int
	// joints are the current shell's loop joints, which tell which
	// pieces of an edge are written as one (step_edge_merge.go).
	joints *stepJoints
	// open are where faces were left out of the file, one point of
	// each, their outlines not closing: told to Warn once the file is
	// written.
	open []geom.Vector
}

func (w *stepFileWriter) printf(format string, args ...any) {
	w.f.WriteString(cfmt.Sprintf(format, args...))
}

// HasCartesianPointAnAlias reports whether this point was already
// defined with a different ID number, and records it. vertex is the id
// of the vertex linked to the point, or less than 1 for none.
func (w *stepFileWriter) HasCartesianPointAnAlias(number int, v geom.Vector, vertex int,
	vertexHasAlias *bool) bool {
	// Look for this point "v" in the alias list.
	if i := w.pointCells.first(w.pointAliases, v); i >= 0 {
		// This point was already defined. The new number is just an
		// alias.
		p := &w.pointAliases[i]
		p.alias.aliases = append(p.alias.aliases, number)
		w.pointByNumber.add(number, i)
		if vertex > 0 {
			if p.vertexAlias.reference <= 0 {
				p.vertexAlias.reference = vertex
			}
			p.vertexAlias.aliases = append(p.vertexAlias.aliases, vertex)
			w.vertexByNumber.add(vertex, i)

			// If the caller is interested let them know if the vertex
			// is new or has an existing alias.
			if vertexHasAlias != nil {
				*vertexHasAlias = len(p.vertexAlias.aliases) != 1
			}
		}
		return true
	}

	// No point was found, it means this is a new point.
	newPoint := stepPointAlias{v: v}
	newPoint.alias.reference = number
	newPoint.alias.aliases = []int{number}
	newPoint.vertexAlias.reference = vertex
	if vertex > 0 {
		newPoint.vertexAlias.aliases = []int{vertex}
	}

	// A new entry in the list.
	i := len(w.pointAliases)
	w.pointAliases = append(w.pointAliases, newPoint)
	w.pointCells.add(v, i)
	w.pointByNumber.add(number, i)
	if vertex > 0 {
		w.vertexByNumber.add(vertex, i)
	}
	return false
}

// InsertPoint is a cartesian point's index, its first alias if it has
// any.
func (w *stepFileWriter) InsertPoint(number int) int {
	if i, ok := w.pointByNumber.find(number); ok {
		return w.pointAliases[i].alias.reference
	}

	// ERROR: it should never reach this point...
	return -1
}

// InsertVertex is a vertex's index, its first alias if it has any.
func (w *stepFileWriter) InsertVertex(number int) int {
	if i, ok := w.vertexByNumber.find(number); ok {
		return w.pointAliases[i].vertexAlias.reference
	}

	// ERROR: it should never reach this point...
	return -1
}

// HasBSplineCurveAnAlias reports whether this curve was already defined
// with a different ID number, and records it.
func (w *stepFileWriter) HasBSplineCurveAnAlias(number int, points []int) bool {
	for i := range w.curveAliases {
		c := &w.curveAliases[i]
		if len(points) != len(c.memberPoints) {
			continue
		}
		if w.exportParts && !c.color.Equals(w.currentColor) {
			continue
		}
		matches := 0 // is this the same curve?
		// FIXME: this hack should work _most_ of the times
		for _, p := range points {
			for _, m := range c.memberPoints {
				if p == m {
					matches++
				}
			}
		}

		if matches == len(points) {
			// Add this alias.
			c.alias.aliases = append(c.alias.aliases, number)
			return true
		}
	}

	// No curve was found, it means this is a new curve.
	newCurve := stepCurveAlias{memberPoints: points, color: w.currentColor}
	newCurve.alias.reference = number
	newCurve.alias.aliases = []int{number}

	w.curveAliases = append(w.curveAliases, newCurve)
	return false
}

// InsertCurve is a curve's index.
func (w *stepFileWriter) InsertCurve(number int) int {
	for _, c := range w.curveAliases {
		for _, alias := range c.alias.aliases {
			if alias == number && (!w.exportParts || c.color.Equals(w.currentColor)) {
				return c.alias.reference
			}
		}
	}

	// ERROR: it should never reach this point...
	return -1
}

// HasEdgeCurveAnAlias reports whether this edge curve was already
// defined with a different ID number, in either direction, and records
// it.
func (w *stepFileWriter) HasEdgeCurveAnAlias(number, prevFinish, thisFinish, curveID int, flip *bool) bool {
	for i := range w.edgeCurveAliases {
		e := &w.edgeCurveAliases[i]
		if w.exportParts && !e.color.Equals(w.currentColor) {
			continue
		}
		// Check both directions.
		if ((prevFinish == e.prevFinish && thisFinish == e.thisFinish) ||
			(prevFinish == e.thisFinish && thisFinish == e.prevFinish)) &&
			curveID == e.curveID {
			e.alias.aliases = append(e.alias.aliases, number)
			if flip != nil {
				*flip = prevFinish == e.thisFinish && thisFinish == e.prevFinish
			}
			return true
		}
	}

	// New edge curve.
	newEdgeCurve := stepEdgeCurveAlias{
		prevFinish: prevFinish,
		thisFinish: thisFinish,
		curveID:    curveID,
		color:      w.currentColor,
	}
	newEdgeCurve.alias.reference = number
	newEdgeCurve.alias.aliases = []int{number}

	w.edgeCurveAliases = append(w.edgeCurveAliases, newEdgeCurve)
	return false
}

// InsertEdgeCurve is an edge curve's index.
func (w *stepFileWriter) InsertEdgeCurve(number int) int {
	for _, e := range w.edgeCurveAliases {
		for _, alias := range e.alias.aliases {
			if alias == number && (!w.exportParts || e.color.Equals(w.currentColor)) {
				return e.alias.reference
			}
		}
	}

	// ERROR: it should never reach this point...
	return -1
}

// HasOrientedEdgeAnAlias reports whether this oriented edge was already
// defined with a different ID number, and records it.
func (w *stepFileWriter) HasOrientedEdgeAnAlias(number, edgeCurveID int, flip bool) bool {
	for i := range w.orientedEdgeAliases {
		e := &w.orientedEdgeAliases[i]
		if edgeCurveID == e.edgeCurveID && flip == e.flip {
			e.alias.aliases = append(e.alias.aliases, number)
			w.orientedEdgeByNumber.add(number, i)
			return true
		}
	}

	// New oriented edge.
	newOrientedEdge := stepOrientedEdgeAlias{edgeCurveID: edgeCurveID, flip: flip}
	newOrientedEdge.alias.reference = number
	newOrientedEdge.alias.aliases = []int{number}

	w.orientedEdgeByNumber.add(number, len(w.orientedEdgeAliases))
	w.orientedEdgeAliases = append(w.orientedEdgeAliases, newOrientedEdge)
	return false
}

// InsertOrientedEdge is an oriented edge's index.
func (w *stepFileWriter) InsertOrientedEdge(number int) int {
	if i, ok := w.orientedEdgeByNumber.find(number); ok {
		return w.orientedEdgeAliases[i].alias.reference
	}

	// ERROR: it should never reach this point...
	return -1
}

// stepSchema is the schema a STEP file is written in: AP242, edition 4
// (ISO 10303-242:2025) by its object identifier. The name is the same
// in every edition; the identifier's fifth number tells them apart: 1
// the first, 2 or 3 the second, 4 the third, 7 the fourth, as NIST's
// STEP File Analyzer takes them (5 and 6 were the fourth's drafts, and
// it asks for 7).
const stepSchema = "AP242_MANAGED_MODEL_BASED_3D_ENGINEERING_MIM_LF { 1 0 10303 442 7 1 4 }"

// stepName is the name the file and its product go by.
func (w *stepFileWriter) stepName() string {
	if w.o.StepName == "" {
		return "telesapr"
	}
	return w.o.StepName
}

// stepTime is when the file says it was written, in the ISO 8601 form
// Part 21 asks for; the zero time is the Unix epoch, for the goldens.
func (w *stepFileWriter) stepTime() string {
	t := w.o.StepTime
	if t.IsZero() {
		t = time.Unix(0, 0).UTC()
	}
	return t.Format("2006-01-02T15:04:05-07:00")
}

// WriteHeader writes the header, and the units and tolerances, which
// are always the same.
func (w *stepFileWriter) WriteHeader() {
	w.printf(
		"ISO-10303-21;\n"+
			"HEADER;\n"+
			"\n"+
			"FILE_DESCRIPTION(('TeleSAPR model'), '2;1');\n"+
			"\n"+
			"FILE_NAME(\n"+
			"    %s,\n"+
			"    '%s',\n"+
			"    (''),\n"+
			"    (''),\n"+
			"    'TeleSAPR',\n"+
			"    'TeleSAPR',\n"+
			"    ''\n"+
			");\n"+
			"\n"+
			"FILE_SCHEMA (('%s'));\n"+
			"ENDSEC;\n"+
			"\n"+
			"DATA;\n"+
			"\n"+
			"/**********************************************************\n"+
			" * This defines the units and tolerances for the file. It\n"+
			" * is always the same, independent of the actual data.\n"+
			" **********************************************************/\n"+
			"#158=(\n"+
			"LENGTH_UNIT()\n"+
			"NAMED_UNIT(*)\n"+
			"SI_UNIT(.MILLI.,.METRE.)\n"+
			");\n"+
			"#161=(\n"+
			"NAMED_UNIT(*)\n"+
			"PLANE_ANGLE_UNIT()\n"+
			"SI_UNIT($,.RADIAN.)\n"+
			");\n"+
			"#166=(\n"+
			"NAMED_UNIT(*)\n"+
			"SI_UNIT($,.STERADIAN.)\n"+
			"SOLID_ANGLE_UNIT()\n"+
			");\n"+
			"#167=UNCERTAINTY_MEASURE_WITH_UNIT(LENGTH_MEASURE(%f),#158,\n"+
			"'DISTANCE_ACCURACY_VALUE',\n"+
			"'string');\n"+
			"#168=(\n"+
			"GEOMETRIC_REPRESENTATION_CONTEXT(3)\n"+
			"GLOBAL_UNCERTAINTY_ASSIGNED_CONTEXT((#167))\n"+
			"GLOBAL_UNIT_ASSIGNED_CONTEXT((#166,#161,#158))\n"+
			"REPRESENTATION_CONTEXT('ID1','3D')\n"+
			");\n"+
			"#169=SHAPE_REPRESENTATION('',(#170),#168);\n"+
			"#170=AXIS2_PLACEMENT_3D('',#173,#171,#172);\n"+
			"#171=DIRECTION('',(0.,0.,1.));\n"+
			"#172=DIRECTION('',(1.,0.,0.));\n"+
			"#173=CARTESIAN_POINT('',(0.,0.,0.));\n"+
			"\n",
		stepString(w.stepName()+".step"), w.stepTime(), stepSchema, stepPrecision)

	// Start the ID somewhere beyond the header IDs.
	w.id = 200
}

// WriteProductHeader writes the product definition: the model, a part
// named after the file, in AP242's application context, as the PDM
// Usage Guide has a part.
func (w *stepFileWriter) WriteProductHeader() {
	name := stepString(w.stepName())
	w.printf(
		"#175=SHAPE_DEFINITION_REPRESENTATION(#176,#169);\n"+
			"#176=PRODUCT_DEFINITION_SHAPE('','',#177);\n"+
			"#177=PRODUCT_DEFINITION('design','',#182,#178);\n"+
			"#178=PRODUCT_DEFINITION_CONTEXT('part definition',#181,'design');\n"+
			"#179=PRODUCT(%s,%s,'',(#180));\n"+
			"#180=PRODUCT_CONTEXT('',#181,'mechanical');\n"+
			"#181=APPLICATION_CONTEXT('managed model based 3d engineering');\n"+
			"#182=PRODUCT_DEFINITION_FORMATION('','',#179);\n"+
			"#183=APPLICATION_PROTOCOL_DEFINITION('international standard',"+
			"'ap242_managed_model_based_3d_engineering',2025,#181);\n"+
			"\n", name, name)
	w.products = append(w.products, 179)
}

// ExportCurve writes a curve and returns its id.
func (w *stepFileWriter) ExportCurve(sb *srf.SBezier) int {
	ret := w.id
	var curvePoints []int

	for i := 0; i <= sb.Degree; i++ {
		if !w.HasCartesianPointAnAlias(w.id+1+i, sb.Ctrl[i], -1, nil) {
			c := sb.Ctrl[i]
			w.printf(stepCartesianPointFormat, w.id+1+i, c.X, c.Y, c.Z)
		}
	}

	for i := 0; i <= sb.Degree; i++ {
		curvePoints = append(curvePoints, w.InsertPoint(w.id+1+i))
	}

	next := ret + 1 + (sb.Degree + 1)
	if !w.HasBSplineCurveAnAlias(ret, curvePoints) {
		if !w.freeCurves {
			if n, ok := w.writeLineOrCircle(ret, next, sb); ok {
				w.id = n
				return ret
			}
		}
		w.printf("#%d=(\n", ret)
		w.printf("BOUNDED_CURVE()\n")
		w.printf("B_SPLINE_CURVE(%d,(", sb.Degree)
		for i := 0; i <= sb.Degree; i++ {
			w.printf("#%d", w.InsertPoint(ret+i+1))
			if i != sb.Degree {
				w.printf(",")
			}
		}
		w.printf("),.UNSPECIFIED.,.F.,.F.)\n")
		w.printf("B_SPLINE_CURVE_WITH_KNOTS((%d,%d),", sb.Degree+1, sb.Degree+1)
		w.printf("(0.000,1.000),.UNSPECIFIED.)\n")
		w.printf("CURVE()\n")
		w.printf("GEOMETRIC_REPRESENTATION_ITEM()\n")
		w.printf("RATIONAL_B_SPLINE_CURVE((")
		for i := 0; i <= sb.Degree; i++ {
			w.printf("%.10f", sb.Weight[i])
			if i != sb.Degree {
				w.printf(",")
			}
		}
		w.printf("))\n")
		w.printf("REPRESENTATION_ITEM('')\n);\n")
		w.printf("\n")
	}

	w.id = next
	return ret
}

// vertexFor writes the point and vertex at a loop's joint, or finds
// the vertex it aliases, and returns the vertex's id.
func (w *stepFileWriter) vertexFor(p geom.Vector) int {
	var vertexHasAlias bool
	switch {
	case !w.HasCartesianPointAnAlias(w.id, p, w.id+1, &vertexHasAlias):
		w.printf(stepCartesianPointFormat, w.id, p.X, p.Y, p.Z)
		w.printf("#%d=VERTEX_POINT('',#%d);\n", w.id+1, w.InsertPoint(w.id))
		return w.id + 1
	case !vertexHasAlias:
		w.printf("#%d=VERTEX_POINT('',#%d);\n", w.id+1, w.InsertPoint(w.id))
		return w.id + 1
	default:
		return w.InsertVertex(w.id + 1)
	}
}

// ExportCurveLoop writes a trim loop as a face bound and returns its
// id.
func (w *stepFileWriter) ExportCurveLoop(loop *srf.SBezierLoop, inner bool) int {
	if len(loop.Curves) < 1 {
		panic("ui: expected at least one loop")
	}

	var listOfTrims []int

	// The runs of pieces that are one edge each (step_edge_merge.go).
	runs := w.joints.edgeRuns(loop)
	last := runs[len(runs)-1]

	// Generate "exactly closed" contours, with the same vertex id for
	// the finish of a previous edge and the start of the next one. So we
	// need the finish of the last edge in the loop before we start our
	// process.
	lastFinish := w.vertexFor(last[len(last)-1].Finish())
	prevFinish := lastFinish
	w.id += 2

	for i, run := range runs {
		curveID := w.exportRun(run)

		var thisFinish int
		if i+1 < len(runs) {
			thisFinish = w.vertexFor(run[len(run)-1].Finish())
			w.id += 2
		} else {
			thisFinish = lastFinish
		}

		var flipEdge bool
		if !w.HasEdgeCurveAnAlias(w.id, prevFinish, thisFinish, w.InsertCurve(curveID), &flipEdge) {
			w.printf("#%d=EDGE_CURVE('',#%d,#%d,#%d,%s);\n",
				w.id, prevFinish, thisFinish, w.InsertCurve(curveID), ".T.")
			if !w.HasOrientedEdgeAnAlias(w.id+1, w.id, flipEdge) {
				w.printf("#%d=ORIENTED_EDGE('',*,*,#%d,.T.);\n", w.id+1, w.id)
			} else {
				panic("ui: impossible")
			}
		} else if !w.HasOrientedEdgeAnAlias(w.id+1, w.id, flipEdge) {
			dir := byte('T')
			if flipEdge {
				dir = 'F'
			}
			w.printf("#%d=ORIENTED_EDGE('',*,*,#%d,.%c.);\n", w.id+1, w.InsertEdgeCurve(w.id), dir)
		}

		listOfTrims = append(listOfTrims, w.id+1)
		w.id += 2

		prevFinish = thisFinish
	}

	w.printf("#%d=EDGE_LOOP('',(", w.id)
	for i, oe := range listOfTrims {
		w.printf("#%d", w.InsertOrientedEdge(oe))
		if i+1 < len(listOfTrims) {
			w.printf(",")
		}
	}
	w.printf("));\n")

	// The kernel's loops run clockwise about the face's normal, and a
	// STEP face's counter-clockwise: the bound runs its loop backwards.
	fb := w.id + 1
	bound := "FACE_OUTER_BOUND"
	if inner {
		bound = "FACE_BOUND"
	}
	// A turned face runs its loops the other way round its normal.
	orient := ".F."
	if w.turned {
		orient = ".T."
	}
	w.printf("#%d=%s('',#%d,%s);\n", fb, bound, w.id, orient)

	w.id += 2

	return fb
}

// stepFaceJob is a surface to write and the faces on it, each its
// loops: a shell's faces are all worked out before any is written, so
// that the joints of their loops are known (step_edge_merge.go).
type stepFaceJob struct {
	// surface writes the surface and returns its id, and whether a
	// face's outward normal is the surface's own.
	surface func() (srfid int, sense bool)
	// faces are each face's loops; the first is its outer bound when
	// firstOuter.
	faces      [][]*srf.SBezierLoop
	firstOuter bool
	color      core.RGBA
}

// writeJob writes a job's surface and its faces.
func (w *stepFileWriter) writeJob(job *stepFaceJob) {
	// The colour of the surface tells apart surfaces from different
	// parts.
	w.currentColor = job.color
	srfid, sense := job.surface()
	for _, loops := range job.faces {
		w.writeFace(srfid, sense, loops, job.firstOuter, job.color)
	}
}

// surfaceJob is a trimmed surface's job: its advanced faces.
func (w *stepFileWriter) surfaceJob(ss *srf.SSurface, sbl *srf.SBezierList) stepFaceJob {
	// A plane face whose trims run past its patch is written on the
	// plane carried on over them: a reader bounds the face by it.
	if over, ok := ss.OverCurves(sbl.Curves); ok {
		ss = &over
	}
	surface := *ss
	ss = &surface
	job := stepFaceJob{color: ss.Color, firstOuter: true}

	// The surface: a plane, cylinder, cone, sphere or torus as itself,
	// any other as a rational Bezier patch.
	job.surface = func() (int, bool) {
		if a, ok := analyticOf(ss); ok {
			return w.writeAnalytic(a, seamOf(a, ss)), a.sameSense(ss)
		}
		ctrl := make([][]geom.Vector, ss.DegM+1)
		weight := make([][]float64, ss.DegM+1)
		for i := range ctrl {
			ctrl[i] = ss.Ctrl[i][:ss.DegN+1]
			weight[i] = ss.Weight[i][:ss.DegN+1]
		}
		return w.writeSurface(ss.DegM, ss.DegN, nil, nil, ctrl, weight, false), true
	}

	// Now we do the trim curves. We must group each outer loop
	// separately along with its inner faces, so do that now.
	var sblss srf.SBezierLoopSetSet
	var spxyz srf.SPolygon
	var allClosed bool
	var notClosedAt srf.SEdge
	// We specify a surface, so it doesn't check for coplanarity; and we
	// don't want it to give us any open contours. The polygon and chord
	// tolerance are required, because they are used to calculate the
	// contour directions and determine inner vs. outer contours.
	sblss.FindOuterFacesFrom(sbl, &spxyz, ss, w.o.Tol,
		&allClosed, &notClosedAt, nil, nil, nil)
	if !allClosed || len(sblss.Sets) == 0 {
		// Trims that don't close are no bound to write: what of the
		// face they bound is left out, and the solid read back is open
		// there, so the user is told.
		at := notClosedAt.A
		if allClosed && len(sbl.Curves) > 0 {
			at = sbl.Curves[0].Start()
		}
		w.open = append(w.open, at)
	}

	// So in our list of SBezierLoopSet, each set contains at least one
	// loop (the outer boundary), plus any inner loops associated with
	// that outer loop.
	for si := range sblss.Sets {
		job.faces = append(job.faces, loopsOf(&sblss.Sets[si]))
	}
	return job
}

// stepKnot writes a knot: for the ends of a Bezier patch, and to ten
// places for others.
func stepKnot(k float64) string {
	if k == float64(int(k)) {
		return cfmt.Sprintf("%.3f", k)
	}
	return cfmt.Sprintf("%.10f", k)
}

// stepKnots are a knot vector's distinct knots and their
// multiplicities, as B_SPLINE_*_WITH_KNOTS takes them; nil knots are
// a Bezier's of degree deg.
func stepKnots(deg int, knots []float64) (mults []int, distinct []float64) {
	if knots == nil {
		return []int{deg + 1, deg + 1}, []float64{0, 1}
	}
	for i, k := range knots {
		if i > 0 && k == knots[i-1] {
			mults[len(mults)-1]++
			continue
		}
		mults = append(mults, 1)
		distinct = append(distinct, k)
	}
	return mults, distinct
}

func stepList[T any](xs []T, f func(T) string) string {
	var b bytes.Buffer
	for i, x := range xs {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(f(x))
	}
	return b.String()
}

// writeSurface writes a rational B-spline surface, its control points
// ctrl[i][j], i along u, and returns its id. Nil knots make it one
// Bezier patch, as every surface was once written.
func (w *stepFileWriter) writeSurface(du, dv int, knotsU, knotsV []float64, ctrl [][]geom.Vector, weight [][]float64, closedU bool) int {
	srfid := w.id
	nv := len(ctrl[0])
	for i := range ctrl {
		for j := range ctrl[i] {
			if !w.HasCartesianPointAnAlias(srfid+1+j+i*nv, ctrl[i][j], -1, nil) {
				c := ctrl[i][j]
				w.printf(stepCartesianPointFormat, srfid+1+j+i*nv, c.X, c.Y, c.Z)
			}
		}
	}

	w.printf("#%d=(\n", srfid)
	w.printf("BOUNDED_SURFACE()\n")
	w.printf("B_SPLINE_SURFACE(%d,%d,(", du, dv)
	for i := range ctrl {
		w.printf("(")
		for j := range ctrl[i] {
			w.printf("#%d", w.InsertPoint(srfid+1+j+i*nv))
			if j != nv-1 {
				w.printf(",")
			}
		}
		w.printf(")")
		if i != len(ctrl)-1 {
			w.printf(",")
		}
	}
	closed := ".F."
	if closedU {
		closed = ".T."
	}
	w.printf("),.UNSPECIFIED.,%s,.F.,.F.)\n", closed)
	mu, ku := stepKnots(du, knotsU)
	mv, kv := stepKnots(dv, knotsV)
	itoa := func(n int) string { return cfmt.Sprintf("%d", n) }
	w.printf("B_SPLINE_SURFACE_WITH_KNOTS((%s),(%s),", stepList(mu, itoa), stepList(mv, itoa))
	w.printf("(%s),(%s),.UNSPECIFIED.)\n", stepList(ku, stepKnot), stepList(kv, stepKnot))
	w.printf("GEOMETRIC_REPRESENTATION_ITEM()\n")
	w.printf("RATIONAL_B_SPLINE_SURFACE((")
	for i := range weight {
		w.printf("(")
		for j := range weight[i] {
			w.printf("%.10f", weight[i][j])
			if j != nv-1 {
				w.printf(",")
			}
		}
		w.printf(")")
		if i != len(weight)-1 {
			w.printf(",")
		}
	}
	w.printf("))\n")
	w.printf("REPRESENTATION_ITEM('')\n")
	w.printf("SURFACE()\n")
	w.printf(");\n")

	w.printf("\n")

	w.id = srfid + 1 + len(ctrl)*nv
	return srfid
}

// writeFace writes an advanced face on surface srfid, bounded by
// loops, the first its outer bound when firstOuter, and its colour; sense
// is whether the face's outward normal is the surface's own.
func (w *stepFileWriter) writeFace(srfid int, sense bool, loops []*srf.SBezierLoop, firstOuter bool, color core.RGBA) {
	var listOfLoops []int
	for i, loop := range loops {
		listOfLoops = append(listOfLoops, w.ExportCurveLoop(loop, i > 0 || !firstOuter))
	}

	// And now create the face that corresponds to this outer loop
	// and all of its holes.
	advFaceID := w.id
	w.printf("#%d=ADVANCED_FACE('',(", advFaceID)
	for i, fb := range listOfLoops {
		w.printf("#%d", fb)
		if i+1 < len(listOfLoops) {
			w.printf(",")
		}
	}

	same := ".T."
	if sense == w.turned {
		same = ".F."
	}
	w.printf("),#%d,%s);\n", srfid, same)
	w.advancedFaces = append(w.advancedFaces, advFaceID)

	// Export the surface color and transparency
	// https://www.cax-if.org/documents/rec_prac_styling_org_v16.pdf sections 4.4.2 4.2.4 etc.
	// https://tracker.dev.opencascade.org/view.php?id=31550
	w.id++
	w.printf("#%d=COLOUR_RGB('',%.2f,%.2f,%.2f);\n", w.id,
		color.RedF(), color.GreenF(), color.BlueF())

	// This works in Horison EDA but is more verbose.
	w.id++
	w.printf("#%d=FILL_AREA_STYLE_COLOUR('',#%d);\n", w.id, w.id-1)
	w.id++
	w.printf("#%d=FILL_AREA_STYLE('',(#%d));\n", w.id, w.id-1)
	w.id++
	w.printf("#%d=SURFACE_STYLE_FILL_AREA(#%d);\n", w.id, w.id-1)
	w.id++
	w.printf("#%d=SURFACE_STYLE_TRANSPARENT(%.2f);\n", w.id, 1.0-float64(color.AlphaF()))
	w.id++
	w.printf("#%d=SURFACE_STYLE_RENDERING_WITH_PROPERTIES(.NORMAL_SHADING.,#%d,(#%d));\n",
		w.id, w.id-5, w.id-1)
	w.id++
	w.printf("#%d=SURFACE_SIDE_STYLE('',(#%d, #%d));\n", w.id, w.id-3, w.id-1)

	w.id++
	w.printf("#%d=SURFACE_STYLE_USAGE(.BOTH.,#%d);\n", w.id, w.id-1)
	w.id++
	w.printf("#%d=PRESENTATION_STYLE_ASSIGNMENT((#%d));\n", w.id, w.id-1)
	w.id++
	w.printf("#%d=STYLED_ITEM('',(#%d),#%d);\n", w.id, w.id-1, advFaceID)
	w.printf("\n")

	w.id++
}

// stepSheet is a face of the solid that STEP export writes apart from
// the others on its patches: one of several patches that make a grid,
// as one surface, or one that only shares a patch with such a face, a
// patch at a time.
type stepSheet struct {
	// grid is nil for a face written a patch at a time.
	grid    *topo.Grid
	patches []core.HSSurface
	// trims are the trims that bound the face or run along its seams,
	// by surface and index. Another face may lie on the same patch, as
	// the two caps of a ball that comes out of both sides of a plate:
	// its trims are not among them.
	trims map[core.HSSurface]map[int]bool
	// seamTrims are those along the seams between the patches, which
	// bound no face.
	seamTrims map[core.HSSurface]map[int]bool
}

// patch is the part of patch h that is the sheet's: the surface with the
// sheet's own trims.
func (sh *stepSheet) patch(shell *srf.SShell, h core.HSSurface) *srf.SSurface {
	p := *shell.FindSurface(h)
	var own []srf.STrimBy
	for ti := range p.Trim {
		if sh.trims[h][ti] {
			own = append(own, p.Trim[ti])
		}
	}
	p.Trim = own
	return &p
}

// stepSheets are the faces to write apart, by the handles of their
// patches: those of several patches that make a grid, and every other
// face on one of their patches. None where a trim is of two faces, which
// then can't be told apart by their trims.
func stepSheets(shell *srf.SShell) map[core.HSSurface][]*stepSheet {
	tp, err := topo.Build(shell)
	if err != nil {
		return nil
	}
	sheets := make([]*stepSheet, len(tp.Sheets))
	on := map[core.HSSurface][]int{}
	for s := range tp.Sheets {
		sh := &stepSheet{trims: map[core.HSSurface]map[int]bool{}, seamTrims: map[core.HSSurface]map[int]bool{}}
		for _, f := range tp.Sheets[s].Faces {
			if h := tp.Faces[f].Surface; !slices.Contains(sh.patches, h) {
				sh.patches = append(sh.patches, h)
				on[h] = append(on[h], s)
			}
		}
		sheets[s] = sh
	}
	// The faces written as one surface, and from them, patch by patch,
	// the ones beside them.
	var todo []int
	taken := make([]bool, len(sheets))
	for s, sh := range sheets {
		if len(tp.Sheets[s].Faces) < 2 {
			continue
		}
		if grid, err := tp.SheetSpline(s); err == nil {
			sh.grid = grid
			taken[s] = true
			todo = append(todo, s)
		}
	}
	for len(todo) > 0 {
		s := todo[0]
		todo = todo[1:]
		for _, h := range sheets[s].patches {
			for _, o := range on[h] {
				if !taken[o] {
					taken[o] = true
					todo = append(todo, o)
				}
			}
		}
	}
	// A trim is a seam's when every piece of it is.
	type trim struct {
		h core.HSSurface
		t int
	}
	owner, bounds := map[trim]int{}, map[trim]bool{}
	for ce := range tp.CoEdges {
		c := &tp.CoEdges[ce]
		if c.Loop < 0 {
			continue
		}
		s := tp.Faces[tp.Loops[c.Loop].Face].Sheet
		if !taken[s] {
			continue
		}
		k := trim{c.Surface, c.Trim}
		if o, ok := owner[k]; ok && o != s {
			return nil
		}
		owner[k] = s
		bounds[k] = bounds[k] || !tp.Edges[c.Edge].Seam
	}
	for k, s := range owner {
		sh := sheets[s]
		if sh.trims[k.h] == nil {
			sh.trims[k.h], sh.seamTrims[k.h] = map[int]bool{}, map[int]bool{}
		}
		sh.trims[k.h][k.t] = true
		if !bounds[k] {
			sh.seamTrims[k.h][k.t] = true
		}
	}
	out := map[core.HSSurface][]*stepSheet{}
	for s, sh := range sheets {
		if !taken[s] {
			continue
		}
		for _, h := range sh.patches {
			out[h] = append(out[h], sh)
			if len(on[h]) > 1 {
				continue
			}
			// A patch of one face alone gives it all its trims, the
			// slivers too, which the topology has no edge for.
			if sh.trims[h] == nil {
				sh.trims[h] = map[int]bool{}
			}
			for ti := range shell.FindSurface(h).Trim {
				sh.trims[h][ti] = true
			}
		}
	}
	return out
}

// sheetJobs are the jobs of a face of several patches: one advanced
// face on one B-spline surface, bounded by the trims of all its patches
// but those along its seams, joined into loops, each trim running as
// the face's patches run it. When they don't join, the patches are
// written one by one after all, as is a face with no grid.
func (w *stepFileWriter) sheetJobs(shell *srf.SShell, sh *stepSheet, scale float64) []stepFaceJob {
	if sh.grid == nil {
		return w.patchJobs(shell, sh, scale)
	}
	var pieces []srf.SBezier
	var cols []int
	column := map[core.HSSurface]int{}
	for _, c := range sh.grid.Cells {
		column[c.H] = c.I
	}
	var color core.RGBA
	for k, h := range sh.patches {
		p := shell.FindSurface(h)
		if k == 0 {
			color = p.Color
		}
		for ti := range p.Trim {
			if !sh.trims[h][ti] || sh.seamTrims[h][ti] {
				continue
			}
			one := *p
			one.Trim = p.Trim[ti : ti+1]
			var sbl srf.SBezierList
			one.MakeSectionEdgesInto(shell, nil, &sbl)
			stb := &p.Trim[ti]
			// The trim's pieces as it runs, from StartP to FinishP.
			if len(sbl.Curves) > 0 && !sbl.Curves[0].Start().EqualsTol(stb.StartP, 10*geom.LengthEps) {
				for i, j := 0, len(sbl.Curves)-1; i < j; i, j = i+1, j-1 {
					sbl.Curves[i], sbl.Curves[j] = sbl.Curves[j], sbl.Curves[i]
				}
				for i := range sbl.Curves {
					sbl.Curves[i].Reverse()
				}
			}
			pieces = append(pieces, sbl.Curves...)
			for range sbl.Curves {
				cols = append(cols, column[h])
			}
		}
	}
	// The patches lie on one surface: a plane, cylinder, cone, sphere or
	// torus is written as itself, its parameter starting where the
	// sheet's does.
	patches := make([]*srf.SSurface, len(sh.patches))
	for i, h := range sh.patches {
		patches[i] = shell.FindSurface(h)
	}
	first := patches[0]
	a, isAnalytic := analyticOf(first)
	isAnalytic = isAnalytic && a.holdsAll(patches)
	// Where the surface's seam is to run, when not where the sheet's
	// does (poleSeams).
	var seamAt geom.Vector
	loops, ok := chainLoops(pieces, cols)
	if ok && sh.grid.ClosedU {
		chained := loops
		loops, ok = sh.seamLoops(chained)
		if isAnalytic && a.kind == analyticSphere {
			loops, seamAt, ok = sh.poleSeams(shell, a, chained, loops, ok)
		}
	}
	if !ok {
		return w.patchJobs(shell, sh, scale)
	}
	bs := sh.grid.Surface
	// The loops run as the kernel's trims do, clockwise about the face;
	// the bound runs them backwards (ExportCurveLoop), as a patch's.
	// Turned round here as well before 2026-11-27, a sheet's face had
	// its bounds clockwise, each edge it shares run the same way by both
	// faces: readers set it right from the bounds' layout, but ours
	// can't through a sphere's pole, and such faces were kept B-splines.
	var ls []*srf.SBezierLoop
	for _, l := range loops {
		var r srf.SBezierLoop
		for _, c := range l.curves {
			c.ScaleSelfBy(scale)
			r.Curves = append(r.Curves, c)
		}
		ls = append(ls, &r)
	}
	job := stepFaceJob{color: color, faces: [][]*srf.SBezierLoop{ls}, firstOuter: len(ls) == 1}
	if isAnalytic {
		seam := seamOf(a, first)
		if seamAt != (geom.Vector{}) {
			seam = seamAt
		}
		seam, sense := seam.ScaledBy(scale), a.sameSense(first)
		job.surface = func() (int, bool) {
			return w.writeAnalytic(a.scaled(scale), seam), sense
		}
		return []stepFaceJob{job}
	}
	ctrl := make([][]geom.Vector, len(bs.Ctrl))
	for i := range ctrl {
		ctrl[i] = make([]geom.Vector, len(bs.Ctrl[i]))
		for j := range ctrl[i] {
			ctrl[i][j] = bs.Ctrl[i][j].ScaledBy(scale)
		}
	}
	job.surface = func() (int, bool) {
		return w.writeSurface(bs.DegU, bs.DegV, bs.KnotsU, bs.KnotsV, ctrl, bs.Weight, sh.grid.ClosedU), true
	}
	return []stepFaceJob{job}
}

// patchJobs are the jobs of a sheet written a patch at a time. The
// patches are scaled in copies: another sheet may lie on them too.
func (w *stepFileWriter) patchJobs(shell *srf.SShell, sh *stepSheet, scale float64) []stepFaceJob {
	var jobs []stepFaceJob
	for _, h := range sh.patches {
		p := sh.patch(shell, h)
		var sbl srf.SBezierList
		p.MakeSectionEdgesInto(shell, nil, &sbl)
		p.ScaleSelfBy(scale)
		sbl.ScaleSelfBy(scale)
		jobs = append(jobs, w.surfaceJob(p, &sbl))
	}
	return jobs
}

// stepLoop is a loop of a face's trims, as SolveSpace runs them, and
// the column of the grid each comes from.
type stepLoop struct {
	curves []srf.SBezier
	cols   []int
}

// chainLoops joins curves end to end into closed loops, or fails.
func chainLoops(cs []srf.SBezier, cols []int) ([]stepLoop, bool) {
	const tol = 10 * geom.LengthEps
	used := make([]bool, len(cs))
	var loops []stepLoop
	for first := range cs {
		if used[first] {
			continue
		}
		used[first] = true
		loop := stepLoop{curves: []srf.SBezier{cs[first]}, cols: []int{cols[first]}}
		for !loop.curves[len(loop.curves)-1].Finish().EqualsTol(loop.curves[0].Start(), tol) {
			end := loop.curves[len(loop.curves)-1].Finish()
			next := -1
			for k := range cs {
				if !used[k] && cs[k].Start().EqualsTol(end, tol) {
					next = k
					break
				}
			}
			if next < 0 {
				return nil, false
			}
			used[next] = true
			loop.curves = append(loop.curves, cs[next])
			loop.cols = append(loop.cols, cols[next])
		}
		loops = append(loops, loop)
	}
	return loops, len(loops) > 0
}

// seamLoops joins the two loops of a ring's face that go round it,
// as a cylinder's two circles do, into one, along the seam where the
// surface's parameter u starts and ends, which the loop runs up and
// back down: STEP readers cut a closed surface there, and mesh a face
// with no seam badly. A loop goes round when it passes from the last
// column of patches to the first, and meets the seam where it does.
// Loops that don't go round, as a hole's, stay as they are.
func (sh *stepSheet) seamLoops(loops []stepLoop) ([]stepLoop, bool) {
	type crossing struct {
		l, k int // the loop, and its curve that starts on the seam
	}
	var round []crossing
	var others []stepLoop
	for li, l := range loops {
		at, ok := sh.crossings(l)
		if !ok {
			return nil, false
		}
		switch len(at) {
		case 0:
			others = append(others, l)
		case 1:
			round = append(round, crossing{li, at[0]})
		default:
			return nil, false
		}
	}
	if len(round) == 0 {
		return loops, true
	}
	if len(round) != 2 {
		return nil, false
	}
	seam, ok := sh.seam()
	if !ok {
		return nil, false
	}
	pa := loops[round[0].l].curves[round[0].k].Start()
	pb := loops[round[1].l].curves[round[1].k].Start()
	ta, okA := seamAlong(seam, pa)
	tb, okB := seamAlong(seam, pb)
	if !okA || !okB || ta == tb {
		return nil, false
	}
	if ta > tb {
		round[0], round[1], pa, pb, ta, tb = round[1], round[0], pb, pa, tb, ta
	}
	up := seamRun(seam, ta, tb, pa, pb)
	if len(up) == 0 {
		return nil, false
	}
	down := reversedRun(up)
	rot := func(c crossing) []srf.SBezier {
		l := loops[c.l].curves
		return append(append([]srf.SBezier(nil), l[c.k:]...), l[:c.k]...)
	}
	// Round the lower loop from where it meets the seam, up the seam,
	// round the upper loop, and down again: each round loop keeps its
	// own direction, and the seam is run once each way.
	var joined stepLoop
	joined.curves = append(joined.curves, rot(round[0])...)
	joined.curves = append(joined.curves, up...)
	joined.curves = append(joined.curves, rot(round[1])...)
	joined.curves = append(joined.curves, down...)
	return append([]stepLoop{joined}, others...), true
}

// WriteFooter ends the file.
func (w *stepFileWriter) WriteFooter() {
	w.printf("\n" +
		"ENDSEC;\n" +
		"\n" +
		"END-ISO-10303-21;\n")
}

// WriteStep writes the group's shell to out as STEP: an assembly's
// parts placed, or one solid. A group with no surfaces is an error.
func WriteStep(out io.Writer, sk *sketch.Sketch, g *sketch.Group, o Options) error {
	shell := &g.RunningShell
	if len(shell.Surface) == 0 {
		extra := ""
		if len(g.RunningMesh.Triangles) > 0 {
			extra = ".\n\nThe model does contain triangles from a mesh, but " +
				"a triangle mesh cannot be exported as a STEP file. Try " +
				"File -> Export Mesh... instead"
		}
		return fmt.Errorf("the model does not contain any surfaces to export%s", extra)
	}

	var buf bytes.Buffer
	w := &stepFileWriter{sk: sk, o: o, f: &buf, exportParts: true}
	w.WriteHeader()
	w.WriteProductHeader()
	if parts := sk.AssemblyParts(g.H); len(parts) >= 2 {
		// An assembly: a product a part, placed.
		w.WriteAssembly(parts, 1.0/o.Scale)
	} else {
		v := validationOf(shell, 1.0/o.Scale)
		breps := w.writeBodies(shell, 1.0/o.Scale, stepString(w.stepName()))
		w.printf("#%d=ADVANCED_BREP_SHAPE_REPRESENTATION('',(%s,#170),#168);\n", w.id, stepRefs(breps...))
		w.printf("#%d=SHAPE_REPRESENTATION_RELATIONSHIP($,$,#169,#%d);\n", w.id+1, w.id)
		w.id += 2
		w.writeValidation(176, w.stepName(), v)
	}
	w.writeCategory()
	w.WriteFooter()
	w.warnOpen()
	_, err := out.Write(buf.Bytes())
	return err
}

// writeCategory puts every product written in the category of parts.
func (w *stepFileWriter) writeCategory() {
	w.printf("#%d=PRODUCT_RELATED_PRODUCT_CATEGORY('part',$,(%s));\n", w.id, stepRefs(w.products...))
	w.id++
}

// warnOpen tells Warn of the faces left out of the file, where the
// first of them is: a reader takes the solid for an open shell.
func (w *stepFileWriter) warnOpen() {
	if len(w.open) == 0 || w.o.Warn == nil {
		return
	}
	p := w.open[0]
	faces := "A face was"
	if n := len(w.open); n > 1 {
		faces = fmt.Sprintf("%d faces were", n)
	}
	w.o.Warn(fmt.Sprintf("%s left out of the STEP file: the outline doesn't close "+
		"(near %.4f, %.4f, %.4f). The file's solid is open there.", faces, p.X, p.Y, p.Z))
}

// exportShellFaces writes the faces of shell, scaled by scale, adding
// them to w.advancedFaces: every face's loops first, then the faces,
// with the pieces of an edge that no third face meets joined.
func (w *stepFileWriter) exportShellFaces(shell *srf.SShell, scale float64) {
	jobs := w.shellJobs(shell, scale)
	w.joints = &stepJoints{}
	for i := range jobs {
		for _, loops := range jobs[i].faces {
			for _, l := range loops {
				w.joints.addLoop(l)
			}
		}
	}
	for i := range jobs {
		w.writeJob(&jobs[i])
	}
	w.joints = nil
}

// shellJobs are the jobs of shell's faces, scaled by scale, in the
// order they are written.
func (w *stepFileWriter) shellJobs(shell *srf.SShell, scale float64) []stepFaceJob {
	var jobs []stepFaceJob
	var sheets map[core.HSSurface][]*stepSheet
	written := map[*stepSheet]bool{}
	if w.o.StepOneSurfacePerFace {
		sheets = stepSheets(shell)
	}
	for i := range shell.Surface {
		// The export scale below scales the shell itself, as the
		// goldens record.
		srfc := &shell.Surface[i]
		if len(srfc.Trim) == 0 {
			continue
		}
		if on := sheets[srfc.H]; len(on) > 0 {
			// Each face on the patch, written where its first patch
			// comes.
			for _, sh := range on {
				if !written[sh] {
					written[sh] = true
					jobs = append(jobs, w.sheetJobs(shell, sh, scale)...)
				}
			}
			continue
		}

		// Get all of the loops of Beziers that trim our surface (with
		// each Bezier split so that we use the section as t goes from 0
		// to 1), and the piecewise linearization of those loops in xyz
		// space.
		var sbl srf.SBezierList
		srfc.MakeSectionEdgesInto(shell, nil, &sbl)

		// Apply the export scale factor.
		srfc.ScaleSelfBy(scale)
		sbl.ScaleSelfBy(scale)

		jobs = append(jobs, w.surfaceJob(srfc, &sbl))
	}
	return jobs
}

// WriteWireframe writes the curves as a wireframe.
func (w *stepFileWriter) WriteWireframe() {
	w.printf("#%d=GEOMETRIC_CURVE_SET('curves',(", w.id)
	for i, c := range w.curves {
		w.printf("#%d", c)
		if i+1 < len(w.curves) {
			w.printf(",")
		}
	}
	w.printf("));\n")
	w.printf("#%d=GEOMETRICALLY_BOUNDED_WIREFRAME_SHAPE_REPRESENTATION"+
		"('',(#%d,#170),#168);\n", w.id+1, w.id)
	w.printf("#%d=SHAPE_REPRESENTATION_RELATIONSHIP($,$,#169,#%d);\n", w.id+2, w.id+1)

	w.id += 3
	w.curves = nil
}
