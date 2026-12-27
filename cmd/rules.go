package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/spf13/cobra"
)

const communityRulesURL = "https://raw.githubusercontent.com/hariharen9/kessler/main/community-rules.yaml"

type communityMeta struct {
	ETag      string    `json:"etag,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

var explainJSON bool

var rulesCmd = &cobra.Command{
	Use:   "rules",
	Short: "Manage, inspect, validate, and debug cleanup rules",
}

var rulesUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Fetch, validate, and atomically update community rules from GitHub",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("\n  🛰️  Checking for latest community rules...")

		metaPath := platform.CommunityMetaPath()
		var meta communityMeta
		if data, err := os.ReadFile(metaPath); err == nil {
			_ = json.Unmarshal(data, &meta)
		}

		req, err := http.NewRequest(http.MethodGet, communityRulesURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "kessler/"+Version)
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}

		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("failed to fetch rules: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotModified {
			fmt.Print("  ✅ Community rules are already up to date.\n\n")
			return nil
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("failed to fetch rules: server returned %s", resp.Status)
		}

		// Bound download size (2 MB max) to prevent abuse.
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return fmt.Errorf("failed to read response: %w", err)
		}

		// Strictly validate YAML and rule schema before overwriting local rules.
		cfg, err := engine.ParseConfig(body)
		if err != nil {
			return fmt.Errorf("downloaded rules are invalid YAML: %w", err)
		}
		if err := engine.ValidateConfig(cfg); err != nil {
			return fmt.Errorf("downloaded rules failed validation: %w", err)
		}

		destPath := platform.CommunityRulesPath()
		if err := platform.AtomicWriteFile(destPath, body, 0o644); err != nil {
			return fmt.Errorf("failed to write community rules: %w", err)
		}

		meta = communityMeta{
			ETag:      resp.Header.Get("ETag"),
			UpdatedAt: time.Now(),
		}
		if metaBytes, err := json.MarshalIndent(meta, "", "  "); err == nil {
			_ = platform.AtomicWriteFile(metaPath, metaBytes, 0o644)
		}

		fmt.Printf("  ✨ Updated %d community rule(s) at %s\n\n", len(cfg.Rules), destPath)
		return nil
	},
}

var rulesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all active rules (merged base + community + user)",
	RunE: func(cmd *cobra.Command, args []string) error {
		scanner, err := newScanner()
		if err != nil {
			return err
		}
		fmt.Printf("\n  Active rules (%d ecosystems, %d global targets, %d danger-zone patterns):\n\n",
			len(scanner.Config.Rules), len(scanner.Config.GlobalTargets), len(scanner.Config.DangerZone))
		for _, r := range scanner.Config.Rules {
			fmt.Printf("  %-24s  triggers: %s\n", r.Name, strings.Join(r.Triggers, ", "))
			fmt.Printf("  %-24s  targets:  %d\n", "", len(r.Targets))
		}
		fmt.Printf("\n  User rules path:      %s\n", platform.UserRulesPath())
		fmt.Printf("  Community rules path: %s\n\n", platform.CommunityRulesPath())
		return nil
	},
}

var rulesValidateCmd = &cobra.Command{
	Use:   "validate [file]",
	Short: "Validate merged rules or a specific rules YAML file",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			cfg, err := engine.ParseConfig(data)
			if err != nil {
				return fmt.Errorf("YAML error: %w", err)
			}
			if err := engine.ValidateConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("\n  ✅ %s is valid (%d rules, %d global targets)\n\n", args[0], len(cfg.Rules), len(cfg.GlobalTargets))
			return nil
		}

		scanner, err := newScanner()
		if err != nil {
			return err
		}
		fmt.Printf("\n  ✅ Merged rules are valid (%d rules, %d global targets, %d danger-zone patterns)\n\n",
			len(scanner.Config.Rules), len(scanner.Config.GlobalTargets), len(scanner.Config.DangerZone))
		return nil
	},
}

var rulesExplainCmd = &cobra.Command{
	Use:   "explain [path]",
	Short: "Explain why Kessler matched or skipped a directory",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signalContext()
		defer stop()

		target := "."
		if len(args) > 0 {
			target = args[0]
		}
		scanner, err := newScanner()
		if err != nil {
			return err
		}
		res, err := scanner.Explain(ctx, target)
		if err != nil {
			return err
		}
		if explainJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(res)
		}

		fmt.Printf("\n  🔍 EXPLAIN: %s\n", res.Path)
		fmt.Println("  " + strings.Repeat("─", 70))
		if res.IgnoredByMarker {
			fmt.Print("  Skipped: .kesslerignore marker file present.\n\n")
			return nil
		}
		if res.GitRoot != "" {
			fmt.Printf("  Git root    : %s\n", res.GitRoot)
		}
		if res.WorkspaceRoot != "" {
			fmt.Printf("  Workspace   : %s\n", res.WorkspaceRoot)
		}
		if len(res.MatchedRules) == 0 {
			fmt.Println("  Matched     : (none)")
		} else {
			fmt.Printf("  Matched     : %s\n", strings.Join(res.MatchedRules, ", "))
			fmt.Printf("  Triggers    : %s\n", strings.Join(res.MatchedTriggers, ", "))
		}

		if len(res.Targets) > 0 {
			fmt.Println("\n  Targets:")
			for _, t := range res.Targets {
				if t.Status == "missing" {
					continue
				}
				extra := t.Reason
				if t.Status == "cleanable" {
					extra = engine.FormatBytes(t.Size)
				}
				fmt.Printf("    %-14s %-22s [%s/%s]  %s\n", t.Status, filepath.Base(t.Path), t.Tier, t.Category, extra)
			}
		}
		if len(res.GitIgnoredDirs) > 0 {
			fmt.Printf("\n  Gitignored dirs (%d): %s\n", len(res.GitIgnoredDirs), strings.Join(res.GitIgnoredDirs, ", "))
		}
		fmt.Println()
		return nil
	},
}

func init() {
	rulesExplainCmd.Flags().BoolVarP(&explainJSON, "json", "j", false, "Output explanation as JSON")
	rulesCmd.AddCommand(rulesUpdateCmd, rulesListCmd, rulesValidateCmd, rulesExplainCmd)
	rootCmd.AddCommand(rulesCmd)
}
