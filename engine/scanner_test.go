package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func loadTestScanner(t *testing.T, excludes []string) *Scanner {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "assets", "default-rules.yaml"))
	if err != nil {
		t.Fatalf("read default-rules.yaml: %v", err)
	}
	s, err := NewScannerMerged(data, nil, nil, excludes)
	if err != nil {
		t.Fatalf("NewScannerMerged: %v", err)
	}
	return s
}

func writeSizedFile(t *testing.T, path string, size int, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data := make([]byte, size)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !modTime.IsZero() {
		_ = os.Chtimes(path, modTime, modTime)
	}
}

func TestMultiMatchAstroAndAndroid(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	// Astro project has both package.json and astro.config.mjs
	astroProj := filepath.Join(root, "my-astro")
	writeSizedFile(t, filepath.Join(astroProj, "package.json"), 20, now)
	writeSizedFile(t, filepath.Join(astroProj, "astro.config.mjs"), 20, now)
	writeSizedFile(t, filepath.Join(astroProj, ".astro", "cache.bin"), 1024, now)
	writeSizedFile(t, filepath.Join(astroProj, "node_modules", "pkg", "index.js"), 2048, now)

	// Android project matches both Java / JVM and Android
	androidProj := filepath.Join(root, "my-android")
	writeSizedFile(t, filepath.Join(androidProj, "build.gradle.kts"), 20, now)
	writeSizedFile(t, filepath.Join(androidProj, ".cxx", "cmake.obj"), 512, now)
	writeSizedFile(t, filepath.Join(androidProj, "build", "app.apk"), 1024, now)

	s := loadTestScanner(t, nil)
	projects, err := s.Scan(context.Background(), []string{root}, ScanOptions{}, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	byPath := map[string]Project{}
	for _, p := range projects {
		byPath[p.Path] = p
	}

	ap, ok := byPath[astroProj]
	if !ok {
		t.Fatalf("expected astro project in results")
	}
	if len(ap.Types) < 2 {
		t.Fatalf("expected multiple matched rules for Astro project, got %v", ap.Types)
	}
	var sawAstro, sawNode bool
	for _, a := range ap.Artifacts {
		if a.RelPath == ".astro" {
			sawAstro = true
		}
		if a.RelPath == "node_modules" {
			sawNode = true
		}
	}
	if !sawAstro || !sawNode {
		t.Fatalf("expected both .astro and node_modules, got %+v", ap.Artifacts)
	}

	anp, ok := byPath[androidProj]
	if !ok {
		t.Fatalf("expected android project in results")
	}
	var sawCxx bool
	for _, a := range anp.Artifacts {
		if a.RelPath == ".cxx" {
			sawCxx = true
		}
	}
	if !sawCxx {
		t.Fatalf("expected Android .cxx artifact to be detected alongside Java/JVM, got %+v", anp.Artifacts)
	}
}

func TestScopedSkipDoesNotHideProjectsInsideOutOrBin(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	nestedInOut := filepath.Join(root, "out", "real-rust-app")
	writeSizedFile(t, filepath.Join(nestedInOut, "Cargo.toml"), 30, now)
	writeSizedFile(t, filepath.Join(nestedInOut, "target", "debug", "app"), 4096, now)

	nestedInBin := filepath.Join(root, "bin", "real-go-app")
	writeSizedFile(t, filepath.Join(nestedInBin, "go.mod"), 30, now)
	writeSizedFile(t, filepath.Join(nestedInBin, "vendor", "mod.go"), 2048, now)

	s := loadTestScanner(t, nil)
	projects, err := s.Scan(context.Background(), []string{root}, ScanOptions{}, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("expected both projects inside out/ and bin/ to be discovered, got %d: %+v", len(projects), projects)
	}
}

func TestSourceBasedStalenessAndWorkspaceAndIgnore(t *testing.T) {
	root := t.TempDir()
	oldTime := time.Now().Add(-90 * 24 * time.Hour)
	now := time.Now()

	// Stale source, fresh artifact mtime (simulates indexer touching node_modules).
	staleProj := filepath.Join(root, "mono", "packages", "stale-web")
	writeSizedFile(t, filepath.Join(root, "mono", "pnpm-workspace.yaml"), 20, oldTime)
	writeSizedFile(t, filepath.Join(staleProj, "package.json"), 20, oldTime)
	writeSizedFile(t, filepath.Join(staleProj, "src", "index.ts"), 20, oldTime)
	writeSizedFile(t, filepath.Join(staleProj, "node_modules", "x.js"), 1024, now)

	// .kesslerignore must skip completely.
	ignoredProj := filepath.Join(root, "ignored-app")
	writeSizedFile(t, filepath.Join(ignoredProj, ".kesslerignore"), 0, now)
	writeSizedFile(t, filepath.Join(ignoredProj, "package.json"), 20, now)
	writeSizedFile(t, filepath.Join(ignoredProj, "node_modules", "y.js"), 1024, now)

	// Global target detection (.DS_Store) when opted in.
	writeSizedFile(t, filepath.Join(root, "misc", ".DS_Store"), 128, now)

	s := loadTestScanner(t, nil)
	projects, err := s.Scan(context.Background(), []string{root}, ScanOptions{IncludeGlobalTargets: true}, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	var foundStale, foundDS bool
	for _, p := range projects {
		if p.Path == ignoredProj {
			t.Fatalf(".kesslerignore project should not appear")
		}
		if p.Path == staleProj {
			foundStale = true
			if time.Since(p.LastModTime) < 60*24*time.Hour {
				t.Fatalf("expected source-based LastModTime to reflect 90d-old source, got %s", p.LastModTime)
			}
			if p.WorkspaceRoot != filepath.Join(root, "mono") {
				t.Fatalf("expected enclosing WorkspaceRoot mono, got %q", p.WorkspaceRoot)
			}
		}
		for _, a := range p.Artifacts {
			if a.RelPath == ".DS_Store" {
				foundDS = true
			}
		}
	}
	if !foundStale {
		t.Fatalf("expected stale-web project")
	}
	if !foundDS {
		t.Fatalf("expected .DS_Store to be detected when IncludeGlobalTargets is true")
	}
}

func TestFilterProjectsAndExplain(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	projDir := filepath.Join(root, "web")
	writeSizedFile(t, filepath.Join(projDir, "package.json"), 20, now)
	writeSizedFile(t, filepath.Join(projDir, "node_modules", "a.js"), 500, now)
	writeSizedFile(t, filepath.Join(projDir, ".next", "b.js"), 300, now)
	writeSizedFile(t, filepath.Join(projDir, "dist", "c.js"), 200, now)

	s := loadTestScanner(t, nil)
	projects, _ := s.Scan(context.Background(), []string{root}, ScanOptions{}, nil)
	if len(projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projects))
	}

	cacheOnly := FilterProjects(projects, FilterOptions{Categories: []Category{CategoryCache}})
	if len(cacheOnly) != 1 || cacheOnly[0].TotalSize != 300 {
		t.Fatalf("expected cache-only total 300, got %+v", cacheOnly)
	}
	// Original project must not be mutated.
	if projects[0].TotalSize != 1000 {
		t.Fatalf("FilterProjects mutated original project total: %d", projects[0].TotalSize)
	}

	res, err := s.Explain(context.Background(), projDir)
	if err != nil {
		t.Fatalf("Explain failed: %v", err)
	}
	if len(res.MatchedRules) == 0 {
		t.Fatalf("expected Explain to report matched rules")
	}
}

// scanDotnet scans a solution folder outside git whose packages folder holds the given files.
func scanDotnet(t *testing.T, files ...string) (root string, artifacts []string) {
	t.Helper()
	root = t.TempDir()
	writeSizedFile(t, filepath.Join(root, "App.sln"), 10, time.Time{})
	for _, f := range files {
		writeSizedFile(t, filepath.Join(root, "packages", filepath.FromSlash(f)), 1000, time.Time{})
	}
	projects, err := loadTestScanner(t, nil).Scan(context.Background(), []string{root}, ScanOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		for _, a := range p.Artifacts {
			rel, _ := filepath.Rel(root, a.Path)
			artifacts = append(artifacts, filepath.ToSlash(rel))
		}
	}
	return root, artifacts
}

func TestDotnetPackagesFolderWithSourceIsKept(t *testing.T) {
	root, got := scanDotnet(t, "web/index.ts", "web/package.json", "web/node_modules/x/i.js")
	if len(got) != 1 || got[0] != "packages/web/node_modules" {
		t.Errorf("offered %q, want only the node_modules of the project inside packages", got)
	}
	if status := explainStatus(t, root, "packages"); status != "not-generated" {
		t.Errorf("Explain status = %q, want not-generated", status)
	}
}

func TestDotnetNuGetPackagesFolderIsOffered(t *testing.T) {
	_, got := scanDotnet(t, "repositories.config",
		"Newtonsoft.Json.13.0.1/Newtonsoft.Json.13.0.1.nupkg", "Newtonsoft.Json.13.0.1/lib/net45/a.dll",
		"NUnit.3.13.3/NUnit.3.13.3.nupkg")
	if len(got) != 1 || got[0] != "packages" {
		t.Errorf("offered %q, want packages", got)
	}
}

func TestDotnetMixedPackagesFolderIsKept(t *testing.T) {
	if _, got := scanDotnet(t, "NUnit.3.13.3/NUnit.3.13.3.nupkg", "mylib/lib.cs"); len(got) != 0 {
		t.Errorf("offered %q, but packages/mylib is source", got)
	}
}
