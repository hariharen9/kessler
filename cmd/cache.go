package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/cliui"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

var (
	cacheJSON     bool
	cacheCategory string
	cacheDryRun   bool
	cacheForce    bool
)

var cacheCmd = &cobra.Command{
	Use:   "cache [list|clean]",
	Short: "Inspect and clean global caches, containers, AI models, and simulators",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signalContext()
		defer stop()

		action := "list"
		if len(args) > 0 {
			action = strings.ToLower(args[0])
		}
		if action != "list" && action != "clean" {
			return fmt.Errorf("unknown action %q (expected list or clean)", action)
		}

		caches := engine.ScanGlobalCaches(ctx, nil)
		if cacheCategory != "" {
			cat := strings.ToLower(strings.TrimSpace(cacheCategory))
			var filtered []engine.GlobalCache
			for _, c := range caches {
				if string(c.Category) == cat {
					filtered = append(filtered, c)
				}
			}
			caches = filtered
		}
		sort.Slice(caches, func(i, j int) bool { return caches[i].Size > caches[j].Size })

		if action == "list" {
			if cacheJSON {
				if caches == nil {
					caches = []engine.GlobalCache{}
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(caches)
			}
			if len(caches) == 0 {
				fmt.Println(cliui.Banner("GLOBAL CACHES", ""))
				fmt.Print("  No global caches found.\n\n")
				return nil
			}
			var maxSize, total int64
			for _, c := range caches {
				total += c.Size
				if c.Size > maxSize {
					maxSize = c.Size
				}
			}
			fmt.Println(cliui.Banner("GLOBAL CACHES", fmt.Sprintf("%d found  •  %s", len(caches), engine.FormatBytes(total))))
			fmt.Printf("  %s  %s  %s  %s  %s\n",
				cliui.PadRight(cliui.Bold("CACHE", cliui.ColPrimary), 18),
				cliui.PadRight(cliui.Bold("CATEGORY", cliui.ColPrimary), 15),
				cliui.PadRight(cliui.Bold("SHARE", cliui.ColPrimary), 10),
				cliui.PadLeft(cliui.Bold("SIZE", cliui.ColPrimary), 10),
				cliui.Bold("COMMAND", cliui.ColPrimary))
			fmt.Println("  " + cliui.Fg(strings.Repeat("─", 92), cliui.ColBorder))
			for _, c := range caches {
				ratio := 0.0
				if maxSize > 0 {
					ratio = float64(c.Size) / float64(maxSize)
				}
				flag := ""
				if c.Caution {
					flag = cliui.Bold(" ⚠", cliui.ColWarning)
				}
				fmt.Printf("  %s  %s  %s  %s  %s%s\n",
					cliui.PadRight(cliui.Bold(c.Name, cliui.ColText), 18),
					cliui.PadRight(cliui.Fg(string(c.Category), cliui.ColMuted), 15),
					cliui.Bar(ratio, 10, cliui.SizeColor(c.Size)),
					cliui.PadLeft(cliui.Bold(engine.FormatBytes(c.Size), cliui.SizeColor(c.Size)), 10),
					cliui.Fg(c.CleanCommand, cliui.ColAccent),
					flag)
			}
			fmt.Println("  " + cliui.Fg(strings.Repeat("─", 92), cliui.ColBorder))
			fmt.Printf("  %s %s  %s\n\n",
				cliui.Fg("Total:", cliui.ColMuted),
				cliui.Bold(engine.FormatBytes(total), cliui.ColText),
				cliui.Fg("(⚠ = caution / manual review recommended)", cliui.ColMuted))
			return nil
		}

		// action == "clean"
		var targets []engine.GlobalCache
		for _, c := range caches {
			if c.Caution && !cacheForce {
				fmt.Printf("  ⊘ Skipping %s (%s) — caution item (use --force to include)\n", c.Name, engine.FormatBytes(c.Size))
				continue
			}
			targets = append(targets, c)
		}
		if len(targets) == 0 {
			fmt.Print("\n  Nothing eligible to clean.\n\n")
			return nil
		}

		var total int64
		fmt.Printf("\n  Global caches to clean:\n")
		for _, c := range targets {
			total += c.Size
			fmt.Printf("    • %-18s %10s  → %s\n", c.Name, engine.FormatBytes(c.Size), c.CleanCommand)
		}
		fmt.Printf("\n  Total: %s\n", engine.FormatBytes(total))

		isTerminal := isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
		if cacheDryRun || (!cacheForce && !isTerminal) {
			fmt.Print("\n  ── DRY RUN (use --force to execute) ──\n\n")
			return nil
		}
		if !cacheForce {
			fmt.Printf("\n  Proceed with cleaning %d global cache(s)? [y/N] ", len(targets))
			input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if ans := strings.TrimSpace(strings.ToLower(input)); ans != "y" && ans != "yes" {
				fmt.Print("  Aborted.\n\n")
				return nil
			}
		}

		var freed int64
		failed := 0
		for _, c := range targets {
			if err := engine.CleanGlobalCache(ctx, c); err != nil {
				failed++
				fmt.Printf("  ✗ %s — %v\n", c.Name, err)
				continue
			}
			freed += c.Size
			engine.SaveCleanEntry(c.Name, c.Size)
			fmt.Printf("  ✓ %s (%s)\n", c.Name, engine.FormatBytes(c.Size))
		}
		fmt.Printf("\n  ✨ Done! Freed ~%s", engine.FormatBytes(freed))
		if failed > 0 {
			fmt.Printf(" (%d failed)", failed)
			fmt.Print("\n\n")
			return ExitCodeError{Code: 2}
		}
		fmt.Print("\n\n")
		return nil
	},
}

func init() {
	cacheCmd.Flags().BoolVarP(&cacheJSON, "json", "j", false, "Output as JSON")
	cacheCmd.Flags().StringVar(&cacheCategory, "category", "", "Filter by category: package-manager, build-cache, ide-cache, container, ai-model, simulator")
	cacheCmd.Flags().BoolVar(&cacheDryRun, "dry-run", false, "Preview global cache cleaning without deleting")
	cacheCmd.Flags().BoolVarP(&cacheForce, "force", "f", false, "Skip confirmation and include caution items")
	rootCmd.AddCommand(cacheCmd)
}
