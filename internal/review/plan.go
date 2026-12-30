package review

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/hariharen9/kessler/engine"
)

// Scan is everything learned about the folder the user right-clicked.
type Scan struct {
	Folder     string
	Projects   []engine.Project
	Unverified []string // repositories git could not check
	Procs      *engine.ProcessSnapshot
	DangerZone []string
}

// Plan is what one press of the clean button would remove.
type Plan struct {
	Folder   string
	Projects []engine.Project // largest first
	Items    []engine.CleanItem
	Total    int64
	Active   map[string][]engine.ActiveProcess // by project path, as shown to the user
}

// Plan selects the safe items, plus builds and binaries when deep is set.
func (s Scan) Plan(deep bool) Plan {
	p := Plan{
		Folder:   s.Folder,
		Projects: engine.FilterProjects(s.Projects, engine.FilterOptions{IncludeDeep: deep}),
		Active:   make(map[string][]engine.ActiveProcess),
	}
	sort.SliceStable(p.Projects, func(i, j int) bool { return p.Projects[i].TotalSize > p.Projects[j].TotalSize })
	for _, project := range p.Projects {
		p.Total += project.TotalSize
		p.Items = append(p.Items, cleanItems(project)...)
		if active := s.Procs.InPath(project.Path); len(active) > 0 {
			p.Active[project.Path] = active
		}
	}
	return p
}

func cleanItems(p engine.Project) []engine.CleanItem {
	items := make([]engine.CleanItem, 0, len(p.Artifacts))
	for _, a := range p.Artifacts {
		items = append(items, engine.CleanItem{ProjectRoot: p.Path, Artifact: a})
	}
	return items
}

var errGone = errors.New("already gone")

// Clean moves the planned items to the trash. A project whose running programs the user saw is
// cleaned; one where a program has started since then (now) is blocked. onProgress is told about
// each item just before it is moved.
func (p Plan) Clean(ctx context.Context, dangerZone []string, now *engine.ProcessSnapshot,
	trash func(absPath string) error, onProgress func(done, total int, name string)) engine.CleanResult {
	var all engine.CleanResult
	done := 0
	move := func(path string) error {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return errGone
		}
		if onProgress != nil {
			onProgress(done, len(p.Items), relativeName(p.Folder, path))
		}
		return trash(path)
	}
	for _, project := range p.Projects {
		_, seen := p.Active[project.Path]
		res := engine.Clean(ctx, engine.CleanRequest{
			Items:           cleanItems(project),
			Mode:            engine.CleanModeTrash,
			AllowActive:     seen,
			DangerZone:      dangerZone,
			ProcessSnapshot: now,
			Trash:           move,
			OnProgress:      func(int, int, engine.CleanItem, engine.ItemResult) { done++ },
		})
		for _, item := range res.Items {
			record(&all, item)
		}
	}
	return all
}

func record(all *engine.CleanResult, res engine.ItemResult) {
	if errors.Is(res.Err, errGone) {
		res.Status = engine.StatusBlocked
	}
	all.Items = append(all.Items, res)
	switch res.Status {
	case engine.StatusCleaned:
		all.CleanedCount++
		all.FreedSpace += res.Item.Artifact.Size
	case engine.StatusBlocked:
		all.BlockedCount++
	case engine.StatusFailed:
		all.FailedCount++
	}
}

// relativeName names path the way the user sees it from the folder they right-clicked.
func relativeName(folder, path string) string {
	if rel, err := filepath.Rel(folder, path); err == nil {
		return rel
	}
	return path
}
