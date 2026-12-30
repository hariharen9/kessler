package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hariharen9/kessler/internal/platform"
)

// CleanMode chooses between recoverable OS trash and permanent deletion.
type CleanMode string

const (
	CleanModeTrash     CleanMode = "trash"
	CleanModePermanent CleanMode = "permanent"
)

// CleanItem describes a single artifact scheduled for deletion along with its owning project root.
type CleanItem struct {
	ProjectRoot string
	Artifact    Artifact
}

// CleanRequest configures a unified clean operation shared by CLI, TUI, and daemon.
type CleanRequest struct {
	Items           []CleanItem
	Mode            CleanMode
	DryRun          bool
	AllowActive     bool
	DangerZone      []string
	ProcessSnapshot *ProcessSnapshot
	Trash           func(absPath string) error // used by CleanModeTrash; nil means platform.MoveToTrash
	OnProgress      func(done, total int, item CleanItem, res ItemResult)
}

// ItemStatus reports the outcome for a single artifact.
type ItemStatus string

const (
	StatusCleaned ItemStatus = "cleaned"
	StatusDryRun  ItemStatus = "dry-run"
	StatusBlocked ItemStatus = "blocked"
	StatusFailed  ItemStatus = "failed"
)

// ItemResult holds the outcome for one CleanItem.
type ItemResult struct {
	Item   CleanItem  `json:"item"`
	Status ItemStatus `json:"status"`
	Reason string     `json:"reason,omitempty"`
	Err    error      `json:"-"`
}

// CleanResult summarizes an entire clean run.
type CleanResult struct {
	Items           []ItemResult               `json:"items"`
	FreedSpace      int64                      `json:"freedSpace"`
	CleanedCount    int                        `json:"cleanedCount"`
	FailedCount     int                        `json:"failedCount"`
	BlockedCount    int                        `json:"blockedCount"`
	BlockedProjects map[string][]ActiveProcess `json:"blockedProjects,omitempty"`
	FailedItems     []CleanItem                `json:"-"`
}

// Clean executes a safe cleanup across all requested items, re-verifying danger_zone,
// symlink containment, and (optionally) active processes right before touching disk.
func Clean(ctx context.Context, req CleanRequest) CleanResult {
	if ctx == nil {
		ctx = context.Background()
	}
	mode := req.Mode
	if mode == "" {
		mode = CleanModeTrash
	}
	trash := req.Trash
	if trash == nil {
		trash = platform.MoveToTrash
	}
	dangerZone := unionStrings(req.DangerZone, HardcodedDangerZone)

	snap := req.ProcessSnapshot
	if !req.AllowActive && snap == nil && !req.DryRun {
		snap = platform.SnapshotActiveProcesses()
	}

	result := CleanResult{
		Items:           make([]ItemResult, 0, len(req.Items)),
		BlockedProjects: make(map[string][]ActiveProcess),
	}

	// Precompute active processes per project root once.
	if !req.AllowActive && snap != nil && !req.DryRun {
		checked := make(map[string]bool, len(req.Items))
		for _, item := range req.Items {
			if item.ProjectRoot == "" || checked[item.ProjectRoot] {
				continue
			}
			checked[item.ProjectRoot] = true
			if procs := snap.InPath(item.ProjectRoot); len(procs) > 0 {
				result.BlockedProjects[item.ProjectRoot] = procs
			}
		}
	}

	total := len(req.Items)
	for i, item := range req.Items {
		if ctx.Err() != nil {
			res := ItemResult{Item: item, Status: StatusBlocked, Reason: "cancelled"}
			result.Items = append(result.Items, res)
			result.BlockedCount++
			continue
		}

		res := cleanSingleItem(item, mode, trash, req.DryRun, req.AllowActive, dangerZone, result.BlockedProjects)
		result.Items = append(result.Items, res)

		switch res.Status {
		case StatusCleaned:
			result.CleanedCount++
			result.FreedSpace += item.Artifact.Size
		case StatusBlocked:
			result.BlockedCount++
		case StatusFailed:
			result.FailedCount++
			result.FailedItems = append(result.FailedItems, item)
		}

		if req.OnProgress != nil {
			req.OnProgress(i+1, total, item, res)
		}
	}

	return result
}

func cleanSingleItem(item CleanItem, mode CleanMode, trash func(string) error, dryRun, allowActive bool, dangerZone []string, blockedProjects map[string][]ActiveProcess) ItemResult {
	art := item.Artifact
	if art.Tier == TierDanger {
		return ItemResult{Item: item, Status: StatusBlocked, Reason: "danger-tier artifact"}
	}

	rel := art.RelPath
	if rel == "" && item.ProjectRoot != "" {
		if r, err := filepath.Rel(item.ProjectRoot, art.Path); err == nil {
			rel = NormalizeTargetPath(r)
		}
	}
	if rel == "" {
		rel = filepath.Base(art.Path)
	}

	if dangerous, matched := IsDangerZone(rel, dangerZone); dangerous {
		return ItemResult{Item: item, Status: StatusBlocked, Reason: fmt.Sprintf("danger_zone match (%s)", matched)}
	}

	if item.ProjectRoot != "" && !IsWithinRoot(item.ProjectRoot, art.Path) {
		return ItemResult{Item: item, Status: StatusBlocked, Reason: "path escapes project root (symlink guard)"}
	}

	if !allowActive && item.ProjectRoot != "" {
		if procs, blocked := blockedProjects[item.ProjectRoot]; blocked && len(procs) > 0 {
			return ItemResult{Item: item, Status: StatusBlocked, Reason: fmt.Sprintf("active process (%s, PID %d)", procs[0].Name, procs[0].PID)}
		}
	}

	if dryRun {
		return ItemResult{Item: item, Status: StatusDryRun}
	}

	absPath, err := filepath.Abs(art.Path)
	if err != nil {
		return ItemResult{Item: item, Status: StatusFailed, Reason: err.Error(), Err: err}
	}

	var delErr error
	if mode == CleanModePermanent {
		delErr = os.RemoveAll(absPath)
	} else {
		delErr = trash(absPath)
	}
	if delErr != nil {
		return ItemResult{Item: item, Status: StatusFailed, Reason: delErr.Error(), Err: delErr}
	}
	return ItemResult{Item: item, Status: StatusCleaned}
}
