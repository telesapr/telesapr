package export

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/internal/cfmt"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// writeExportCurves writes the projected edges and curves, assembled
// into loops where they close, and the mesh, to out.
func WriteCurves(sel *srf.SEdgeList, sbl *srf.SBezierList, sms *srf.SMesh, tol srf.Tolerance, out Writer) error {
	// We kept the line segments and Beziers separate until now; but put
	// them all together, and also project everything into the xy plane,
	// since not all export targets ignore the z component of the points.
	if sbl == nil {
		panic("ui: adding line segments to beziers assumes bezier list is non-nil")
	}
	for _, e := range sel.Edges {
		sb := srf.SBezierFrom2(e.A, e.B)
		sb.AuxA = e.AuxA
		sbl.Curves = append(sbl.Curves, sb)
	}
	for i := range sbl.Curves {
		b := &sbl.Curves[i]
		for k := 0; k <= b.Degree; k++ {
			b.Ctrl[k].Z = 0
		}
	}

	// If possible, then we will assemble these output curves into loops.
	// They will then get exported as closed paths.
	var sblss srf.SBezierLoopSetSet
	var leftovers []srf.SBezierLoop
	plane := srf.FromPlane(geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1})
	var spxyz srf.SPolygon
	var allClosed bool
	var notClosedAt srf.SEdge
	for i := range sbl.Curves {
		sbl.Curves[i].Tag = 0
	}
	sblss.FindOuterFacesFrom(sbl, &spxyz, &plane, tol,
		&allClosed, &notClosedAt, nil, nil, &leftovers)
	if len(leftovers) > 0 {
		sblss.Sets = append(sblss.Sets, srf.SBezierLoopSet{Outer: leftovers[0], Holes: leftovers[1:]})
	}

	// Now write the lines and triangles to the output file
	return out.vw().OutputLinesAndMesh(&sblss, sms)
}

// Writer is a 2d vector file format.
type Writer interface {
	vw() *vectorWriter
	StartPath(strokeRgb core.RGBA, lineWidth float64, filled bool, fillRgb core.RGBA, hs core.HStyle)
	FinishPath(strokeRgb core.RGBA, lineWidth float64, filled bool, fillRgb core.RGBA,
		hs core.HStyle, closed bool)
	// NextLoop closes the loop being written and begins another of the
	// same path, whose fill leaves out what lies within two of them.
	NextLoop()
	Bezier(sb *srf.SBezier)
	Triangle(tr *srf.STriangle)
	OutputConstraints(constraints []core.Constraint) bool
	Background(color core.RGBA)
	StartFile()
	FinishAndCloseFile() error
	HasCanvasSize() bool
	CanOutputMesh() bool
	// HasLayers is whether the paths of a style are written as a layer.
	HasLayers() bool
	// SetModelviewProjection sets the projection the curves are
	// written in; OutputLinesAndMesh writes the loops and the mesh and
	// finishes the file.
	SetModelviewProjection(u, v, n, origin geom.Vector, cameraTan, scale float64)
	OutputLinesAndMesh(sblss *srf.SBezierLoopSetSet, sm *srf.SMesh) error
}

// vectorWriter is what the formats share. The file is written when it's
// finished.
type vectorWriter struct {
	sk   *sketch.Sketch
	o    Options
	self Writer

	u, v, n, origin  geom.Vector
	cameraTan, scale float64

	f        *os.File
	out      bytes.Buffer
	filename string

	ptMin, ptMax geom.Vector

	// evenOdd is set while a path of several loops is written, filled
	// between them.
	evenOdd bool
}

// NextLoop does nothing in a format that fills nothing.
func (w *vectorWriter) NextLoop() {}

// HasLayers is false but for the formats that say otherwise.
func (w *vectorWriter) HasLayers() bool { return false }

func (w *vectorWriter) vw() *vectorWriter { return w }

// OutputConstraints reports whether the format writes constraints
// itself; most don't.
func (w *vectorWriter) OutputConstraints([]core.Constraint) bool { return false }

func (w *vectorWriter) printf(format string, args ...any) {
	w.out.WriteString(cfmt.Sprintf(format, args...))
}

// closeFile writes the file.
func (w *vectorWriter) closeFile() error {
	if w.f == nil {
		return nil
	}
	_, err := w.f.Write(w.out.Bytes())
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	w.f = nil
	w.out.Reset()
	if err != nil {
		return fmt.Errorf("couldn't write to '%s'", w.filename)
	}
	return nil
}

// MmToPts converts mm to points, 72 to the inch.
func MmToPts(mm float64) float64 {
	// 72 points in an inch
	return (mm / 25.4) * 72
}

// NewWriter is the writer for a file's format, told by its extension,
// with the file opened.
func NewWriter(filename string, sk *sketch.Sketch, o Options) (Writer, error) {
	var ret Writer
	needOpen := true
	switch {
	case hasExtension(filename, "dxf"):
		ret = &dxfFileWriter{}
		needOpen = false
	case hasExtension(filename, "ps"), hasExtension(filename, "eps"):
		ret = &epsFileWriter{}
	case hasExtension(filename, "pdf"):
		ret = &pdfFileWriter{}
	case hasExtension(filename, "svg"):
		ret = &svgFileWriter{}
	case hasExtension(filename, "plt"), hasExtension(filename, "hpgl"):
		ret = &hpglFileWriter{}
	case hasExtension(filename, "step"), hasExtension(filename, "stp"):
		ret = &step2dFileWriter{}
		if o.StepName == "" {
			o.StepName = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		}
	case hasExtension(filename, "txt"), hasExtension(filename, "ngc"):
		ret = &gcodeFileWriter{}
	default:
		return nil, fmt.Errorf("can't identify output file type from file extension of "+
			"filename '%s'; try "+
			".step, .stp, .dxf, .svg, .plt, .hpgl, .pdf, .txt, .ngc, "+
			".eps, or .ps", filename)
	}
	w := ret.vw()
	w.sk, w.o = sk, o
	w.self = ret
	w.filename = filename
	if !needOpen {
		return ret, nil
	}

	f, err := os.Create(filename)
	if err != nil {
		return nil, fmt.Errorf("couldn't write to '%s'", filename)
	}
	w.f = f
	return ret, nil
}

// SetModelviewProjection sets the projection Transform applies.
func (w *vectorWriter) SetModelviewProjection(u, v, n, origin geom.Vector, cameraTan, scale float64) {
	w.u = u
	w.v = v
	w.n = n
	w.origin = origin
	w.cameraTan = cameraTan
	w.scale = scale
}

// Transform projects a point as the view was exported.
func (w *vectorWriter) Transform(pos geom.Vector) geom.Vector {
	return pos.InPerspective(w.u, w.v, w.n, w.origin, w.cameraTan).ScaledBy(1.0 / w.scale)
}

// loopsOf is a loop set's loops: the outer, then the holes.
func loopsOf(sbls *srf.SBezierLoopSet) []*srf.SBezierLoop {
	loops := []*srf.SBezierLoop{&sbls.Outer}
	for i := range sbls.Holes {
		loops = append(loops, &sbls.Holes[i])
	}
	return loops
}

// OutputLinesAndMesh works out the canvas and writes the file.
func (w *vectorWriter) OutputLinesAndMesh(sblss *srf.SBezierLoopSetSet, sm *srf.SMesh) error {

	// First calculate the bounding box.
	w.ptMin = geom.Vector{X: geom.VeryPositive, Y: geom.VeryPositive, Z: geom.VeryPositive}
	w.ptMax = geom.Vector{X: -geom.VeryPositive, Y: -geom.VeryPositive, Z: -geom.VeryPositive}
	if sm != nil {
		for _, tr := range sm.Triangles {
			tr.A.MakeMaxMin(&w.ptMax, &w.ptMin)
			tr.B.MakeMaxMin(&w.ptMax, &w.ptMin)
			tr.C.MakeMaxMin(&w.ptMax, &w.ptMin)
		}
	}
	if sblss != nil {
		for si := range sblss.Sets {
			for _, sbl := range loopsOf(&sblss.Sets[si]) {
				for _, b := range sbl.Curves {
					for i := 0; i <= b.Degree; i++ {
						b.Ctrl[i].MakeMaxMin(&w.ptMax, &w.ptMin)
					}
				}
			}
		}
	}

	// And now we compute the canvas size.
	s := 1.0 / w.o.Scale
	if w.o.CanvasSizeAuto {
		// It's based on the calculated bounding box; we grow it along
		// each boundary by the specified amount.
		w.ptMin.X -= s * w.o.Margin.Left
		w.ptMax.X += s * w.o.Margin.Right
		w.ptMin.Y -= s * w.o.Margin.Bottom
		w.ptMax.Y += s * w.o.Margin.Top
	} else {
		w.ptMin.X = s * w.o.Canvas.Dx
		w.ptMin.Y = s * w.o.Canvas.Dy
		w.ptMax.X = w.ptMin.X + s*w.o.Canvas.Width
		w.ptMax.Y = w.ptMin.Y + s*w.o.Canvas.Height
	}

	w.self.StartFile()
	if w.o.Background != nil {
		w.self.Background(*w.o.Background)
	}
	if sm != nil && w.o.ShadedTriangles {
		for i := range sm.Triangles {
			w.self.Triangle(&sm.Triangles[i])
		}
	}
	if sblss != nil {
		var paths [][]*srf.SBezierLoop
		for si := range sblss.Sets {
			paths = append(paths, w.pathsOf(&sblss.Sets[si])...)
		}
		if w.self.HasLayers() {
			w.sortByStyle(paths)
		}
		for _, loops := range paths {
			w.outputPath(loops, s)
		}
	}
	return w.self.FinishAndCloseFile()
}

// sortByStyle puts the paths of one style together, so that each style is
// one layer of the file. Where a style fills, what is written later covers
// what came before, and the order stays: a style may then have several
// layers.
func (w *vectorWriter) sortByStyle(paths [][]*srf.SBezierLoop) {
	fills := func(p []*srf.SBezierLoop) bool { return w.sk.StyleGet(loopStyle(p[0])).Filled }
	if slices.ContainsFunc(paths, fills) {
		return
	}
	slices.SortStableFunc(paths, func(a, b []*srf.SBezierLoop) int {
		return cmp.Compare(loopStyle(a[0]).V, loopStyle(b[0]).V)
	})
}

// pathsOf is the paths a loop set is written as. Closed loops of one
// filled style are one path, filled between them and not in its holes, as
// the window shows it; other loops are a path each.
func (w *vectorWriter) pathsOf(sbls *srf.SBezierLoopSet) [][]*srf.SBezierLoop {
	loops := loopsOf(sbls)
	if len(loops) > 1 && w.self.CanOutputMesh() && len(sbls.Outer.Curves) > 0 {
		hs := loopStyle(loops[0])
		apart := func(l *srf.SBezierLoop) bool {
			return len(l.Curves) == 0 || loopStyle(l) != hs || !l.IsClosed()
		}
		if w.sk.StyleGet(hs).Filled && w.sk.StyleExportable(hs) && !slices.ContainsFunc(loops, apart) {
			return [][]*srf.SBezierLoop{loops}
		}
	}
	var paths [][]*srf.SBezierLoop
	for _, sbl := range loops {
		if len(sbl.Curves) > 0 && w.sk.StyleExportable(loopStyle(sbl)) {
			paths = append(paths, []*srf.SBezierLoop{sbl})
		}
	}
	return paths
}

// outputPath writes loops as one path, in the style of the first.
func (w *vectorWriter) outputPath(loops []*srf.SBezierLoop, s float64) {
	hs := loopStyle(loops[0])
	filled := w.sk.StyleGet(hs).Filled
	w.evenOdd = len(loops) > 1
	lineWidth := w.styleWidthMm(hs) * s
	strokeRgb := w.styleExportColor(hs)
	fillRgb := w.styleExportFillColor(hs)

	w.self.StartPath(strokeRgb, lineWidth, filled, fillRgb, hs)
	for k, sbl := range loops {
		if k > 0 {
			w.self.NextLoop()
		}
		for i := range sbl.Curves {
			w.self.Bezier(&sbl.Curves[i])
		}
	}
	w.self.FinishPath(strokeRgb, lineWidth, filled, fillRgb, hs, loops[len(loops)-1].IsClosed())
}

// loopStyle is the style of a loop's first curve; a loop that closes is
// of one style.
func loopStyle(sbl *srf.SBezierLoop) core.HStyle { return hstyle(uint32(sbl.Curves[0].AuxA)) }

// BezierAsPwl writes a curve as line segments.
func (w *vectorWriter) BezierAsPwl(sb *srf.SBezier) {
	var lv []geom.Vector
	sb.MakePwlIntoPoints(&lv, w.o.Tol, 0)

	for i := 1; i < len(lv); i++ {
		sb := srf.SBezierFrom2(lv[i-1], lv[i])
		w.self.Bezier(&sb)
	}
}

// BezierAsNonrationalCubic writes a curve as nonrational cubics.
func (w *vectorWriter) BezierAsNonrationalCubic(sb *srf.SBezier, depth int) {
	t0, t1 := sb.TangentAt(0), sb.TangentAt(1)
	// The curve is correct, and the first derivatives are correct, at
	// the endpoints.
	bnr := srf.SBezierFrom4(
		sb.Start(),
		sb.Start().Plus(t0.ScaledBy(1.0/3)),
		sb.Finish().Minus(t1.ScaledBy(1.0/3)),
		sb.Finish())

	tol := w.o.Tol.ChordTolMm()
	// Arbitrary choice, but make it a little finer than pwl tolerance
	// since it should be easier to achieve that with the smooth curves.
	tol /= 2

	closeEnough := true
	for i := 1; i <= 3; i++ {
		t := float64(i) / 4.0
		p0 := sb.PointAt(t)
		pn := bnr.PointAt(t)
		d := p0.Minus(pn).Magnitude()
		if d > tol {
			closeEnough = false
		}
	}

	if closeEnough || depth > 3 {
		w.self.Bezier(&bnr)
	} else {
		var bef, aft srf.SBezier
		sb.SplitAt(0.5, &bef, &aft)
		w.BezierAsNonrationalCubic(&bef, depth+1)
		w.BezierAsNonrationalCubic(&aft, depth+1)
	}
}
