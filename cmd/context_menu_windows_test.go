package cmd

import (
	"path/filepath"
	"testing"
)

func TestInstallRefusesTemporaryBuild(t *testing.T) {
	temp := t.TempDir()
	if err := checkInstallable(filepath.Join(temp, "go-build1", "exe", "kessler.exe"), temp); err == nil {
		t.Error("a temporary build was accepted, but the menu entry would break once it is deleted")
	}
	for _, exe := range []string{`C:\tools\kessler.exe`, temp + `-tools\kessler.exe`} {
		if err := checkInstallable(exe, temp); err != nil {
			t.Errorf("%s: %v", exe, err)
		}
	}
}
