package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProcessSnapshotInPathBoundaryAware(t *testing.T) {
	base := t.TempDir()
	appDir := filepath.Join(base, "app")
	app2Dir := filepath.Join(base, "app-2")
	subDir := filepath.Join(appDir, "packages", "web")

	snap := NewProcessSnapshotFromList([]ActiveProcess{
		{PID: 999001, Name: "node", CWD: appDir},
		{PID: 999002, Name: "cargo", CWD: subDir},
		{PID: 999003, Name: "vite", CWD: app2Dir},
		{PID: int32(os.Getpid()), Name: "self", CWD: appDir},
	})

	matches := snap.InPath(appDir)
	if len(matches) != 2 {
		t.Fatalf("expected 2 processes in %s (excluding self and app-2), got %d: %+v", appDir, len(matches), matches)
	}
	for _, m := range matches {
		if m.PID == 999003 {
			t.Fatalf("false prefix match against sibling directory app-2: %+v", m)
		}
		if m.PID == int32(os.Getpid()) {
			t.Fatalf("should ignore current process PID")
		}
	}
}

func TestAtomicWriteFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "state.json")

	if err := AtomicWriteFile(target, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatalf("AtomicWriteFile failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Fatalf("unexpected content: %q", string(got))
	}
}

func TestDiskUsage(t *testing.T) {
	info, err := DiskUsage(t.TempDir())
	if err != nil {
		t.Fatalf("DiskUsage failed: %v", err)
	}
	if info.Total == 0 {
		t.Fatalf("expected non-zero disk total, got %+v", info)
	}
}
