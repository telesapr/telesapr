package agent

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/script/symbols"
)

// apiPath is the import path of the package scripts use.
const apiPath = "github.com/telesapr/telesapr/pkg/script/api"

// Instructions is what a program is told when it connects: what the
// tools are for and the order to use them in. Clients cut long
// instructions short, so it stays under MaxInstructions; the rest is
// in the Primer.
const Instructions = `TeleSAPR is a parametric CAD program: sketches of lines, circles and arcs held by constraints, and solids made from them (extrude, lathe, revolve, sweep, loft, fillet, chamfer, shell, mirror, step and repeat). These tools work on the drawing the user has open, by running Go scripts on it.

To draw what the user asks for:
1. Call api_help with no name, once, before the first script: it explains the scripting interface and lists every call. api_help with a name, as "Features.Extrude", "Group" or a menu entry, "Features > Fillet Edges", says more.
2. Call get_drawing to see what is there: groups, requests, constraints, the selection; with solid, the solid's faces and edges by the names a script uses.
3. Call run_script with Go statements. doc is the drawing; lengths are mm, angles degrees. Variables stay defined between calls. Each call is one step of undo for the user. If a script fails, what it changed is taken back: correct it and send the whole of it again.
4. Read the status run_script returns. A sketch should be "solved", and a finished one has 0 DOF: constrain it with dimensions and with a point on the origin. A "problem" means a group made no solid.
5. Call render and look at the picture before saying the work is done.

measure gives the volume, centre of mass, bounds and soundness of the solid, or measures what the user selected. render with section cuts the solid open to show its inside. try_script runs a script on a copy of the drawing and says how long it took and whether the solid is sound: try a slow or risky edit first. list_files lists a directory; export writes the drawing to a file (.stl, .step, .glb, .svg, ...) and open opens a .tlspr drawing in its place.

Draw what was asked for and no more. Leave what the user drew as it is unless asked to change it. Do not save, export or open files unless asked.`

// MaxInstructions is the most bytes Instructions, and the description
// of a tool, may have: clients are known to cut them at 2 KB.
const MaxInstructions = 2000

// primerHead is the Primer before the list of calls.
const primerHead = `# Scripting TeleSAPR

A script is Go, run by an interpreter inside TeleSAPR. In run_script, write statements as in the body of a function; nothing needs importing or declaring:

    doc                  the drawing (type Doc); what changes it is grouped as the
                         window's menus are: doc.Sketch.Line(...), doc.Features.Extrude(...)
    V(x, y, z)           a point or a direction, in mm
    fmt, math, strings, sort, strconv, os, time and others of Go's library

A variable defined in one run_script call is there in the next, until the program (or telesapr-cli mcp) is restarted or a script is stopped (Script > Stop, or the client cancelling): the interpreter then starts afresh and the variables are gone, which run_script says: opening or starting another drawing doesn't clear the names. Defining one again with := gives it a new value and type; inside a loop or an if, := makes a variable of the block's own, as in Go. The value of the last statement, if it is an expression, is returned, as are the things printed with fmt.Println.

## How a drawing is built

A drawing is a list of groups, built in order. A sketch group holds what is drawn: requests (a line, a circle, an arc, ...), each with entities (the line and its two end points), and the constraints that hold them. A solid group (extrude, lathe, ...) makes a solid of the sketch group before it and combines it with the solid so far.

- A new drawing has one sketch group, in the XY workplane, and it is active. What is drawn goes into the active group, in its workplane; z is then 0, or use doc.Sketch.UV(u, v). The normals of the workplanes XY, YZ and ZX point along +z, +x and +y; an extrusion of a positive depth goes that way.
- Draw roughly, then constrain: doc.Sketch.Line(a, b) puts a line somewhere, doc.Constrain.Length(l, 40) and doc.Constrain.Horizontal(l) make it stay. The solver moves the geometry to fit, so read positions back (e.Pos(), e.Start().Pos()) rather than assuming them.
- Fix the sketch to the origin with doc.Constrain.Coincident(point, doc.Origin()). A sketch that is fully held has 0 degrees of freedom (g.Dof()); get_drawing and the status say how many are left.
- doc.Sketch.Rect returns its four sides, bottom first and going around counter-clockwise, already joined, horizontal and vertical. doc.Sketch.Polyline(true, points...) is a closed outline, joined but otherwise free.
- A solid needs closed outlines in the sketch. A circle or outline inside another is a hole.
- doc.Features.Extrude(depth, "name") makes a solid of the active sketch along its workplane's normal and becomes the active group. To add to that solid, start another sketch (doc.Features.SketchIn(doc.Workplane("XY"), "name"), doc.Features.SketchAt(point, u, v, "name"), or doc.Features.SketchOnFace(g.Solid().FaceAt(point), "name") in a flat face of the solid at group g, which follows the face), draw, and extrude again; g.SetCombine(Difference) makes the new solid a cut, Intersection keeps what is common.
- doc.Features.Revolve(axis, degrees, "name") turns a positive angle the other way to the right-hand rule about the axis line, from its first point to its second: about a line along +x, a sketch on +y turns towards -z. A negative angle turns it the other way. Check where the solid went (lo, hi := g.Analyze().Bounds(), two corners) before cutting or joining near it.
- doc.Features.Fillet, doc.Features.Chamfer and doc.Features.Shell work on the solid so far. The edges and faces of the solid up to a group g come from g.Solid(): .Edges(), .Edge("name") with the whole name get_drawing gives ("edge 80030007 8003002c 0 of 1"), g.Solid().EdgeAt(point) by a point on the edge with no name, .EdgesAlong(dir), .EdgesBetween(a, b), .FaceAt(point) and .Faces(); doc.Features.FilletSolid(edges, radius, name) and ChamferSolid take those edges (Fillet takes the []Entity of the sketch's lines). g.SolidEdges() is only for a chamfer group.
- What only one kind of group has is on a view of it: g.AsFillet().SetRadius(3), g.AsExtrude().SetDraft(2). g.History() moves a group, g.Analyze() measures the solid up to it.
- To change what exists, look it up by the names get_drawing gives: doc.Group("plate"), doc.Request("r004").Entity(), doc.Constraint("c00a").Set(50). doc.Activate(g) goes back to an earlier group to draw more in it.
- A parameter is a named number: doc.Params.Set("width", "60"), then c.SetExpr("width/2") on a dimension.

## Checking the result

` + primerChecks + `

src, notes := doc.Script() is the whole drawing as a script (notes say what it could not write), the quickest way to see how a drawing you didn't make is built (get_drawing with script does the same).

A sketch should have 0 degrees of freedom when it is done. An extrusion keeps 1, its depth, which nothing holds unless g.AsExtrude().SetDepth(depth) or a dimension holds it; that is as the program's own users leave it.

To fillet, chamfer, shell or sketch on a face, ask get_drawing with solid (or print g.DescribeSolid()): it lists the faces of the solid up to the group with their IDs, shapes and a point on each, and its edges with the names g.Solid().Edge takes, their shapes, lengths and ends, so the edges and faces can be picked by name rather than found by trial.

get_drawing lists the requests and constraints of the active group only, which after an Extrude is the extrusion; ask for the sketch by name (get_drawing with group "g002") to see what is in it. After doc.Activate of an earlier group, a change goes only as far as it: the groups after it are listed "old" by get_drawing and the status, not made, until one of them is read (g.Analyze(), g.Problem(), get_drawing with its group) or activated.

A call that can't do what it is asked stops the script with an error that says why, and run_script then takes back what the script did.

## Large edits

An edit of many groups or points can take minutes on a large drawing, as each change remakes the solids after it. Before a loop over all of them:

- Time one item first (t0 := time.Now(), then fmt.Println(time.Since(t0))) and multiply, and try the whole on a copy with telesapr-cli run if it would take long.
- Read what you need before you change anything, as in the example of each kind. A read after a change (a position, Dof(), Analyze(), a group's Problem()) remakes the drawing as far as the read needs, inside doc.Batch too, so reads between changes in a loop remake it again and again.
- doc.Batch(func() { ... }) runs a loop without waiting for the window at each call. It does not hold the remaking back from a read.
- To move points held by doc.Constrain.Lock, call p.MoveTo(V(...)) and keep the lock: it holds the point where it was moved. There is no need to delete the locks and lock the points again.

## What the interpreter can't do

- No "for i := range 10" over a number; write "for i := 0; i < 10; i++".
- No generic functions without their type arguments; slices.Sort, slices.Max and maps.Clone are missing (sort.Ints and slices.Contains work).
- The builtins min, max and clear are missing (the error says "undefined: min", or "conversion to main.min"): write math.Min(a, b) and math.Max(a, b) for float64s, an if for integers, and a loop with delete, or a new map or slice, for clear.
- A name that isn't defined is reported as "constant definition loop, or a name that isn't defined".
- math.Pi and math's other float constants are float64: 2.0 * math.Pi works, a float32 needs float32(math.Pi).
- A struct literal without field names, or a literal of a type the script declared, can't hold a method called on an element of a slice a call returned, as P{gs[0].Name()} with gs := doc.Groups(): put the value in a variable first, n := gs[0].Name(), then P{n}. The error says so. In a slice, array or map literal, as []api.Entity{lines[0].Start()}, it works.

## Example

A plate of 60 by 20 mm, 4 mm thick, with three 5 mm holes in a row, its four vertical edges rounded, then a round pocket 2 mm deep cut into its underside:

` + primerExample + `
More examples, each a whole program showing how calls combine (threads, drawing sheets, lofts, sweeps, assemblies, mechanisms): api_help with "examples" lists them with what each makes, and with "example bolt" gives the source of one. An example is package main and takes doc from api.Current(); in run_script, send the body of its main.

## Every call

api_help with a name says more about one: a menu, "Features"; a call, "Features.Extrude" or "Group.SetCombine"; a type, "Group" or "Entity"; or an entry of the window's menu, "Features > Fillet Edges", for what a script calls in its place.

`

// primerExample is the script the Primer shows; a test runs it.
const primerExample = `    width, height, thick, bore := 60.0, 20.0, 4.0, 5.0
    sides := doc.Sketch.Rect(V(0, 0, 0), V(width, height, 0))
    doc.Constrain.Coincident(sides[0].Start(), doc.Origin())
    doc.Constrain.Length(sides[0], width)
    doc.Constrain.Length(sides[1], height)
    for i := 1; i <= 3; i++ {
        x := width * float64(i) / 4
        hole := doc.Sketch.Circle(V(x, height/2, 0), bore/2)
        doc.Constrain.Diameter(hole, bore)
        doc.Constrain.Distance(hole.Center(), sides[0], height/2)
        doc.Constrain.Distance(hole.Center(), sides[3], x)
    }
    outline := doc.Active()
    fmt.Println("solved:", outline.Solved(), "DOF:", outline.Dof())
    plate := doc.Features.Extrude(thick, "plate")
    fmt.Println("sound:", plate.Analyze().Check().Sound(), "volume:", plate.Analyze().Volume())

    edges := plate.Solid().EdgesAlong(V(0, 0, 1))
    rounded := doc.Features.FilletSolid(edges, 2, "rounded")
    fmt.Println("sound:", rounded.Analyze().Check().Sound(), "edges rounded:", len(edges))

    doc.Features.SketchIn(doc.Workplane("XY"), "pocket-outline")
    round := doc.Sketch.Circle(V(7, 10, 0), 3)
    doc.Constrain.Diameter(round, 6)
    doc.Constrain.Distance(round.Center(), sides[0], 10)
    doc.Constrain.Distance(round.Center(), sides[3], 7)
    pocket := doc.Features.Extrude(2, "pocket")
    pocket.SetCombine(Difference)
    fmt.Println("sound:", pocket.Analyze().Check().Sound(), "volume:", pocket.Analyze().Volume())
`

// primerChecks is the primer's lines on checking a result; a test runs
// them with g defined as the active group.
const primerChecks = `    g := doc.Active()                    // or doc.Group("plate")
    g.Solved()                           // did the sketch solve
    g.Dof()                              // degrees of freedom left
    g.Problem()                          // why the group made no solid, or ""
    g.Conflicts()                        // the constraints at odds
    g.Redundancies()                     // the sets of them that say each other again
    a := g.Analyze()                     // the solid up to and with the group
    a.Volume()
    lo, hi := a.Bounds()                 // two values: the box's lowest and highest corners
    fmt.Println("from", lo, "to", hi)
    a.Check().Sound()
    g.DescribeSolid()                    // the solid's faces and edges by name
    doc.Describe()                       // what get_drawing returns`

// primerTypes are the types of package api whose methods the Primer
// lists after Doc's and Group's.
var primerTypes = []string{"Entity", "Request", "Constraint", "Param", "Style", "Solid", "SolidEdge", "SolidFace", "SolidVertex", "Section", "ExportOptions", "Form", "DrivenMate"}

// Primer is what a program that writes scripts should read first: how
// scripts and drawings work, what the interpreter lacks, an example,
// and every call of the scripting interface by name, as the menus of
// the window group them, taken from its documentation.
var Primer = sync.OnceValue(func() string {
	var b strings.Builder
	b.WriteString(primerHead)
	p := symbols.Docs()[apiPath]
	if p == nil {
		return b.String()
	}
	methods := func(typ string, leave ...string) string {
		td := p.Types[typ]
		if td == nil {
			return ""
		}
		names := make([]string, 0, len(td.Methods))
		for m := range td.Methods {
			if !slices.Contains(leave, m) {
				names = append(names, m)
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}

	fmt.Fprintf(&b, "doc finds what the drawing holds:\n    %s\n", methods("Doc"))
	b.WriteString("\nWhat changes it, menu by menu:\n")
	for f := range reflect.TypeFor[api.Doc]().Fields() {
		if f.IsExported() {
			fmt.Fprintf(&b, "    doc.%-10s %s\n", f.Name, methods(f.Type.Name()))
		}
	}

	views := groupViews()
	accessors := make([]string, len(views))
	for i, v := range views {
		accessors[i] = v[0]
	}
	fmt.Fprintf(&b, "\nA group g, as doc.Group(\"plate\") or what a call of doc.Features returns:\n    %s\n", methods("Group", accessors...))
	b.WriteString("and its views, of what only some groups have:\n")
	for _, v := range views {
		fmt.Fprintf(&b, "    g.%-12s %s\n", v[0]+"()", methods(v[1]))
	}

	b.WriteString("\nThe methods of the other types:\n")
	for _, name := range primerTypes {
		if m := methods(name); m != "" {
			b.WriteString("    " + name + ": " + m + "\n")
		}
	}
	funcs := make([]string, 0, len(p.Funcs))
	for f := range p.Funcs {
		funcs = append(funcs, f)
	}
	slices.Sort(funcs)
	b.WriteString("\nFunctions: " + strings.Join(funcs, " ") + "\n")
	return b.String()
})

// groupViews are the methods of api.Group that give a view of the
// group, with the view's type: History, Analyze and the As of each
// kind, in the order Group declares them.
func groupViews() [][2]string {
	var out [][2]string
	order := []string{"History", "Analyze"}
	g := reflect.TypeFor[api.Group]()
	for m := range g.Methods() {
		t := m.Type
		if t.NumIn() != 1 || t.NumOut() != 1 || t.Out(0).PkgPath() != g.PkgPath() {
			continue
		}
		if slices.Contains(order, m.Name) || strings.HasPrefix(m.Name, "As") && strings.HasSuffix(t.Out(0).Name(), "Group") {
			out = append(out, [2]string{m.Name, t.Out(0).Name()})
		}
	}
	slices.SortStableFunc(out, func(a, b [2]string) int {
		ia, ib := slices.Index(order, a[0]), slices.Index(order, b[0])
		if ia < 0 {
			ia = len(order)
		}
		if ib < 0 {
			ib = len(order)
		}
		return ia - ib
	})
	return out
}
