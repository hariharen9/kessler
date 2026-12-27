//go:build windows

package platform

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procSHFileOpW     = shell32.NewProc("SHFileOperationW")
)

const (
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

// shFileOpStructW matches the 64-bit Windows ABI for SHFILEOPSTRUCTW.
type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// MoveToTrash moves a file or directory to the Windows Recycle Bin natively
// via shell32.dll SHFileOperationW (no PowerShell subprocess overhead).
func MoveToTrash(absPath string) error {
	cleaned := filepath.Clean(absPath)
	utf16Path, err := syscall.UTF16FromString(cleaned)
	if err != nil {
		return fmt.Errorf("invalid path for recycle bin: %w", err)
	}
	// SHFileOperationW requires a double-null-terminated string list.
	utf16Path = append(utf16Path, 0)

	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &utf16Path[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofNoErrorUI | fofSilent,
	}

	ret, _, callErr := procSHFileOpW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(utf16Path)

	if ret != 0 {
		return fmt.Errorf("recycle bin error (code 0x%x): %v", ret, callErr)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("recycle bin operation aborted for %s", cleaned)
	}
	return nil
}
