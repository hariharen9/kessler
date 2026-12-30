package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/cliui"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

var (
	cleanForce          bool
	cleanConfirm        bool
	cleanPermanent      bool
	cleanDryRun         bool
	cleanJSON           bool
	cleanMinSize        string
	cleanOlderThan      string
	cleanIncludeIgnored bool
	cleanCategories     []string
	cleanTypes          []string
)

var cleanCmd = &cobra.Command{
	Use:   "clean [paths...]",
	Short: "Non-interactively clean project artifacts",
	Long: `Scan and clean build artifacts without the TUI.

Kessler defaults to a dry-run preview in non-interactive environments:
- Interactive terminal: previews targets and prompts [y/N].
- Scripts / CI: requires --confirm or --force to delete.

Exit codes:
  0  Success (or dry-run / aborted cleanly)
  1  Configuration, rule, or scan error
  2  Blocked by active processes or partial deletion failure`,
	RunE: runClean,
}

func init() {
	cleanCmd.Flags().BoolVarP(&cleanForce, "force", "f", false, "Skip confirmation prompts and active-process blocks")
	cleanCmd.Flags().BoolVarP(&cleanConfirm, "confirm", "c", false, "Confirm execution (bypass dry-run in scripts)")
	cleanCmd.Flags().BoolVarP(&cleanPermanent, "permanent", "p", false, "Permanently delete instead of moving to OS Trash")
	cleanCmd.Flags().BoolVar(&cleanDryRun, "dry-run", false, "Show what would be cleaned without deleting")
	cleanCmd.Flags().BoolVarP(&cleanJSON, "json", "j", false, "Output structured clean report as JSON")
	cleanCmd.Flags().StringVarP(&cleanMinSize, "min-size", "m", "", "Only clean projects above this size (e.g. 100MB, 1GB)")
	cleanCmd.Flags().StringVarP(&cleanOlderThan, "older-than", "o", "", "Only clean projects untouched for N days (e.g. 30d)")
	cleanCmd.Flags().BoolVar(&cleanIncludeIgnored, "include-ignored", false, "Include gitignored directories in cleaning")
	cleanCmd.Flags().StringSliceVar(&cleanCategories, "category", nil, "Filter by category: cache, deps, build, temp, ignored")
	cleanCmd.Flags().StringSliceVar(&cleanTypes, "type", nil, "Filter by ecosystem name (substring, repeatable)")

	rootCmd.AddCommand(cleanCmd)
}

func runClean(cmd *cobra.Command, args []string) error {
	ctx, stop := signalContext()
	defer stop()

	scanPaths := resolveScanPaths(args)
	scanner, err := newScanner()
	if err != nil {
		return fmt.Errorf("failed to load rules: %w", err)
	}

	if !cleanJSON {
		fmt.Println("\n  🛰️  Scanning for debris...")
	}
	start := time.Now()
	projects, err := scanner.Scan(ctx, scanPaths, engine.ScanOptions{
		IncludeGlobalTargets: includeGlobalTargets,
	}, nil)
	if err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}
	unverified := scanner.UnverifiedRepos()
	warnUnverified(unverified)

	opts, err := buildFilterOptions(deep, cleanIncludeIgnored, cleanMinSize, cleanOlderThan, cleanCategories, cleanTypes)
	if err != nil {
		return err
	}

	filtered := engine.FilterProjects(projects, opts)
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].TotalSize > filtered[j].TotalSize
	})

	if len(filtered) == 0 {
		if cleanJSON {
			return json.NewEncoder(os.Stdout).Encode(engine.CleanResult{Items: []engine.ItemResult{}})
		}
		if len(unverified) == 0 {
			fmt.Print("  No project artifacts match the current filters. Orbit is clear! 🛰️\n\n")
		} else {
			fmt.Print("  Nothing found in the projects Kessler could check.\n\n")
		}
		return nil
	}

	var items []engine.CleanItem
	var totalSize int64
	for _, p := range filtered {
		for _, a := range p.Artifacts {
			items = append(items, engine.CleanItem{
				ProjectRoot: p.Path,
				Artifact:    a,
			})
			totalSize += a.Size
		}
	}

	mode := engine.CleanModeTrash
	if cleanPermanent {
		mode = engine.CleanModePermanent
	}

	if !cleanJSON {
		names := engine.BuildDisplayNames(filtered, scanPaths)
		modeLabel := "Safe mode"
		if deep {
			modeLabel = "Deep mode"
		}
		fmt.Println(cliui.Banner("CLEAN", fmt.Sprintf("%d projects  •  %s  •  %s", len(filtered), engine.FormatBytes(totalSize), modeLabel)))
		for _, p := range filtered {
			fmt.Printf("  %s %s  %s  %s\n",
				cliui.EcoChip(p.Type),
				cliui.Bold(names[p.Path], cliui.ColText),
				cliui.Fg("("+engine.ShortEcosystem(p)+")", cliui.ColMuted),
				cliui.Bold(engine.FormatBytes(p.TotalSize), cliui.SizeColor(p.TotalSize)))
			for _, a := range p.Artifacts {
				rel := a.RelPath
				if rel == "" {
					rel = filepath.Base(a.Path)
				}
				fmt.Printf("     %s %s %s %s\n",
					cliui.Fg("└─", cliui.ColBorder),
					cliui.Fg(rel, cliui.ColSubtext),
					cliui.Fg(fmt.Sprintf("[%s/%s]", a.Tier, a.Category), cliui.ColMuted),
					cliui.Fg(engine.FormatBytes(a.Size), cliui.SizeColor(a.Size)))
			}
		}
		fmt.Printf("\n  %s %s\n", cliui.Fg("Total:", cliui.ColMuted), cliui.Bold(fmt.Sprintf("%d artifacts, %s", len(items), engine.FormatBytes(totalSize)), cliui.ColText))
	}

	isTerminal := isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
	shouldDryRun := cleanDryRun || (!cleanForce && !cleanConfirm && !isTerminal)

	if shouldDryRun {
		res := engine.Clean(ctx, engine.CleanRequest{
			Items:      items,
			Mode:       mode,
			DryRun:     true,
			DangerZone: scanner.Config.DangerZone,
		})
		if cleanJSON {
			return json.NewEncoder(os.Stdout).Encode(res)
		}
		if cleanDryRun {
			fmt.Print("\n  ── DRY RUN (no files were deleted) ──\n\n")
		} else {
			fmt.Println("\n  ── DRY RUN (no --force or --confirm flag in non-interactive mode) ──")
			fmt.Print("  Use --confirm to execute this cleaning in scripts.\n\n")
		}
		return nil
	}

	if !cleanForce && !cleanConfirm && isTerminal {
		prompt := "Proceed with cleaning?"
		switch {
		case deep && cleanIncludeIgnored:
			prompt = "⚠️  Deep clean + gitignored directories. Proceed?"
		case deep:
			prompt = "⚠️  Deep clean includes builds & binaries. Proceed?"
		case cleanIncludeIgnored:
			prompt = "⚠️  Includes gitignored directories. Proceed?"
		}
		fmt.Printf("\n  %s [y/N] ", prompt)
		input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if ans := strings.TrimSpace(strings.ToLower(input)); ans != "y" && ans != "yes" {
			fmt.Print("  Aborted. No files were deleted.\n\n")
			return nil
		}
	}

	// Single cached OS process table snapshot for all projects.
	snap := engine.SnapshotActiveProcesses()
	allowActive := cleanForce

	if !allowActive {
		var activeProjects []string
		for _, p := range filtered {
			if procs := snap.InPath(p.Path); len(procs) > 0 {
				activeProjects = append(activeProjects, p.Path)
				if !cleanJSON {
					fmt.Printf("\n  ⚠️  ACTIVE PROCESSES in %s:\n", filepath.Base(p.Path))
					for _, proc := range procs {
						fmt.Printf("     └─ %s (PID: %d)\n", proc.Name, proc.PID)
					}
				}
			}
		}
		if len(activeProjects) > 0 {
			if isTerminal && !cleanJSON {
				fmt.Printf("\n  ⚠️  Proceed with cleaning active projects? [y/N] ")
				input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if ans := strings.TrimSpace(strings.ToLower(input)); ans == "y" || ans == "yes" {
					allowActive = true
				} else {
					fmt.Print("  Aborted. No files were deleted.\n\n")
					return nil
				}
			} else if !cleanJSON {
				fmt.Println("\n  ❌ Active processes detected. Re-run with --force to override.")
				return ExitCodeError{Code: 2}
			}
		}
	}

	if !cleanJSON {
		method := "moving to Trash"
		if mode == engine.CleanModePermanent {
			method = "permanently deleting"
		}
		fmt.Printf("\n  🧹 Cleaning %d artifacts (%s)...\n\n", len(items), method)
	}

	var progress func(done, total int, item engine.CleanItem, res engine.ItemResult)
	if !cleanJSON {
		progress = func(done, total int, item engine.CleanItem, res engine.ItemResult) {
			name := item.Artifact.RelPath
			if name == "" {
				name = filepath.Base(item.Artifact.Path)
			}
			switch res.Status {
			case engine.StatusCleaned:
				fmt.Printf("  ✓ %s (%s)\n", name, engine.FormatBytes(item.Artifact.Size))
			case engine.StatusBlocked:
				fmt.Printf("  ⊘ %s — blocked: %s\n", name, res.Reason)
			case engine.StatusFailed:
				fmt.Printf("  ✗ %s — %s\n", name, res.Reason)
			}
		}
	}

	res := engine.Clean(ctx, engine.CleanRequest{
		Items:           items,
		Mode:            mode,
		AllowActive:     allowActive,
		DangerZone:      scanner.Config.DangerZone,
		ProcessSnapshot: snap,
		OnProgress:      progress,
	})

	// Retry failed trash operations permanently only when --force is explicitly set.
	if res.FailedCount > 0 && mode == engine.CleanModeTrash && cleanForce {
		if !cleanJSON {
			fmt.Println("\n  Retrying failed trash items with permanent deletion (--force)...")
		}
		retryRes := engine.Clean(ctx, engine.CleanRequest{
			Items:           res.FailedItems,
			Mode:            engine.CleanModePermanent,
			AllowActive:     true,
			DangerZone:      scanner.Config.DangerZone,
			ProcessSnapshot: snap,
			OnProgress:      progress,
		})
		res.FreedSpace += retryRes.FreedSpace
		res.CleanedCount += retryRes.CleanedCount
		res.FailedCount = retryRes.FailedCount
		res.FailedItems = retryRes.FailedItems
	}

	engine.SaveEntry(engine.ScanHistoryEntry{
		Timestamp:    time.Now(),
		Action:       engine.ActionClean,
		ScanPath:     strings.Join(scanPaths, ", "),
		ProjectCount: len(filtered),
		TotalSize:    totalSize,
		FreedSpace:   res.FreedSpace,
		DurationMs:   time.Since(start).Milliseconds(),
	})

	if cleanJSON {
		if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
			return err
		}
	} else {
		fmt.Printf("\n  ✨ Done! Freed %s (%d cleaned", engine.FormatBytes(res.FreedSpace), res.CleanedCount)
		if res.BlockedCount > 0 {
			fmt.Printf(", %d blocked", res.BlockedCount)
		}
		if res.FailedCount > 0 {
			fmt.Printf(", %d failed", res.FailedCount)
		}
		fmt.Print(")\n\n")
		if res.FailedCount > 0 && mode == engine.CleanModeTrash && !cleanForce {
			fmt.Printf("  ⚠️  %d item(s) could not be moved to Trash. Use --permanent to delete directly.\n\n", res.FailedCount)
		}
	}

	if res.FailedCount > 0 || res.BlockedCount > 0 {
		return ExitCodeError{Code: 2}
	}
	return nil
}
