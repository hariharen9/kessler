package cmd

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/cliui"
	"github.com/spf13/cobra"
)

var (
	scanJSON           bool
	scanFormat         string
	scanSort           string
	scanMinSize        string
	scanOlderThan      string
	scanIncludeIgnored bool
	scanCategories     []string
	scanTypes          []string
	scanSummary        bool
)

var scanCmd = &cobra.Command{
	Use:   "scan [paths...]",
	Short: "Scan for project artifacts and report (no deletion)",
	Long: `Scan directory trees for build artifacts, caches, and dependencies.
Outputs a table by default, or json / markdown / csv for scripting and audits.

Examples:
  kessler scan ~/Projects
  kessler scan ~/Projects --json | jq '.[] | select(.totalSize > 100000000)'
  kessler scan ~/Projects --deep --older-than 30d --min-size 100MB
  kessler scan ~/Projects --category cache --format markdown`,
	RunE: runScan,
}

func init() {
	scanCmd.Flags().BoolVarP(&scanJSON, "json", "j", false, "Output as JSON (shorthand for --format json)")
	scanCmd.Flags().StringVarP(&scanFormat, "format", "f", "table", "Output format: table, json, markdown, csv")
	scanCmd.Flags().StringVarP(&scanSort, "sort", "s", "size", "Sort by: size, name, age, type")
	scanCmd.Flags().StringVarP(&scanMinSize, "min-size", "m", "", "Only show projects above this size (e.g. 100MB, 1GB)")
	scanCmd.Flags().StringVarP(&scanOlderThan, "older-than", "o", "", "Only show projects untouched for N days (e.g. 30d, 2w)")
	scanCmd.Flags().BoolVar(&scanIncludeIgnored, "include-ignored", false, "Include gitignored directories in results")
	scanCmd.Flags().StringSliceVar(&scanCategories, "category", nil, "Filter by category: cache, deps, build, temp, ignored")
	scanCmd.Flags().StringSliceVar(&scanTypes, "type", nil, "Filter by ecosystem name (substring, repeatable)")
	scanCmd.Flags().BoolVar(&scanSummary, "summary", false, "Show ecosystem breakdown summary")

	rootCmd.AddCommand(scanCmd)
}

func runScan(cmd *cobra.Command, args []string) error {
	ctx, stop := signalContext()
	defer stop()

	scanPaths := resolveScanPaths(args)
	scanner, err := newScanner()
	if err != nil {
		return fmt.Errorf("failed to load rules: %w", err)
	}

	start := time.Now()
	projects, err := scanner.Scan(ctx, scanPaths, engine.ScanOptions{
		IncludeGlobalTargets: includeGlobalTargets,
	}, nil)
	if err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}
	unverified := scanner.UnverifiedRepos()
	defer warnUnverified(unverified) // last, so a long table does not push it off the screen

	opts, err := buildFilterOptions(deep, scanIncludeIgnored, scanMinSize, scanOlderThan, scanCategories, scanTypes)
	if err != nil {
		return err
	}

	filtered := engine.FilterProjects(projects, opts)
	sortProjects(filtered, scanSort)

	format := strings.ToLower(strings.TrimSpace(scanFormat))
	if scanJSON {
		format = "json"
	}

	switch format {
	case "json":
		return outputScanJSON(filtered, scanPaths, userConfig.StaleDays)
	case "markdown", "md":
		outputScanMarkdown(filtered, scanPaths)
	case "csv":
		if err := outputScanCSV(filtered); err != nil {
			return err
		}
	case "table", "":
		outputScanTable(filtered, scanPaths, userConfig.StaleDays, deep, scanSummary, len(unverified) == 0, time.Since(start))
	default:
		return fmt.Errorf("unsupported --format %q (expected table, json, markdown, or csv)", scanFormat)
	}

	var totalSize int64
	for _, p := range filtered {
		totalSize += p.TotalSize
	}
	engine.SaveEntry(engine.ScanHistoryEntry{
		Timestamp:    time.Now(),
		Action:       engine.ActionScan,
		ScanPath:     strings.Join(scanPaths, ", "),
		ProjectCount: len(filtered),
		TotalSize:    totalSize,
		DurationMs:   time.Since(start).Milliseconds(),
	})

	return nil
}

func buildFilterOptions(includeDeep, showIgnored bool, minSizeStr, olderThanStr string, cats, types []string) (engine.FilterOptions, error) {
	opts := engine.FilterOptions{
		IncludeDeep: includeDeep,
		ShowIgnored: showIgnored,
		Types:       types,
	}
	if minSizeStr != "" {
		sz, err := engine.ParseSize(minSizeStr)
		if err != nil {
			return opts, fmt.Errorf("invalid --min-size %q: %w", minSizeStr, err)
		}
		opts.MinSize = sz
	}
	if olderThanStr != "" {
		dur, err := engine.ParseDuration(olderThanStr)
		if err != nil {
			return opts, fmt.Errorf("invalid --older-than %q: %w", olderThanStr, err)
		}
		opts.OlderThan = dur
	}
	for _, c := range cats {
		c = strings.TrimSpace(strings.ToLower(c))
		if c != "" {
			opts.Categories = append(opts.Categories, engine.Category(c))
		}
	}
	return opts, nil
}

func sortProjects(projects []engine.Project, mode string) {
	switch strings.ToLower(mode) {
	case "name":
		sort.Slice(projects, func(i, j int) bool {
			return strings.ToLower(filepath.Base(projects[i].Path)) < strings.ToLower(filepath.Base(projects[j].Path))
		})
	case "age":
		sort.Slice(projects, func(i, j int) bool {
			return projects[i].LastModTime.Before(projects[j].LastModTime)
		})
	case "type":
		sort.Slice(projects, func(i, j int) bool {
			if projects[i].Type != projects[j].Type {
				return projects[i].Type < projects[j].Type
			}
			return projects[i].TotalSize > projects[j].TotalSize
		})
	default: // size
		sort.Slice(projects, func(i, j int) bool {
			return projects[i].TotalSize > projects[j].TotalSize
		})
	}
}

type jsonArtifact struct {
	Path     string `json:"path"`
	RelPath  string `json:"relPath,omitempty"`
	Size     int64  `json:"size"`
	Tier     string `json:"tier"`
	Category string `json:"category,omitempty"`
	RuleName string `json:"ruleName,omitempty"`
}

type jsonProject struct {
	Path            string         `json:"path"`
	DisplayName     string         `json:"displayName,omitempty"`
	Type            string         `json:"type"`
	Types           []string       `json:"types,omitempty"`
	WorkspaceRoot   string         `json:"workspaceRoot,omitempty"`
	TotalSize       int64          `json:"totalSize"`
	TotalSizeHuman  string         `json:"totalSizeHuman"`
	LastModified    string         `json:"lastModified"`
	SourceModTime   string         `json:"sourceModTime,omitempty"`
	ArtifactModTime string         `json:"artifactModTime,omitempty"`
	Stale           bool           `json:"stale"`
	Artifacts       []jsonArtifact `json:"artifacts"`
}

func outputScanJSON(projects []engine.Project, scanPaths []string, staleDays int) error {
	names := engine.BuildDisplayNames(projects, scanPaths)
	out := make([]jsonProject, 0, len(projects))
	staleDur := time.Duration(staleDays) * 24 * time.Hour

	for _, p := range projects {
		arts := make([]jsonArtifact, 0, len(p.Artifacts))
		for _, a := range p.Artifacts {
			arts = append(arts, jsonArtifact{
				Path:     filepath.Base(a.Path),
				RelPath:  a.RelPath,
				Size:     a.Size,
				Tier:     string(a.Tier),
				Category: string(a.Category),
				RuleName: a.RuleName,
			})
		}
		jp := jsonProject{
			Path:           p.Path,
			DisplayName:    names[p.Path],
			Type:           p.Type,
			Types:          p.Types,
			WorkspaceRoot:  p.WorkspaceRoot,
			TotalSize:      p.TotalSize,
			TotalSizeHuman: engine.FormatBytes(p.TotalSize),
			LastModified:   p.LastModTime.Format(time.RFC3339),
			Stale:          !p.LastModTime.IsZero() && time.Since(p.LastModTime) > staleDur,
			Artifacts:      arts,
		}
		if !p.SourceModTime.IsZero() {
			jp.SourceModTime = p.SourceModTime.Format(time.RFC3339)
		}
		if !p.ArtifactModTime.IsZero() {
			jp.ArtifactModTime = p.ArtifactModTime.Format(time.RFC3339)
		}
		out = append(out, jp)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func outputScanTable(projects []engine.Project, scanPaths []string, staleDays int, isDeep bool, showSummary, allChecked bool, elapsed time.Duration) {
	modeLabel := "Safe mode"
	if isDeep {
		modeLabel = "Deep mode"
	}
	subtitle := fmt.Sprintf("%s  •  %s", strings.Join(scanPaths, ", "), modeLabel)
	fmt.Println(cliui.Banner("SCAN", subtitle))

	if len(projects) == 0 {
		if allChecked {
			fmt.Println("  " + cliui.Fg("No project artifacts found. Orbit is clear! 🛰️", cliui.ColSuccess) + "\n")
		} else {
			fmt.Print("  Nothing found in the projects Kessler could check.\n\n")
		}
		return
	}

	names := engine.BuildDisplayNames(projects, scanPaths)

	// Measure max project & ecosystem column widths cleanly within sane limits.
	nameW := 24
	ecoW := 14
	var maxSize, totalSize, staleSize int64
	staleCount := 0
	staleThresh := time.Duration(staleDays) * 24 * time.Hour

	type ecoAgg struct {
		primary string
		label   string
		size    int64
	}
	ecoMap := make(map[string]*ecoAgg)

	for _, p := range projects {
		if l := len(names[p.Path]); l > nameW {
			nameW = l
		}
		if l := len(engine.ShortEcosystem(p)); l > ecoW {
			ecoW = l
		}
		if p.TotalSize > maxSize {
			maxSize = p.TotalSize
		}
		totalSize += p.TotalSize
		if !p.LastModTime.IsZero() && time.Since(p.LastModTime) >= staleThresh {
			staleSize += p.TotalSize
			staleCount++
		}
		label := engine.ShortEcosystem(p)
		if agg, ok := ecoMap[label]; ok {
			agg.size += p.TotalSize
		} else {
			ecoMap[label] = &ecoAgg{primary: p.Type, label: label, size: p.TotalSize}
		}
	}
	if nameW > 38 {
		nameW = 38
	}
	if ecoW > 18 {
		ecoW = 18
	}

	const barW = 10
	const ruleW = 4 + 1 + 0 // computed below
	_ = ruleW
	totalLineW := 4 + 2 + nameW + 2 + ecoW + 2 + barW + 2 + 10 + 2 + 9

	header := fmt.Sprintf("  %s  %s  %s  %s  %s  %s",
		cliui.PadRight(cliui.Fg("ECO", cliui.ColMuted), 4),
		cliui.PadRight(cliui.Bold("PROJECT", cliui.ColPrimary), nameW),
		cliui.PadRight(cliui.Bold("ECOSYSTEM", cliui.ColPrimary), ecoW),
		cliui.PadRight(cliui.Bold("SHARE", cliui.ColPrimary), barW),
		cliui.PadLeft(cliui.Bold("SIZE", cliui.ColPrimary), 10),
		cliui.Bold("ACTIVITY", cliui.ColPrimary),
	)
	fmt.Println(header)
	fmt.Println("  " + cliui.Fg(strings.Repeat("─", totalLineW), cliui.ColBorder))

	for _, p := range projects {
		display := cliui.Truncate(names[p.Path], nameW)
		nameStyled := cliui.PadRight(cliui.Bold(display, cliui.ColText), nameW)
		if p.TotalSize < 250*1024*1024 {
			nameStyled = cliui.PadRight(cliui.Fg(display, cliui.ColSubtext), nameW)
		}

		// Emphasize parent prefix when qualified (e.g. "Diskx/src-tauri")
		if idx := strings.LastIndex(display, "/"); idx > 0 && cliui.ColorEnabled() {
			parent := display[:idx+1]
			leaf := display[idx+1:]
			nameStyled = cliui.PadRight(
				cliui.Fg(parent, cliui.ColMuted)+cliui.Bold(leaf, cliui.ColText),
				nameW,
			)
		}

		ecoLabel := cliui.PadRight(cliui.Fg(cliui.Truncate(engine.ShortEcosystem(p), ecoW), cliui.ColSubtext), ecoW)
		ratio := 0.0
		if maxSize > 0 {
			ratio = float64(p.TotalSize) / float64(maxSize)
		}
		bar := cliui.Bar(ratio, barW, cliui.SizeColor(p.TotalSize))
		sizeStyled := cliui.PadLeft(cliui.Bold(engine.FormatBytes(p.TotalSize), cliui.SizeColor(p.TotalSize)), 10)
		ageStyled := cliui.AgeText(p.LastModTime, staleDays)

		fmt.Printf("  %s  %s  %s  %s  %s  %s\n",
			cliui.EcoChip(p.Type),
			nameStyled,
			ecoLabel,
			bar,
			sizeStyled,
			ageStyled,
		)
	}

	fmt.Println("  " + cliui.Fg(strings.Repeat("─", totalLineW), cliui.ColBorder))
	fmt.Println()

	// Sort ecosystem aggregates for the summary card.
	ecos := make([]*ecoAgg, 0, len(ecoMap))
	for _, a := range ecoMap {
		ecos = append(ecos, a)
	}
	sort.Slice(ecos, func(i, j int) bool { return ecos[i].size > ecos[j].size })

	var summary strings.Builder
	summary.WriteString(fmt.Sprintf("%s %s  %s  %s %s",
		cliui.Fg("Total:", cliui.ColMuted),
		cliui.Bold(fmt.Sprintf("%d projects (%s)", len(projects), engine.FormatBytes(totalSize)), cliui.ColText),
		cliui.Fg("•", cliui.ColBorder),
		cliui.Fg(fmt.Sprintf("Stale (%dd+):", staleDays), cliui.ColMuted),
		cliui.Bold(fmt.Sprintf("%s (%d)", engine.FormatBytes(staleSize), staleCount), cliui.ColWarning),
	))
	summary.WriteString(fmt.Sprintf("  %s  %s",
		cliui.Fg("•", cliui.ColBorder),
		cliui.Fg(elapsed.Round(time.Millisecond).String(), cliui.ColMuted),
	))

	if len(ecos) > 0 {
		var parts []string
		limit := 4
		if showSummary {
			limit = len(ecos)
		}
		for i, e := range ecos {
			if i >= limit {
				break
			}
			pct := 0.0
			if totalSize > 0 {
				pct = float64(e.size) / float64(totalSize) * 100
			}
			parts = append(parts, fmt.Sprintf("%s %s %s",
				cliui.EcoChip(e.primary),
				cliui.Fg(e.label, cliui.ColSubtext),
				cliui.Fg(fmt.Sprintf("%s (%.0f%%)", engine.FormatBytes(e.size), pct), cliui.ColMuted),
			))
		}
		if showSummary {
			summary.WriteString("\n" + cliui.Fg("Breakdown:", cliui.ColMuted))
			for _, part := range parts {
				summary.WriteString("\n  " + part)
			}
		} else {
			summary.WriteString("\n" + cliui.Fg("Top:  ", cliui.ColMuted) + strings.Join(parts, cliui.Fg("  •  ", cliui.ColBorder)))
		}
	}

	targetHint := "."
	if len(scanPaths) > 0 {
		targetHint = scanPaths[0]
	}
	summary.WriteString("\n" + cliui.Fg("Next: ", cliui.ColMuted) +
		cliui.Fg("kessler "+targetHint, cliui.ColAccent) +
		cliui.Fg(" (interactive TUI)  •  ", cliui.ColMuted) +
		cliui.Fg("kessler clean "+targetHint+" --dry-run", cliui.ColAccent))

	fmt.Println(cliui.Card(summary.String(), 0, cliui.ColPrimary))
	fmt.Println()
}

func outputScanMarkdown(projects []engine.Project, scanPaths []string) {
	names := engine.BuildDisplayNames(projects, scanPaths)
	fmt.Println("| Project | Ecosystem | Size | Last Activity | Path |")
	fmt.Println("|---|---|---:|---|---|")
	var total int64
	for _, p := range projects {
		total += p.TotalSize
		fmt.Printf("| %s | %s | %s | %s | `%s` |\n",
			names[p.Path], engine.ShortEcosystem(p), engine.FormatBytes(p.TotalSize), engine.FormatAge(p.LastModTime), p.Path)
	}
	fmt.Printf("\n**Total:** %d projects, **%s** of debris\n", len(projects), engine.FormatBytes(total))
}

func outputScanCSV(projects []engine.Project) error {
	w := csv.NewWriter(os.Stdout)
	if err := w.Write([]string{"project", "path", "ecosystem", "size_bytes", "size_human", "last_activity", "workspace_root"}); err != nil {
		return err
	}
	for _, p := range projects {
		eco := strings.Join(p.Types, ";")
		if eco == "" {
			eco = p.Type
		}
		if err := w.Write([]string{
			filepath.Base(p.Path),
			p.Path,
			eco,
			strconv.FormatInt(p.TotalSize, 10),
			engine.FormatBytes(p.TotalSize),
			p.LastModTime.Format(time.RFC3339),
			p.WorkspaceRoot,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
