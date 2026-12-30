package engine

import (
	"time"

	"github.com/hariharen9/kessler/internal/platform"
)

// Tier represents the risk level of cleaning an artifact.
type Tier string

const (
	TierSafe    Tier = "safe"
	TierDeep    Tier = "deep"
	TierDanger  Tier = "danger"
	TierIgnored Tier = "ignored"
)

// Category classifies what kind of disk artifact a target represents.
type Category string

const (
	CategoryCache   Category = "cache"
	CategoryDeps    Category = "deps"
	CategoryBuild   Category = "build"
	CategoryTemp    Category = "temp"
	CategoryIgnored Category = "ignored"
)

// RuleTarget describes a cleanable path inside a matched project directory.
type RuleTarget struct {
	Path     string   `yaml:"path"`
	Tier     Tier     `yaml:"tier"`
	Category Category `yaml:"category,omitempty"`
	// EachDirHas guards names that can also hold source. The target only counts when every
	// folder directly inside it contains a file matching this pattern.
	EachDirHas string `yaml:"each_dir_has,omitempty"`
}

// Rule matches project directories via trigger files and defines cleanable targets.
type Rule struct {
	Name     string       `yaml:"name"`
	Triggers []string     `yaml:"triggers"`
	Targets  []RuleTarget `yaml:"targets"`
}

// Config is the parsed YAML configuration combining rules, global targets, and danger zone.
type Config struct {
	SchemaVersion int          `yaml:"schema_version,omitempty"`
	Rules         []Rule       `yaml:"rules"`
	GlobalTargets []RuleTarget `yaml:"global_targets,omitempty"`
	DangerZone    []string     `yaml:"danger_zone"`
}

// Artifact is a concrete file or directory discovered during a scan.
type Artifact struct {
	Path     string
	RelPath  string
	Size     int64
	Tier     Tier
	Category Category
	ModTime  time.Time
	RuleName string
}

// Project represents a detected development project and its cleanable artifacts.
type Project struct {
	Path            string
	Type            string   // Primary ecosystem label (or combined display label)
	Types           []string // All matched ecosystem rule names
	WorkspaceRoot   string   // Enclosing monorepo/workspace root if detected
	GitRoot         string   // Enclosing git repository root if inside a git repo
	Artifacts       []Artifact
	TotalSize       int64
	LastModTime     time.Time // Best activity timestamp (source mtime / git commit, falling back to artifact mtime)
	SourceModTime   time.Time
	ArtifactModTime time.Time
}

// ScanOptions configures optional scanner behaviors.
type ScanOptions struct {
	IncludeGlobalTargets bool
}

// ScanProgress reports live progress during a scan.
type ScanProgress struct {
	DirsChecked   int
	ProjectsFound int
	CurrentDir    string
	LatestProject string
	TotalSize     int64
	Elapsed       time.Duration
}

// FilterOptions controls post-scan filtering for CLI and TUI views.
type FilterOptions struct {
	IncludeDeep bool
	ShowIgnored bool
	MinSize     int64
	OlderThan   time.Duration
	Categories  []Category // Empty means all categories
	Types       []string   // Empty means all ecosystem names (case-insensitive substring match)
}

// ExplainTarget describes how a single candidate target was evaluated for a project path.
type ExplainTarget struct {
	Path     string   `json:"path"`
	Tier     Tier     `json:"tier"`
	Category Category `json:"category"`
	RuleName string   `json:"ruleName"`
	Status   string   `json:"status"` // "cleanable", "danger-zone", "not-generated", "git-tracked", "git-unverified", "symlink-escape", "missing", "empty", "danger-content"
	Reason   string   `json:"reason,omitempty"`
	Size     int64    `json:"size,omitempty"`
}

// ExplainResult explains why Kessler matched (or skipped) a directory.
type ExplainResult struct {
	Path            string          `json:"path"`
	MatchedRules    []string        `json:"matchedRules"`
	MatchedTriggers []string        `json:"matchedTriggers"`
	GitRoot         string          `json:"gitRoot,omitempty"`
	WorkspaceRoot   string          `json:"workspaceRoot,omitempty"`
	IgnoredByMarker bool            `json:"ignoredByMarker"`
	Targets         []ExplainTarget `json:"targets"`
	GitIgnoredDirs  []string        `json:"gitIgnoredDirs,omitempty"`
}

// ActiveProcess is re-exported from internal/platform.
type ActiveProcess = platform.ActiveProcess

// ProcessSnapshot is re-exported from internal/platform.
type ProcessSnapshot = platform.ProcessSnapshot

// SnapshotActiveProcesses captures all active process CWDs once.
func SnapshotActiveProcesses() *ProcessSnapshot {
	return platform.SnapshotActiveProcesses()
}

// GetActiveProcessesInPath returns active processes whose CWD is inside targetPath.
func GetActiveProcessesInPath(targetPath string) []ActiveProcess {
	return platform.SnapshotActiveProcesses().InPath(targetPath)
}

// MoveToTrash moves a file or directory to the OS trash/recycle bin.
func MoveToTrash(absPath string) error {
	return platform.MoveToTrash(absPath)
}
