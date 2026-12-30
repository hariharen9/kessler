package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/config"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/hariharen9/kessler/internal/tui"
	"github.com/spf13/cobra"
)

var (
	// RulesData is embedded from assets/default-rules.yaml by main.go.
	RulesData []byte
	// CommunityRulesData is loaded from community-rules.yaml if present.
	CommunityRulesData []byte
	// UserRulesData is loaded from user rules.yaml if present.
	UserRulesData []byte
	// Version and Commit are injected via GoReleaser ldflags.
	Version = "dev"
	Commit  = "none"

	userConfig           config.UserConfig
	configPathFlag       string
	themeFlag            string
	deep                 bool
	excludes             []string
	includeGlobalTargets bool
)

// ExitCodeError lets subcommands return explicit non-zero exit codes (e.g. 2 for blocked/partial).
type ExitCodeError struct {
	Code int
	Msg  string
}

func (e ExitCodeError) Error() string { return e.Msg }

var rootCmd = &cobra.Command{
	Use:           "kessler [paths...]",
	Short:         "🛰️ Kessler — Clear the orbital debris from your filesystem",
	SilenceUsage:  true,
	SilenceErrors: true,
	Long: `Kessler is a fast, safety-first CLI and TUI that finds and safely sweeps away
runtime artifacts, build caches, global package caches, and unused toolchains
without ever touching your source code.

Run without a subcommand to launch the interactive TUI dashboard.
Custom config and rules live in ` + platform.ConfigDir(),
	Args:              cobra.ArbitraryArgs,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error { return loadSettings(cmd) },
	RunE: func(cmd *cobra.Command, args []string) error {
		scanPaths := resolveScanPaths(args)

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		model := tui.InitialModel(tui.Options{
			ScanPaths:            scanPaths,
			IncludeDeep:          deep,
			ShowIgnored:          userConfig.ShowIgnored,
			IncludeGlobalTargets: includeGlobalTargets,
			StaleDays:            userConfig.StaleDays,
			Editor:               userConfig.Editor,
			Theme:                userConfig.Theme,
			RulesData:            RulesData,
			CommunityRulesData:   CommunityRulesData,
			UserRulesData:        UserRulesData,
			Exclusions:           excludes,
			ParentCtx:            ctx,
		})

		p := tea.NewProgram(model, tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("TUI error: %w", err)
		}
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&deep, "deep", "d", false, "Include deep-tier artifacts (builds, binaries, IDE dirs)")
	rootCmd.PersistentFlags().StringSliceVarP(&excludes, "exclude", "e", []string{}, "Exclude paths matching these patterns (repeatable)")
	rootCmd.PersistentFlags().BoolVar(&includeGlobalTargets, "include-global-targets", false, "Also detect OS/editor junk (.DS_Store, Thumbs.db, .vscode, .idea)")
	rootCmd.PersistentFlags().StringVar(&configPathFlag, "config", "", "Path to custom config.yaml")
	rootCmd.PersistentFlags().StringVar(&themeFlag, "theme", "", "TUI color theme (nebula, nord, dracula, catppuccin, tokyo)")
}

// loadSettings reads config.yaml and the rule files, letting command-line flags win.
func loadSettings(cmd *cobra.Command) error {
	cfg, _, err := config.Load(configPathFlag)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	userConfig = cfg

	if !cmd.Flags().Changed("deep") && cfg.Deep {
		deep = cfg.Deep
	}
	if !cmd.Flags().Changed("include-global-targets") && cfg.IncludeGlobalTargets {
		includeGlobalTargets = cfg.IncludeGlobalTargets
	}
	if len(cfg.Excludes) > 0 {
		excludes = append(append([]string(nil), cfg.Excludes...), excludes...)
	}
	if themeFlag != "" {
		userConfig.Theme = themeFlag
	}

	if CommunityRulesData, err = readRules("community-rules.yaml"); err != nil {
		return err
	}
	UserRulesData, err = readRules("rules.yaml")
	return err
}

func resolveScanPaths(args []string) []string {
	if len(args) > 0 {
		return args
	}
	if len(userConfig.DefaultPaths) > 0 {
		return userConfig.DefaultPaths
	}
	return []string{"."}
}

// readRules returns nil when there is no such file. Any other problem is an error, because going on
// without the rules would drop the protections in them.
func readRules(name string) ([]byte, error) {
	data, _, err := platform.ReadConfigFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read rules: %w", err)
	}
	return data, nil
}

// warnUnverified says on stderr which repositories were left alone because git could not check them.
func warnUnverified(repos []string) {
	const max = 5
	for i, repo := range repos {
		if i == max {
			fmt.Fprintf(os.Stderr, "  ⚠️  and %d more\n", len(repos)-max)
			break
		}
		fmt.Fprintln(os.Stderr, "  ⚠️  "+engine.UnverifiedMessage(repo))
	}
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func newScanner() (*engine.Scanner, error) {
	return engine.NewScannerMerged(RulesData, CommunityRulesData, UserRulesData, excludes)
}

// Execute runs the root Cobra command and handles custom exit codes cleanly.
func Execute() {
	prepareConsole(os.Args[1:])
	if err := rootCmd.Execute(); err != nil {
		var exitErr ExitCodeError
		if errors.As(err, &exitErr) {
			if exitErr.Msg != "" {
				fmt.Fprintln(os.Stderr, "Error:", exitErr.Msg)
			}
			os.Exit(exitErr.Code)
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
