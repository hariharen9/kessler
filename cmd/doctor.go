package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/cliui"
	"github.com/spf13/cobra"
)

var doctorJSON bool

var doctorCmd = &cobra.Command{
	Use:   "doctor [paths...]",
	Short: "Audit unused toolchain versions (nvm, fnm, rustup, pyenv, rbenv, SDKMAN, asdf, mise)",
	Long: `Scans your projects for pinned runtime versions (.nvmrc, .node-version,
.python-version, .ruby-version, rust-toolchain.toml, .sdkmanrc, .tool-versions)
and compares them against installed toolchains, reporting real disk usage for
every version that appears unused.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signalContext()
		defer stop()

		scanPaths := resolveScanPaths(args)
		scanner, err := newScanner()
		if err != nil {
			return fmt.Errorf("failed to load rules: %w", err)
		}

		projects, err := scanner.Scan(ctx, scanPaths, engine.ScanOptions{}, nil)
		if err != nil {
			return fmt.Errorf("scan failed: %w", err)
		}

		toolchains := engine.GetUnusedToolchains(ctx, projects)
		if doctorJSON {
			if toolchains == nil {
				toolchains = []engine.Toolchain{}
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(toolchains)
		}

		if len(toolchains) == 0 {
			fmt.Println(cliui.Banner("DOCTOR", fmt.Sprintf("checked %d projects", len(projects))))
			fmt.Print("  " + cliui.Fg("All installed toolchains look active or none were detected. Orbit is healthy!", cliui.ColSuccess) + "\n\n")
			return nil
		}

		fmt.Println(cliui.Banner("DOCTOR", fmt.Sprintf("checked %d projects", len(projects))))
		fmt.Println("  " + cliui.Fg(strings.Repeat("─", 82), cliui.ColBorder))

		var grandTotal int64
		for _, tc := range toolchains {
			grandTotal += tc.Reclaimable
			fmt.Printf("\n  %s %s  %s\n",
				cliui.Bold(tc.Name, cliui.ColText),
				cliui.Fg("("+tc.Manager+")", cliui.ColAccent),
				cliui.Bold(fmt.Sprintf("%d unused • %s reclaimable", len(tc.UnusedVersions), engine.FormatBytes(tc.Reclaimable)), cliui.ColWarning))
			if tc.ActiveVersion != "" {
				fmt.Printf("  %s %s\n", cliui.Fg("Active:", cliui.ColMuted), cliui.Fg(tc.ActiveVersion, cliui.ColSuccess))
			}
			var maxV int64
			for _, v := range tc.UnusedVersions {
				if v.Size > maxV {
					maxV = v.Size
				}
			}
			for _, v := range tc.UnusedVersions {
				ratio := 0.0
				if maxV > 0 {
					ratio = float64(v.Size) / float64(maxV)
				}
				fmt.Printf("    %s  %s  %s  %s\n",
					cliui.PadRight(cliui.Fg(v.Name, cliui.ColSubtext), 24),
					cliui.Bar(ratio, 8, cliui.SizeColor(v.Size)),
					cliui.PadLeft(cliui.Bold(engine.FormatBytes(v.Size), cliui.SizeColor(v.Size)), 10),
					cliui.Fg("→ "+v.UninstallCmd, cliui.ColAccent))
			}
		}

		fmt.Println("\n  " + cliui.Fg(strings.Repeat("─", 82), cliui.ColBorder))
		fmt.Printf("  %s %s\n\n", cliui.Fg("Total reclaimable:", cliui.ColMuted), cliui.Bold(engine.FormatBytes(grandTotal), cliui.ColWarning))
		return nil
	},
}

func init() {
	doctorCmd.Flags().BoolVarP(&doctorJSON, "json", "j", false, "Output report as JSON")
	rootCmd.AddCommand(doctorCmd)
}
