package ui

import (
	"strings"
	"testing"
)

// TestFindPreference types a word: the settings that have it are shown,
// under their sections' names, whatever is folded, and [show all] brings
// the sections back.
func TestFindPreference(t *testing.T) {
	t.Parallel()
	r := newUIScriptRunner(t)
	do := func(line string) {
		t.Helper()
		r.step(line)
		r.settle()
	}
	do("menu Edit|Preferences...")
	if shows(r.ss, "use turntable mouse navigation") || !shows(r.ss, "mouse and view") {
		t.Error("the sections are not folded to begin with")
	}
	do("click-tw [find a setting]")
	// Listed as it is typed, before Enter.
	do("type tolera")
	if !shows(r.ss, "chord tolerance (in percents)") || shows(r.ss, "use camera mouse navigation") {
		t.Error("the settings are not listed as the word is typed")
	}
	do("edit Turntable")
	for text, want := range map[string]bool{
		"use turntable mouse navigation":              true,
		"turntable navigation keeps Y upright, not Z": true,
		"mouse and view":                              true,
		"draw with OpenGL":                            false,
		"g-code":                                      false,
	} {
		if shows(r.ss, text) != want {
			t.Errorf("with turntable typed, %q shown: %v", text, !want)
		}
	}
	was := r.ss.TurntableNav
	do("click-tw use turntable mouse navigation")
	if r.ss.TurntableNav == was {
		t.Error("the setting found can't be changed")
	}
	do("click-tw [change]")
	do("edit zebra")
	if !shows(r.ss, "no setting has that in its name") {
		t.Error("nothing found is not said")
	}
	do("click-tw [show all]")
	if !shows(r.ss, "g-code") {
		t.Error("[show all] doesn't bring the sections back")
	}
}

// TestPreferencesAreFound checks that every setting is found by the words
// its row shows first, and has a section with a title.
func TestPreferencesAreFound(t *testing.T) {
	t.Parallel()
	ss, _ := newTestApp(t)
	tw := ss.TW
	seen := map[prefSection]bool{}
	for _, row := range tw.preferences() {
		seen[row.section] = true
		if row.words == "" || strings.Contains(row.words, "%!") {
			t.Errorf("a row of %q has the words %q", prefTitles[row.section], row.words)
		}
	}
	for s := range numPrefSections {
		if !seen[s] || prefTitles[s] == "" {
			t.Errorf("section %d, %q, has no rows", s, prefTitles[s])
		}
	}
}
