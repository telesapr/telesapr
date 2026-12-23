package export

import (
	"bytes"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A file written with StepUnmeasured is the file written without it, less
// the volume, area and centre: the same geometry, byte for byte.
func TestStepUnmeasured(t *testing.T) {
	t.Parallel()
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.GenerateAll()
	g := &sk.Groups[len(sk.Groups)-1]
	g.RunningShell = *slabShell(geom.Vector{Z: 1}, 1, 3, srf.Tol(0.05, 64))
	write := func(unmeasured bool) string {
		var warnings []string
		o := options(&warnings)
		o.StepUnmeasured = unmeasured
		var buf bytes.Buffer
		if err := WriteStep(&buf, sk, g, o); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	measured, bare := write(false), write(true)
	geometry, _, ok := strings.Cut(measured, "DERIVED_UNIT_ELEMENT")
	if !ok || !strings.Contains(measured, "'geometric validation property'") {
		t.Fatal("the measured file declares no volume")
	}
	geometry = geometry[:strings.LastIndex(geometry, "\n")+1]
	if !strings.HasPrefix(bare, geometry) {
		t.Error("the geometry differs")
	}
	if strings.Contains(bare, "geometric validation property") || strings.Contains(bare, "VOLUME_MEASURE") {
		t.Error("the unmeasured file declares a volume")
	}
}
