package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The rules may hold a danger zone, so carrying on without them could delete what they protect.
func TestUnreadableRulesFileIsAnError(t *testing.T) {
	for _, name := range []string{"rules.yaml", "community-rules.yaml"} {
		t.Run(name, func(t *testing.T) {
			appData := t.TempDir()
			t.Setenv("APPDATA", appData)
			t.Setenv("USERPROFILE", appData)
			if err := loadSettings(rootCmd); err != nil {
				t.Fatalf("without any settings files: %v", err)
			}

			path := filepath.Join(appData, "kessler", name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("danger_zone: [node_modules]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := windows.UTF16PtrFromString(path)
			if err != nil {
				t.Fatal(err)
			}
			// Opened without sharing, as a program that locks the file does.
			h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(h)

			if err := loadSettings(rootCmd); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("error = %v, want one naming %s", err, name)
			}
		})
	}
}
