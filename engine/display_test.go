package engine

import (
	"path/filepath"
	"testing"
)

func TestSmartProjectNameAndDisambiguation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Projects")

	projects := []Project{
		{
			Path:    filepath.Join(root, "Diskx", "src-tauri"),
			GitRoot: filepath.Join(root, "Diskx"),
			Type:    "Rust",
		},
		{
			Path:    filepath.Join(root, "stash-desktop", "src-tauri"),
			GitRoot: filepath.Join(root, "stash-desktop"),
			Type:    "Rust",
		},
		{
			Path:    filepath.Join(root, "fuelit", "android", "app"),
			GitRoot: filepath.Join(root, "fuelit"),
			Type:    "Java / JVM",
			Types:   []string{"Java / JVM", "Android"},
		},
		{
			Path: filepath.Join(root, "personal", "demo-app"),
			Type: "Node.js / JS Ecosystem",
		},
		{
			Path: filepath.Join(root, "work", "demo-app"),
			Type: "Node.js / JS Ecosystem",
		},
		{
			Path: filepath.Join(root, "ClipCraft", "frontend"),
			Type: "Node.js / JS Ecosystem",
		},
	}

	names := BuildDisplayNames(projects, []string{root})

	want := map[string]string{
		projects[0].Path: "Diskx/src-tauri",
		projects[1].Path: "stash-desktop/src-tauri",
		projects[2].Path: "fuelit/android/app",
		projects[3].Path: "personal/demo-app",
		projects[4].Path: "work/demo-app",
		projects[5].Path: "ClipCraft/frontend",
	}
	for path, expected := range want {
		if got := names[path]; got != expected {
			t.Errorf("display name for %s = %q, want %q", path, got, expected)
		}
	}

	if got := ShortEcosystem(projects[2]); got != "Java + Android" {
		t.Errorf("ShortEcosystem = %q, want %q", got, "Java + Android")
	}
	if got := ShortEcosystem(projects[3]); got != "Node.js" {
		t.Errorf("ShortEcosystem = %q, want %q", got, "Node.js")
	}
}
