package taskdialog

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const windowTitle = "Kessler"

// pageWidth is in dialog units. It fits the review page's checkbox and buttons on one row, and
// every page uses it so the window does not jump between pages.
const pageWidth = 280

var (
	procTaskDialogIndirect = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	procSendMessage        = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
)

const (
	flagAllowCancel = 0x0008
	flagChecked     = 0x0100
	flagProgressBar = 0x0200
	flagMarquee     = 0x0400
	flagTimer       = 0x0800

	commonCancel = 0x0008
	commonClose  = 0x0020

	iconWarning = 0xFFFF

	notifyCreated   = 0
	notifyNavigated = 1
	notifyButton    = 2
	notifyTimer     = 4
	notifyDestroyed = 5
	notifyCheckbox  = 8

	msgNavigatePage   = 0x0400 + 101
	msgSetBarPosition = 0x0400 + 106
	msgSetBarMarquee  = 0x0400 + 107
	msgSetText        = 0x0400 + 108
	textBody          = 0
)

// config is a TASKDIALOGCONFIG. commctrl.h packs that struct to one byte, which leaves pointers
// unaligned and rules out a Go struct, so its fields are written into a byte buffer instead.
type config struct {
	buf     []byte
	buttons []byte
	texts   [][]uint16
	pins    runtime.Pinner // the garbage collector cannot see pointers stored in a byte buffer
}

func encodeConfig(p Page, callback uintptr) *config {
	c := &config{buf: make([]byte, 160)}
	c.pins.Pin(&c.buf[0])

	flags := uint32(flagAllowCancel | flagTimer)
	if p.Checked {
		flags |= flagChecked
	}
	switch p.Progress {
	case Marquee:
		flags |= flagMarquee
	case Bar:
		flags |= flagProgressBar
	}
	common := uint32(commonCancel)
	if p.Dismiss == ButtonClose {
		common = commonClose
	}

	c.putUint32(0, uint32(len(c.buf)))
	c.putUint32(20, flags)
	c.putUint32(24, common)
	c.putText(c.buf[28:], windowTitle)
	if p.Warning {
		c.putPointer(c.buf[36:], iconWarning)
	}
	c.putText(c.buf[44:], p.Heading)
	c.putText(c.buf[52:], p.Body)
	if len(p.Buttons) > 0 {
		const size = 12
		c.buttons = make([]byte, size*len(p.Buttons))
		c.pins.Pin(&c.buttons[0])
		for i, b := range p.Buttons {
			entry := c.buttons[i*size:]
			binary.LittleEndian.PutUint32(entry, uint32(b.ID))
			c.putText(entry[4:], b.Text)
		}
		c.putUint32(60, uint32(len(p.Buttons)))
		c.putPointer(c.buf[64:], uintptr(unsafe.Pointer(&c.buttons[0])))
	}
	c.putUint32(72, uint32(p.Dismiss))
	if p.Checkbox != "" {
		c.putText(c.buf[92:], p.Checkbox)
	}
	c.putPointer(c.buf[140:], callback)
	c.putUint32(156, pageWidth)
	return c
}

func (c *config) putUint32(off int, v uint32) { binary.LittleEndian.PutUint32(c.buf[off:], v) }

func (c *config) putPointer(dst []byte, p uintptr) { binary.LittleEndian.PutUint64(dst, uint64(p)) }

func (c *config) putText(dst []byte, s string) {
	text := utf16Text(s)
	c.pins.Pin(&text[0])
	c.texts = append(c.texts, text)
	c.putPointer(dst, uintptr(unsafe.Pointer(&text[0])))
}

func (c *config) release() { c.pins.Unpin() }

func utf16Text(s string) []uint16 {
	text, _ := windows.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	return text
}

type progressUpdate struct {
	percent int
	text    string
}

// Dialog is a single window that moves between pages.
type Dialog struct {
	hwnd atomic.Uintptr

	mu       sync.Mutex
	nextPage *Page
	progress *progressUpdate

	// Used only on the dialog's thread.
	page      Page
	configs   []*config
	switching bool // Windows has been given a new page and is not showing it yet
}

// New creates a dialog. Nothing is shown until Run.
func New() *Dialog { return &Dialog{} }

// Show replaces the page. It is safe to call from any goroutine, also before the window exists.
func (d *Dialog) Show(p Page) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.nextPage = &p
	d.progress = nil
}

// Progress moves the bar and replaces the body text. It is safe to call from any goroutine.
func (d *Dialog) Progress(percent int, text string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.progress = &progressUpdate{percent, text}
}

// Handle returns the window handle, or 0 while there is no window.
func (d *Dialog) Handle() uintptr { return d.hwnd.Load() }

var (
	current      atomic.Pointer[Dialog] // the dialog that is open; only one can be
	callbackOnce sync.Once
	callbackAddr uintptr
)

// Run shows the dialog and blocks until it closes.
func (d *Dialog) Run(first Page) error {
	if err := procTaskDialogIndirect.Find(); err != nil {
		return fmt.Errorf("this build cannot show dialogs: %w", err)
	}
	if !current.CompareAndSwap(nil, d) {
		return fmt.Errorf("a dialog is already open")
	}
	defer current.Store(nil)

	// A window belongs to the thread that created it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	callbackOnce.Do(func() { callbackAddr = windows.NewCallback(dialogCallback) })

	defer func() {
		for _, c := range d.configs {
			c.release()
		}
		d.configs = nil
	}()

	var button, checked int32
	hr, _, _ := procTaskDialogIndirect.Call(
		d.load(first),
		uintptr(unsafe.Pointer(&button)),
		0,
		uintptr(unsafe.Pointer(&checked)),
	)
	if int32(hr) != 0 {
		return fmt.Errorf("could not show the dialog (code %#x)", uint32(hr))
	}
	return nil
}

// load makes p the current page and returns the address of its config, valid until Run returns.
func (d *Dialog) load(p Page) uintptr {
	c := encodeConfig(p, callbackAddr)
	d.page = p
	d.configs = append(d.configs, c)
	return uintptr(unsafe.Pointer(&c.buf[0]))
}

func dialogCallback(hwnd, msg, wParam, lParam, data uintptr) uintptr {
	if d := current.Load(); d != nil {
		return d.handle(hwnd, uint32(msg), wParam)
	}
	return 0
}

func (d *Dialog) handle(hwnd uintptr, msg uint32, wParam uintptr) uintptr {
	switch msg {
	case notifyCreated, notifyNavigated:
		d.hwnd.Store(hwnd)
		d.switching = false
		if d.page.Progress == Marquee {
			send(hwnd, msgSetBarMarquee, 1, 0)
		}
	case notifyTimer:
		d.applyUpdates(hwnd)
	case notifyCheckbox:
		if d.page.OnCheck != nil {
			d.page.OnCheck(wParam != 0)
		}
	case notifyButton:
		if d.page.OnButton != nil && d.page.OnButton(int(wParam)) {
			return 1
		}
	case notifyDestroyed:
		d.hwnd.Store(0)
	}
	return 0
}

// applyUpdates runs on the dialog's timer, which keeps every window call on the dialog's thread.
func (d *Dialog) applyUpdates(hwnd uintptr) {
	page, progress := d.takeUpdates()
	if page != nil {
		send(hwnd, msgNavigatePage, 0, d.load(*page))
	}
	if progress != nil {
		text := utf16Text(progress.text)
		send(hwnd, msgSetBarPosition, uintptr(progress.percent), 0)
		send(hwnd, msgSetText, textBody, uintptr(unsafe.Pointer(&text[0])))
		runtime.KeepAlive(text)
	}
}

// takeUpdates returns either the next page or the latest progress. Changing a page while Windows
// is still switching to it leaves the window half resized, so progress waits for the switch.
func (d *Dialog) takeUpdates() (page *Page, progress *progressUpdate) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.switching {
		return nil, nil
	}
	if page = d.nextPage; page != nil {
		d.nextPage, d.switching = nil, true
		return page, nil
	}
	progress, d.progress = d.progress, nil
	return nil, progress
}

func send(hwnd uintptr, msg uint32, wParam, lParam uintptr) {
	_, _, _ = procSendMessage.Call(hwnd, uintptr(msg), wParam, lParam)
}
