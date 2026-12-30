package tui

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
)

const mb, gb = int64(1) << 20, int64(1) << 30

// demoModel is a dashboard with a realistic set of projects, caches, versions and history.
func demoModel() UIModel {
	root := `E:\Projects`
	m := InitialModel(Options{ScanPaths: []string{root}, StaleDays: 30, Theme: "nebula"})
	m.state = stateResults
	m.width, m.height = 130, 38
	ago := func(d float64) time.Time { return time.Now().Add(-time.Duration(d * 24 * float64(time.Hour))) }
	add := func(path, typ string, days float64, arts ...engine.Artifact) {
		p := engine.Project{Path: filepath.Join(root, path), Type: typ, Types: []string{typ}, LastModTime: ago(days)}
		for _, a := range arts {
			a.Path = filepath.Join(p.Path, a.RelPath)
			p.Artifacts = append(p.Artifacts, a)
			p.TotalSize += a.Size
		}
		m.projects = append(m.projects, p)
	}
	a := func(rel string, size int64, tier engine.Tier, cat engine.Category) engine.Artifact {
		return engine.Artifact{RelPath: rel, Size: size, Tier: tier, Category: cat}
	}
	node := "Node.js / JS Ecosystem"
	add("storefront", node, 3, a("node_modules", 1430*mb, "safe", "deps"), a(".next", 612*mb, "safe", "cache"), a("coverage", 9*mb, "safe", "build"), a("dist", 48*mb, "deep", "build"))
	add("render-engine", "Rust", 74, a("target", 6300*mb, "safe", "build"))
	add("ml/churn-model", "Python", 210, a(".venv", 2900*mb, "safe", "deps"), a("__pycache__", 4*mb, "safe", "cache"), a(".pytest_cache", 1*mb, "safe", "cache"))
	add("mobile/rider", "Flutter / Dart", 41, a("build", 1800*mb, "safe", "build"), a(".dart_tool", 240*mb, "safe", "cache"))
	add("docs-site", "Docusaurus", 460, a("node_modules", 520*mb, "safe", "deps"), a(".docusaurus", 61*mb, "safe", "cache"))
	add("api-gateway", "Go", 1, a("bin", 38*mb, "safe", "build"))
	add("orbital-game", "Unity", 520, a("Library", 8200*mb, "safe", "cache"), a("Temp", 300*mb, "safe", "temp"))
	add("infra", "Cloud / IaC", 19, a(".terraform", 710*mb, "safe", "deps"))
	add("legacy/billing", "Java / JVM", 900, a("target", 330*mb, "safe", "build"), a(".gradle", 120*mb, "safe", "cache"))
	add("admin-panel", node, 12, a("node_modules", 890*mb, "safe", "deps"), a(".vite", 22*mb, "safe", "cache"))
	add("kessler", "Go", 0.1, a("coverage.out", 1*mb, "safe", "build"))
	add("desktop/src-tauri", "Rust", 33, a("target", 2700*mb, "safe", "build"))
	add("portfolio", "Astro", 120, a("node_modules", 310*mb, "safe", "deps"), a(".astro", 5*mb, "safe", "cache"))
	add("invoice-svc", ".NET / C#", 65, a("obj", 88*mb, "safe", "build"))
	for i := 1; i <= 22; i++ {
		add(fmt.Sprintf("labs/spike-%02d", i), node, float64(i*i), a("node_modules", int64(20+i*13)*mb, "safe", "deps"))
	}
	m.diskInfo, m.hasDiskInfo = platform.DiskInfo{Mount: `E:`, Total: uint64(931 * gb), Free: uint64(118 * gb), Used: uint64(813 * gb), UsedPercent: 87.3}, true
	m.lastScanDur = 1840 * time.Millisecond
	m.globalCaches = []engine.GlobalCache{
		{Name: "Docker", Description: "Unused images, containers and build cache", Category: engine.CacheContainer, Size: 21 * gb, CleanCommand: "docker system prune -af", Icon: "🐳", Caution: true, CautionNote: "Removes every image that no container is using."},
		{Name: "HuggingFace", Description: "Downloaded models and datasets", Category: engine.CacheAIModel, Path: `C:\Users\me\.cache\huggingface`, Size: 14 * gb, CleanCommand: "huggingface-cli delete-cache", Icon: "🤗", Caution: true, CautionNote: "Models must be downloaded again."},
		{Name: "pnpm", Description: "Content-addressable package store", Category: engine.CachePackageManager, Path: `C:\Users\me\AppData\Local\pnpm\store`, Size: 6400 * mb, CleanCommand: "pnpm store prune", Icon: "📦"},
		{Name: "Go Build Cache", Description: "Compiled packages and test results", Category: engine.CacheBuild, Path: `C:\Users\me\AppData\Local\go-build`, Size: 3900 * mb, CleanCommand: "go clean -cache", Icon: "🐹"},
		{Name: "JetBrains", Description: "IDE indexes and caches", Category: engine.CacheIDE, Path: `C:\Users\me\AppData\Local\JetBrains`, Size: 2800 * mb, CleanCommand: "remove cache folder", Icon: "🧠"},
		{Name: "Cargo", Description: "Registry downloads and sources", Category: engine.CachePackageManager, Path: `C:\Users\me\.cargo\registry`, Size: 1900 * mb, CleanCommand: "cargo cache -a", Icon: "🦀"},
		{Name: "pip", Description: "Downloaded wheels", Category: engine.CachePackageManager, Path: `C:\Users\me\AppData\Local\pip\Cache`, Size: 700 * mb, CleanCommand: "pip cache purge", Icon: "🐍"},
	}
	v := func(n string, s int64, c string) engine.ToolchainVersion {
		return engine.ToolchainVersion{Name: n, Size: s, Path: `C:\Users\me\` + n, UninstallCmd: c}
	}
	m.toolchains = []engine.Toolchain{
		{Name: "Rust", Manager: "rustup", ActiveVersion: "stable-x86_64-pc-windows-msvc", Installed: []string{"stable", "nightly-2025-02-01", "1.71.0"}, InUse: []string{"stable"}, Reclaimable: 2900 * mb, UnusedVersions: []engine.ToolchainVersion{v("nightly-2025-02-01", 1700*mb, "rustup toolchain uninstall nightly-2025-02-01"), v("1.71.0", 1200*mb, "rustup toolchain uninstall 1.71.0")}},
		{Name: "Node.js", Manager: "nvm", ActiveVersion: "v22.11.0", Installed: []string{"v16.20.2", "v18.19.0", "v22.11.0"}, InUse: []string{"v22.11.0"}, Reclaimable: 210 * mb, UnusedVersions: []engine.ToolchainVersion{v("v16.20.2", 100*mb, "nvm uninstall 16.20.2"), v("v18.19.0", 110*mb, "nvm uninstall 18.19.0")}},
	}
	m.history = engine.ScanHistory{}
	for i := 40; i >= 0; i-- {
		e := engine.ScanHistoryEntry{Timestamp: ago(float64(i) * 0.9), Action: engine.ActionScan, ScanPath: root, ProjectCount: 30 + i%7, TotalSize: int64(9+i%11) * gb, DurationMs: 1500}
		if i%3 == 0 {
			e.Action, e.FreedSpace = engine.ActionClean, int64(1+(i*7)%13)*gb
		}
		if i%10 == 4 {
			e.Action, e.ScanPath, e.FreedSpace, e.ProjectCount, e.TotalSize = engine.ActionGlobalClean, "pnpm", 5*gb, 0, 0
		}
		m.history.Entries = append(m.history.Entries, e)
	}
	return m
}
