package link

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A link of a file we wrote says its validation properties agree, as
// a mesh and as a solid; the same file with its volume changed says
// how it differs.
func TestLinkStepValidation(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "..", "testdata", "export", "group", "translate_nd", "normal", "surfaces.step")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	agrees := func(info []string) bool {
		return slices.ContainsFunc(info, func(s string) bool { return strings.Contains(s, "as the file declares for 1 part") })
	}
	for _, solid := range []bool{false, true} {
		load := linkStep
		if solid {
			load = linkStepSolid
		}
		var m srf.SMesh
		var sh srf.SShell
		var rep Report
		if _, ok := load(path, &sketch.Sketch{}, &m, &sh, &rep); !ok {
			t.Fatal("not linked")
		}
		if !agrees(rep.Info) || rep.Problem != "" {
			t.Errorf("solid %v: info %q, problem %q", solid, rep.Info, rep.Problem)
		}
	}
	changed := strings.Replace(string(data), "VOLUME_MEASURE(1000.)", "VOLUME_MEASURE(1100.)", 1)
	if changed == string(data) {
		t.Fatal("the fixture declares no volume of 1000")
	}
	bad := filepath.Join(t.TempDir(), "changed.step")
	if err := os.WriteFile(bad, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	var m srf.SMesh
	var rep Report
	if _, ok := linkStep(bad, &sketch.Sketch{}, &m, nil, &rep); !ok {
		t.Fatal("not linked")
	}
	if agrees(rep.Info) || !strings.Contains(rep.Problem, "volume 1100 mm³ declared, 1000 read") {
		t.Errorf("info %q, problem %q", rep.Info, rep.Problem)
	}
}

// A link of a solid whose mesh is open says so.
func TestLinkStepOpenMesh(t *testing.T) {
	t.Parallel()
	const open = `ISO-10303-21;
HEADER;
FILE_DESCRIPTION((''),'2;1');
FILE_NAME('','',(''),(''),'','','');
FILE_SCHEMA(('AP242_MANAGED_MODEL_BASED_3D_ENGINEERING_MIM_LF { 1 0 10303 442 1 1 4 }'));
ENDSEC;
DATA;
#1=COORDINATES_LIST('',4,((0.,0.,0.),(6.,0.,0.),(0.,6.,0.),(0.,0.,6.)));
#2=TRIANGULATED_FACE('',#1,0,(),$,(),((1,3,2),(1,2,4),(1,4,3)));
#3=TESSELLATED_SOLID('a tetrahedron without its slanted face',(#2),$);
ENDSEC;
END-ISO-10303-21;
`
	path := filepath.Join(t.TempDir(), "open.step")
	if err := os.WriteFile(path, []byte(open), 0o644); err != nil {
		t.Fatal(err)
	}
	var m srf.SMesh
	var rep Report
	if _, ok := linkStep(path, &sketch.Sketch{}, &m, nil, &rep); !ok {
		t.Fatal("not linked")
	}
	if rep.Problem != "the mesh of 1 solid has 3 naked edges, so it is not closed" {
		t.Errorf("problem %q", rep.Problem)
	}
}

// A file with a shape that can't be read exactly, here a tetrahedron of
// triangles beside a box, keeps the box's faces when it is read as a
// solid: the other goes in as flat triangles, and the link says which it
// is and why. Where its triangles leave a gap the whole file is the
// mesh, and the link says that.
func TestLinkStepSolidInPart(t *testing.T) {
	t.Parallel()
	box, err := os.ReadFile(filepath.Join(stepShapes, "box.step"))
	if err != nil {
		t.Fatal(err)
	}
	link := func(tris string) (srf.SMesh, srf.SShell, Report) {
		more := `#90001=COORDINATES_LIST('',4,((100.,0.,0.),(106.,0.,0.),(100.,6.,0.),(100.,0.,6.)));
#90002=TRIANGULATED_FACE('',#90001,0,(),$,(),(` + tris + `));
#90003=TESSELLATED_SOLID('',(#90002),$);
`
		end := strings.LastIndex(string(box), "ENDSEC;")
		path := filepath.Join(t.TempDir(), "two.step")
		if err := os.WriteFile(path, []byte(string(box[:end])+more+string(box[end:])), 0o644); err != nil {
			t.Fatal(err)
		}
		var m srf.SMesh
		var sh srf.SShell
		var rep Report
		if _, ok := linkStepSolid(path, &sketch.Sketch{}, &m, &sh, &rep); !ok {
			t.Fatal("not linked")
		}
		return m, sh, rep
	}

	m, sh, rep := link("(1,3,2),(1,2,4),(1,4,3),(2,3,4)")
	if len(m.Triangles) != 0 || len(sh.Surface) != 6+4 {
		t.Errorf("%d triangles and %d surfaces, want the box's 6 and 4", len(m.Triangles), len(sh.Surface))
	}
	if !slices.Contains(rep.Info, "read as a solid, 6 of 7 faces exact") {
		t.Errorf("info %q", rep.Info)
	}
	if !strings.Contains(rep.Problem, "shape 2 is made of 4 flat triangles, not its own faces: ") {
		t.Errorf("problem %q", rep.Problem)
	}

	m, sh, rep = link("(1,3,2),(1,2,4),(1,4,3)")
	if len(m.Triangles) == 0 || len(sh.Surface) != 0 {
		t.Errorf("open: %d triangles and %d surfaces, want the mesh alone", len(m.Triangles), len(sh.Surface))
	}
	if !strings.Contains(rep.Problem, "read as a mesh, not a solid: shape 2: ") || !strings.Contains(rep.Problem, "3 naked edges") {
		t.Errorf("open: problem %q", rep.Problem)
	}
}
