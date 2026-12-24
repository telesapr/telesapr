// A pinion that drives a wheel and a rack by gear and rack mates, made by a script.
//
// Without a window:
//
//	telesapr-cli run examples/scripts/gears/gears.go [-]
//
// In the application: Script > Run File, or
//
//	telesapr --script examples/scripts/gears/gears.go
//
// A plate with two pins' holes 48 apart, a pinion of 12 teeth, a wheel of
// 36 and a rack, of module 2 and 6 thick, are saved under parts/ and
// linked. The plate is the ground; the others move in a mechanism
// (SetMoves). The pinion is on a driven hinge (HingeDriven), which makes
// the parameter angle; the wheel turns about its hole (Concentric, Flush)
// and the rack slides along the plate's edge (Cylindrical, Flush). A gear
// mate ties the wheel's turn to the pinion's at 12 to 36 (Gear), a rack
// mate the rack's travel (Rack), by the pitch circles drawn in the parts.
//
// The script runs the pinion once round in eight steps, and checks that
// the wheel goes a third of a turn the other way and the rack the length
// of the pinion's pitch circle, 24 pi. Then it sets angle to 1080 at
// once: the wheel comes round to where it began, and the rack is three
// times as far, off its plate, which nothing here stops. The teeth are
// plain trapezoids with some play, there to look at: the mates count
// turns, and know nothing of teeth. It saves gears.tlspr and gears.glb,
// the turning gears as a glTF animation, unless given "-".
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/telesapr/telesapr/pkg/script/api"
)

const (
	module = 2.0
	thick  = 6.0
	plateZ = 4.0
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// outline draws a closed outline of straight lines through the points.
func outline(p *api.Doc, pts []api.Vec) {
	for i, a := range pts {
		p.Sketch.Line(a, pts[(i+1)%len(pts)])
	}
}

// save extrudes the part's sketch and saves it as parts/name.tlspr.
func save(p *api.Doc, name string, h float64) {
	p.Features.Extrude(h, name)
	must(p.File.Save(filepath.Join("parts", name+".tlspr")))
}

// gear saves a gear of n teeth about the origin with a hole of radius 3,
// its pitch circle drawn as construction, and a tooth's middle at the
// angle first, in teeth.
func gear(name string, n int, first float64) {
	p := api.New()
	r := module * float64(n) / 2
	var pts []api.Vec
	for i := range n {
		// The flanks of a tooth: at its foot, at its tip and back.
		for _, c := range [][2]float64{{-0.36, r - 1.25*module}, {-0.13, r + 0.9*module},
			{0.13, r + 0.9*module}, {0.36, r - 1.25*module}} {
			a := (float64(i) + first + c[0]) * 2 * math.Pi / float64(n)
			pts = append(pts, api.V(c[1]*math.Cos(a), c[1]*math.Sin(a), 0))
		}
	}
	outline(p, pts)
	p.Sketch.Circle(api.V(0, 0, 0), 3)
	p.Sketch.Circle(api.V(0, 0, 0), r).SetConstruction(true)
	save(p, name, thick)
}

// circle is g's circle of radius r nearest to at.
func circle(g api.Group, r float64, at api.Vec) api.Entity {
	var best api.Entity
	near := math.Inf(1)
	for _, e := range g.Entities() {
		if e.Kind() != "circle" || math.Abs(e.Radius()-r) > 1e-6 {
			continue
		}
		if d := e.Center().Pos().Minus(at).Magnitude(); d < near {
			best, near = e, d
		}
	}
	if math.IsInf(near, 1) {
		must(fmt.Errorf("%s has no circle of radius %g", g, r))
	}
	return best
}

// edge is g's line along y at x and z.
func edge(g api.Group, x, z float64) api.Entity {
	for _, e := range g.Entities() {
		if e.Kind() != "line" {
			continue
		}
		s, f := e.Start().Pos(), e.End().Pos()
		if math.Hypot(s.X-x, s.Z-z) < 1e-6 && math.Hypot(f.X-x, f.Z-z) < 1e-6 {
			return e
		}
	}
	must(fmt.Errorf("%s has no edge along y at x %g, z %g", g, x, z))
	return api.Entity{}
}

// face is g's face across z at the height z.
func face(g api.Group, z float64) api.Entity {
	for _, e := range g.Entities() {
		if e.Kind() == "face" && math.Abs(e.FaceNormal().Z) > 0.99 && math.Abs(e.FacePoint().Z-z) < 1e-6 {
			return e
		}
	}
	must(fmt.Errorf("%s has no face at z %g", g, z))
	return api.Entity{}
}

func main() {
	write := len(os.Args) < 2 || os.Args[1] != "-"
	must(os.MkdirAll("parts", 0o755))

	// The rack stands left of the pinion, its line of pitch at the
	// pinion's leftmost point, its back at the plate's edge.
	const pitchX, backX = -12.0, -22.0
	plate := api.New()
	plate.Sketch.Rect(api.V(backX, -44, 0), api.V(90, 44, 0))
	plate.Sketch.Circle(api.V(0, 0, 0), 3)
	plate.Sketch.Circle(api.V(48, 0, 0), 3)
	save(plate, "plate", plateZ)
	// On the line of centres a tooth of the pinion meets a gap of the wheel.
	gear("pinion", 12, 0)
	gear("wheel", 36, 0.5)
	rack := api.New()
	const pitch, foot0, tip = math.Pi * module, pitchX - 1.25*module, pitchX + 0.9*module
	pts := []api.Vec{api.V(foot0, 7*pitch, 0), api.V(backX, 7*pitch, 0), api.V(backX, -7*pitch, 0), api.V(foot0, -7*pitch, 0)}
	for i := range 14 {
		// Teeth half a pitch off y = 0, where the pinion's tooth is.
		y := (float64(i) - 6.5) * pitch
		pts = append(pts, api.V(foot0, y-0.36*pitch, 0), api.V(tip, y-0.13*pitch, 0),
			api.V(tip, y+0.13*pitch, 0), api.V(foot0, y+0.36*pitch, 0))
	}
	outline(rack, pts)
	save(rack, "rack", thick)

	doc := api.Current()
	link := func(name string, moves bool) api.Group {
		g, err := doc.Assembly.LinkAt(filepath.Join("parts", name+".tlspr"), name)
		must(err)
		g.AsLink().SetMoves(moves)
		return g
	}
	base := link("plate", false)
	pinion, wheel, bar := link("pinion", true), link("wheel", true), link("rack", true)

	// Found before anything moves.
	holeA, holeB := circle(base, 3, api.V(0, 0, plateZ)), circle(base, 3, api.V(48, 0, plateZ))
	top, slide := face(base, plateZ), edge(base, backX, plateZ)
	pitchA, pitchB := circle(pinion, 12, api.V(0, 0, 0)), circle(wheel, 36, api.V(0, 0, 0))
	bore, foot := circle(wheel, 3, api.V(0, 0, 0)), edge(bar, backX, 0)
	under := []api.Entity{face(pinion, 0), face(wheel, 0), face(bar, 0)}

	doc.Sketch.Anywhere3D()
	drive := doc.Assembly.HingeDriven(holeA, circle(pinion, 3, api.V(0, 0, 0)))
	doc.Assembly.Concentric(holeB, bore)
	doc.Assembly.Cylindrical(slide, foot)
	for _, f := range under {
		doc.Assembly.Flush(top, f)
	}
	// The mates mesh the parts where they are.
	mesh := doc.Assembly.Gear(pitchA, pitchB, 12, 36)
	travel := doc.Assembly.Rack(pitchA, foot, 0)
	doc.Edit.Regen()
	fmt.Printf("the gears meshed: ratio %s, the rack %.3f a turn (%s), %d degrees of freedom\n",
		mesh.Expr(), travel.Value(), travel.Expr(), wheel.Dof())

	// A point off the wheel's axis, to see its turn by.
	var mark api.Entity
	for _, e := range wheel.Entities() {
		if e.Kind() == "line" {
			mark = e.Start()
			break
		}
	}
	turn := func() float64 {
		p := mark.Pos().Minus(bore.Center().Pos())
		return math.Atan2(p.Y, p.X) * 180 / math.Pi
	}
	turn0, y0 := turn(), foot.Start().Pos().Y
	ok := pinion.Solved() && wheel.Dof() == 0
	check := func(angle float64) {
		must(doc.Params.Set(drive.Param, fmt.Sprint(angle)))
		doc.Edit.Regen()
		// The pinion's left side goes down as it turns anticlockwise.
		want := -angle / 360 * 24 * math.Pi
		turned, went := math.Remainder(turn()-turn0, 360), foot.Start().Pos().Y-y0
		fmt.Printf("pinion %6.1f: wheel at %7.2f, rack %7.2f along, solved %v\n", angle, turned, went, wheel.Solved())
		ok = ok && wheel.Solved() && math.Abs(math.Remainder(turned+angle/3, 360)) < 1e-4 &&
			math.Abs(went-want) < 1e-4
	}
	for i := range 9 {
		check(float64(i) * 45)
	}
	check(1080)
	check(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "the gears didn't turn as they should")
		os.Exit(1)
	}
	if write {
		must(doc.File.Save("gears.tlspr"))
		_, err := doc.Assembly.MotionStudy(drive.Param, -120, 120, 48, "gears.glb")
		must(err)
	}
}
