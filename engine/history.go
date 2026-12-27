package engine

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hariharen9/kessler/internal/platform"
)

// HistoryAction distinguishes scan, project clean, global clean, and daemon events.
type HistoryAction string

const (
	ActionScan        HistoryAction = "scan"
	ActionClean       HistoryAction = "clean"
	ActionGlobalClean HistoryAction = "global_clean"
	ActionDaemon      HistoryAction = "daemon"
)

// ScanHistoryEntry records one scan or cleanup event.
type ScanHistoryEntry struct {
	Timestamp    time.Time     `json:"timestamp"`
	Action       HistoryAction `json:"action,omitempty"`
	ScanPath     string        `json:"scan_path"`
	ProjectCount int           `json:"project_count"`
	TotalSize    int64         `json:"total_size"`
	FreedSpace   int64         `json:"freed_space,omitempty"`
	DurationMs   int64         `json:"duration_ms,omitempty"`
}

// DailyStat aggregates space freed for a single calendar day (used in TUI sparkline chart).
type DailyStat struct {
	Date  time.Time
	Freed int64
}

// HistorySummary holds lifetime telemetry computed from ScanHistory.
type HistorySummary struct {
	TotalEntries int
	TotalSweeps  int
	TotalFreed   int64
	AverageFreed int64
	BestSweep    int64
}

// ScanHistory holds chronological sweep events (oldest to newest).
type ScanHistory struct {
	Entries []ScanHistoryEntry `json:"entries"`
}

const (
	maxHistoryEntries     = 500
	compactHistoryTrigger = 600
)

// LoadHistory reads the JSONL history ledger, transparently falling back to
// legacy history.json when the ledger does not yet exist.
func LoadHistory() ScanHistory {
	return loadHistoryFromPaths(platform.HistoryPath(), platform.LegacyHistoryPath())
}

func loadHistoryFromPaths(jsonlPath, legacyPath string) ScanHistory {
	if f, err := os.Open(jsonlPath); err == nil {
		defer f.Close()
		var h ScanHistory
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var e ScanHistoryEntry
			if err := json.Unmarshal([]byte(line), &e); err == nil {
				if e.Action == "" {
					e.Action = inferHistoryAction(e)
				}
				h.Entries = append(h.Entries, e)
			}
		}
		return h
	}

	// One-time read fallback for legacy history.json.
	data, err := os.ReadFile(legacyPath)
	if err != nil {
		return ScanHistory{}
	}
	var legacy ScanHistory
	if err := json.Unmarshal(data, &legacy); err != nil {
		return ScanHistory{}
	}
	for i := range legacy.Entries {
		if legacy.Entries[i].Action == "" {
			legacy.Entries[i].Action = inferHistoryAction(legacy.Entries[i])
		}
	}
	return legacy
}

func inferHistoryAction(e ScanHistoryEntry) HistoryAction {
	switch {
	case strings.HasPrefix(e.ScanPath, "[global]"):
		return ActionGlobalClean
	case e.ScanPath == "Auto-Pilot Sweep":
		return ActionDaemon
	case e.FreedSpace > 0:
		return ActionClean
	default:
		return ActionScan
	}
}

// SaveEntry appends an entry to history.jsonl atomically and compacts if oversized.
func SaveEntry(entry ScanHistoryEntry) {
	saveEntryToPaths(platform.HistoryPath(), platform.LegacyHistoryPath(), entry)
}

func saveEntryToPaths(jsonlPath, legacyPath string, entry ScanHistoryEntry) {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}
	if entry.Action == "" {
		entry.Action = inferHistoryAction(entry)
	}

	// If history.jsonl doesn't exist yet, migrate legacy history.json first so nothing is lost.
	if _, err := os.Stat(jsonlPath); os.IsNotExist(err) {
		legacy := loadHistoryFromPaths(jsonlPath, legacyPath)
		entries := append(legacy.Entries, entry)
		writeHistoryCompacted(jsonlPath, entries)
		return
	}

	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(jsonlPath), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(jsonlPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()

	// Periodically compact to keep the ledger bounded.
	h := loadHistoryFromPaths(jsonlPath, legacyPath)
	if len(h.Entries) > compactHistoryTrigger {
		writeHistoryCompacted(jsonlPath, h.Entries[len(h.Entries)-maxHistoryEntries:])
	}
}

func writeHistoryCompacted(jsonlPath string, entries []ScanHistoryEntry) {
	if len(entries) > maxHistoryEntries {
		entries = entries[len(entries)-maxHistoryEntries:]
	}
	var sb strings.Builder
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			continue
		}
		sb.Write(line)
		sb.WriteByte('\n')
	}
	_ = platform.AtomicWriteFile(jsonlPath, []byte(sb.String()), 0o644)
}

// LastEntry returns the most recent history entry, or nil if empty.
func (h ScanHistory) LastEntry() *ScanHistoryEntry {
	if len(h.Entries) == 0 {
		return nil
	}
	e := h.Entries[len(h.Entries)-1]
	return &e
}

// Summary computes lifetime telemetry across all entries.
func (h ScanHistory) Summary() HistorySummary {
	var s HistorySummary
	s.TotalEntries = len(h.Entries)
	for _, e := range h.Entries {
		if e.FreedSpace > 0 {
			s.TotalSweeps++
			s.TotalFreed += e.FreedSpace
			if e.FreedSpace > s.BestSweep {
				s.BestSweep = e.FreedSpace
			}
		}
	}
	if s.TotalSweeps > 0 {
		s.AverageFreed = s.TotalFreed / int64(s.TotalSweeps)
	}
	return s
}

// DailyFreed returns a dense slice of daily freed totals ending on today for the past `days` days.
func (h ScanHistory) DailyFreed(days int, now time.Time) []DailyStat {
	if days <= 0 {
		return nil
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	buckets := make([]DailyStat, days)
	index := make(map[string]int, days)
	for i := 0; i < days; i++ {
		d := today.AddDate(0, 0, -(days - 1 - i))
		buckets[i] = DailyStat{Date: d}
		index[d.Format("2006-01-02")] = i
	}
	for _, e := range h.Entries {
		if e.FreedSpace <= 0 {
			continue
		}
		key := e.Timestamp.In(now.Location()).Format("2006-01-02")
		if idx, ok := index[key]; ok {
			buckets[idx].Freed += e.FreedSpace
		}
	}
	return buckets
}
