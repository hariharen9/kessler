package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

// Windows only offers TaskDialogIndirect to programs whose manifest asks for version 6 of the
// common controls, so finding it proves the embedded manifest is present and active.
func TestManifestEnablesTaskDialog(t *testing.T) {
	proc := windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	if err := proc.Find(); err != nil {
		t.Fatalf("manifest is not active: %v", err)
	}
}
