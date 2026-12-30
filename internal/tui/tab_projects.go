package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

func (m UIModel) viewScanning() string {
	t := m.theme
	w := minInt(68, maxInt(44, m.effectiveWidth()-6))

	rate := 0.0
	if m.scanElapsed.Seconds() > 0.05 {
		rate = float64(m.scanDirsChecked) / m.scanElapsed.Seconds()
	}
	latest := m.scanLatestProject
	if latest == "" {
		latest = "—"
	}
	cur := truncateMiddle(m.scanCurrentDir, w-20)
	if cur == "" {
		cur = "initializing..."
	}

	var lastLine string
	if last := m.history.LastEntry(); last != nil {
		lastLine = fmt.Sprintf("\n  %s  %s — %d projects, %s",
			t.fg(t.Muted).Render("Last sweep :"),
			t.fg(t.Subtext).Render(engine.FormatAge(last.Timestamp)),
			last.ProjectCount,
			engine.FormatBytes(last.TotalSize))
	}

	quote := t.fg(t.Muted).Italic(true).Render(`"` + spaceQuotes[m.scanQuoteIndex] + `"`)

	content := fmt.Sprintf(
		"%s  %s\n\n"+
			"  %s  %s\n"+
			"  %s  %s\n"+
			"  %s  %s %s\n"+
			"  %s  %s\n"+
			"  %s  %s\n"+
			"  %s  %s%s\n\n"+
			"  %s",
		m.spinner.View(),
		t.bold(t.Text).Render("Scanning orbital debris..."),
		t.fg(t.Muted).Render("Target     :"),
		t.fg(t.Success).Render(truncateMiddle(strings.Join(m.scanPaths, ", "), w-20)),
		t.fg(t.Muted).Render("Scanning   :"),
		t.fg(t.Subtext).Render(cur),
		t.fg(t.Muted).Render("Dirs       :"),
		t.bold(t.Text).Render(fmt.Sprintf("%d", m.scanDirsChecked)),
		t.fg(t.Muted).Render(fmt.Sprintf("(%.0f/s)", rate)),
		t.fg(t.Muted).Render("Projects   :"),
		t.bold(t.Warning).Render(fmt.Sprintf("%d", m.scanProjectsFound)),
		t.fg(t.Muted).Render("Debris     :"),
		t.bold(t.Danger).Render(engine.FormatBytes(m.scanTotalSize)),
		t.fg(t.Muted).Render("Latest     :"),
		t.fg(t.Primary).Render(truncateRight(latest, w-20)),
		lastLine,
		quote,
	)

	box := t.card(w, t.Border).Render(content)
	banner := t.pill("🛰  KESSLER", t.Text, t.Primary) + "  " + t.fg(t.Muted).Render("press q to cancel")
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, banner+"\n\n"+box)
}

func (m UIModel) viewProjectsTab() string {
	t := m.theme
	filtered := m.getFilteredProjects()

	names := engine.BuildDisplayNames(filtered, m.scanPaths)
	var totalSize int64
	var maxProjSize int64
	for _, p := range filtered {
		totalSize += p.TotalSize
		if p.TotalSize > maxProjSize {
			maxProjSize = p.TotalSize
		}
	}
	selectedItems, selectedSize := m.selectedItems()

	totalW := m.effectiveWidth()
	showSidebar := totalW >= 98
	sidebarW := 38
	leftW := totalW - 4
	if showSidebar {
		leftW = totalW - sidebarW - 6
	}
	if leftW < 42 {
		leftW = 42
	}

	// Keep cursor valid if filter shrunk list.
	cursor := m.cursor
	if cursor >= len(filtered) {
		cursor = maxInt(0, len(filtered)-1)
	}

	var left strings.Builder
	if m.lastFreedSpace > 0 {
		left.WriteString(" " + t.bold(t.Success).Render(fmt.Sprintf("✨ Freed %s in the last sweep!", engine.FormatBytes(m.lastFreedSpace))) + "\n")
	}

	// Search + summary strip
	summary := fmt.Sprintf(" %d projects • %s debris • sort:%s",
		len(filtered), engine.FormatBytes(totalSize), m.sortMode.Label())
	if m.lastScanDur > 0 {
		summary += fmt.Sprintf(" • %s", m.lastScanDur.Round(time.Millisecond))
	}
	left.WriteString(" " + m.search.View() + "\n")
	left.WriteString(t.fg(t.Subtext).Render(truncateRight(summary, leftW)) + "\n")
	if n := len(m.unverified); n > 0 {
		warning := fmt.Sprintf(" ! Git could not check %d repositories, so they were left alone", n)
		if n == 1 {
			warning = fmt.Sprintf(" ! Git could not check %s, so it was left alone", filepath.Base(m.unverified[0]))
		}
		left.WriteString(t.fg(t.Warning).Render(truncateRight(warning, leftW)) + "\n")
	}
	left.WriteString("\n")

	if len(filtered) == 0 {
		msg := " No project artifacts match the current filters."
		if len(m.unverified) == 0 {
			msg += " Orbit is clear!"
		}
		if m.includeDeep {
			left.WriteString(t.fg(t.Success).Render(msg) + "\n")
		} else {
			left.WriteString(t.fg(t.Success).Render(msg) + "\n" +
				t.fg(t.Muted).Render(" Tip: press 't' for deep builds/binaries or 'i' for gitignored dirs.") + "\n")
		}
	} else {
		listRows := maxInt(5, m.effectiveHeight()-14)
		if len(m.unverified) > 0 {
			listRows = maxInt(5, listRows-1)
		}
		start := cursor - listRows/2
		if start < 0 {
			start = 0
		}
		end := start + listRows
		if end > len(filtered) {
			end = len(filtered)
			start = maxInt(0, end-listRows)
		}

		// Compute responsive project name column width.
		nameCol := leftW - 36
		if nameCol < 14 {
			nameCol = 14
		}
		if nameCol > 34 {
			nameCol = 34
		}
		barW := 8
		if leftW < 64 {
			barW = 5
		}

		for i := start; i < end; i++ {
			proj := filtered[i]
			isCursor := i == cursor

			// Determine partial vs full selection indicator.
			selMark := " "
			if m.selected[proj.Path] {
				checkedCount := 0
				for _, a := range proj.Artifacts {
					if !m.deselectedArtifacts[a.Path] {
						checkedCount++
					}
				}
				if checkedCount == len(proj.Artifacts) {
					selMark = "x"
				} else if checkedCount > 0 {
					selMark = "~"
				}
			}

			ptr := " "
			if isCursor {
				ptr = t.bold(t.Primary).Render("›")
			}

			dispName := truncateRight(names[proj.Path], nameCol)
			nameStyled := padRightVisual(dispName, nameCol)
			if m.selected[proj.Path] {
				nameStyled = t.bold(t.Success).Render(nameStyled)
			} else if idx := strings.LastIndex(dispName, "/"); idx > 0 {
				parent := dispName[:idx+1]
				leaf := dispName[idx+1:]
				nameStyled = padRightVisual(t.fg(t.Muted).Render(parent)+t.bold(t.Text).Render(leaf), nameCol)
			} else if isCursor {
				nameStyled = t.bold(t.Text).Render(nameStyled)
			} else {
				nameStyled = t.fg(t.Subtext).Render(nameStyled)
			}

			ratio := 0.0
			if maxProjSize > 0 {
				ratio = float64(proj.TotalSize) / float64(maxProjSize)
			}
			spark := renderBar(ratio, barW, t.Primary, t.BarTrack)

			ageText := engine.FormatAgeCompact(proj.LastModTime)
			ageColor := t.Muted
			if !proj.LastModTime.IsZero() {
				days := int(time.Since(proj.LastModTime).Hours() / 24)
				if days >= 365 {
					ageColor = t.Danger
				} else if days >= m.staleDays {
					ageColor = t.Warning
				}
			}
			ageStyled := lipgloss.NewStyle().Foreground(ageColor).Render(fmt.Sprintf("%5s", ageText))
			sizeStyled := lipgloss.NewStyle().Bold(isCursor).Foreground(t.Text).Render(fmt.Sprintf("%9s", engine.FormatBytes(proj.TotalSize)))

			line := fmt.Sprintf(" %s [%s] %s %s %s %s %s", ptr, selMark, ecosystemChip(proj.Type), nameStyled, spark, ageStyled, sizeStyled)
			if isCursor {
				line = lipgloss.NewStyle().Background(t.Surface).Render(padRightVisual(line, leftW))
			}
			left.WriteString(line + "\n")
		}

		// Selected row path footer
		if cursor < len(filtered) {
			p := filtered[cursor]
			meta := truncateMiddle(p.Path, leftW-4)
			if len(p.Types) > 1 {
				meta += "  (" + strings.Join(p.Types, " + ") + ")"
			}
			left.WriteString("\n " + t.fg(t.Muted).Italic(true).Render(truncateRight(meta, leftW-2)) + "\n")
		}
	}

	leftPane := lipgloss.NewStyle().Width(leftW).Render(left.String())
	if !showSidebar {
		return leftPane
	}

	// --- Right Pane: Orbital Telemetry ---
	var side strings.Builder
	side.WriteString(t.bold(t.Text).Render("ORBITAL TELEMETRY") + "\n\n")

	if m.hasDiskInfo && m.diskInfo.Total > 0 {
		pct := m.diskInfo.UsedPercent
		barCol := t.Success
		if pct > 90 {
			barCol = t.Danger
		} else if pct > 75 {
			barCol = t.Warning
		}
		side.WriteString(fmt.Sprintf("%s %s\n", t.fg(t.Muted).Render("Drive:"), t.fg(t.Text).Render(truncateRight(m.diskInfo.Mount, 24))))
		side.WriteString(renderBar(pct/100.0, sidebarW-6, barCol, t.BarTrack) + "\n")
		side.WriteString(t.fg(t.Subtext).Render(fmt.Sprintf("%s free of %s (%.1f%% used)\n",
			engine.FormatBytes(int64(m.diskInfo.Free)),
			engine.FormatBytes(int64(m.diskInfo.Total)),
			pct)))
		if selectedSize > 0 {
			projected := int64(m.diskInfo.Free) + selectedSize
			side.WriteString(t.fg(t.Success).Render(fmt.Sprintf("After clean → %s free\n", engine.FormatBytes(projected))))
		}
		side.WriteString("\n")
	}

	side.WriteString(fmt.Sprintf("%-12s %s\n", t.fg(t.Muted).Render("Debris"), t.bold(t.Text).Render(engine.FormatBytes(totalSize))))
	side.WriteString(fmt.Sprintf("%-12s %s\n", t.fg(t.Muted).Render("Selected"), t.bold(t.Success).Render(fmt.Sprintf("%s (%d items)", engine.FormatBytes(selectedSize), len(selectedItems)))))

	// Top ecosystem breakdown
	ecoTotals := make(map[string]int64)
	for _, p := range filtered {
		ecoTotals[p.Type] += p.TotalSize
	}
	if len(ecoTotals) > 0 {
		type kv struct {
			name string
			size int64
		}
		var list []kv
		for k, v := range ecoTotals {
			list = append(list, kv{k, v})
		}
		sort.Slice(list, func(i, j int) bool { return list[i].size > list[j].size })

		side.WriteString("\n" + t.bold(t.Subtext).Render("Top Ecosystems") + "\n")
		for i, kv := range list {
			if i >= 5 {
				break
			}
			ratio := 0.0
			if totalSize > 0 {
				ratio = float64(kv.size) / float64(totalSize)
			}
			label := truncateRight(kv.name, 14)
			side.WriteString(fmt.Sprintf("%s %s %s\n",
				padRightVisual(t.fg(t.Subtext).Render(label), 14),
				renderBar(ratio, 7, ecosystemShortColor(kv.name), t.BarTrack),
				t.fg(t.Text).Render(fmt.Sprintf("%8s", engine.FormatBytes(kv.size)))))
		}
	}

	// Cursor project artifact preview
	if len(filtered) > 0 && cursor < len(filtered) {
		p := filtered[cursor]
		side.WriteString("\n" + t.bold(t.Subtext).Render("Target Preview") + "\n")
		side.WriteString(ecosystemChip(p.Type) + " " + t.bold(t.Text).Render(truncateRight(names[p.Path], sidebarW-12)) + "\n")

		maxItems := maxInt(3, m.effectiveHeight()-29)
		for i, a := range p.Artifacts {
			if i >= maxItems {
				side.WriteString(t.fg(t.Muted).Italic(true).Render(fmt.Sprintf("  +%d more (press p to inspect)\n", len(p.Artifacts)-maxItems)))
				break
			}
			mark := " "
			if m.isArtifactSelected(p.Path, a) {
				mark = t.fg(t.Success).Render("✓")
			}
			name := truncateRight(a.RelPath, 16)
			if name == "" {
				name = truncateRight(filepath.Base(a.Path), 16)
			}
			side.WriteString(fmt.Sprintf("%s %s %s\n",
				mark,
				padRightVisual(lipgloss.NewStyle().Foreground(tierColor(t, a.Tier)).Render(name), 16),
				t.fg(t.Text).Render(fmt.Sprintf("%9s", engine.FormatBytes(a.Size)))))
		}
	}

	sidebar := t.card(sidebarW, t.BorderDim).Render(side.String())
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, "  ", sidebar)
}
