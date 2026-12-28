package ui

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
)

// TestTextWindowPlacedAtFirstStart checks that the property browser
// starts beside the graphics window, and where it was left after that.
func TestTextWindowPlacedAtFirstStart(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	fresh := platform.NewMemorySettings()
	ss.Settings = fresh
	ss.placeTextWindow()
	if x := fresh.ThawInt("TextWindow_Left", 0); x < graphicsWindowWidth {
		t.Errorf("the property browser starts at %d, over the graphics window", x)
	}
	for _, key := range []string{"TextWindow_Left", "GraphicsWindow_Left"} {
		saved := platform.NewMemorySettings()
		saved.FreezeInt(key, 5)
		ss.Settings = saved
		ss.placeTextWindow()
		if x := saved.ThawInt("TextWindow_Left", 5); x != 5 {
			t.Errorf("with %s saved the property browser moved to %d", key, x)
		}
	}
}
