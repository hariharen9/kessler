package engine

import (
	"fmt"
	"path/filepath"
	"strings"
)

// UnverifiedMessage explains why nothing in a repository from Scanner.UnverifiedRepos is offered.
func UnverifiedMessage(repo string) string {
	return fmt.Sprintf(`Git could not check %s, so Kessler left it alone. Run "git status" there to see why.`, repo)
}

// genericDirNames are subfolder names that mean nothing on their own
// (e.g. Tauri's "src-tauri", Android's "app", monorepo "frontend"/"packages/web").
var genericDirNames = map[string]bool{
	"src-tauri": true,
	"app":       true,
	"apps":      true,
	"android":   true,
	"ios":       true,
	"macos":     true,
	"linux":     true,
	"windows":   true,
	"web":       true,
	"website":   true,
	"frontend":  true,
	"front-end": true,
	"backend":   true,
	"back-end":  true,
	"client":    true,
	"server":    true,
	"api":       true,
	"desktop":   true,
	"mobile":    true,
	"ui":        true,
	"ux":        true,
	"docs":      true,
	"site":      true,
	"core":      true,
	"cli":       true,
	"src":       true,
	"lib":       true,
	"pkg":       true,
	"packages":  true,
	"extension": true,
	"plugin":    true,
	"worker":    true,
	"functions": true,
	"example":   true,
	"examples":  true,
	"demo":      true,
	"test":      true,
	"tests":     true,
	"e2e":       true,
	"dashboard": true,
	"admin":     true,
	"portal":    true,
	"studio":    true,
	"bot":       true,
	"agent":     true,
	"service":   true,
	"services":  true,
	"shared":    true,
	"common":    true,
}

// SmartProjectName produces an unambiguous, human-friendly label for a project
// (e.g. "scync-desktop/src-tauri" or "fuelit/android/app" instead of just "src-tauri" or "app").
func SmartProjectName(p Project, scanRoots []string) string {
	cleanPath := filepath.Clean(p.Path)
	base := filepath.Base(cleanPath)

	// 1. If nested inside a monorepo workspace, show <workspace>/<relpath>.
	if p.WorkspaceRoot != "" {
		ws := filepath.Clean(p.WorkspaceRoot)
		if ws != cleanPath && isStrictChild(ws, cleanPath) {
			if rel, err := filepath.Rel(ws, cleanPath); err == nil {
				return filepath.ToSlash(filepath.Join(filepath.Base(ws), rel))
			}
		}
	}

	// 2. If nested inside a git repo (e.g. Tauri src-tauri, Flutter android/app, fullstack frontend).
	if p.GitRoot != "" {
		gr := filepath.Clean(p.GitRoot)
		if gr != cleanPath && isStrictChild(gr, cleanPath) {
			if rel, err := filepath.Rel(gr, cleanPath); err == nil {
				return filepath.ToSlash(filepath.Join(filepath.Base(gr), rel))
			}
		}
	}

	// 3. If the basename is generic, walk upward until we include a meaningful parent name.
	if isGenericDir(base) {
		name := qualifyWithParents(cleanPath, scanRoots, 2)
		if name != "" {
			return name
		}
	}

	return base
}

// BuildDisplayNames computes unique, readable display labels for every project in a slice.
// Any remaining collisions (case-insensitive) are automatically disambiguated by adding
// parent directory segments until each project is distinct.
func BuildDisplayNames(projects []Project, scanRoots []string) map[string]string {
	names := make(map[string]string, len(projects))
	for _, p := range projects {
		names[p.Path] = SmartProjectName(p, scanRoots)
	}

	// Disambiguate any collisions (case-insensitive so Windows/macOS clones stand apart).
	for depth := 2; depth <= 6; depth++ {
		counts := make(map[string][]string, len(projects))
		for _, p := range projects {
			key := strings.ToLower(names[p.Path])
			counts[key] = append(counts[key], p.Path)
		}
		anyDup := false
		for _, paths := range counts {
			if len(paths) < 2 {
				continue
			}
			anyDup = true
			for _, path := range paths {
				names[path] = qualifyWithParents(filepath.Clean(path), scanRoots, depth)
			}
		}
		if !anyDup {
			break
		}
	}
	return names
}

func qualifyWithParents(cleanPath string, scanRoots []string, minParents int) string {
	// Prefer path relative to an enclosing scan root when concise.
	for _, root := range scanRoots {
		absRoot, err := filepath.Abs(root)
		if err != nil {
			absRoot = root
		}
		absRoot = filepath.Clean(absRoot)
		if isStrictChild(absRoot, cleanPath) {
			if rel, err := filepath.Rel(absRoot, cleanPath); err == nil {
				slash := filepath.ToSlash(rel)
				if !strings.Contains(slash, "/") {
					return filepath.ToSlash(filepath.Join(filepath.Base(absRoot), rel))
				}
				parts := strings.Split(slash, "/")
				if len(parts) <= minParents+1 {
					return slash
				}
				return strings.Join(parts[len(parts)-(minParents+1):], "/")
			}
		}
	}

	// Walk up parent segments until we pass generic containers and satisfy minParents.
	var parts []string
	cur := cleanPath
	for i := 0; i < 6; i++ {
		base := filepath.Base(cur)
		if base == "." || base == string(filepath.Separator) || base == "" || (len(base) == 2 && base[1] == ':') {
			break
		}
		parts = append([]string{base}, parts...)
		if len(parts) >= minParents && !isGenericDir(base) {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return strings.Join(parts, "/")
}

func isGenericDir(name string) bool {
	return genericDirNames[strings.ToLower(strings.TrimSpace(name))]
}

func isStrictChild(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// ShortEcosystem returns a concise, human-friendly ecosystem label (e.g. "Node.js", "Flutter", "Java + Android").
func ShortEcosystem(p Project) string {
	types := p.Types
	if len(types) == 0 {
		if p.Type == "" {
			return "Other"
		}
		types = []string{p.Type}
	}

	labels := make([]string, 0, len(types))
	seen := make(map[string]bool, len(types))
	for _, raw := range types {
		short := shortRuleName(raw)
		if !seen[short] {
			seen[short] = true
			labels = append(labels, short)
		}
	}
	if len(labels) <= 2 {
		return strings.Join(labels, " + ")
	}
	return fmt.Sprintf("%s +%d", strings.Join(labels[:2], " + "), len(labels)-2)
}

func shortRuleName(name string) string {
	switch name {
	case "Node.js / JS Ecosystem":
		return "Node.js"
	case "Flutter / Dart":
		return "Flutter"
	case "Java / JVM":
		return "Java"
	case "Cloud / IaC":
		return "Cloud/IaC"
	case "Remix / React Router":
		return "Remix"
	case "Unreal Engine":
		return "Unreal"
	case "OS & Editor Caches":
		return "OS/IDE"
	default:
		return name
	}
}
