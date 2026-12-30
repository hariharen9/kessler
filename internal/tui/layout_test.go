package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/muesli/termenv"
)

// screens is every state the dashboard can be in, filled with demo data.
func screens() map[string]UIModel {
	out := map[string]UIModel{}
	add := func(name string, change func(*UIModel)) {
		m := demoModel()
		change(&m)
		out[name] = m
	}
	for tab, name := range []string{"projects", "caches", "doctor", "history", "launchpad"} {
		add(name, func(m *UIModel) { m.activeTab = tabIndex(tab) })
		add(name+" empty", func(m *UIModel) {
			m.activeTab = tabIndex(tab)
			m.projects, m.globalCaches, m.toolchains, m.history = nil, nil, nil, engine.ScanHistory{}
		})
		add(name+" at the end", func(m *UIModel) {
			m.activeTab = tabIndex(tab)
			m.cursor, m.globalCursor, m.doctorCursor, m.historyScroll = 999, 999, 999, 999
		})
	}
	pickAll := func(m *UIModel) {
		for _, p := range m.projects {
			m.selected[p.Path] = true
		}
		for i := range m.globalCaches {
			m.globalSelected[i] = true
		}
	}
	add("picked", pickAll)
	add("caches picked", func(m *UIModel) { pickAll(m); m.activeTab = tabGlobal })
	add("unchecked", func(m *UIModel) { m.unverified = []string{"a", "b"} })
	add("searching", func(m *UIModel) { m.search.Focus(); m.search.SetValue("spike") })
	add("no match", func(m *UIModel) { m.search.SetValue("zzz") })
	add("caches scanning", func(m *UIModel) { m.activeTab, m.globalScanning, m.globalTotal = tabGlobal, true, 12 })
	add("caches cleaning", func(m *UIModel) { m.activeTab, m.globalCleaning = tabGlobal, true })
	add("doctor scanning", func(m *UIModel) { m.activeTab, m.doctorScanning = tabDoctor, true })
	add("help", func(m *UIModel) { m.showHelpModal = true })
	add("inspector", func(m *UIModel) { m.showPreviewModal = true })
	add("inspector past the end", func(m *UIModel) { m.showPreviewModal, m.previewCursor = true, 99 })
	add("confirm delete", func(m *UIModel) { pickAll(m); m.state = stateConfirmNuke })
	add("confirm active", func(m *UIModel) {
		m.state = stateConfirmActive
		m.activeProjects = map[string][]engine.ActiveProcess{}
		for i := 0; i < 30; i++ {
			m.activeProjects[fmt.Sprintf("work/app-%d", i)] = []engine.ActiveProcess{{Name: "node.exe", PID: 4000}, {Name: "gopls.exe", PID: 4100}}
		}
	})
	add("confirm caches", func(m *UIModel) { pickAll(m); m.state = stateConfirmGlobal })
	add("confirm fallback", func(m *UIModel) { m.state = stateConfirmFallback })
	add("scanning", func(m *UIModel) {
		m.state, m.scanDirsChecked, m.scanProjectsFound, m.scanTotalSize = stateScanning, 48210, 31, 27*gb
		m.scanElapsed, m.scanCurrentDir, m.frame = 3e9, `E:\Projects\storefront\packages\ui\src\components`, 17
	})
	add("cleaning", func(m *UIModel) {
		m.state, m.totalToClean, m.cleanedCount, m.freedSpace, m.currentCleaning = stateCleaning, 14, 5, 9*gb, `E:\Projects\render-engine\target`
	})
	add("deleting", func(m *UIModel) { m.state, m.permanent, m.totalToClean = stateCleaning, true, 3 })
	add("message", func(m *UIModel) {
		m.toast, m.toastErr = "Cleaned 3 GB, but 2 caches failed. "+strings.Repeat("docker: error during connect ", 20), true
	})
	add("wide names", func(m *UIModel) {
		for i := range m.projects {
			m.projects[i].Path = `E:\Projects\` + strings.Repeat("日本語プロジェクト", 6) + fmt.Sprint(i)
		}
	})
	add("no disk", func(m *UIModel) { m.hasDiskInfo, m.diskInfo = false, platform.DiskInfo{} })
	return out
}

func TestEveryScreenFillsTheWindowExactly(t *testing.T) {
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(before) })

	sizes := [][2]int{{20, 5}, {48, 14}, {58, 20}, {80, 24}, {100, 30}, {104, 24}, {110, 24}, {120, 36}, {160, 45}, {230, 70}}
	for name, m := range screens() {
		for _, size := range sizes {
			m.width, m.height = size[0], size[1]
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%s at %v: %d lines", name, size, len(lines))
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w != size[0] {
					t.Errorf("%s at %v: line %d is %d wide", name, size, i, w)
					break
				}
			}
		}
	}
}

func TestEverySettingIsOnScreen(t *testing.T) {
	for _, width := range []int{80, 110, 120, 160} {
		m := demoModel()
		m.width, m.height = width, 30
		for _, want := range []string{"Search", "Safe only", "Largest", "All kinds", "Ignored off"} {
			if !strings.Contains(m.View(), want) {
				t.Errorf("%d columns: %q is missing", width, want)
			}
		}
	}
}

func TestEveryThemeRendersEveryScreen(t *testing.T) {
	for name, m := range screens() {
		for _, theme := range themes {
			m.setTheme(theme)
			if len(strings.Split(m.View(), "\n")) != m.height {
				t.Errorf("%s in %s has the wrong height", name, theme.Name)
			}
		}
	}
}

func TestReadableWithoutColor(t *testing.T) {
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.Ascii)
	t.Cleanup(func() { lipgloss.SetColorProfile(before) })

	m := demoModel()
	if view := m.View(); !strings.Contains(view, "[1 Projects 36]") {
		t.Error("nothing marks the open tab")
	} else if !strings.Contains(view, "━─") {
		t.Error("the disk bar does not show where the used part ends")
	}
}

func TestCreatorIsCredited(t *testing.T) {
	all := screens()
	for _, name := range []string{"scanning", "help"} {
		if !strings.Contains(all[name].View(), "Made by Hariharen") {
			t.Errorf("%s does not name the creator", name)
		}
	}
}
