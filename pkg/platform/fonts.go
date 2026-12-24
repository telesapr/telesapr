package platform

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// fontDirs are the usual font directories of an operating system: those
// of the system, then the user's own. home is the user's folder, or ""
// where there is none.
func fontDirs(goos string, getenv func(string) string, home string) []string {
	var dirs []string
	// add adds the folder elem below base, if there is a base.
	add := func(base string, elem ...string) {
		if base == "" {
			return
		}
		if d := filepath.Join(append([]string{base}, elem...)...); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	switch goos {
	case "windows":
		add(getenv("WINDIR"), "Fonts")
		// Where Windows puts a font installed for one user, which it does
		// unless asked to install it for all.
		add(getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts")
		add(home, "AppData", "Local", "Microsoft", "Windows", "Fonts")
	case "darwin":
		add("/System/Library/Fonts")
		add("/Library/Fonts")
		add(home, "Library", "Fonts")
	default:
		add("/usr/share/fonts")
		add("/usr/local/share/fonts")
		add(getenv("XDG_DATA_HOME"), "fonts")
		add(home, ".local", "share", "fonts")
		add(home, ".fonts")
	}
	return dirs
}

// SystemFontFiles lists the font files in the usual font directories, as
// the GTK build lists the ones fontconfig knows.
func SystemFontFiles() []string {
	home, _ := os.UserHomeDir() // "" where there is none
	var files []string
	for _, dir := range fontDirs(runtime.GOOS, os.Getenv, home) {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // an entry that can't be read is skipped, the walk goes on
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".ttf", ".otf", ".ttc", ".pfa", ".pfb", ".woff", ".woff2":
				files = append(files, path)
			}
			return nil
		})
	}
	return files
}
