package engine

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NormalizeTargetPath cleans a rule target path into forward-slash relative form.
func NormalizeTargetPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimSuffix(p, "/")
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	return cleaned
}

// IsDangerZone reports whether a relative or target path matches any entry in dangerZone
// or attempts to target a project/filesystem root.
func IsDangerZone(relOrName string, dangerZone []string) (bool, string) {
	norm := NormalizeTargetPath(relOrName)
	if norm == "" || norm == "." || norm == ".." || strings.HasPrefix(norm, "../") {
		return true, "root/parent path"
	}
	base := filepath.Base(filepath.FromSlash(norm))
	parts := strings.Split(norm, "/")

	for _, entry := range dangerZone {
		d := NormalizeTargetPath(entry)
		if d == "" {
			continue
		}
		// Exact match against full relative path or basename
		if matchPattern(norm, d) || matchPattern(base, d) {
			return true, entry
		}
		// Match any path segment (e.g. ".git/hooks" or "foo/.env")
		for _, seg := range parts {
			if matchPattern(seg, d) {
				return true, entry
			}
		}
	}
	return false, ""
}

func matchPattern(value, pattern string) bool {
	if runtime.GOOS == "windows" {
		value = strings.ToLower(value)
		pattern = strings.ToLower(pattern)
	}
	if value == pattern {
		return true
	}
	if hasGlobMeta(pattern) {
		if matched, _ := filepath.Match(pattern, value); matched {
			return true
		}
	}
	return false
}

// IsWithinRoot checks both lexical containment and symlink-resolved containment
// so a symlinked artifact (e.g. node_modules -> /important/data) cannot escape root.
func IsWithinRoot(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	absRoot = filepath.Clean(absRoot)
	absTarget = filepath.Clean(absTarget)

	// Lexical boundary check (never allow deleting root itself or outside root).
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}

	// Symlink check: if target itself is a symlink, block if it resolves outside root.
	linfo, err := os.Lstat(absTarget)
	if err != nil {
		// If it doesn't exist, lexical check already passed.
		return os.IsNotExist(err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		resolvedRoot = absRoot
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		resolvedTarget, err := filepath.EvalSymlinks(absTarget)
		if err != nil {
			// Broken symlink inside project root is not an escape.
			return true
		}
		rrel, err := filepath.Rel(resolvedRoot, resolvedTarget)
		if err != nil || rrel == "." || rrel == ".." || strings.HasPrefix(rrel, ".."+string(filepath.Separator)) {
			return false
		}
		return true
	}

	// Resolve parent directory symlinks too (catches symlinked intermediate dirs).
	resolvedParent, err := filepath.EvalSymlinks(filepath.Dir(absTarget))
	if err != nil {
		return true
	}
	resolvedTarget := filepath.Join(resolvedParent, filepath.Base(absTarget))
	rrel, err := filepath.Rel(resolvedRoot, resolvedTarget)
	if err != nil || rrel == "." || rrel == ".." || strings.HasPrefix(rrel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// HasImmediateDangerContent inspects a directory's immediate children for sensitive
// files (like .git, .env, *.pem, id_rsa) so we don't sweep secrets sitting inside build/out.
// For CategoryDeps (e.g. node_modules), only checks for a nested .git folder to avoid false
// positives on third-party test fixtures (e.g. dotenv/test/.env).
func HasImmediateDangerContent(dirPath string, cat Category, dangerZone []string) (bool, string) {
	info, err := os.Stat(dirPath)
	if err != nil || !info.IsDir() {
		return false, ""
	}
	if _, err := os.Stat(filepath.Join(dirPath, ".git")); err == nil {
		return true, ".git"
	}
	if cat == CategoryDeps {
		return false, ""
	}
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false, ""
	}
	for _, e := range entries {
		name := e.Name()
		// Lockfiles inside build dirs aren't usually secrets, skip lockfiles here and check secrets/.git/.env/keys.
		if isSecretDangerFile(name, dangerZone) {
			return true, name
		}
	}
	return false, ""
}

func isSecretDangerFile(name string, dangerZone []string) bool {
	lower := strings.ToLower(name)
	if lower == ".env.example" || lower == ".env.sample" || lower == ".env.template" {
		return false
	}
	if lower == ".git" || lower == ".ssh" || lower == "id_rsa" || lower == "id_ed25519" ||
		lower == "credentials.json" || lower == ".env" || strings.HasPrefix(lower, ".env.") {
		return true
	}
	if strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") {
		return true
	}
	for _, d := range dangerZone {
		dl := strings.ToLower(d)
		if strings.HasSuffix(dl, ".lock") || dl == "package-lock.json" || dl == "pnpm-lock.yaml" || dl == "go.sum" {
			continue
		}
		if matchPattern(name, d) {
			return true
		}
	}
	return false
}

// --- Batched Git Safety Cache ---

type gitRepoData struct {
	once          sync.Once
	trackedFiles  map[string]struct{} // repo-relative slash paths
	trackedDirs   map[string]struct{} // all ancestor dirs of tracked files
	ignoredDirs   []string            // repo-relative slash dir paths (no trailing slash)
	lastCommit    time.Time
	hasGitCommand bool
}

// GitSafetyCache resolves git repository roots and caches tracked/ignored file metadata
// per repository so scanning a monorepo or hundreds of projects invokes git once per repo
// instead of once per artifact.
type GitSafetyCache struct {
	rootMu   sync.RWMutex
	dirToGit map[string]string // dir -> repoRoot ("" if not in git repo)
	repos    sync.Map          // repoRoot -> *gitRepoData
}

// NewGitSafetyCache creates an empty cache.
func NewGitSafetyCache() *GitSafetyCache {
	return &GitSafetyCache{
		dirToGit: make(map[string]string),
	}
}

// FindRepoRoot walks upward looking for a .git directory or file (no subprocess).
func (g *GitSafetyCache) FindRepoRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	abs = filepath.Clean(abs)

	g.rootMu.RLock()
	if cached, ok := g.dirToGit[abs]; ok {
		g.rootMu.RUnlock()
		return cached
	}
	g.rootMu.RUnlock()

	var visited []string
	cur := abs
	found := ""
	for {
		g.rootMu.RLock()
		if cached, ok := g.dirToGit[cur]; ok {
			found = cached
			g.rootMu.RUnlock()
			break
		}
		g.rootMu.RUnlock()

		visited = append(visited, cur)
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			found = cur
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}

	g.rootMu.Lock()
	for _, v := range visited {
		g.dirToGit[v] = found
	}
	g.rootMu.Unlock()
	return found
}

func (g *GitSafetyCache) loadRepo(ctx context.Context, repoRoot string) *gitRepoData {
	val, _ := g.repos.LoadOrStore(repoRoot, &gitRepoData{})
	data := val.(*gitRepoData)
	data.once.Do(func() {
		data.trackedFiles = make(map[string]struct{})
		data.trackedDirs = make(map[string]struct{})

		if _, err := exec.LookPath("git"); err != nil {
			return
		}
		data.hasGitCommand = true

		// 1. Batched tracked files query (-z handles spaces and non-ASCII filenames safely)
		trackedOut, err := runGit(ctx, repoRoot, "ls-files", "-z")
		if err == nil && len(trackedOut) > 0 {
			for _, raw := range bytes.Split(trackedOut, []byte{0}) {
				if len(raw) == 0 {
					continue
				}
				rel := NormalizeTargetPath(string(raw))
				if rel == "" {
					continue
				}
				data.trackedFiles[rel] = struct{}{}
				// Record every parent directory for O(1) directory tracking checks
				for idx := strings.IndexByte(rel, '/'); idx != -1; {
					parent := rel[:idx]
					if _, exists := data.trackedDirs[parent]; !exists {
						data.trackedDirs[parent] = struct{}{}
					}
					next := strings.IndexByte(rel[idx+1:], '/')
					if next == -1 {
						break
					}
					idx += 1 + next
				}
			}
		}

		// 2. Batched ignored directories query
		ignoredOut, err := runGit(ctx, repoRoot, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
		if err == nil && len(ignoredOut) > 0 {
			for _, raw := range bytes.Split(ignoredOut, []byte{0}) {
				if len(raw) == 0 {
					continue
				}
				entry := string(raw)
				// SAFETY: Only consider ignored directories (trailing '/'), never individual files.
				if !strings.HasSuffix(entry, "/") {
					continue
				}
				clean := NormalizeTargetPath(strings.TrimSuffix(entry, "/"))
				if clean != "" && clean != "." {
					data.ignoredDirs = append(data.ignoredDirs, clean)
				}
			}
		}

		// 3. Latest commit timestamp for accurate staleness detection
		tsOut, err := runGit(ctx, repoRoot, "log", "-1", "--format=%ct")
		if err == nil {
			if sec, perr := strconv.ParseInt(strings.TrimSpace(string(tsOut)), 10, 64); perr == nil && sec > 0 {
				data.lastCommit = time.Unix(sec, 0)
			}
		}
	})
	return data
}

// IsTracked reports whether targetPath (file or directory) is tracked or contains any tracked file.
func (g *GitSafetyCache) IsTracked(ctx context.Context, projectRoot, targetPath string) bool {
	repoRoot := g.FindRepoRoot(projectRoot)
	if repoRoot == "" {
		return false
	}
	repo := g.loadRepo(ctx, repoRoot)
	if !repo.hasGitCommand {
		return false
	}

	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(repoRoot, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	norm := NormalizeTargetPath(rel)
	if norm == "" || norm == "." {
		return len(repo.trackedFiles) > 0
	}
	if _, ok := repo.trackedFiles[norm]; ok {
		return true
	}
	if _, ok := repo.trackedDirs[norm]; ok {
		return true
	}
	return false
}

// IgnoredDirsInProject returns direct or nested gitignored directories belonging to projectRoot
// as absolute paths relative to projectRoot.
func (g *GitSafetyCache) IgnoredDirsInProject(ctx context.Context, projectRoot string) []string {
	repoRoot := g.FindRepoRoot(projectRoot)
	if repoRoot == "" {
		return nil
	}
	repo := g.loadRepo(ctx, repoRoot)
	if !repo.hasGitCommand || len(repo.ignoredDirs) == 0 {
		return nil
	}

	absProj, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil
	}
	relProj, err := filepath.Rel(repoRoot, absProj)
	if err != nil || relProj == ".." || strings.HasPrefix(relProj, ".."+string(filepath.Separator)) {
		return nil
	}
	projPrefix := NormalizeTargetPath(relProj)
	if projPrefix == "." {
		projPrefix = ""
	}

	var out []string
	for _, entry := range repo.ignoredDirs {
		if projPrefix == "" {
			out = append(out, entry)
			continue
		}
		if strings.HasPrefix(entry, projPrefix+"/") {
			out = append(out, strings.TrimPrefix(entry, projPrefix+"/"))
		}
	}
	return out
}

// LastCommitTime returns the enclosing git repo's HEAD commit timestamp (zero if unavailable).
func (g *GitSafetyCache) LastCommitTime(ctx context.Context, projectRoot string) time.Time {
	repoRoot := g.FindRepoRoot(projectRoot)
	if repoRoot == "" {
		return time.Time{}
	}
	repo := g.loadRepo(ctx, repoRoot)
	return repo.lastCommit
}

func runGit(parent context.Context, dir string, args ...string) ([]byte, error) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd.Output()
}
