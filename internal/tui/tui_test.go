package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/kessler/engine"
)

func sampleModel(t *testing.T) UIModel {
	t.Helper()
	m := InitialModel(Options{
		ScanPaths: []string{t.TempDir()},
		StaleDays: 30,
		Theme:     "nebula",
	})
	m.width = 120
	m.height = 36
	m.state = stateResults
	m.projects = []engine.Project{
		{
			Path:        filepath.Join("work", "web-app"),
			Type:        "Node.js / JS Ecosystem",
			Types:       []string{"Node.js / JS Ecosystem", "Astro"},
			TotalSize:   3000,
			LastModTime: time.Now().Add(-60 * 24 * time.Hour),
			Artifacts: []engine.Artifact{
				{Path: filepath.Join("work", "web-app", "node_modules"), RelPath: "node_modules", Size: 2000, Tier: engine.TierSafe, Category: engine.CategoryDeps},
				{Path: filepath.Join("work", "web-app", ".astro"), RelPath: ".astro", Size: 1000, Tier: engine.TierSafe, Category: engine.CategoryCache},
			},
		},
		{
			Path:        filepath.Join("work", "rust-cli"),
			Type:        "Rust",
			Types:       []string{"Rust"},
			TotalSize:   5000,
			LastModTime: time.Now(),
			Artifacts: []engine.Artifact{
				{Path: filepath.Join("work", "rust-cli", "target"), RelPath: "target", Size: 5000, Tier: engine.TierSafe, Category: engine.CategoryBuild},
			},
		},
	}
	return m
}

func pressKey(t *testing.T, m UIModel, s string) UIModel {
	t.Helper()
	var msg tea.KeyMsg
	switch s {
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	next, _ := m.Update(msg)
	return next.(UIModel)
}

func TestTabsThemesAndModalsRender(t *testing.T) {
	m := sampleModel(t)

	// Switch through all 5 tabs and verify View renders non-empty output.
	for _, k := range []string{"1", "2", "3", "4", "5"} {
		m = pressKey(t, m, k)
		if out := m.View(); strings.TrimSpace(out) == "" {
			t.Fatalf("tab %s rendered empty view", k)
		}
	}

	// Cycle theme live.
	orig := m.theme.Name
	m = pressKey(t, m, "T")
	if m.theme.Name == orig {
		t.Fatalf("expected theme to cycle away from %s", orig)
	}

	// Narrow terminal smoke check.
	m.width = 58
	m.height = 20
	m = pressKey(t, m, "1")
	if out := m.View(); strings.TrimSpace(out) == "" {
		t.Fatalf("narrow terminal rendered empty view")
	}

	// Help modal open & close.
	m = pressKey(t, m, "?")
	if !m.showHelpModal || !strings.Contains(m.View(), "KEYBOARD SHORTCUTS") {
		t.Fatalf("expected help modal to open")
	}
	m = pressKey(t, m, "esc")
	if m.showHelpModal {
		t.Fatalf("expected help modal to close on esc")
	}
}

func TestHeaderTabsStayOnSingleRow(t *testing.T) {
	m := sampleModel(t)
	m = pressKey(t, m, "2") // Activate tab 2 (Caches)
	header := m.renderHeader()
	lines := strings.Split(header, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 header lines, got %d: %q", len(lines), header)
	}
	tabLine := lines[1]
	for _, want := range []string{"1 Projects", "2 Caches", "3 Doctor", "4 History", "5 Launchpad"} {
		if !strings.Contains(tabLine, want) {
			t.Fatalf("expected %q on the single tab label row, got:\n%s", want, header)
		}
	}
}

func TestSelectionStaleAndIndividualArtifactToggle(t *testing.T) {
	m := sampleModel(t)

	// Select stale (>30d) -> picks web-app only.
	m = pressKey(t, m, "S")
	if len(m.selected) != 1 || !m.selected[filepath.Join("work", "web-app")] {
		t.Fatalf("expected only stale web-app selected, got %+v", m.selected)
	}

	// Navigate to web-app (second item when sorted by size: rust-cli=5000, web-app=3000).
	m = pressKey(t, m, "down")
	m = pressKey(t, m, "p")
	if !m.showPreviewModal {
		t.Fatalf("expected preview modal to open")
	}
	// Toggle off first artifact (node_modules=2000), leaving only .astro=1000.
	m = pressKey(t, m, " ")
	items, sz := m.selectedItems()
	if len(items) != 1 || sz != 1000 {
		t.Fatalf("expected only .astro (1000 B) selected after toggling node_modules off, got %d items, %d bytes", len(items), sz)
	}
	if out := m.View(); !strings.Contains(out, "QUICK-LOOK") {
		t.Fatalf("expected quick-look pane in preview modal")
	}
	m = pressKey(t, m, "esc")
	if m.showPreviewModal {
		t.Fatalf("expected preview modal to close")
	}
}

func TestCategoryFilterCycles(t *testing.T) {
	m := sampleModel(t)
	m = pressKey(t, m, "c") // -> cache
	if m.categoryFilter != engine.CategoryCache {
		t.Fatalf("expected categoryFilter=cache, got %q", m.categoryFilter)
	}
	filtered := m.getFilteredProjects()
	if len(filtered) != 1 || filtered[0].TotalSize != 1000 {
		t.Fatalf("expected only cache artifact (1000 B), got %+v", filtered)
	}
}

func TestProjectsTabSaysWhenGitCouldNotCheck(t *testing.T) {
	config := t.TempDir() // a finished scan is saved to the history
	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(name, config)
	}
	updated, _ := sampleModel(t).Update(scanCompleteMsg{unverified: []string{filepath.Join("work", "my-repo")}})
	view := updated.(UIModel).View()
	if !strings.Contains(view, "Git could not check my-repo") {
		t.Error("the dashboard does not say that my-repo was left alone")
	}
	if strings.Contains(view, "Orbit is clear") {
		t.Error("the dashboard says all is clear, but one repository was not checked")
	}
}
