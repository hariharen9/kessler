// Package taskdialog shows a native Windows dialog whose contents can change while it is open.
package taskdialog

// IDs Windows gives its own buttons. Custom button IDs start at 100.
const (
	ButtonCancel = 2
	ButtonClose  = 8
)

// Button is a custom push button.
type Button struct {
	ID   int
	Text string
}

// Progress selects the progress bar shown on a page.
type Progress int

const (
	NoProgress Progress = iota
	Marquee             // moving bar for work of unknown length
	Bar                 // 0 to 100 percent
)

// Page is one state of the dialog. Its callbacks run on the dialog's thread, so they must not block.
type Page struct {
	Heading  string
	Body     string
	Buttons  []Button
	Dismiss  int    // ButtonCancel or ButtonClose: always present and always the default button
	Checkbox string // empty hides the checkbox
	Checked  bool
	Progress Progress
	Warning  bool

	// OnButton returns true to keep the dialog open. Esc, Alt+F4 and the X arrive as ButtonCancel.
	OnButton func(id int) (stay bool)
	OnCheck  func(checked bool)
}
