// Package platform is the abstraction of platform-dependent GUI
// functionality the user interface is written against: windows with an
// editor overlay and a scrollbar, menus, timers, settings, and message
// and file dialogs. It ports platform/gui.h and gui.cpp; backends are
// pkg/platform/headless and pkg/platform/takigo.
package platform

import (
	"fmt"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/render"
)

// MouseEventType is what a mouse event reports.
type MouseEventType int

const (
	MouseMotion MouseEventType = iota
	MousePress
	MouseDblPress
	MouseRelease
	MouseScrollVert
	MouseLeave
)

// MouseButton is a mouse button.
type MouseButton int

const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
)

// MouseEvent is a mouse input event; X and Y are in the window's
// content, y down. Button is set for motion, press and release;
// ScrollDelta for scrolling, positive up.
type MouseEvent struct {
	Type        MouseEventType
	X, Y        float64
	ShiftDown   bool
	ControlDown bool
	Button      MouseButton
	ScrollDelta float64
}

// KeyboardEventType is a key's press or release.
type KeyboardEventType int

const (
	KeyPress KeyboardEventType = iota
	KeyRelease
)

// KeyKind says whether a key is a character, a function key, an arrow
// key, or Page Up or Page Down.
type KeyKind int

const (
	KeyCharacter KeyKind = iota
	KeyFunction
	KeyArrow
	KeyPage
)

// The arrow keys, KeyArrow's Num.
const (
	ArrowLeft = iota + 1
	ArrowRight
	ArrowUp
	ArrowDown
)

// Page Up and Page Down, KeyPage's Num.
const (
	PageUp = iota + 1
	PageDown
)

// KeyboardEvent is a keyboard input event: Chr for a character, Num for
// function key F<Num>, for an arrow key (ArrowLeft to ArrowDown), and
// for PageUp and PageDown.
type KeyboardEvent struct {
	Type        KeyboardEventType
	Key         KeyKind
	Chr         rune
	Num         int
	ShiftDown   bool
	ControlDown bool
}

// Equals compares two events as accelerators do.
func (k KeyboardEvent) Equals(o KeyboardEvent) bool {
	return k.Type == o.Type && k.Key == o.Key &&
		k.ShiftDown == o.ShiftDown && k.ControlDown == o.ControlDown &&
		((k.Key == KeyCharacter && k.Chr == o.Chr) ||
			(k.Key != KeyCharacter && k.Num == o.Num))
}

// AcceleratorDescription is the accelerator's label for a menu, like
// "Ctrl+Shift+S".
func AcceleratorDescription(accel KeyboardEvent) string {
	var b strings.Builder
	if accel.ControlDown {
		b.WriteString("Ctrl+")
	}
	if accel.ShiftDown {
		b.WriteString("Shift+")
	}
	switch accel.Key {
	case KeyFunction:
		fmt.Fprintf(&b, "F%d", accel.Num)
	case KeyPage:
		b.WriteString(map[int]string{PageUp: "PgUp", PageDown: "PgDn"}[accel.Num])
	case KeyCharacter:
		switch {
		case accel.Chr == '\t':
			b.WriteString("Tab")
		case accel.Chr == ' ':
			b.WriteString("Space")
		case accel.Chr == '\x1b':
			b.WriteString("Esc")
		case accel.Chr == '\x7f':
			b.WriteString("Del")
		case accel.Chr != 0:
			c := byte(accel.Chr & 0xff)
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Timer is a single-shot timer.
type Timer interface {
	// SetOnTimeout sets what runs when the timer fires.
	SetOnTimeout(fn func())
	// RunAfter (re)starts the timer.
	RunAfter(ms int)
	RunAfterNextFrame()
	RunAfterProcessingEvents()
}

// Indicator is a menu item's check or radio mark.
type Indicator int

const (
	IndicatorNone Indicator = iota
	IndicatorCheckMark
	IndicatorRadioMark
)

// MenuItem is a menu entry.
type MenuItem interface {
	SetAccelerator(accel KeyboardEvent)
	SetIndicator(Indicator)
	SetEnabled(bool)
	SetActive(bool)
}

// Menu is a menu or submenu. A label's '&' marks the mnemonic when
// mnemonics is set.
type Menu interface {
	AddItem(label string, onTrigger func(), mnemonics bool) MenuItem
	AddSubMenu(label string) Menu
	AddSeparator()
	// PopUp shows the menu at the pointer and returns when it is
	// dismissed, after running the chosen item's trigger.
	PopUp()
	Clear()
}

// MenuBar is a window's menu bar.
type MenuBar interface {
	AddSubMenu(label string) Menu
	Clear()
}

// WindowKind is a toplevel window or a tool window that stays with its
// parent.
type WindowKind int

const (
	WindowToplevel WindowKind = iota
	WindowTool
)

// Cursor is a mouse cursor shape.
type Cursor int

const (
	CursorPointer Cursor = iota
	CursorHand
)

// WindowEvents are the callbacks a window makes into the application.
// Unset ones are ignored.
type WindowEvents struct {
	OnClose         func()
	OnFullScreen    func(bool)
	OnMouseEvent    func(MouseEvent) bool
	OnKeyboardEvent func(KeyboardEvent) bool
	// OnEditing reports the editor's text as it is typed, and
	// OnEditingDone the text Enter was pressed on.
	OnEditing     func(string)
	OnEditingDone func(string)
	// OnEditingTab is Tab in the editor with its text, back with Shift.
	OnEditingTab        func(text string, back bool)
	OnScrollbarAdjusted func(float64)
	OnContextLost       func()
	// OnRender draws the window's content: the application renders a
	// frame and hands it to PresentFrame.
	OnRender func()
}

// Window is a top-level window with a drawing area, an editor overlay
// and a vertical scrollbar.
type Window interface {
	Events() *WindowEvents

	// PixelDensity is the physical DPI; GetDevicePixelRatio the size
	// of a logical pixel in physical ones.
	PixelDensity() float64
	DevicePixelRatio() float64
	DeviceFontScale() float64

	IsVisible() bool
	SetVisible(bool)
	Focus()

	IsFullScreen() bool
	SetFullScreen(bool)

	SetTitle(string)
	// SetTitleForFilename sets a title for the file where the platform
	// shows files specially; false if it doesn't.
	SetTitleForFilename(path string) bool

	SetMenuBar(MenuBar)

	// ContentSize is the drawing area's size in logical pixels.
	ContentSize() (width, height float64)
	SetMinContentSize(width, height float64)

	FreezePosition(s core.Settings, key string)
	ThawPosition(s core.Settings, key string)

	SetCursor(Cursor)
	// SetTooltip shows text while the pointer is in the given
	// rectangle; empty text hides it.
	SetTooltip(text string, x, y, width, height float64)

	IsEditorVisible() bool
	ShowEditor(x, y, fontHeight, minWidth float64, isMonospace bool, text string)
	HideEditor()

	SetScrollbarVisible(bool)
	ConfigureScrollbar(lo, hi, pageSize float64)
	ScrollbarPosition() float64
	SetScrollbarPosition(pos float64)

	// Invalidate asks for OnRender to be called soon.
	Invalidate()
	// CreateRenderer returns a renderer that draws the window's
	// content: with useGL, OpenGL where the platform has it, else the
	// software renderer. A renderer made earlier for the window must
	// not be used after.
	CreateRenderer(useGL bool) render.ViewportCanvas
	// PresentFrame shows the frame canvas, which CreateRenderer made,
	// has just finished: of the content size times the device pixel
	// ratio. The frame stays on screen until the next one.
	PresentFrame(canvas render.ViewportCanvas)
}

// Docker is a toplevel Window that can hold a tool window as a panel at
// its right, past a divider the user drags. A platform whose windows are
// not Dockers has one place for a tool window and offers no other.
type Docker interface {
	// SetDocked docks tool in the window, or with false floats it in a
	// window of its own, as CreateWindow made it. The tool window stays
	// the same Window: it is shown or hidden as it was, and an open editor
	// keeps its text. Its renderer does not survive: make it anew with
	// CreateRenderer.
	//
	// A docked window has no title and no place of its own on the screen:
	// its FreezePosition and ThawPosition keep the panel's width, apart
	// from the place it floats at.
	SetDocked(tool Window, docked bool)
}

// DialogType is a message dialog's icon.
type DialogType int

const (
	DialogInformation DialogType = iota
	DialogQuestion
	DialogWarning
	DialogError
)

// Response is the button a dialog was closed with.
type Response int

const (
	ResponseNone Response = iota
	ResponseOK
	ResponseYes
	ResponseNo
	ResponseCancel
)

// MessageDialog asks for one choice out of several.
type MessageDialog interface {
	SetType(DialogType)
	SetTitle(string)
	SetMessage(string)
	SetDescription(string)
	AddButton(label string, response Response, isDefault bool)
	RunModal() Response
}

// FormValues are the values a FormDialog was closed with, by field key:
// a choice's value is the index of the choice taken, a check's "1" or
// "0", an entry's its text.
type FormValues map[string]string

// FormDialog asks for a few settings together in a popup window. The
// fields go in the order they are added; a "&" in a label marks its
// mnemonic.
type FormDialog interface {
	SetTitle(string)
	// SetButtons labels the button that accepts the form and the one
	// that cancels it.
	SetButtons(accept, cancel string)
	// AddChoice adds a row of radio buttons, one per choice, with
	// choices[selected] taken.
	AddChoice(key, label string, choices []string, selected int)
	// AddEntry adds a line of text. A hint, when set, is shown after it.
	AddEntry(key, label, text, hint string)
	// AddCheck adds a check box.
	AddCheck(key, label string, on bool)
	// OnChange sets what is called when the user changes a field, with
	// its key and new value; the values it returns, by key, are put
	// into other fields (the call is not repeated for those).
	OnChange(func(key, value string) FormValues)
	// RunModal shows the form and returns the values of all fields, and
	// whether the accept button was pressed.
	RunModal() (FormValues, bool)
}

// FileFilter is a named set of file extensions.
type FileFilter struct {
	Name       string
	Extensions []string
}

// FileDialog asks for a file to open or save.
type FileDialog interface {
	SetTitle(string)
	// SetCurrentName sets the file name, without its folder.
	SetCurrentName(string)
	Filename() string
	SetFilename(string)
	// SuggestFilename sets the folder and name, with the extension of
	// the first filter.
	SuggestFilename(string)
	AddFilter(FileFilter)
	AddFilters([]FileFilter)
	FreezeChoices(s core.Settings, key string)
	ThawChoices(s core.Settings, key string)
	RunModal() bool
}

// Platform creates the platform's objects and runs its event loop.
type Platform interface {
	Settings() core.Settings
	CreateTimer() Timer
	CreateMenu() Menu
	// MainMenu returns the menu bar; unique is true on
	// platforms with one application-wide menu bar.
	MainMenu() (bar MenuBar, unique bool)
	CreateWindow(kind WindowKind, parent Window) Window
	CreateMessageDialog(parent Window) MessageDialog
	CreateFormDialog(parent Window) FormDialog
	CreateOpenFileDialog(parent Window) FileDialog
	CreateSaveFileDialog(parent Window) FileDialog

	FontFiles() []string
	OpenInBrowser(url string)

	// Run runs the event loop until Exit.
	Run()
	Exit()
}
