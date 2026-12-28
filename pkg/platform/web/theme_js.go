//go:build js && wasm

package web

import "syscall/js"

// darkClass is what web.css knows the dark look by, on the page's root.
const darkClass = "t-dark"

// SetDark gives the page the dark look or the light one.
func (p *Platform) SetDark(dark bool) {
	js.Global().Get("document").Get("documentElement").Get("classList").Call("toggle", darkClass, dark)
}

// desktopLight is the browser's match of a page that is asked to be light.
func desktopLight() js.Value {
	return js.Global().Call("matchMedia", "(prefers-color-scheme: light)")
}

// DesktopDark reports whether the browser asks for a dark page.
func (p *Platform) DesktopDark() bool { return !desktopLight().Get("matches").Bool() }

// OnDesktopTheme has changed run on the event loop when the browser asks
// for the other look.
func (p *Platform) OnDesktopTheme(changed func()) {
	// Kept, since a browser may drop a query nothing holds, and its
	// listener with it.
	p.desktop = desktopLight()
	p.desktop.Call("addEventListener", "change", p.fn(func([]js.Value) any {
		p.PostToLoop(changed)
		return nil
	}))
}
