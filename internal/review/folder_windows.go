package review

import (
	"os"
	"path/filepath"
)

// Folders returns this machine's system folders.
func Folders() SystemFolders {
	sys := SystemFolders{}
	for _, name := range []string{
		"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData", "APPDATA", "LOCALAPPDATA",
	} {
		if dir := os.Getenv(name); dir != "" {
			sys.Protected = append(sys.Protected, dir)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		sys.Home = home
		sys.Protected = append(sys.Protected, filepath.Join(home, "AppData"))
	}
	return sys
}
