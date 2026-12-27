package config

import (
	"errors"
	"os"

	"github.com/hariharen9/kessler/internal/platform"
	"gopkg.in/yaml.v3"
)

// DaemonConfig controls scheduled background sweep behavior.
type DaemonConfig struct {
	ThresholdGB float64  `yaml:"threshold_gb"`
	StaleDays   int      `yaml:"stale_days"`
	DryRun      bool     `yaml:"dry_run"`
	Paths       []string `yaml:"paths"`
}

// UserConfig stores persistent user preferences in config.yaml.
type UserConfig struct {
	DefaultPaths         []string     `yaml:"default_paths"`
	Excludes             []string     `yaml:"excludes"`
	StaleDays            int          `yaml:"stale_days"`
	Deep                 bool         `yaml:"deep"`
	ShowIgnored          bool         `yaml:"show_ignored"`
	IncludeGlobalTargets bool         `yaml:"include_global_targets"`
	Editor               string       `yaml:"editor"`
	Theme                string       `yaml:"theme"`
	Daemon               DaemonConfig `yaml:"daemon"`
}

// Default returns sensible zero-config defaults.
func Default() UserConfig {
	return UserConfig{
		StaleDays:            30,
		Deep:                 false,
		ShowIgnored:          false,
		IncludeGlobalTargets: false,
		Editor:               "auto",
		Theme:                "nebula",
		Daemon: DaemonConfig{
			ThresholdGB: 1.0,
			StaleDays:   10,
			DryRun:      false,
		},
	}
}

// Load reads config.yaml if present, merging onto defaults.
// Missing config files are not an error.
func Load(explicitPath string) (UserConfig, string, error) {
	cfg := Default()

	var data []byte
	var path string
	var err error

	if explicitPath != "" {
		path = explicitPath
		data, err = os.ReadFile(explicitPath)
		if err != nil {
			return cfg, path, err
		}
	} else {
		data, path, err = platform.ReadConfigFile("config.yaml")
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return cfg, path, nil
			}
			return cfg, path, err
		}
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, path, err
	}

	// Apply safe floor defaults for unset numeric values.
	if cfg.StaleDays <= 0 {
		cfg.StaleDays = 30
	}
	if cfg.Theme == "" {
		cfg.Theme = "nebula"
	}
	if cfg.Editor == "" {
		cfg.Editor = "auto"
	}
	if cfg.Daemon.ThresholdGB <= 0 {
		cfg.Daemon.ThresholdGB = 1.0
	}
	if cfg.Daemon.StaleDays <= 0 {
		cfg.Daemon.StaleDays = 10
	}
	return cfg, path, nil
}
