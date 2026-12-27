package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CacheCategory groups global caches for clearer UX and safer filtering.
type CacheCategory string

const (
	CachePackageManager CacheCategory = "package-manager"
	CacheBuild          CacheCategory = "build-cache"
	CacheIDE            CacheCategory = "ide-cache"
	CacheContainer      CacheCategory = "container"
	CacheAIModel        CacheCategory = "ai-model"
	CacheSimulator      CacheCategory = "simulator"
)

// GlobalCache represents a system-level cache, container store, model directory, or simulator store.
type GlobalCache struct {
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Category     CacheCategory `json:"category"`
	Path         string        `json:"path"`
	Size         int64         `json:"size"`
	Exists       bool          `json:"exists"`
	CleanCommand string        `json:"cleanCommand"`
	Icon         string        `json:"icon"`
	Caution      bool          `json:"caution,omitempty"`
	CautionNote  string        `json:"cautionNote,omitempty"`
}

// GlobalScanProgress reports live progress for global cache scanning.
type GlobalScanProgress struct {
	CachesProcessed int
	TotalCaches     int
	CurrentCache    string
	TotalSize       int64
}

// ScanGlobalCaches detects known system-level caches concurrently.
func ScanGlobalCaches(ctx context.Context, onProgress func(GlobalScanProgress)) []GlobalCache {
	if ctx == nil {
		ctx = context.Background()
	}
	caches := getGlobalCacheList()
	total := len(caches)
	if total == 0 {
		return nil
	}

	maxWorkers := 6
	if maxWorkers > total {
		maxWorkers = total
	}
	jobs := make(chan GlobalCache, total)
	for _, c := range caches {
		jobs <- c
	}
	close(jobs)

	var mu sync.Mutex
	var result []GlobalCache
	var processed int64
	var totalSize int64

	var wg sync.WaitGroup
	for i := 0; i < maxWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for cache := range jobs {
				if ctx.Err() != nil {
					return
				}
				if cache.Name == "Docker" {
					cache.Size = getDockerReclaimableSize(ctx)
					cache.Exists = cache.Size > 0
				} else if cache.Path != "" {
					if info, err := os.Stat(cache.Path); err == nil && info.IsDir() {
						cache.Exists = true
						cache.Size = dirSizeCtx(ctx, cache.Path)
					}
				}

				done := int(atomic.AddInt64(&processed, 1))
				var curTotal int64
				if cache.Exists && cache.Size > 0 {
					mu.Lock()
					result = append(result, cache)
					mu.Unlock()
					curTotal = atomic.AddInt64(&totalSize, cache.Size)
				} else {
					curTotal = atomic.LoadInt64(&totalSize)
				}

				if onProgress != nil {
					onProgress(GlobalScanProgress{
						CachesProcessed: done,
						TotalCaches:     total,
						CurrentCache:    cache.Name,
						TotalSize:       curTotal,
					})
				}
			}
		}()
	}
	wg.Wait()

	sort.Slice(result, func(i, j int) bool {
		return result[i].Size > result[j].Size
	})
	return result
}

func getGlobalCacheList() []GlobalCache {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	xdgCache := os.Getenv("XDG_CACHE_HOME")
	if xdgCache == "" {
		xdgCache = filepath.Join(home, ".cache")
	}

	caches := []GlobalCache{
		// Package managers
		{
			Name:         "npm",
			Description:  "Node.js package download cache",
			Category:     CachePackageManager,
			Path:         npmCachePath(home),
			CleanCommand: "npm cache clean --force",
			Icon:         "📦",
		},
		{
			Name:         "Yarn",
			Description:  "Yarn package download cache",
			Category:     CachePackageManager,
			Path:         yarnCachePath(home),
			CleanCommand: "yarn cache clean",
			Icon:         "🧶",
		},
		{
			Name:         "pnpm",
			Description:  "pnpm content-addressable store",
			Category:     CachePackageManager,
			Path:         pnpmCachePath(home),
			CleanCommand: "pnpm store prune",
			Icon:         "📦",
		},
		{
			Name:         "Bun",
			Description:  "Bun global package cache",
			Category:     CachePackageManager,
			Path:         bunCachePath(home),
			CleanCommand: "bun pm cache rm",
			Icon:         "🥟",
		},
		{
			Name:         "Deno",
			Description:  "Deno module & compile cache",
			Category:     CachePackageManager,
			Path:         denoCachePath(home),
			CleanCommand: "rm -rf " + denoCachePath(home),
			Icon:         "🦕",
		},
		{
			Name:         "pip",
			Description:  "Python pip wheel/download cache",
			Category:     CachePackageManager,
			Path:         pipCachePath(home),
			CleanCommand: "pip cache purge",
			Icon:         "🐍",
		},
		{
			Name:         "uv",
			Description:  "Astral uv package & wheel cache",
			Category:     CachePackageManager,
			Path:         uvCachePath(home, xdgCache),
			CleanCommand: "uv cache clean",
			Icon:         "⚡",
		},
		{
			Name:         "Poetry",
			Description:  "Python Poetry download cache",
			Category:     CachePackageManager,
			Path:         poetryCachePath(home, xdgCache),
			CleanCommand: "poetry cache clear --all .",
			Icon:         "📜",
		},
		{
			Name:         "Go Modules",
			Description:  "Go module download cache",
			Category:     CachePackageManager,
			Path:         goModCachePath(home),
			CleanCommand: "go clean -modcache",
			Icon:         "🐹",
		},
		{
			Name:         "Go Build Cache",
			Description:  "Go compiled build artifact cache",
			Category:     CacheBuild,
			Path:         goBuildCachePath(home, xdgCache),
			CleanCommand: "go clean -cache",
			Icon:         "🐹",
		},
		{
			Name:         "Cargo",
			Description:  "Rust crate registry archive cache",
			Category:     CachePackageManager,
			Path:         filepath.Join(envOr("CARGO_HOME", filepath.Join(home, ".cargo")), "registry", "cache"),
			CleanCommand: "cargo cache --autoclean",
			Icon:         "🦀",
		},
		{
			Name:         "Gradle",
			Description:  "Gradle dependency & transform cache",
			Category:     CacheBuild,
			Path:         filepath.Join(envOr("GRADLE_USER_HOME", filepath.Join(home, ".gradle")), "caches"),
			CleanCommand: "rm -rf ~/.gradle/caches",
			Icon:         "🐘",
		},
		{
			Name:         "Maven",
			Description:  "Maven local artifact repository",
			Category:     CachePackageManager,
			Path:         filepath.Join(home, ".m2", "repository"),
			CleanCommand: "rm -rf ~/.m2/repository",
			Icon:         "🪶",
		},
		{
			Name:         "Composer",
			Description:  "PHP Composer package cache",
			Category:     CachePackageManager,
			Path:         composerCachePath(home, xdgCache),
			CleanCommand: "composer clear-cache",
			Icon:         "🐘",
		},
		{
			Name:         "NuGet",
			Description:  ".NET NuGet global packages cache",
			Category:     CachePackageManager,
			Path:         filepath.Join(home, ".nuget", "packages"),
			CleanCommand: "dotnet nuget locals all --clear",
			Icon:         "🔷",
		},
		{
			Name:         "Vagrant",
			Description:  "Vagrant VM box images",
			Category:     CacheContainer,
			Path:         filepath.Join(home, ".vagrant.d", "boxes"),
			CleanCommand: "vagrant box prune",
			Icon:         "📦",
			Caution:      true,
			CautionNote:  "Removes downloaded base VM boxes; recreating VMs will re-download them.",
		},
		{
			Name:         "Nix Store",
			Description:  "Nix immutable package store (GC only)",
			Category:     CachePackageManager,
			Path:         "/nix/store",
			CleanCommand: "nix-collect-garbage -d",
			Icon:         "❄️",
			Caution:      true,
			CautionNote:  "Uses nix-collect-garbage -d; never deleted directly.",
		},
		// Browser automation caches
		{
			Name:         "Playwright",
			Description:  "Downloaded Chromium/Firefox/WebKit test browsers",
			Category:     CacheBuild,
			Path:         playwrightCachePath(home, xdgCache),
			CleanCommand: "rm -rf " + playwrightCachePath(home, xdgCache),
			Icon:         "🎭",
		},
		// AI / ML model caches (high visibility, explicitly marked Caution!)
		{
			Name:         "HuggingFace",
			Description:  "Cached ML models & datasets (hub)",
			Category:     CacheAIModel,
			Path:         filepath.Join(envOr("HF_HOME", filepath.Join(xdgCache, "huggingface")), "hub"),
			CleanCommand: "rm -rf " + filepath.Join(envOr("HF_HOME", filepath.Join(xdgCache, "huggingface")), "hub"),
			Icon:         "🤗",
			Caution:      true,
			CautionNote:  "Contains downloaded AI models/datasets (often multi-GB). Re-download required.",
		},
		{
			Name:         "Ollama Models",
			Description:  "Local LLM weights stored by Ollama",
			Category:     CacheAIModel,
			Path:         filepath.Join(envOr("OLLAMA_MODELS", filepath.Join(home, ".ollama", "models"))),
			CleanCommand: "ollama list (remove individual models via ollama rm)",
			Icon:         "🦙",
			Caution:      true,
			CautionNote:  "Contains local LLM weights. Prefer 'ollama rm <model>' unless wiping all models.",
		},
		{
			Name:         "PyTorch Hub",
			Description:  "Cached PyTorch pretrained model weights",
			Category:     CacheAIModel,
			Path:         filepath.Join(envOr("TORCH_HOME", filepath.Join(xdgCache, "torch")), "hub"),
			CleanCommand: "rm -rf " + filepath.Join(envOr("TORCH_HOME", filepath.Join(xdgCache, "torch")), "hub"),
			Icon:         "🔥",
			Caution:      true,
			CautionNote:  "Contains downloaded pretrained weights; re-download required on next run.",
		},
		// Mobile emulators
		{
			Name:         "Android AVDs",
			Description:  "Android virtual device disk images",
			Category:     CacheSimulator,
			Path:         filepath.Join(home, ".android", "avd"),
			CleanCommand: "avdmanager list avd",
			Icon:         "🤖",
			Caution:      true,
			CautionNote:  "Deleting AVDs destroys virtual device state & installed test apps.",
		},
	}

	// Platform-specific caches
	if runtime.GOOS == "darwin" {
		caches = append(caches,
			GlobalCache{
				Name:         "CocoaPods",
				Description:  "iOS/macOS CocoaPods download cache",
				Category:     CachePackageManager,
				Path:         filepath.Join(home, "Library", "Caches", "CocoaPods"),
				CleanCommand: "pod cache clean --all",
				Icon:         "🍫",
			},
			GlobalCache{
				Name:         "Homebrew",
				Description:  "Downloaded bottles and formulae cache",
				Category:     CachePackageManager,
				Path:         filepath.Join(home, "Library", "Caches", "Homebrew"),
				CleanCommand: "brew cleanup -s",
				Icon:         "🍺",
			},
			GlobalCache{
				Name:         "Xcode DerivedData",
				Description:  "Xcode compiled indexes & build artifacts",
				Category:     CacheBuild,
				Path:         filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData"),
				CleanCommand: "rm -rf ~/Library/Developer/Xcode/DerivedData",
				Icon:         "🔨",
			},
			GlobalCache{
				Name:         "iOS Simulators",
				Description:  "CoreSimulator device runtimes & data",
				Category:     CacheSimulator,
				Path:         filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices"),
				CleanCommand: "xcrun simctl delete unavailable",
				Icon:         "📱",
				Caution:      true,
				CautionNote:  "Runs 'xcrun simctl delete unavailable' to prune only obsolete simulator devices.",
			},
		)
	}

	// JetBrains IDE caches (cross-platform)
	jetbrainsPath := filepath.Join(xdgCache, "JetBrains")
	switch runtime.GOOS {
	case "darwin":
		jetbrainsPath = filepath.Join(home, "Library", "Caches", "JetBrains")
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			jetbrainsPath = filepath.Join(local, "JetBrains")
		}
	}
	caches = append(caches, GlobalCache{
		Name:         "JetBrains",
		Description:  "IntelliJ / WebStorm / PyCharm / GoLand caches",
		Category:     CacheIDE,
		Path:         jetbrainsPath,
		CleanCommand: "rm -rf " + jetbrainsPath,
		Icon:         "🧠",
	})

	// Docker (only when CLI is available)
	if cmdExists("docker") {
		caches = append(caches, GlobalCache{
			Name:         "Docker",
			Description:  "Dangling images, stopped containers & build cache",
			Category:     CacheContainer,
			Path:         "(managed by Docker daemon)",
			CleanCommand: "docker system prune -f",
			Icon:         "🐳",
		})
	}

	return caches
}

// CleanGlobalCache cleans a single global cache using native CLI commands when available,
// returning concrete errors (never faking success or calling os.RemoveAll on virtual entries).
func CleanGlobalCache(ctx context.Context, cache GlobalCache) error {
	if ctx == nil {
		ctx = context.Background()
	}

	runCmd := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("%s failed: %s (%w)", name, msg, err)
			}
			return fmt.Errorf("%s failed: %w", name, err)
		}
		return nil
	}

	switch cache.Name {
	case "npm":
		if cmdExists("npm") {
			return runCmd("npm", "cache", "clean", "--force")
		}
	case "Yarn":
		if cmdExists("yarn") {
			return runCmd("yarn", "cache", "clean")
		}
	case "pnpm":
		if cmdExists("pnpm") {
			return runCmd("pnpm", "store", "prune")
		}
	case "Bun":
		if cmdExists("bun") {
			return runCmd("bun", "pm", "cache", "rm")
		}
	case "pip":
		if cmdExists("pip3") {
			return runCmd("pip3", "cache", "purge")
		}
		if cmdExists("pip") {
			return runCmd("pip", "cache", "purge")
		}
	case "uv":
		if cmdExists("uv") {
			return runCmd("uv", "cache", "clean")
		}
	case "Poetry":
		if cmdExists("poetry") {
			return runCmd("poetry", "cache", "clear", "--all", "--no-interaction", ".")
		}
	case "Go Modules":
		if cmdExists("go") {
			return runCmd("go", "clean", "-modcache")
		}
	case "Go Build Cache":
		if cmdExists("go") {
			return runCmd("go", "clean", "-cache")
		}
	case "CocoaPods":
		if cmdExists("pod") {
			return runCmd("pod", "cache", "clean", "--all")
		}
	case "Homebrew":
		if cmdExists("brew") {
			return runCmd("brew", "cleanup", "-s")
		}
	case "Composer":
		if cmdExists("composer") {
			return runCmd("composer", "clear-cache")
		}
	case "NuGet":
		if cmdExists("dotnet") {
			return runCmd("dotnet", "nuget", "locals", "all", "--clear")
		}
	case "Cargo":
		if cmdExists("cargo") && cmdExists("cargo-cache") {
			return runCmd("cargo", "cache", "--autoclean")
		}
	case "Docker":
		if !cmdExists("docker") {
			return fmt.Errorf("docker CLI not available")
		}
		return runCmd("docker", "system", "prune", "-f")
	case "Nix Store":
		if !cmdExists("nix-collect-garbage") {
			return fmt.Errorf("nix-collect-garbage not found; refusing to delete /nix/store directly")
		}
		return runCmd("nix-collect-garbage", "-d")
	case "Ollama Models":
		return fmt.Errorf("use 'ollama rm <model>' to remove individual models safely")
	case "Android AVDs":
		return fmt.Errorf("use Android Studio Device Manager or 'avdmanager delete avd' to remove AVDs safely")
	case "iOS Simulators":
		if !cmdExists("xcrun") {
			return fmt.Errorf("xcrun not found")
		}
		return runCmd("xcrun", "simctl", "delete", "unavailable")
	case "Vagrant":
		if cmdExists("vagrant") {
			return runCmd("vagrant", "global-status", "--prune")
		}
	}

	// Refuse to remove virtual/empty/root paths.
	if cache.Path == "" || strings.HasPrefix(cache.Path, "(") || cache.Path == "/" || cache.Path == "/nix/store" {
		return fmt.Errorf("no safe automatic cleaner available for %s", cache.Name)
	}
	return os.RemoveAll(cache.Path)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func npmCachePath(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "npm-cache")
	}
	return filepath.Join(home, ".npm", "_cacache")
}

func yarnCachePath(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "Yarn")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "Yarn", "Cache")
	default:
		return filepath.Join(home, ".cache", "yarn")
	}
}

func pnpmCachePath(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "pnpm", "store")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "pnpm", "store")
	default:
		return filepath.Join(home, ".local", "share", "pnpm", "store")
	}
}

func bunCachePath(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), ".bun", "install", "cache")
	}
	return filepath.Join(home, ".bun", "install", "cache")
}

func denoCachePath(home string) string {
	if d := os.Getenv("DENO_DIR"); d != "" {
		return d
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "deno")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "deno")
	default:
		return filepath.Join(home, ".cache", "deno")
	}
}

func pipCachePath(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "pip")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "pip", "Cache")
	default:
		return filepath.Join(home, ".cache", "pip")
	}
}

func uvCachePath(home, xdgCache string) string {
	if v := os.Getenv("UV_CACHE_DIR"); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "uv", "cache")
	}
	return filepath.Join(xdgCache, "uv")
}

func poetryCachePath(home, xdgCache string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "pypoetry")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "pypoetry", "Cache")
	default:
		return filepath.Join(xdgCache, "pypoetry")
	}
}

func goModCachePath(home string) string {
	if v := os.Getenv("GOMODCACHE"); v != "" {
		return v
	}
	if out, err := exec.Command("go", "env", "GOMODCACHE").Output(); err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return p
		}
	}
	return filepath.Join(envOr("GOPATH", filepath.Join(home, "go")), "pkg", "mod", "cache")
}

func goBuildCachePath(home, xdgCache string) string {
	if v := os.Getenv("GOCACHE"); v != "" {
		return v
	}
	if out, err := exec.Command("go", "env", "GOCACHE").Output(); err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return p
		}
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "go-build")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "go-build")
	default:
		return filepath.Join(xdgCache, "go-build")
	}
}

func composerCachePath(home, xdgCache string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "composer")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "Composer")
	default:
		return filepath.Join(xdgCache, "composer")
	}
}

func playwrightCachePath(home, xdgCache string) string {
	if v := os.Getenv("PLAYWRIGHT_BROWSERS_PATH"); v != "" && v != "0" {
		return v
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "ms-playwright")
	case "windows":
		return filepath.Join(envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "ms-playwright")
	default:
		return filepath.Join(xdgCache, "ms-playwright")
	}
}

func dirSizeCtx(ctx context.Context, path string) int64 {
	var size int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if info, err := d.Info(); err == nil {
			size += info.Size()
		}
		return nil
	})
	return size
}

func cmdExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func getDockerReclaimableSize(parent context.Context) int64 {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "system", "df", "--format", "{{.Reclaimable}}").Output()
	if err != nil {
		return 0
	}

	var total int64
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "("); idx > 0 {
			line = strings.TrimSpace(line[:idx])
		}
		total += parseDockerSize(line)
	}
	return total
}

func parseDockerSize(s string) int64 {
	s = strings.TrimSpace(s)
	multiplier := int64(1)
	switch {
	case strings.HasSuffix(s, "TB"):
		multiplier = 1000 * 1000 * 1000 * 1000
		s = strings.TrimSuffix(s, "TB")
	case strings.HasSuffix(s, "GB"):
		multiplier = 1000 * 1000 * 1000
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MB"):
		multiplier = 1000 * 1000
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "kB"), strings.HasSuffix(s, "KB"):
		multiplier = 1000
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return int64(val * float64(multiplier))
}

// SaveCleanEntry appends a global cache clean entry to history.
func SaveCleanEntry(cacheName string, freedSpace int64) {
	SaveEntry(ScanHistoryEntry{
		Timestamp:  time.Now(),
		Action:     ActionGlobalClean,
		ScanPath:   fmt.Sprintf("[global] %s", cacheName),
		FreedSpace: freedSpace,
	})
}
