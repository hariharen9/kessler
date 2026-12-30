package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// universalSkipDirs are never scanned for nested projects because they are
// VCS internals, OS recycle bins, or dependency trees.
// Generic build names like "build", "out", "bin", "packages", "env" are NOT skipped globally;
// they are only skipped when they belong to a matched project rule.
var universalSkipDirs = map[string]bool{
	".git":                      true,
	".hg":                       true,
	".svn":                      true,
	"node_modules":              true,
	"$RECYCLE.BIN":              true,
	"System Volume Information": true,
}

// Scanner walks directory trees using merged ecosystem rules and safety checks.
type Scanner struct {
	Config     Config
	Exclusions []string
	gitCache   *GitSafetyCache
}

// NewScanner creates a Scanner from a single YAML rule payload.
func NewScanner(rulesData []byte) (*Scanner, error) {
	cfg, err := ParseConfig(rulesData)
	if err != nil {
		return nil, err
	}
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	return &Scanner{
		Config:   cfg,
		gitCache: NewGitSafetyCache(),
	}, nil
}

// NewScannerMerged creates a Scanner from base rules with community and user overrides merged on top.
func NewScannerMerged(baseData, communityData, userRulesData []byte, exclusions []string) (*Scanner, error) {
	baseCfg, err := ParseConfig(baseData)
	if err != nil {
		return nil, fmt.Errorf("base rules: %w", err)
	}
	cfg := baseCfg

	if len(communityData) > 0 {
		communityCfg, err := ParseConfig(communityData)
		if err != nil {
			return nil, fmt.Errorf("community rules: %w", err)
		}
		if err := ValidateConfig(communityCfg); err != nil {
			return nil, fmt.Errorf("community rules: %w", err)
		}
		cfg = MergeConfigs(cfg, communityCfg)
	}

	if len(userRulesData) > 0 {
		userCfg, err := ParseConfig(userRulesData)
		if err != nil {
			return nil, fmt.Errorf("user rules: %w", err)
		}
		if err := ValidateConfig(userCfg); err != nil {
			return nil, fmt.Errorf("user rules: %w", err)
		}
		cfg = MergeConfigs(cfg, userCfg)
	}

	return &Scanner{
		Config:     cfg,
		Exclusions: exclusions,
		gitCache:   NewGitSafetyCache(),
	}, nil
}

type scanJob struct {
	path           string
	matches        []matchedRuleInfo
	entries        []os.DirEntry
	includeGlobals bool
}

// Scan discovers projects and cleanable artifacts across roots with bounded concurrency,
// context cancellation, multi-rule matching, scoped subtree skipping, batched git safety,
// source-based staleness detection, and monorepo workspace grouping.
func (s *Scanner) Scan(ctx context.Context, roots []string, opts ScanOptions, onProgress func(ScanProgress)) ([]Project, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.gitCache == nil {
		s.gitCache = NewGitSafetyCache()
	}

	start := time.Now()
	maxWorkers := runtime.NumCPU() * 2
	if maxWorkers < 4 {
		maxWorkers = 4
	}
	if maxWorkers > 16 {
		maxWorkers = 16
	}

	jobs := make(chan scanJob, maxWorkers*4)
	var projects []Project
	var workspaces []string
	var mu sync.Mutex
	var wsMu sync.Mutex
	var dirsChecked int64
	var projectsFound int64
	var totalSizeFound int64
	var lastErr error

	var wg sync.WaitGroup
	for i := 0; i < maxWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					continue
				}
				proj, ok := s.inspectProject(ctx, job)
				if !ok {
					continue
				}
				mu.Lock()
				projects = append(projects, proj)
				mu.Unlock()

				pCount := atomic.AddInt64(&projectsFound, 1)
				sz := atomic.AddInt64(&totalSizeFound, proj.TotalSize)
				if onProgress != nil {
					onProgress(ScanProgress{
						DirsChecked:   int(atomic.LoadInt64(&dirsChecked)),
						ProjectsFound: int(pCount),
						CurrentDir:    proj.Path,
						LatestProject: filepath.Base(proj.Path),
						TotalSize:     sz,
						Elapsed:       time.Since(start),
					})
				}
			}
		}()
	}

	// Scoped target skipping: only skip directories that are literal targets of an
	// already-matched parent project (never globally skip "build", "out", "bin", etc.).
	skipSubtrees := make(map[string]struct{})
	seenProjects := make(map[string]struct{})

	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			absRoot = root
		}
		absRoot = filepath.Clean(absRoot)

		walkErr := filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || !d.IsDir() {
				return nil
			}

			cleaned := filepath.Clean(path)
			if _, shouldSkip := skipSubtrees[cleaned]; shouldSkip {
				delete(skipSubtrees, cleaned)
				return filepath.SkipDir
			}

			// Never skip the explicit scan root itself (even if named "out" or "bin").
			if cleaned != absRoot {
				if universalSkipDirs[d.Name()] {
					return filepath.SkipDir
				}
				if s.isExcluded(cleaned, d.Name()) {
					return filepath.SkipDir
				}
			}

			// .kesslerignore support: skip this directory and everything beneath it.
			if _, statErr := os.Stat(filepath.Join(cleaned, ".kesslerignore")); statErr == nil {
				return filepath.SkipDir
			}

			// Avoid scanning the same project twice when overlapping roots are passed.
			if _, dup := seenProjects[cleaned]; dup {
				return filepath.SkipDir
			}

			dirs := atomic.AddInt64(&dirsChecked, 1)
			if onProgress != nil && dirs%40 == 0 {
				onProgress(ScanProgress{
					DirsChecked:   int(dirs),
					ProjectsFound: int(atomic.LoadInt64(&projectsFound)),
					CurrentDir:    cleaned,
					TotalSize:     atomic.LoadInt64(&totalSizeFound),
					Elapsed:       time.Since(start),
				})
			}

			entries, err := os.ReadDir(cleaned)
			if err != nil {
				return nil
			}

			if isWorkspaceRoot(cleaned, entries) {
				wsMu.Lock()
				workspaces = append(workspaces, cleaned)
				wsMu.Unlock()
			}

			matches := s.matchRules(cleaned, entries)
			if len(matches) == 0 && !opts.IncludeGlobalTargets {
				return nil
			}

			if len(matches) > 0 {
				seenProjects[cleaned] = struct{}{}
				// Add matched literal directory targets to scoped skipSubtrees so we don't
				// descend into target/ or .venv/ or waste I/O matching nested manifests inside them.
				for _, m := range matches {
					for _, t := range m.rule.Targets {
						if hasGlobMeta(t.Path) {
							continue
						}
						targetFull := filepath.Clean(filepath.Join(cleaned, filepath.FromSlash(t.Path)))
						if targetApplies(t, targetFull) {
							skipSubtrees[targetFull] = struct{}{}
						}
					}
				}
			}

			// If we only have IncludeGlobalTargets and no matched rules, check whether
			// any global target actually exists right here before enqueueing a job.
			if len(matches) == 0 && opts.IncludeGlobalTargets && !s.hasAnyGlobalTarget(entries) {
				return nil
			}

			select {
			case jobs <- scanJob{
				path:           cleaned,
				matches:        matches,
				entries:        entries,
				includeGlobals: opts.IncludeGlobalTargets,
			}:
			case <-ctx.Done():
				return ctx.Err()
			}

			return nil
		})
		if walkErr != nil && walkErr != context.Canceled && walkErr != context.DeadlineExceeded {
			lastErr = walkErr
		}
	}

	close(jobs)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Assign enclosing monorepo WorkspaceRoot to nested projects.
	if len(workspaces) > 0 {
		assignWorkspaces(projects, workspaces)
	}

	// Stable deterministic ordering (largest first, then path).
	sort.Slice(projects, func(i, j int) bool {
		if projects[i].TotalSize != projects[j].TotalSize {
			return projects[i].TotalSize > projects[j].TotalSize
		}
		return projects[i].Path < projects[j].Path
	})

	return projects, lastErr
}

// UnverifiedRepos lists the repositories the last Scan left alone because git could not check them.
func (s *Scanner) UnverifiedRepos() []string {
	if s.gitCache == nil {
		return nil
	}
	return s.gitCache.UnverifiedRepos()
}

func (s *Scanner) isExcluded(fullPath, baseName string) bool {
	for _, pattern := range s.Exclusions {
		if pattern == "" {
			continue
		}
		if matched, _ := filepath.Match(pattern, baseName); matched {
			return true
		}
		if strings.Contains(filepath.ToSlash(fullPath), filepath.ToSlash(pattern)) {
			return true
		}
	}
	return false
}

func (s *Scanner) hasAnyGlobalTarget(entries []os.DirEntry) bool {
	if len(s.Config.GlobalTargets) == 0 || len(entries) == 0 {
		return false
	}
	entrySet := make(map[string]bool, len(entries))
	for _, e := range entries {
		entrySet[e.Name()] = true
	}
	for _, gt := range s.Config.GlobalTargets {
		if hasGlobMeta(gt.Path) {
			for name := range entrySet {
				if m, _ := filepath.Match(gt.Path, name); m {
					return true
				}
			}
		} else if entrySet[gt.Path] {
			return true
		}
	}
	return false
}

// targetApplies checks the target's EachDirHas guard, if it has one, against the folder at path.
func targetApplies(t RuleTarget, path string) bool {
	if t.EachDirHas == "" {
		return true
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	guarded := false
	for _, e := range entries {
		if e.Type().IsRegular() {
			continue
		}
		if !e.IsDir() {
			return false // a link could lead to source
		}
		files, err := os.ReadDir(filepath.Join(path, e.Name()))
		if err != nil || !slices.ContainsFunc(files, func(f os.DirEntry) bool {
			ok, _ := filepath.Match(t.EachDirHas, f.Name())
			return ok && !f.IsDir()
		}) {
			return false
		}
		guarded = true
	}
	return guarded
}

type mergedCandidate struct {
	target   RuleTarget
	ruleName string
}

func (s *Scanner) collectCandidates(matches []matchedRuleInfo, includeGlobals bool) []mergedCandidate {
	byPath := make(map[string]mergedCandidate)
	order := make([]string, 0)

	add := func(t RuleTarget, ruleName string) {
		norm := NormalizeTargetPath(t.Path)
		if existing, ok := byPath[norm]; ok {
			if existing.target.EachDirHas == "" && t.EachDirHas != "" {
				existing.target.EachDirHas = t.EachDirHas
				byPath[norm] = existing
			}
			// When multiple rules match the same path, keep the more conservative tier.
			if tierRank(t.Tier) > tierRank(existing.target.Tier) {
				existing.target.Tier = t.Tier
				if t.Category != "" {
					existing.target.Category = t.Category
				}
				existing.ruleName = ruleName
				byPath[norm] = existing
			}
			return
		}
		t.Path = norm
		if t.Category == "" {
			t.Category = InferCategory(t)
		}
		byPath[norm] = mergedCandidate{target: t, ruleName: ruleName}
		order = append(order, norm)
	}

	for _, m := range matches {
		for _, t := range m.rule.Targets {
			add(t, m.rule.Name)
		}
	}
	if includeGlobals {
		for _, gt := range s.Config.GlobalTargets {
			add(gt, "OS & Editor Caches")
		}
	}

	out := make([]mergedCandidate, 0, len(order))
	for _, k := range order {
		out = append(out, byPath[k])
	}
	return out
}

func (s *Scanner) inspectProject(ctx context.Context, job scanJob) (Project, bool) {
	types := make([]string, 0, len(job.matches))
	for _, m := range job.matches {
		types = append(types, m.rule.Name)
	}
	primaryType := "OS & Editor Caches"
	if len(types) > 0 {
		primaryType = types[0]
	}

	candidates := s.collectCandidates(job.matches, job.includeGlobals)
	targetRelSet := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		targetRelSet[strings.ToLower(c.target.Path)] = true
	}

	gitRoot := s.gitCache.FindRepoRoot(job.path)
	project := Project{
		Path:    job.path,
		Type:    primaryType,
		Types:   types,
		GitRoot: gitRoot,
	}

	seenAbs := make(map[string]bool)

	for _, cand := range candidates {
		if ctx.Err() != nil {
			return Project{}, false
		}
		target := cand.target

		if dangerous, _ := IsDangerZone(target.Path, s.Config.DangerZone); dangerous {
			continue
		}

		var targetPaths []string
		if hasGlobMeta(target.Path) {
			matches, _ := filepath.Glob(filepath.Join(job.path, filepath.FromSlash(target.Path)))
			targetPaths = append(targetPaths, matches...)
		} else {
			targetPaths = append(targetPaths, filepath.Join(job.path, filepath.FromSlash(target.Path)))
		}

		for _, targetPath := range targetPaths {
			targetPath = filepath.Clean(targetPath)
			if seenAbs[targetPath] {
				continue
			}

			// Use Lstat first so we never follow symlinks escaping the project root.
			linfo, err := os.Lstat(targetPath)
			if err != nil {
				continue
			}
			if !IsWithinRoot(job.path, targetPath) {
				continue
			}
			if !targetApplies(target, targetPath) {
				continue
			}

			rel, err := filepath.Rel(job.path, targetPath)
			if err != nil {
				continue
			}
			normRel := NormalizeTargetPath(rel)
			if dangerous, _ := IsDangerZone(normRel, s.Config.DangerZone); dangerous {
				continue
			}
			if s.gitCache.IsTracked(ctx, job.path, targetPath) {
				continue
			}
			// Guard against nested .git or untracked secrets sitting inside build/output dirs.
			if linfo.IsDir() {
				if hasDanger, _ := HasImmediateDangerContent(targetPath, target.Category, s.Config.DangerZone); hasDanger {
					continue
				}
			}

			info := linfo
			if linfo.Mode()&os.ModeSymlink != 0 {
				if sinfo, serr := os.Stat(targetPath); serr == nil {
					info = sinfo
				} else {
					continue
				}
			}

			size, modTime := calculateSizeAndModTime(ctx, targetPath, info)
			if size <= 0 {
				continue
			}

			seenAbs[targetPath] = true
			project.Artifacts = append(project.Artifacts, Artifact{
				Path:     targetPath,
				RelPath:  normRel,
				Size:     size,
				Tier:     target.Tier,
				Category: target.Category,
				ModTime:  modTime,
				RuleName: cand.ruleName,
			})
			project.TotalSize += size
			if modTime.After(project.ArtifactModTime) {
				project.ArtifactModTime = modTime
			}
		}
	}

	// Only scan gitignored directories for matched project directories (not random parent folders).
	if len(job.matches) > 0 {
		ignored := s.findGitIgnored(ctx, job.path, project.Artifacts)
		for _, a := range ignored {
			project.Artifacts = append(project.Artifacts, a)
			project.TotalSize += a.Size
			if a.ModTime.After(project.ArtifactModTime) {
				project.ArtifactModTime = a.ModTime
			}
		}
	}

	// Deduplicate any nested artifact paths so sizes are never double-counted.
	project.Artifacts = deduplicateNestedArtifacts(project.Artifacts)
	var recomputedTotal int64
	var latestArtifact time.Time
	for _, a := range project.Artifacts {
		recomputedTotal += a.Size
		if a.ModTime.After(latestArtifact) {
			latestArtifact = a.ModTime
		}
	}
	project.TotalSize = recomputedTotal
	project.ArtifactModTime = latestArtifact

	if len(project.Artifacts) == 0 {
		return Project{}, false
	}

	// Compute true project activity time from source files & git HEAD commit, not artifact mtime.
	sourceMod := computeSourceModTime(job.path, job.entries, targetRelSet)
	if gitCommit := s.gitCache.LastCommitTime(ctx, job.path); gitCommit.After(sourceMod) {
		sourceMod = gitCommit
	}
	project.SourceModTime = sourceMod
	if !sourceMod.IsZero() {
		project.LastModTime = sourceMod
	} else {
		project.LastModTime = project.ArtifactModTime
	}

	// Keep artifacts ordered largest-first for cleaner previews.
	sort.Slice(project.Artifacts, func(i, j int) bool {
		return project.Artifacts[i].Size > project.Artifacts[j].Size
	})

	return project, true
}

func (s *Scanner) findGitIgnored(ctx context.Context, projectRoot string, existing []Artifact) []Artifact {
	ignoredRels := s.gitCache.IgnoredDirsInProject(ctx, projectRoot)
	if len(ignoredRels) == 0 {
		return nil
	}

	existingAbs := make([]string, 0, len(existing))
	for _, a := range existing {
		existingAbs = append(existingAbs, filepath.Clean(a.Path))
	}

	// Exclude known rule targets, triggers, and danger zone entries.
	known := make(map[string]bool)
	for _, rule := range s.Config.Rules {
		for _, t := range rule.Targets {
			known[NormalizeTargetPath(t.Path)] = true
		}
		for _, trig := range rule.Triggers {
			known[NormalizeTargetPath(trig)] = true
		}
	}
	for _, gt := range s.Config.GlobalTargets {
		known[NormalizeTargetPath(gt.Path)] = true
	}

	var out []Artifact
	for _, rel := range ignoredRels {
		if ctx.Err() != nil {
			break
		}
		norm := NormalizeTargetPath(rel)
		if norm == "" || norm == "." {
			continue
		}
		// Never surface anything deeper than direct project scope if it's already covered by an existing artifact.
		targetPath := filepath.Clean(filepath.Join(projectRoot, filepath.FromSlash(norm)))
		covered := false
		for _, ex := range existingAbs {
			if targetPath == ex || strings.HasPrefix(targetPath, ex+string(filepath.Separator)) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}

		// Skip rule-known targets and globs (they were already evaluated, possibly skipped for safety).
		if known[norm] || known[filepath.Base(filepath.FromSlash(norm))] {
			continue
		}
		matchedKnownGlob := false
		for k := range known {
			if hasGlobMeta(k) {
				if m, _ := filepath.Match(k, filepath.Base(filepath.FromSlash(norm))); m {
					matchedKnownGlob = true
					break
				}
			}
		}
		if matchedKnownGlob {
			continue
		}

		if dangerous, _ := IsDangerZone(norm, s.Config.DangerZone); dangerous {
			continue
		}
		if !IsWithinRoot(projectRoot, targetPath) {
			continue
		}

		linfo, err := os.Lstat(targetPath)
		if err != nil || !linfo.IsDir() {
			continue
		}
		if hasDanger, _ := HasImmediateDangerContent(targetPath, CategoryIgnored, s.Config.DangerZone); hasDanger {
			continue
		}

		size, modTime := calculateSizeAndModTime(ctx, targetPath, linfo)
		if size <= 0 {
			continue
		}
		out = append(out, Artifact{
			Path:     targetPath,
			RelPath:  norm,
			Size:     size,
			Tier:     TierIgnored,
			Category: CategoryIgnored,
			ModTime:  modTime,
			RuleName: ".gitignore",
		})
	}
	return out
}

func deduplicateNestedArtifacts(in []Artifact) []Artifact {
	if len(in) <= 1 {
		return in
	}
	sorted := append([]Artifact(nil), in...)
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i].Path) < len(sorted[j].Path)
	})
	var kept []Artifact
	for _, cand := range sorted {
		nested := false
		for _, k := range kept {
			if cand.Path == k.Path || strings.HasPrefix(cand.Path, k.Path+string(filepath.Separator)) {
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, cand)
		}
	}
	return kept
}

func computeSourceModTime(projectRoot string, entries []os.DirEntry, targetRelSet map[string]bool) time.Time {
	var newest time.Time
	commonSourceDirs := map[string]bool{
		"src": true, "lib": true, "app": true, "cmd": true, "internal": true,
		"pkg": true, "packages": true, "pages": true, "components": true, "tests": true, "test": true,
	}

	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		if universalSkipDirs[name] || targetRelSet[lower] {
			continue
		}
		if info, err := e.Info(); err == nil {
			if !e.IsDir() && info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
		if e.IsDir() && commonSourceDirs[lower] {
			subEntries, err := os.ReadDir(filepath.Join(projectRoot, name))
			if err != nil {
				continue
			}
			for i, se := range subEntries {
				if i >= 64 {
					break
				}
				if info, err := se.Info(); err == nil && info.ModTime().After(newest) {
					newest = info.ModTime()
				}
			}
		}
	}
	return newest
}

func isWorkspaceRoot(dir string, entries []os.DirEntry) bool {
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch e.Name() {
		case "pnpm-workspace.yaml", "go.work", "lerna.json":
			return true
		case "Cargo.toml":
			if data, err := os.ReadFile(filepath.Join(dir, "Cargo.toml")); err == nil {
				if strings.Contains(string(data), "[workspace]") {
					return true
				}
			}
		case "package.json":
			if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
				if strings.Contains(string(data), `"workspaces"`) {
					return true
				}
			}
		}
	}
	return false
}

func assignWorkspaces(projects []Project, workspaces []string) {
	// Sort workspaces longest-first so nested workspaces bind to the closest parent.
	sort.Slice(workspaces, func(i, j int) bool {
		return len(workspaces[i]) > len(workspaces[j])
	})
	sep := string(filepath.Separator)
	for i := range projects {
		p := projects[i].Path
		for _, ws := range workspaces {
			if p != ws && strings.HasPrefix(p, ws+sep) {
				projects[i].WorkspaceRoot = ws
				break
			}
		}
	}
}

func calculateSizeAndModTime(ctx context.Context, path string, info fs.FileInfo) (int64, time.Time) {
	if !info.IsDir() {
		return info.Size(), info.ModTime()
	}

	var size int64
	var latest time.Time
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		// Never follow symlinks inside artifact directories when sizing.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		finfo, err := d.Info()
		if err != nil {
			return nil
		}
		if !finfo.IsDir() {
			size += finfo.Size()
		}
		if finfo.ModTime().After(latest) {
			latest = finfo.ModTime()
		}
		return nil
	})
	if latest.IsZero() {
		latest = info.ModTime()
	}
	return size, latest
}

// Explain inspects a single directory and describes why Kessler matched or skipped every candidate target.
func (s *Scanner) Explain(ctx context.Context, dir string) (*ExplainResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.gitCache == nil {
		s.gitCache = NewGitSafetyCache()
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	absDir = filepath.Clean(absDir)

	res := &ExplainResult{
		Path:    absDir,
		GitRoot: s.gitCache.FindRepoRoot(absDir),
	}

	if _, err := os.Stat(filepath.Join(absDir, ".kesslerignore")); err == nil {
		res.IgnoredByMarker = true
		return res, nil
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, err
	}
	if isWorkspaceRoot(absDir, entries) {
		res.WorkspaceRoot = absDir
	}

	matches := s.matchRules(absDir, entries)
	trigSet := make(map[string]bool)
	for _, m := range matches {
		res.MatchedRules = append(res.MatchedRules, m.rule.Name)
		for _, tr := range m.triggers {
			if !trigSet[tr] {
				trigSet[tr] = true
				res.MatchedTriggers = append(res.MatchedTriggers, tr)
			}
		}
	}

	candidates := s.collectCandidates(matches, true)
	for _, cand := range candidates {
		t := cand.target
		et := ExplainTarget{
			Path:     t.Path,
			Tier:     t.Tier,
			Category: t.Category,
			RuleName: cand.ruleName,
		}
		if dangerous, reason := IsDangerZone(t.Path, s.Config.DangerZone); dangerous {
			et.Status = "danger-zone"
			et.Reason = "matched danger_zone: " + reason
			res.Targets = append(res.Targets, et)
			continue
		}

		var paths []string
		if hasGlobMeta(t.Path) {
			paths, _ = filepath.Glob(filepath.Join(absDir, filepath.FromSlash(t.Path)))
			if len(paths) == 0 {
				et.Status = "missing"
				res.Targets = append(res.Targets, et)
				continue
			}
		} else {
			paths = []string{filepath.Join(absDir, filepath.FromSlash(t.Path))}
		}

		for _, tp := range paths {
			item := et
			if rel, rerr := filepath.Rel(absDir, tp); rerr == nil {
				item.Path = NormalizeTargetPath(rel)
			}
			linfo, lerr := os.Lstat(tp)
			if lerr != nil {
				item.Status = "missing"
				res.Targets = append(res.Targets, item)
				continue
			}
			if !IsWithinRoot(absDir, tp) {
				item.Status = "symlink-escape"
				item.Reason = "resolves outside project root"
				res.Targets = append(res.Targets, item)
				continue
			}
			if !targetApplies(t, tp) {
				item.Status = "not-generated"
				item.Reason = "not every folder inside has a " + t.EachDirHas + " file, so this may be source"
				res.Targets = append(res.Targets, item)
				continue
			}
			if !s.gitCache.CanVerify(ctx, absDir) {
				item.Status = "git-unverified"
				item.Reason = "git could not list tracked files; run 'git status' here to see why"
				res.Targets = append(res.Targets, item)
				continue
			}
			if s.gitCache.IsTracked(ctx, absDir, tp) {
				item.Status = "git-tracked"
				item.Reason = "contains files tracked by git"
				res.Targets = append(res.Targets, item)
				continue
			}
			if linfo.IsDir() {
				if hd, what := HasImmediateDangerContent(tp, t.Category, s.Config.DangerZone); hd {
					item.Status = "danger-content"
					item.Reason = "contains sensitive entry: " + what
					res.Targets = append(res.Targets, item)
					continue
				}
			}
			size, _ := calculateSizeAndModTime(ctx, tp, linfo)
			if size == 0 {
				item.Status = "empty"
			} else {
				item.Status = "cleanable"
				item.Size = size
			}
			res.Targets = append(res.Targets, item)
		}
	}

	res.GitIgnoredDirs = s.gitCache.IgnoredDirsInProject(ctx, absDir)
	return res, nil
}

// FilterProjects applies tier, category, ecosystem type, min-size, and staleness filters.
// It never mutates the caller's slice elements.
func FilterProjects(projects []Project, opts FilterOptions) []Project {
	var catSet map[Category]bool
	if len(opts.Categories) > 0 {
		catSet = make(map[Category]bool, len(opts.Categories))
		for _, c := range opts.Categories {
			catSet[Category(strings.ToLower(string(c)))] = true
		}
	}

	var filtered []Project
	for _, p := range projects {
		// Ecosystem type filter (matches any matched rule name on the project)
		if len(opts.Types) > 0 && !projectMatchesType(p, opts.Types) {
			continue
		}

		var activeSize int64
		var activeArtifacts []Artifact
		for _, a := range p.Artifacts {
			if a.Tier == TierIgnored && !opts.ShowIgnored {
				continue
			}
			if a.Tier == TierDeep && !opts.IncludeDeep {
				continue
			}
			if a.Tier == TierDanger {
				continue
			}
			if catSet != nil && !catSet[a.Category] {
				continue
			}
			activeSize += a.Size
			activeArtifacts = append(activeArtifacts, a)
		}
		if activeSize == 0 {
			continue
		}
		if opts.MinSize > 0 && activeSize < opts.MinSize {
			continue
		}
		if opts.OlderThan > 0 && !p.LastModTime.IsZero() && time.Since(p.LastModTime) < opts.OlderThan {
			continue
		}

		np := p
		np.TotalSize = activeSize
		np.Artifacts = activeArtifacts
		filtered = append(filtered, np)
	}
	return filtered
}

func projectMatchesType(p Project, filters []string) bool {
	candidates := p.Types
	if len(candidates) == 0 {
		candidates = []string{p.Type}
	}
	for _, f := range filters {
		fl := strings.ToLower(strings.TrimSpace(f))
		if fl == "" {
			continue
		}
		for _, c := range candidates {
			if strings.Contains(strings.ToLower(c), fl) {
				return true
			}
		}
	}
	return false
}
