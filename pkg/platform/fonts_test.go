package platform

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestFontDirs: each system's own folders and the user's are looked in,
// on Windows the one a font installed for one user is put in, and none
// twice.
func TestFontDirs(t *testing.T) {
	t.Parallel()
	perUser := filepath.Join("/u", "AppData", "Local", "Microsoft", "Windows", "Fonts")
	for _, c := range []struct {
		goos string
		env  map[string]string
		home string
		want []string
	}{
		{"windows", map[string]string{"WINDIR": "/win", "LOCALAPPDATA": "/u/AppData/Local"}, "/u", []string{"/win/Fonts", perUser}},
		{"windows", map[string]string{"WINDIR": "/win"}, "/u", []string{"/win/Fonts", perUser}},
		{"windows", nil, "", nil},
		{"darwin", nil, "/u", []string{"/System/Library/Fonts", "/Library/Fonts", "/u/Library/Fonts"}},
		{"linux", map[string]string{"XDG_DATA_HOME": "/u/.local/share"}, "/u", []string{"/usr/share/fonts", "/usr/local/share/fonts", "/u/.local/share/fonts", "/u/.fonts"}},
	} {
		for i := range c.want {
			c.want[i] = filepath.FromSlash(c.want[i])
		}
		if got := fontDirs(c.goos, func(k string) string { return c.env[k] }, c.home); !slices.Equal(got, c.want) {
			t.Errorf("%s with %v: %q, want %q", c.goos, c.env, got, c.want)
		}
	}
}
