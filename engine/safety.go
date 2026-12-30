package engine

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hariharen9/kessler/internal/platform"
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

	if _, err := os.Lstat(absTarget); err != nil {
		// If it doesn't exist, lexical check already passed.
		return os.IsNotExist(err)
	}
	// Follow every link in the path, including the target itself and Windows junctions.
	resolvedTarget, err := resolveLinks(absTarget)
	if err != nil {
		// Broken symlink inside project root is not an escape.
		return true
	}
	resolvedRoot, err := resolveLinks(absRoot)
	if err != nil {
		resolvedRoot = absRoot
	}
	rrel, err := filepath.Rel(resolvedRoot, resolvedTarget)
	return err == nil && rrel != "." && rrel != ".." && !strings.HasPrefix(rrel, ".."+string(filepath.Separator))
}

// resolveLinks falls back to EvalSymlinks because some Windows drives, such as RAM disks, cannot
// report a file's real path.
func resolveLinks(path string) (string, error) {
	if real, err := platform.RealPath(path); err == nil {
		return real, nil
	}
	return filepath.EvalSymlinks(path)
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
	root        string // as first seen, for messages
	once        sync.Once
	verified    bool                // git successfully listed the tracked files
	tracked     map[string][]string // lowercased path -> actual spellings of tracked files and their ancestor dirs
	ignoredDirs []string            // repo-relative slash dir paths (no trailing slash)
	lastCommit  time.Time
}

func (d *gitRepoData) addTracked(rel string) {
	key := strings.ToLower(rel)
	if !slices.Contains(d.tracked[key], rel) {
		d.tracked[key] = append(d.tracked[key], rel)
	}
}

// GitSafetyCache resolves git repository roots and caches tracked/ignored file metadata
// per repository so scanning a monorepo or hundreds of projects invokes git once per repo
// instead of once per artifact.
type GitSafetyCache struct {
	rootMu   sync.RWMutex
	dirToGit map[string]string // dir -> repoRoot ("" if not in git repo)
	repos    sync.Map          // real path of repoRoot -> *gitRepoData
	real     sync.Map          // dir -> its real path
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

// realPath follows every link in dir. It returns dir itself when that is not possible.
func (g *GitSafetyCache) realPath(dir string) string {
	if real, ok := g.real.Load(dir); ok {
		return real.(string)
	}
	real := dir
	if abs, err := filepath.Abs(dir); err == nil { // "." would otherwise stay "." on Unix
		if resolved, err := platform.RealPath(abs); err == nil {
			real = resolved
		}
	}
	g.real.Store(dir, real)
	return real
}

func (g *GitSafetyCache) loadRepo(ctx context.Context, repoRoot string) *gitRepoData {
	val, _ := g.repos.LoadOrStore(g.realPath(repoRoot), &gitRepoData{root: repoRoot})
	data := val.(*gitRepoData)
	data.once.Do(func() {
		data.tracked = make(map[string][]string)

		// 1. Batched tracked files query (-z handles spaces and non-ASCII filenames safely)
		trackedOut, err := runGit(ctx, repoRoot, "ls-files", "-z")
		if err != nil {
			// SAFETY: git is missing, refused to run, or timed out. Leave the repo
			// unverified so nothing inside it is offered for cleaning.
			return
		}
		data.verified = true
		for _, raw := range bytes.Split(trackedOut, []byte{0}) {
			if len(raw) == 0 {
				continue
			}
			rel := NormalizeTargetPath(string(raw))
			if rel == "" {
				continue
			}
			data.addTracked(rel)
			// Record every parent directory for O(1) directory tracking checks
			for idx := strings.IndexByte(rel, '/'); idx != -1; {
				data.addTracked(rel[:idx])
				next := strings.IndexByte(rel[idx+1:], '/')
				if next == -1 {
					break
				}
				idx += 1 + next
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

// CanVerify reports whether git could list the tracked files of the repository enclosing
// projectRoot. It is true outside a repository, where there is nothing to verify.
func (g *GitSafetyCache) CanVerify(ctx context.Context, projectRoot string) bool {
	for _, dir := range []string{projectRoot, g.realPath(projectRoot)} {
		if repoRoot := g.FindRepoRoot(dir); repoRoot != "" && !g.loadRepo(ctx, repoRoot).verified {
			return false
		}
	}
	return true
}

// UnverifiedRepos lists the repositories whose tracked files git could not list, sorted.
func (g *GitSafetyCache) UnverifiedRepos() []string {
	var roots []string
	g.repos.Range(func(_, data any) bool {
		if repo := data.(*gitRepoData); !repo.verified {
			roots = append(roots, repo.root)
		}
		return true
	})
	slices.Sort(roots)
	return roots
}

// IsTracked reports whether targetPath (file or directory) is tracked or contains any tracked file.
// It fails closed: when git cannot answer for the enclosing repository, everything counts as tracked.
//
// A project opened through a link can belong to a repository that is only visible from its real
// path, so both paths are checked.
func (g *GitSafetyCache) IsTracked(ctx context.Context, projectRoot, targetPath string) bool {
	if g.isTrackedAt(ctx, projectRoot, targetPath) {
		return true
	}
	// Only the parent is resolved: git tracks a link itself, not what it leads to.
	realTarget := filepath.Join(g.realPath(filepath.Dir(targetPath)), filepath.Base(targetPath))
	return g.isTrackedAt(ctx, g.realPath(projectRoot), realTarget)
}

func (g *GitSafetyCache) isTrackedAt(ctx context.Context, projectRoot, targetPath string) bool {
	repoRoot := g.FindRepoRoot(projectRoot)
	if repoRoot == "" {
		return false
	}
	repo := g.loadRepo(ctx, repoRoot)
	if !repo.verified {
		return true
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
		return len(repo.tracked) > 0
	}
	spellings := repo.tracked[strings.ToLower(norm)]
	if slices.Contains(spellings, norm) {
		return true
	}
	// A rule's "vendor" also opens a tracked "Vendor/" on case-insensitive filesystems,
	// so ask the filesystem whether both spellings are the same entry.
	for _, spelling := range spellings {
		if sameFile(absTarget, filepath.Join(repoRoot, filepath.FromSlash(spelling))) {
			return true
		}
	}
	return false
}

func sameFile(a, b string) bool {
	ai, err := os.Lstat(a)
	if err != nil {
		return false
	}
	bi, err := os.Lstat(b)
	return err == nil && os.SameFile(ai, bi)
}

// IgnoredDirsInProject returns direct or nested gitignored directories belonging to projectRoot
// as absolute paths relative to projectRoot.
func (g *GitSafetyCache) IgnoredDirsInProject(ctx context.Context, projectRoot string) []string {
	repoRoot := g.FindRepoRoot(projectRoot)
	if repoRoot == "" {
		return nil
	}
	repo := g.loadRepo(ctx, repoRoot)
	if len(repo.ignoredDirs) == 0 {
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

	return gitCommand(ctx, dir, args...).Output()
}

func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	platform.HideWindow(cmd)
	return cmd
}
