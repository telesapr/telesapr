package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// painter is a session whose pictures are made here: a sketch with no
// program around it has none.
type painter struct {
	*agent.Session
	asked agent.Picture
}

func (p *painter) Render(_ context.Context, pic agent.Picture) (agent.Rendered, error) {
	p.asked = pic
	if pic.View == "inside" {
		return agent.Rendered{}, errors.New("no view 'inside'")
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return agent.Rendered{}, err
	}
	return agent.Rendered{PNG: b.Bytes(), Caption: "painted " + pic.View}, nil
}

// connect is a client's session with a server on a new sketch.
func connect(t *testing.T) (*mcp.ClientSession, *painter) {
	t.Helper()
	sk := sketch.NewSketch()
	sk.NewFile()
	session, _, err := agent.Open(script.Options{Host: api.NewSketchHost(sk, "")})
	if err != nil {
		t.Fatal(err)
	}
	backend := &painter{Session: session}
	return connectTo(t, backend), backend
}

// connectTo is a client's session with a server on backend.
func connectTo(t *testing.T, backend agent.Backend) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	clientSide, serverSide := mcp.NewInMemoryTransports()
	served, err := New(backend, "1.2").Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		_ = served.Wait()
	})
	return cs
}

// call calls a tool, and returns its result with the text of it.
func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return res, strings.Join(parts, "\n")
}

// structured reads a result's structured content into v.
func structured(t *testing.T, res *mcp.CallToolResult, v any) {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil || json.Unmarshal(raw, v) != nil || res.StructuredContent == nil {
		t.Fatalf("the structured result is %v, %v", res.StructuredContent, err)
	}
}

// A client is told what the server is for, and offered the tools,
// each described within what clients keep.
func TestToolsAndInstructions(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	init := cs.InitializeResult()
	if init.Instructions != agent.Instructions || init.ServerInfo.Name != "telesapr" || init.ServerInfo.Version != "1.2" {
		t.Errorf("the server presents itself as %+v with instructions %q", init.ServerInfo, init.Instructions)
	}
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnly := map[string]bool{ToolRun: false, ToolDescribe: true, ToolRender: true, ToolHelp: true,
		ToolMeasure: true, ToolExport: false, ToolOpen: false, ToolFiles: true, ToolTry: false}
	if len(list.Tools) != len(readOnly) {
		t.Errorf("%d tools are offered, want %d", len(list.Tools), len(readOnly))
	}
	for _, tool := range list.Tools {
		want, known := readOnly[tool.Name]
		if !known {
			t.Errorf("a tool %q is offered", tool.Name)
			continue
		}
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != want {
			t.Errorf("%s: read only is %v, want %v", tool.Name, tool.Annotations, want)
		}
		if n := len(tool.Description); n == 0 || n > agent.MaxInstructions {
			t.Errorf("%s: the description is %d bytes, want some and at most %d", tool.Name, n, agent.MaxInstructions)
		}
		schema, _ := tool.InputSchema.(map[string]any)
		if schema["type"] != "object" {
			t.Errorf("%s: the input's schema is %v", tool.Name, tool.InputSchema)
		}
		// The tools whose text a program would otherwise parse say what
		// their data holds.
		fields := map[string][]string{ToolRun: {"output", "groups"}, ToolFiles: {"dir", "entries"},
			ToolTry:      {"output", "groups", "wallSeconds", "regenerations", "slowest", "solid", "timedOut"},
			ToolDescribe: {"unit", "groups", "requests", "constraints", "selected", "hover", "solid", "faces", "edges", "script"},
			ToolMeasure:  {"group", "sound", "volume", "centerOfMass", "bounds", "gaps", "walls", "selection"},
			ToolExport:   {"path", "bytes"}}[tool.Name]
		out, _ := tool.OutputSchema.(map[string]any)
		props, _ := out["properties"].(map[string]any)
		for _, f := range fields {
			if props[f] == nil {
				t.Errorf("%s: the output's schema has no %q: %v", tool.Name, f, tool.OutputSchema)
			}
		}
	}
	// Each tool the instructions name is one there is.
	for name := range readOnly {
		if !strings.Contains(agent.Instructions, name) { //nolint:gocritic // the instructions are the haystack
			t.Errorf("the instructions don't say when to call %s", name)
		}
	}
}

func TestRunScript(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	res, text := call(t, cs, ToolRun, map[string]any{
		"code": "c := doc.Sketch.Circle(V(0, 0, 0), 5)\nfmt.Println(\"drawn\")\nc.Radius()",
	})
	want := "output:\ndrawn\nvalue: 5\nstatus:\nactive group g002-sketch-in-plane, sketch-in-plane: solved, 3 DOF\n"
	if res.IsError || text != want {
		t.Errorf("the script's result is an error (%v) or reads\n%s\nwant\n%s", res.IsError, text, want)
	}

	// A script that fails is the tool's error, with what became of
	// the drawing.
	res, text = call(t, cs, ToolRun, map[string]any{"code": "doc.Features.Extrude(2, \"disc\")\nc.Length()\nc.Start()"})
	if !res.IsError || !strings.Contains(text, "error: script:3:") || !strings.Contains(text, "taken back") ||
		!strings.Contains(text, "active group g002-sketch-in-plane") {
		t.Errorf("the failing script's result is no error (%v) or reads\n%s", !res.IsError, text)
	}
	if res, text = call(t, cs, ToolRun, map[string]any{"code": "nothing()"}); !res.IsError || !strings.Contains(text, "changed nothing") {
		t.Errorf("a script that doesn't compile: error %v, text\n%s", res.IsError, text)
	}
	if res, text = call(t, cs, ToolRun, map[string]any{"code": " "}); !res.IsError || !strings.Contains(text, "no code to run") {
		t.Errorf("no code: error %v, text %q", res.IsError, text)
	}
	// What the schema doesn't allow never reaches the drawing.
	bad, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolRun, Arguments: map[string]any{"source": "doc.Sketch.Point(V(1, 1, 0))"}})
	if err == nil && !bad.IsError {
		t.Errorf("a call without code was taken")
	}
	if _, text = call(t, cs, ToolDescribe, nil); strings.Contains(text, "r005") {
		t.Errorf("a call without code drew something:\n%s", text)
	}
}

func TestDescribeHelpRender(t *testing.T) {
	t.Parallel()
	cs, backend := connect(t)
	call(t, cs, ToolRun, map[string]any{"code": "doc.Sketch.Circle(V(0, 0, 0), 5)\ndoc.Features.Extrude(3, \"disc\")"})

	res, text := call(t, cs, ToolDescribe, nil)
	if res.IsError || !strings.HasPrefix(text, "sketch: unit mm") || !strings.Contains(text, "g003-disc, extrude: solved") {
		t.Errorf("the drawing is described as\n%s", text)
	}
	var drawing agent.Description
	if structured(t, res, &drawing); drawing.Unit != "mm" || len(drawing.Groups) != 2 || drawing.Groups[1].Name != "g003-disc" ||
		drawing.Groups[1].Volume == nil || len(drawing.Requests) != 0 {
		t.Errorf("the drawing's data is %+v", drawing)
	}
	if res, text = call(t, cs, ToolDescribe, map[string]any{"group": "g002"}); res.IsError || !strings.Contains(text, "r004-circle: circle at (0, 0, 0), radius 5") {
		t.Errorf("the sketch is described as\n%s", text)
	}
	if res, text = call(t, cs, ToolDescribe, map[string]any{"group": "disk"}); !res.IsError || !strings.Contains(text, "g003-disc") {
		t.Errorf("a group that isn't there: error %v, text %q", res.IsError, text)
	}
	if res, text = call(t, cs, ToolDescribe, map[string]any{"solid": true}); res.IsError ||
		!strings.Contains(text, "3 faces, 2 edges") || !strings.Contains(text, `"edge `) || !strings.Contains(text, "cylinder, axis") {
		t.Errorf("the solid is described as\n%s", text)
	}
	var solid agent.Description
	if structured(t, res, &solid); solid.Solid == nil || len(solid.Faces) != 3 || len(solid.Edges) != 2 || solid.Edges[0].Shape != "circle" {
		t.Errorf("the solid's data is %+v", solid)
	}
	if res, text = call(t, cs, ToolDescribe, map[string]any{"script": true}); res.IsError ||
		!strings.Contains(text, "package main") || !strings.Contains(text, `"disc"`) || strings.HasPrefix(text, "sketch: unit") {
		t.Errorf("the drawing as a script reads\n%s", text)
	}

	if res, text = call(t, cs, ToolHelp, nil); res.IsError || text != agent.Primer() {
		t.Errorf("help with no name isn't the primer")
	}
	if res, text = call(t, cs, ToolHelp, map[string]any{"name": "Group.SetCombine"}); res.IsError || !strings.Contains(text, "func (g Group) SetCombine(") {
		t.Errorf("help of Group.SetCombine reads %q", text)
	}
	if res, _ = call(t, cs, ToolHelp, map[string]any{"name": "Group.NoSuchCall"}); !res.IsError {
		t.Errorf("help of a name nothing has is no error")
	}

	res, _ = call(t, cs, ToolRender, map[string]any{"view": "front", "group": "g002", "width": 320, "height": 200})
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("the picture's result is %+v", res)
	}
	if c, ok := res.Content[1].(*mcp.TextContent); !ok || c.Text != "painted front" {
		t.Errorf("the picture's caption is %+v", res.Content[1])
	}
	img, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/png" {
		t.Fatalf("the picture is %+v", res.Content[0])
	}
	decoded, err := png.Decode(bytes.NewReader(img.Data))
	if err != nil || decoded.Bounds().Dx() != 4 {
		t.Errorf("the picture doesn't decode as the PNG that was made: %v", err)
	}
	if backend.asked != (agent.Picture{View: "front", Group: "g002", Width: 320, Height: 200}) {
		t.Errorf("the picture asked for was %+v", backend.asked)
	}
	call(t, cs, ToolRender, map[string]any{"section": "YZ", "section_offset": "1.5", "section_flip": true})
	if backend.asked != (agent.Picture{Section: "YZ", SectionOffset: "1.5", SectionFlip: true}) {
		t.Errorf("the section asked for was %+v", backend.asked)
	}
	call(t, cs, ToolRender, map[string]any{"explode": "1.5"})
	if backend.asked != (agent.Picture{Explode: "1.5"}) {
		t.Errorf("the exploded view asked for was %+v", backend.asked)
	}
	if call(t, cs, ToolRender, nil); backend.asked != (agent.Picture{}) {
		t.Errorf("a picture with nothing said was asked for as %+v, want the backend's defaults", backend.asked)
	}
	if res, text = call(t, cs, ToolRender, map[string]any{"view": "inside"}); !res.IsError || !strings.Contains(text, "no view") {
		t.Errorf("a picture from a view there isn't: error %v, text %q", res.IsError, text)
	}
}

// api_help reaches the example scripts: the list, one by name, and an
// error naming the nearest for a name no example has.
func TestHelpExamples(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	res, list := call(t, cs, ToolHelp, map[string]any{"name": "examples"})
	if res.IsError || !strings.Contains(list, "\nbolt ") || !strings.Contains(list, "A hexagon head bolt with a screw thread.\n") ||
		!strings.Contains(list, "\ndrawing ") {
		t.Errorf("the examples are listed as\n%s", list)
	}
	res, src := call(t, cs, ToolHelp, map[string]any{"name": "example threadfit"})
	if res.IsError || !strings.HasPrefix(src, "Example threadfit: ") || !strings.Contains(src, "\npackage main\n") ||
		!strings.Contains(src, "api.Current()") || !strings.Contains(src, "In run_script") {
		t.Errorf("example threadfit reads\n%s", src)
	}
	if res, text := call(t, cs, ToolHelp, map[string]any{"name": "example bolts"}); !res.IsError ||
		!strings.Contains(text, `no example is called "bolts"; the nearest are "bolt"`) {
		t.Errorf("an example that isn't there: error %v, text %q", res.IsError, text)
	}
	if res, text := call(t, cs, ToolHelp, map[string]any{"name": "Group.NoSuchCall"}); !res.IsError || !strings.Contains(text, `"examples"`) {
		t.Errorf("a name nothing has: error %v, text %q", res.IsError, text)
	}
}

// The hand-written descriptions of the tools, and the texts of the
// prompts, name only calls that exist.
func TestDescriptionsNameRealCalls(t *testing.T) {
	t.Parallel()
	texts := func(s ...string) string { return strings.Join(s, "\n") }
	for name, text := range map[string]string{"run": runDescription, "describe": describeDescription,
		"render": renderDescription, "measure": measureDescription, "export": exportDescription,
		"open": openDescription, "files": filesDescription, "help": helpDescription, "try": tryDescription,
		"draw prompt":        texts(drawDescription, drawWhatDescription, drawWhat, drawAsk, drawInstruction),
		"check prompt":       texts(checkDescription, checkGroupDescription, checkInstruction),
		"explain prompt":     texts(explainDescription, explainInstruction),
		"parametrize prompt": texts(parametrizeDescription, parametrizeInstruction),
		"sheet prompt":       texts(sheetDescription, sheetPaperDescription, sheetInstruction)} {
		if bad := agent.UnknownCalls(text); len(bad) > 0 {
			t.Errorf("the %s description names calls that do not exist: %v", name, bad)
		}
	}
}

func TestRunText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		res  agent.Result
		want string
	}{
		{agent.Result{}, ""},
		{agent.Result{Output: "no newline", Status: "s"}, "output:\nno newline\nstatus:\ns\n"},
		{agent.Result{Restarted: true, Value: "1"}, "The interpreter was started afresh after the last stop: the variables of earlier calls are gone; define them again.\nvalue: 1\n"},
		{agent.Result{Error: "1:1: bad"}, "error: 1:1: bad\nThe script changed nothing in the drawing.\n"},
	} {
		if got := RunText(c.res); got != c.want {
			t.Errorf("%+v reads %q, want %q", c.res, got, c.want)
		}
	}
}

// A sketch that crosses itself makes no solid, and the status and the
// drawing say why and where (roadmap 23.1).
func TestSketchProblemShown(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	res, text := call(t, cs, ToolRun, map[string]any{
		"code": "doc.Sketch.Polyline(true, V(0, 0, 0), V(10, 10, 0), V(10, 0, 0), V(0, 10, 0))\ndoc.Features.Extrude(5, \"bow\")",
	})
	if res.IsError || !strings.Contains(text, "active group g003-bow, extrude: solved, 1 DOF, problem: the sketch g002-sketch-in-plane crosses itself at (5, 5, 0)") ||
		!strings.Contains(text, "in trouble: g002-sketch-in-plane, sketch-in-plane: solved, 8 DOF, problem: the sketch crosses itself at (5, 5, 0)") {
		t.Errorf("the status reads\n%s", text)
	}
	// The same, for a program that reads the structured result.
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out RunOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	want := []agent.GroupStatus{
		{Name: "bow", Kind: "extrude", Active: true, Solved: true, DOF: 1, Problem: "the sketch g002-sketch-in-plane crosses itself at (5, 5, 0)"},
		{Name: "sketch-in-plane", Kind: "sketch-in-plane", Solved: true, DOF: 8, Problem: "the sketch crosses itself at (5, 5, 0)"},
	}
	if out.Error != "" || !reflect.DeepEqual(out.Groups, want) {
		t.Errorf("the structured result is %s", raw)
	}
	if _, text = call(t, cs, ToolDescribe, nil); !strings.Contains(text, "problem: the sketch g002-sketch-in-plane crosses itself") {
		t.Errorf("the drawing is described as\n%s", text)
	}
	if _, text = call(t, cs, ToolRun, map[string]any{"code": "doc.Active().Analyze().Check().Sound()"}); !strings.Contains(text, "value: false") {
		t.Errorf("the solid that isn't there is sound:\n%s", text)
	}
	// A script that succeeds keeps what it printed and its value in
	// the structured result, which some clients show in place of the
	// text.
	res, text = call(t, cs, ToolRun, map[string]any{"code": "fmt.Println(\"volume 42\")\n6 * 7"})
	raw, err = json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	out = RunOutput{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if res.IsError || out.Output != "volume 42\n" || out.Value != "42" || !strings.Contains(text, "output:\nvolume 42\n") {
		t.Errorf("the structured result is %s, the text\n%s", raw, text)
	}
}

// measure reports the solid, or says why it can't measure a selection
// there isn't; export writes a file and says where; open refuses to
// replace changes that aren't saved, and opens a saved drawing; and
// list_files lists a directory, those under it first marked as such.
func TestMeasureExportOpenFiles(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	dir := t.TempDir()
	call(t, cs, ToolRun, map[string]any{"code": "doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))\ndoc.Features.Extrude(5, \"plate\")"})

	res, text := call(t, cs, ToolMeasure, nil)
	if res.IsError || !strings.Contains(text, "the model up to g003-plate") || !strings.Contains(text, "1000") {
		t.Errorf("the plate measures as\n%s", text)
	}
	var m agent.Measurement
	if structured(t, res, &m); m.Group != "g003-plate" || m.Volume != 1000 || !m.Sound || m.Bounds.Hi != [3]float64{10, 20, 5} {
		t.Errorf("the plate's data is %+v", m)
	}
	// A second plate beside the first, 2 off its side, assembled.
	call(t, cs, ToolRun, map[string]any{"code": "doc.Features.SketchIn(doc.Workplane(\"XY\"), \"\")\n" +
		"doc.Sketch.Rect(V(12, 0, 0), V(20, 20, 0))\ndoc.Features.Extrude(5, \"beside\").SetCombine(Assemble)"})
	res, text = call(t, cs, ToolMeasure, map[string]any{"gaps": 3, "walls": 6})
	if res.IsError || !strings.Contains(text, "  2 between g003-plate at ") || !strings.Contains(text, "The thinnest wall is 5 mm") {
		t.Errorf("the plates' gaps and walls are\n%s", text)
	}
	m = agent.Measurement{}
	if structured(t, res, &m); m.Gaps == nil || len(m.Gaps.Gaps) != 1 || m.Gaps.Gaps[0].Distance != 2 || m.Gaps.Gaps[0].A != "g003-plate" ||
		m.Walls == nil || m.Walls.Thinnest != 5 {
		t.Errorf("the plates' gaps and walls are as data %+v, %+v", m.Gaps, m.Walls)
	}
	if res, text = call(t, cs, ToolMeasure, map[string]any{"group": "g099"}); !res.IsError || !strings.Contains(text, "no group") {
		t.Errorf("measuring a group that isn't there: error %v, %q", res.IsError, text)
	}
	if res, text = call(t, cs, ToolMeasure, map[string]any{"selected": true}); !res.IsError || !strings.Contains(text, "nothing is selected") {
		t.Errorf("measuring no selection: error %v, %q", res.IsError, text)
	}

	stl := filepath.Join(dir, "plate.stl")
	if res, text = call(t, cs, ToolExport, map[string]any{"path": stl}); res.IsError || !strings.HasPrefix(text, "wrote "+stl+", ") {
		t.Errorf("the export says %q", text)
	}
	if fi, err := os.Stat(stl); err != nil || fi.Size() == 0 {
		t.Errorf("the export wrote no file: %v", err)
	}
	if res, text = call(t, cs, ToolExport, map[string]any{"path": filepath.Join(dir, "plate.xyz")}); !res.IsError {
		t.Errorf("an export to no format: %q", text)
	}

	saved := filepath.Join(dir, "plate.tlspr")
	if res, text = call(t, cs, ToolOpen, map[string]any{"path": saved}); !res.IsError || !strings.Contains(text, "aren't saved") {
		t.Errorf("opening over unsaved changes: error %v, %q", res.IsError, text)
	}
	call(t, cs, ToolRun, map[string]any{"code": "doc.File.Save(" + strconv.Quote(saved) + ")\n" +
		"doc.Features.SketchIn(doc.Workplane(\"XY\"), \"later\")\ndoc.File.ForgetChanges()"})
	if _, text = call(t, cs, ToolDescribe, nil); !strings.Contains(text, "later") {
		t.Fatalf("the sketch made after the save isn't there:\n%s", text)
	}
	if res, text = call(t, cs, ToolOpen, map[string]any{"path": saved}); res.IsError || !strings.HasPrefix(text, "opened "+saved+"\n") ||
		!strings.Contains(text, "g003-plate") || strings.Contains(text, "later") {
		t.Errorf("opening the saved plate: error %v,\n%s", res.IsError, text)
	}

	if err := os.Mkdir(filepath.Join(dir, "parts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, text = call(t, cs, ToolFiles, map[string]any{"dir": dir})
	if res.IsError || !strings.HasPrefix(text, dir+":\n") || !strings.Contains(text, "parts/\n") ||
		!strings.Contains(text, "plate.stl  ") || strings.Contains(text, ".hidden") {
		t.Errorf("the directory is listed as\n%s", text)
	}
	if res, _ = call(t, cs, ToolFiles, map[string]any{"dir": filepath.Join(dir, "none")}); !res.IsError {
		t.Errorf("listing a directory that isn't there is no error")
	}
}

// run_script's form gives the fields of the form the code declares
// their values; one that doesn't fit stops the script before it runs.
func TestRunScriptForm(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	code := "var form = Form{Fields: []Field{{Name: \"r\", Value: 5.0}}}\ndoc.Sketch.Circle(V(0, 0, 0), form.Float(\"r\")).Radius()"
	if _, text := call(t, cs, ToolRun, map[string]any{"code": code}); !strings.Contains(text, "value: 5\n") {
		t.Errorf("as written:\n%s", text)
	}
	if _, text := call(t, cs, ToolRun, map[string]any{"code": code, "form": map[string]any{"r": "7.5"}}); !strings.Contains(text, "value: 7.5\n") {
		t.Errorf("with r 7.5:\n%s", text)
	}
	res, text := call(t, cs, ToolRun, map[string]any{"code": code, "form": map[string]any{"r": "big"}})
	if !res.IsError || !strings.Contains(text, "r is a number") || !strings.Contains(text, "did not run") {
		t.Errorf("with r big: error %v,\n%s", res.IsError, text)
	}
	var out RunOutput
	if b, err := json.Marshal(res.StructuredContent); err != nil || json.Unmarshal(b, &out) != nil || !strings.Contains(out.Error, "r is a number") {
		t.Errorf("the structured result is %v", res.StructuredContent)
	}
}

// A length given over MCP is in mm, or in the unit written after it,
// and one out of range stops the script before it runs, in run_script
// and try_script alike.
func TestRunScriptFormBounds(t *testing.T) {
	t.Parallel()
	cs, _ := connect(t)
	code := "var form = Form{Fields: []Field{{Name: \"r\", Quantity: QuantityLength, Value: 5.0, Min: 1, Max: 50}}}\ndoc.Sketch.Circle(V(0, 0, 0), form.Float(\"r\")).Radius()"
	for r, want := range map[string]string{"7.5": "value: 7.5\n", "1in": "value: 25.4\n"} {
		if _, text := call(t, cs, ToolRun, map[string]any{"code": code, "form": map[string]any{"r": r}}); !strings.Contains(text, want) {
			t.Errorf("with r %s:\n%s", r, text)
		}
	}
	for _, tool := range []string{ToolRun, ToolTry} {
		for r, want := range map[string]string{
			"60":  `r is a length from 1 to 50 mm, not "60"`,
			"2in": `r is a length from 0.0393701 to 1.9685 in, not "2in"`,
		} {
			res, text := call(t, cs, tool, map[string]any{"code": code, "form": map[string]any{"r": r}})
			if !res.IsError || !strings.Contains(text, want) {
				t.Errorf("%s with r %s: error %v,\n%s", tool, r, res.IsError, text)
			}
		}
	}
}

// A library package changed between two calls of run_script is read
// again by the second, which says so; the variables of the first are
// still there.
func TestRunScriptLibraryReload(t *testing.T) {
	t.Parallel()
	sk := sketch.NewSketch()
	sk.NewFile()
	lib := t.TempDir()
	write := func(teeth int) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(lib, "gears"), 0o755); err != nil {
			t.Fatal(err)
		}
		src := fmt.Sprintf("package gears\n\nfunc Teeth() int { return %d }\n", teeth)
		if err := os.WriteFile(filepath.Join(lib, "gears", "gears.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	session, _, err := agent.Open(script.Options{Host: api.NewSketchHost(sk, ""), Library: lib})
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTo(t, session)
	write(12)
	if _, text := call(t, cs, ToolRun, map[string]any{"code": "import \"gears\"\nn := gears.Teeth()\nn"}); !strings.Contains(text, "value: 12\n") {
		t.Errorf("the first call:\n%s", text)
	}
	write(30)
	if _, text := call(t, cs, ToolRun, map[string]any{"code": "import \"gears\"\nn + gears.Teeth()"}); !strings.Contains(text, "value: 42\n") ||
		!strings.Contains(text, "as its files changed: gears.") {
		t.Errorf("the second call:\n%s", text)
	}
}
