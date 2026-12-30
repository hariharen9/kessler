package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestIsDangerZone(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{".env", true},
		{".env.local", true},
		{"sub/.env", true},
		{".git", true},
		{".git/hooks", true},
		{"cert.pem", true},
		{"../escape", true},
		{".", true},
		{"node_modules", false},
		{"dist", false},
		{".next", false},
	}
	for _, tc := range cases {
		got, _ := IsDangerZone(tc.path, HardcodedDangerZone)
		if got != tc.want {
			t.Errorf("IsDangerZone(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestHasImmediateDangerContent(t *testing.T) {
	dir := t.TempDir()

	// .env.example should NOT trigger false positive.
	buildOK := filepath.Join(dir, "build-ok")
	_ = os.MkdirAll(buildOK, 0o755)
	_ = os.WriteFile(filepath.Join(buildOK, ".env.example"), []byte("FOO=bar"), 0o644)
	if hd, what := HasImmediateDangerContent(buildOK, CategoryBuild, HardcodedDangerZone); hd {
		t.Fatalf("unexpected danger detection for .env.example: %s", what)
	}

	// Real .env inside build/ MUST be blocked.
	buildBad := filepath.Join(dir, "build-bad")
	_ = os.MkdirAll(buildBad, 0o755)
	_ = os.WriteFile(filepath.Join(buildBad, ".env"), []byte("SECRET=123"), 0o644)
	if hd, _ := HasImmediateDangerContent(buildBad, CategoryBuild, HardcodedDangerZone); !hd {
		t.Fatalf("expected .env inside build dir to be flagged")
	}

	// Deps folder ignores .env (to avoid vendor fixture noise) but still blocks .git.
	depsDir := filepath.Join(dir, "node_modules")
	_ = os.MkdirAll(depsDir, 0o755)
	_ = os.WriteFile(filepath.Join(depsDir, ".env"), []byte("TEST=1"), 0o644)
	if hd, _ := HasImmediateDangerContent(depsDir, CategoryDeps, HardcodedDangerZone); hd {
		t.Fatalf("deps dir should not block on .env alone")
	}
	_ = os.MkdirAll(filepath.Join(depsDir, ".git"), 0o755)
	if hd, _ := HasImmediateDangerContent(depsDir, CategoryDeps, HardcodedDangerZone); !hd {
		t.Fatalf("expected .git inside deps dir to be blocked")
	}
}

func TestIsWithinRootBlocksSymlinkEscape(t *testing.T) {
	parent := t.TempDir()
	proj := filepath.Join(parent, "proj")
	outside := filepath.Join(parent, "outside")
	_ = os.MkdirAll(proj, 0o755)
	_ = os.MkdirAll(outside, 0o755)

	inside := filepath.Join(proj, "dist")
	_ = os.MkdirAll(inside, 0o755)
	if !IsWithinRoot(proj, inside) {
		t.Fatalf("expected normal child dir to be within root")
	}
	if IsWithinRoot(proj, proj) {
		t.Fatalf("project root itself must not be considered cleanable target")
	}
	if IsWithinRoot(proj, outside) {
		t.Fatalf("sibling dir must not be within root")
	}

	link := filepath.Join(proj, "link_out")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}
	if IsWithinRoot(proj, link) {
		t.Fatalf("symlink escaping project root must be blocked")
	}
}

func TestGitSafetyCacheBatched(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, out, err)
		}
	}

	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")

	_ = os.MkdirAll(filepath.Join(repo, "dist"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, "cache dir"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, "ignored_dir"), 0o755)
	_ = os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("ignored_dir/\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "dist", "kept file.js"), []byte("tracked"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "ignored_dir", "junk.bin"), []byte("1234"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "cache dir", "tmp.bin"), []byte("5678"), 0o644)

	run("add", ".gitignore", "dist/kept file.js")
	run("commit", "-m", "init")

	cache := NewGitSafetyCache()
	ctx := context.Background()

	if !cache.IsTracked(ctx, repo, filepath.Join(repo, "dist")) {
		t.Fatalf("expected dist/ containing tracked file with spaces to be marked tracked")
	}
	if cache.IsTracked(ctx, repo, filepath.Join(repo, "cache dir")) {
		t.Fatalf("expected untracked cache dir not to be marked tracked")
	}
	ignored := cache.IgnoredDirsInProject(ctx, repo)
	found := false
	for _, d := range ignored {
		if d == "ignored_dir" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected ignored_dir in %v", ignored)
	}
	if cache.LastCommitTime(ctx, repo).IsZero() {
		t.Fatalf("expected non-zero LastCommitTime")
	}
}

// newGoRepoWithVendor commits a Go module whose vendorName directory holds tracked source.
func newGoRepoWithVendor(t *testing.T, vendorName string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	writeSizedFile(t, filepath.Join(repo, "go.mod"), 10, time.Time{})
	writeSizedFile(t, filepath.Join(repo, vendorName, "lib.go"), 100, time.Time{})
	for _, args := range [][]string{
		{"init"},
		{"add", "-A"},
		{"-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, out, err)
		}
	}
	return repo
}

func scanArtifacts(t *testing.T, root string) []string {
	t.Helper()
	projects, err := loadTestScanner(t, nil).Scan(context.Background(), []string{root}, ScanOptions{}, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	var rels []string
	for _, p := range projects {
		for _, a := range p.Artifacts {
			rels = append(rels, a.RelPath)
		}
	}
	return rels
}

func explainStatus(t *testing.T, dir, target string) string {
	t.Helper()
	res, err := loadTestScanner(t, nil).Explain(context.Background(), dir)
	if err != nil {
		t.Fatalf("Explain failed: %v", err)
	}
	for _, et := range res.Targets {
		if et.Path == target {
			return et.Status
		}
	}
	t.Fatalf("target %q not reported by Explain: %+v", target, res.Targets)
	return ""
}

func TestScanProtectsRepoWhenGitCommandFails(t *testing.T) {
	repo := newGoRepoWithVendor(t, "vendor")
	if err := os.WriteFile(filepath.Join(repo, ".git", "index"), []byte("not a git index"), 0o644); err != nil {
		t.Fatalf("corrupt index: %v", err)
	}

	if got := scanArtifacts(t, repo); len(got) != 0 {
		t.Fatalf("git could not list tracked files, but scan offered %v for cleaning", got)
	}
	if got := explainStatus(t, repo, "vendor"); got != "git-unverified" {
		t.Fatalf("Explain status = %q, want git-unverified", got)
	}
}

func TestScanProtectsRepoWhenGitIsNotInstalled(t *testing.T) {
	repo := newGoRepoWithVendor(t, "vendor")
	t.Setenv("PATH", "")

	if got := scanArtifacts(t, repo); len(got) != 0 {
		t.Fatalf("git is unavailable, but scan offered %v from inside a repository", got)
	}
}

func TestScanProtectsTrackedDirSpelledInDifferentCase(t *testing.T) {
	repo := newGoRepoWithVendor(t, "Vendor")
	if _, err := os.Stat(filepath.Join(repo, "vendor")); err != nil {
		t.Skip("filesystem is case-sensitive")
	}

	if got := scanArtifacts(t, repo); len(got) != 0 {
		t.Fatalf("Vendor/ is tracked, but scan offered %v for cleaning", got)
	}
	if got := explainStatus(t, repo, "vendor"); got != "git-tracked" {
		t.Fatalf("Explain status = %q, want git-tracked", got)
	}
}

func TestScanStillCleansUntrackedDirBesideDifferentCaseTrackedDir(t *testing.T) {
	repo := newGoRepoWithVendor(t, "Vendor")
	if _, err := os.Stat(filepath.Join(repo, "vendor")); err == nil {
		t.Skip("filesystem is case-insensitive")
	}
	writeSizedFile(t, filepath.Join(repo, "vendor", "junk.go"), 50, time.Time{})

	if got := scanArtifacts(t, repo); len(got) != 1 || got[0] != "vendor" {
		t.Fatalf("expected only the untracked vendor/ to be cleanable, got %v", got)
	}
}

func TestScannerReportsUnverifiedRepos(t *testing.T) {
	broken := newGoRepoWithVendor(t, "vendor")
	if err := os.WriteFile(filepath.Join(broken, ".git", "index"), []byte("not a git index"), 0o644); err != nil {
		t.Fatalf("corrupt index: %v", err)
	}
	healthy := newGoRepoWithVendor(t, "vendor")

	scanner := loadTestScanner(t, nil)
	if _, err := scanner.Scan(context.Background(), []string{broken, healthy}, ScanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := scanner.UnverifiedRepos(); len(got) != 1 || got[0] != broken {
		t.Fatalf("UnverifiedRepos = %q, want only %q", got, broken)
	}
}

// linkDir makes link lead to target: a junction on Windows, which needs no special rights, and a
// symlink elsewhere.
func linkDir(t *testing.T, link, target string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		return
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
}

func TestIsWithinRootBlocksLinkEscape(t *testing.T) {
	proj, outside := t.TempDir(), t.TempDir()
	for _, dir := range []string{filepath.Join(outside, "cache"), filepath.Join(proj, "real", "cache")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkDir(t, filepath.Join(proj, ".yarn"), outside)
	linkDir(t, filepath.Join(proj, "inner"), filepath.Join(proj, "real"))

	if IsWithinRoot(proj, filepath.Join(proj, ".yarn")) {
		t.Error("a link to a folder outside the project was accepted")
	}
	if IsWithinRoot(proj, filepath.Join(proj, ".yarn", "cache")) {
		t.Error("a folder reached through a link out of the project was accepted")
	}
	if !IsWithinRoot(proj, filepath.Join(proj, "inner", "cache")) {
		t.Error("a link that stays inside the project was refused")
	}
}

// The project is opened through a link, so none of the folders above it holds the .git.
func TestScanProtectsTrackedFilesReachedThroughLink(t *testing.T) {
	repo := newGoRepoWithVendor(t, filepath.Join("sub", "app", "vendor"))
	writeSizedFile(t, filepath.Join(repo, "sub", "app", "go.mod"), 10, time.Time{})
	work := filepath.Join(t.TempDir(), "work")
	linkDir(t, work, filepath.Join(repo, "sub"))
	app := filepath.Join(work, "app")

	if got := scanArtifacts(t, app); len(got) != 0 {
		t.Errorf("vendor is tracked, but scan offered %v", got)
	}
	if got := explainStatus(t, app, "vendor"); got != "git-tracked" {
		t.Errorf("Explain status = %q, want git-tracked", got)
	}

	if err := os.WriteFile(filepath.Join(repo, ".git", "index"), []byte("not a git index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := explainStatus(t, app, "vendor"); got != "git-unverified" {
		t.Errorf("with a broken repository, Explain status = %q, want git-unverified", got)
	}
}
