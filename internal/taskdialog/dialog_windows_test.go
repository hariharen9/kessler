package taskdialog

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (c *config) u32(off int) uint32 { return binary.LittleEndian.Uint32(c.buf[off:]) }

func (c *config) str(off int) string {
	addr := uintptr(binary.LittleEndian.Uint64(c.buf[off:]))
	for _, text := range c.texts {
		if uintptr(unsafe.Pointer(&text[0])) == addr {
			return windows.UTF16ToString(text)
		}
	}
	return "(no text)"
}

func TestConfigLayout(t *testing.T) {
	page := Page{
		Heading:  "Clean 1.4 GB from \"ü 文\"?",
		Body:     "node_modules",
		Buttons:  []Button{{ID: 101, Text: "Move to Recycle Bin"}, {ID: 102, Text: "Details"}},
		Dismiss:  ButtonCancel,
		Checkbox: "Include builds and binaries (deep)",
		Checked:  true,
	}
	c := encodeConfig(page, 0x1234)
	defer c.release()

	if len(c.buf) != 160 || c.u32(0) != 160 {
		t.Fatalf("size = %d, cbSize = %d, want 160", len(c.buf), c.u32(0))
	}
	if got := c.u32(72); got != ButtonCancel {
		t.Errorf("default button = %d, want Cancel", got)
	}
	if got := c.u32(60); got != 2 {
		t.Errorf("button count = %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint64(c.buf[140:]); got != 0x1234 {
		t.Errorf("callback = %#x", got)
	}
	for off, want := range map[int]string{28: "Kessler", 44: page.Heading, 52: page.Body, 92: page.Checkbox} {
		if got := c.str(off); got != want {
			t.Errorf("text at %d = %q, want %q", off, got, want)
		}
	}
	if c.u32(20)&flagChecked == 0 {
		t.Error("checked flag missing")
	}
	if got := binary.LittleEndian.Uint32(c.buttons[12:]); got != 102 {
		t.Errorf("second button id = %d, want 102", got)
	}
}

func TestConfigHidesCheckboxAndDefaultsToClose(t *testing.T) {
	c := encodeConfig(Page{Heading: "Done", Dismiss: ButtonClose}, 0)
	defer c.release()
	if got := binary.LittleEndian.Uint64(c.buf[92:]); got != 0 {
		t.Errorf("checkbox text = %#x, want none", got)
	}
	if got := c.u32(72); got != ButtonClose {
		t.Errorf("default button = %d, want Close", got)
	}
}

// Text or bar changes sent while Windows is still switching pages leave the window half resized.
func TestProgressWaitsForThePageSwitch(t *testing.T) {
	d := New()
	d.Show(Page{Heading: "Cleaning…"})
	d.Progress(10, "Moving a")

	page, progress := d.takeUpdates()
	if page == nil || progress != nil {
		t.Fatalf("first tick: page %v, progress %v, want only the page", page, progress)
	}
	if page, progress = d.takeUpdates(); page != nil || progress != nil {
		t.Fatalf("before Windows has switched: page %v, progress %v, want nothing", page, progress)
	}
	d.handle(0, notifyNavigated, 0)
	if _, progress = d.takeUpdates(); progress == nil || progress.text != "Moving a" {
		t.Fatalf("after the switch: progress %v, want the held update", progress)
	}
}

func TestEveryPageHasTheSameWidth(t *testing.T) {
	c := encodeConfig(Page{Heading: "Done"}, 0)
	defer c.release()
	if got := c.u32(156); got != pageWidth {
		t.Errorf("width = %d, want %d", got, pageWidth)
	}
}
