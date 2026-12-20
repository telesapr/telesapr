package dxf

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/internal/golden"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// importFor imports a DXF file into a new sketch, in its workplane or
// free in 3d, as the application's File > Import does, and returns
// the sketch as saved.
func importFor(t testing.TB, path string, in3d bool) []byte {
	t.Helper()
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.GenerateAll()
	g := sk.Group(sk.ActiveGroup())
	if in3d {
		g.ActiveWorkplane = core.HEntity{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	asConstruction := true
	if !core.IsFreeIn3D(g.ActiveWorkplane) {
		if Has3D(data) {
			g.ActiveWorkplane = core.HEntity{}
		} else {
			asConstruction = false
		}
	}
	textHeight := sk.StyleTextHeight(core.HStyle{V: core.StyleConstraint}, sketch.DefaultView().Scale)
	if _, err := Import(sk, data, Options{AsConstruction: asConstruction, TextHeight: textHeight}); err != nil {
		t.Fatal(err)
	}
	sk.GenerateAllTyped(sketch.GenerateUntilActive)
	sk.GenerateAll()
	return tlspr.Encode(sk, tlspr.Options{})
}

// TestImport imports each DXF file in testdata/importdxf, in a
// workplane and in 3d, and compares the saved sketch with the golden
// the application's import made.
func TestImport(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..", "testdata", "importdxf")
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".dxf") &&
			!strings.Contains(path, string(filepath.Separator)+"golden"+string(filepath.Separator)) {
			rel, _ := filepath.Rel(root, path)
			files = append(files, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	if len(files) < 20 {
		t.Fatalf("only %d DXF files", len(files))
	}
	for _, f := range files {
		for _, in3d := range []bool{false, true} {
			name, want := f, strings.TrimSuffix(f, ".dxf")+".tlspr"
			if in3d {
				name, want = f+" in 3d", strings.TrimSuffix(f, ".dxf")+".3d.tlspr"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				golden.Check(t, filepath.Join(root, "golden", want), importFor(t, filepath.Join(root, f), in3d))
			})
		}
	}
}

// TestCorrupt refuses what isn't DXF.
func TestCorrupt(t *testing.T) {
	t.Parallel()
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.GenerateAll()
	if _, err := Import(sk, []byte("not a drawing"), Options{TextHeight: 1}); err == nil {
		t.Error("imported")
	}
}

// dxfOf is a DXF file of the blocks and entities given, each a line per
// group code and value.
func dxfOf(blocks, entities string) []byte {
	return []byte("0\nSECTION\n2\nBLOCKS\n" + blocks + "0\nENDSEC\n0\nSECTION\n2\nENTITIES\n" +
		entities + "0\nENDSEC\n0\nEOF\n")
}

// A block that inserts itself, straight or through another, is inserted
// once: what is in it is imported, and the insert inside it is skipped.
// A block inserted twice, by others or side by side, comes both times.
func TestBlockInsertingItself(t *testing.T) {
	t.Parallel()
	block := func(name, body string) string {
		return "0\nBLOCK\n8\n0\n2\n" + name + "\n70\n0\n10\n0\n20\n0\n" + body + "0\nENDBLK\n"
	}
	insert := func(name string) string { return "0\nINSERT\n8\n0\n2\n" + name + "\n10\n5\n20\n0\n" }
	const line = "0\nLINE\n8\n0\n10\n0\n20\n0\n11\n10\n21\n3\n"
	for _, c := range []struct {
		name, blocks, entities string
		lines                  int
	}{
		{"itself", block("A", line+insert("A")), insert("A"), 1},
		{"each other", block("A", line+insert("B")) + block("B", line+insert("A")), insert("A"), 2},
		{"twice side by side", block("A", line), insert("A") + insert("A"), 2},
		{"twice in another", block("A", line) + block("B", insert("A")+insert("A")), insert("B"), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			sk := sketch.NewSketch()
			sk.NewFile()
			sk.GenerateAll()
			before := len(sk.Requests)
			if _, err := Import(sk, dxfOf(c.blocks, c.entities), Options{TextHeight: 1}); err != nil {
				t.Fatal(err)
			}
			if got := len(sk.Requests) - before; got != c.lines {
				t.Errorf("%d lines imported, want %d", got, c.lines)
			}
		})
	}
}

// nearlyFull is a sketch whose last request has a handle room below the
// greatest, so that a file of a few entities fills it.
func nearlyFull(room int) *sketch.Sketch {
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.GenerateAll()
	sk.AddRequestOfType(sketch.RequestDatumPoint, false)
	sk.Requests[len(sk.Requests)-1].H.V = uint32(core.MaxRequest - room)
	sk.GenerateAll()
	return sk
}

// A file with more entities than there are handles for is refused, and
// leaves the sketch as it was, its workplane and undo with it, whether
// they are lines, one polyline or a block's.
func TestTooManyEntities(t *testing.T) {
	t.Parallel()
	var lines, polyline strings.Builder
	polyline.WriteString("0\nLWPOLYLINE\n8\n0\n90\n101\n70\n0\n")
	for i := range 101 {
		x := strconv.Itoa(i * 10)
		lines.WriteString("0\nLINE\n8\n0\n10\n" + x + "\n20\n0\n11\n" + x + "\n21\n5\n")
		polyline.WriteString("10\n" + x + "\n20\n" + strconv.Itoa(i%2) + "\n")
	}
	for _, c := range []struct{ name, blocks, entities string }{
		{"lines", "", lines.String()},
		{"a polyline", "", polyline.String()},
		{"a block", "0\nBLOCK\n8\n0\n2\nA\n70\n0\n10\n0\n20\n0\n" + lines.String() + "0\nENDBLK\n",
			"0\nINSERT\n8\n0\n2\nA\n10\n0\n20\n0\n"},
		{"lines off the plane", "", "0\nLINE\n8\n0\n10\n0\n20\n0\n30\n9\n11\n1\n21\n5\n31\n9\n" + lines.String()},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			data := dxfOf(c.blocks, c.entities)
			sk := nearlyFull(80)
			before, undo := tlspr.Encode(sk, tlspr.Options{}), sk.Undo.Cnt
			if _, err := ImportActive(sk, data, 1); !errors.Is(err, ErrTooMany) {
				t.Errorf("importing more than there is room for: %v", err)
			}
			if after := tlspr.Encode(sk, tlspr.Options{}); !bytes.Equal(after, before) || sk.Undo.Cnt != undo || !sk.LockedInWorkplane() {
				t.Errorf("the refused import changed the sketch: %d requests, %d undo steps of %d", len(sk.Requests), sk.Undo.Cnt, undo)
			}
			// One that lacks its end too isn't kept in part.
			if res, err := ImportActive(sk, bytes.TrimSuffix(data, []byte("0\nEOF\n")), 1); !errors.Is(err, ErrTooMany) || res.Kept {
				t.Errorf("importing more than there is room for, without its end: %+v, %v", res, err)
			}
			roomy := nearlyFull(150)
			had := len(roomy.Requests)
			if _, err := ImportActive(roomy, data, 1); err != nil || len(roomy.Requests)-had < 100 {
				t.Errorf("importing with room: %v, %d requests", err, len(roomy.Requests)-had)
			}
		})
	}
}

// A damaged file of which nothing is read leaves the sketch as it was, its
// workplane with it; what is read before the fault, or of a file that
// only lacks its end, stays.
func TestImportActiveCorrupt(t *testing.T) {
	t.Parallel()
	sk := nearlyFull(500)
	before, had := tlspr.Encode(sk, tlspr.Options{}), len(sk.Requests)
	if res, err := ImportActive(sk, []byte("0\nSECTION\n2\nENTITIES\n0\nLINE\n8\n0\n30\n9\nnot a code\n"), 1); !errors.Is(err, ErrCorrupt) || res.Kept {
		t.Errorf("importing a damaged file: %+v, %v", res, err)
	}
	if after := tlspr.Encode(sk, tlspr.Options{}); !bytes.Equal(after, before) || !sk.LockedInWorkplane() {
		t.Errorf("the refused import changed the sketch: %d requests", len(sk.Requests))
	}
	line := "0\nLINE\n8\n0\n10\n0\n20\n0\n11\n1\n21\n5\n"
	for _, end := range []string{"0\nENDSEC\n", "0\nLINE\nnot a code\n"} {
		if res, err := ImportActive(sk, []byte("0\nSECTION\n2\nENTITIES\n"+line+end), 1); !errors.Is(err, ErrCorrupt) || !res.Kept || len(sk.Requests) <= had {
			t.Errorf("importing a file that ends in %q: %+v, %v, %d requests of %d", end, res, err, len(sk.Requests), had)
		}
		had = len(sk.Requests)
	}
}
