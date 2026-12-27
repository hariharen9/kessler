package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
