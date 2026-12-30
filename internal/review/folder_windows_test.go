package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckFolder(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "users", "me")
	programs := filepath.Join(base, "Program Files")
	mkdir := func(parts ...string) string {
		dir := filepath.Join(parts...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	file := filepath.Join(mkdir(home, "code"), "notes.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(home, "code", "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, mkdir(programs, "Tool")).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
	sys := SystemFolders{Home: home, Protected: []string{programs, filepath.Join(home, "AppData")}}

	tests := []struct{ name, folder, want string }{
		{"drive root", `C:\`, refuseDrive},
		{"network share root", `\\server\share`, refuseDrive},
		{"home", home, refuseHome},
		{"home written with a trailing dot", home + `\.`, refuseHome},
		{"parent of home", filepath.Dir(home), refuseHome},
		{"AppData", mkdir(home, "AppData"), refuseSystem},
		{"inside AppData", mkdir(home, "AppData", "Local", "x"), refuseSystem},
		{"protected folder in other case", strings.ToUpper(programs), refuseSystem},
		{"junction to a protected folder", junction, refuseSystem},
		{"editor extensions", mkdir(home, ".vscode", "extensions"), refuseTools},
		{"cargo", mkdir(home, ".cargo"), refuseTools},
		{"node_modules", mkdir(home, "code", "app", "node_modules"), refuseNodeModules},
		{"inside node_modules", mkdir(home, "code", "app", "node_modules", "foo"), refuseNodeModules},
		{"missing", filepath.Join(home, "gone"), refuseMissing},
		{"file", file, refuseMissing},

		{"project", filepath.Join(home, "code", "app"), ""},
		{"project with a trailing dot", filepath.Join(home, "code", "app") + `\.`, ""},
		{"dot-folder outside home", mkdir(home, "code", ".config-app"), ""},
		{"similar name", mkdir(home, "node_modules_old"), ""},
		{"sibling of a protected folder", mkdir(base, "Program Files Backup"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckFolder(tt.folder, sys); got != tt.want {
				t.Errorf("CheckFolder(%q) = %q, want %q", tt.folder, got, tt.want)
			}
		})
	}
}

func TestFoldersCoversThisMachine(t *testing.T) {
	sys := Folders()
	for _, folder := range []string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramData"), os.Getenv("LOCALAPPDATA")} {
		if got := CheckFolder(folder, sys); got != refuseSystem {
			t.Errorf("CheckFolder(%q) = %q, want it refused as a system folder", folder, got)
		}
	}
	if got := CheckFolder(os.Getenv("USERPROFILE"), sys); got != refuseHome {
		t.Errorf("home: %q", got)
	}
}

// Some people move their profile to another drive and leave a junction behind.
func TestCheckFolderWhenHomeIsAJunction(t *testing.T) {
	base := t.TempDir()
	realHome := filepath.Join(base, "D", "me")
	for _, dir := range []string{".vscode", "AppData", "code"} {
		if err := os.MkdirAll(filepath.Join(realHome, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(base, "me")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", home, realHome).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
	sys := SystemFolders{Home: home, Protected: []string{filepath.Join(home, "AppData")}}

	for _, root := range []string{home, realHome} {
		for dir, want := range map[string]string{"": refuseHome, ".vscode": refuseTools, "AppData": refuseSystem, "code": ""} {
			if got := CheckFolder(filepath.Join(root, dir), sys); got != want {
				t.Errorf("CheckFolder(%q) = %q, want %q", filepath.Join(root, dir), got, want)
			}
		}
	}
}
