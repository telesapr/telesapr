//go:build js && wasm

package web

import (
	"syscall/js"

	"github.com/telesapr/telesapr/pkg/platform"
)

var _ platform.TextClipboard = (*Platform)(nil)

// WriteClipboard puts text on the system's clipboard. A browser lets a
// page do that after a click or a key; where it doesn't, nothing is said,
// since the browser's other tabs have what was copied anyway.
func (p *Platform) WriteClipboard(text string) { p.w.Call("writeClipboard", text) }

// ReadClipboard is the text on the system's clipboard: what came with the
// paste key being handled, or else what the browser gives when asked.
func (p *Platform) ReadClipboard(ask bool) string {
	if p.pasted != nil {
		return *p.pasted
	}
	var text string
	var fns funcSet
	defer fns.release()
	p.runModal(func(end func(func())) {
		p.w.Call("readClipboard", ask, fns.add(func(a []js.Value) any {
			s := a[0].String()
			end(func() { text = s })
			return nil
		}))
	})
	return text
}
