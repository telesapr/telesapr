package platform

// TextClipboard is a Platform that reaches the system's clipboard, which
// carries what is copied to windows that share no files with this one: a
// browser page's, to another browser. A platform whose windows are
// programs on one computer, which share a file (DefaultClipboardFile),
// doesn't implement it.
type TextClipboard interface {
	// WriteClipboard puts text on the clipboard, if the system lets it.
	WriteClipboard(text string)
	// ReadClipboard is the text on the clipboard, "" if there is none or
	// the system doesn't let it be read. The system may ask the user
	// about it only if ask is set. It is called on the loop's goroutine,
	// which it keeps until there is an answer, as a modal dialog does.
	ReadClipboard(ask bool) string
}
