package dxfread

import (
	"strings"
	"testing"
)

// Every byte decodes in every code page, first in a pair and last in
// the string: one that begins no character of the page, as 0xFF, gives
// the page's character for what can't be decoded.
func TestCodePagesDecodeEveryByte(t *testing.T) {
	t.Parallel()
	for _, page := range []string{"ANSI_932", "ANSI_936", "ANSI_949", "ANSI_950", "ANSI_1251", "ANSI_1252", "UTF-8"} {
		c := newCodec()
		c.setVersionString("AC1015")
		c.setCodePage(page)
		for b := range 256 {
			c.toUtf8(string([]byte{byte(b)}))
			c.toUtf8(string([]byte{'a', byte(b), 'b', 'c'}))
		}
	}
	for page, unknown := range map[string]rune{"ANSI_936": notFound936, "ANSI_949": notFound936, "ANSI_950": notFound936} {
		c := newCodec()
		c.setVersionString("AC1015")
		c.setCodePage(page)
		if got, want := c.toUtf8("a\xffbc"), "a"+string(unknown)+"c"; got != want {
			t.Errorf("%s: 0xFF decodes as %q, want %q", page, got, want)
		}
	}
	// A character of the page still decodes.
	c := newCodec()
	c.setVersionString("AC1015")
	c.setCodePage("ANSI_936")
	if got := c.toUtf8("\xd6\xd0"); !strings.Contains(got, "中") {
		t.Errorf("0xD6D0 in code page 936 decodes as %q", got)
	}
}
