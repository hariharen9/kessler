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
	// 'go run' and npx keep their copies in caches outside the temp folder.
	for _, exe := range []string{
		`C:\Users\me\AppData\Local\go-build\02\0f3a-d\kessler.exe`,
		`D:\tmp\go-build81096957\b001\exe\kessler.exe`,
		`C:\Users\me\AppData\Local\npm-cache\_npx\1a2b\node_modules\kessler\bin\kessler.exe`,
	} {
		if err := checkInstallable(exe, temp); err == nil {
			t.Errorf("%s is in a cache, but was accepted", exe)
		}
	}
	for _, exe := range []string{`C:\tools\kessler.exe`, temp + `-tools\kessler.exe`, `C:\go-builder\kessler.exe`} {
		if err := checkInstallable(exe, temp); err != nil {
			t.Errorf("%s: %v", exe, err)
		}
	}
}
