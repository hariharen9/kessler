package platform

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procAllocConsole = kernel32.NewProc("AllocConsole")
	procFreeConsole  = kernel32.NewProc("FreeConsole")
)

// HideWindow stops a console program from opening a window when Kessler has no console itself.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// HasConsole reports whether this process is attached to a console.
func HasConsole() bool {
	cp, err := windows.GetConsoleCP()
	return err == nil && cp != 0
}

// HasOutput reports whether standard output leads anywhere: a console, a file or a pipe.
func HasOutput() bool {
	h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if err != nil || h == 0 || h == windows.InvalidHandle {
		return false
	}
	kind, err := windows.GetFileType(h)
	return err == nil && kind != windows.FILE_TYPE_UNKNOWN
}

// CloseConsole detaches from the console, closing its window if nothing else uses it.
func CloseConsole() { _, _, _ = procFreeConsole.Call() }

// OpenConsole opens a console window and points the standard streams at it.
func OpenConsole() error {
	if !HasConsole() {
		if ok, _, err := procAllocConsole.Call(); ok == 0 {
			return err
		}
	}
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	os.Stdin, os.Stdout, os.Stderr = in, out, out

	// Terminal libraries ask Windows for these handles instead of using os.Stdin and os.Stdout.
	for id, f := range map[uint32]*os.File{
		windows.STD_INPUT_HANDLE:  in,
		windows.STD_OUTPUT_HANDLE: out,
		windows.STD_ERROR_HANDLE:  out,
	} {
		if err := windows.SetStdHandle(id, windows.Handle(f.Fd())); err != nil {
			return err
		}
	}
	return nil
}

// DashboardCommand starts the dashboard on folder in its own console window.
func DashboardCommand(exe, folder string) *exec.Cmd {
	cmd := exec.Command(exe, "--new-console", "--", folder)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	return cmd
}
