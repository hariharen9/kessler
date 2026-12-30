package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hariharen9/kessler/internal/platform"
)

func TestCleanSafetyAndExecution(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	dist := filepath.Join(proj, "dist")
	envFile := filepath.Join(proj, ".env")
	_ = os.MkdirAll(dist, 0o755)
	_ = os.WriteFile(filepath.Join(dist, "bundle.js"), []byte("12345"), 0o644)
	_ = os.WriteFile(envFile, []byte("SECRET=1"), 0o644)

	// 1. Dry-run keeps files intact and blocks danger_zone.
	dryRes := Clean(context.Background(), CleanRequest{
		Mode:   CleanModePermanent,
		DryRun: true,
		Items: []CleanItem{
			{ProjectRoot: proj, Artifact: Artifact{Path: dist, RelPath: "dist", Size: 5, Tier: TierDeep}},
			{ProjectRoot: proj, Artifact: Artifact{Path: envFile, RelPath: ".env", Size: 8, Tier: TierSafe}},
		},
	})
	if dryRes.BlockedCount != 1 {
		t.Fatalf("expected .env to be blocked even in dry-run, got %+v", dryRes)
	}
	if _, err := os.Stat(dist); err != nil {
		t.Fatalf("dry-run must not delete dist")
	}

	// 2. Active process blocks deletion when AllowActive=false.
	snap := platform.NewProcessSnapshotFromList([]platform.ActiveProcess{
		{PID: 999888, Name: "devserver", CWD: proj},
	})
	blockedRes := Clean(context.Background(), CleanRequest{
		Mode:            CleanModePermanent,
		AllowActive:     false,
		ProcessSnapshot: snap,
		Items: []CleanItem{
			{ProjectRoot: proj, Artifact: Artifact{Path: dist, RelPath: "dist", Size: 5, Tier: TierDeep}},
		},
	})
	if blockedRes.BlockedCount != 1 || blockedRes.CleanedCount != 0 {
		t.Fatalf("expected active process to block deletion, got %+v", blockedRes)
	}

	// 3. Permanent clean deletes dist and preserves .env.
	progressCalls := 0
	cleanRes := Clean(context.Background(), CleanRequest{
		Mode:        CleanModePermanent,
		AllowActive: true,
		Items: []CleanItem{
			{ProjectRoot: proj, Artifact: Artifact{Path: dist, RelPath: "dist", Size: 5, Tier: TierDeep}},
			{ProjectRoot: proj, Artifact: Artifact{Path: envFile, RelPath: ".env", Size: 8, Tier: TierSafe}},
		},
		OnProgress: func(done, total int, item CleanItem, res ItemResult) {
			progressCalls++
		},
	})
	if cleanRes.CleanedCount != 1 || cleanRes.BlockedCount != 1 || cleanRes.FreedSpace != 5 {
		t.Fatalf("unexpected clean result: %+v", cleanRes)
	}
	if progressCalls != 2 {
		t.Fatalf("expected 2 progress callbacks, got %d", progressCalls)
	}
	if _, err := os.Stat(dist); !os.IsNotExist(err) {
		t.Fatalf("expected dist to be deleted")
	}
	if _, err := os.Stat(envFile); err != nil {
		t.Fatalf("expected .env to remain intact!")
	}
}

func TestCleanUsesTrashHook(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "node_modules")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}

	var got []string
	res := Clean(context.Background(), CleanRequest{
		Items:       []CleanItem{{ProjectRoot: root, Artifact: Artifact{Path: target, RelPath: "node_modules", Size: 7, Tier: TierSafe}}},
		AllowActive: true,
		Trash:       func(path string) error { got = append(got, path); return nil },
	})

	if len(got) != 1 || got[0] != target {
		t.Errorf("hook received %q, want only %q", got, target)
	}
	if res.CleanedCount != 1 || res.FreedSpace != 7 {
		t.Errorf("result = %+v", res)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the hook replaces the real trash, but the folder is gone: %v", err)
	}
}
