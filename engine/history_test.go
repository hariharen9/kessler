package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryMigrationSummaryAndDailySeries(t *testing.T) {
	dir := t.TempDir()
	jsonl := filepath.Join(dir, "history.jsonl")
	legacy := filepath.Join(dir, "history.json")

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)

	legacyData := `{"entries":[{"timestamp":"` + yesterday.Format(time.RFC3339) + `","scan_path":"/tmp/old","project_count":2,"total_size":1000,"freed_space":600}]}`
	if err := os.WriteFile(legacy, []byte(legacyData), 0o644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	saveEntryToPaths(jsonl, legacy, ScanHistoryEntry{
		Timestamp:    now,
		Action:       ActionClean,
		ScanPath:     "/tmp/new",
		ProjectCount: 1,
		TotalSize:    2000,
		FreedSpace:   1400,
	})

	h := loadHistoryFromPaths(jsonl, legacy)
	if len(h.Entries) != 2 {
		t.Fatalf("expected 2 entries after migration + append, got %d", len(h.Entries))
	}
	sum := h.Summary()
	if sum.TotalSweeps != 2 || sum.TotalFreed != 2000 || sum.BestSweep != 1400 || sum.AverageFreed != 1000 {
		t.Fatalf("unexpected summary: %+v", sum)
	}

	daily := h.DailyFreed(7, now)
	if len(daily) != 7 {
		t.Fatalf("expected 7 daily buckets, got %d", len(daily))
	}
	if daily[6].Freed != 1400 || daily[5].Freed != 600 {
		t.Fatalf("unexpected daily buckets: today=%d yesterday=%d", daily[6].Freed, daily[5].Freed)
	}
}
