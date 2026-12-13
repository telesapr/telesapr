package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// A mate chosen from the menu with a part linked after its two active
// is refused as a script's is: the message names the group to make it
// in, and the drawing is as it was. With that group active it is made.
func TestMenuMateTooLate(t *testing.T) {
	t.Parallel()
	part, _ := newTestApp(t)
	doc := api.NewDoc(part.ScriptHost())
	doc.Sketch.Rect(api.V(-10, -10, 0), api.V(10, 10, 0))
	doc.Sketch.Circle(api.V(0, 0, 0), 5)
	doc.Features.Extrude(3, "plate")
	path := filepath.Join(t.TempDir(), "plate.tlspr")
	if err := doc.File.Save(path); err != nil {
		t.Fatal(err)
	}

	ss, p := newTestApp(t)
	p.DialogResponses = []platform.Response{platform.ResponseOK}
	doc = api.NewDoc(ss.ScriptHost())
	for _, n := range []string{"a", "b", "c"} {
		if _, err := doc.Assembly.LinkAt(path, n); err != nil {
			t.Fatal(err)
		}
	}
	doc.Group("b").AsLink().Move(api.V(20, 0, 0))
	doc.Sketch.Anywhere3D()
	doc.Edit.Regen()
	pick := func() {
		for _, name := range []string{"a", "b"} {
			for i := range ss.SK.Entities {
				e := &ss.SK.Entities[i]
				if isRound(e) && ss.SK.Group(e.Group).Name == name {
					ss.GW.MakeSelectedEntity(e.H)
					break
				}
			}
		}
	}
	constraints, params := len(ss.SK.Constraints), len(ss.SK.Parameters)
	pick()
	ss.MenuMate(cmdMateScrew)
	if msg := dialogText(lastDialog(t, p)); !strings.Contains(msg, "Can't make the screw mate") ||
		!strings.Contains(msg, "make it with g004-b the active group") {
		t.Errorf("the message says %q", msg)
	}
	if len(ss.SK.Constraints) != constraints || len(ss.SK.Parameters) != params {
		t.Errorf("the mate refused left %d constraints and %d parameters, of %d and %d",
			len(ss.SK.Constraints), len(ss.SK.Parameters), constraints, params)
	}

	shown := len(p.DialogsShown)
	doc.Activate(doc.Group("b"))
	doc.Sketch.Anywhere3D()
	pick()
	ss.MenuMate(cmdMateScrew)
	if len(p.DialogsShown) != shown || len(ss.SK.Constraints) == constraints {
		t.Errorf("with b active: %d messages more, %d constraints", len(p.DialogsShown)-shown, len(ss.SK.Constraints))
	}
}
